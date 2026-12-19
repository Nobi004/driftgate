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
		return Response{}, fmt.Errorf("groq request failed: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		bodyBytes, _ := io.ReadAll(resp.Body)
		return Response{}, fmt.Errorf("groq API error %d: %s", resp.StatusCode, string(bodyBytes))
	}

	var result struct {
		Choices []struct {
			Message struct {
				Content string `json:"content"`
			} `json:"message"`
		} `json:"choices"`
		Usage struct {
			PromptTokens     int `json:"prompt_tokens"`
			CompletionTokens int `json:"completion_tokens"`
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
		TokensIn:  IntPtr(result.Usage.PromptTokens),
		TokensOut: IntPtr(result.Usage.CompletionTokens),
		Latency:   time.Since(start),
		Model:     g.model,
	}, nil
}

func (g *groqProvider) Health(ctx context.Context) error {
	req, err := http.NewRequestWithContext(ctx, "GET", g.baseURL+"/models", nil)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+g.apiKey)

	resp, err := g.client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("groq health check failed: %d", resp.StatusCode)
	}
	return nil
}
