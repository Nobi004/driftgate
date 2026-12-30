package provider

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"
)

type compatibleProvider struct {
	apiKey  string
	model   string
	baseURL string
	client  *http.Client
	request RequestShape
}

func NewCompatible(cfg Config) (Provider, error) {
	if cfg.Model == "" {
		return nil, fmt.Errorf("openai-compatible provider requires model")
	}
	if cfg.BaseURL == "" {
		return nil, fmt.Errorf("openai-compatible provider requires base_url")
	}
	if err := validateProviderBaseURL("openai-compatible", cfg.BaseURL, cfg.AllowCustomBaseURL); err != nil {
		return nil, err
	}
	if cfg.APIKey == "" && !isLoopbackURL(cfg.BaseURL) {
		return nil, fmt.Errorf("openai-compatible provider requires api key for non-loopback endpoints")
	}
	return &compatibleProvider{
		apiKey:  cfg.APIKey,
		model:   cfg.Model,
		baseURL: strings.TrimRight(cfg.BaseURL, "/"),
		client:  newHTTPClient(cfg.Timeout),
		request: cfg.Request,
	}, nil
}

func (p *compatibleProvider) Name() string { return "openai-compatible" }

func (p *compatibleProvider) Generate(ctx context.Context, req Request) (Response, error) {
	start := time.Now()
	payload := map[string]any{
		"model": p.model,
		"messages": []map[string]string{
			{"role": "user", "content": req.Prompt},
		},
		"stream": false,
	}
	if p.request.MaxTokens != nil {
		payload["max_tokens"] = *p.request.MaxTokens
	}
	if p.request.MaxCompletionTokens != nil {
		payload["max_completion_tokens"] = *p.request.MaxCompletionTokens
	}
	if p.request.Temperature != nil {
		payload["temperature"] = *p.request.Temperature
	}
	if p.request.Seed != nil {
		payload["seed"] = *p.request.Seed
	}
	if p.request.SystemPrompt != "" {
		payload["messages"] = []map[string]string{
			{"role": "system", "content": p.request.SystemPrompt},
			{"role": "user", "content": req.Prompt},
		}
	}
	if len(p.request.ResponseSchema) > 0 {
		payload["response_format"] = map[string]any{
			"type": "json_schema",
			"json_schema": map[string]any{
				"name":   "output",
				"schema": p.request.ResponseSchema,
				"strict": true,
			},
		}
	} else if p.request.JSONMode {
		payload["response_format"] = map[string]any{"type": "json_object"}
	}
	body, err := json.Marshal(payload)
	if err != nil {
		return Response{}, err
	}
	httpReq, err := http.NewRequestWithContext(ctx, "POST", p.baseURL+"/chat/completions", bytes.NewReader(body))
	if err != nil {
		return Response{}, err
	}
	httpReq.Header.Set("Content-Type", "application/json")
	if p.apiKey != "" {
		httpReq.Header.Set("Authorization", "Bearer "+p.apiKey)
	}
	resp, err := p.client.Do(httpReq)
	if err != nil {
		return Response{}, newNetworkError("compatible", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		return Response{}, statusError("compatible", resp)
	}
	respBody, err := readBody("compatible", resp.Body)
	if err != nil {
		return Response{}, err
	}
	var decoded struct {
		Model   string `json:"model"`
		Choices []struct {
			Message struct {
				Content string `json:"content"`
				Refusal string `json:"refusal"`
			} `json:"message"`
			FinishReason string `json:"finish_reason"`
		} `json:"choices"`
		Usage struct {
			PromptTokens     *int `json:"prompt_tokens"`
			CompletionTokens *int `json:"completion_tokens"`
		} `json:"usage"`
	}
	if err := json.Unmarshal(respBody, &decoded); err != nil {
		return Response{}, newDecodeError("compatible", err)
	}
	if len(decoded.Choices) == 0 {
		return Response{}, newDecodeError("compatible", errors.New("response has no choices"))
	}
	return Response{
		Text:       decoded.Choices[0].Message.Content,
		TokensIn:   decoded.Usage.PromptTokens,
		TokensOut:  decoded.Usage.CompletionTokens,
		Latency:    time.Since(start),
		Model:      servedModel(decoded.Model, p.model),
		StopReason: openAIStopReason(decoded.Choices[0].FinishReason, decoded.Choices[0].Message.Refusal),
	}, nil
}
