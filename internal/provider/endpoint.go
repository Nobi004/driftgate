package provider

import (
	"fmt"

	"github.com/nobi004/driftgate/internal/endpoint"
)

// validateProviderBaseURL enforces the transport rules a hosted provider
// endpoint must satisfy. See endpoint.ValidateProviderBaseURL for the rules.
func validateProviderBaseURL(providerName, rawURL string, allowCustomEndpoint bool) error {
	return endpoint.ValidateProviderBaseURL(providerName, rawURL, allowCustomEndpoint)
}

// validateHeaderEnv enforces which environment variables a suite may read
// into an outbound request header.
func validateHeaderEnv(name, envName string, allowed []string) error {
	if envName == "" {
		return fmt.Errorf("http.headers.%s.env is required", name)
	}
	if endpoint.IsAllowedHeaderEnv(envName, allowed) {
		return nil
	}
	return fmt.Errorf(
		"http.headers.%s.env %q is not allowed; use a variable named on the command line or one starting with DRIFTGATE_ (DRIFTGATE_API_KEY must always be named)",
		name, envName)
}

// isAllowedHeaderEnv reports whether an environment variable may be read into
// a request header.
func isAllowedHeaderEnv(envName string, allowed []string) bool {
	return endpoint.IsAllowedHeaderEnv(envName, allowed)
}
