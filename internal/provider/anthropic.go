package provider

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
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
	return &anthropicProvider{
		apiKey:  cfg.APIKey,
		model:   cfg.Model,
		baseURL: baseURL,
		client:  newHTTPClient(cfg.Timeout),
		request: cfg.Request,
	}, nil
}

func (a *anthropicProvider) Name() string { return "anthropic" }

func (a *anthropicProvider) Generate(ctx context.Context, genReq Request) (Response, error) {
	start := time.Now()

	payload := map[string]interface{}{
		"model":      a.model,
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
		// Anthropic constrains output through a tool definition rather than a
		// response_format field.
		payload["tools"] = []map[string]any{{
			"name":         "json_output",
			"description":  "Return the response as JSON matching the required schema.",
			"input_schema": a.request.ResponseSchema,
		}}
		payload["tool_choice"] = map[string]any{"type": "tool", "name": "json_output"}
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
	httpReq.Header.Set("anthropic-version", "2023-06-01")

	resp, err := a.client.Do(httpReq)
	if err != nil {
		return Response{}, fmt.Errorf("anthropic request failed: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		bodyBytes, _ := io.ReadAll(resp.Body)
		return Response{}, fmt.Errorf("anthropic API error %d: %s", resp.StatusCode, string(bodyBytes))
	}

	var result struct {
		Content []struct {
			Text string `json:"text"`
		} `json:"content"`
		Usage struct {
			InputTokens  int `json:"input_tokens"`
			OutputTokens int `json:"output_tokens"`
		} `json:"usage"`
	}

	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return Response{}, err
	}

	if len(result.Content) == 0 {
		return Response{}, fmt.Errorf("empty response from anthropic")
	}

	return Response{
		Text:      result.Content[0].Text,
		TokensIn:  IntPtr(result.Usage.InputTokens),
		TokensOut: IntPtr(result.Usage.OutputTokens),
		Latency:   time.Since(start),
		Model:     a.model,
	}, nil
}

func (a *anthropicProvider) Health(ctx context.Context) error {
	// Anthropic doesn't have a simple health endpoint; do a minimal request
	req, err := http.NewRequestWithContext(ctx, "GET", a.baseURL+"/v1/models", nil)
	if err != nil {
		return err
	}
	req.Header.Set("x-api-key", a.apiKey)

	resp, err := a.client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("anthropic health check failed: %d", resp.StatusCode)
	}
	return nil
}
