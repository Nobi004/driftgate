package cmd

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"github.com/nobi004/driftgate/internal/atomicfile"
	baselinepkg "github.com/nobi004/driftgate/internal/baseline"
	"github.com/nobi004/driftgate/internal/config"
	"github.com/nobi004/driftgate/internal/provider"
	"github.com/nobi004/driftgate/internal/report"
	"github.com/nobi004/driftgate/internal/result"
	"github.com/nobi004/driftgate/internal/runner"
	"github.com/spf13/cobra"
)

var runCmd = &cobra.Command{
	Use:   "run [suite-file]",
	Short: "Run prompt regression tests from a suite file",
	Args:  cobra.MaximumNArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		suiteFile := config.DefaultSuitePath
		if len(args) == 1 {
			suiteFile = args[0]
		}

		loadEnvFileForCommand(cmd)

		tagFilter, _ := cmd.Flags().GetString("tag")
		resolved, err := config.ResolveSuite(suiteFile, resolveOptionsFromFlags(cmd, tagFilter, true))
		if err != nil {
			return fmt.Errorf("validate suite: %w", err)
		}
		for _, warning := range resolved.Warnings {
			fmt.Fprintf(cmd.ErrOrStderr(), "warning: %s\n", warning)
		}

		allowedHeaderEnvs, _ := cmd.Root().PersistentFlags().GetStringSlice("allow-header-env")

		cfg := provider.Config{
			Provider:           resolved.Provider,
			Model:              resolved.Model,
			BaseURL:            resolved.BaseURL,
			AllowCustomBaseURL: resolved.BaseURLTrusted,
			AllowedHeaderEnvs:  allowedHeaderEnvs,
			APIKey:             resolved.APIKey,
			Timeout:            resolved.Timeout,
			HTTP: provider.HTTPConfig{
				URL:               resolved.HTTP.URL,
				Headers:           convertHTTPHeaders(resolved.HTTP.Headers),
				Body:              resolved.HTTP.Body,
				ResponsePointer:   resolved.HTTP.ResponsePointer,
				AllowedHeaderEnvs: allowedHeaderEnvs,
			},
			Request: convertRequestShape(resolved.Request),
		}
		p, err := provider.Factory(cfg)
		if err != nil {
			return fmt.Errorf("create provider: %w", err)
		}

		r := runner.New(p, resolved.Concurrency)

		outputPath, _ := cmd.Flags().GetString("output")
		markdownPath, _ := cmd.Flags().GetString("markdown")
		junitPath, _ := cmd.Flags().GetString("junit")
		comparePath, _ := cmd.Flags().GetString("compare")
		compareOutputPath, _ := cmd.Flags().GetString("compare-output")
		compareMarkdownPath, _ := cmd.Flags().GetString("compare-markdown")
		allowTargetChange, _ := cmd.Flags().GetBool("allow-target-change")
		allowCaseChanges, _ := cmd.Flags().GetBool("allow-case-changes")
		includeOutput, _ := cmd.Flags().GetBool("include-output")
		if err := validateOutputPaths([]string{suiteFile, comparePath}, []string{outputPath, markdownPath, junitPath, compareOutputPath, compareMarkdownPath}); err != nil {
			return RuntimeError{Code: 2, Err: err}
		}

		if comparePath != "" {
			base, loadErr := baselinepkg.LoadArtifact(comparePath)
			if loadErr != nil {
				return RuntimeError{Code: 2, Err: loadErr}
			}
			preview := result.NewRunArtifact(resolved, version)
			// The preview has not executed any case, so only contract-level
			// differences are meaningful here. Comparing it through the full
			// comparison would report every case as an execution error.
			comparison, checkErr := baselinepkg.CompareContract(base, preview, baselinepkg.CompareOptions{AllowTargetChange: allowTargetChange, AllowCaseChanges: allowCaseChanges})
			if checkErr != nil {
				return RuntimeError{Code: 2, Err: checkErr}
			}
			if comparison.Status == baselinepkg.StatusIncompatible {
				if err := writeComparisonJSON(compareOutputPath, comparison); err != nil {
					return RuntimeError{Code: 3, Err: err}
				}
				if err := writeComparisonMarkdown(compareMarkdownPath, comparison); err != nil {
					return RuntimeError{Code: 3, Err: err}
				}
				// With --output - only the run JSON may go to stdout.
				out := cmd.OutOrStdout()
				if outputPath == "-" {
					out = cmd.ErrOrStderr()
				}
				printComparison(out, comparison)
				fmt.Fprintf(out, incompatibleBaselineHelp, comparePath)
				return RuntimeError{Code: 2, Err: fmt.Errorf("the suite does not match the accepted baseline")}
			}
		}
		run, err := r.ExecutePlan(cmd.Context(), resolved, runner.RunOptions{
			TagFilter:     tagFilter,
			CLIVersion:    version,
			IncludeOutput: includeOutput,
		})
		if err != nil {
			if run != nil {
				if writeErr := writeRunOutputs(cmd, run, outputPath, markdownPath, junitPath); writeErr != nil {
					return RuntimeError{Code: 3, Err: writeErr}
				}
			}
			if run != nil {
				code := result.ExitCodeForRun(run)
				if code != 0 {
					return RuntimeError{Code: code, Err: fmt.Errorf("execution failed: %w", err)}
				}
			}
			return RuntimeError{Code: 3, Err: fmt.Errorf("execution failed: %w", err)}
		}

		if outputPath != "-" {
			report.PrintRun(cmd.OutOrStdout(), run)
		}
		if err := writeRunOutputs(cmd, run, outputPath, markdownPath, junitPath); err != nil {
			return RuntimeError{Code: 3, Err: err}
		}
		if comparePath != "" {
			comparison, err := compareRunAgainstBaseline(comparePath, run, baselinepkg.CompareOptions{
				AllowTargetChange: allowTargetChange,
				AllowCaseChanges:  allowCaseChanges,
			})
			if err != nil {
				return RuntimeError{Code: 2, Err: err}
			}
			if compareOutputPath != "" {
				if err := writeComparisonJSON(compareOutputPath, comparison); err != nil {
					return RuntimeError{Code: 3, Err: err}
				}
			}
			if compareMarkdownPath != "" {
				if err := writeComparisonMarkdown(compareMarkdownPath, comparison); err != nil {
					return RuntimeError{Code: 3, Err: err}
				}
			}
			if outputPath == "-" {
				fmt.Fprintf(cmd.ErrOrStderr(), "comparison: %s\n", comparison.Status)
			} else {
				printComparison(cmd.OutOrStdout(), comparison)
			}
			if code := baselinepkg.ExitCodeForComparison(comparison); code != 0 {
				return RuntimeError{Code: code, Err: fmt.Errorf("comparison %s", comparison.Status)}
			}
		}

		if code := result.ExitCodeForRun(run); code != 0 {
			return RuntimeError{Code: code, Err: fmt.Errorf("run failed")}
		}
		return nil
	},
}

func convertHTTPHeaders(headers map[string]config.HTTPHeader) map[string]provider.HTTPHeader {
	if len(headers) == 0 {
		return nil
	}
	out := make(map[string]provider.HTTPHeader, len(headers))
	for name, header := range headers {
		out[name] = provider.HTTPHeader{Env: header.Env, Prefix: header.Prefix}
	}
	return out
}

func convertRequestShape(req config.RequestConfig) provider.RequestShape {
	shape := provider.RequestShape{
		SystemPrompt:        req.SystemPrompt,
		Temperature:         req.Temperature,
		MaxTokens:           req.MaxTokens,
		MaxCompletionTokens: req.MaxCompletionTokens,
		Seed:                req.Seed,
		JSONMode:            req.JSONMode,
	}
	if len(req.ResponseSchema) > 0 {
		shape.ResponseSchema = req.ResponseSchema
	}
	return shape
}

func validateOutputPaths(inputs, outputs []string) error {
	seen := append([]string(nil), inputs...)
	for _, output := range outputs {
		if output == "" || output == "-" {
			continue
		}
		absolute, err := filepath.Abs(output)
		if err != nil {
			return err
		}
		info, _ := os.Stat(output)
		for _, other := range seen {
			if other == "" || other == "-" {
				continue
			}
			otherAbsolute, err := filepath.Abs(other)
			if err != nil {
				return err
			}
			otherInfo, _ := os.Stat(other)
			if absolute == otherAbsolute || (info != nil && otherInfo != nil && os.SameFile(info, otherInfo)) {
				return fmt.Errorf("output %q would overwrite an input or another report", output)
			}
		}
		seen = append(seen, output)
	}
	return nil
}

func resolveOptionsFromFlags(cmd *cobra.Command, tagFilter string, requireCredentials bool) config.ResolveOptions {
	providerValue, _ := cmd.Root().PersistentFlags().GetString("provider")
	modelValue, _ := cmd.Root().PersistentFlags().GetString("model")
	baseURLValue, _ := cmd.Root().PersistentFlags().GetString("base-url")
	timeoutValue, _ := cmd.Root().PersistentFlags().GetString("timeout")
	concurrencyValue, _ := cmd.Root().PersistentFlags().GetInt("concurrency")
	repeatValue, _ := cmd.Root().PersistentFlags().GetInt("repeat")
	maxRequestsValue, _ := cmd.Root().PersistentFlags().GetInt("max-requests")
	allowedHeaderEnvs, _ := cmd.Root().PersistentFlags().GetStringSlice("allow-header-env")

	return config.ResolveOptions{
		TagFilter:          tagFilter,
		Provider:           providerValue,
		ProviderSet:        flagChanged(cmd, "provider"),
		Model:              modelValue,
		ModelSet:           flagChanged(cmd, "model"),
		BaseURL:            baseURLValue,
		BaseURLSet:         flagChanged(cmd, "base-url"),
		Timeout:            timeoutValue,
		TimeoutSet:         flagChanged(cmd, "timeout"),
		Concurrency:        concurrencyValue,
		ConcurrencySet:     flagChanged(cmd, "concurrency"),
		Repeat:             repeatValue,
		RepeatSet:          flagChanged(cmd, "repeat"),
		MaxRequests:        maxRequestsValue,
		MaxRequestsSet:     flagChanged(cmd, "max-requests"),
		RequireCredentials: requireCredentials,
		AllowedHeaderEnvs:  allowedHeaderEnvs,
	}
}

func flagChanged(cmd *cobra.Command, name string) bool {
	flag := cmd.Flag(name)
	return flag != nil && flag.Changed
}

func init() {
	rootCmd.AddCommand(runCmd)
	runCmd.Flags().String("tag", "", "filter tests by tag")

	runCmd.Flags().String("output", "", "write canonical JSON run artifact; use - for JSON stdout")
	runCmd.Flags().String("markdown", "", "write Markdown run report")
	runCmd.Flags().String("junit", "", "write JUnit XML run report")
	runCmd.Flags().String("compare", "", "compare this run against a baseline artifact")
	runCmd.Flags().String("compare-output", "", "write comparison JSON artifact when --compare is set")
	runCmd.Flags().String("compare-markdown", "", "write comparison Markdown report when --compare is set")
	runCmd.Flags().Bool("allow-target-change", false, "allow provider/model/endpoint target hash changes during comparison")
	runCmd.Flags().Bool("allow-case-changes", false, "allow added or removed cases during comparison")
	runCmd.Flags().Bool("include-output", false, "include raw model output in JSON artifacts")
}

func compareRunAgainstBaseline(path string, run *result.RunArtifact, opts baselinepkg.CompareOptions) (*baselinepkg.ComparisonArtifact, error) {
	base, err := baselinepkg.LoadArtifact(path)
	if err != nil {
		return nil, err
	}
	return baselinepkg.Compare(base, run, opts)
}

func writeRunOutputs(cmd *cobra.Command, run *result.RunArtifact, outputPath, markdownPath, junitPath string) error {
	if outputPath != "" {
		if err := writeSelectedRunOutput(cmd, outputPath, run); err != nil {
			return err
		}
	}
	if markdownPath != "" {
		if err := writeReportFile(markdownPath, func(w interface{ Write([]byte) (int, error) }) error {
			return report.WriteMarkdown(w, run)
		}); err != nil {
			return fmt.Errorf("write markdown report: %w", err)
		}
	}
	if junitPath != "" {
		if err := writeReportFile(junitPath, func(w interface{ Write([]byte) (int, error) }) error {
			return report.WriteJUnit(w, run)
		}); err != nil {
			return fmt.Errorf("write junit report: %w", err)
		}
	}
	return nil
}

func writeSelectedRunOutput(cmd *cobra.Command, outputPath string, run *result.RunArtifact) error {
	if outputPath == "-" {
		return writeRunJSON(cmd.OutOrStdout(), run)
	}
	return writeRunArtifact(outputPath, run)
}

func writeRunArtifact(path string, run *result.RunArtifact) error {
	if path == "" {
		return nil
	}
	// The artifact is written in one step so a reader never sees a
	// half-written file.
	return atomicfile.Write(path, func(w io.Writer) error {
		return writeRunJSON(w, run)
	})
}

func writeReportFile(path string, write func(w interface{ Write([]byte) (int, error) }) error) error {
	if path == "" {
		return nil
	}
	return atomicfile.Write(path, func(w io.Writer) error {
		return write(w)
	})
}

func writeRunJSON(w interface{ Write([]byte) (int, error) }, run *result.RunArtifact) error {
	if err := result.ValidateRunArtifact(run); err != nil {
		return err
	}
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	return enc.Encode(run)
}
