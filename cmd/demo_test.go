package cmd

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/spf13/cobra"
)

func TestDemoCommandShowsRecordedRegression(t *testing.T) {
	cmd := demoTestCommand()
	var out bytes.Buffer
	cmd.SetOut(&out)

	if err := demoCmd.RunE(cmd, nil); err != nil {
		t.Fatalf("demo failed: %v", err)
	}
	got := out.String()
	if !strings.Contains(got, demoLabel) {
		t.Fatalf("missing demo label:\n%s", got)
	}
	if !strings.Contains(got, "comparison: fail") {
		t.Fatalf("missing expected comparison failure:\n%s", got)
	}
}

func TestDemoExportRefusesOverwrite(t *testing.T) {
	dir := t.TempDir()
	existing := filepath.Join(dir, "demo-baseline.json")
	if err := os.WriteFile(existing, []byte("keep me"), 0644); err != nil {
		t.Fatalf("write existing file: %v", err)
	}

	base := demoRun("base", demoBaselineOutputs())
	base.Kind = "baseline"
	candidate := demoRun("candidate", demoCandidateOutputs())
	comparison, err := compareRunForDemo(base, candidate)
	if err != nil {
		t.Fatalf("compare demo: %v", err)
	}
	if err := exportDemo(dir, base, candidate, comparison); err == nil {
		t.Fatal("expected export to refuse overwrite")
	}
	got, err := os.ReadFile(existing)
	if err != nil {
		t.Fatalf("read existing file: %v", err)
	}
	if string(got) != "keep me" {
		t.Fatal("existing file was overwritten")
	}
}

func TestDemoRejectsRuntimeFlags(t *testing.T) {
	cmd := demoTestCommand()
	flag := cmd.Root().PersistentFlags().Lookup("provider")
	if err := flag.Value.Set("groq"); err != nil {
		t.Fatalf("set provider flag: %v", err)
	}
	flag.Changed = true

	if err := rejectDemoRuntimeFlags(cmd); err == nil {
		t.Fatal("expected provider flag to be rejected")
	}
}

func demoTestCommand() *cobra.Command {
	root := &cobra.Command{Use: "driftgate"}
	root.PersistentFlags().String("provider", "", "")
	root.PersistentFlags().String("model", "", "")
	root.PersistentFlags().String("base-url", "", "")
	root.PersistentFlags().Int("concurrency", 0, "")
	root.PersistentFlags().String("timeout", "", "")
	root.PersistentFlags().Int("repeat", 0, "")
	root.PersistentFlags().Int("max-requests", 0, "")
	child := &cobra.Command{Use: "demo"}
	child.Flags().String("output-dir", "", "")
	root.AddCommand(child)
	return child
}
