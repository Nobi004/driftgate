package result

import (
	"strings"
	"testing"

	"github.com/nobi004/driftgate/internal/config"
)

func TestRunArtifactContractAndValidation(t *testing.T) {
	run := NewRunArtifact(testPlan(), "test-version")
	run.Cases[0].Samples = []SampleResult{
		{
			Index:      1,
			Status:     StatusPass,
			DurationMS: 12,
			Attempts:   1,
			TokensIn:   testIntPtr(3),
			TokensOut:  testIntPtr(5),
			Assertions: []AssertionOutcome{{Index: 1, Type: "contains", Passed: true, Code: "assertion_passed"}},
		},
	}
	run.Finish()

	if err := ValidateRunArtifact(run); err != nil {
		t.Fatalf("valid artifact rejected: %v", err)
	}
	if run.HashVersion != HashVersion {
		t.Fatalf("hash version = %d", run.HashVersion)
	}
	if run.ContractHash == "" || run.Target.TargetHash == "" {
		t.Fatal("expected contract and target hashes")
	}
	if !run.Verdict.Passed {
		t.Fatalf("expected passing verdict: %+v", run.Verdict)
	}
	if run.Summary.Passed != 1 || run.Summary.Samples != 1 || run.Summary.Attempts != 1 {
		t.Fatalf("unexpected summary: %+v", run.Summary)
	}
	if !run.Summary.UsageComplete || run.Summary.TokensIn != 3 || run.Summary.TokensOut != 5 {
		t.Fatalf("unexpected usage summary: %+v", run.Summary)
	}
}

func testIntPtr(v int) *int {
	return &v
}

func TestRunArtifactFailureExitPrecedence(t *testing.T) {
	run := NewRunArtifact(testPlan(), "test")
	run.Cases[0].Samples = []SampleResult{{Index: 1, Status: StatusFail, Attempts: 1, Error: Error(ErrorAssertion, "contains assertion failed")}}
	run.Finish()
	if ExitCodeForRun(run) != 1 {
		t.Fatalf("assertion failure exit = %d", ExitCodeForRun(run))
	}

	run.Cases[0].Samples = []SampleResult{{Index: 1, Status: StatusError, Attempts: 1, Error: Error(ErrorProvider, "provider failed")}}
	run.Finish()
	if ExitCodeForRun(run) != 3 {
		t.Fatalf("provider error exit = %d", ExitCodeForRun(run))
	}

	run.Cases[0].Samples = []SampleResult{{Index: 1, Status: StatusCanceled, Attempts: 1, Error: Error(StatusCanceled, "interrupted")}}
	run.Finish()
	if ExitCodeForRun(run) != 130 {
		t.Fatalf("canceled exit = %d", ExitCodeForRun(run))
	}
}

func TestValidateRunArtifactRejectsUnknownSchemaAndStatus(t *testing.T) {
	run := NewRunArtifact(testPlan(), "test")
	run.Finish()
	run.SchemaVersion = 99
	err := ValidateRunArtifact(run)
	if err == nil || !IsValidationError(err) {
		t.Fatalf("expected validation error for schema version, got %v", err)
	}

	run = NewRunArtifact(testPlan(), "test")
	run.Cases[0].Status = "mystery"
	run.Finish()
	run.Cases[0].Status = "mystery"
	err = ValidateRunArtifact(run)
	if err == nil || !strings.Contains(err.Error(), "unknown status") {
		t.Fatalf("expected status validation error, got %v", err)
	}
}

func TestUnknownUsageIsIncomplete(t *testing.T) {
	run := NewRunArtifact(testPlan(), "test")
	run.Cases[0].Samples = []SampleResult{{Index: 1, Status: StatusPass, Attempts: 1}}
	run.Finish()

	if run.Summary.UsageComplete {
		t.Fatal("usage should be incomplete when tokens are null")
	}
	if run.Summary.TokensIn != 0 || run.Summary.TokensOut != 0 {
		t.Fatalf("unknown usage should not be counted: %+v", run.Summary)
	}
}

func TestRunArtifactMinCasePassRatePolicy(t *testing.T) {
	plan := testPlan()
	plan.Repeat = 2
	plan.MinCasePassRate = 0.5
	run := NewRunArtifact(plan, "test")
	run.Cases[0].Samples = []SampleResult{
		{Index: 1, Status: StatusPass, Attempts: 1},
		{Index: 2, Status: StatusFail, Attempts: 1, Error: Error(ErrorAssertion, "failed")},
	}
	run.Finish()

	if run.Cases[0].Status != StatusPass {
		t.Fatalf("expected case to pass at 50%% threshold, got %q", run.Cases[0].Status)
	}
	if !run.Cases[0].ObservedFlaky {
		t.Fatal("expected mixed pass/fail samples to be marked flaky")
	}
	if ExitCodeForRun(run) != 0 {
		t.Fatalf("expected policy pass exit, got %d", ExitCodeForRun(run))
	}

	run.Config.Policy.MinCasePassRate = 1
	run.Finish()
	if run.Cases[0].Status != StatusFail {
		t.Fatalf("expected case to fail at 100%% threshold, got %q", run.Cases[0].Status)
	}
}

func testPlan() *config.ResolvedSuite {
	return &config.ResolvedSuite{
		Version:         1,
		SuiteID:         "result-suite",
		Provider:        "groq",
		Model:           "test-model",
		Timeout:         config.DefaultTimeout,
		Concurrency:     2,
		Repeat:          1,
		MaxRequests:     10,
		MinCasePassRate: 1,
		Tests: []config.ResolvedTest{
			{
				ID:             "case-one",
				Name:           "Case One",
				RenderedPrompt: "Say hello",
				Assertions: []config.AssertionConfig{
					{Type: "contains", Value: "hello"},
				},
			},
		},
	}
}
