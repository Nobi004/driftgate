package config

import (
	"strings"
	"testing"
)

const environmentSuite = `version: 1
suite_id: env
provider: openai-compatible
model: m
base_url: BASE
concurrency: 3
repeat: 2
max_requests: 50
tests:
  - id: a
    name: A
    prompt: hi
    assertions: [{type: contains, value: ok}]
`

func environmentSuitePath(t *testing.T, baseURL string) string {
	t.Helper()
	return writeSuite(t, strings.Replace(environmentSuite, "BASE", baseURL, 1))
}

func clearKeys(t *testing.T) {
	t.Helper()
	t.Setenv("OPENAI_API_KEY", "")
	t.Setenv("DRIFTGATE_API_KEY", "")
}

func TestResolveSuite_EmptyNumericEnvironmentIsUnset(t *testing.T) {
	for _, name := range []string{"REPEAT", "CONCURRENCY", "MAX_REQUESTS"} {
		t.Setenv("DRIFTGATE_"+name, "")
	}
	resolved, err := ResolveSuite(environmentSuitePath(t, "https://api.openai.com/v1"), ResolveOptions{})
	if err != nil {
		t.Fatalf("resolve: %v", err)
	}
	if resolved.Repeat != 2 || resolved.Concurrency != 3 || resolved.MaxRequests != 50 {
		t.Errorf("repeat=%d concurrency=%d max_requests=%d, want the suite values", resolved.Repeat, resolved.Concurrency, resolved.MaxRequests)
	}
}

func TestResolveSuite_InvalidNumericEnvironmentIsRejected(t *testing.T) {
	for _, name := range []string{"REPEAT", "CONCURRENCY", "MAX_REQUESTS"} {
		t.Run(name, func(t *testing.T) {
			t.Setenv("DRIFTGATE_"+name, "many")
			if _, err := ResolveSuite(environmentSuitePath(t, "https://api.openai.com/v1"), ResolveOptions{}); err == nil {
				t.Fatal("expected an invalid number to be rejected")
			}
		})
	}
}

func TestResolveSuite_LoopbackNeedsNoCredential(t *testing.T) {
	clearKeys(t)
	resolved, err := ResolveSuite(environmentSuitePath(t, "http://127.0.0.1:8080/v1"), ResolveOptions{RequireCredentials: true})
	if err != nil {
		t.Fatalf("a loopback endpoint must not need a key: %v", err)
	}
	if resolved.APIKey != "" || resolved.APIKeySource != "" {
		t.Errorf("key source = %q, want none", resolved.APIKeySource)
	}
}

func TestResolveSuite_HostedNeedsCredential(t *testing.T) {
	clearKeys(t)
	_, err := ResolveSuite(environmentSuitePath(t, "https://api.openai.com/v1"), ResolveOptions{RequireCredentials: true})
	if err == nil || !strings.Contains(err.Error(), "OPENAI_API_KEY") {
		t.Fatalf("expected an error naming OPENAI_API_KEY, got %v", err)
	}
}

func TestResolveSuite_MaxCompletionTokens(t *testing.T) {
	suite := func(provider, request string) string {
		text := strings.Replace(environmentSuite, "BASE", "https://api.openai.com/v1", 1)
		if provider != "openai-compatible" {
			text = strings.Replace(text, "base_url: https://api.openai.com/v1\n", "", 1)
			text = strings.Replace(text, "provider: openai-compatible", "provider: "+provider, 1)
		}
		return text + "request: " + request + "\n"
	}
	for _, provider := range []string{"openai-compatible", "groq"} {
		resolved, err := ResolveSuite(writeSuite(t, suite(provider, "{max_completion_tokens: 700}")), ResolveOptions{})
		if err != nil {
			t.Fatalf("%s: %v", provider, err)
		}
		if !resolved.RequestConfigured() {
			t.Errorf("%s: max_completion_tokens must count as a configured request", provider)
		}
	}

	rejected := map[string]string{
		"zero":            suite("groq", "{max_completion_tokens: 0}"),
		"both limits":     suite("groq", "{max_tokens: 5, max_completion_tokens: 5}"),
		"anthropic limit": suite("anthropic", "{max_completion_tokens: 5}"),
		"ollama limit":    suite("ollama", "{max_completion_tokens: 5}"),
	}
	for name, text := range rejected {
		t.Run(name, func(t *testing.T) {
			_, err := ResolveSuite(writeSuite(t, text), ResolveOptions{})
			if err == nil || strings.Contains(err.Error(), "unknown field") || !strings.Contains(err.Error(), "max_completion_tokens") {
				t.Fatalf("expected a max_completion_tokens error, got %v", err)
			}
		})
	}
}
