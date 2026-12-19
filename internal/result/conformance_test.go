package result

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/santhosh-tekuri/jsonschema/v6"
)

// The schemas published in docs/schemas are the contract consumers validate
// against. TestSchemaFilesAreValidJSON only proves those files parse; it does
// not prove that the artifacts DriftGate actually writes conform to them.
//
// These tests close that gap. QA-02 shipped a schema that required a
// non-empty target/requested_model while the http provider correctly emits an
// empty one, so every http run artifact violated the project's own schema
// without any test noticing.

// loadSchema compiles a schema from docs/schemas.
func loadSchema(t *testing.T, name string) *jsonschema.Schema {
	t.Helper()
	path := filepath.Join("..", "..", "docs", "schemas", name)
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", name, err)
	}

	doc, err := jsonschema.UnmarshalJSON(bytes.NewReader(data))
	if err != nil {
		t.Fatalf("parse %s: %v", name, err)
	}

	compiler := jsonschema.NewCompiler()
	if err := compiler.AddResource(name, doc); err != nil {
		t.Fatalf("add %s: %v", name, err)
	}
	schema, err := compiler.Compile(name)
	if err != nil {
		t.Fatalf("compile %s: %v", name, err)
	}
	return schema
}

// validateAgainst checks a marshalled artifact against a schema.
func validateAgainst(t *testing.T, schema *jsonschema.Schema, label string, artifact any) {
	t.Helper()
	data, err := json.Marshal(artifact)
	if err != nil {
		t.Fatalf("marshal %s: %v", label, err)
	}
	doc, err := jsonschema.UnmarshalJSON(bytes.NewReader(data))
	if err != nil {
		t.Fatalf("parse %s: %v", label, err)
	}
	if err := schema.Validate(doc); err != nil {
		t.Errorf("%s does not conform to the published schema: %v", label, err)
	}
}

// sampleRun builds a minimal but complete run artifact.
func sampleRun(provider, model string) *RunArtifact {
	tokensIn := 3
	tokensOut := 4
	passRate := 1.0
	run := &RunArtifact{
		SchemaVersion: SchemaVersion,
		Kind:          KindRun,
		RunID:         "test-run",
		SuiteID:       "schema-suite",
		CLIVersion:    "test",
		CreatedAt:     time.Now().UTC(),
		FinishedAt:    time.Now().UTC(),
		ExecutionMode: ExecutionModeLive,
		HashVersion:   HashVersion,
		ContractHash:  "contract",
		Config: RunConfig{
			TimeoutMS:   30000,
			Concurrency: 5,
			Repeat:      1,
			MaxRequests: 1000,
			MaxRetries:  2,
			Policy:      RunPolicy{MinCasePassRate: 1, MaxRegressedCases: 0},
		},
		Target:        Target{Provider: provider, RequestedModel: model, TargetHash: "target"},
		Selection:     Selection{CaseIDs: []string{"case-1"}},
		Summary:       Summary{Passed: 1, Samples: 1, UsageComplete: true},
		Verdict:       Verdict{Passed: true},
		Cases: []CaseResult{{
			ID:             "case-1",
			Name:           "Case",
			Status:         StatusPass,
			PassedSamples:  1,
			EvaluatedSamples: 1,
			PassRate:       &passRate,
			PromptHash:     "prompt",
			AssertionHash:  "assertion",
			Samples: []SampleResult{{
				Index:      1,
				Status:     StatusPass,
				DurationMS: 1,
				Attempts:   1,
				TokensIn:   &tokensIn,
				TokensOut:  &tokensOut,
			}},
		}},
	}
	return run
}

// TestRunArtifactConformsToPublishedSchema covers both provider shapes: a
// model provider with a populated requested_model, and the http provider which
// legitimately has none.
func TestRunArtifactConformsToPublishedSchema(t *testing.T) {
	schema := loadSchema(t, "run.schema.json")

	validateAgainst(t, schema, "model provider run artifact", sampleRun("groq", "openai/gpt-oss-20b"))
	validateAgainst(t, schema, "http provider run artifact", sampleRun("http", ""))
}

// TestRunSchemaRejectsMissingRequestedModel keeps the model-provider
// constraint enforced after the conditional that QA-02 required.
func TestRunSchemaRejectsMissingRequestedModel(t *testing.T) {
	schema := loadSchema(t, "run.schema.json")

	data, err := json.Marshal(sampleRun("groq", ""))
	if err != nil {
		t.Fatal(err)
	}
	doc, err := jsonschema.UnmarshalJSON(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	if err := schema.Validate(doc); err == nil {
		t.Error("schema accepted a run artifact with no requested_model for a model provider")
	}
}

// TestRunSchemaRejectsRequestedModelForHTTPProvider keeps the http constraint
// enforced: an http artifact must not claim a model.
func TestRunSchemaRejectsRequestedModelForHTTPProvider(t *testing.T) {
	schema := loadSchema(t, "run.schema.json")

	data, err := json.Marshal(sampleRun("http", "openai/gpt-oss-20b"))
	if err != nil {
		t.Fatal(err)
	}
	doc, err := jsonschema.UnmarshalJSON(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	if err := schema.Validate(doc); err == nil {
		t.Error("schema accepted an http run artifact that carries a requested_model")
	}
}

// TestBaselineArtifactConformsToPublishedSchema validates a baseline artifact.
func TestBaselineArtifactConformsToPublishedSchema(t *testing.T) {
	schema := loadSchema(t, "baseline.schema.json")

	run := sampleRun("groq", "openai/gpt-oss-20b")
	run.Kind = KindBaseline
	validateAgainst(t, schema, "baseline artifact", run)
}

// TestComparisonArtifactConformsToPublishedSchema validates a comparison
// artifact in both the passing and failing states.
func TestComparisonArtifactConformsToPublishedSchema(t *testing.T) {
	schema := loadSchema(t, "comparison.schema.json")

	base := map[string]any{
		"schema_version":   SchemaVersion,
		"kind":             KindComparison,
		"comparison_id":    "cmp-1",
		"created_at":       time.Now().UTC(),
		"suite_id":         "schema-suite",
		"baseline_run_id":  "run-1",
		"candidate_run_id": "run-2",
		"status":           "pass",
	}
	validateAgainst(t, schema, "passing comparison artifact", base)

	failing := map[string]any{
		"schema_version":   SchemaVersion,
		"kind":             KindComparison,
		"comparison_id":    "cmp-2",
		"created_at":       time.Now().UTC(),
		"suite_id":         "schema-suite",
		"baseline_run_id":  "run-1",
		"candidate_run_id": "run-2",
		"status":           "fail",
		"differences": []map[string]any{{
			"code":    "case_regressed",
			"message": "candidate case failed",
			"case_id": "case-1",
		}},
	}
	validateAgainst(t, schema, "failing comparison artifact", failing)
}
