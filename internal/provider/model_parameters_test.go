package provider

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"reflect"
	"testing"
	"time"
)

// modelProviders lists the providers that call a model API directly, with a
// minimal successful response for each.
var modelProviders = []struct {
	name     string
	build    func(Config) (Provider, error)
	response string
}{
	{"openai-compatible", NewCompatible, `{"choices":[{"message":{"content":"ok"}}]}`},
	{"groq", NewGroq, `{"choices":[{"message":{"content":"ok"}}]}`},
	{"anthropic", NewAnthropic, `{"content":[{"type":"text","text":"ok"}]}`},
	{"ollama", NewOllama, `{"response":"ok","done":true}`},
}

// sentBody runs one request against a local server and returns the JSON body
// the provider sent.
func sentBody(t *testing.T, build func(Config) (Provider, error), response string, shape RequestShape) map[string]any {
	t.Helper()
	var body map[string]any
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Errorf("decode request: %v", err)
		}
		w.Write([]byte(response))
	}))
	defer server.Close()

	p, err := build(Config{Model: "m", BaseURL: server.URL, APIKey: "k", Timeout: time.Second, Request: shape})
	if err != nil {
		t.Fatalf("new provider: %v", err)
	}
	if _, err := p.Generate(context.Background(), Request{Prompt: "hello"}); err != nil {
		t.Fatalf("generate: %v", err)
	}
	return body
}

// sentTemperature reads the temperature from a request body. Ollama nests its
// sampling settings under options.
func sentTemperature(body map[string]any) (any, bool) {
	if options, ok := body["options"].(map[string]any); ok {
		value, present := options["temperature"]
		return value, present
	}
	value, present := body["temperature"]
	return value, present
}

func TestProvidersSendTemperatureOnlyWhenSet(t *testing.T) {
	for _, tc := range modelProviders {
		t.Run(tc.name, func(t *testing.T) {
			if value, present := sentTemperature(sentBody(t, tc.build, tc.response, RequestShape{})); present {
				t.Errorf("temperature = %v, want it absent when the suite does not set it", value)
			}
			// An explicit zero is a setting, not an absent value.
			zero := 0.0
			value, present := sentTemperature(sentBody(t, tc.build, tc.response, RequestShape{Temperature: &zero}))
			if !present || value != 0.0 {
				t.Errorf("temperature = %v (present %v), want an explicit 0", value, present)
			}
		})
	}
}

func TestProvidersSendMaxCompletionTokens(t *testing.T) {
	limit := 700
	for _, tc := range modelProviders[:2] {
		t.Run(tc.name, func(t *testing.T) {
			body := sentBody(t, tc.build, tc.response, RequestShape{MaxCompletionTokens: &limit})
			if body["max_completion_tokens"] != float64(700) {
				t.Errorf("max_completion_tokens = %v, want 700", body["max_completion_tokens"])
			}
			if value, present := body["max_tokens"]; present {
				t.Errorf("max_tokens = %v, want it absent: a reasoning model rejects it", value)
			}
		})
	}
}

func TestAnthropicProviderUsesStructuredOutputs(t *testing.T) {
	schema := map[string]any{
		"type":                 "object",
		"properties":           map[string]any{"label": map[string]any{"type": "string"}},
		"required":             []any{"label"},
		"additionalProperties": false,
	}
	body := sentBody(t, NewAnthropic, `{"content":[{"type":"text","text":"{\"label\":\"billing\"}"}]}`, RequestShape{ResponseSchema: schema})

	want := map[string]any{"format": map[string]any{"type": "json_schema", "schema": schema}}
	if !reflect.DeepEqual(body["output_config"], want) {
		t.Errorf("output_config = %v, want %v", body["output_config"], want)
	}
	for _, field := range []string{"tools", "tool_choice"} {
		if value, present := body[field]; present {
			t.Errorf("%s = %v, want it absent: current models reject forced tool use", field, value)
		}
	}
}
