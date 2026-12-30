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

type anthropicProvider struct {
	apiKey  string
	model   string
	baseURL string
	client  *http.Client
	request RequestShape
}

// NewAnthropic creates an Anthropic API provider
func NewAnthropic(cfg Config) (Provider, error) {
	if cfg.APIKey == "" {
		return nil, fmt.Errorf("anthropic provider requires api_key")
	}
	baseURL := cfg.BaseURL
	if baseURL == "" {
		baseURL = "https://api.anthropic.com"
	}
	if err := validateProviderBaseURL("anthropic", baseURL, cfg.AllowCustomBaseURL); err != nil {
		return nil, err
	}
	return &anthropicProvider{
		apiKey:  cfg.APIKey,
		model:   cfg.Model,
		baseURL: baseURL,
		client:  newHTTPClient(cfg.Timeout),
		request: cfg.Request,
	}, nil
}

func (a *anthropicProvider) Name() string { return "anthropic" }

// anthropicContentBlock is one block of an Anthropic message response.
type anthropicContentBlock struct {
	Type string `json:"type"`
	Text string `json:"text"`
}

func (a *anthropicProvider) Generate(ctx context.Context, genReq Request) (Response, error) {
	start := time.Now()

	payload := map[string]interface{}{
		"model": a.model,
		// The API requires a limit.
		"max_tokens": 1024,
		"messages": []map[string]string{
			{"role": "user", "content": genReq.Prompt},
		},
	}
	if a.request.MaxTokens != nil {
		payload["max_tokens"] = *a.request.MaxTokens
	}
	if a.request.SystemPrompt != "" {
		payload["system"] = a.request.SystemPrompt
	}
	if a.request.Temperature != nil {
		payload["temperature"] = *a.request.Temperature
	}
	if len(a.request.ResponseSchema) > 0 {
		payload["output_config"] = map[string]any{
			"format": map[string]any{
				"type":   "json_schema",
				"schema": a.request.ResponseSchema,
			},
		}
	}

	body, err := json.Marshal(payload)
	if err != nil {
		return Response{}, err
	}

	httpReq, err := http.NewRequestWithContext(ctx, "POST", a.baseURL+"/v1/messages", bytes.NewReader(body))
	if err != nil {
		return Response{}, err
	}
	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("x-api-key", a.apiKey)
	// Version 2026-10-21 rejects temperature on every model. This version still
	// accepts it on the models that support it, so a suite may set it.
	httpReq.Header.Set("anthropic-version", "2023-06-01")

	resp, err := a.client.Do(httpReq)
	if err != nil {
		return Response{}, newNetworkError("anthropic", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return Response{}, statusError("anthropic", resp)
	}

	var result struct {
		Model      string                  `json:"model"`
		StopReason string                  `json:"stop_reason"`
		Content    []anthropicContentBlock `json:"content"`
		Usage      struct {
			InputTokens  *int `json:"input_tokens"`
			OutputTokens *int `json:"output_tokens"`
		} `json:"usage"`
	}

	respBody, err := readBody("anthropic", resp.Body)
	if err != nil {
		return Response{}, err
	}
	if err := json.Unmarshal(respBody, &result); err != nil {
		return Response{}, newDecodeError("anthropic", err)
	}

	text := anthropicContentText(result.Content)
	stopReason := anthropicStopReason(result.StopReason)
	// A refused or cut-off answer may have no text. That is the model's
	// answer, not a response the client failed to understand.
	if text == "" && stopReason == "" {
		return Response{}, newDecodeError("anthropic", errors.New("response has no text content"))
	}

	return Response{
		Text:       text,
		TokensIn:   result.Usage.InputTokens,
		TokensOut:  result.Usage.OutputTokens,
		Latency:    time.Since(start),
		Model:      servedModel(result.Model, a.model),
		StopReason: stopReason,
	}, nil
}

func anthropicStopReason(reason string) string {
	switch reason {
	case "max_tokens", "model_context_window_exceeded":
		return StopCutOff
	case "refusal":
		return StopRefused
	}
	return ""
}

// anthropicContentText joins the text blocks of a response. Structured output
// arrives as text too. Other blocks, such as thinking, are not the answer.
func anthropicContentText(blocks []anthropicContentBlock) string {
	var text strings.Builder
	for _, block := range blocks {
		if block.Type == "text" || block.Type == "" {
			text.WriteString(block.Text)
		}
	}
	return text.String()
}
