package baseline

import (
	"context"
	"strings"
	"testing"

	"github.com/nobi004/driftgate/internal/assertion"
	"github.com/nobi004/driftgate/internal/config"
	"github.com/nobi004/driftgate/internal/provider"
	"github.com/nobi004/driftgate/internal/result"
	"github.com/nobi004/driftgate/internal/runner"
)

type servedBy string

func (s servedBy) Name() string { return "served" }

func (s servedBy) Generate(context.Context, provider.Request) (provider.Response, error) {
	return provider.Response{Text: "hello", Model: string(s)}, nil
}

func servedRun(t *testing.T, model string) *result.RunArtifact {
	t.Helper()
	plan := &config.ResolvedSuite{
		SuiteID: "served", Provider: "groq", Model: "asked", Timeout: config.DefaultTimeout,
		Concurrency: 1, Repeat: 1, MaxRequests: 10,
		Tests: []config.ResolvedTest{{
			ID: "one", Name: "one", RenderedPrompt: "p",
			Assertions: []config.AssertionConfig{{Type: "contains", Value: "hello"}},
			Compiled:   []assertion.Assertion{assertion.ContainsAssertion{Value: "hello"}},
		}},
	}
	run, err := runner.New(servedBy(model), 1).ExecutePlan(context.Background(), plan, runner.RunOptions{CLIVersion: "test"})
	if err != nil {
		t.Fatal(err)
	}
	return run
}

// TestCompareWarnsWhenTheServedModelChanges checks that the change is named
// and does not block.
func TestCompareWarnsWhenTheServedModelChanges(t *testing.T) {
	for _, tc := range []struct {
		name, candidate string
		wantWarning     bool
	}{
		{"same model", "model-a", false},
		{"other model", "model-b", true},
		{"model not reported", "", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			base := servedRun(t, "model-a")
			base.Kind = result.KindBaseline
			got, err := Compare(base, servedRun(t, tc.candidate), CompareOptions{})
			if err != nil {
				t.Fatal(err)
			}
			warned := len(got.Differences) == 1 && got.Differences[0].Code == "served_model_changed"
			if warned != tc.wantWarning || got.Status != StatusPass {
				t.Errorf("status = %q, differences = %+v", got.Status, got.Differences)
			}
		})
	}
}

// TestCompareSaysHowToReplaceAnOlderBaseline checks the message for a baseline
// from before the schema changed.
func TestCompareSaysHowToReplaceAnOlderBaseline(t *testing.T) {
	base := servedRun(t, "model-a")
	base.Kind = result.KindBaseline
	base.SchemaVersion = 1
	_, err := Compare(base, servedRun(t, "model-a"), CompareOptions{})
	if err == nil || !strings.Contains(err.Error(), "accept a new baseline") {
		t.Errorf("error = %v, want one that says to accept a new baseline", err)
	}
}
