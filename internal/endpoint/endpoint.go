// Package endpoint holds the transport rules that decide where a provider
// credential may be sent.
//
// The rules live outside the provider package so that suite validation can
// apply them without depending on the provider implementations.
package endpoint

import (
	"fmt"
	"net"
	"net/url"
	"strings"
)

// OfficialHosts lists the host each hosted provider serves from.
//
// A provider credential must only ever be sent to the provider's own host. The
// base URL of a suite file, of a .env file or of an environment variable is
// attacker-controlled in a pull request, so allowing it to redirect the
// credential to another host would leak the key.
var OfficialHosts = map[string][]string{
	"anthropic":         {"api.anthropic.com"},
	"groq":              {"api.groq.com"},
	"openai-compatible": {"api.openai.com"},
}

// IsLoopbackHost reports whether a host points back at the local machine.
func IsLoopbackHost(host string) bool {
	if host == "localhost" {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

// IsLoopbackURL reports whether a URL points back at the local machine.
func IsLoopbackURL(raw string) bool {
	parsed, err := url.Parse(raw)
	if err != nil {
		return false
	}
	return IsLoopbackHost(parsed.Hostname())
}

// IsOfficialHost reports whether host is the official host of providerName.
func IsOfficialHost(providerName, host string) bool {
	hosts, ok := OfficialHosts[providerName]
	if !ok {
		return false
	}
	host = strings.ToLower(host)
	for _, candidate := range hosts {
		if host == candidate {
			return true
		}
	}
	return false
}

// ValidateProviderBaseURL enforces the transport rules a hosted provider
// endpoint must satisfy.
//
// Two rules apply:
//
//   - The endpoint must use https unless it points at loopback. A suite or a
//     .env file must not be able to downgrade a credential to plain http.
//   - The endpoint must be the provider's own host unless the operator
//     explicitly opted into a custom endpoint. A custom endpoint is only
//     allowed when it comes from the command line or the action input, because
//     those are under the control of the person running the gate rather than
//     of whoever wrote the suite file.
//
// allowCustomEndpoint is true when the base URL came from a CLI flag or an
// action input.
func ValidateProviderBaseURL(providerName, rawURL string, allowCustomEndpoint bool) error {
	parsed, err := url.Parse(rawURL)
	if err != nil {
		return fmt.Errorf("parse base_url: %w", err)
	}
	if parsed.User != nil {
		return fmt.Errorf("base_url must not contain credentials")
	}
	if parsed.Scheme != "https" && !IsLoopbackHost(parsed.Hostname()) {
		return fmt.Errorf("base_url requires https except on loopback")
	}
	if IsOfficialHost(providerName, parsed.Hostname()) {
		return nil
	}
	if IsLoopbackHost(parsed.Hostname()) {
		return nil
	}
	if allowCustomEndpoint {
		return nil
	}
	return fmt.Errorf(
		"base_url %q is not the official %s endpoint; pass --base-url or the action base-url input to use a custom endpoint",
		rawURL, providerName)
}

// IsAllowedHeaderEnv reports whether an environment variable may be read into
// a request header.
//
// A suite is a file in the repository, so anyone who can open a pull request
// can name any environment variable on the runner. Without this rule a suite
// could send a CI secret to its own endpoint. Only variables the operator
// named explicitly, or variables in the Driftgate namespace, are allowed.
//
// DRIFTGATE_API_KEY is the exception to the namespace rule. The GitHub Action
// puts its api-key input there, so a suite that could read it would send the
// provider key to any host it names. It must be named explicitly.
func IsAllowedHeaderEnv(envName string, allowed []string) bool {
	for _, candidate := range allowed {
		if candidate == envName {
			return true
		}
	}
	if envName == "DRIFTGATE_API_KEY" {
		return false
	}
	return strings.HasPrefix(envName, "DRIFTGATE_")
}
