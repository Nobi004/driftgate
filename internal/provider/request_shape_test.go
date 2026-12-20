package provider

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestCompatibleProviderHonoursRequestShape(t *testing.T) {
	var body map[string]any
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Errorf("decode request: %v", err)
		}
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(`{"model":"m","choices":[{"message":{"content":"ok"}}]}`))
	}))
	defer server.Close()

	temp := 0.25
	maxTokens := 512
	seed := 7
	p, err := NewCompatible(Config{
		Model:   "m",
		BaseURL: server.URL + "/v1/",
		APIKey:  "k",
		Timeout: time.Second,
		Request: RequestShape{
			SystemPrompt: "You are a classifier.",
			Temperature:  &temp,
			MaxTokens:    &maxTokens,
			Seed:         &seed,
			JSONMode:     true,
		},
	})
	if err != nil {
		t.Fatalf("new compatible: %v", err)
	}
	if _, err := p.Generate(context.Background(), Request{Prompt: "hello"}); err != nil {
		t.Fatalf("generate: %v", err)
	}

	if got := body["temperature"]; got != 0.25 {
		t.Errorf("temperature = %v, want 0.25", got)
	}
	if got := body["max_tokens"]; got != float64(512) {
		t.Errorf("max_tokens = %v, want 512", got)
	}
	if got := body["seed"]; got != float64(7) {
		t.Errorf("seed = %v, want 7", got)
	}
	if _, ok := body["response_format"]; !ok {
		t.Error("expected response_format for json mode")
	}

	messages, ok := body["messages"].([]any)
	if !ok || len(messages) != 2 {
		t.Fatalf("expected a system and user message, got %v", body["messages"])
	}
	first := messages[0].(map[string]any)
	if first["role"] != "system" || first["content"] != "You are a classifier." {
		t.Errorf("system message not sent correctly: %v", first)
	}
}

func TestCompatibleProviderSendsResponseSchema(t *testing.T) {
	var body map[string]any
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Errorf("decode request: %v", err)
		}
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(`{"model":"m","choices":[{"message":{"content":"ok"}}]}`))
	}))
	defer server.Close()

	p, err := NewCompatible(Config{
		Model:   "m",
		BaseURL: server.URL + "/v1/",
		APIKey:  "k",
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
		t.Fatalf("new compatible: %v", err)
	}
	if _, err := p.Generate(context.Background(), Request{Prompt: "hello"}); err != nil {
		t.Fatalf("generate: %v", err)
	}

	format, ok := body["response_format"].(map[string]any)
	if !ok {
		t.Fatalf("expected response_format, got %v", body["response_format"])
	}
	if format["type"] != "json_schema" {
		t.Errorf("response_format.type = %v, want json_schema", format["type"])
	}
}

func TestCompatibleProviderOmitsRequestFieldsWhenUnset(t *testing.T) {
	var body map[string]any
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Errorf("decode request: %v", err)
		}
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(`{"model":"m","choices":[{"message":{"content":"ok"}}]}`))
	}))
	defer server.Close()

	p, err := NewCompatible(Config{
		Model:   "m",
		BaseURL: server.URL + "/v1/",
		APIKey:  "k",
		Timeout: time.Second,
	})
	if err != nil {
		t.Fatalf("new compatible: %v", err)
	}
	if _, err := p.Generate(context.Background(), Request{Prompt: "hello"}); err != nil {
		t.Fatalf("generate: %v", err)
	}

	for _, field := range []string{"max_tokens", "seed", "response_format", "system"} {
		if _, present := body[field]; present {
			t.Errorf("unexpected %s in a default request: %v", field, body)
		}
	}
	// Every provider uses the same default temperature so that a baseline
	// recorded against one provider behaves like a baseline against another.
	if got := body["temperature"]; got != 0.0 {
		t.Errorf("temperature = %v, want 0", got)
	}
}

func TestOllamaProviderHonoursRequestShape(t *testing.T) {
	var body map[string]any
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Errorf("decode request: %v", err)
		}
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(`{"model":"m","response":"ok","prompt_eval_count":3,"eval_count":4}`))
	}))
	defer server.Close()

	temp := 0.5
	maxTokens := 256
	p, err := NewOllama(Config{
		Model:   "m",
		BaseURL: server.URL,
		Timeout: time.Second,
		Request: RequestShape{
			SystemPrompt: "Be terse.",
			Temperature:  &temp,
			MaxTokens:    &maxTokens,
			JSONMode:     true,
		},
	})
	if err != nil {
		t.Fatalf("new ollama: %v", err)
	}
	if _, err := p.Generate(context.Background(), Request{Prompt: "hello"}); err != nil {
		t.Fatalf("generate: %v", err)
	}

	options, ok := body["options"].(map[string]any)
	if !ok {
		t.Fatalf("expected options, got %v", body["options"])
	}
	if options["temperature"] != 0.5 {
		t.Errorf("temperature = %v, want 0.5", options["temperature"])
	}
	if options["num_predict"] != float64(256) {
		t.Errorf("num_predict = %v, want 256", options["num_predict"])
	}
	if body["format"] != "json" {
		t.Errorf("format = %v, want json", body["format"])
	}
	system, _ := body["system"].(string)
	if system != "Be terse." {
		t.Errorf("system = %q, want the configured system prompt", system)
	}
	prompt, _ := body["prompt"].(string)
	if prompt != "hello" {
		t.Errorf("prompt = %q, want the user prompt unchanged", prompt)
	}
}

func TestAnthropicProviderHonoursRequestShape(t *testing.T) {
	var body map[string]any
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Errorf("decode request: %v", err)
		}
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(`{"model":"m","content":[{"type":"text","text":"ok"}],"usage":{"input_tokens":1,"output_tokens":2}}`))
	}))
	defer server.Close()

	temp := 0.1
	maxTokens := 99
	p, err := NewAnthropic(Config{
		Model:   "m",
		BaseURL: server.URL,
		APIKey:  "k",
		Timeout: time.Second,
		Request: RequestShape{
			SystemPrompt: "Classify the ticket.",
			Temperature:  &temp,
			MaxTokens:    &maxTokens,
		},
	})
	if err != nil {
		t.Fatalf("new anthropic: %v", err)
	}
	if _, err := p.Generate(context.Background(), Request{Prompt: "hello"}); err != nil {
		t.Fatalf("generate: %v", err)
	}

	if body["system"] != "Classify the ticket." {
		t.Errorf("system = %v, want the configured system prompt", body["system"])
	}
	if body["temperature"] != 0.1 {
		t.Errorf("temperature = %v, want 0.1", body["temperature"])
	}
	if body["max_tokens"] != float64(99) {
		t.Errorf("max_tokens = %v, want 99", body["max_tokens"])
	}
}

func TestGroqProviderHonoursRequestShape(t *testing.T) {
	var body map[string]any
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Errorf("decode request: %v", err)
		}
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(`{"model":"m","choices":[{"message":{"content":"ok"}}]}`))
	}))
	defer server.Close()

	temp := 0.3
	maxTokens := 64
	p, err := NewGroq(Config{
		Model:   "m",
		BaseURL: server.URL,
		APIKey:  "k",
		Timeout: time.Second,
		Request: RequestShape{
			SystemPrompt: "Route the ticket.",
			Temperature:  &temp,
			MaxTokens:    &maxTokens,
			ResponseSchema: map[string]any{
				"type": "object",
			},
		},
	})
	if err != nil {
		t.Fatalf("new groq: %v", err)
	}
	if _, err := p.Generate(context.Background(), Request{Prompt: "hello"}); err != nil {
		t.Fatalf("generate: %v", err)
	}

	if body["temperature"] != 0.3 {
		t.Errorf("temperature = %v, want 0.3", body["temperature"])
	}
	if body["max_tokens"] != float64(64) {
		t.Errorf("max_tokens = %v, want 64", body["max_tokens"])
	}
	format, ok := body["response_format"].(map[string]any)
	if !ok || format["type"] != "json_schema" {
		t.Errorf("expected a json_schema response_format, got %v", body["response_format"])
	}
	messages, _ := body["messages"].([]any)
	if len(messages) != 2 {
		t.Fatalf("expected system and user messages, got %v", body["messages"])
	}
}
