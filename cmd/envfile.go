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
	noEnvFileVar   = "BASEPLUMB_NO_ENV_FILE"
	maxNamesListed = 5
)

// envFileNames lists the variables a .env file may set: the documented
// provider keys and product settings.
var envFileNames = []string{
	"ANTHROPIC_API_KEY",
	"GROQ_API_KEY",
	"OLLAMA_API_KEY",
	"OPENAI_API_KEY",
	"BASEPLUMB_API_KEY",
	"BASEPLUMB_BASE_URL",
	"BASEPLUMB_CONCURRENCY",
	"BASEPLUMB_MAX_REQUESTS",
	"BASEPLUMB_MODEL",
	"BASEPLUMB_PROVIDER",
	"BASEPLUMB_REPEAT",
	"BASEPLUMB_TIMEOUT",
}

// loadEnvFileForCommand applies the .env rules shared by run and validate. It
// fails when a setting still uses its name from before the rename.
func loadEnvFileForCommand(cmd *cobra.Command) error {
	if err := checkRenamedVariables("", os.Getenv); err != nil {
		return err
	}
	off, _ := cmd.Root().PersistentFlags().GetBool(noEnvFileFlag)
	if envFileDisabled(off) {
		return nil
	}
	allowedHeaderEnvs, _ := cmd.Root().PersistentFlags().GetStringSlice("allow-header-env")
	return loadEnvFile(cmd.ErrOrStderr(), allowedHeaderEnvs)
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
func loadEnvFile(warnings io.Writer, extraNames []string) error {
	values, err := godotenv.Read(envFileName)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		// The parser error quotes the file, so it is not repeated here.
		fmt.Fprintf(warnings, "warning: %s could not be read and was ignored\n", envFileName)
		return nil
	}
	if err := checkRenamedVariables(" in "+envFileName, func(name string) string {
		if value := os.Getenv(name); value != "" {
			return value
		}
		return values[name]
	}); err != nil {
		return err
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
		return nil
	}
	slices.Sort(ignored)
	list := strings.Join(ignored, ", ")
	if len(ignored) > maxNamesListed {
		list = fmt.Sprintf("%s and %d more", strings.Join(ignored[:maxNamesListed], ", "), len(ignored)-maxNamesListed)
	}
	fmt.Fprintf(warnings, "warning: %s sets variables that are not Baseplumb settings; ignored: %s. Export a variable the suite needs, or name it with --allow-header-env\n", envFileName, list)
	return nil
}
