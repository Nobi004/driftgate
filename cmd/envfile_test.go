package cmd

import (
	"bytes"
	"os"
	"strings"
	"testing"
)

// unsetEnv removes a variable for the test and restores it afterwards.
func unsetEnv(t *testing.T, names ...string) {
	t.Helper()
	for _, name := range names {
		t.Setenv(name, "")
		os.Unsetenv(name)
	}
}

func writeEnvFile(t *testing.T, content string) {
	t.Helper()
	t.Chdir(t.TempDir())
	if err := os.WriteFile(".env", []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestLoadEnvFileLoadsEveryDocumentedName(t *testing.T) {
	names := []string{
		"ANTHROPIC_API_KEY", "GROQ_API_KEY", "OPENAI_API_KEY", "OLLAMA_API_KEY", "DRIFTGATE_API_KEY",
		"DRIFTGATE_PROVIDER", "DRIFTGATE_MODEL", "DRIFTGATE_BASE_URL", "DRIFTGATE_TIMEOUT",
		"DRIFTGATE_CONCURRENCY", "DRIFTGATE_REPEAT", "DRIFTGATE_MAX_REQUESTS",
	}
	unsetEnv(t, names...)
	writeEnvFile(t, strings.Join(names, "=value\n")+"=value\n")

	var warnings bytes.Buffer
	loadEnvFile(&warnings, nil)
	for _, name := range names {
		if os.Getenv(name) != "value" {
			t.Errorf("%s was not loaded", name)
		}
	}
	if warnings.Len() != 0 {
		t.Errorf("unexpected warning: %s", &warnings)
	}
}

func TestLoadEnvFileIgnoresOtherNames(t *testing.T) {
	unsetEnv(t, "QA_OTHER", "QA_NAMED", "DRIFTGATE_NO_ENV_FILE")
	writeEnvFile(t, "QA_OTHER=private\nQA_NAMED=named\nDRIFTGATE_NO_ENV_FILE=1\n")

	var warnings bytes.Buffer
	loadEnvFile(&warnings, []string{"QA_NAMED"})
	if _, present := os.LookupEnv("QA_OTHER"); present {
		t.Error("an undocumented name was loaded")
	}
	if _, present := os.LookupEnv("DRIFTGATE_NO_ENV_FILE"); present {
		t.Error("the off switch must come from the real environment")
	}
	if os.Getenv("QA_NAMED") != "named" {
		t.Error("a name given with --allow-header-env must be loaded")
	}
	got := warnings.String()
	if !strings.Contains(got, "QA_OTHER") || strings.Contains(got, "private") {
		t.Errorf("warning = %q, want the name without the value", got)
	}
}

func TestLoadEnvFileKeepsExistingValues(t *testing.T) {
	t.Setenv("GROQ_API_KEY", "real")
	// An empty variable is still set, so the file must not fill it in.
	t.Setenv("DRIFTGATE_MODEL", "")
	writeEnvFile(t, "GROQ_API_KEY=file\nDRIFTGATE_MODEL=file\n")

	loadEnvFile(&bytes.Buffer{}, nil)
	if got := os.Getenv("GROQ_API_KEY"); got != "real" {
		t.Errorf("GROQ_API_KEY = %q, want the existing value", got)
	}
	if got := os.Getenv("DRIFTGATE_MODEL"); got != "" {
		t.Errorf("DRIFTGATE_MODEL = %q, want the existing empty value", got)
	}
}

func TestLoadEnvFileReportsAnUnreadableFileWithoutItsContent(t *testing.T) {
	writeEnvFile(t, "GROQ_API_KEY=ok\nthis line holds private text\n")
	unsetEnv(t, "GROQ_API_KEY")

	var warnings bytes.Buffer
	loadEnvFile(&warnings, nil)
	got := warnings.String()
	if !strings.Contains(got, ".env") || strings.Contains(got, "private") {
		t.Errorf("warning = %q, want a notice without the file content", got)
	}
}

func TestLoadEnvFileIsSilentWithoutAFile(t *testing.T) {
	t.Chdir(t.TempDir())
	var warnings bytes.Buffer
	loadEnvFile(&warnings, nil)
	if warnings.Len() != 0 {
		t.Errorf("unexpected warning: %s", &warnings)
	}
}

func TestEnvFileDisabled(t *testing.T) {
	for value, want := range map[string]bool{"": false, "0": false, "false": false, "1": true, "true": true, "yes": true} {
		t.Setenv("DRIFTGATE_NO_ENV_FILE", value)
		if got := envFileDisabled(false); got != want {
			t.Errorf("DRIFTGATE_NO_ENV_FILE=%q disabled = %v, want %v", value, got, want)
		}
	}
	t.Setenv("DRIFTGATE_NO_ENV_FILE", "")
	if !envFileDisabled(true) {
		t.Error("the flag must turn the file off")
	}
}
