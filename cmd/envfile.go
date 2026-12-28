package cmd

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"slices"
	"strconv"
	"strings"

	"github.com/joho/godotenv"
	"github.com/spf13/cobra"
)

const (
	envFileName    = ".env"
	noEnvFileFlag  = "no-env-file"
	noEnvFileVar   = "DRIFTGATE_NO_ENV_FILE"
	maxNamesListed = 5
)

// envFileNames lists the variables a .env file may set: the documented
// provider keys and product settings.
var envFileNames = []string{
	"ANTHROPIC_API_KEY",
	"GROQ_API_KEY",
	"OLLAMA_API_KEY",
	"OPENAI_API_KEY",
	"DRIFTGATE_API_KEY",
	"DRIFTGATE_BASE_URL",
	"DRIFTGATE_CONCURRENCY",
	"DRIFTGATE_MAX_REQUESTS",
	"DRIFTGATE_MODEL",
	"DRIFTGATE_PROVIDER",
	"DRIFTGATE_REPEAT",
	"DRIFTGATE_TIMEOUT",
}

// loadEnvFileForCommand applies the .env rules shared by run and validate.
func loadEnvFileForCommand(cmd *cobra.Command) {
	off, _ := cmd.Root().PersistentFlags().GetBool(noEnvFileFlag)
	if envFileDisabled(off) {
		return
	}
	allowedHeaderEnvs, _ := cmd.Root().PersistentFlags().GetStringSlice("allow-header-env")
	loadEnvFile(cmd.ErrOrStderr(), allowedHeaderEnvs)
}

// envFileDisabled reports whether the operator turned the .env file off. Any
// value that is not a recognised false turns it off.
func envFileDisabled(flag bool) bool {
	value := os.Getenv(noEnvFileVar)
	if flag || value == "" {
		return flag
	}
	off, err := strconv.ParseBool(value)
	return err != nil || off
}

// loadEnvFile reads the documented settings, and the variables named with
// --allow-header-env, from .env in the working directory.
//
// A variable that is already set, even to an empty value, is left alone. Any
// other name is ignored with a warning. Values are never printed.
func loadEnvFile(warnings io.Writer, extraNames []string) {
	values, err := godotenv.Read(envFileName)
	if errors.Is(err, fs.ErrNotExist) {
		return
	}
	if err != nil {
		// The parser error quotes the file, so it is not repeated here.
		fmt.Fprintf(warnings, "warning: %s could not be read and was ignored\n", envFileName)
		return
	}

	var ignored []string
	for name, value := range values {
		if !slices.Contains(envFileNames, name) && !slices.Contains(extraNames, name) {
			ignored = append(ignored, name)
			continue
		}
		if _, present := os.LookupEnv(name); present {
			continue
		}
		if err := os.Setenv(name, value); err != nil {
			fmt.Fprintf(warnings, "warning: %s from %s could not be set\n", name, envFileName)
		}
	}
	if len(ignored) == 0 {
		return
	}
	slices.Sort(ignored)
	list := strings.Join(ignored, ", ")
	if len(ignored) > maxNamesListed {
		list = fmt.Sprintf("%s and %d more", strings.Join(ignored[:maxNamesListed], ", "), len(ignored)-maxNamesListed)
	}
	fmt.Fprintf(warnings, "warning: %s sets variables that are not Driftgate settings; ignored: %s. Export a variable the suite needs, or name it with --allow-header-env\n", envFileName, list)
}
