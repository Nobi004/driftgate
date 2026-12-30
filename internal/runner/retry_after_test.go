package runner

import (
	"context"
	"net/http"
	"testing"
	"time"

	"github.com/nobi004/driftgate/internal/provider"
	"github.com/nobi004/driftgate/internal/result"
)

func rateLimited(wait time.Duration) error {
	return &provider.ProviderError{Provider: "groq", Class: provider.ErrorClassRateLimit, StatusCode: http.StatusTooManyRequests, RetryAfter: wait}
}

// TestRunnerWaitsAsLongAsTheProviderAsks checks that a retry is not sent
// before the time the provider named.
func TestRunnerWaitsAsLongAsTheProviderAsks(t *testing.T) {
	const wait = 600 * time.Millisecond
	p := &sequenceProvider{mockProvider: mockProvider{response: "hello"}, errs: []error{rateLimited(wait)}}
	plan := retryPlan()

	start := time.Now()
	run, err := New(p, 1).ExecutePlan(context.Background(), plan, RunOptions{CLIVersion: "test"})
	if err != nil {
		t.Fatalf("execute failed: %v", err)
	}
	if elapsed := time.Since(start); elapsed < wait {
		t.Errorf("retried after %v, want at least %v", elapsed, wait)
	}
	if p.calls != 2 || run.Cases[0].Status != result.StatusPass {
		t.Errorf("calls = %d, status = %q, want 2 and pass", p.calls, run.Cases[0].Status)
	}
}

// TestRunnerGivesUpOnAWaitItCannotHonour checks that a wait over the limit, or
// past the sample timeout, is reported as the rate limit at once. Retrying
// early would spend a request, and sleeping would report a timeout instead.
func TestRunnerGivesUpOnAWaitItCannotHonour(t *testing.T) {
	cases := []struct {
		name    string
		wait    time.Duration
		timeout time.Duration
	}{
		{name: "over the limit", wait: maxRetryAfter + time.Second, timeout: 10 * time.Minute},
		{name: "past the sample timeout", wait: 20 * time.Second, timeout: 5 * time.Second},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			p := &mockProvider{err: rateLimited(tc.wait)}
			plan := retryPlan()
			plan.Timeout = tc.timeout

			start := time.Now()
			run, err := New(p, 1).ExecutePlan(context.Background(), plan, RunOptions{CLIVersion: "test"})
			if err != nil {
				t.Fatalf("execute failed: %v", err)
			}
			if elapsed := time.Since(start); elapsed > 2*time.Second {
				t.Errorf("took %v, want no wait", elapsed)
			}
			detail := run.Cases[0].Error
			if p.calls != 1 || detail == nil || detail.Code != result.ErrorProvider || detail.HTTPStatus == nil || *detail.HTTPStatus != http.StatusTooManyRequests {
				t.Errorf("calls = %d, error = %+v, want one call and the 429", p.calls, detail)
			}
		})
	}
}
