package e2e

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// liveTarget is a real model to check. For the http provider, baseURL is the
// Ollama server behind a small local application.
type liveTarget struct {
	provider, model, baseURL, key string
}

var liveKeyNames = map[string]string{
	"anthropic":         "ANTHROPIC_API_KEY",
	"groq":              "GROQ_API_KEY",
	"openai-compatible": "OPENAI_API_KEY",
}

// TestLiveProvider sends at most two requests to a real model. The Live checks
// workflow runs it; without DRIFTGATE_LIVE_PROVIDER it is skipped.
func TestLiveProvider(t *testing.T) {
	target := liveTarget{
		provider: os.Getenv("DRIFTGATE_LIVE_PROVIDER"),
		model:    os.Getenv("DRIFTGATE_LIVE_MODEL"),
		baseURL:  os.Getenv("DRIFTGATE_LIVE_BASE_URL"),
	}
	if target.provider == "" {
		t.Skip("DRIFTGATE_LIVE_PROVIDER is not set")
	}
	if target.model == "" {
		t.Fatal("DRIFTGATE_LIVE_MODEL is not set")
	}
	if name := liveKeyNames[target.provider]; name != "" {
		if target.key = os.Getenv(name); target.key == "" {
			t.Fatalf("%s is not set", name)
		}
	}
	if err := checkLive(t, target); err != nil {
		t.Fatal(err)
	}
}

// checkLive checks a plain answer and, except for http, an answer that must
// follow a schema. Each is one request without retries.
func checkLive(t *testing.T, target liveTarget) error {
	t.Helper()
	limit := "max_tokens"
	if target.provider == "groq" || target.provider == "openai-compatible" {
		limit = "max_completion_tokens"
	}
	request := fmt.Sprintf("model: %q\nrequest:\n  system_prompt: You route support tickets.\n  %s: 2048\n", target.model, limit)
	if target.provider == "http" {
		app := newModelApp(t, target)
		request = fmt.Sprintf("http:\n  url: %q\n  body: {prompt: \"{{.Prompt}}\"}\n  response_pointer: /text\n", app.URL)
	}
	err := runLive(t, target, "plain answer", request,
		"Reply with the single word billing.",
		`{type: regex, value: "(?i)billing"}`)
	if target.provider == "http" {
		return err
	}
	schema := `{type: object, properties: {label: {type: string, enum: [billing, support]}}, required: [label], additionalProperties: false}`
	return errors.Join(err, runLive(t, target, "structured answer", request+"  response_schema: "+schema+"\n",
		"Label this ticket as billing or support: Please refund my last invoice.",
		"{type: json_schema, schema: "+schema+"}"))
}

func runLive(t *testing.T, target liveTarget, check, request, prompt, assertion string) error {
	t.Helper()
	dir := t.TempDir()
	put(t, dir, "suite.yaml", fmt.Sprintf(`version: 1
suite_id: live-check
provider: %s
timeout: 2m
max_requests: 1
retry: {max_retries: 0}
%stests:
  - id: live
    name: Live
    prompt: %q
    assertions: [%s]
`, target.provider, request, prompt, assertion))

	args := []string{"run", "suite.yaml", "--output", "run.json"}
	if target.baseURL != "" && target.provider != "http" {
		args = append(args, "--base-url", target.baseURL)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 150*time.Second)
	defer cancel()
	c := command(ctx, dir, args...)
	if name := liveKeyNames[target.provider]; name != "" {
		c.Env = append(c.Env, name+"="+target.key)
	}
	out, runErr := c.CombinedOutput()
	artifact, readErr := os.ReadFile(filepath.Join(dir, "run.json"))
	// This comes first, so a key is never printed with the output below.
	if target.key != "" && bytes.Contains(append(out, artifact...), []byte(target.key)) {
		return fmt.Errorf("%s, %s: the output or the report contains the API key", target.provider, check)
	}
	if runErr != nil {
		return fmt.Errorf("%s, %s: %w\n%s", target.provider, check, runErr, out)
	}
	if readErr != nil {
		return readErr
	}
	var report struct {
		ExecutionMode string `json:"execution_mode"`
		Target        struct {
			ActualModels []string `json:"actual_models"`
		} `json:"target"`
		Cases []struct {
			Samples []struct {
				TokensIn  *int `json:"tokens_in"`
				TokensOut *int `json:"tokens_out"`
			} `json:"samples"`
		} `json:"cases"`
	}
	if err := json.Unmarshal(artifact, &report); err != nil {
		return err
	}
	if report.ExecutionMode != "live" || len(report.Cases) != 1 || len(report.Cases[0].Samples) != 1 {
		return fmt.Errorf("%s, %s: the report does not show one live request", target.provider, check)
	}
	if target.provider == "http" {
		t.Logf("PASS %s, %s: application in front of %s", target.provider, check, target.model)
		return nil
	}
	sample := report.Cases[0].Samples[0]
	if sample.TokensIn == nil || sample.TokensOut == nil || *sample.TokensIn == 0 || *sample.TokensOut == 0 {
		return fmt.Errorf("%s, %s: the report has no token counts", target.provider, check)
	}
	t.Logf("PASS %s, %s: %s, %d tokens in, %d out", target.provider, check,
		strings.Join(report.Target.ActualModels, ", "), *sample.TokensIn, *sample.TokensOut)
	return nil
}

// newModelApp starts a small application that answers with an Ollama model.
func newModelApp(t *testing.T, target liveTarget) *httptest.Server {
	t.Helper()
	app := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			Prompt string `json:"prompt"`
		}
		if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
			http.Error(w, "bad request", http.StatusBadRequest)
			return
		}
		body, _ := json.Marshal(map[string]any{"model": target.model, "prompt": in.Prompt, "stream": false})
		answer, err := http.Post(target.baseURL+"/api/generate", "application/json", bytes.NewReader(body))
		if err != nil {
			http.Error(w, "model unavailable", http.StatusBadGateway)
			return
		}
		defer answer.Body.Close()
		var out struct {
			Response string `json:"response"`
		}
		if err := json.NewDecoder(answer.Body).Decode(&out); err != nil || answer.StatusCode != http.StatusOK {
			http.Error(w, "model failed", http.StatusBadGateway)
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]string{"text": out.Response})
	}))
	t.Cleanup(app.Close)
	return app
}

// TestLiveCheckAgainstStandIn proves the live check itself without a real model.
func TestLiveCheckAgainstStandIn(t *testing.T) {
	const key = "stand-in-key"
	var requests, tokens atomic.Int64
	var plain atomic.Value
	tokens.Store(5)
	plain.Store("billing")
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		tokens := tokens.Load()
		body, _ := io.ReadAll(r.Body)
		text := plain.Load().(string)
		if bytes.Contains(body, []byte("additionalProperties")) {
			text = `{"label":"billing"}`
		}
		sent := r.Header.Get("x-api-key") + strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
		var answer any
		switch r.URL.Path {
		case "/v1/messages", "/chat/completions":
			if sent != key {
				w.WriteHeader(http.StatusUnauthorized)
				return
			}
			answer = map[string]any{
				"model":   "m",
				"content": []any{map[string]string{"type": "text", "text": text}},
				"choices": []any{map[string]any{"message": map[string]string{"content": text}}},
				"usage":   map[string]int64{"input_tokens": tokens, "output_tokens": tokens, "prompt_tokens": tokens, "completion_tokens": tokens},
			}
		case "/api/generate":
			answer = map[string]any{"response": text, "done": true, "eval_count": tokens, "prompt_eval_count": tokens}
		default:
			w.WriteHeader(http.StatusNotFound)
			return
		}
		_ = json.NewEncoder(w).Encode(answer)
	}))
	defer server.Close()

	target := func(provider string) liveTarget {
		target := liveTarget{provider: provider, model: "m", baseURL: server.URL}
		if liveKeyNames[provider] != "" {
			target.key = key
		}
		return target
	}
	for provider, want := range map[string]int64{"anthropic": 2, "groq": 2, "openai-compatible": 2, "ollama": 2, "http": 1} {
		requests.Store(0)
		if err := checkLive(t, target(provider)); err != nil {
			t.Error(err)
		}
		if got := requests.Load(); got != want {
			t.Errorf("%s: %d requests, want %d", provider, got, want)
		}
	}

	wrongKey := target("anthropic")
	wrongKey.key = "wrong-key"
	requests.Store(0)
	if err := checkLive(t, wrongKey); err == nil || strings.Contains(err.Error(), wrongKey.key) {
		t.Errorf("rejected key: %v", err)
	}
	if got := requests.Load(); got != 2 {
		t.Errorf("rejected key: %d requests, want 2 without retries", got)
	}
	// The model name is in the report, so it stands in for a leaked key.
	leaked := target("ollama")
	leaked.key = "m"
	if err := checkLive(t, leaked); err == nil || !strings.Contains(err.Error(), "contains the API key") {
		t.Errorf("leaked key: %v", err)
	}
	tokens.Store(0)
	if err := checkLive(t, target("ollama")); err == nil || !strings.Contains(err.Error(), "no token counts") {
		t.Errorf("missing token counts: %v", err)
	}
	tokens.Store(5)
	plain.Store("no idea")
	for _, provider := range []string{"groq", "http"} {
		if err := checkLive(t, target(provider)); err == nil {
			t.Errorf("%s: a wrong answer passed", provider)
		}
	}
}
