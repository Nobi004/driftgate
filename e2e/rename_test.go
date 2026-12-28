package e2e

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

// The product was named DriftGate before v0.4.0. A setting under the old name
// must stop the command instead of being ignored, because the run would
// otherwise use a different provider, model or limit without saying so.
func TestOldVariableNamesStopTheCommand(t *testing.T) {
	server := newRecorder(t)
	dir := t.TempDir()
	put(t, dir, "suite.yaml", compatibleSuite(server.URL))

	for _, name := range []string{
		"API_KEY", "BASE_URL", "CONCURRENCY", "MAX_REQUESTS", "MODEL",
		"NO_ENV_FILE", "PROVIDER", "REPEAT", "TIMEOUT",
	} {
		for _, command := range []string{"run", "validate"} {
			out := runEnv(t, dir, []string{"DRIFTGATE_" + name + "=old-value"}, 2, command, "suite.yaml")
			if !bytes.Contains(out, []byte("DRIFTGATE_"+name+" is now BASEPLUMB_"+name)) {
				t.Errorf("%s: no migration message for %s:\n%s", command, name, out)
			}
			if bytes.Contains(out, []byte("old-value")) {
				t.Errorf("%s: the value of %s was printed", command, name)
			}
		}
	}
	if got := server.take(); len(got) != 0 {
		t.Errorf("%d request(s) were sent with an old variable set", len(got))
	}

	// Both names may be set while a workflow moves over, and empty is unset.
	runEnv(t, dir, []string{"DRIFTGATE_REPEAT=2", "BASEPLUMB_REPEAT=1"}, 0, "run", "suite.yaml")
	runEnv(t, dir, []string{"DRIFTGATE_REPEAT="}, 0, "run", "suite.yaml")
}

func TestOldNamesInTheEnvFileStopTheCommand(t *testing.T) {
	server := newRecorder(t)
	dir := t.TempDir()
	put(t, dir, "suite.yaml", compatibleSuite(server.URL))
	put(t, dir, ".env", "DRIFTGATE_MODEL=old-value\n")

	out := run(t, dir, 2, "run", "suite.yaml")
	if !bytes.Contains(out, []byte("DRIFTGATE_MODEL is now BASEPLUMB_MODEL")) || !bytes.Contains(out, []byte(".env")) {
		t.Errorf("no migration message:\n%s", out)
	}
	if bytes.Contains(out, []byte("old-value")) {
		t.Error("a value from the file was printed")
	}
	run(t, dir, 0, "run", "suite.yaml", "--no-env-file")
	put(t, dir, ".env", "DRIFTGATE_MODEL=m\nBASEPLUMB_MODEL=m\n")
	run(t, dir, 0, "run", "suite.yaml")
}

func TestOldFolderStopsTheCommand(t *testing.T) {
	server := newRecorder(t)
	dir := t.TempDir()
	if err := os.Mkdir(filepath.Join(dir, ".driftgate"), 0o755); err != nil {
		t.Fatal(err)
	}
	put(t, dir, ".driftgate/suite.yaml", compatibleSuite(server.URL))
	put(t, dir, ".driftgate/baseline.json", "{}")
	put(t, dir, "run.json", "{}")

	for _, args := range [][]string{
		{"run"},
		{"validate"},
		{"init", "--provider", "groq", "--model", "m"},
		{"baseline", "accept", "run.json"},
		{"compare", ".baseplumb/baseline.json", "run.json"},
		{"run", ".driftgate/suite.yaml", "--compare", ".baseplumb/baseline.json"},
	} {
		out := run(t, dir, 2, args...)
		if !bytes.Contains(out, []byte("rename the .driftgate folder to .baseplumb")) {
			t.Errorf("%v: no migration message:\n%s", args, out)
		}
	}
	if _, err := os.Stat(filepath.Join(dir, ".baseplumb")); !os.IsNotExist(err) {
		t.Error("a refused command created .baseplumb")
	}

	// A path is only a path: naming the old folder explicitly still works.
	run(t, dir, 0, "run", ".driftgate/suite.yaml")
	if err := os.Rename(filepath.Join(dir, ".driftgate"), filepath.Join(dir, ".baseplumb")); err != nil {
		t.Fatal(err)
	}
	run(t, dir, 0, "run")
}

func TestOldHeaderVariablePrefixIsExplained(t *testing.T) {
	dir := t.TempDir()
	put(t, dir, "suite.yaml", `version: 1
suite_id: header
provider: http
http:
  url: http://127.0.0.1:1/
  headers: {Authorization: {env: DRIFTGATE_APP_TOKEN}}
  body: {prompt: "{{.Prompt}}"}
  response_pointer: /text
tests:
  - {id: a, name: a, prompt: hi, assertions: [{type: contains, value: a}]}
`)
	out := run(t, dir, 2, "validate", "suite.yaml")
	if !bytes.Contains(out, []byte("BASEPLUMB_APP_TOKEN")) {
		t.Errorf("no migration message:\n%s", out)
	}
}
