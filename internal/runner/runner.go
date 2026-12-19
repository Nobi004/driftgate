package runner

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/nobi004/driftgate/internal/config"
	"github.com/nobi004/driftgate/internal/provider"
	"github.com/nobi004/driftgate/internal/result"
)

type Runner struct {
	provider provider.Provider
	pool     *WorkerPool
}

type RunOptions struct {
	SuiteFile     string
	TagFilter     string
	Baseline      bool
	Model         string
	Provider      string
	CLIVersion    string
	IncludeOutput bool
}

type Baseline struct {
	RunAt   time.Time           `json:"run_at"`
	Results []result.CaseResult `json:"results"`
}

func New(p provider.Provider, concurrency int) *Runner {
	return &Runner{
		provider: p,
		pool:     NewWorkerPool(concurrency),
	}
}

func (r *Runner) Execute(ctx context.Context, opts RunOptions) (*result.RunArtifact, error) {
	plan, err := config.ResolveSuite(opts.SuiteFile, config.ResolveOptions{
		TagFilter:          opts.TagFilter,
		Model:              opts.Model,
		ModelSet:           opts.Model != "",
		Provider:           opts.Provider,
		ProviderSet:        opts.Provider != "",
		RequireCredentials: false,
	})
	if err != nil {
		return nil, fmt.Errorf("load suite: %w", err)
	}
	return r.ExecutePlan(ctx, plan, opts)
}

func (r *Runner) ExecutePlan(ctx context.Context, plan *config.ResolvedSuite, opts RunOptions) (*result.RunArtifact, error) {
	artifact := result.NewRunArtifact(plan, opts.CLIVersion)
	artifact.SetTag(opts.TagFilter)

	tasks := make([]func() error, 0, len(plan.Tests))
	for i, tc := range plan.Tests {
		idx := i
		tc := tc
		tasks = append(tasks, func() error {
			completed := r.executeCase(ctx, tc, plan.Repeat, plan.MaxRetries, plan.Timeout, opts.IncludeOutput, plan.APIKeySource)
			completed.PromptHash = artifact.Cases[idx].PromptHash
			completed.AssertionHash = artifact.Cases[idx].AssertionHash
			artifact.Cases[idx] = completed
			return nil
		})
	}

	if err := r.pool.Run(ctx, tasks); err != nil {
		markUnfinishedCases(artifact, err)
		artifact.Finish()
		return artifact, err
	}

	artifact.Finish()
	if opts.Baseline {
		if err := saveBaseline(artifact); err != nil {
			return artifact, fmt.Errorf("save baseline: %w", err)
		}
	}

	return artifact, nil
}

func markUnfinishedCases(artifact *result.RunArtifact, err error) {
	status := result.StatusError
	code := result.ErrorInternal
	message := err.Error()
	if errors.Is(err, context.Canceled) {
		status = result.StatusCanceled
		code = result.StatusCanceled
		message = context.Canceled.Error()
	}
	if errors.Is(err, context.DeadlineExceeded) {
		code = result.ErrorTimeout
		message = context.DeadlineExceeded.Error()
	}
	for i := range artifact.Cases {
		if len(artifact.Cases[i].Samples) == 0 {
			artifact.Cases[i].Status = status
			artifact.Cases[i].Error = result.Error(code, message)
		}
	}
}

// providerFailureMessage explains a provider request failure without leaking
// the provider payload or the credential value.
//
// When the credential came from a known environment variable, that variable is
// named. A stale exported variable silently shadows the one in .env, because
// godotenv does not override an existing value, and the resulting failure is
// otherwise indistinguishable from an endpoint outage.
func providerFailureMessage(apiKeySource string) string {
	const base = "provider request failed; check endpoint, credentials, and provider availability"
	if apiKeySource == "" {
		return base
	}
	return fmt.Sprintf("%s (credential read from %s)", base, apiKeySource)
}

func (r *Runner) executeCase(ctx context.Context, tc config.ResolvedTest, repeat, maxRetries int, timeout time.Duration, includeOutput bool, apiKeySource string) result.CaseResult {
	start := time.Now()
	caseResult := result.CaseResult{
		ID:      tc.ID,
		Name:    tc.Name,
		Tags:    append([]string(nil), tc.Tags...),
		Status:  result.StatusPass,
		Samples: make([]result.SampleResult, 0, repeat),
	}

	for sample := 0; sample < repeat; sample++ {
		sampleCtx, cancel := context.WithTimeout(ctx, timeout)
		sampleResult := r.executeSample(sampleCtx, tc, sample+1, maxRetries, includeOutput, apiKeySource)
		cancel()
		caseResult.Samples = append(caseResult.Samples, sampleResult)
		switch sampleResult.Status {
		case result.StatusError:
			caseResult.Status = result.StatusError
			caseResult.Error = sampleResult.Error
		case result.StatusFail:
			if caseResult.Status == result.StatusPass {
				caseResult.Status = result.StatusFail
				caseResult.Error = sampleResult.Error
			}
		case result.StatusCanceled:
			caseResult.Status = result.StatusCanceled
			caseResult.Error = sampleResult.Error
		}
		if sampleResult.Status == result.StatusError || sampleResult.Status == result.StatusCanceled {
			break
		}
	}

	caseResult.DurationMS = time.Since(start).Milliseconds()
	return caseResult
}

func (r *Runner) executeSample(ctx context.Context, tc config.ResolvedTest, index, maxRetries int, includeOutput bool, apiKeySource string) result.SampleResult {
	start := time.Now()
	sampleResult := result.SampleResult{
		Index:    index,
		Status:   result.StatusPass,
		Attempts: 1,
	}

	var resp provider.Response
	var err error
	for attempt := 1; attempt <= maxRetries+1; attempt++ {
		if ctx.Err() != nil {
			status, code := contextErrorStatus(ctx.Err())
			sampleResult.Status = status
			sampleResult.Error = result.Error(code, ctx.Err().Error())
			return sampleResult
		}
		sampleResult.Attempts = attempt
		resp, err = r.provider.Generate(ctx, provider.Request{Prompt: tc.RenderedPrompt})
		sampleResult.DurationMS = time.Since(start).Milliseconds()
		if err == nil {
			break
		}
		if ctx.Err() != nil {
			status, code := contextErrorStatus(ctx.Err())
			sampleResult.Status = status
			sampleResult.Error = result.Error(code, ctx.Err().Error())
			return sampleResult
		}
		if attempt <= maxRetries {
			if sleepErr := sleepWithContext(ctx, retryDelay(attempt)); sleepErr != nil {
				status, code := contextErrorStatus(sleepErr)
				sampleResult.Status = status
				sampleResult.Error = result.Error(code, sleepErr.Error())
				return sampleResult
			}
		}
	}
	if err != nil {
		sampleResult.Status = result.StatusError
		sampleResult.Error = result.Error(result.ErrorProvider, providerFailureMessage(apiKeySource))
		return sampleResult
	}

	if includeOutput {
		output, truncated := truncate(resp.Text, 8*1024)
		sampleResult.Content = &result.SampleContent{Output: output, OutputTruncated: truncated}
	}
	sampleResult.ActualModel = resp.Model
	sampleResult.TokensIn = resp.TokensIn
	sampleResult.TokensOut = resp.TokensOut

	for assertionIndex, a := range tc.Compiled {
		outcome := a.Assert(resp.Text)
		assertionStatus := result.StatusPass
		assertionCode := outcome.Code
		if assertionCode == "" {
			assertionCode = "assertion_passed"
		}
		message := "assertion passed"
		if !outcome.Passed {
			assertionStatus = result.StatusFail
			if assertionCode == "" {
				assertionCode = "assertion_failed"
			}
			message = safeAssertionMessage(a.Name())
			sampleResult.Status = result.StatusFail
			sampleResult.Error = result.Error(result.ErrorAssertion, message)
		}
		sampleResult.Assertions = append(sampleResult.Assertions, result.AssertionOutcome{
			Index:   assertionIndex + 1,
			Type:    a.Name(),
			Passed:  assertionStatus == result.StatusPass,
			Code:    assertionCode,
			Message: message,
		})
	}

	return sampleResult
}

func contextErrorStatus(err error) (string, string) {
	if errors.Is(err, context.Canceled) {
		return result.StatusCanceled, result.StatusCanceled
	}
	return result.StatusError, result.ErrorTimeout
}

func retryDelay(attempt int) time.Duration {
	delay := 250 * time.Millisecond * time.Duration(1<<(attempt-1))
	if delay > time.Second {
		return time.Second
	}
	return delay
}

func sleepWithContext(ctx context.Context, delay time.Duration) error {
	timer := time.NewTimer(delay)
	defer timer.Stop()
	select {
	case <-timer.C:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func safeAssertionMessage(assertionType string) string {
	return fmt.Sprintf("%s assertion failed", assertionType)
}

func truncate(value string, limit int) (string, bool) {
	if len(value) <= limit {
		return value, false
	}
	return strings.ToValidUTF8(value[:limit], ""), true
}

func saveBaseline(run *result.RunArtifact) error {
	baseline := Baseline{
		RunAt:   time.Now().UTC(),
		Results: run.Cases,
	}

	data, err := json.MarshalIndent(baseline, "", "  ")
	if err != nil {
		return err
	}

	file, err := os.OpenFile(".driftgate/baseline.json", os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0644)
	if err != nil {
		return err
	}
	defer file.Close()
	_, err = file.Write(data)
	return err
}

func LoadBaseline() (*Baseline, error) {
	data, err := os.ReadFile(".driftgate/baseline.json")
	if err != nil {
		return nil, err
	}

	var baseline Baseline
	if err := json.Unmarshal(data, &baseline); err != nil {
		return nil, err
	}

	return &baseline, nil
}
