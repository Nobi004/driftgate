package runner

import (
	"context"
	"errors"
	"os"
	"strings"
	"testing"

	"github.com/nobi004/driftgate/internal/assertion"
	"github.com/nobi004/driftgate/internal/config"
	"github.com/nobi004/driftgate/internal/provider"
	"github.com/nobi004/driftgate/internal/result"
)

type mockProvider struct {
	response string
	err      error
	calls    int
}

func (m *mockProvider) Generate(ctx context.Context, req provider.Request) (provider.Response, error) {
	m.calls++
	if m.err != nil {
		return provider.Response{}, m.err
	}
	return provider.Response{Text: m.response, TokensIn: provider.IntPtr(5), TokensOut: provider.IntPtr(7), Model: "actual-test-model"}, nil
}

func (m *mockProvider) Name() string {
	return "mock"
}

func (m *mockProvider) Health(ctx context.Context) error {
	return m.err
}

func TestExecutePlanPassingArtifact(t *testing.T) {
	p := &mockProvider{response: "hello from the model"}
	r := New(p, 1)

	run, err := r.ExecutePlan(context.Background(), testPlan(), RunOptions{CLIVersion: "test"})
	if err != nil {
		t.Fatalf("execute failed: %v", err)
	}
	if run.SchemaVersion != result.SchemaVersion {
		t.Fatalf("schema version = %d", run.SchemaVersion)
	}
	if run.Kind != result.KindRun {
		t.Fatalf("kind = %q", run.Kind)
	}
	if run.ExecutionMode != result.ExecutionModeLive {
		t.Fatalf("execution mode = %q", run.ExecutionMode)
	}
	if !run.Passed() {
		t.Fatalf("expected run to pass: %+v", run.Summary)
	}
	if run.Cases[0].Status != result.StatusPass {
		t.Fatalf("case status = %q", run.Cases[0].Status)
	}
	if len(run.Cases[0].Samples) != 2 {
		t.Fatalf("expected 2 samples, got %d", len(run.Cases[0].Samples))
	}
	if p.calls != 2 {
		t.Fatalf("expected repeat to call provider twice, got %d", p.calls)
	}
	if run.Cases[0].Samples[0].Content != nil {
		t.Fatal("default run artifact should not include raw output")
	}
	if run.Summary.TokensIn != 10 || run.Summary.TokensOut != 14 {
		t.Fatalf("unexpected token summary: %+v", run.Summary)
	}
	if !run.Summary.UsageComplete {
		t.Fatal("known token usage should be complete")
	}
	if len(run.Target.ActualModels) != 1 || run.Target.ActualModels[0] != "actual-test-model" {
		t.Fatalf("actual models not collected: %+v", run.Target.ActualModels)
	}
}

func TestExecutePlanIncludeOutput(t *testing.T) {
	p := &mockProvider{response: "hello from the model"}
	r := New(p, 1)

	run, err := r.ExecutePlan(context.Background(), testPlan(), RunOptions{IncludeOutput: true})
	if err != nil {
		t.Fatalf("execute failed: %v", err)
	}
	if run.Cases[0].Samples[0].Content == nil {
		t.Fatal("expected raw output when include output is enabled")
	}
	if run.Cases[0].Samples[0].Content.Output != "hello from the model" {
		t.Fatalf("unexpected included output: %+v", run.Cases[0].Samples[0].Content)
	}
}

func TestExecutePlanUnknownUsageRemainsNull(t *testing.T) {
	p2 := &unknownUsageProvider{response: "hello from the model"}
	r := New(p2, 1)
	run, err := r.ExecutePlan(context.Background(), testPlan(), RunOptions{})
	if err != nil {
		t.Fatalf("execute failed: %v", err)
	}
	if run.Cases[0].Samples[0].TokensIn != nil || run.Cases[0].Samples[0].TokensOut != nil {
		t.Fatal("unknown usage should remain null")
	}
	if run.Summary.UsageComplete {
		t.Fatal("summary should mark incomplete usage")
	}
}

func TestExecutePlanAssertionFailure(t *testing.T) {
	p := &mockProvider{response: "goodbye"}
	r := New(p, 1)

	run, err := r.ExecutePlan(context.Background(), testPlan(), RunOptions{})
	if err != nil {
		t.Fatalf("execute failed: %v", err)
	}
	if run.Cases[0].Status != result.StatusFail {
		t.Fatalf("case status = %q", run.Cases[0].Status)
	}
	if result.ExitCodeForRun(run) != 1 {
		t.Fatalf("assertion failure should map to exit 1")
	}
}

func TestExecutePlanProviderError(t *testing.T) {
	p := &mockProvider{err: errors.New("provider unavailable")}
	r := New(p, 1)

	run, err := r.ExecutePlan(context.Background(), testPlan(), RunOptions{})
	if err != nil {
		t.Fatalf("execute failed: %v", err)
	}
	if run.Cases[0].Status != result.StatusError {
		t.Fatalf("case status = %q", run.Cases[0].Status)
	}
	if run.Cases[0].Error == nil || run.Cases[0].Error.Code != result.ErrorProvider {
		t.Fatalf("expected provider error, got %+v", run.Cases[0].Error)
	}
	if result.ExitCodeForRun(run) != 3 {
		t.Fatalf("provider error should map to exit 3")
	}
}

// TestExecutePlanProviderErrorNamesCredentialSource covers the diagnostic that
// tells a user which environment variable supplied the provider credential.
//
// A stale exported variable silently shadows the value in .env, because
// godotenv does not override an existing variable. Without this hint the
// resulting failure is indistinguishable from an endpoint outage.
func TestExecutePlanProviderErrorNamesCredentialSource(t *testing.T) {
	p := &mockProvider{err: errors.New("provider unavailable")}
	r := New(p, 1)

	plan := testPlan()
	plan.APIKeySource = "QA_TEST_KEY"

	run, err := r.ExecutePlan(context.Background(), plan, RunOptions{})
	if err != nil {
		t.Fatalf("execute failed: %v", err)
	}
	if run.Cases[0].Error == nil {
		t.Fatal("expected a provider error")
	}
	if !strings.Contains(run.Cases[0].Error.Message, "QA_TEST_KEY") {
		t.Fatalf("error should name the credential source, got %q", run.Cases[0].Error.Message)
	}
}

// TestExecutePlanProviderErrorOmitsCredentialSource keeps the message usable
// for providers that do not read a credential, such as the http provider.
func TestExecutePlanProviderErrorOmitsCredentialSource(t *testing.T) {
	p := &mockProvider{err: errors.New("provider unavailable")}
	r := New(p, 1)

	plan := testPlan()
	plan.APIKeySource = ""

	run, err := r.ExecutePlan(context.Background(), plan, RunOptions{})
	if err != nil {
		t.Fatalf("execute failed: %v", err)
	}
	if run.Cases[0].Error == nil {
		t.Fatal("expected a provider error")
	}
	if strings.Contains(run.Cases[0].Error.Message, "credential read from") {
		t.Fatalf("message should not mention a credential source, got %q", run.Cases[0].Error.Message)
	}
}

func TestExecutePlanRetriesProviderError(t *testing.T) {
	p := &flakyProvider{responses: []flakyResponse{
		{err: errors.New("temporary outage")},
		{response: "hello after retry"},
	}}
	plan := testPlan()
	plan.Repeat = 1
	plan.MaxRetries = 1
	r := New(p, 1)

	run, err := r.ExecutePlan(context.Background(), plan, RunOptions{})
	if err != nil {
		t.Fatalf("execute failed: %v", err)
	}
	if !run.Passed() {
		t.Fatalf("expected retry to recover: %+v", run.Cases[0])
	}
	if p.calls != 2 {
		t.Fatalf("expected 2 provider calls, got %d", p.calls)
	}
	if run.Cases[0].Samples[0].Attempts != 2 {
		t.Fatalf("expected sample attempts to be 2, got %d", run.Cases[0].Samples[0].Attempts)
	}
}

func TestExecutePlanCanceledBeforeDispatch(t *testing.T) {
	p := &mockProvider{response: "hello"}
	r := New(p, 1)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	run, err := r.ExecutePlan(ctx, testPlan(), RunOptions{})
	if err == nil {
		t.Fatal("expected cancellation error")
	}
	if run.Cases[0].Status != result.StatusCanceled {
		t.Fatalf("case status = %q", run.Cases[0].Status)
	}
	if result.ExitCodeForRun(run) != 130 {
		t.Fatalf("cancellation should map to 130")
	}
	if p.calls != 0 {
		t.Fatalf("provider should not be called after pre-cancel, got %d", p.calls)
	}
}

func TestSaveBaseline(t *testing.T) {
	t.Chdir(t.TempDir())
	if err := os.MkdirAll(".driftgate", 0755); err != nil {
		t.Fatalf("create .driftgate: %v", err)
	}
	run := result.NewRunArtifact(testPlan(), "test")
	run.Cases[0].Status = result.StatusPass
	run.Finish()

	if err := saveBaseline(run); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	baseline, err := LoadBaseline()
	if err != nil {
		t.Fatalf("failed to load baseline: %v", err)
	}
	if len(baseline.Results) != 1 {
		t.Errorf("expected 1 result, got %d", len(baseline.Results))
	}
	if baseline.Results[0].Name != "test one" {
		t.Errorf("expected name 'test one', got %s", baseline.Results[0].Name)
	}
}

func TestLoadBaseline_NotFound(t *testing.T) {
	t.Chdir(t.TempDir())
	_, err := LoadBaseline()
	if err == nil {
		t.Error("expected error for missing baseline file")
	}
}

func TestNewWorkerPool(t *testing.T) {
	wp := NewWorkerPool(5)
	if wp.concurrency != 5 {
		t.Errorf("expected concurrency 5, got %d", wp.concurrency)
	}
}

func TestNew(t *testing.T) {
	p := &mockProvider{}
	r := New(p, 3)
	if r.provider == nil {
		t.Error("expected non-nil provider")
	}
	if r.pool == nil {
		t.Error("expected non-nil pool")
	}
}

func testPlan() *config.ResolvedSuite {
	return &config.ResolvedSuite{
		Version:     1,
		SuiteID:     "test-suite",
		Provider:    "groq",
		Model:       "test-model",
		Timeout:     config.DefaultTimeout,
		Concurrency: 1,
		Repeat:      2,
		MaxRequests: 10,
		Tests: []config.ResolvedTest{
			{
				ID:             "one",
				Name:           "test one",
				Tags:           []string{"smoke"},
				RenderedPrompt: "Say hello",
				Assertions: []config.AssertionConfig{
					{Type: "contains", Value: "hello"},
				},
				Compiled: []assertion.Assertion{
					assertion.ContainsAssertion{Value: "hello"},
				},
			},
		},
	}
}

type unknownUsageProvider struct {
	response string
}

func (m *unknownUsageProvider) Generate(ctx context.Context, req provider.Request) (provider.Response, error) {
	return provider.Response{Text: m.response, Model: "actual-test-model"}, nil
}

func (m *unknownUsageProvider) Name() string {
	return "unknown-usage"
}

func (m *unknownUsageProvider) Health(ctx context.Context) error {
	return nil
}

type flakyResponse struct {
	response string
	err      error
}

type flakyProvider struct {
	responses []flakyResponse
	calls     int
}

func (m *flakyProvider) Generate(ctx context.Context, req provider.Request) (provider.Response, error) {
	m.calls++
	next := m.responses[m.calls-1]
	if next.err != nil {
		return provider.Response{}, next.err
	}
	return provider.Response{Text: next.response}, nil
}

func (m *flakyProvider) Name() string {
	return "flaky"
}

func (m *flakyProvider) Health(ctx context.Context) error {
	return nil
}
