package cmd

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"

	baselinepkg "github.com/nobi004/driftgate/internal/baseline"
	"github.com/spf13/cobra"
)

var compareCmd = &cobra.Command{
	Use:   "compare BASELINE_ARTIFACT RUN_ARTIFACT",
	Short: "Compare a run artifact against an accepted baseline",
	Args:  cobra.ExactArgs(2),
	RunE: func(cmd *cobra.Command, args []string) error {
		outputPath, _ := cmd.Flags().GetString("output")
		markdownPath, _ := cmd.Flags().GetString("markdown")
		allowTargetChange, _ := cmd.Flags().GetBool("allow-target-change")
		allowCaseChanges, _ := cmd.Flags().GetBool("allow-case-changes")
		if err := validateOutputPaths(args, []string{outputPath, markdownPath}); err != nil {
			return RuntimeError{Code: 2, Err: err}
		}

		base, err := baselinepkg.LoadArtifact(args[0])
		if err != nil {
			return RuntimeError{Code: 2, Err: err}
		}
		candidate, err := baselinepkg.LoadArtifact(args[1])
		if err != nil {
			return RuntimeError{Code: 2, Err: err}
		}
		comparison, err := baselinepkg.Compare(base, candidate, baselinepkg.CompareOptions{
			AllowTargetChange: allowTargetChange,
			AllowCaseChanges:  allowCaseChanges,
		})
		if err != nil {
			return RuntimeError{Code: 2, Err: err}
		}

		if outputPath != "" {
			if err := writeComparisonJSON(outputPath, comparison); err != nil {
				return RuntimeError{Code: 3, Err: err}
			}
		}
		if markdownPath != "" {
			if err := writeComparisonMarkdown(markdownPath, comparison); err != nil {
				return RuntimeError{Code: 3, Err: err}
			}
		}
		printComparison(cmd.OutOrStdout(), comparison)
		if code := baselinepkg.ExitCodeForComparison(comparison); code != 0 {
			return RuntimeError{Code: code, Err: fmt.Errorf("comparison %s", comparison.Status)}
		}
		return nil
	},
}

func init() {
	rootCmd.AddCommand(compareCmd)
	compareCmd.Flags().String("output", "", "write comparison JSON artifact")
	compareCmd.Flags().String("markdown", "", "write Markdown comparison report")
	compareCmd.Flags().Bool("allow-target-change", false, "allow provider/model/endpoint target hash changes")
	compareCmd.Flags().Bool("allow-case-changes", false, "allow added or removed cases")
}

// incompatibleBaselineHelp takes the baseline path.
const incompatibleBaselineHelp = `
The suite or its settings no longer match the accepted baseline, so no tests ran.
If you did not intend this change, undo it. If you did, accept a new baseline:
  1. Run the suite with the same options, but without --compare and with --output run.json.
  2. Review the result.
  3. driftgate baseline accept run.json --path "%s" --force

`

func printComparison(out io.Writer, comparison *baselinepkg.ComparisonArtifact) {
	fmt.Fprintf(out, "comparison: %s\n", comparison.Status)
	for _, diff := range comparison.Differences {
		if diff.CaseID != nil {
			fmt.Fprintf(out, "- %s (%s): %s\n", diff.Code, *diff.CaseID, diff.Message)
			continue
		}
		fmt.Fprintf(out, "- %s: %s\n", diff.Code, diff.Message)
	}
}

func writeComparisonJSON(path string, comparison *baselinepkg.ComparisonArtifact) error {
	if path == "" {
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil && filepath.Dir(path) != "." {
		return fmt.Errorf("create output directory: %w", err)
	}
	file, err := os.Create(path)
	if err != nil {
		return fmt.Errorf("create output: %w", err)
	}
	defer file.Close()
	enc := json.NewEncoder(file)
	enc.SetIndent("", "  ")
	return enc.Encode(comparison)
}

func writeComparisonMarkdown(path string, comparison *baselinepkg.ComparisonArtifact) error {
	if path == "" {
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil && filepath.Dir(path) != "." {
		return fmt.Errorf("create output directory: %w", err)
	}
	file, err := os.Create(path)
	if err != nil {
		return fmt.Errorf("create output: %w", err)
	}
	defer file.Close()
	fmt.Fprintf(file, "# DriftGate Comparison %s\n\n", comparison.ComparisonID)
	fmt.Fprintf(file, "- Suite: `%s`\n", comparison.SuiteID)
	fmt.Fprintf(file, "- Status: `%s`\n", comparison.Status)
	fmt.Fprintf(file, "- Baseline: `%s`\n", comparison.BaselineRunID)
	fmt.Fprintf(file, "- Candidate: `%s`\n\n", comparison.CandidateRunID)
	if len(comparison.Differences) == 0 {
		_, err = fmt.Fprintln(file, "No differences.")
		return err
	}
	fmt.Fprintln(file, "| Code | Case | Message |")
	fmt.Fprintln(file, "| --- | --- | --- |")
	for _, diff := range comparison.Differences {
		caseID := ""
		if diff.CaseID != nil {
			caseID = *diff.CaseID
		}
		fmt.Fprintf(file, "| `%s` | `%s` | %s |\n", diff.Code, caseID, diff.Message)
	}
	return nil
}
