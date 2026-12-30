package provider

import (
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"
)

// Error classes describe why a provider request failed. They let the runner
// decide whether a retry can possibly succeed and let the artifact record a
// machine-readable reason instead of a generic sentence.
const (
	// ErrorClassAuth means the credential was rejected: 401, 403.
	ErrorClassAuth = "auth"
	// ErrorClassRateLimit means the provider asked the client to slow down: 429.
	ErrorClassRateLimit = "rate_limit"
	// ErrorClassServer means the provider failed on its side: 5xx.
	ErrorClassServer = "server"
	// ErrorClassClient means the request was malformed or unsupported: 4xx
	// other than 401, 403 and 429.
	ErrorClassClient = "client"
	// ErrorClassNetwork means the request never produced an HTTP response.
	ErrorClassNetwork = "network"
	// ErrorClassDecode means the response arrived but could not be understood.
	ErrorClassDecode = "decode"
	// ErrorClassConfig means the request was not sent because a setting is
	// missing or not allowed. Detail names the setting, never its value, so it
	// is the only class whose Detail may be shown.
	ErrorClassConfig = "config"
)

// ProviderError is a provider failure that carries the HTTP status code and a
// failure class.
//
// The response body is deliberately not part of the error value. A body can
// echo back the prompt or the credential, so only a bounded, sanitised excerpt
// is kept and it is never serialised into a run artifact.
type ProviderError struct {
	Provider   string
	Class      string
	StatusCode int
	Detail     string
	// RetryAfter is how long the provider asked the client to wait, or zero.
	RetryAfter time.Duration
	cause      error
}

func (e *ProviderError) Error() string {
	if e.StatusCode > 0 {
		return fmt.Sprintf("%s request failed (%s, HTTP %d)", e.Provider, e.Class, e.StatusCode)
	}
	return fmt.Sprintf("%s request failed (%s)", e.Provider, e.Class)
}

func (e *ProviderError) Unwrap() error { return e.cause }

// Retryable reports whether repeating the request could plausibly succeed.
//
// A rejected credential, a malformed request and an undecodable response are
// permanent: retrying them spends billed calls on requests that cannot work.
func (e *ProviderError) Retryable() bool {
	switch e.Class {
	case ErrorClassRateLimit, ErrorClassServer, ErrorClassNetwork:
		return true
	default:
		return false
	}
}

// StatusCodePtr returns the HTTP status code, or nil when the request never
// reached the provider.
func (e *ProviderError) StatusCodePtr() *int {
	if e.StatusCode <= 0 {
		return nil
	}
	code := e.StatusCode
	return &code
}

// newProviderError classifies an HTTP status code into an error class.
func newProviderError(statusCode int, providerName, detail string) *ProviderError {
	return &ProviderError{
		Provider:   providerName,
		Class:      ClassifyStatus(statusCode),
		StatusCode: statusCode,
		Detail:     detail,
	}
}

// ClassifyStatus maps an HTTP status code onto a failure class.
func ClassifyStatus(statusCode int) string {
	switch {
	case statusCode == http.StatusUnauthorized || statusCode == http.StatusForbidden:
		return ErrorClassAuth
	case statusCode == http.StatusTooManyRequests:
		return ErrorClassRateLimit
	case statusCode >= 500:
		return ErrorClassServer
	case statusCode >= 400:
		return ErrorClassClient
	default:
		return ErrorClassClient
	}
}

// maxParsedRetryAfter bounds a Retry-After given in seconds, so that a huge
// number cannot overflow into a short wait.
const maxParsedRetryAfter = 24 * time.Hour

// parseRetryAfter reads a Retry-After header, which is a number of seconds or
// an HTTP date. A missing, unreadable or past value means no wait.
func parseRetryAfter(value string, now time.Time) time.Duration {
	value = strings.TrimSpace(value)
	if seconds, err := strconv.ParseInt(value, 10, 64); err == nil {
		if seconds > int64(maxParsedRetryAfter/time.Second) {
			return maxParsedRetryAfter
		}
		return max(time.Duration(seconds)*time.Second, 0)
	}
	if at, err := http.ParseTime(value); err == nil {
		return max(at.Sub(now), 0)
	}
	return 0
}

// newNetworkError reports a request that never produced an HTTP response.
func newNetworkError(providerName string, cause error) *ProviderError {
	return &ProviderError{
		Provider: providerName,
		Class:    ErrorClassNetwork,
		Detail:   cause.Error(),
		cause:    cause,
	}
}

// newDecodeError reports a response that arrived but could not be understood.
func newDecodeError(providerName string, cause error) *ProviderError {
	return &ProviderError{
		Provider: providerName,
		Class:    ErrorClassDecode,
		Detail:   cause.Error(),
		cause:    cause,
	}
}

// newConfigError reports a request that was not sent because of a setting.
// The cause must never contain the value of a setting.
func newConfigError(providerName string, cause error) *ProviderError {
	return &ProviderError{
		Provider: providerName,
		Class:    ErrorClassConfig,
		Detail:   cause.Error(),
		cause:    cause,
	}
}

// AsProviderError extracts a ProviderError from an error chain.
func AsProviderError(err error) (*ProviderError, bool) {
	var providerErr *ProviderError
	if errors.As(err, &providerErr) {
		return providerErr, true
	}
	return nil, false
}
