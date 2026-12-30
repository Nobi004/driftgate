package provider

import (
	"fmt"
	"io"
	"net/http"
	"time"
)

const maxResponseBytes = 2 * 1024 * 1024

// readBody reads a successful response body up to the size limit.
//
// A connection that drops part way is a network error, which a retry can fix.
// A body over the limit is a decode error: the same request would produce it
// again.
func readBody(providerName string, r io.Reader) ([]byte, error) {
	body, err := io.ReadAll(io.LimitReader(r, maxResponseBytes+1))
	if err != nil {
		return nil, newNetworkError(providerName, err)
	}
	if len(body) > maxResponseBytes {
		return nil, newDecodeError(providerName, fmt.Errorf("response body exceeds %d bytes", maxResponseBytes))
	}
	return body, nil
}

// statusError describes a response with a failure status.
//
// The status alone decides the class. The body is only kept as a short
// excerpt, so failing to read it must not hide the status.
func statusError(providerName string, resp *http.Response) *ProviderError {
	const excerpt = 512
	body, _ := io.ReadAll(io.LimitReader(resp.Body, excerpt+1))
	detail := string(body)
	if len(detail) > excerpt {
		detail = detail[:excerpt] + "...(truncated)"
	}
	providerErr := newProviderError(resp.StatusCode, providerName, detail)
	providerErr.RetryAfter = parseRetryAfter(resp.Header.Get("Retry-After"), time.Now())
	return providerErr
}
