package config

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"text/template"
	"time"

	"github.com/nobi004/baseplumb/internal/assertion"
	"github.com/nobi004/baseplumb/internal/endpoint"
	"github.com/nobi004/baseplumb/internal/safefile"
	"gopkg.in/yaml.v3"
)

const (
	DefaultSuitePath   = ".baseplumb/suite.yaml"
	DefaultTimeout     = 30 * time.Second
	DefaultConcurrency = 5
	DefaultRepeat      = 1
	DefaultMaxRequests = 1000
	MaxTimeout         = 10 * time.Minute
	MaxConcurrency     = 64
	MaxRepeat          = 20
)

var idPattern = regexp.MustCompile(`^[A-Za-z0-9._-]{1,100}$`)

type ValidationError struct {
	Err error
}

func (e ValidationError) Error() string {
	return e.Err.Error()
}

func (e ValidationError) Unwrap() error {
	return e.Err
}

func IsValidationError(err error) bool {
	var validationErr ValidationError
	return errors.As(err, &validationErr)
}

// Suite represents a test suite configuration.
type Suite struct {
	Version     int           `yaml:"version"`
	SuiteID     string        `yaml:"suite_id"`
	Provider    string        `yaml:"provider"`
	Model       string        `yaml:"model"`
	BaseURL     string        `yaml:"base_url"`
	Timeout     string        `yaml:"timeout"`
	Concurrency int           `yaml:"concurrency"`
	Repeat      int           `yaml:"repeat"`
	MaxRequests int           `yaml:"max_requests"`
	Retry       RetryConfig   `yaml:"retry"`
	Policy      PolicyConfig  `yaml:"policy"`
	APIKeyEnv   string        `yaml:"api_key_env"`
	HTTP        HTTPConfig    `yaml:"http"`
	Request     RequestConfig `yaml:"request"`
	Tests       []TestCase    `yaml:"tests"`
	sourcePath  string        `yaml:"-"`
	warnings    []string      `yaml:"-"`
	legacy      bool          `yaml:"-"`
}

type TestCase struct {
	ID         string            `yaml:"id"`
	Name       string            `yaml:"name"`
	Tags       []string          `yaml:"tags"`
	Prompt     string            `yaml:"prompt"`
	PromptFile string            `yaml:"prompt_file"`
	Variables  map[string]string `yaml:"variables"`
	Assertions []AssertionConfig `yaml:"assertions"`
	Skip       bool              `yaml:"skip"`
}

type AssertionConfig struct {
	Type  string `yaml:"type"`
	Value string `yaml:"value,omitempty"`
	// CaseSensitive is a pointer so that an unset field can be told apart
	// from an explicit false. The assertion default is case sensitive.
	CaseSensitive *bool    `yaml:"case_sensitive,omitempty"`
	Negate        bool     `yaml:"negate,omitempty"`
	Schema        any      `yaml:"schema,omitempty"`
	Max           int      `yaml:"max,omitempty"`
	Values        []string `yaml:"values,omitempty"`
	SchemaFile    string   `yaml:"schema_file,omitempty"`
}

type HTTPConfig struct {
	URL             string                `yaml:"url"`
	Headers         map[string]HTTPHeader `yaml:"headers"`
	Body            any                   `yaml:"body"`
	ResponsePointer string                `yaml:"response_pointer"`
}

// RequestConfig controls the payload sent to the provider. It lets a suite
// reproduce the request the application under test actually makes.
type RequestConfig struct {
	SystemPrompt string   `yaml:"system_prompt"`
	Temperature  *float64 `yaml:"temperature"`
	MaxTokens    *int     `yaml:"max_tokens"`
	// MaxCompletionTokens is the limit OpenAI reasoning models accept instead
	// of max_tokens.
	MaxCompletionTokens *int           `yaml:"max_completion_tokens"`
	Seed                *int           `yaml:"seed"`
	JSONMode            bool           `yaml:"json_mode"`
	ResponseSchema      map[string]any `yaml:"response_schema"`
}

type HTTPHeader struct {
	Env    string `yaml:"env"`
	Prefix string `yaml:"prefix"`
}

type RetryConfig struct {
	MaxRetries *int `yaml:"max_retries"`
}

type PolicyConfig struct {
	MinCasePassRate   *float64 `yaml:"min_case_pass_rate"`
	MaxRegressedCases *int     `yaml:"max_regressed_cases"`
}

type ResolveOptions struct {
	TagFilter           string
	Provider            string
	ProviderSet         bool
	Model               string
	ModelSet            bool
	BaseURL             string
	BaseURLSet          bool
	BaseURLTrusted      bool
	Timeout             string
	TimeoutSet          bool
	Concurrency         int
	ConcurrencySet      bool
	Repeat              int
	RepeatSet           bool
	MaxRequests         int
	MaxRequestsSet      bool
	RequireCredentials  bool
	AllowEmptySelection bool
	// AllowedHeaderEnvs names the environment variables a suite may read into
	// an outbound request header.
	AllowedHeaderEnvs []string
}

type ResolvedSuite struct {
	Version           int
	SuiteID           string
	Provider          string
	Model             string
	BaseURL           string
	Timeout           time.Duration
	Concurrency       int
	Repeat            int
	MaxRequests       int
	MaxRetries        int
	MinCasePassRate   float64
	MaxRegressedCases int
	APIKey            string
	// BaseURLTrusted reports whether the base URL came from a trusted source:
	// a command line flag or an action input. A base URL that came from the
	// suite file, from a .env file or from an environment variable is not
	// trusted, because all three can be written by whoever opens a pull
	// request. Only a trusted base URL may point a provider credential at a
	// host other than the provider's official one.
	BaseURLTrusted bool
	// APIKeySource names the environment variable the provider credential was
	// read from. It is recorded so a provider failure can point at the right
	// variable. The credential value itself is never exposed.
	APIKeySource string
	HTTP         HTTPConfig
	Request      RequestConfig
	Tests        []ResolvedTest
	Skipped      []ResolvedTest
	Filtered     int
	Warnings     []string
	SourcePath   string
}

// RequestConfigured reports whether the suite overrides the provider's request
// shape. When it does not, the run keeps the provider defaults.
func (s *ResolvedSuite) RequestConfigured() bool {
	r := s.Request
	return r.SystemPrompt != "" || r.Temperature != nil || r.MaxTokens != nil ||
		r.MaxCompletionTokens != nil || r.Seed != nil || r.JSONMode || len(r.ResponseSchema) > 0
}

type ResolvedTest struct {
	ID             string
	Name           string
	Tags           []string
	Prompt         string
	PromptFile     string
	RenderedPrompt string
	Assertions     []AssertionConfig
	Compiled       []assertion.Assertion
	Skip           bool
}

func (s *Suite) GetTimeout() time.Duration {
	d, err := parseDurationOrSeconds(s.Timeout, DefaultTimeout)
	if err != nil {
		return DefaultTimeout
	}
	return d
}

func (s *Suite) Validate() error {
	_, err := validateSuite(s, ResolveOptions{})
	return err
}

func (tc *TestCase) RenderPrompt() (string, error) {
	return renderPrompt(tc.Prompt, tc.Variables)
}

func LoadSuite(path string) (*Suite, error) {
	suite, err := loadRawSuite(path)
	if err != nil {
		return nil, err
	}
	if _, err := validateSuite(suite, ResolveOptions{AllowEmptySelection: true}); err != nil {
		return nil, err
	}
	return suite, nil
}

func ResolveSuite(path string, opts ResolveOptions) (*ResolvedSuite, error) {
	suite, err := loadRawSuite(path)
	if err != nil {
		return nil, ValidationError{Err: err}
	}
	resolved, err := validateSuite(suite, opts)
	if err != nil {
		return nil, ValidationError{Err: err}
	}
	return resolved, nil
}

func loadRawSuite(path string) (*Suite, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read suite file %q: %w", path, err)
	}
	if len(data) > 1024*1024 {
		return nil, fmt.Errorf("suite file exceeds 1 MiB limit")
	}

	dec := yaml.NewDecoder(bytes.NewReader(data))
	dec.KnownFields(true)

	var root yaml.Node
	if err := dec.Decode(&root); err != nil {
		return nil, fmt.Errorf("parse YAML: %w", err)
	}
	if root.Kind == 0 {
		return nil, fmt.Errorf("suite file is empty")
	}
	var extra yaml.Node
	if err := dec.Decode(&extra); err == nil && extra.Kind != 0 {
		return nil, fmt.Errorf("suite must contain exactly one YAML document")
	} else if err != nil && !errors.Is(err, io.EOF) {
		return nil, fmt.Errorf("parse YAML: %w", err)
	}
	if err := rejectDuplicateKeys(&root, "$"); err != nil {
		return nil, err
	}
	if err := validateKnownFields(&root); err != nil {
		return nil, err
	}

	var suite Suite
	if err := root.Decode(&suite); err != nil {
		return nil, fmt.Errorf("parse YAML: %w", err)
	}
	suite.legacy = suite.Version == 0
	suite.sourcePath = path
	adaptLegacy(&suite, path)
	return &suite, nil
}

func adaptLegacy(suite *Suite, path string) {
	if suite.Version != 0 {
		return
	}
	suite.Version = 1
	if suite.SuiteID == "" {
		stem := strings.TrimSuffix(filepath.Base(path), filepath.Ext(path))
		if stem == "" {
			stem = "suite"
		}
		suite.SuiteID = sanitizeLegacyID(stem)
	}
	seenNames := map[string]bool{}
	for i := range suite.Tests {
		tc := &suite.Tests[i]
		if tc.ID != "" {
			continue
		}
		if tc.Name != "" && !seenNames[tc.Name] {
			tc.ID = sanitizeLegacyID(tc.Name)
			seenNames[tc.Name] = true
		} else {
			tc.ID = fmt.Sprintf("case-%d", i+1)
		}
	}
	suite.warnings = append(suite.warnings, "legacy suite syntax detected; add version, suite_id, and explicit test ids")
}

func validateSuite(suite *Suite, opts ResolveOptions) (*ResolvedSuite, error) {
	if suite.Version != 1 {
		return nil, fmt.Errorf("unsupported suite version %d", suite.Version)
	}
	if !idPattern.MatchString(suite.SuiteID) {
		return nil, fmt.Errorf("suite_id must be 1-100 ASCII letters, digits, '.', '_' or '-'")
	}

	providerName, providerExplicit := resolveString("PROVIDER", suite.Provider, opts.Provider, opts.ProviderSet)
	model, modelExplicit := resolveString("MODEL", suite.Model, opts.Model, opts.ModelSet)
	baseURL, baseURLExplicit, baseURLTrusted := resolveTrustedString("BASE_URL", suite.BaseURL, opts.BaseURL, opts.BaseURLSet)
	timeoutText, _ := resolveString("TIMEOUT", suite.Timeout, opts.Timeout, opts.TimeoutSet)
	concurrency := resolveInt("CONCURRENCY", suite.Concurrency, opts.Concurrency, opts.ConcurrencySet, DefaultConcurrency)
	repeat := resolveInt("REPEAT", suite.Repeat, opts.Repeat, opts.RepeatSet, DefaultRepeat)
	maxRequests := resolveInt("MAX_REQUESTS", suite.MaxRequests, opts.MaxRequests, opts.MaxRequestsSet, DefaultMaxRequests)
	maxRetries := 0
	if suite.Retry.MaxRetries != nil {
		maxRetries = *suite.Retry.MaxRetries
	} else if providerName != "http" {
		maxRetries = 2
	}
	minCasePassRate := 1.0
	if suite.Policy.MinCasePassRate != nil {
		minCasePassRate = *suite.Policy.MinCasePassRate
	}
	maxRegressedCases := 0
	if suite.Policy.MaxRegressedCases != nil {
		maxRegressedCases = *suite.Policy.MaxRegressedCases
	}

	if providerName == "" {
		return nil, fmt.Errorf("provider is required")
	}
	if !validProvider(providerName) {
		return nil, fmt.Errorf("provider must be one of: anthropic, ollama, groq, openai-compatible, http (got %q)", providerName)
	}
	if providerExplicit {
		if !modelExplicit {
			model = ""
		}
		if !baseURLExplicit {
			baseURL = ""
		}
	}
	if providerName == "http" {
		if model != "" {
			return nil, fmt.Errorf("model is invalid for http provider")
		}
		if baseURLExplicit {
			return nil, fmt.Errorf("--base-url is invalid for http provider; use http.url")
		}
		if err := validateHTTPConfig(suite.HTTP, opts.AllowedHeaderEnvs); err != nil {
			return nil, err
		}
	} else if model == "" {
		return nil, fmt.Errorf("model is required")
	}
	if providerName == "openai-compatible" && baseURL == "" {
		return nil, fmt.Errorf("base_url is required for openai-compatible provider")
	}
	if baseURL != "" {
		if err := endpoint.ValidateProviderBaseURL(providerName, baseURL, baseURLTrusted); err != nil {
			return nil, err
		}
	}
	if err := validateRequestConfig(suite.Request, providerName); err != nil {
		return nil, err
	}

	timeout, err := parseDurationOrSeconds(timeoutText, DefaultTimeout)
	if err != nil {
		return nil, err
	}
	if timeout <= 0 || timeout > MaxTimeout {
		return nil, fmt.Errorf("timeout must be positive and at most %s", MaxTimeout)
	}
	if concurrency < 1 || concurrency > MaxConcurrency {
		return nil, fmt.Errorf("concurrency must be between 1 and %d", MaxConcurrency)
	}
	if repeat < 1 || repeat > MaxRepeat {
		return nil, fmt.Errorf("repeat must be between 1 and %d", MaxRepeat)
	}
	if maxRequests < 1 {
		return nil, fmt.Errorf("max_requests must be positive")
	}
	if maxRetries < 0 || maxRetries > 3 {
		return nil, fmt.Errorf("retry.max_retries must be between 0 and 3")
	}
	if math.IsNaN(minCasePassRate) || minCasePassRate <= 0 || minCasePassRate > 1 {
		return nil, fmt.Errorf("policy.min_case_pass_rate must be greater than 0 and at most 1")
	}
	if maxRegressedCases < 0 {
		return nil, fmt.Errorf("policy.max_regressed_cases must be nonnegative")
	}

	if len(suite.Tests) == 0 {
		return nil, fmt.Errorf("suite must have at least one test")
	}

	ids := map[string]bool{}
	selected := []ResolvedTest{}
	skipped := []ResolvedTest{}
	filtered := 0
	for i, tc := range suite.Tests {
		if tc.ID == "" {
			return nil, fmt.Errorf("tests[%d].id is required", i)
		}
		if !idPattern.MatchString(tc.ID) {
			return nil, fmt.Errorf("tests[%d].id must be 1-100 ASCII letters, digits, '.', '_' or '-'", i)
		}
		if ids[tc.ID] {
			return nil, fmt.Errorf("duplicate test id %q", tc.ID)
		}
		ids[tc.ID] = true
		if tc.Name == "" {
			return nil, fmt.Errorf("tests[%d].name is required", i)
		}
		if strings.TrimSpace(tc.Prompt) == "" && strings.TrimSpace(tc.PromptFile) == "" {
			return nil, fmt.Errorf("tests[%d] must set exactly one of prompt or prompt_file", i)
		}
		if strings.TrimSpace(tc.Prompt) != "" && strings.TrimSpace(tc.PromptFile) != "" {
			return nil, fmt.Errorf("tests[%d] must set exactly one of prompt or prompt_file", i)
		}
		if len(tc.Assertions) == 0 {
			return nil, fmt.Errorf("tests[%d].assertions must contain at least one assertion", i)
		}
		compiled, err := compileAssertions(tc.Assertions, filepath.Dir(suite.sourcePath), fmt.Sprintf("tests[%d].assertions", i))
		if err != nil {
			return nil, err
		}
		prompt, err := resolvePromptText(tc, filepath.Dir(suite.sourcePath), i)
		if err != nil {
			return nil, err
		}
		rendered, err := renderPrompt(prompt, tc.Variables)
		if err != nil {
			return nil, fmt.Errorf("tests[%d].prompt: %w", i, err)
		}
		if len(rendered) > 256*1024 {
			return nil, fmt.Errorf("tests[%d].prompt renders above 256 KiB limit", i)
		}

		rt := ResolvedTest{
			ID:             tc.ID,
			Name:           tc.Name,
			Tags:           append([]string(nil), tc.Tags...),
			Prompt:         prompt,
			PromptFile:     tc.PromptFile,
			RenderedPrompt: rendered,
			Assertions:     append([]AssertionConfig(nil), tc.Assertions...),
			Compiled:       compiled,
			Skip:           tc.Skip,
		}
		if tc.Skip {
			skipped = append(skipped, rt)
			continue
		}
		if opts.TagFilter != "" && !hasTag(tc.Tags, opts.TagFilter) {
			filtered++
			continue
		}
		selected = append(selected, rt)
	}
	if len(selected) == 0 && !opts.AllowEmptySelection {
		if opts.TagFilter != "" {
			return nil, fmt.Errorf("no non-skipped tests selected for tag %q", opts.TagFilter)
		}
		return nil, fmt.Errorf("suite has no non-skipped tests to run")
	}

	plannedRequests := len(selected) * repeat * (1 + maxRetries)
	if plannedRequests > maxRequests {
		return nil, fmt.Errorf("planned requests %d exceed max_requests %d", plannedRequests, maxRequests)
	}

	apiKey, apiKeySource, err := resolveAPIKey(suite, providerName, baseURL, providerExplicit, opts.RequireCredentials)
	if err != nil {
		return nil, err
	}

	return &ResolvedSuite{
		Version:           suite.Version,
		SuiteID:           suite.SuiteID,
		Provider:          providerName,
		Model:             model,
		BaseURL:           baseURL,
		Timeout:           timeout,
		Concurrency:       concurrency,
		Repeat:            repeat,
		MaxRequests:       maxRequests,
		MaxRetries:        maxRetries,
		MinCasePassRate:   minCasePassRate,
		MaxRegressedCases: maxRegressedCases,
		BaseURLTrusted:    baseURLTrusted,
		APIKey:            apiKey,
		APIKeySource:      apiKeySource,
		HTTP:              suite.HTTP,
		Request:           suite.Request,
		Tests:             selected,
		Skipped:           skipped,
		Filtered:          filtered,
		Warnings:          append([]string(nil), suite.warnings...),
		SourcePath:        suite.sourcePath,
	}, nil
}

func compileAssertions(assertions []AssertionConfig, baseDir, path string) ([]assertion.Assertion, error) {
	compiled := make([]assertion.Assertion, 0, len(assertions))
	for i, a := range assertions {
		at := strings.TrimSpace(a.Type)
		if at == "" {
			return nil, fmt.Errorf("%s[%d].type is required", path, i)
		}
		compiledAssertion, err := assertion.Compile(assertion.Config{
			Type:          at,
			Value:         a.Value,
			CaseSensitive: a.CaseSensitive,
			Negate:        a.Negate,
			Schema:        a.Schema,
			SchemaFile:    a.SchemaFile,
			Values:        append([]string(nil), a.Values...),
			BaseDir:       baseDir,
			Max:           a.Max,
		})
		if err != nil {
			return nil, fmt.Errorf("%s[%d]: %w", path, i, err)
		}
		compiled = append(compiled, compiledAssertion)
	}
	return compiled, nil
}

func resolvePromptText(tc TestCase, baseDir string, index int) (string, error) {
	if strings.TrimSpace(tc.PromptFile) == "" {
		return tc.Prompt, nil
	}
	data, err := safefile.ReadInRoot(baseDir, tc.PromptFile)
	if err != nil {
		return "", fmt.Errorf("tests[%d].prompt_file: read %q: %w", index, tc.PromptFile, err)
	}
	if len(data) > 256*1024 {
		return "", fmt.Errorf("tests[%d].prompt_file exceeds 256 KiB limit", index)
	}
	return string(data), nil
}

// resolveAPIKey returns the provider credential and the name of the
// environment variable it was read from. The source name is safe to report in
// an error; the credential value never is. The name is empty when there is no
// credential.
func resolveAPIKey(suite *Suite, providerName, baseURL string, providerExplicit, required bool) (string, string, error) {
	if providerName == "ollama" {
		if apiKey := os.Getenv("OLLAMA_API_KEY"); apiKey != "" {
			return apiKey, "OLLAMA_API_KEY", nil
		}
		return "", "", nil
	}
	if providerName == "http" {
		return "", "", nil
	}
	envName := suite.APIKeyEnv
	if providerExplicit {
		envName = ""
	}
	if envName == "" {
		envName = defaultProviderKeyEnv(providerName)
	}
	if apiKey := os.Getenv(envName); apiKey != "" {
		return apiKey, envName, nil
	}
	if !providerExplicit {
		if apiKey := os.Getenv("BASEPLUMB_API_KEY"); apiKey != "" {
			return apiKey, "BASEPLUMB_API_KEY", nil
		}
	}
	// A local server usually has no key to check.
	keyless := providerName == "openai-compatible" && endpoint.IsLoopbackURL(baseURL)
	if required && !keyless {
		return "", "", fmt.Errorf("%s not set", envName)
	}
	return "", "", nil
}

func resolveString(name, yamlValue, flagValue string, flagSet bool) (string, bool) {
	if flagSet {
		return flagValue, true
	}
	if envValue := os.Getenv("BASEPLUMB_" + name); envValue != "" {
		return envValue, true
	}
	return yamlValue, false
}

// resolveTrustedString behaves like resolveString but also reports whether the
// value came from a command line flag rather than from the suite file, an
// environment variable or a .env file.
//
// An empty environment variable counts as unset. The GitHub Action always sets
// BASEPLUMB_BASE_URL, empty when the base-url input is not given, and an empty
// value must not wipe out the base_url in the suite file.
func resolveTrustedString(name, yamlValue, flagValue string, flagSet bool) (string, bool, bool) {
	if flagSet {
		return flagValue, true, true
	}
	if envValue := os.Getenv("BASEPLUMB_" + name); envValue != "" {
		return envValue, true, false
	}
	return yamlValue, false, false
}

func resolveInt(name string, yamlValue, flagValue int, flagSet bool, defaultValue int) int {
	if flagSet {
		return flagValue
	}
	// An empty variable counts as unset, as it does for the text settings.
	if envValue := os.Getenv("BASEPLUMB_" + name); envValue != "" {
		parsed, err := strconv.Atoi(envValue)
		if err == nil {
			return parsed
		}
		return -1
	}
	if yamlValue != 0 {
		return yamlValue
	}
	return defaultValue
}

func parseDurationOrSeconds(value string, defaultValue time.Duration) (time.Duration, error) {
	if strings.TrimSpace(value) == "" {
		return defaultValue, nil
	}
	if d, err := time.ParseDuration(value); err == nil {
		return d, nil
	}
	secs, err := strconv.Atoi(strings.TrimSuffix(strings.TrimSpace(value), "s"))
	if err != nil {
		return 0, fmt.Errorf("timeout must be a Go duration or integer seconds")
	}
	return time.Duration(secs) * time.Second, nil
}

func renderPrompt(prompt string, variables map[string]string) (string, error) {
	tmpl, err := template.New("prompt").Option("missingkey=error").Parse(prompt)
	if err != nil {
		return "", fmt.Errorf("parse template: %w; a literal brace pair in a prompt must be doubled, and a single brace needs no escaping", err)
	}
	var buf bytes.Buffer
	if err := tmpl.Execute(&buf, variables); err != nil {
		return "", fmt.Errorf("render template: %w", err)
	}
	return buf.String(), nil
}

func validProvider(providerName string) bool {
	switch providerName {
	case "anthropic", "ollama", "groq", "openai-compatible", "http":
		return true
	default:
		return false
	}
}

func validateHTTPConfig(cfg HTTPConfig, allowedHeaderEnvs []string) error {
	if cfg.URL == "" {
		return fmt.Errorf("http.url is required for http provider")
	}
	if cfg.Body == nil {
		return fmt.Errorf("http.body is required for http provider")
	}
	for name, header := range cfg.Headers {
		if strings.EqualFold(name, "Host") || strings.EqualFold(name, "Content-Length") {
			return fmt.Errorf("http.headers.%s is not allowed", name)
		}
		if header.Env == "" {
			return fmt.Errorf("http.headers.%s.env is required", name)
		}
		if !endpoint.IsAllowedHeaderEnv(header.Env, allowedHeaderEnvs) {
			if suffix, old := strings.CutPrefix(header.Env, "DRIFTGATE_"); old {
				return fmt.Errorf(
					"http.headers.%s.env %q is not allowed; DriftGate was renamed to Baseplumb, so use BASEPLUMB_%s",
					name, header.Env, suffix)
			}
			return fmt.Errorf(
				"http.headers.%s.env %q is not allowed; name it with --allow-header-env or use a variable starting with BASEPLUMB_ (BASEPLUMB_API_KEY must always be named)",
				name, header.Env)
		}
	}
	return nil
}

func validateRequestConfig(cfg RequestConfig, providerName string) error {
	if cfg.Temperature != nil {
		temp := *cfg.Temperature
		if temp < 0 || temp > 2 {
			return fmt.Errorf("request.temperature must be between 0 and 2")
		}
	}
	if cfg.MaxTokens != nil && *cfg.MaxTokens < 1 {
		return fmt.Errorf("request.max_tokens must be at least 1")
	}
	if cfg.MaxCompletionTokens != nil {
		if *cfg.MaxCompletionTokens < 1 {
			return fmt.Errorf("request.max_completion_tokens must be at least 1")
		}
		if cfg.MaxTokens != nil {
			return fmt.Errorf("request.max_tokens and request.max_completion_tokens cannot both be set")
		}
		if providerName != "openai-compatible" && providerName != "groq" {
			return fmt.Errorf("request.max_completion_tokens is not supported by the %s provider; use request.max_tokens", providerName)
		}
	}
	if cfg.Seed != nil && *cfg.Seed < 0 {
		return fmt.Errorf("request.seed must not be negative")
	}
	if len(cfg.ResponseSchema) > 0 {
		if err := validateJSONSchemaDocument(cfg.ResponseSchema); err != nil {
			return fmt.Errorf("request.response_schema: %w", err)
		}
	}
	return nil
}

// validateRequestFields rejects unknown keys inside the request block. The
// response_schema value is a JSON Schema document and is not checked here.
func validateRequestFields(node *yaml.Node, path string) error {
	if node.Kind != yaml.MappingNode {
		return nil
	}
	allowed := map[string]bool{
		"system_prompt": true, "temperature": true, "max_tokens": true, "max_completion_tokens": true,
		"seed": true, "json_mode": true, "response_schema": true,
	}
	for i := 0; i < len(node.Content); i += 2 {
		key := node.Content[i]
		if !allowed[key.Value] {
			return fmt.Errorf("unknown field %q at %s line %d", key.Value, path, key.Line)
		}
	}
	return nil
}

// validateHTTPFields rejects unknown keys inside the http block.
//
// The block used to be skipped by the field check, so a typo such as
// respone_pointer was accepted and silently ignored while the whole response
// body was compared instead of the selected value.
func validateHTTPFields(node *yaml.Node, path string) error {
	if node.Kind != yaml.MappingNode {
		return nil
	}
	allowed := map[string]bool{
		"url": true, "headers": true, "body": true, "response_pointer": true,
	}
	if err := validateAllowedKeys(node, path, allowed); err != nil {
		return err
	}
	// The headers map is a mapping of header name to header definition.
	for i := 0; i < len(node.Content); i += 2 {
		key := node.Content[i]
		value := node.Content[i+1]
		if key.Value != "headers" {
			continue
		}
		if value.Kind != yaml.MappingNode {
			continue
		}
		headerFields := map[string]bool{"env": true, "prefix": true}
		for j := 0; j < len(value.Content); j += 2 {
			headerKey := value.Content[j]
			headerValue := value.Content[j+1]
			childPath := fmt.Sprintf("%s.headers.%s", path, headerKey.Value)
			if err := validateAllowedKeys(headerValue, childPath, headerFields); err != nil {
				return err
			}
		}
	}
	return nil
}

// validateRetryFields rejects unknown keys inside the retry block.
func validateRetryFields(node *yaml.Node, path string) error {
	if node.Kind != yaml.MappingNode {
		return nil
	}
	allowed := map[string]bool{"max_retries": true}
	return validateAllowedKeys(node, path, allowed)
}

// validatePolicyFields rejects unknown keys inside the policy block.
func validatePolicyFields(node *yaml.Node, path string) error {
	if node.Kind != yaml.MappingNode {
		return nil
	}
	allowed := map[string]bool{
		"min_case_pass_rate": true, "max_regressed_cases": true,
	}
	return validateAllowedKeys(node, path, allowed)
}

// validateAllowedKeys rejects any key of a mapping that is not in allowed.
func validateAllowedKeys(node *yaml.Node, path string, allowed map[string]bool) error {
	if node.Kind != yaml.MappingNode {
		return nil
	}
	for i := 0; i < len(node.Content); i += 2 {
		key := node.Content[i]
		if !allowed[key.Value] {
			return fmt.Errorf("unknown field %q at %s line %d", key.Value, path, key.Line)
		}
	}
	return nil
}

// validateJSONSchemaDocument performs a structural check so an obviously malformed
// schema fails at validation time instead of at the provider.
func validateJSONSchemaDocument(schema map[string]any) error {
	if len(schema) == 0 {
		return fmt.Errorf("must not be empty")
	}
	typ, ok := schema["type"]
	if !ok {
		return fmt.Errorf("must declare a type")
	}
	switch typ {
	case "object", "array", "string", "number", "integer", "boolean", "null":
		return nil
	default:
		return fmt.Errorf("unsupported type %v", typ)
	}
}

func defaultProviderKeyEnv(providerName string) string {
	switch providerName {
	case "anthropic":
		return "ANTHROPIC_API_KEY"
	case "groq":
		return "GROQ_API_KEY"
	case "openai-compatible":
		return "OPENAI_API_KEY"
	default:
		return strings.ToUpper(providerName) + "_API_KEY"
	}
}

func hasTag(tags []string, target string) bool {
	for _, tag := range tags {
		if tag == target {
			return true
		}
	}
	return false
}

func sanitizeLegacyID(value string) string {
	value = strings.TrimSpace(value)
	var b strings.Builder
	for _, r := range value {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9':
			b.WriteRune(r)
		case r == '.', r == '_', r == '-':
			b.WriteRune(r)
		case r == ' ':
			b.WriteRune('-')
		}
	}
	out := strings.Trim(b.String(), ".-_")
	if out == "" {
		out = "case"
	}
	if len(out) > 100 {
		out = out[:100]
	}
	return out
}

func rejectDuplicateKeys(node *yaml.Node, path string) error {
	if node.Kind == yaml.DocumentNode && len(node.Content) > 0 {
		return rejectDuplicateKeys(node.Content[0], path)
	}
	if node.Kind == yaml.MappingNode {
		seen := map[string]yaml.Node{}
		for i := 0; i < len(node.Content); i += 2 {
			key := node.Content[i]
			value := node.Content[i+1]
			if prior, ok := seen[key.Value]; ok {
				return fmt.Errorf("duplicate YAML key %q at %s (first seen line %d, repeated line %d)", key.Value, path, prior.Line, key.Line)
			}
			seen[key.Value] = *key
			childPath := path + "." + key.Value
			if err := rejectDuplicateKeys(value, childPath); err != nil {
				return err
			}
		}
		return nil
	}
	if node.Kind == yaml.SequenceNode {
		for i, child := range node.Content {
			if err := rejectDuplicateKeys(child, fmt.Sprintf("%s[%d]", path, i)); err != nil {
				return err
			}
		}
	}
	return nil
}

func validateKnownFields(node *yaml.Node) error {
	if node.Kind == yaml.DocumentNode && len(node.Content) > 0 {
		return validateKnownFields(node.Content[0])
	}
	rootFields := map[string]bool{
		"version": true, "suite_id": true, "provider": true, "model": true, "base_url": true,
		"timeout": true, "concurrency": true, "repeat": true, "max_requests": true, "retry": true,
		"request": true,
		"policy":  true, "api_key_env": true, "http": true, "tests": true,
	}
	testFields := map[string]bool{
		"id": true, "name": true, "tags": true, "prompt": true, "prompt_file": true, "variables": true,
		"assertions": true, "skip": true,
	}
	assertionFields := map[string]bool{
		"type": true, "value": true, "case_sensitive": true, "negate": true,
		"schema": true, "max": true, "values": true, "schema_file": true,
	}
	return validateMappingFields(node, "$", rootFields, testFields, assertionFields)
}

func validateMappingFields(node *yaml.Node, path string, rootFields, testFields, assertionFields map[string]bool) error {
	if node.Kind != yaml.MappingNode {
		return nil
	}
	allowed := rootFields
	if strings.Contains(path, ".tests[") && !strings.Contains(path, ".assertions[") {
		allowed = testFields
	}
	if strings.Contains(path, ".assertions[") {
		allowed = assertionFields
	}
	for i := 0; i < len(node.Content); i += 2 {
		key := node.Content[i]
		value := node.Content[i+1]
		if !allowed[key.Value] {
			return fmt.Errorf("unknown field %q at %s line %d", key.Value, path, key.Line)
		}
		childPath := path + "." + key.Value
		if key.Value == "tests" && value.Kind == yaml.SequenceNode {
			for j, child := range value.Content {
				if err := validateMappingFields(child, fmt.Sprintf("%s.tests[%d]", path, j), rootFields, testFields, assertionFields); err != nil {
					return err
				}
			}
			continue
		}
		if key.Value == "assertions" && value.Kind == yaml.SequenceNode {
			for j, child := range value.Content {
				if err := validateMappingFields(child, fmt.Sprintf("%s.assertions[%d]", path, j), rootFields, testFields, assertionFields); err != nil {
					return err
				}
			}
			continue
		}
		if key.Value == "variables" || key.Value == "schema" {
			continue
		}
		if key.Value == "http" {
			if err := validateHTTPFields(value, childPath); err != nil {
				return err
			}
			continue
		}
		if key.Value == "retry" {
			if err := validateRetryFields(value, childPath); err != nil {
				return err
			}
			continue
		}
		if key.Value == "policy" {
			if err := validatePolicyFields(value, childPath); err != nil {
				return err
			}
			continue
		}
		if key.Value == "request" {
			if err := validateRequestFields(value, childPath); err != nil {
				return err
			}
			continue
		}
		if err := validateMappingFields(value, childPath, rootFields, testFields, assertionFields); err != nil {
			return err
		}
	}
	return nil
}
