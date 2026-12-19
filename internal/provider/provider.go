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

	// Health checks if the provider is reachable and ready
	Health(ctx context.Context) error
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
	Model     string
}

func IntPtr(v int) *int {
	return &v
}

// Config holds provider-agnostic configuration
type Config struct {
	Provider string // "anthropic" | "ollama" | "groq"
	Model    string
	BaseURL  string
	APIKey   string // optional for local providers
	Timeout  time.Duration
	HTTP     HTTPConfig
}

type HTTPConfig struct {
	URL             string
	Headers         map[string]HTTPHeader
	Body            any
	ResponsePointer string
	Timeout         time.Duration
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
