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

func containsAll(value string, needles []string) bool {
	for _, needle := range needles {
		if !strings.Contains(value, needle) {
			return false
		}
	}
	return true
}
