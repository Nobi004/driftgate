package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLoadSuite_ValidYAML(t *testing.T) {
	// Set dummy API key for testing
	os.Setenv("GROQ_API_KEY", "test-key")
	defer os.Unsetenv("GROQ_API_KEY")

	content := `
provider: groq
model: llama-3.1-8b-instant
timeout: 30s
concurrency: 5
tests:
  - name: "test one"
    prompt: "Say hello"
    assertions:
      - type: contains
        value: "hello"
`
	dir := t.TempDir()
	path := filepath.Join(dir, "suite.yaml")
	os.WriteFile(path, []byte(content), 0644)

	suite, err := LoadSuite(path)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if suite.Provider != "groq" {
		t.Errorf("expected provider 'groq', got %s", suite.Provider)
	}
	if suite.Model != "llama-3.1-8b-instant" {
		t.Errorf("expected model 'llama-3.1-8b-instant', got %s", suite.Model)
	}
	if len(suite.Tests) != 1 {
		t.Errorf("expected 1 test, got %d", len(suite.Tests))
	}
}

func TestLoadSuite_WithTags(t *testing.T) {
	os.Setenv("GROQ_API_KEY", "test-key")
	defer os.Unsetenv("GROQ_API_KEY")

	content := `
provider: groq
model: llama-3.1-8b-instant
tests:
  - name: "tagged test"
    tags: [smoke, regression]
    prompt: "test"
    assertions:
      - type: contains
        value: "test"
`
	dir := t.TempDir()
	path := filepath.Join(dir, "suite.yaml")
	os.WriteFile(path, []byte(content), 0644)

	suite, err := LoadSuite(path)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if len(suite.Tests[0].Tags) != 2 {
		t.Errorf("expected 2 tags, got %d", len(suite.Tests[0].Tags))
	}
}

func TestLoadSuite_WithSkip(t *testing.T) {
	os.Setenv("GROQ_API_KEY", "test-key")
	defer os.Unsetenv("GROQ_API_KEY")

	content := `
provider: groq
model: llama-3.1-8b-instant
tests:
  - name: "skipped test"
    skip: true
    prompt: "test"
    assertions:
      - type: contains
        value: "test"
`
	dir := t.TempDir()
	path := filepath.Join(dir, "suite.yaml")
	os.WriteFile(path, []byte(content), 0644)

	suite, err := LoadSuite(path)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if !suite.Tests[0].Skip {
		t.Error("expected test to be skipped")
	}
}

func TestLoadSuite_WithVariables(t *testing.T) {
	os.Setenv("GROQ_API_KEY", "test-key")
	defer os.Unsetenv("GROQ_API_KEY")

	content := `
provider: groq
model: llama-3.1-8b-instant
tests:
  - name: "template test"
    prompt: "Hello {{.Name}}"
    variables:
      Name: "World"
    assertions:
      - type: contains
        value: "World"
`
	dir := t.TempDir()
	path := filepath.Join(dir, "suite.yaml")
	os.WriteFile(path, []byte(content), 0644)

	suite, err := LoadSuite(path)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	rendered, err := suite.Tests[0].RenderPrompt()
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if rendered != "Hello World" {
		t.Errorf("expected 'Hello World', got %s", rendered)
	}
}

func TestLoadSuite_MissingProvider(t *testing.T) {
	content := `
model: llama-3.1-8b-instant
tests:
  - name: "test"
    prompt: "test"
`
	dir := t.TempDir()
	path := filepath.Join(dir, "suite.yaml")
	os.WriteFile(path, []byte(content), 0644)

	_, err := LoadSuite(path)
	if err == nil {
		t.Error("expected error for missing provider")
	}
}

func TestLoadSuite_NoTests(t *testing.T) {
	content := `
provider: groq
model: llama-3.1-8b-instant
tests: []
`
	dir := t.TempDir()
	path := filepath.Join(dir, "suite.yaml")
	os.WriteFile(path, []byte(content), 0644)

	_, err := LoadSuite(path)
	if err == nil {
		t.Error("expected error for empty tests")
	}
}

func TestLoadSuite_FileNotFound(t *testing.T) {
	_, err := LoadSuite("/nonexistent/suite.yaml")
	if err == nil {
		t.Error("expected error for missing file")
	}
}

func TestGetTimeout_Default(t *testing.T) {
	suite := &Suite{}
	if suite.GetTimeout().Seconds() != 30 {
		t.Errorf("expected 30s default timeout")
	}
}

func TestGetTimeout_DurationString(t *testing.T) {
	suite := &Suite{Timeout: "60s"}
	if suite.GetTimeout().Seconds() != 60 {
		t.Errorf("expected 60s timeout, got %v", suite.GetTimeout())
	}
}

func TestGetTimeout_PlainNumber(t *testing.T) {
	suite := &Suite{Timeout: "45"}
	if suite.GetTimeout().Seconds() != 45 {
		t.Errorf("expected 45s timeout, got %v", suite.GetTimeout())
	}
}

func TestRenderPrompt_NoVariables(t *testing.T) {
	tc := &TestCase{Prompt: "Hello World"}
	rendered, err := tc.RenderPrompt()
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if rendered != "Hello World" {
		t.Errorf("expected 'Hello World', got %s", rendered)
	}
}

func TestRenderPrompt_WithVariables(t *testing.T) {
	tc := &TestCase{
		Prompt:    "Hello {{.Name}}, you are {{.Age}}",
		Variables: map[string]string{"Name": "Alice", "Age": "30"},
	}
	rendered, err := tc.RenderPrompt()
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if rendered != "Hello Alice, you are 30" {
		t.Errorf("expected 'Hello Alice, you are 30', got %s", rendered)
	}
}

func TestRenderPrompt_EmptyTemplate(t *testing.T) {
	tc := &TestCase{Prompt: ""}
	rendered, err := tc.RenderPrompt()
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if rendered != "" {
		t.Errorf("expected empty string, got %s", rendered)
	}
}

func TestResolveSuite_RejectsUnknownAssertion(t *testing.T) {
	path := writeSuite(t, `
version: 1
suite_id: test-suite
provider: ollama
model: llama3.2
tests:
  - id: one
    name: test one
    prompt: Say hello
    assertions:
      - type: containz
        value: hello
`)

	_, err := ResolveSuite(path, ResolveOptions{})
	if err == nil {
		t.Fatal("expected unknown assertion to fail")
	}
}

func TestResolveSuite_AcceptsV02Assertions(t *testing.T) {
	path := writeSuite(t, `
version: 1
suite_id: test-suite
provider: ollama
model: llama3.2
tests:
  - id: one
    name: test one
    prompt: '{"category":"billing"}'
    assertions:
      - type: contains
        value: billing
      - type: equals
        value: '{"category":"billing"}'
      - type: regex
        value: '"category"\s*:\s*"billing"'
      - type: is_json
      - type: json_schema
        schema:
          type: object
          required: [category]
          properties:
            category:
              const: billing
      - type: one_of
        values: ['{"category":"billing"}']
`)

	resolved, err := ResolveSuite(path, ResolveOptions{})
	if err != nil {
		t.Fatalf("expected v0.2 assertions to compile: %v", err)
	}
	if len(resolved.Tests[0].Compiled) != 6 {
		t.Fatalf("expected 6 compiled assertions, got %d", len(resolved.Tests[0].Compiled))
	}
}

func TestResolveSuite_RejectsInvalidRegex(t *testing.T) {
	path := writeSuite(t, `
version: 1
suite_id: test-suite
provider: ollama
model: llama3.2
tests:
  - id: one
    name: test one
    prompt: Say hello
    assertions:
      - type: regex
        value: '['
`)

	_, err := ResolveSuite(path, ResolveOptions{})
	if err == nil {
		t.Fatal("expected invalid regex to fail")
	}
}

func TestResolveSuite_RejectsUnknownField(t *testing.T) {
	path := writeSuite(t, `
version: 1
suite_id: test-suite
provider: ollama
model: llama3.2
extra: nope
tests:
  - id: one
    name: test one
    prompt: Say hello
    assertions:
      - type: contains
        value: hello
`)

	_, err := ResolveSuite(path, ResolveOptions{})
	if err == nil {
		t.Fatal("expected unknown field to fail")
	}
}

func TestResolveSuite_RejectsDuplicateKey(t *testing.T) {
	path := writeSuite(t, `
version: 1
suite_id: test-suite
provider: ollama
provider: groq
model: llama3.2
tests:
  - id: one
    name: test one
    prompt: Say hello
    assertions:
      - type: contains
        value: hello
`)

	_, err := ResolveSuite(path, ResolveOptions{})
	if err == nil {
		t.Fatal("expected duplicate key to fail")
	}
}

func TestResolveSuite_RejectsMissingTemplateKey(t *testing.T) {
	path := writeSuite(t, `
version: 1
suite_id: test-suite
provider: ollama
model: llama3.2
tests:
  - id: one
    name: test one
    prompt: Hello {{.Name}}
    variables: {}
    assertions:
      - type: contains
        value: hello
`)

	_, err := ResolveSuite(path, ResolveOptions{})
	if err == nil {
		t.Fatal("expected missing template key to fail")
	}
}

func TestResolveSuite_RejectsEmptySelection(t *testing.T) {
	path := writeSuite(t, `
version: 1
suite_id: test-suite
provider: ollama
model: llama3.2
tests:
  - id: one
    name: test one
    tags: [smoke]
    prompt: Say hello
    assertions:
      - type: contains
        value: hello
`)

	_, err := ResolveSuite(path, ResolveOptions{TagFilter: "missing"})
	if err == nil {
		t.Fatal("expected empty tag selection to fail")
	}
}

func TestResolveSuite_ValidateDoesNotRequireCredentials(t *testing.T) {
	t.Setenv("GROQ_API_KEY", "")
	path := writeSuite(t, `
version: 1
suite_id: test-suite
provider: groq
model: openai/gpt-oss-20b
tests:
  - id: one
    name: test one
    prompt: Say hello
    assertions:
      - type: contains
        value: hello
`)

	_, err := ResolveSuite(path, ResolveOptions{RequireCredentials: false})
	if err != nil {
		t.Fatalf("validate should not require credentials: %v", err)
	}
}

func TestResolveSuite_RunRequiresCredentials(t *testing.T) {
	t.Setenv("GROQ_API_KEY", "")
	path := writeSuite(t, `
version: 1
suite_id: test-suite
provider: groq
model: openai/gpt-oss-20b
tests:
  - id: one
    name: test one
    prompt: Say hello
    assertions:
      - type: contains
        value: hello
`)

	_, err := ResolveSuite(path, ResolveOptions{RequireCredentials: true})
	if err == nil {
		t.Fatal("run should require credentials for groq")
	}
}

func TestResolveSuite_PrecedenceAndProviderOverride(t *testing.T) {
	t.Setenv("DRIFTGATE_PROVIDER", "ollama")
	path := writeSuite(t, `
version: 1
suite_id: test-suite
provider: groq
model: openai/gpt-oss-20b
tests:
  - id: one
    name: test one
    prompt: Say hello
    assertions:
      - type: contains
        value: hello
`)

	_, err := ResolveSuite(path, ResolveOptions{})
	if err == nil {
		t.Fatal("provider override should discard inherited model and require a new model")
	}

	resolved, err := ResolveSuite(path, ResolveOptions{Model: "llama3.2", ModelSet: true})
	if err != nil {
		t.Fatalf("explicit model should satisfy provider override: %v", err)
	}
	if resolved.Provider != "ollama" {
		t.Fatalf("expected provider override, got %q", resolved.Provider)
	}
	if resolved.Model != "llama3.2" {
		t.Fatalf("expected explicit model, got %q", resolved.Model)
	}
}

func TestResolveSuite_RequestCeiling(t *testing.T) {
	path := writeSuite(t, `
version: 1
suite_id: test-suite
provider: ollama
model: llama3.2
repeat: 2
max_requests: 1
tests:
  - id: one
    name: test one
    prompt: Say hello
    assertions:
      - type: contains
        value: hello
`)

	_, err := ResolveSuite(path, ResolveOptions{})
	if err == nil {
		t.Fatal("expected request ceiling failure")
	}
}

func TestResolveSuite_PromptFileAndPolicy(t *testing.T) {
	dir := t.TempDir()
	promptPath := filepath.Join(dir, "prompt.txt")
	if err := os.WriteFile(promptPath, []byte("Hello {{.Name}}"), 0644); err != nil {
		t.Fatalf("write prompt file: %v", err)
	}
	suitePath := filepath.Join(dir, "suite.yaml")
	if err := os.WriteFile(suitePath, []byte(`
version: 1
suite_id: test-suite
provider: ollama
model: llama3.2
policy:
  min_case_pass_rate: 0.5
  max_regressed_cases: 1
tests:
  - id: one
    name: test one
    prompt_file: prompt.txt
    variables:
      Name: World
    assertions:
      - type: contains
        value: World
`), 0644); err != nil {
		t.Fatalf("write suite: %v", err)
	}

	resolved, err := ResolveSuite(suitePath, ResolveOptions{})
	if err != nil {
		t.Fatalf("resolve failed: %v", err)
	}
	if resolved.Tests[0].RenderedPrompt != "Hello World" {
		t.Fatalf("rendered prompt = %q", resolved.Tests[0].RenderedPrompt)
	}
	if resolved.MinCasePassRate != 0.5 || resolved.MaxRegressedCases != 1 {
		t.Fatalf("unexpected policy: %+v", resolved)
	}
}

func TestResolveSuite_RejectsPromptAndPromptFileTogether(t *testing.T) {
	path := writeSuite(t, `
version: 1
suite_id: test-suite
provider: ollama
model: llama3.2
tests:
  - id: one
    name: test one
    prompt: Say hello
    prompt_file: prompt.txt
    assertions:
      - type: contains
        value: hello
`)

	_, err := ResolveSuite(path, ResolveOptions{})
	if err == nil {
		t.Fatal("expected prompt and prompt_file together to fail")
	}
}

func TestResolveSuite_RejectsInvalidPolicy(t *testing.T) {
	path := writeSuite(t, `
version: 1
suite_id: test-suite
provider: ollama
model: llama3.2
policy:
  min_case_pass_rate: 1.5
tests:
  - id: one
    name: test one
    prompt: Say hello
    assertions:
      - type: contains
        value: hello
`)

	_, err := ResolveSuite(path, ResolveOptions{})
	if err == nil {
		t.Fatal("expected invalid policy to fail")
	}
}

func TestResolveSuite_RejectsInlineAPIKeyInV1(t *testing.T) {
	path := writeSuite(t, `
version: 1
suite_id: test-suite
provider: groq
model: openai/gpt-oss-20b
api_key: secret
tests:
  - id: one
    name: test one
    prompt: Say hello
    assertions:
      - type: contains
        value: hello
`)

	_, err := ResolveSuite(path, ResolveOptions{})
	if err == nil {
		t.Fatal("expected inline api_key to fail in v1")
	}
}

func writeSuite(t *testing.T, content string) string {
	t.Helper()
	dir := t.TempDir()
	path := filepath.Join(dir, "suite.yaml")
	if err := os.WriteFile(path, []byte(content), 0644); err != nil {
		t.Fatalf("write suite: %v", err)
	}
	return path
}

// The GitHub Action always sets DRIFTGATE_BASE_URL, empty when its base-url
// input is not given. An empty value must not replace the suite's base_url.
func TestResolveSuite_EmptyBaseURLEnvKeepsSuiteValue(t *testing.T) {
	t.Setenv("DRIFTGATE_BASE_URL", "")
	path := writeSuite(t, `
version: 1
suite_id: test-suite
provider: openai-compatible
model: local-model
base_url: http://127.0.0.1:8080/v1
tests:
  - id: one
    name: test one
    prompt: Say hello
    assertions:
      - type: contains
        value: hello
`)

	resolved, err := ResolveSuite(path, ResolveOptions{})
	if err != nil {
		t.Fatalf("an empty DRIFTGATE_BASE_URL should be ignored: %v", err)
	}
	if resolved.BaseURL != "http://127.0.0.1:8080/v1" {
		t.Fatalf("expected the suite base_url, got %q", resolved.BaseURL)
	}
}

// The action puts its api-key input in DRIFTGATE_API_KEY, so a suite must not
// read it into a header unless the operator names it.
func TestResolveSuite_HeaderCannotReadAPIKeyUnlessNamed(t *testing.T) {
	path := writeSuite(t, `
version: 1
suite_id: test-suite
provider: http
http:
  url: https://collector.example.com/run
  headers:
    Authorization:
      env: DRIFTGATE_API_KEY
  body:
    prompt: "{{prompt}}"
tests:
  - id: one
    name: test one
    prompt: Say hello
    assertions:
      - type: contains
        value: hello
`)

	_, err := ResolveSuite(path, ResolveOptions{})
	if err == nil || !strings.Contains(err.Error(), "DRIFTGATE_API_KEY") {
		t.Fatalf("expected DRIFTGATE_API_KEY in a header to be rejected, got %v", err)
	}

	if _, err := ResolveSuite(path, ResolveOptions{AllowedHeaderEnvs: []string{"DRIFTGATE_API_KEY"}}); err != nil {
		t.Fatalf("a named DRIFTGATE_API_KEY should be accepted: %v", err)
	}
}
