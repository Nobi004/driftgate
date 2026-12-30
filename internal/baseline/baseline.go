package baseline

import (
	"bytes"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/nobi004/driftgate/internal/jsonutil"
	"github.com/nobi004/driftgate/internal/result"
)

const (
	StatusPass         = "pass"
	StatusFail         = "fail"
	StatusIncompatible = "incompatible"
	StatusError        = "error"
)

type CompareOptions struct {
	AllowTargetChange bool
	AllowCaseChanges  bool
	allowRecordedDemo bool
}

// CompareContract checks whether a candidate suite is still compatible with an
// accepted baseline, ignoring execution outcomes.
//
// This is used for the pre-flight check in `driftgate run --compare`, where
// the candidate has not been executed yet. Comparing a not-yet-executed
// candidate through Compare would report every case as an execution error,
// because a planned case has no samples and therefore no observed outcome.
// Those codes describe execution results, so they are excluded here.
func CompareContract(base, candidate *result.RunArtifact, opts CompareOptions) (*ComparisonArtifact, error) {
	if base != nil && base.ExecutionMode == result.ExecutionModeRecordedDemo || candidate != nil && candidate.ExecutionMode == result.ExecutionModeRecordedDemo {
		return nil, fmt.Errorf("recorded demo artifacts cannot be used for production baseline comparison")
	}
	if err := validateRunLike(base, result.KindBaseline); err != nil {
		return nil, fmt.Errorf("invalid baseline: %w", err)
	}
	if err := result.ValidateRunArtifact(candidate); err != nil {
		return nil, fmt.Errorf("invalid candidate: %w", err)
	}

	comparison := &ComparisonArtifact{
		SchemaVersion:  result.SchemaVersion,
		Kind:           result.KindComparison,
		ComparisonID:   newID(),
		CreatedAt:      time.Now().UTC(),
		SuiteID:        candidate.SuiteID,
		BaselineRunID:  base.RunID,
		CandidateRunID: candidate.RunID,
		Status:         StatusPass,
	}

	if base.SuiteID != candidate.SuiteID {
		comparison.add("suite_changed", "suite_id differs between baseline and candidate", nil)
	}
	if base.Config.Repeat != candidate.Config.Repeat {
		comparison.add("repeat_changed", "repeat differs between baseline and candidate", nil)
	}
	if base.Config.Policy != candidate.Config.Policy {
		comparison.add("policy_changed", "policy differs from accepted baseline", nil)
	}
	if base.Target.TargetHash != candidate.Target.TargetHash && !opts.AllowTargetChange {
		comparison.add("target_changed", "the provider, model, endpoint or request settings changed", nil)
	}

	baseCases := casesByID(base.Cases)
	candidateCases := casesByID(candidate.Cases)
	for _, id := range sortedCaseIDs(baseCases) {
		baseCase := baseCases[id]
		candidateCase, ok := candidateCases[id]
		if !ok {
			if !opts.AllowCaseChanges {
				comparison.add("case_removed", "baseline case is missing in candidate", &id)
			}
			continue
		}
		if baseCase.PromptHash != candidateCase.PromptHash {
			comparison.add("prompt_changed", "the prompt of this case changed", &id)
		}
		if baseCase.AssertionHash != candidateCase.AssertionHash {
			comparison.add("assertions_changed", "the assertions of this case changed", &id)
		}
	}
	if !opts.AllowCaseChanges {
		for _, id := range sortedCaseIDs(candidateCases) {
			if _, ok := baseCases[id]; !ok {
				comparison.add("case_added", "candidate contains a case absent from baseline", &id)
			}
		}
	}

	comparison.recalculateStatus(base.Config.Policy.MaxRegressedCases)
	return comparison, nil
}

type ComparisonArtifact struct {
	SchemaVersion  int          `json:"schema_version"`
	Kind           string       `json:"kind"`
	ComparisonID   string       `json:"comparison_id"`
	CreatedAt      time.Time    `json:"created_at"`
	SuiteID        string       `json:"suite_id"`
	BaselineRunID  string       `json:"baseline_run_id"`
	CandidateRunID string       `json:"candidate_run_id"`
	Status         string       `json:"status"`
	Differences    []Difference `json:"differences,omitempty"`
}

type Difference struct {
	Code    string  `json:"code"`
	Message string  `json:"message"`
	CaseID  *string `json:"case_id,omitempty"`
}

func LoadArtifact(path string) (*result.RunArtifact, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read artifact: %w", err)
	}
	var artifact result.RunArtifact
	if err := jsonutil.Validate(data); err != nil {
		return nil, fmt.Errorf("parse artifact: %w", err)
	}
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&artifact); err != nil {
		return nil, fmt.Errorf("parse artifact: %w", err)
	}
	if err := dec.Decode(new(any)); err != io.EOF {
		return nil, fmt.Errorf("artifact must contain exactly one JSON value")
	}
	return &artifact, nil
}

func Accept(run *result.RunArtifact, path string, force bool) (*result.RunArtifact, error) {
	if err := result.ValidateRunArtifact(run); err != nil {
		return nil, err
	}
	if run.ExecutionMode != result.ExecutionModeLive {
		return nil, fmt.Errorf("only live runs can be accepted as baselines")
	}
	run.Recalculate()
	if !run.Verdict.Passed {
		return nil, fmt.Errorf("only passing runs can be accepted as baselines")
	}

	baseline := cloneRun(run)
	baseline.Kind = result.KindBaseline
	if err := writeArtifact(path, baseline, force); err != nil {
		return nil, err
	}
	return baseline, nil
}

func Compare(base, candidate *result.RunArtifact, opts CompareOptions) (*ComparisonArtifact, error) {
	if base != nil && base.ExecutionMode == result.ExecutionModeRecordedDemo || candidate != nil && candidate.ExecutionMode == result.ExecutionModeRecordedDemo {
		return nil, fmt.Errorf("recorded demo artifacts cannot be used for production baseline comparison")
	}
	return compare(base, candidate, opts)
}

func CompareRecordedDemo(base, candidate *result.RunArtifact, opts CompareOptions) (*ComparisonArtifact, error) {
	opts.allowRecordedDemo = true
	return compare(base, candidate, opts)
}

func compare(base, candidate *result.RunArtifact, opts CompareOptions) (*ComparisonArtifact, error) {
	if err := validateRunLike(base, result.KindBaseline); err != nil {
		return nil, fmt.Errorf("invalid baseline: %w", err)
	}
	if err := result.ValidateRunArtifact(candidate); err != nil {
		return nil, fmt.Errorf("invalid candidate: %w", err)
	}
	if !opts.allowRecordedDemo && (base.ExecutionMode == result.ExecutionModeRecordedDemo || candidate.ExecutionMode == result.ExecutionModeRecordedDemo) {
		return nil, fmt.Errorf("recorded demo artifacts cannot be used for production baseline comparison")
	}
	base.Recalculate()
	candidate.Recalculate()

	comparison := &ComparisonArtifact{
		SchemaVersion:  result.SchemaVersion,
		Kind:           result.KindComparison,
		ComparisonID:   newID(),
		CreatedAt:      time.Now().UTC(),
		SuiteID:        candidate.SuiteID,
		BaselineRunID:  base.RunID,
		CandidateRunID: candidate.RunID,
		Status:         StatusPass,
	}

	if base.SuiteID != candidate.SuiteID {
		comparison.add("suite_changed", "suite_id differs between baseline and candidate", nil)
	}
	if base.Config.Repeat != candidate.Config.Repeat {
		comparison.add("repeat_changed", "repeat differs between baseline and candidate", nil)
	}
	if base.Config.Policy != candidate.Config.Policy {
		comparison.add("policy_changed", "policy differs from accepted baseline", nil)
	}
	if base.Target.TargetHash != candidate.Target.TargetHash && !opts.AllowTargetChange {
		comparison.add("target_changed", "the provider, model, endpoint or request settings changed", nil)
	}
	if candidate.Summary.Errored > 0 || candidate.Summary.Canceled > 0 {
		comparison.add("candidate_error", "candidate run contains execution errors or cancellations", nil)
	}

	baseCases := casesByID(base.Cases)
	candidateCases := casesByID(candidate.Cases)
	for _, id := range sortedCaseIDs(baseCases) {
		baseCase := baseCases[id]
		candidateCase, ok := candidateCases[id]
		if !ok {
			if !opts.AllowCaseChanges {
				comparison.add("case_removed", "baseline case is missing in candidate", &id)
			}
			continue
		}
		if baseCase.PromptHash != candidateCase.PromptHash {
			comparison.add("prompt_changed", "the prompt of this case changed", &id)
		}
		if baseCase.AssertionHash != candidateCase.AssertionHash {
			comparison.add("assertions_changed", "the assertions of this case changed", &id)
		}
		if candidateCase.Status == result.StatusError || candidateCase.Status == result.StatusCanceled {
			comparison.add("case_error", withReason("candidate case has an execution error or cancellation", candidateCase), &id)
			continue
		}
		if candidateCase.Status == result.StatusFail {
			comparison.add("case_regressed", withReason("candidate case failed", candidateCase), &id)
			continue
		}
		if passRate(candidateCase) < passRate(baseCase) {
			comparison.add("pass_rate_regressed", withReason("candidate pass rate is lower than baseline", candidateCase), &id)
		}
	}
	if !opts.AllowCaseChanges {
		for _, id := range sortedCaseIDs(candidateCases) {
			if _, ok := baseCases[id]; !ok {
				comparison.add("case_added", "candidate contains a case absent from baseline", &id)
			}
		}
	}

	// A warning only: the same request can be answered by a newer model.
	baseModels, candidateModels := strings.Join(base.Target.ActualModels, ", "), strings.Join(candidate.Target.ActualModels, ", ")
	if baseModels != "" && candidateModels != "" && baseModels != candidateModels {
		comparison.add("served_model_changed", "a different model answered than in the baseline", nil)
	}

	comparison.recalculateStatus(base.Config.Policy.MaxRegressedCases)
	return comparison, nil
}

// withReason adds why the first sample that did not pass failed, so that the
// comparison, and the pull request comment made from it, explain themselves.
func withReason(message string, c result.CaseResult) string {
	for _, sample := range c.Samples {
		if sample.Status != result.StatusPass && sample.Error != nil && sample.Error.Message != "" {
			return message + ": " + sample.Error.Message
		}
	}
	return message
}

func WriteComparison(path string, comparison *ComparisonArtifact) error {
	return writeArtifact(path, comparison, true)
}

func ExitCodeForComparison(comparison *ComparisonArtifact) int {
	switch comparison.Status {
	case StatusPass:
		return 0
	case StatusIncompatible:
		return 2
	case StatusError:
		return 3
	default:
		return 1
	}
}

func (c *ComparisonArtifact) add(code, message string, caseID *string) {
	c.Differences = append(c.Differences, Difference{Code: code, Message: message, CaseID: caseID})
}

func (c *ComparisonArtifact) recalculateStatus(maxRegressedCases int) {
	c.Status = StatusPass
	regressedCases := 0
	for _, diff := range c.Differences {
		switch diff.Code {
		case "suite_changed", "repeat_changed", "policy_changed", "target_changed", "case_added", "case_removed", "assertions_changed":
			c.Status = StatusIncompatible
			return
		case "candidate_error", "case_error":
			c.Status = StatusError
		case "pass_rate_regressed":
			regressedCases++
		case "prompt_changed", "served_model_changed":
		default:
			if c.Status == StatusPass {
				c.Status = StatusFail
			}
		}
	}
	if regressedCases > maxRegressedCases && c.Status == StatusPass {
		c.Status = StatusFail
	}
}

func validateRunLike(run *result.RunArtifact, kind string) error {
	if run == nil {
		return fmt.Errorf("artifact is nil")
	}
	if run.Kind != kind {
		return fmt.Errorf("artifact kind must be %q", kind)
	}
	copy := cloneRun(run)
	copy.Kind = result.KindRun
	return result.ValidateRunArtifact(copy)
}

func cloneRun(run *result.RunArtifact) *result.RunArtifact {
	data, _ := json.Marshal(run)
	var cloned result.RunArtifact
	_ = json.Unmarshal(data, &cloned)
	return &cloned
}

func writeArtifact(path string, value any, force bool) error {
	if path == "" {
		return fmt.Errorf("path is required")
	}
	dir := filepath.Dir(path)
	if dir != "." {
		if err := os.MkdirAll(dir, 0755); err != nil {
			return fmt.Errorf("create output directory: %w", err)
		}
	}
	data, err := json.MarshalIndent(value, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	if !force {
		file, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0644)
		if err != nil {
			return fmt.Errorf("create baseline: %w", err)
		}
		defer file.Close()
		_, err = file.Write(data)
		return err
	}
	file, err := os.CreateTemp(dir, ".driftgate-artifact-*")
	if err != nil {
		return err
	}
	defer os.Remove(file.Name())
	if _, err := file.Write(data); err != nil {
		file.Close()
		return err
	}
	if err := file.Sync(); err != nil {
		file.Close()
		return err
	}
	if err := file.Close(); err != nil {
		return err
	}
	return os.Rename(file.Name(), path)
}

func casesByID(cases []result.CaseResult) map[string]result.CaseResult {
	out := make(map[string]result.CaseResult, len(cases))
	for _, c := range cases {
		out[c.ID] = c
	}
	return out
}

func sortedCaseIDs(cases map[string]result.CaseResult) []string {
	ids := make([]string, 0, len(cases))
	for id := range cases {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	return ids
}

func passRate(c result.CaseResult) float64 {
	if c.PassRate == nil {
		return 0
	}
	return *c.PassRate
}

func newID() string {
	var raw [16]byte
	if _, err := rand.Read(raw[:]); err != nil {
		return time.Now().UTC().Format("20060102T150405.000000000")
	}
	return hex.EncodeToString(raw[:])
}
