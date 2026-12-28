package provider

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func newTestHTTP(cfg Config) (Provider, error) {
	cfg.HTTP = HTTPConfig{URL: cfg.BaseURL, Body: map[string]any{"prompt": "{{.Prompt}}"}, ResponsePointer: "/text"}
	return NewHTTP(cfg)
}

// TestProvidersClassifyUndecodableResponses checks that a response the client
// cannot understand is a decode error, which the runner does not retry.
func TestProvidersClassifyUndecodableResponses(t *testing.T) {
	oversized := `{"text":"` + strings.Repeat("a", 2*1024*1024) + `"}`
	cases := []struct {
		name  string
		build func(Config) (Provider, error)
		body  string
	}{
		{"openai-compatible malformed", NewCompatible, `{"choices":`},
		{"openai-compatible empty", NewCompatible, `{"choices":[]}`},
		{"openai-compatible oversized", NewCompatible, oversized},
		{"groq malformed", NewGroq, `<html>`},
		{"groq empty", NewGroq, `{}`},
		{"groq oversized", NewGroq, oversized},
		{"anthropic malformed", NewAnthropic, `{"content":`},
		{"anthropic empty", NewAnthropic, `{"content":[]}`},
		{"anthropic without text", NewAnthropic, `{"content":[{"type":"thinking","thinking":""}]}`},
		{"anthropic oversized", NewAnthropic, oversized},
		{"ollama malformed", NewOllama, `not json`},
		{"ollama oversized", NewOllama, oversized},
		{"http malformed", newTestHTTP, `{"text":"a"} trailing`},
		{"http missing pointer", newTestHTTP, `{"other":"a"}`},
		{"http oversized", newTestHTTP, oversized},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := generateError(t, tc.build, func(w http.ResponseWriter, _ *http.Request) {
				w.Write([]byte(tc.body))
			})
			providerErr, ok := AsProviderError(err)
			if !ok {
				t.Fatalf("expected a typed provider error, got %T: %v", err, err)
			}
			if providerErr.Class != ErrorClassDecode || providerErr.Retryable() {
				t.Errorf("class = %q retryable = %v, want a permanent decode error", providerErr.Class, providerErr.Retryable())
			}
		})
	}
}

// TestProvidersClassifyTransportFailures checks the failures that a retry can
// fix: a connection that drops, before or during the response body, and a
// server error whose body is too large to keep.
func TestProvidersClassifyTransportFailures(t *testing.T) {
	builders := map[string]func(Config) (Provider, error){
		"openai-compatible": NewCompatible, "groq": NewGroq, "anthropic": NewAnthropic,
		"ollama": NewOllama, "http": newTestHTTP,
	}
	handlers := map[string]struct {
		handler http.HandlerFunc
		class   string
	}{
		"dropped connection": {func(http.ResponseWriter, *http.Request) { panic(http.ErrAbortHandler) }, ErrorClassNetwork},
		"truncated body": {func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Length", "1000")
			w.Write([]byte(`{"text":`))
		}, ErrorClassNetwork},
		"oversized server error": {func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(http.StatusBadGateway)
			w.Write([]byte(strings.Repeat("a", 2*1024*1024+10)))
		}, ErrorClassServer},
	}
	for name, build := range builders {
		for failure, tc := range handlers {
			t.Run(name+" "+failure, func(t *testing.T) {
				err := generateError(t, build, tc.handler)
				providerErr, ok := AsProviderError(err)
				if !ok {
					t.Fatalf("expected a typed provider error, got %T: %v", err, err)
				}
				if providerErr.Class != tc.class || !providerErr.Retryable() {
					t.Errorf("class = %q retryable = %v, want a retryable %s error", providerErr.Class, providerErr.Retryable(), tc.class)
				}
			})
		}
	}
}

func generateError(t *testing.T, build func(Config) (Provider, error), handler http.HandlerFunc) error {
	t.Helper()
	server := httptest.NewServer(handler)
	defer server.Close()
	p, err := build(Config{Model: "m", BaseURL: server.URL, APIKey: "k", Timeout: 5 * time.Second})
	if err != nil {
		t.Fatalf("new provider: %v", err)
	}
	_, err = p.Generate(context.Background(), Request{Prompt: "hi"})
	if err == nil {
		t.Fatal("expected an error")
	}
	return err
}
