package runner

import (
	"context"
	"net/http"
	"testing"

	"github.com/nobi004/driftgate/internal/provider"
	"github.com/nobi004/driftgate/internal/result"
)

// sequenceProvider fails each call that has an error at its position and
// answers the rest.
type sequenceProvider struct {
	mockProvider
	errs []error
}

func (p *sequenceProvider) Generate(ctx context.Context, req provider.Request) (provider.Response, error) {
	if p.calls < len(p.errs) && p.errs[p.calls] != nil {
		err := p.errs[p.calls]
		p.calls++
		return provider.Response{}, err
	}
	return p.mockProvider.Generate(ctx, req)
}

// TestRunnerKeepsSamplingAfterAProviderError checks that one failed request
// does not cost the remaining samples of a case, and that the case is still an
// error.
func TestRunnerKeepsSamplingAfterAProviderError(t *testing.T) {
	serverError := &provider.ProviderError{Provider: "groq", Class: provider.ErrorClassServer, StatusCode: http.StatusBadGateway}
	cases := []struct {
		name      string
		err       error
		response  string
		wantCalls int
	}{
		{name: "server error then passing answers", err: serverError, response: "hello", wantCalls: 3},
		{name: "server error then failing answers", err: serverError, response: "goodbye", wantCalls: 3},
		{
			name:      "undecodable answer",
			err:       &provider.ProviderError{Provider: "groq", Class: provider.ErrorClassDecode},
			response:  "hello",
			wantCalls: 3,
		},
		{
			name:      "rejected credential stops the case",
			err:       &provider.ProviderError{Provider: "groq", Class: provider.ErrorClassAuth, StatusCode: http.StatusUnauthorized},
			response:  "hello",
			wantCalls: 1,
		},
		{
			name:      "request that cannot be sent stops the case",
			err:       &provider.ProviderError{Provider: "http", Class: provider.ErrorClassConfig, Detail: "variable not set"},
			response:  "hello",
			wantCalls: 1,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			p := &sequenceProvider{mockProvider: mockProvider{response: tc.response}, errs: []error{tc.err}}
			plan := testPlan()
			plan.Repeat = 3

			run, err := New(p, 1).ExecutePlan(context.Background(), plan, RunOptions{CLIVersion: "test"})
			if err != nil {
				t.Fatalf("execute failed: %v", err)
			}
			got := run.Cases[0]
			if p.calls != tc.wantCalls || len(got.Samples) != tc.wantCalls {
				t.Errorf("calls = %d, samples = %d, want %d", p.calls, len(got.Samples), tc.wantCalls)
			}
			if got.Status != result.StatusError {
				t.Errorf("case status = %q, want error", got.Status)
			}
			if got.Error == nil || got.Error.Code != result.ErrorProvider {
				t.Errorf("case error = %+v, want the provider error", got.Error)
			}
			if code := result.ExitCodeForRun(run); code != 3 {
				t.Errorf("exit code = %d, want 3", code)
			}
			if err := result.ValidateRunArtifact(run); err != nil {
				t.Errorf("artifact is invalid: %v", err)
			}
		})
	}
}
