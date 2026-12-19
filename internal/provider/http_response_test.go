package provider

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

// jsonServer serves a fixed body and returns the provider that points at it.
// An empty response pointer selects the whole document.
func jsonServer(t *testing.T, body string) (Provider, *httptest.Server) {
	t.Helper()
	return jsonServerWithPointer(t, body, "")
}

func jsonServerWithPointer(t *testing.T, body, pointer string) (Provider, *httptest.Server) {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		w.Write([]byte(body))
	}))
	t.Cleanup(server.Close)

	p, err := NewHTTP(Config{
		Timeout: time.Second,
		HTTP: HTTPConfig{
			URL:             server.URL,
			Body:            map[string]any{"message": "{{.Prompt}}"},
			ResponsePointer: pointer,
		},
	})
	if err != nil {
		t.Fatalf("new http: %v", err)
	}
	return p, server
}

func TestHTTPProviderSelectsObjectResponse(t *testing.T) {
	p, _ := jsonServer(t, `{"label":"billing","urgent":true}`)

	resp, err := p.Generate(context.Background(), Request{Prompt: "hello"})
	if err != nil {
		t.Fatalf("generate: %v", err)
	}
	// Object keys are emitted in sorted order so the text is deterministic.
	if resp.Text != `{"label":"billing","urgent":true}` {
		t.Errorf("text = %q", resp.Text)
	}
}

func TestHTTPProviderSelectsArrayResponse(t *testing.T) {
	p, _ := jsonServerWithPointer(t, `{"labels":["billing","support"]}`, "/labels")

	resp, err := p.Generate(context.Background(), Request{Prompt: "hello"})
	if err != nil {
		t.Fatalf("generate: %v", err)
	}
	if resp.Text != `["billing","support"]` {
		t.Errorf("text = %q", resp.Text)
	}
}

func TestHTTPProviderSelectsNullResponse(t *testing.T) {
	p, _ := jsonServerWithPointer(t, `{"result":null}`, "/result")

	resp, err := p.Generate(context.Background(), Request{Prompt: "hello"})
	if err != nil {
		t.Fatalf("generate: %v", err)
	}
	if resp.Text != "null" {
		t.Errorf("text = %q, want null", resp.Text)
	}
}

func TestHTTPProviderSelectsNumberAndBool(t *testing.T) {
	p, _ := jsonServer(t, `{"score":1.5,"passed":true}`)

	resp, err := p.Generate(context.Background(), Request{Prompt: "hello"})
	if err != nil {
		t.Fatalf("generate: %v", err)
	}
	if resp.Text != `{"passed":true,"score":1.5}` {
		t.Errorf("text = %q", resp.Text)
	}
}

func TestHTTPProviderObjectSerializationIsDeterministic(t *testing.T) {
	// The same logical object with a different key order must serialise
	// identically, otherwise a baseline would churn on wire ordering.
	first, _ := jsonServer(t, `{"a":1,"b":2,"c":3}`)
	second, _ := jsonServer(t, `{"c":3,"b":2,"a":1}`)

	firstResp, err := first.Generate(context.Background(), Request{Prompt: "x"})
	if err != nil {
		t.Fatalf("generate first: %v", err)
	}
	secondResp, err := second.Generate(context.Background(), Request{Prompt: "x"})
	if err != nil {
		t.Fatalf("generate second: %v", err)
	}
	if firstResp.Text != secondResp.Text {
		t.Errorf("text differs by key order: %q vs %q", firstResp.Text, secondResp.Text)
	}
}

func TestHTTPProviderStillReturnsStringUnchanged(t *testing.T) {
	p, _ := jsonServerWithPointer(t, `{"answer":"billing"}`, "/answer")

	resp, err := p.Generate(context.Background(), Request{Prompt: "hello"})
	if err != nil {
		t.Fatalf("generate: %v", err)
	}
	if resp.Text != "billing" {
		t.Errorf("text = %q, want the bare string", resp.Text)
	}
}

func TestHTTPProviderRejectsMissingPointerPath(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`{"other":"value"}`))
	}))
	defer server.Close()

	p, err := NewHTTP(Config{
		Timeout: time.Second,
		HTTP:    HTTPConfig{URL: server.URL, Body: "x", ResponsePointer: "/missing"},
	})
	if err != nil {
		t.Fatalf("new http: %v", err)
	}
	if _, err := p.Generate(context.Background(), Request{Prompt: "hello"}); err == nil {
		t.Fatal("expected an error for a missing pointer path")
	}
}

func TestHTTPProviderRejectsMalformedJSON(t *testing.T) {
	p, _ := jsonServer(t, `{"answer":`)

	if _, err := p.Generate(context.Background(), Request{Prompt: "hello"}); err == nil {
		t.Fatal("expected an error for malformed JSON")
	}
}

func TestHTTPProviderObjectResponseSupportsSchemaAssertion(t *testing.T) {
	// The serialised object must be valid JSON so a json_schema assertion can
	// evaluate it.
	p, _ := jsonServer(t, `{"label":"billing","urgent":true}`)

	resp, err := p.Generate(context.Background(), Request{Prompt: "hello"})
	if err != nil {
		t.Fatalf("generate: %v", err)
	}
	if resp.Text == "" {
		t.Fatal("expected a non-empty response")
	}
	if resp.Text[0] != '{' {
		t.Fatalf("expected a JSON object, got %q", resp.Text)
	}
}

func TestHTTPProviderEmptyPointerReturnsWholeDocument(t *testing.T) {
	p, _ := jsonServer(t, `{"label":"billing","nested":{"b":2,"a":1}}`)

	resp, err := p.Generate(context.Background(), Request{Prompt: "hello"})
	if err != nil {
		t.Fatalf("generate: %v", err)
	}
	if resp.Text != `{"label":"billing","nested":{"a":1,"b":2}}` {
		t.Errorf("text = %q", resp.Text)
	}
}

func TestHTTPProviderSelectsArrayIndex(t *testing.T) {
	p, _ := jsonServerWithPointer(t, `{"labels":["billing","support"]}`, "/labels/1")

	resp, err := p.Generate(context.Background(), Request{Prompt: "hello"})
	if err != nil {
		t.Fatalf("generate: %v", err)
	}
	if resp.Text != "support" {
		t.Errorf("text = %q, want support", resp.Text)
	}
}

func TestHTTPProviderRejectsArrayIndexOutOfRange(t *testing.T) {
	p, _ := jsonServerWithPointer(t, `{"labels":["billing"]}`, "/labels/5")

	if _, err := p.Generate(context.Background(), Request{Prompt: "hello"}); err == nil {
		t.Fatal("expected an error for an out-of-range index")
	}
}
