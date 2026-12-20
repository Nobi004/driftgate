package config

import (
	"strings"
	"testing"
)

// TestResolveSuiteRejectsUnknownFieldsInNestedBlocks covers the fields that
// used to be accepted and then ignored.
//
// The http, retry and policy blocks were skipped by the field check, so a
// typo inside them passed validation and the suite ran with the default
// behaviour instead of the behaviour the author wrote.
func TestResolveSuiteRejectsUnknownFieldsInNestedBlocks(t *testing.T) {
	cases := []struct {
		name    string
		content string
		wantErr string
	}{
		{
			name: "typo in http block",
			content: `
version: 1
suite_id: strict-suite
provider: http
http:
  url: https://example.invalid/hook
  respone_pointer: /answer
  body:
    message: "hello"
tests:
  - id: one
    name: test one
    prompt: "hello"
    assertions:
      - type: contains
        value: "hello"
`,
			wantErr: "unknown field",
		},
		{
			name: "typo in retry block",
			content: `
version: 1
suite_id: strict-suite
provider: http
retry:
  max_retry: 2
http:
  url: https://example.invalid/hook
  body:
    message: "hello"
tests:
  - id: one
    name: test one
    prompt: "hello"
    assertions:
      - type: contains
        value: "hello"
`,
			wantErr: "unknown field",
		},
		{
			name: "typo in policy block",
			content: `
version: 1
suite_id: strict-suite
provider: http
policy:
  min_pass_rate: 0.5
http:
  url: https://example.invalid/hook
  body:
    message: "hello"
tests:
  - id: one
    name: test one
    prompt: "hello"
    assertions:
      - type: contains
        value: "hello"
`,
			wantErr: "unknown field",
		},
		{
			name: "typo in http headers block",
			content: `
version: 1
suite_id: strict-suite
provider: http
http:
  url: https://example.invalid/hook
  body:
    message: "hello"
  headers:
    Authorization:
      env: DRIFTGATE_TOKEN
      prefixes: "Bearer "
tests:
  - id: one
    name: test one
    prompt: "hello"
    assertions:
      - type: contains
        value: "hello"
`,
			wantErr: "unknown field",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			path := writeSuite(t, tc.content)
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

// TestResolveSuiteRejectsUnsupportedAssertionFields covers the assertion
// fields that used to be accepted and then ignored.
//
// A suite that set negate on a one_of assertion expected the assertion to
// fail when the output was wrong, and it passed instead.
func TestResolveSuiteRejectsUnsupportedAssertionFields(t *testing.T) {
	cases := []struct {
		name    string
		content string
		wantErr string
	}{
		{
			name: "case_sensitive on is_json",
			content: `
version: 1
suite_id: strict-suite
provider: http
http:
  url: https://example.invalid/hook
  body:
    message: "hello"
tests:
  - id: one
    name: test one
    prompt: "hello"
    assertions:
      - type: is_json
        case_sensitive: true
`,
			wantErr: "case_sensitive",
		},
		{
			name: "case_sensitive on json_schema",
			content: `
version: 1
suite_id: strict-suite
provider: http
http:
  url: https://example.invalid/hook
  body:
    message: "hello"
tests:
  - id: one
    name: test one
    prompt: "hello"
    assertions:
      - type: json_schema
        case_sensitive: true
        schema:
          type: object
`,
			wantErr: "case_sensitive",
		},
		{
			name: "max on contains",
			content: `
version: 1
suite_id: strict-suite
provider: http
http:
  url: https://example.invalid/hook
  body:
    message: "hello"
tests:
  - id: one
    name: test one
    prompt: "hello"
    assertions:
      - type: contains
        value: "hello"
        max: 10
`,
			wantErr: "max",
		},
		{
			name: "max on one_of",
			content: `
version: 1
suite_id: strict-suite
provider: http
http:
  url: https://example.invalid/hook
  body:
    message: "hello"
tests:
  - id: one
    name: test one
    prompt: "hello"
    assertions:
      - type: one_of
        values: ["a", "b"]
        max: 10
`,
			wantErr: "max",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			path := writeSuite(t, tc.content)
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

// TestResolveSuiteAcceptsSupportedAssertionFields checks that the fields that
// are now supported still validate.
func TestResolveSuiteAcceptsSupportedAssertionFields(t *testing.T) {
	path := writeSuite(t, `
version: 1
suite_id: strict-suite
provider: http
http:
  url: https://example.invalid/hook
  response_pointer: /answer
  body:
    message: "hello"
retry:
  max_retries: 2
policy:
  min_case_pass_rate: 0.5
  max_regressed_cases: 1
tests:
  - id: one
    name: test one
    prompt: "hello"
    assertions:
      - type: one_of
        values: ["a", "b"]
        negate: true
        case_sensitive: false
      - type: equals
        value: "hello"
        case_sensitive: true
`)
	if _, err := ResolveSuite(path, ResolveOptions{}); err != nil {
		t.Fatalf("expected the suite to validate: %v", err)
	}
}
