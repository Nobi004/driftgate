package baseline

import (
	"testing"
	"time"

	"github.com/nobi004/driftgate/internal/assertion"
	"github.com/nobi004/driftgate/internal/config"
	"github.com/nobi004/driftgate/internal/result"
)

// buildSuite creates a resolved suite with the given test count.
func buildSuite(t *testing.T, count int) *config.ResolvedSuite {
	t.Helper()
	tests := make([]config.ResolvedTest, 0, count)
	for i := 0; i < count; i++ {
		compiled, err := assertion.Compile(assertion.Config{Type: "contains", Value: "ok"})
		if err != nil {
			t.Fatal(err)
		}
		tests = append(tests, config.ResolvedTest{
			ID:             "case-" + string(rune('a'+i)),
			Name:           "Case",
			Prompt:         "prompt",
			RenderedPrompt: "prompt",
			Assertions:     []config.AssertionConfig{{Type: "contains", Value: "ok"}},
			Compiled:       []assertion.Assertion{compiled},
		})
	}
	return &config.ResolvedSuite{
		Version:     1,
		SuiteID:     "qa-suite",
		Provider:    "http",
		Model:       "",
		Timeout:     5 * time.Second,
		Concurrency: 1,
		Repeat:      1,
		MaxRequests: 100,
		MaxRetries:  0,
		Tests:       tests,
	}
}

// TestPreviewComparisonReportsOnlyContractDifferences guards the pre-flight
// baseline compatibility check used by `driftgate run --compare`.
//
// The check compares a *preview* artifact that has no samples yet, so every
// case still carries the placeholder StatusError from NewRunArtifact. A
// correct compatibility check must report only contract-level differences
// (suite_id, repeat, policy, target, assertion/prompt hashes, case set).
//
// It must never report candidate_error or case_error, because those codes
// describe *execution* outcomes, and the preview has not executed anything.
func TestPreviewComparisonReportsOnlyContractDifferences(t *testing.T) {
	plan := buildSuite(t, 3)

	// Baseline: a fully executed, passing run.
	base := result.NewRunArtifact(plan, "test")
	for i := range base.Cases {
		base.Cases[i].Status = result.StatusPass
		base.Cases[i].Samples = []result.SampleResult{{
			Index:      1,
			Status:     result.StatusPass,
			DurationMS: 1,
			Attempts:   1,
		}}
	}
	base.Finish()
	base.Kind = result.KindBaseline

	// Preview: what `driftgate run --compare` builds before executing.
	preview := result.NewRunArtifact(plan, "test")

	comparison, err := CompareContract(base, preview, CompareOptions{})
	if err != nil {
		t.Fatalf("compare: %v", err)
	}

	for _, diff := range comparison.Differences {
		switch diff.Code {
		case "candidate_error", "case_error":
			t.Errorf("preview comparison reported execution difference %q (%s); "+
				"a preview has not executed any case and must not report execution outcomes",
				diff.Code, diff.Message)
		}
	}
}

// TestPreviewComparisonDetectsAssertionChange proves the compatibility check
// still catches a changed assertion, which is its actual purpose.
func TestPreviewComparisonDetectsAssertionChange(t *testing.T) {
	plan := buildSuite(t, 1)

	base := result.NewRunArtifact(plan, "test")
	base.Cases[0].Status = result.StatusPass
	base.Cases[0].Samples = []result.SampleResult{{
		Index: 1, Status: result.StatusPass, DurationMS: 1, Attempts: 1,
	}}
	base.Finish()
	base.Kind = result.KindBaseline

	// Same suite, different assertion value => different assertion hash.
	changedPlan := buildSuite(t, 1)
	changedPlan.Tests[0].Assertions = []config.AssertionConfig{{Type: "contains", Value: "different"}}
	changedPlan.Tests[0].Compiled[0], _ = assertion.Compile(assertion.Config{Type: "contains", Value: "different"})
	preview := result.NewRunArtifact(changedPlan, "test")

	comparison, err := CompareContract(base, preview, CompareOptions{})
	if err != nil {
		t.Fatalf("compare: %v", err)
	}
	if comparison.Status != StatusIncompatible {
		t.Fatalf("expected incompatible, got %q", comparison.Status)
	}

	found := false
	for _, diff := range comparison.Differences {
		if diff.Code == "assertions_changed" {
			found = true
		}
	}
	if !found {
		t.Errorf("expected assertions_changed difference, got %+v", comparison.Differences)
	}
}

// TestPreviewComparisonDetectsCaseSetChange proves added/removed cases are
// still reported by the pre-flight check.
func TestPreviewComparisonDetectsCaseSetChange(t *testing.T) {
	basePlan := buildSuite(t, 2)
	base := result.NewRunArtifact(basePlan, "test")
	for i := range base.Cases {
		base.Cases[i].Status = result.StatusPass
		base.Cases[i].Samples = []result.SampleResult{{
			Index: 1, Status: result.StatusPass, DurationMS: 1, Attempts: 1,
		}}
	}
	base.Finish()
	base.Kind = result.KindBaseline

	preview := result.NewRunArtifact(buildSuite(t, 3), "test")

	comparison, err := CompareContract(base, preview, CompareOptions{})
	if err != nil {
		t.Fatalf("compare: %v", err)
	}
	if comparison.Status != StatusIncompatible {
		t.Fatalf("expected incompatible, got %q", comparison.Status)
	}

	found := false
	for _, diff := range comparison.Differences {
		if diff.Code == "case_added" {
			found = true
		}
	}
	if !found {
		t.Errorf("expected case_added difference, got %+v", comparison.Differences)
	}
}
