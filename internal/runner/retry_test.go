package runner

import (
	"context"
	"net/http"
	"strings"
	"testing"

	"github.com/nobi004/driftgate/internal/config"
	"github.com/nobi004/driftgate/internal/provider"
	"github.com/nobi004/driftgate/internal/result"
)

// retryPlan returns a plan that allows two retries and takes a single sample,
// so the number of provider calls is the number of attempts.
func retryPlan() *config.ResolvedSuite {
	plan := testPlan()
	plan.Repeat = 1
	plan.MaxRetries = 2
	return plan
}

// TestRunnerDoesNotRetryPermanentFailures checks that a failure a retry
// cannot fix is attempted once.
//
// Retrying a rejected credential or a malformed request spends billed calls
// on requests that cannot succeed.
func TestRunnerDoesNotRetryPermanentFailures(t *testing.T) {
	cases := []struct {
		name     string
		err      error
		wantCall int
	}{
		{
			name:     "authentication error",
			err:      &provider.ProviderError{Provider: "anthropic", Class: provider.ErrorClassAuth, StatusCode: http.StatusUnauthorized},
			wantCall: 1,
		},
		{
			name:     "client error",
			err:      &provider.ProviderError{Provider: "anthropic", Class: provider.ErrorClassClient, StatusCode: http.StatusBadRequest},
			wantCall: 1,
		},
		{
			name:     "rate limit is retried",
			err:      &provider.ProviderError{Provider: "anthropic", Class: provider.ErrorClassRateLimit, StatusCode: http.StatusTooManyRequests},
			wantCall: 3,
		},
		{
			name:     "server error is retried",
			err:      &provider.ProviderError{Provider: "anthropic", Class: provider.ErrorClassServer, StatusCode: http.StatusBadGateway},
			wantCall: 3,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			p := &mockProvider{err: tc.err}
			r := New(p, 1)

			run, err := r.ExecutePlan(context.Background(), retryPlan(), RunOptions{CLIVersion: "test"})
			if err != nil {
				t.Fatalf("execute failed: %v", err)
			}
			if p.calls != tc.wantCall {
				t.Errorf("provider called %d times, want %d", p.calls, tc.wantCall)
			}
			if run.Cases[0].Status != result.StatusError {
				t.Errorf("case status = %q, want error", run.Cases[0].Status)
			}
		})
	}
}

// TestRunnerRecordsProviderErrorClass checks that the artifact records the
// failure class and the HTTP status code.
//
// The status code used to be lost, so a 401, a 429, a 500 and a refused
// connection all produced the same message.
func TestRunnerRecordsProviderErrorClass(t *testing.T) {
	cases := []struct {
		name       string
		err        error
		wantClass  string
		wantStatus int
	}{
		{
			name:       "authentication error",
			err:        &provider.ProviderError{Provider: "anthropic", Class: provider.ErrorClassAuth, StatusCode: http.StatusUnauthorized},
			wantClass:  provider.ErrorClassAuth,
			wantStatus: http.StatusUnauthorized,
		},
		{
			name:       "rate limit",
			err:        &provider.ProviderError{Provider: "anthropic", Class: provider.ErrorClassRateLimit, StatusCode: http.StatusTooManyRequests},
			wantClass:  provider.ErrorClassRateLimit,
			wantStatus: http.StatusTooManyRequests,
		},
		{
			name:       "server error",
			err:        &provider.ProviderError{Provider: "anthropic", Class: provider.ErrorClassServer, StatusCode: http.StatusInternalServerError},
			wantClass:  provider.ErrorClassServer,
			wantStatus: http.StatusInternalServerError,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			p := &mockProvider{err: tc.err}
			r := New(p, 1)

			run, err := r.ExecutePlan(context.Background(), retryPlan(), RunOptions{CLIVersion: "test"})
			if err != nil {
				t.Fatalf("execute failed: %v", err)
			}

			detail := run.Cases[0].Error
			if detail == nil {
				t.Fatal("expected an error detail")
			}
			if !strings.Contains(detail.Message, tc.wantClass) {
				t.Errorf("message = %q, want it to mention %q", detail.Message, tc.wantClass)
			}
			if detail.HTTPStatus == nil {
				t.Fatal("expected the HTTP status to be recorded")
			}
			if *detail.HTTPStatus != tc.wantStatus {
				t.Errorf("status = %d, want %d", *detail.HTTPStatus, tc.wantStatus)
			}
		})
	}
}

// TestRunnerDoesNotLeakProviderBody checks that the provider response body
// never reaches the artifact.
//
// A body can echo back the prompt or the credential, so only the class and
// the status code are recorded.
func TestRunnerDoesNotLeakProviderBody(t *testing.T) {
	secret := "sk-live-secret-value"
	p := &mockProvider{err: &provider.ProviderError{
		Provider:   "anthropic",
		Class:      provider.ErrorClassAuth,
		StatusCode: http.StatusUnauthorized,
		Detail:     secret,
	}}
	r := New(p, 1)

	run, err := r.ExecutePlan(context.Background(), retryPlan(), RunOptions{CLIVersion: "test"})
	if err != nil {
		t.Fatalf("execute failed: %v", err)
	}
	if strings.Contains(run.Cases[0].Error.Message, secret) {
		t.Errorf("the provider body leaked into the artifact: %q", run.Cases[0].Error.Message)
	}
}
