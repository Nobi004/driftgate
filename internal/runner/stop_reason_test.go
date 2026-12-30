package runner

import (
	"context"
	"testing"

	"github.com/nobi004/driftgate/internal/assertion"
	"github.com/nobi004/driftgate/internal/config"
	"github.com/nobi004/driftgate/internal/provider"
	"github.com/nobi004/driftgate/internal/result"
)

type stoppedProvider struct {
	mockProvider
	text   string
	reason string
}

func (p *stoppedProvider) Generate(context.Context, provider.Request) (provider.Response, error) {
	return provider.Response{Text: p.text, StopReason: p.reason}, nil
}

// TestRunnerNamesAnIncompleteAnswerAsTheReason checks that a failure caused by
// a cut-off or refused answer says so, and that an answer with no text never
// passes a negated check.
func TestRunnerNamesAnIncompleteAnswerAsTheReason(t *testing.T) {
	contains := assertion.ContainsAssertion{Value: "hello"}
	absent := assertion.ContainsAssertion{Value: "secret", Negate: true}
	cases := []struct {
		name       string
		check      assertion.Assertion
		text       string
		reason     string
		wantStatus string
		wantCode   string
	}{
		{"cut off and failing", contains, "hel", provider.StopCutOff, result.StatusFail, provider.StopCutOff},
		{"refused and failing", contains, "no", provider.StopRefused, result.StatusFail, provider.StopRefused},
		{"cut off but passing", contains, "hello wor", provider.StopCutOff, result.StatusPass, ""},
		{"refused with no text", absent, "", provider.StopRefused, result.StatusFail, provider.StopRefused},
		{"cut off with no text", absent, " \n", provider.StopCutOff, result.StatusFail, provider.StopCutOff},
		{"complete and failing", contains, "bye", "", result.StatusFail, result.ErrorAssertion},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			plan := testPlan()
			plan.Repeat = 1
			plan.Tests[0].Compiled = []assertion.Assertion{tc.check}
			plan.Tests[0].Assertions = []config.AssertionConfig{{Type: tc.check.Name()}}

			run, err := New(&stoppedProvider{text: tc.text, reason: tc.reason}, 1).ExecutePlan(context.Background(), plan, RunOptions{CLIVersion: "test"})
			if err != nil {
				t.Fatal(err)
			}
			got := run.Cases[0]
			code := ""
			if got.Error != nil {
				code = got.Error.Code
			}
			if got.Status != tc.wantStatus || code != tc.wantCode {
				t.Errorf("status = %q, code = %q, want %q and %q", got.Status, code, tc.wantStatus, tc.wantCode)
			}
			if got.Samples[0].StopReason != tc.reason {
				t.Errorf("recorded stop reason = %q, want %q", got.Samples[0].StopReason, tc.reason)
			}
			if err := result.ValidateRunArtifact(run); err != nil {
				t.Errorf("artifact is invalid: %v", err)
			}
		})
	}
}
