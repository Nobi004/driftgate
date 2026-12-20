package provider

import (
	"bytes"
	"context"
	"encoding/json"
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
//
// Anthropic answers a schema-constrained request with a tool_use block that
// carries the model output in input, and a plain request with a text block.
type anthropicContentBlock struct {
	Type  string          `json:"type"`
	Text  string          `json:"text"`
	Input json.RawMessage `json:"input"`
}

func (a *anthropicProvider) Generate(ctx context.Context, genReq Request) (Response, error) {
	start := time.Now()

	payload := map[string]interface{}{
		"model":       a.model,
		"temperature": 0.0, // deterministic for testing
		"max_tokens":  1024,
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
		bodyBytes, readErr := readLimited(resp.Body)
		if readErr != nil {
			return Response{}, readErr
		}
		return Response{}, newProviderError(resp.StatusCode, "anthropic", safeBody(bodyBytes))
	}

	var result struct {
		Content []anthropicContentBlock `json:"content"`
		Usage   struct {
			InputTokens  *int `json:"input_tokens"`
			OutputTokens *int `json:"output_tokens"`
		} `json:"usage"`
	}

	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return Response{}, err
	}

	if len(result.Content) == 0 {
		return Response{}, fmt.Errorf("empty response from anthropic")
	}

	text, err := anthropicContentText(result.Content)
	if err != nil {
		return Response{}, err
	}

	return Response{
		Text:      text,
		TokensIn:  result.Usage.InputTokens,
		TokensOut: result.Usage.OutputTokens,
		Latency:   time.Since(start),
		Model:     a.model,
	}, nil
}

// anthropicContentText extracts the model output from an Anthropic content
// block list.
//
// Anthropic constrains structured output through a tool definition, so the
// answer arrives as a tool_use block rather than a text block. Reading only the
// first block would therefore return an empty string for every structured
// output request, which silently failed every is_json and json_schema
// assertion. A tool_use block is decoded as the JSON document the model
// produced; otherwise every text block is joined.
func anthropicContentText(blocks []anthropicContentBlock) (string, error) {
	textParts := make([]string, 0, len(blocks))
	for _, block := range blocks {
		switch block.Type {
		case "tool_use":
			if len(block.Input) == 0 {
				continue
			}
			decoded, err := decodeJSONValue(block.Input)
			if err != nil {
				return "", fmt.Errorf("decode anthropic tool_use input: %w", err)
			}
			encoded, err := canonicalJSON(decoded)
			if err != nil {
				return "", err
			}
			return encoded, nil
		case "text", "":
			if block.Text != "" {
				textParts = append(textParts, block.Text)
			}
		}
	}
	if len(textParts) == 0 {
		return "", fmt.Errorf("anthropic response contained no text or tool_use content")
	}
	return strings.Join(textParts, ""), nil
}
