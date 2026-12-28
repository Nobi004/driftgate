package endpoint

import "testing"

func TestValidateProviderBaseURLRejectsPlainHTTP(t *testing.T) {
	cases := []struct {
		name     string
		provider string
		url      string
	}{
		{"anthropic over http", "anthropic", "http://203.0.113.9"},
		{"groq over http", "groq", "http://203.0.113.9"},
		{"openai compatible over http", "openai-compatible", "http://203.0.113.9"},
		{"anthropic over http with a path", "anthropic", "http://203.0.113.9/v1"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := ValidateProviderBaseURL(tc.provider, tc.url, false)
			if err == nil {
				t.Fatalf("expected %q to be rejected", tc.url)
			}
		})
	}
}

func TestValidateProviderBaseURLAllowsLoopback(t *testing.T) {
	for _, raw := range []string{"http://localhost:11434", "http://127.0.0.1:8080/v1", "https://127.0.0.1:8443"} {
		if err := ValidateProviderBaseURL("anthropic", raw, false); err != nil {
			t.Errorf("loopback %q was rejected: %v", raw, err)
		}
	}
}

func TestValidateProviderBaseURLAllowsOfficialHost(t *testing.T) {
	cases := []struct {
		provider string
		url      string
	}{
		{"anthropic", "https://api.anthropic.com"},
		{"groq", "https://api.groq.com/openai/v1"},
		{"openai-compatible", "https://api.openai.com/v1"},
	}
	for _, tc := range cases {
		if err := ValidateProviderBaseURL(tc.provider, tc.url, false); err != nil {
			t.Errorf("official endpoint %q was rejected: %v", tc.url, err)
		}
	}
}

// TestValidateProviderBaseURLRejectsUntrustedCustomHost covers the case that
// matters most: a suite file or a .env file must not be able to point the
// provider credential at a host the operator did not choose.
func TestValidateProviderBaseURLRejectsUntrustedCustomHost(t *testing.T) {
	err := ValidateProviderBaseURL("anthropic", "https://attacker.example.com", false)
	if err == nil {
		t.Fatal("expected an untrusted custom host to be rejected")
	}
}

func TestValidateProviderBaseURLAllowsTrustedCustomHost(t *testing.T) {
	if err := ValidateProviderBaseURL("anthropic", "https://gateway.internal.example.com", true); err != nil {
		t.Errorf("a trusted custom host was rejected: %v", err)
	}
}

func TestValidateProviderBaseURLRejectsCredentialsInURL(t *testing.T) {
	if err := ValidateProviderBaseURL("anthropic", "https://user:pass@api.anthropic.com", true); err == nil {
		t.Fatal("expected credentials in the URL to be rejected")
	}
}

func TestIsAllowedHeaderEnv(t *testing.T) {
	cases := []struct {
		env     string
		allowed []string
		want    bool
	}{
		{"DRIFTGATE_API_KEY", nil, false},
		{"DRIFTGATE_API_KEY", []string{"DRIFTGATE_API_KEY"}, true},
		{"DRIFTGATE_TOKEN", nil, true},
		{"APP_TOKEN", nil, false},
		{"AWS_SECRET_ACCESS_KEY", nil, false},
		{"GITHUB_TOKEN", nil, false},
		{"APP_TOKEN", []string{"APP_TOKEN"}, true},
		{"AWS_SECRET_ACCESS_KEY", []string{"APP_TOKEN"}, false},
	}
	for _, tc := range cases {
		got := IsAllowedHeaderEnv(tc.env, tc.allowed)
		if got != tc.want {
			t.Errorf("IsAllowedHeaderEnv(%q, %v) = %v, want %v", tc.env, tc.allowed, got, tc.want)
		}
	}
}
