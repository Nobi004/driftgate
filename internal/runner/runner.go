package runner

import (
	"context"
	"errors"
	"fmt"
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
	Model         string
	Provider      string
	CLIVersion    string
	IncludeOutput bool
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

// retryable reports whether repeating a failed request could plausibly
// succeed.
//
// A rejected credential, a malformed request and an undecodable response are
// permanent failures. Retrying them spends billed calls on requests that
// cannot work.
//
// An error that carries no class is treated as retryable. A custom provider
// that does not use the typed error has no way to say whether its failure is
// permanent, so the previous behaviour of retrying it is kept.
func retryable(err error) bool {
	providerErr, ok := provider.AsProviderError(err)
	if !ok {
		return true
	}
	return providerErr.Retryable()
}

// affectsEverySample reports whether every further request for the same case
// would fail the same way: the credential was rejected, or the request cannot
// be built.
func affectsEverySample(err error) bool {
	providerErr, ok := provider.AsProviderError(err)
	return ok && (providerErr.Class == provider.ErrorClassAuth || providerErr.Class == provider.ErrorClassConfig)
}

// providerErrorDetail describes a provider failure without leaking the
// provider payload or the credential value.
//
// The HTTP status code and the failure class are recorded so that a 401, a
// 429, a 500 and a refused connection can be told apart. The response body is
// never included: it can echo back the prompt or the credential.
func providerErrorDetail(err error, apiKeySource string) *result.ErrorDetail {
	providerErr, ok := provider.AsProviderError(err)
	if !ok {
		return result.Error(result.ErrorProvider, providerFailureMessage(apiKeySource))
	}

	if providerErr.Class == provider.ErrorClassConfig {
		return result.Error(result.ErrorProvider, "provider request not sent: "+providerErr.Detail)
	}

	message := fmt.Sprintf("provider request failed (%s)", providerErr.Class)
	if providerErr.StatusCode > 0 {
		message = fmt.Sprintf("provider request failed (%s, HTTP %d)", providerErr.Class, providerErr.StatusCode)
	}
	if apiKeySource != "" {
		message = fmt.Sprintf("%s (credential read from %s)", message, apiKeySource)
	}

	detail := result.Error(result.ErrorProvider, message)
	detail.HTTPStatus = providerErr.StatusCodePtr()
	return detail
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
		sampleResult, err := r.executeSample(sampleCtx, tc, sample+1, maxRetries, includeOutput, apiKeySource)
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
		// One failed request does not cost the remaining samples. The case
		// stays an error however they turn out.
		if sampleResult.Status == result.StatusCanceled || ctx.Err() != nil || affectsEverySample(err) {
			break
		}
	}

	caseResult.DurationMS = time.Since(start).Milliseconds()
	return caseResult
}

func (r *Runner) executeSample(ctx context.Context, tc config.ResolvedTest, index, maxRetries int, includeOutput bool, apiKeySource string) (result.SampleResult, error) {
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
			return sampleResult, err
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
			return sampleResult, err
		}
		if attempt > maxRetries || !retryable(err) {
			// The request cannot succeed on a retry, so stop instead of
			// spending another billed call on it.
			break
		}
		delay, ok := waitBeforeRetry(ctx, attempt, err)
		if !ok {
			break
		}
		if sleepErr := sleepWithContext(ctx, delay); sleepErr != nil {
			status, code := contextErrorStatus(sleepErr)
			sampleResult.Status = status
			sampleResult.Error = result.Error(code, sleepErr.Error())
			return sampleResult, err
		}
	}
	if err != nil {
		sampleResult.Status = result.StatusError
		sampleResult.Error = providerErrorDetail(err, apiKeySource)
		return sampleResult, err
	}

	if includeOutput {
		output, truncated := truncate(resp.Text, 8*1024)
		sampleResult.Content = &result.SampleContent{Output: output, OutputTruncated: truncated}
	}
	sampleResult.ActualModel = resp.Model
	sampleResult.TokensIn = resp.TokensIn
	sampleResult.TokensOut = resp.TokensOut

	var failures []string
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
			// The message quotes the suite, never the answer.
			message = outcome.Message
			if message == "" {
				message = safeAssertionMessage(a.Name())
			}
			failures = append(failures, message)
			sampleResult.Status = result.StatusFail
			sampleResult.Error = result.Error(result.ErrorAssertion, strings.Join(failures, "; "))
		}
		sampleResult.Assertions = append(sampleResult.Assertions, result.AssertionOutcome{
			Index:   assertionIndex + 1,
			Type:    a.Name(),
			Passed:  assertionStatus == result.StatusPass,
			Code:    assertionCode,
			Message: message,
		})
	}

	applyStopReason(&sampleResult, resp)
	return sampleResult, err
}

// applyStopReason records that an answer was cut off or refused, and names that
// as the reason when the sample fails. An answer with no text leaves nothing to
// check, so it fails even when a negated assertion accepted it.
func applyStopReason(sample *result.SampleResult, resp provider.Response) {
	message := ""
	switch resp.StopReason {
	case provider.StopCutOff:
		message = "the answer was cut off at a length limit"
	case provider.StopRefused:
		message = "the model refused to answer"
	default:
		return
	}
	sample.StopReason = resp.StopReason
	if strings.TrimSpace(resp.Text) == "" {
		sample.Status = result.StatusFail
	}
	if sample.Status == result.StatusFail {
		sample.Error = result.Error(resp.StopReason, message)
	}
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

// maxRetryAfter is the longest wait a provider can ask for. Rate limits are
// commonly counted per minute.
const maxRetryAfter = time.Minute

// waitBeforeRetry returns how long to wait before the next attempt: the usual
// backoff, or longer when the provider asks for it. It reports false when the
// provider asks for more than the limit, or for longer than the sample has
// left, because an earlier retry would be refused.
func waitBeforeRetry(ctx context.Context, attempt int, err error) (time.Duration, bool) {
	delay := retryDelay(attempt)
	providerErr, ok := provider.AsProviderError(err)
	if !ok || providerErr.RetryAfter <= delay {
		return delay, true
	}
	if providerErr.RetryAfter > maxRetryAfter {
		return 0, false
	}
	if deadline, ok := ctx.Deadline(); ok && providerErr.RetryAfter >= time.Until(deadline) {
		return 0, false
	}
	return providerErr.RetryAfter, true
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
