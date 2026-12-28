package cmd

import (
	"fmt"

	"github.com/nobi004/baseplumb/internal/config"
	"github.com/spf13/cobra"
)

var validateCmd = &cobra.Command{
	Use:   "validate [suite-file]",
	Short: "Validate a baseplumb suite without sending provider requests",
	Args:  cobra.MaximumNArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		suiteFile := config.DefaultSuitePath
		if len(args) == 1 {
			suiteFile = args[0]
		}

		if err := checkRenamedFolder(suiteFile); err != nil {
			return err
		}
		if err := loadEnvFileForCommand(cmd); err != nil {
			return err
		}

		tagFilter, _ := cmd.Flags().GetString("tag")
		resolved, err := config.ResolveSuite(suiteFile, resolveOptionsFromFlags(cmd, tagFilter, false))
		if err != nil {
			return fmt.Errorf("validate suite: %w", err)
		}
		for _, warning := range resolved.Warnings {
			fmt.Fprintf(cmd.ErrOrStderr(), "warning: %s\n", warning)
		}
		fmt.Fprintf(cmd.OutOrStdout(), "OK: %s has %d selected test(s), %d skipped\n", suiteFile, len(resolved.Tests), len(resolved.Skipped))
		return nil
	},
}

func init() {
	rootCmd.AddCommand(validateCmd)
	validateCmd.Flags().String("tag", "", "validate only tests selected by tag")
}
