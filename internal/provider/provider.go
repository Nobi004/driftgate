package provider

import (
	"context"
	"fmt"
	"time"
)

// Provider defines the contract for LLM inference backends
type Provider interface {
	// Name returns the provider identifier (e.g., "anthropic", "ollama")
	Name() string

	// Generate sends a request and returns the generated text.
	Generate(ctx context.Context, req Request) (Response, error)
}

type Request struct {
	Prompt string
}

// Response wraps the LLM output with metadata
type Response struct {
	Text      string
	TokensIn  *int
	TokensOut *int
	Latency   time.Duration
	// Model is the model that answered, as the server names it, or the
	// requested one when it names none.
	Model string
	// StopReason is StopCutOff or StopRefused when the answer is incomplete,
	// and empty otherwise.
	StopReason string
}

// Reasons an answer is incomplete.
const (
	StopCutOff  = "cut_off"
	StopRefused = "refused"
)

// openAIStopReason reads the finish_reason and refusal of an OpenAI-style
// choice.
func openAIStopReason(finishReason, refusal string) string {
	switch {
	case refusal != "" || finishReason == "content_filter":
		return StopRefused
	case finishReason == "length":
		return StopCutOff
	}
	return ""
}

// servedModel prefers the name the server reports.
func servedModel(reported, requested string) string {
	if reported != "" {
		return reported
	}
	return requested
}

// RequestShape controls the payload Driftgate sends to a provider. It exists so a
// suite can reproduce the request the application under test actually makes,
// rather than a fixed shape hardcoded per provider.
type RequestShape struct {
	// SystemPrompt is sent as a separate system message where the provider
	// supports one. Providers without system-message support ignore it.
	SystemPrompt string

	// Temperature overrides the provider default when set.
	Temperature *float64

	// MaxTokens caps the generated length when set.
	MaxTokens *int

	// MaxCompletionTokens caps the generated length, including reasoning
	// tokens. OpenAI reasoning models reject max_tokens and need this instead.
	MaxCompletionTokens *int

	// Seed requests deterministic sampling where the provider supports it.
	Seed *int

	// JSONMode asks the provider for schema-constrained JSON output. Providers
	// that cannot guarantee it ignore it.
	JSONMode bool

	// ResponseSchema is a JSON Schema for structured output. It implies JSONMode.
	ResponseSchema map[string]any
}

// RequestShapeEnabled reports whether the shape changes provider defaults.
func (s RequestShape) RequestShapeEnabled() bool {
	return s.SystemPrompt != "" || s.Temperature != nil || s.MaxTokens != nil || s.MaxCompletionTokens != nil || s.Seed != nil || s.JSONMode || len(s.ResponseSchema) > 0
}

// Config holds provider-agnostic configuration
type Config struct {
	Provider string // "anthropic" | "ollama" | "groq"
	Model    string
	BaseURL  string
	APIKey   string // optional for local providers
	Timeout  time.Duration
	HTTP     HTTPConfig
	Request  RequestShape

	// AllowCustomBaseURL permits a base URL that is not the provider's
	// official host. It is set when the base URL came from a command line
	// flag or an action input, never when it came from a suite file, a .env
	// file or an environment variable.
	AllowCustomBaseURL bool

	// AllowedHeaderEnvs names the environment variables a suite may read
	// into an outbound request header. Variables in the DRIFTGATE_ namespace
	// are always allowed.
	AllowedHeaderEnvs []string
}

type HTTPConfig struct {
	URL             string
	Headers         map[string]HTTPHeader
	Body            any
	ResponsePointer string
	Timeout         time.Duration

	// AllowedHeaderEnvs names the environment variables the suite may read
	// into an outbound request header.
	AllowedHeaderEnvs []string
}

type HTTPHeader struct {
	Env    string
	Prefix string
}

// Factory creates the appropriate provider based on config
func Factory(cfg Config) (Provider, error) {
	switch cfg.Provider {
	case "anthropic":
		return NewAnthropic(cfg)
	case "ollama":
		return NewOllama(cfg)
	case "groq":
		return NewGroq(cfg)
	case "openai-compatible":
		return NewCompatible(cfg)
	case "http":
		return NewHTTP(cfg)
	default:
		return nil, fmt.Errorf("unknown provider: %s", cfg.Provider)
	}
}
