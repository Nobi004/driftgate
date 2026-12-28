package cmd

import (
	"github.com/spf13/cobra"
)

var rootCmd = &cobra.Command{
	Use:           "driftgate",
	Short:         "Driftgate tests expected AI outputs",
	SilenceUsage:  true,
	SilenceErrors: true,
	Long: `Driftgate runs expected-output checks for AI applications
from YAML suites and reports clear pass/fail results for CI.`,
}

func init() {
	rootCmd.PersistentFlags().IntP("concurrency", "c", 0, "max parallel test execution")
	rootCmd.PersistentFlags().String("provider", "", "provider (anthropic|groq|ollama|openai-compatible|http)")
	rootCmd.PersistentFlags().String("model", "", "model name")
	rootCmd.PersistentFlags().String("base-url", "", "custom API base URL (optional)")
	rootCmd.PersistentFlags().String("timeout", "", "per-test timeout, for example 30s or 2m")
	rootCmd.PersistentFlags().Int("repeat", 0, "number of samples per selected test")
	rootCmd.PersistentFlags().Int("max-requests", 0, "maximum planned requests before refusing a run")
	rootCmd.PersistentFlags().Bool(noEnvFileFlag, false, "do not read settings from .env in the working directory")
	rootCmd.PersistentFlags().StringSlice("allow-header-env", nil, "environment variables a suite may read into an outbound request header")
}
