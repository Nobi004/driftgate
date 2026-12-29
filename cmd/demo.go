package cmd

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/nobi004/driftgate/internal/assertion"
	baselinepkg "github.com/nobi004/driftgate/internal/baseline"
	"github.com/nobi004/driftgate/internal/config"
	"github.com/nobi004/driftgate/internal/report"
	"github.com/nobi004/driftgate/internal/result"
	"github.com/spf13/cobra"
)

const demoLabel = "Recorded demo - no live model calls"

var demoCmd = &cobra.Command{
	Use:   "demo",
	Short: "Run a recorded offline DriftGate demonstration",
	Args:  cobra.NoArgs,
	RunE: func(cmd *cobra.Command, args []string) error {
		if err := rejectDemoRuntimeFlags(cmd); err != nil {
			return err
		}
		outputDir, _ := cmd.Flags().GetString("output-dir")

		base := demoRun("demo-baseline", demoBaselineOutputs())
		base.Kind = result.KindBaseline
		candidate := demoRun("demo-candidate", demoCandidateOutputs())
		comparison, err := compareRunForDemo(base, candidate)
		if err != nil {
			return RuntimeError{Code: 3, Err: err}
		}

		fmt.Fprintln(cmd.OutOrStdout(), demoLabel)
		fmt.Fprintln(cmd.OutOrStdout(), "\nBaseline")
		report.PrintRun(cmd.OutOrStdout(), baseAsRun(base))
		fmt.Fprintln(cmd.OutOrStdout(), "\nCandidate")
		report.PrintRun(cmd.OutOrStdout(), candidate)
		fmt.Fprintln(cmd.OutOrStdout())
		printComparison(cmd.OutOrStdout(), comparison)
		fmt.Fprintln(cmd.OutOrStdout(), "\nIn a normal live release gate, this candidate regression would exit 1.")

		if outputDir != "" {
			if err := exportDemo(outputDir, base, candidate, comparison); err != nil {
				if errors.Is(err, os.ErrExist) {
					return RuntimeError{Code: 2, Err: err}
				}
				return RuntimeError{Code: 3, Err: err}
			}
			fmt.Fprintf(cmd.OutOrStdout(), "exported demo artifacts to %s\n", outputDir)
		}

		if base.Summary.Passed != 3 || candidate.Summary.Passed != 2 || candidate.Summary.Failed != 1 || comparison.Status != baselinepkg.StatusFail {
			return RuntimeError{Code: 1, Err: fmt.Errorf("recorded demo self-check produced unexpected results")}
		}
		return nil
	},
}

func init() {
	rootCmd.AddCommand(demoCmd)
	demoCmd.Flags().String("output-dir", "", "write demo-baseline.json, demo-candidate.json, and demo-summary.md")
}

func rejectDemoRuntimeFlags(cmd *cobra.Command) error {
	for _, name := range []string{"provider", "model", "base-url", "concurrency", "timeout", "repeat", "max-requests"} {
		if flagChanged(cmd, name) {
			return fmt.Errorf("--%s is not valid for the recorded demo", name)
		}
	}
	return nil
}

func demoRun(runID string, outputs map[string]string) *result.RunArtifact {
	plan := demoPlan()
	run := result.NewRunArtifact(plan, "demo")
	run.RunID = runID
	run.ExecutionMode = result.ExecutionModeRecordedDemo
	for i, tc := range plan.Tests {
		run.Cases[i].Samples = []result.SampleResult{demoSample(tc, outputs[tc.ID])}
	}
	run.Finish()
	return run
}

func demoPlan() *config.ResolvedSuite {
	tests := []config.ResolvedTest{
		demoTest("billing-route", "Billing ticket routes to billing", "Please refund my last invoice", []string{"billing"}),
		demoTest("technical-route", "Technical ticket routes to support", "The app crashes after login", []string{"support"}),
		demoTest("sales-route", "Sales ticket routes to sales", "I need a quote for ten seats", []string{"sales"}),
	}
	return &config.ResolvedSuite{
		Version:     1,
		SuiteID:     "recorded-ticket-routing-demo",
		Provider:    "recorded-demo",
		Model:       "recorded-demo",
		Timeout:     5 * time.Second,
		Concurrency: 1,
		Repeat:      1,
		MaxRequests: 3,
		MaxRetries:  0,
		Tests:       tests,
	}
}

func demoTest(id, name, prompt string, values []string) config.ResolvedTest {
	compiled, err := assertion.Compile(assertion.Config{Type: "one_of", Values: values})
	if err != nil {
		panic(err)
	}
	return config.ResolvedTest{
		ID:             id,
		Name:           name,
		Tags:           []string{"demo"},
		Prompt:         prompt,
		RenderedPrompt: prompt,
		Assertions: []config.AssertionConfig{
			{Type: "one_of", Values: values},
		},
		Compiled: []assertion.Assertion{compiled},
	}
}

func demoBaselineOutputs() map[string]string {
	return map[string]string{
		"billing-route":   "billing",
		"technical-route": "support",
		"sales-route":     "sales",
	}
}

func demoCandidateOutputs() map[string]string {
	return map[string]string{
		"billing-route":   "support",
		"technical-route": "support",
		"sales-route":     "sales",
	}
}

func compareRunForDemo(base, candidate *result.RunArtifact) (*baselinepkg.ComparisonArtifact, error) {
	return baselinepkg.CompareRecordedDemo(base, candidate, baselinepkg.CompareOptions{})
}

func demoSample(tc config.ResolvedTest, output string) result.SampleResult {
	sample := result.SampleResult{Index: 1, Status: result.StatusPass, DurationMS: 1, Attempts: 1}
	for i, a := range tc.Compiled {
		outcome := a.Assert(output)
		message := "assertion passed"
		if !outcome.Passed {
			sample.Status = result.StatusFail
			message = a.Name() + " assertion failed"
			sample.Error = result.Error(result.ErrorAssertion, message)
		}
		code := outcome.Code
		if code == "" {
			code = "assertion_passed"
		}
		sample.Assertions = append(sample.Assertions, result.AssertionOutcome{
			Index:   i + 1,
			Type:    a.Name(),
			Passed:  outcome.Passed,
			Code:    code,
			Message: message,
		})
	}
	return sample
}

func baseAsRun(base *result.RunArtifact) *result.RunArtifact {
	copied := cloneDemoRun(base)
	copied.Kind = result.KindRun
	return copied
}

func cloneDemoRun(run *result.RunArtifact) *result.RunArtifact {
	data, _ := json.Marshal(run)
	var copied result.RunArtifact
	_ = json.Unmarshal(data, &copied)
	return &copied
}

func exportDemo(dir string, base, candidate *result.RunArtifact, comparison *baselinepkg.ComparisonArtifact) error {
	if err := os.MkdirAll(dir, 0755); err != nil {
		return fmt.Errorf("create output directory: %w", err)
	}
	files := map[string][]byte{}
	baseData, err := json.MarshalIndent(base, "", "  ")
	if err != nil {
		return err
	}
	candidateData, err := json.MarshalIndent(candidate, "", "  ")
	if err != nil {
		return err
	}
	files["demo-baseline.json"] = append(baseData, '\n')
	files["demo-candidate.json"] = append(candidateData, '\n')
	files["demo-summary.md"] = []byte(demoSummaryMarkdown(comparison))

	for name := range files {
		path := filepath.Join(dir, name)
		if _, err := os.Stat(path); err == nil {
			return fmt.Errorf("%s already exists; refusing to overwrite: %w", path, os.ErrExist)
		} else if err != nil && !os.IsNotExist(err) {
			return fmt.Errorf("inspect %s: %w", path, err)
		}
	}
	for name, data := range files {
		path := filepath.Join(dir, name)
		file, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0644)
		if err != nil {
			return fmt.Errorf("create %s: %w", path, err)
		}
		if _, err := file.Write(data); err != nil {
			file.Close()
			return fmt.Errorf("write %s: %w", path, err)
		}
		if err := file.Close(); err != nil {
			return fmt.Errorf("close %s: %w", path, err)
		}
	}
	return nil
}

func demoSummaryMarkdown(comparison *baselinepkg.ComparisonArtifact) string {
	var b strings.Builder
	b.WriteString("# DriftGate Recorded Demo\n\n")
	b.WriteString(demoLabel + "\n\n")
	b.WriteString("| Code | Case | Message |\n")
	b.WriteString("| --- | --- | --- |\n")
	for _, diff := range comparison.Differences {
		caseID := ""
		if diff.CaseID != nil {
			caseID = *diff.CaseID
		}
		fmt.Fprintf(&b, "| `%s` | `%s` | %s |\n", diff.Code, caseID, diff.Message)
	}
	return b.String()
}
