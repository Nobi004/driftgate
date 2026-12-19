package cmd

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/spf13/cobra"
)

func TestInitRefusesExistingSuiteWithoutForce(t *testing.T) {
	t.Chdir(t.TempDir())
	if err := os.MkdirAll(".driftgate", 0755); err != nil {
		t.Fatalf("create .driftgate: %v", err)
	}
	path := filepath.Join(".driftgate", "suite.yaml")
	original := []byte("original: true\n")
	if err := os.WriteFile(path, original, 0644); err != nil {
		t.Fatalf("write original suite: %v", err)
	}

	initForce = false
	err := initCmd.RunE(initTestCommand("groq", "openai/gpt-oss-20b"), nil)
	if err == nil {
		t.Fatal("expected init to refuse existing suite")
	}

	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read suite: %v", err)
	}
	if string(got) != string(original) {
		t.Fatalf("suite was overwritten without --force")
	}
}

func TestInitForceOverwritesExistingSuite(t *testing.T) {
	t.Chdir(t.TempDir())
	if err := os.MkdirAll(".driftgate", 0755); err != nil {
		t.Fatalf("create .driftgate: %v", err)
	}
	path := filepath.Join(".driftgate", "suite.yaml")
	if err := os.WriteFile(path, []byte("original: true\n"), 0644); err != nil {
		t.Fatalf("write original suite: %v", err)
	}

	initForce = true
	t.Cleanup(func() { initForce = false })
	err := initCmd.RunE(initTestCommand("ollama", "llama3.2"), nil)
	if err != nil {
		t.Fatalf("force init failed: %v", err)
	}

	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read suite: %v", err)
	}
	if !containsAll(string(got), []string{"version: 1", "provider: ollama", "model: llama3.2", "id: example-hello"}) {
		t.Fatalf("forced suite did not contain expected v1 scaffold:\n%s", got)
	}
}

func initTestCommand(providerName, model string) *cobra.Command {
	root := &cobra.Command{Use: "driftgate"}
	root.PersistentFlags().String("provider", providerName, "")
	root.PersistentFlags().String("model", model, "")
	child := &cobra.Command{Use: "init"}
	root.AddCommand(child)
	return child
}

// TestInitRejectsModelForHTTPProvider ensures `init --provider http --model X`
// fails instead of silently discarding the model.
//
// The http provider calls an application endpoint rather than a model API, so
// a model is never valid for it. The run and validate paths already reject a
// model for this provider; init must agree rather than write a suite that
// differs from what the caller asked for.
func TestInitRejectsModelForHTTPProvider(t *testing.T) {
	t.Chdir(t.TempDir())

	initForce = false
	err := initCmd.RunE(initTestCommand("http", "openai/gpt-oss-20b"), nil)
	if err == nil {
		t.Fatal("expected init to reject --model for the http provider")
	}
	if !strings.Contains(err.Error(), "model") {
		t.Fatalf("error should mention the model flag, got %q", err.Error())
	}

	if _, statErr := os.Stat(filepath.Join(".driftgate", "suite.yaml")); statErr == nil {
		t.Fatal("init wrote a suite despite rejecting the model flag")
	}
}

func containsAll(value string, needles []string) bool {
	for _, needle := range needles {
		if !strings.Contains(value, needle) {
			return false
		}
	}
	return true
}
