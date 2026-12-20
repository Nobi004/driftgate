package provider

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestCompatibleProvider(t *testing.T) {
	var sawAuth bool
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/chat/completions" {
			t.Fatalf("unexpected path %s", r.URL.Path)
		}
		sawAuth = r.Header.Get("Authorization") == "Bearer test-key"
		var body map[string]any
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Fatalf("decode request: %v", err)
		}
		if body["model"] != "test-model" {
			t.Fatalf("unexpected model %v", body["model"])
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		w.Write([]byte(`{"model":"actual-model","choices":[{"message":{"content":"hello"}}],"usage":{"prompt_tokens":3,"completion_tokens":4}}`))
	}))
	defer server.Close()

	p, err := NewCompatible(Config{Model: "test-model", BaseURL: server.URL + "/v1/", APIKey: "test-key", Timeout: time.Second})
	if err != nil {
		t.Fatalf("new compatible: %v", err)
	}
	resp, err := p.Generate(context.Background(), Request{Prompt: "Say hello"})
	if err != nil {
		t.Fatalf("generate: %v", err)
	}
	if !sawAuth {
		t.Fatal("expected auth header")
	}
	if resp.Text != "hello" || resp.Model != "actual-model" {
		t.Fatalf("unexpected response: %+v", resp)
	}
	if resp.TokensIn == nil || *resp.TokensIn != 3 || resp.TokensOut == nil || *resp.TokensOut != 4 {
		t.Fatalf("unexpected usage: %+v", resp)
	}
}

func TestHTTPProviderStructuredBodyAndPointer(t *testing.T) {
	t.Setenv("APP_TOKEN", "secret-token")
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			t.Fatalf("unexpected method %s", r.Method)
		}
		if r.Header.Get("Authorization") != "Bearer secret-token" {
			t.Fatalf("unexpected authorization header")
		}
		var body map[string]any
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Fatalf("decode request: %v", err)
		}
		if body["message"] != "hello" {
			t.Fatalf("prompt template was not rendered: %+v", body)
		}
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(`{"answer":"billing"}`))
	}))
	defer server.Close()

	p, err := NewHTTP(Config{
		Timeout: time.Second,
		HTTP: HTTPConfig{
			URL: server.URL,
			Headers: map[string]HTTPHeader{
				"Authorization": {Env: "APP_TOKEN", Prefix: "Bearer "},
			},
			AllowedHeaderEnvs: []string{"APP_TOKEN"},
			Body: map[string]any{
				"message": "{{.Prompt}}",
			},
			ResponsePointer: "/answer",
		},
	})
	if err != nil {
		t.Fatalf("new http: %v", err)
	}
	resp, err := p.Generate(context.Background(), Request{Prompt: "hello"})
	if err != nil {
		t.Fatalf("generate: %v", err)
	}
	if resp.Text != "billing" {
		t.Fatalf("unexpected text %q", resp.Text)
	}
}

func TestHTTPProviderRejectsRedirect(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "/elsewhere", http.StatusFound)
	}))
	defer server.Close()

	p, err := NewHTTP(Config{Timeout: time.Second, HTTP: HTTPConfig{URL: server.URL, Body: "x", ResponsePointer: ""}})
	if err != nil {
		t.Fatalf("new http: %v", err)
	}
	_, err = p.Generate(context.Background(), Request{Prompt: "hello"})
	if err == nil {
		t.Fatal("expected redirect response to be treated as an error")
	}
}
