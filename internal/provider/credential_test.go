package provider

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// roundTripFunc answers a request in memory, so a test can use a hosted URL
// without sending anything over the network.
type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestCompatibleProviderSendsKeyToHostedEndpoint(t *testing.T) {
	p, err := NewCompatible(Config{
		Model:   "m",
		BaseURL: "https://api.openai.com/v1",
		APIKey:  "test-key",
		Timeout: time.Second,
	})
	if err != nil {
		t.Fatalf("a hosted endpoint with a key must be accepted: %v", err)
	}

	var got *http.Request
	p.(*compatibleProvider).client.Transport = roundTripFunc(func(r *http.Request) (*http.Response, error) {
		got = r
		return &http.Response{
			StatusCode: http.StatusOK,
			Header:     http.Header{"Content-Type": {"application/json"}},
			Body:       io.NopCloser(strings.NewReader(`{"choices":[{"message":{"content":"ok"}}]}`)),
			Request:    r,
		}, nil
	})
	if _, err := p.Generate(context.Background(), Request{Prompt: "hi"}); err != nil {
		t.Fatalf("generate: %v", err)
	}
	if got.URL.String() != "https://api.openai.com/v1/chat/completions" {
		t.Errorf("url = %s", got.URL)
	}
	if auth := got.Header.Get("Authorization"); auth != "Bearer test-key" {
		t.Errorf("Authorization = %q, want the configured key", auth)
	}
}

func TestCompatibleProviderRejectsHostedEndpointWithoutKey(t *testing.T) {
	_, err := NewCompatible(Config{Model: "m", BaseURL: "https://api.openai.com/v1", Timeout: time.Second})
	if err == nil || !strings.Contains(err.Error(), "api key") {
		t.Fatalf("expected a missing key error, got %v", err)
	}
}

func TestCompatibleProviderLoopbackWithoutKeySendsNoAuthHeader(t *testing.T) {
	requests := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests++
		if _, present := r.Header["Authorization"]; present {
			t.Errorf("unexpected Authorization header")
		}
		w.Write([]byte(`{"choices":[{"message":{"content":"ok"}}]}`))
	}))
	defer server.Close()

	p, err := NewCompatible(Config{Model: "m", BaseURL: server.URL, Timeout: time.Second})
	if err != nil {
		t.Fatalf("a loopback endpoint must not need a key: %v", err)
	}
	if _, err := p.Generate(context.Background(), Request{Prompt: "hi"}); err != nil {
		t.Fatalf("generate: %v", err)
	}
	if requests != 1 {
		t.Errorf("requests = %d, want 1", requests)
	}
}
