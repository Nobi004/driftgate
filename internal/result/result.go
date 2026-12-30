package result

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"sort"
	"time"

	"github.com/nobi004/driftgate/internal/config"
)

const (
	SchemaVersion = 2
	// HashVersion changes when the same suite no longer means the same
	// request or check, so an artifact from before the change is refused.
	// Version 3: providers no longer send a default temperature, Anthropic
	// uses structured outputs, and case-insensitive regex matches correctly.
	HashVersion = 3

	KindRun        = "run"
	KindBaseline   = "baseline"
	KindComparison = "comparison"

	ExecutionModeLive         = "live"
	ExecutionModeRecordedDemo = "recorded_demo"

	StatusPass     = "pass"
	StatusFail     = "fail"
	StatusError    = "error"
	StatusSkipped  = "skipped"
	StatusCanceled = "canceled"

	ErrorProvider  = "provider"
	ErrorAssertion = "assertion"
	ErrorInternal  = "internal"
	ErrorTimeout   = "timeout"
)

type RunArtifact struct {
	SchemaVersion int          `json:"schema_version"`
	Kind          string       `json:"kind"`
	RunID         string       `json:"run_id"`
	SuiteID       string       `json:"suite_id"`
	CLIVersion    string       `json:"cli_version"`
	CreatedAt     time.Time    `json:"created_at"`
	FinishedAt    time.Time    `json:"finished_at"`
	ExecutionMode string       `json:"execution_mode"`
	HashVersion   int          `json:"hash_version"`
	ContractHash  string       `json:"contract_hash"`
	Config        RunConfig    `json:"config"`
	Target        Target       `json:"target"`
	Selection     Selection    `json:"selection"`
	Cases         []CaseResult `json:"cases"`
	Summary       Summary      `json:"summary"`
	Verdict       Verdict      `json:"verdict"`
	filtered      int          `json:"-"`
}

type RunConfig struct {
	TimeoutMS   int       `json:"timeout_ms"`
	Concurrency int       `json:"concurrency"`
	Repeat      int       `json:"repeat"`
	MaxRequests int       `json:"max_requests"`
	MaxRetries  int       `json:"max_retries"`
	Policy      RunPolicy `json:"policy"`
}

type RunPolicy struct {
	MinCasePassRate   float64 `json:"min_case_pass_rate"`
	MaxRegressedCases int     `json:"max_regressed_cases"`
}

type Target struct {
	Provider       string   `json:"provider"`
	RequestedModel string   `json:"requested_model"`
	ActualModels   []string `json:"actual_models,omitempty"`
	EndpointHash   string   `json:"endpoint_hash,omitempty"`
	RequestHash    string   `json:"request_hash,omitempty"`
	TargetHash     string   `json:"target_hash"`
}

type Selection struct {
	CaseIDs    []string `json:"case_ids"`
	SkippedIDs []string `json:"skipped_ids,omitempty"`
	Tag        *string  `json:"tag"`
}

type CaseResult struct {
	ID               string         `json:"id"`
	Name             string         `json:"name"`
	Tags             []string       `json:"tags,omitempty"`
	Status           string         `json:"status"`
	PassedSamples    int            `json:"passed_samples"`
	EvaluatedSamples int            `json:"evaluated_samples"`
	PassRate         *float64       `json:"pass_rate"`
	ObservedFlaky    bool           `json:"observed_flaky"`
	PromptHash       string         `json:"prompt_hash"`
	AssertionHash    string         `json:"assertion_hash"`
	DurationMS       int64          `json:"duration_ms"`
	Latency          Latency        `json:"latency"`
	Error            *ErrorDetail   `json:"error,omitempty"`
	Samples          []SampleResult `json:"samples,omitempty"`
}

type SampleResult struct {
	Index       int                `json:"index"`
	Status      string             `json:"status"`
	DurationMS  int64              `json:"duration_ms"`
	Attempts    int                `json:"attempts"`
	ActualModel string             `json:"actual_model,omitempty"`
	StopReason  string             `json:"stop_reason,omitempty"`
	TokensIn    *int               `json:"tokens_in"`
	TokensOut   *int               `json:"tokens_out"`
	Error       *ErrorDetail       `json:"error,omitempty"`
	Assertions  []AssertionOutcome `json:"assertions,omitempty"`
	Content     *SampleContent     `json:"content,omitempty"`
}

type SampleContent struct {
	Output          string `json:"output,omitempty"`
	OutputTruncated bool   `json:"output_truncated"`
}

type AssertionOutcome struct {
	Index   int    `json:"index"`
	Type    string `json:"type"`
	Passed  bool   `json:"passed"`
	Code    string `json:"code"`
	Message string `json:"message,omitempty"`
}

type ErrorDetail struct {
	Code       string `json:"code"`
	Message    string `json:"message"`
	HTTPStatus *int   `json:"http_status,omitempty"`
}

type Summary struct {
	Passed        int     `json:"passed"`
	Failed        int     `json:"failed"`
	Errored       int     `json:"errored"`
	Skipped       int     `json:"skipped"`
	Canceled      int     `json:"canceled"`
	Filtered      int     `json:"filtered"`
	Samples       int     `json:"samples"`
	Attempts      int     `json:"attempts"`
	DurationMS    int64   `json:"duration_ms"`
	TokensIn      int     `json:"tokens_in"`
	TokensOut     int     `json:"tokens_out"`
	UsageComplete bool    `json:"usage_complete"`
	Latency       Latency `json:"latency"`
}

type Latency struct {
	SampleCount int  `json:"sample_count"`
	P50MS       *int `json:"p50_ms"`
	P95MS       *int `json:"p95_ms"`
}

type Verdict struct {
	Passed  bool            `json:"passed"`
	Reasons []VerdictReason `json:"reasons,omitempty"`
}

type VerdictReason struct {
	Code    string  `json:"code"`
	Message string  `json:"message"`
	CaseID  *string `json:"case_id,omitempty"`
}

type ValidationError struct {
	Err error
}

func (e ValidationError) Error() string {
	return e.Err.Error()
}

func (e ValidationError) Unwrap() error {
	return e.Err
}

func IsValidationError(err error) bool {
	var validationErr ValidationError
	return errors.As(err, &validationErr)
}

func NewRunArtifact(plan *config.ResolvedSuite, cliVersion string) *RunArtifact {
	now := time.Now().UTC()
	tag := (*string)(nil)
	caseIDs := make([]string, 0, len(plan.Tests))
	skippedIDs := make([]string, 0, len(plan.Skipped))
	endpointHash := hashString(plan.BaseURL)
	if plan.Provider == "http" {
		endpointHash = hashJSON(plan.HTTP)
	}
	// The request hash is empty unless the suite overrides the request shape.
	// Suites that do not configure it keep their previous target hash, so an
	// existing baseline stays comparable.
	requestHash := ""
	if plan.RequestConfigured() {
		requestHash = hashJSON(plan.Request)
	}
	artifact := &RunArtifact{
		SchemaVersion: SchemaVersion,
		Kind:          KindRun,
		RunID:         newRunID(),
		SuiteID:       plan.SuiteID,
		CLIVersion:    cliVersion,
		CreatedAt:     now,
		ExecutionMode: ExecutionModeLive,
		HashVersion:   HashVersion,
		Config: RunConfig{
			TimeoutMS:   int(plan.Timeout.Milliseconds()),
			Concurrency: plan.Concurrency,
			Repeat:      plan.Repeat,
			MaxRequests: plan.MaxRequests,
			MaxRetries:  plan.MaxRetries,
			Policy: RunPolicy{
				MinCasePassRate:   nonzeroFloat(plan.MinCasePassRate, 1),
				MaxRegressedCases: plan.MaxRegressedCases,
			},
		},
		Target: Target{
			Provider:       plan.Provider,
			RequestedModel: plan.Model,
			EndpointHash:   endpointHash,
			RequestHash:    requestHash,
		},
		Selection: Selection{Tag: tag},
		filtered:  plan.Filtered,
	}

	for _, test := range plan.Tests {
		caseIDs = append(caseIDs, test.ID)
		artifact.Cases = append(artifact.Cases, CaseResult{
			ID:            test.ID,
			Name:          test.Name,
			Tags:          append([]string(nil), test.Tags...),
			Status:        StatusError,
			PromptHash:    hashString(test.RenderedPrompt),
			AssertionHash: hashJSON(test.Assertions),
		})
	}
	for _, test := range plan.Skipped {
		skippedIDs = append(skippedIDs, test.ID)
	}
	sort.Strings(caseIDs)
	sort.Strings(skippedIDs)
	artifact.Selection.CaseIDs = caseIDs
	artifact.Selection.SkippedIDs = skippedIDs
	artifact.Target.TargetHash = hashJSON(map[string]any{
		"provider":       artifact.Target.Provider,
		"requestedModel": artifact.Target.RequestedModel,
		"endpointHash":   artifact.Target.EndpointHash,
		"requestHash":    artifact.Target.RequestHash,
	})
	artifact.ContractHash = hashJSON(map[string]any{
		"suiteID": artifact.SuiteID,
		"target":  artifact.Target,
		"config":  artifact.Config,
		"cases":   artifact.caseDefinitionsForHash(),
	})
	return artifact
}

func (r *RunArtifact) SetTag(tag string) {
	if tag == "" {
		r.Selection.Tag = nil
		return
	}
	copied := tag
	r.Selection.Tag = &copied
}

func (r *RunArtifact) Finish() {
	r.FinishedAt = time.Now().UTC()
	r.Recalculate()
}

func (r *RunArtifact) Recalculate() {
	r.collectActualModels()
	r.recalculateCases()
	r.recalculateSummary()
	r.recalculateVerdict()
}

func (r *RunArtifact) Passed() bool {
	r.Recalculate()
	return r.Verdict.Passed
}

func (r *RunArtifact) HasExecutionError() bool {
	r.Recalculate()
	return r.Summary.Errored > 0
}

func (r *RunArtifact) HasCanceled() bool {
	r.Recalculate()
	return r.Summary.Canceled > 0
}

func (r *RunArtifact) HasPolicyFailure() bool {
	r.Recalculate()
	return r.Summary.Failed > 0
}

func ExitCodeForRun(r *RunArtifact) int {
	switch {
	case r.HasCanceled():
		return 130
	case r.HasExecutionError():
		return 3
	case r.HasPolicyFailure():
		return 1
	default:
		return 0
	}
}

func ValidateRunArtifact(r *RunArtifact) error {
	if r == nil {
		return ValidationError{Err: fmt.Errorf("run artifact is nil")}
	}
	if r.SchemaVersion < SchemaVersion {
		return ValidationError{Err: fmt.Errorf("artifact uses schema_version %d but this release needs %d; run the suite again and accept a new baseline", r.SchemaVersion, SchemaVersion)}
	}
	if r.SchemaVersion > SchemaVersion {
		return ValidationError{Err: fmt.Errorf("unsupported schema_version %d", r.SchemaVersion)}
	}
	if r.Kind != KindRun {
		return ValidationError{Err: fmt.Errorf("artifact kind must be %q", KindRun)}
	}
	if r.RunID == "" || r.SuiteID == "" || r.CLIVersion == "" || r.ExecutionMode == "" {
		return ValidationError{Err: fmt.Errorf("run artifact is missing required identity fields")}
	}
	if r.ExecutionMode != ExecutionModeLive && r.ExecutionMode != ExecutionModeRecordedDemo {
		return ValidationError{Err: fmt.Errorf("unknown execution_mode %q", r.ExecutionMode)}
	}
	if r.HashVersion != HashVersion {
		if r.HashVersion > HashVersion {
			return ValidationError{Err: fmt.Errorf("artifact uses hash_version %d but this release supports %d; use a newer release", r.HashVersion, HashVersion)}
		}
		return ValidationError{Err: fmt.Errorf("artifact uses hash_version %d but this release needs %d; run the suite again and accept a new baseline", r.HashVersion, HashVersion)}
	}
	if r.ContractHash == "" || r.Target.TargetHash == "" {
		return ValidationError{Err: fmt.Errorf("run artifact is missing required hashes")}
	}
	if len(r.Cases) == 0 || len(r.Selection.CaseIDs) != len(r.Cases) {
		return ValidationError{Err: fmt.Errorf("artifact must contain selected cases")}
	}
	if r.Config.Repeat < 1 || r.Config.Repeat > 20 || r.Config.Policy.MinCasePassRate <= 0 || r.Config.Policy.MinCasePassRate > 1 || math.IsNaN(r.Config.Policy.MinCasePassRate) || r.Config.Policy.MaxRegressedCases < 0 {
		return ValidationError{Err: fmt.Errorf("invalid artifact repeat or policy")}
	}
	selected := map[string]bool{}
	for _, id := range r.Selection.CaseIDs {
		if id == "" || selected[id] {
			return ValidationError{Err: fmt.Errorf("invalid or duplicate selected case id")}
		}
		selected[id] = true
	}
	for i, c := range r.Cases {
		if c.Status == StatusSkipped {
			return ValidationError{Err: fmt.Errorf("selected case cannot be skipped")}
		}
		if !selected[c.ID] {
			return ValidationError{Err: fmt.Errorf("case %q is duplicate or not selected", c.ID)}
		}
		delete(selected, c.ID)
		if c.PromptHash == "" || c.AssertionHash == "" {
			return ValidationError{Err: fmt.Errorf("case %q is missing hashes; rerun with the current CLI", c.ID)}
		}
		if (c.Status == StatusPass || c.Status == StatusFail) && len(c.Samples) != r.Config.Repeat {
			return ValidationError{Err: fmt.Errorf("case %q has incomplete samples", c.ID)}
		}
		if c.ID == "" || c.Name == "" {
			return ValidationError{Err: fmt.Errorf("case %d is missing id or name", i)}
		}
		if !validStatus(c.Status) {
			return ValidationError{Err: fmt.Errorf("case %q has unknown status %q", c.ID, c.Status)}
		}
		for j, s := range c.Samples {
			for _, a := range s.Assertions {
				if s.Status == StatusPass && !a.Passed {
					return ValidationError{Err: fmt.Errorf("passing sample contains a failed assertion")}
				}
			}
			if s.Index != j+1 || s.Index > r.Config.Repeat {
				return ValidationError{Err: fmt.Errorf("case %q sample %d has invalid index", c.ID, j)}
			}
			if !validStatus(s.Status) {
				return ValidationError{Err: fmt.Errorf("case %q sample %d has unknown status %q", c.ID, j, s.Status)}
			}
			if s.Status == StatusSkipped {
				return ValidationError{Err: fmt.Errorf("selected case sample cannot be skipped")}
			}
		}
	}
	return nil
}

func Error(code, message string) *ErrorDetail {
	return &ErrorDetail{Code: code, Message: message}
}

func caseIDPtr(id string) *string {
	return &id
}

func validStatus(status string) bool {
	switch status {
	case StatusPass, StatusFail, StatusError, StatusSkipped, StatusCanceled:
		return true
	default:
		return false
	}
}

func (r *RunArtifact) collectActualModels() {
	models := map[string]bool{}
	for _, c := range r.Cases {
		for _, s := range c.Samples {
			if s.ActualModel != "" {
				models[s.ActualModel] = true
			}
		}
	}
	r.Target.ActualModels = r.Target.ActualModels[:0]
	for model := range models {
		r.Target.ActualModels = append(r.Target.ActualModels, model)
	}
	sort.Strings(r.Target.ActualModels)
}

func (r *RunArtifact) recalculateCases() {
	minPassRate := nonzeroFloat(r.Config.Policy.MinCasePassRate, 1)
	for i := range r.Cases {
		c := &r.Cases[i]
		if len(c.Samples) == 0 {
			c.PassedSamples = 0
			c.EvaluatedSamples = 0
			c.PassRate = nil
			c.ObservedFlaky = false
			c.Latency = Latency{}
			if c.Status == "" {
				c.Status = StatusError
			}
			continue
		}
		passedSamples := 0
		evaluatedSamples := 0
		successDurations := []int{}
		hasFail := false
		hasPass := false
		hasError := false
		hasCanceled := false
		for _, s := range c.Samples {
			switch s.Status {
			case StatusPass:
				passedSamples++
				evaluatedSamples++
				hasPass = true
				successDurations = append(successDurations, int(s.DurationMS))
			case StatusFail:
				evaluatedSamples++
				hasFail = true
			case StatusError:
				hasError = true
			case StatusCanceled:
				hasCanceled = true
			}
		}
		c.PassedSamples = passedSamples
		c.EvaluatedSamples = evaluatedSamples
		if evaluatedSamples > 0 {
			rate := float64(passedSamples) / float64(evaluatedSamples)
			c.PassRate = &rate
		} else {
			c.PassRate = nil
		}
		c.ObservedFlaky = hasPass && hasFail
		c.Latency = latencyFromDurations(successDurations)
		switch {
		case hasCanceled:
			c.Status = StatusCanceled
		case hasError:
			c.Status = StatusError
		case c.PassRate != nil && *c.PassRate < minPassRate:
			c.Status = StatusFail
		default:
			c.Status = StatusPass
			c.Error = nil
		}
	}
}

func (r *RunArtifact) recalculateSummary() {
	var summary Summary
	summary.UsageComplete = true
	successDurations := []int{}
	for _, c := range r.Cases {
		switch c.Status {
		case StatusPass:
			summary.Passed++
		case StatusFail:
			summary.Failed++
		case StatusError:
			summary.Errored++
		case StatusSkipped:
			summary.Skipped++
		case StatusCanceled:
			summary.Canceled++
		}
		summary.DurationMS += c.DurationMS
		for _, s := range c.Samples {
			summary.Samples++
			if s.Attempts == 0 {
				summary.Attempts++
			} else {
				summary.Attempts += s.Attempts
			}
			if s.Status == StatusPass {
				successDurations = append(successDurations, int(s.DurationMS))
			}
			if s.TokensIn == nil || s.TokensOut == nil {
				summary.UsageComplete = false
			}
			if s.TokensIn != nil {
				summary.TokensIn += *s.TokensIn
			}
			if s.TokensOut != nil {
				summary.TokensOut += *s.TokensOut
			}
		}
	}
	summary.Skipped += len(r.Selection.SkippedIDs)
	summary.Filtered = r.filtered
	summary.Latency = latencyFromDurations(successDurations)
	r.Summary = summary
}

func (r *RunArtifact) recalculateVerdict() {
	reasons := []VerdictReason{}
	for _, c := range r.Cases {
		switch c.Status {
		case StatusFail:
			reasons = append(reasons, VerdictReason{
				Code:    "case_failed",
				Message: "case failed one or more assertions",
				CaseID:  caseIDPtr(c.ID),
			})
		case StatusError:
			reasons = append(reasons, VerdictReason{
				Code:    "case_error",
				Message: "case had an execution error",
				CaseID:  caseIDPtr(c.ID),
			})
		case StatusCanceled:
			reasons = append(reasons, VerdictReason{
				Code:    "case_canceled",
				Message: "case was canceled",
				CaseID:  caseIDPtr(c.ID),
			})
		}
	}
	r.Verdict = Verdict{Passed: len(reasons) == 0, Reasons: reasons}
}

func (r *RunArtifact) caseDefinitionsForHash() []map[string]string {
	defs := make([]map[string]string, 0, len(r.Cases))
	for _, c := range r.Cases {
		defs = append(defs, map[string]string{
			"id":             c.ID,
			"prompt_hash":    c.PromptHash,
			"assertion_hash": c.AssertionHash,
		})
	}
	sort.Slice(defs, func(i, j int) bool { return defs[i]["id"] < defs[j]["id"] })
	return defs
}

func latencyFromDurations(values []int) Latency {
	if len(values) == 0 {
		return Latency{}
	}
	sort.Ints(values)
	p50 := nearestRank(values, 0.50)
	p95 := nearestRank(values, 0.95)
	return Latency{SampleCount: len(values), P50MS: &p50, P95MS: &p95}
}

func nearestRank(sorted []int, percentile float64) int {
	if len(sorted) == 0 {
		return 0
	}
	rank := int(percentile*float64(len(sorted)) + 0.999999999)
	if rank < 1 {
		rank = 1
	}
	if rank > len(sorted) {
		rank = len(sorted)
	}
	return sorted[rank-1]
}

func hashString(value string) string {
	if value == "" {
		return ""
	}
	sum := sha256.Sum256([]byte(value))
	return hex.EncodeToString(sum[:])
}

func hashJSON(value any) string {
	data, err := json.Marshal(value)
	if err != nil {
		return ""
	}
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

func nonzeroFloat(value, fallback float64) float64 {
	if value == 0 {
		return fallback
	}
	return value
}

func newRunID() string {
	var raw [16]byte
	if _, err := rand.Read(raw[:]); err != nil {
		return time.Now().UTC().Format("20060102T150405.000000000")
	}
	return hex.EncodeToString(raw[:])
}
