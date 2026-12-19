package config

import (
	"strings"
	"testing"
)

func TestResolveSuite_ParsesRequestShape(t *testing.T) {
	path := writeSuite(t, `
version: 1
suite_id: request-suite
provider: openai-compatible
model: test-model
base_url: https://example.invalid/v1
request:
  system_prompt: "You are a classifier."
  temperature: 0.25
  max_tokens: 512
  seed: 7
  json_mode: true
  response_schema:
    type: object
    properties:
      label:
        type: string
tests:
  - id: one
    name: test one
    prompt: "hello"
    assertions:
      - type: contains
        value: "hello"
`)

	resolved, err := ResolveSuite(path, ResolveOptions{})
	if err != nil {
		t.Fatalf("resolve suite: %v", err)
	}
	if !resolved.RequestConfigured() {
		t.Fatal("expected the request shape to be reported as configured")
	}
	if resolved.Request.SystemPrompt != "You are a classifier." {
		t.Errorf("system prompt = %q", resolved.Request.SystemPrompt)
	}
	if resolved.Request.Temperature == nil || *resolved.Request.Temperature != 0.25 {
		t.Errorf("temperature = %v, want 0.25", resolved.Request.Temperature)
	}
	if resolved.Request.MaxTokens == nil || *resolved.Request.MaxTokens != 512 {
		t.Errorf("max tokens = %v, want 512", resolved.Request.MaxTokens)
	}
	if resolved.Request.Seed == nil || *resolved.Request.Seed != 7 {
		t.Errorf("seed = %v, want 7", resolved.Request.Seed)
	}
	if !resolved.Request.JSONMode {
		t.Error("json mode not parsed")
	}
	if resolved.Request.ResponseSchema["type"] != "object" {
		t.Errorf("response schema = %v", resolved.Request.ResponseSchema)
	}
}

func TestResolveSuite_NoRequestShapeIsNotConfigured(t *testing.T) {
	path := writeSuite(t, `
version: 1
suite_id: plain-suite
provider: openai-compatible
model: test-model
base_url: https://example.invalid/v1
tests:
  - id: one
    name: test one
    prompt: "hello"
    assertions:
      - type: contains
        value: "hello"
`)

	resolved, err := ResolveSuite(path, ResolveOptions{})
	if err != nil {
		t.Fatalf("resolve suite: %v", err)
	}
	if resolved.RequestConfigured() {
		t.Fatal("expected an unset request shape to report as not configured")
	}
}

func TestResolveSuite_RejectsInvalidRequestShape(t *testing.T) {
	cases := []struct {
		name    string
		block   string
		wantErr string
	}{
		{
			name:    "temperature too high",
			block:   "request:\n  temperature: 5",
			wantErr: "request.temperature",
		},
		{
			name:    "temperature negative",
			block:   "request:\n  temperature: -1",
			wantErr: "request.temperature",
		},
		{
			name:    "max tokens zero",
			block:   "request:\n  max_tokens: 0",
			wantErr: "request.max_tokens",
		},
		{
			name:    "negative seed",
			block:   "request:\n  seed: -3",
			wantErr: "request.seed",
		},
		{
			name:    "schema without type",
			block:   "request:\n  response_schema:\n    properties: {}",
			wantErr: "request.response_schema",
		},
		{
			name:    "schema with unsupported type",
			block:   "request:\n  response_schema:\n    type: tuple",
			wantErr: "request.response_schema",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			path := writeSuite(t, `
version: 1
suite_id: bad-request-suite
provider: openai-compatible
model: test-model
base_url: https://example.invalid/v1
`+tc.block+`
tests:
  - id: one
    name: test one
    prompt: "hello"
    assertions:
      - type: contains
        value: "hello"
`)

			_, err := ResolveSuite(path, ResolveOptions{})
			if err == nil {
				t.Fatal("expected an error")
			}
			if !strings.Contains(err.Error(), tc.wantErr) {
				t.Errorf("error = %q, want it to mention %q", err, tc.wantErr)
			}
		})
	}
}
