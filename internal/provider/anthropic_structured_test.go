package provider

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

// TestAnthropicProviderReadsToolUseOutput covers the structured output path.
//
// A schema-constrained Anthropic request is answered with a tool_use block
// that carries the model output in input. The provider used to read only the
// text of the first content block, so every structured output request
// returned an empty string and every is_json or json_schema assertion failed
// with no error reported.
func TestAnthropicProviderReadsToolUseOutput(t *testing.T) {
	var body map[string]any
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Errorf("decode request: %v", err)
		}
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(`{
			"model": "m",
			"content": [
				{"type": "tool_use", "id": "toolu_1", "name": "json_output", "input": {"label": "billing", "score": 0.5}}
			],
			"usage": {"input_tokens": 12, "output_tokens": 8}
		}`))
	}))
	defer server.Close()

	p, err := NewAnthropic(Config{
		Model:   "m",
		BaseURL: server.URL,
		APIKey:  "test-key",
		Timeout: time.Second,
		Request: RequestShape{
			ResponseSchema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"label": map[string]any{"type": "string"},
				},
			},
		},
	})
	if err != nil {
		t.Fatalf("new anthropic: %v", err)
	}

	resp, err := p.Generate(context.Background(), Request{Prompt: "classify this"})
	if err != nil {
		t.Fatalf("generate: %v", err)
	}

	if resp.Text == "" {
		t.Fatal("structured output returned empty text")
	}

	var decoded map[string]any
	if err := json.Unmarshal([]byte(resp.Text), &decoded); err != nil {
		t.Fatalf("output is not valid JSON: %v (text=%q)", err, resp.Text)
	}
	if decoded["label"] != "billing" {
		t.Errorf("label = %v, want billing", decoded["label"])
	}
	if decoded["score"] != 0.5 {
		t.Errorf("score = %v, want 0.5", decoded["score"])
	}

	toolChoice, ok := body["tool_choice"].(map[string]any)
	if !ok || toolChoice["type"] != "tool" {
		t.Errorf("expected a forced tool choice, got %v", body["tool_choice"])
	}
}

// TestAnthropicProviderJoinsTextBlocks checks that a response made of several
// text blocks is not truncated to the first block.
func TestAnthropicProviderJoinsTextBlocks(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(`{"model":"m","content":[{"type":"text","text":"Hello "},{"type":"text","text":"world"}]}`))
	}))
	defer server.Close()

	p, err := NewAnthropic(Config{
		Model:   "m",
		BaseURL: server.URL,
		APIKey:  "test-key",
		Timeout: time.Second,
	})
	if err != nil {
		t.Fatalf("new anthropic: %v", err)
	}

	resp, err := p.Generate(context.Background(), Request{Prompt: "hi"})
	if err != nil {
		t.Fatalf("generate: %v", err)
	}
	if resp.Text != "Hello world" {
		t.Errorf("text = %q, want %q", resp.Text, "Hello world")
	}
}

// TestAnthropicProviderReportsMissingUsage checks that a response without
// usage reports null rather than a zero token count.
func TestAnthropicProviderReportsMissingUsage(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(`{"model":"m","content":[{"type":"text","text":"ok"}]}`))
	}))
	defer server.Close()

	p, err := NewAnthropic(Config{
		Model:   "m",
		BaseURL: server.URL,
		APIKey:  "test-key",
		Timeout: time.Second,
	})
	if err != nil {
		t.Fatalf("new anthropic: %v", err)
	}

	resp, err := p.Generate(context.Background(), Request{Prompt: "hi"})
	if err != nil {
		t.Fatalf("generate: %v", err)
	}
	if resp.TokensIn != nil || resp.TokensOut != nil {
		t.Errorf("expected nil token counts, got in=%v out=%v", resp.TokensIn, resp.TokensOut)
	}
}

// TestAnthropicProviderClassifiesHTTPError checks that the provider returns a
// typed error carrying the status code and a failure class.
func TestAnthropicProviderClassifiesHTTPError(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
		w.Write([]byte(`{"error":{"type":"authentication_error"}}`))
	}))
	defer server.Close()

	p, err := NewAnthropic(Config{
		Model:   "m",
		BaseURL: server.URL,
		APIKey:  "bad-key",
		Timeout: time.Second,
	})
	if err != nil {
		t.Fatalf("new anthropic: %v", err)
	}

	_, err = p.Generate(context.Background(), Request{Prompt: "hi"})
	if err == nil {
		t.Fatal("expected an error")
	}
	providerErr, ok := AsProviderError(err)
	if !ok {
		t.Fatalf("expected a typed provider error, got %T", err)
	}
	if providerErr.StatusCode != http.StatusUnauthorized {
		t.Errorf("status = %d, want 401", providerErr.StatusCode)
	}
	if providerErr.Class != ErrorClassAuth {
		t.Errorf("class = %q, want %q", providerErr.Class, ErrorClassAuth)
	}
	if providerErr.Retryable() {
		t.Error("an authentication error must not be retried")
	}
}
