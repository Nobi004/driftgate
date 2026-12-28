package cmd

import (
	"errors"
	"fmt"
	"os"

	baselinepkg "github.com/nobi004/baseplumb/internal/baseline"
	"github.com/spf13/cobra"
)

var baselineCmd = &cobra.Command{
	Use:   "baseline",
	Short: "Manage accepted Baseplumb baselines",
}

var baselineAcceptCmd = &cobra.Command{
	Use:   "accept RUN_ARTIFACT",
	Short: "Accept a passing live run artifact as a baseline",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		path, _ := cmd.Flags().GetString("path")
		force, _ := cmd.Flags().GetBool("force")
		if err := validateOutputPaths(args, []string{path}); err != nil {
			return RuntimeError{Code: 2, Err: err}
		}
		if err := checkRenamedFolder(args[0], path); err != nil {
			return RuntimeError{Code: 2, Err: err}
		}
		run, err := baselinepkg.LoadArtifact(args[0])
		if err != nil {
			return RuntimeError{Code: 2, Err: err}
		}
		baseline, err := baselinepkg.Accept(run, path, force)
		if err != nil {
			var pathErr *os.PathError
			if errors.As(err, &pathErr) && !errors.Is(err, os.ErrExist) {
				return RuntimeError{Code: 3, Err: err}
			}
			return RuntimeError{Code: 2, Err: err}
		}
		fmt.Fprintf(cmd.OutOrStdout(), "accepted baseline %s at %s\n", baseline.RunID, path)
		return nil
	},
}

func init() {
	rootCmd.AddCommand(baselineCmd)
	baselineCmd.AddCommand(baselineAcceptCmd)
	baselineAcceptCmd.Flags().String("path", ".baseplumb/baseline.json", "baseline artifact path")
	baselineAcceptCmd.Flags().Bool("force", false, "replace an existing baseline artifact")
}
