package cmd

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// Baseplumb was named DriftGate before v0.4.0. Settings and files under the old
// name are refused rather than ignored: ignoring one would run the suite with a
// different provider, model or limit without saying so.
const (
	variablePrefix    = "BASEPLUMB_"
	oldVariablePrefix = "DRIFTGATE_"
	folder            = ".baseplumb"
	oldFolder         = ".driftgate"
)

// checkRenamedVariables returns an error when a setting is present only under
// its old name. lookup returns the value of a variable, empty when it is unset.
// source is added to the message, and values are never printed.
func checkRenamedVariables(source string, lookup func(string) string) error {
	var renamed []string
	for _, name := range append([]string{noEnvFileVar}, envFileNames...) {
		suffix, ours := strings.CutPrefix(name, variablePrefix)
		if !ours {
			continue
		}
		if old := oldVariablePrefix + suffix; lookup(old) != "" && lookup(name) == "" {
			renamed = append(renamed, fmt.Sprintf("%s is now %s", old, name))
		}
	}
	if len(renamed) == 0 {
		return nil
	}
	return fmt.Errorf("DriftGate was renamed to Baseplumb; rename these variables%s: %s", source, strings.Join(renamed, ", "))
}

// checkRenamedFolder returns an error when a path in .baseplumb does not exist
// but the same file is still in .driftgate.
func checkRenamedFolder(paths ...string) error {
	for _, path := range paths {
		rest, ours := strings.CutPrefix(filepath.ToSlash(filepath.Clean(path)), folder+"/")
		if !ours {
			continue
		}
		if _, err := os.Stat(path); !os.IsNotExist(err) {
			continue
		}
		if _, err := os.Stat(filepath.Join(oldFolder, filepath.FromSlash(rest))); err == nil {
			return fmt.Errorf("%s not found; DriftGate was renamed to Baseplumb, so rename the %s folder to %s", path, oldFolder, folder)
		}
	}
	return nil
}
