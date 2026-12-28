package provider

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

// TestAnthropicProviderReadsStructuredOutput checks that the JSON answer is
// read from the text block and that a thinking block before it is skipped.
func TestAnthropicProviderReadsStructuredOutput(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(`{"content":[{"type":"thinking","thinking":"hidden"},{"type":"text","text":"{\"label\":\"billing\"}"}]}`))
	}))
	defer server.Close()

	p, err := NewAnthropic(Config{
		Model:   "m",
		BaseURL: server.URL,
		APIKey:  "test-key",
		Timeout: time.Second,
		Request: RequestShape{ResponseSchema: map[string]any{"type": "object"}},
	})
	if err != nil {
		t.Fatalf("new anthropic: %v", err)
	}
	resp, err := p.Generate(context.Background(), Request{Prompt: "classify this"})
	if err != nil {
		t.Fatalf("generate: %v", err)
	}
	if resp.Text != `{"label":"billing"}` {
		t.Errorf("text = %q, want the JSON answer only", resp.Text)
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
