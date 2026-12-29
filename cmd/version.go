package cmd

import (
	"fmt"
	"runtime/debug"

	"github.com/spf13/cobra"
)

// Release builds set these through -ldflags "-X ...". They start empty so that
// init can tell a value that was set from one that was not.
var (
	version string
	commit  string
	date    string
)

var versionCmd = &cobra.Command{
	Use:   "version",
	Short: "Print the version of driftgate",
	Run: func(cmd *cobra.Command, args []string) {
		fmt.Fprintf(cmd.OutOrStdout(), "driftgate %s\ncommit %s\nbuilt %s\n", version, commit, date)
	},
}

func init() {
	info, _ := debug.ReadBuildInfo()
	version, commit, date = resolveVersion(version, commit, date, info)
	rootCmd.AddCommand(versionCmd)
}

// resolveVersion fills in the values that -ldflags did not set from the build
// information Go records in the binary, for example after "go install". Values
// that are already set are never changed. info may be nil. Without a recorded
// build time, the commit time (vcs.time) stands in for the date.
func resolveVersion(version, commit, date string, info *debug.BuildInfo) (string, string, string) {
	if info != nil {
		if version == "" && info.Main.Version != "(devel)" {
			version = info.Main.Version
		}
		for _, s := range info.Settings {
			switch {
			case s.Key == "vcs.revision" && commit == "":
				commit = s.Value
			case s.Key == "vcs.time" && date == "":
				date = s.Value
			}
		}
	}
	if version == "" {
		version = "dev"
	}
	if commit == "" {
		commit = "unknown"
	}
	if date == "" {
		date = "unknown"
	}
	return version, commit, date
}
