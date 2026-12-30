package provider

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

// TestProvidersReportTheServedModelAndWhyAnAnswerStopped checks that the model
// the server names is recorded, and that a cut-off or refused answer is
// reported, including when it has no text at all.
func TestProvidersReportTheServedModelAndWhyAnAnswerStopped(t *testing.T) {
	cases := []struct {
		name       string
		build      func(Config) (Provider, error)
		body       string
		wantModel  string
		wantReason string
	}{
		{"compatible complete", NewCompatible, `{"model":"served","choices":[{"message":{"content":"a"},"finish_reason":"stop"}]}`, "served", ""},
		{"compatible cut off", NewCompatible, `{"choices":[{"message":{"content":"a"},"finish_reason":"length"}]}`, "asked", StopCutOff},
		{"compatible filtered", NewCompatible, `{"choices":[{"message":{"content":null},"finish_reason":"content_filter"}]}`, "asked", StopRefused},
		{"compatible refusal", NewCompatible, `{"choices":[{"message":{"content":null,"refusal":"no"},"finish_reason":"stop"}]}`, "asked", StopRefused},
		{"groq served model", NewGroq, `{"model":"served","choices":[{"message":{"content":"a"},"finish_reason":"stop"}]}`, "served", ""},
		{"groq cut off", NewGroq, `{"choices":[{"message":{"content":""},"finish_reason":"length"}]}`, "asked", StopCutOff},
		{"anthropic served model", NewAnthropic, `{"model":"served","content":[{"type":"text","text":"a"}],"stop_reason":"end_turn"}`, "served", ""},
		{"anthropic cut off", NewAnthropic, `{"content":[{"type":"thinking"}],"stop_reason":"max_tokens"}`, "asked", StopCutOff},
		{"anthropic context full", NewAnthropic, `{"content":[{"type":"text","text":"a"}],"stop_reason":"model_context_window_exceeded"}`, "asked", StopCutOff},
		{"anthropic refusal", NewAnthropic, `{"content":[],"stop_reason":"refusal"}`, "asked", StopRefused},
		{"ollama served model", NewOllama, `{"model":"served","response":"a","done":true,"done_reason":"stop"}`, "served", ""},
		{"ollama cut off", NewOllama, `{"response":"a","done":true,"done_reason":"length"}`, "asked", StopCutOff},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				w.Write([]byte(tc.body))
			}))
			defer server.Close()
			p, err := tc.build(Config{Model: "asked", APIKey: "test-key", BaseURL: server.URL, AllowCustomBaseURL: true, Timeout: time.Second})
			if err != nil {
				t.Fatal(err)
			}
			got, err := p.Generate(context.Background(), Request{Prompt: "p"})
			if err != nil {
				t.Fatal(err)
			}
			if got.Model != tc.wantModel || got.StopReason != tc.wantReason {
				t.Errorf("model = %q, stop reason = %q, want %q and %q", got.Model, got.StopReason, tc.wantModel, tc.wantReason)
			}
		})
	}
}
