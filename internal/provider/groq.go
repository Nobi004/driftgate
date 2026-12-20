package provider

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"time"
)

type groqProvider struct {
	apiKey  string
	model   string
	baseURL string
	client  *http.Client
	request RequestShape
}

// NewGroq creates a Groq API provider (OpenAI-compatible)
func NewGroq(cfg Config) (Provider, error) {
	if cfg.APIKey == "" {
		return nil, fmt.Errorf("groq provider requires api_key")
	}
	baseURL := cfg.BaseURL
	if baseURL == "" {
		baseURL = "https://api.groq.com/openai/v1"
	}
	if err := validateProviderBaseURL("groq", baseURL, cfg.AllowCustomBaseURL); err != nil {
		return nil, err
	}
	return &groqProvider{
		apiKey:  cfg.APIKey,
		model:   cfg.Model,
		baseURL: baseURL,
		client:  newHTTPClient(cfg.Timeout),
		request: cfg.Request,
	}, nil
}

func (g *groqProvider) Name() string { return "groq" }

func (g *groqProvider) Generate(ctx context.Context, genReq Request) (Response, error) {
	start := time.Now()

	payload := map[string]interface{}{
		"model":       g.model,
		"max_tokens":  1024,
		"temperature": 0.0, // deterministic for testing
		"messages": []map[string]string{
			{"role": "user", "content": genReq.Prompt},
		},
	}
	if g.request.MaxTokens != nil {
		payload["max_tokens"] = *g.request.MaxTokens
	}
	if g.request.Temperature != nil {
		payload["temperature"] = *g.request.Temperature
	}
	if g.request.Seed != nil {
		payload["seed"] = *g.request.Seed
	}
	if g.request.SystemPrompt != "" {
		payload["messages"] = []map[string]string{
			{"role": "system", "content": g.request.SystemPrompt},
			{"role": "user", "content": genReq.Prompt},
		}
	}
	if len(g.request.ResponseSchema) > 0 {
		payload["response_format"] = map[string]any{
			"type":        "json_schema",
			"json_schema": map[string]any{"name": "output", "schema": g.request.ResponseSchema},
		}
	} else if g.request.JSONMode {
		payload["response_format"] = map[string]any{"type": "json_object"}
	}

	body, err := json.Marshal(payload)
	if err != nil {
		return Response{}, err
	}

	httpReq, err := http.NewRequestWithContext(ctx, "POST", g.baseURL+"/chat/completions", bytes.NewReader(body))
	if err != nil {
		return Response{}, err
	}
	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("Authorization", "Bearer "+g.apiKey)

	resp, err := g.client.Do(httpReq)
	if err != nil {
		return Response{}, newNetworkError("groq", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		bodyBytes, readErr := readLimited(resp.Body)
		if readErr != nil {
			return Response{}, readErr
		}
		return Response{}, newProviderError(resp.StatusCode, "groq", safeBody(bodyBytes))
	}

	var result struct {
		Choices []struct {
			Message struct {
				Content string `json:"content"`
			} `json:"message"`
		} `json:"choices"`
		Usage struct {
			PromptTokens     *int `json:"prompt_tokens"`
			CompletionTokens *int `json:"completion_tokens"`
		} `json:"usage"`
	}

	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return Response{}, err
	}

	if len(result.Choices) == 0 {
		return Response{}, fmt.Errorf("empty response from groq")
	}

	return Response{
		Text:      result.Choices[0].Message.Content,
		TokensIn:  result.Usage.PromptTokens,
		TokensOut: result.Usage.CompletionTokens,
		Latency:   time.Since(start),
		Model:     g.model,
	}, nil
}
