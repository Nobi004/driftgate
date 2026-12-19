package result

import "testing"

func TestArtifactRejectsInvalidExecutionEvidence(t *testing.T) {
	for name, mutate := range map[string]func(*RunArtifact){
		"empty": func(r *RunArtifact) { r.Cases = nil; r.Selection.CaseIDs = nil },
		"duplicate": func(r *RunArtifact) {
			r.Cases = append(r.Cases, r.Cases[0])
			r.Selection.CaseIDs = append(r.Selection.CaseIDs, r.Selection.CaseIDs[0])
		},
		"missing hash":     func(r *RunArtifact) { r.Cases[0].PromptHash = "" },
		"missing samples":  func(r *RunArtifact) { r.Cases[0].Samples = nil },
		"skipped sample":   func(r *RunArtifact) { r.Cases[0].Samples[0].Status = StatusSkipped },
		"failed assertion": func(r *RunArtifact) { r.Cases[0].Samples[0].Assertions[0].Passed = false },
		"policy":           func(r *RunArtifact) { r.Config.Policy.MinCasePassRate = -1 },
		"selection":        func(r *RunArtifact) { r.Selection.CaseIDs[0] = "other" },
		"sample index":     func(r *RunArtifact) { r.Cases[0].Samples[0].Index = 2 },
	} {
		t.Run(name, func(t *testing.T) {
			r := NewRunArtifact(testPlan(), "test")
			r.Cases[0].Samples = []SampleResult{{Index: 1, Status: StatusPass, Attempts: 1, Assertions: []AssertionOutcome{{Index: 1, Type: "contains", Passed: true}}}}
			r.Finish()
			mutate(r)
			if err := ValidateRunArtifact(r); err == nil {
				t.Fatal("invalid execution evidence accepted")
			}
		})
	}
}
