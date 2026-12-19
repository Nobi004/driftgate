package baseline

import (
	"path/filepath"
	"testing"

	"github.com/nobi004/driftgate/internal/config"
	"github.com/nobi004/driftgate/internal/result"
)

func TestAcceptRequiresPassingRunAndWritesBaseline(t *testing.T) {
	run := passingRun()
	path := filepath.Join(t.TempDir(), "baseline.json")

	accepted, err := Accept(run, path, false)
	if err != nil {
		t.Fatalf("accept failed: %v", err)
	}
	if accepted.Kind != result.KindBaseline {
		t.Fatalf("kind = %q", accepted.Kind)
	}
	loaded, err := LoadArtifact(path)
	if err != nil {
		t.Fatalf("load baseline: %v", err)
	}
	if loaded.Kind != result.KindBaseline {
		t.Fatalf("loaded kind = %q", loaded.Kind)
	}
	if _, err := Accept(run, path, false); err == nil {
		t.Fatal("expected no-overwrite accept to fail")
	}
}

func TestAcceptRejectsFailingRun(t *testing.T) {
	run := passingRun()
	run.Cases[0].Samples[0].Status = result.StatusFail
	run.Cases[0].Samples[0].Error = result.Error(result.ErrorAssertion, "failed")
	run.Finish()

	if _, err := Accept(run, filepath.Join(t.TempDir(), "baseline.json"), false); err == nil {
		t.Fatal("expected failing run to be rejected")
	}
}

func TestCompareDetectsRegression(t *testing.T) {
	base := passingRun()
	base.Kind = result.KindBaseline
	candidate := passingRun()
	candidate.Cases[0].Samples[0].Status = result.StatusFail
	candidate.Cases[0].Samples[0].Error = result.Error(result.ErrorAssertion, "failed")
	candidate.Finish()

	comparison, err := Compare(base, candidate, CompareOptions{})
	if err != nil {
		t.Fatalf("compare failed: %v", err)
	}
	if comparison.Status != StatusFail {
		t.Fatalf("status = %q", comparison.Status)
	}
	if ExitCodeForComparison(comparison) != 1 {
		t.Fatalf("unexpected exit code")
	}
}

func TestCompareDetectsIncompatibleTarget(t *testing.T) {
	base := passingRun()
	base.Kind = result.KindBaseline
	candidate := passingRun()
	candidate.Target.TargetHash = "different"

	comparison, err := Compare(base, candidate, CompareOptions{})
	if err != nil {
		t.Fatalf("compare failed: %v", err)
	}
	if comparison.Status != StatusIncompatible {
		t.Fatalf("status = %q", comparison.Status)
	}
	if ExitCodeForComparison(comparison) != 2 {
		t.Fatalf("unexpected exit code")
	}
}

func TestCompareAllowsPromptChangeButReportsIt(t *testing.T) {
	base := passingRun()
	base.Kind = result.KindBaseline
	candidate := passingRun()
	candidate.Cases[0].PromptHash = "changed"

	comparison, err := Compare(base, candidate, CompareOptions{})
	if err != nil {
		t.Fatalf("compare failed: %v", err)
	}
	if comparison.Status != StatusPass {
		t.Fatalf("prompt changes should not be incompatible, status = %q", comparison.Status)
	}
	if len(comparison.Differences) != 1 || comparison.Differences[0].Code != "prompt_changed" {
		t.Fatalf("expected prompt_changed difference, got %+v", comparison.Differences)
	}
}

func TestCompareHonorsAllowedPassRateRegressions(t *testing.T) {
	base := passingRun()
	base.Kind = result.KindBaseline
	base.Config.Policy.MaxRegressedCases = 1
	base.Config.Repeat = 2
	base.Config.Policy.MinCasePassRate = 0.5
	base.Cases[0].Samples = append(base.Cases[0].Samples, result.SampleResult{Index: 2, Status: result.StatusPass, Attempts: 1})
	base.Finish()
	candidate := passingRun()
	candidate.Config.Repeat = 2
	candidate.Config.Policy.MaxRegressedCases = 1
	candidate.Config.Policy.MinCasePassRate = 0.5
	candidate.Cases[0].Samples = []result.SampleResult{
		{Index: 1, Status: result.StatusPass, Attempts: 1},
		{Index: 2, Status: result.StatusFail, Attempts: 1, Error: result.Error(result.ErrorAssertion, "failed")},
	}
	candidate.Finish()

	comparison, err := Compare(base, candidate, CompareOptions{})
	if err != nil {
		t.Fatalf("compare failed: %v", err)
	}
	if comparison.Status != StatusPass {
		t.Fatalf("expected allowed pass-rate regression to pass, got %q", comparison.Status)
	}
}

func TestCompareRejectsRecordedDemoArtifacts(t *testing.T) {
	base := passingRun()
	base.Kind = result.KindBaseline
	base.ExecutionMode = result.ExecutionModeRecordedDemo
	candidate := passingRun()
	candidate.ExecutionMode = result.ExecutionModeRecordedDemo

	if _, err := Compare(base, candidate, CompareOptions{}); err == nil {
		t.Fatal("expected production compare to reject recorded demo artifacts")
	}
	if comparison, err := CompareRecordedDemo(base, candidate, CompareOptions{}); err != nil {
		t.Fatalf("recorded demo compare failed: %v", err)
	} else if comparison.Status != StatusPass {
		t.Fatalf("status = %q", comparison.Status)
	}
}

func passingRun() *result.RunArtifact {
	return passingRunWithRequest(config.RequestConfig{})
}

// passingRunWithRequest builds a passing run whose target hash reflects the
// given request shape.
func passingRunWithRequest(req config.RequestConfig) *result.RunArtifact {
	plan := &config.ResolvedSuite{
		Version:         1,
		SuiteID:         "suite",
		Provider:        "groq",
		Model:           "model",
		Timeout:         config.DefaultTimeout,
		Concurrency:     1,
		Repeat:          1,
		MaxRequests:     5,
		MaxRetries:      0,
		MinCasePassRate: 1,
		Request:         req,
		Tests: []config.ResolvedTest{
			{
				ID:             "case-one",
				Name:           "case one",
				RenderedPrompt: "hello",
				Assertions: []config.AssertionConfig{
					{Type: "contains", Value: "hello"},
				},
			},
		},
	}
	run := result.NewRunArtifact(plan, "test")
	run.Cases[0].Samples = []result.SampleResult{
		{Index: 1, Status: result.StatusPass, Attempts: 1},
	}
	run.Finish()
	return run
}

func TestRequestShapeChangesTargetHash(t *testing.T) {
	base := passingRun()
	base.Kind = result.KindBaseline

	// A candidate with a different request shape must not share the baseline's
	// target hash, so the comparison reports it as incompatible rather than
	// silently comparing different requests.
	temp := 0.5
	candidate := passingRunWithRequest(config.RequestConfig{Temperature: &temp})

	if base.Target.TargetHash == candidate.Target.TargetHash {
		t.Fatal("expected a different target hash for a different request shape")
	}
	if base.Target.RequestHash != "" {
		t.Errorf("expected no request hash for a default run, got %q", base.Target.RequestHash)
	}
	if candidate.Target.RequestHash == "" {
		t.Error("expected a request hash for a run with a configured request shape")
	}

	comparison, err := Compare(base, candidate, CompareOptions{})
	if err != nil {
		t.Fatalf("compare failed: %v", err)
	}
	if comparison.Status != StatusIncompatible {
		t.Fatalf("status = %q, want %q", comparison.Status, StatusIncompatible)
	}
	if ExitCodeForComparison(comparison) != 2 {
		t.Fatalf("unexpected exit code %d", ExitCodeForComparison(comparison))
	}
}

func TestRequestShapeHashIsStableForEqualShapes(t *testing.T) {
	temp := 0.25
	req := config.RequestConfig{Temperature: &temp, SystemPrompt: "same"}
	first := passingRunWithRequest(req)
	second := passingRunWithRequest(req)

	if first.Target.TargetHash != second.Target.TargetHash {
		t.Fatal("expected equal request shapes to produce equal target hashes")
	}
	if first.Target.RequestHash != second.Target.RequestHash {
		t.Fatal("expected equal request shapes to produce equal request hashes")
	}
}
