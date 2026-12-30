package e2e

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os/exec"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"
)

// recorder is a local stand-in for an OpenAI-compatible endpoint. It keeps the
// Authorization headers it received and answers with body.
type recorder struct {
	*httptest.Server
	mu   sync.Mutex
	auth [][]string
	body string
}

func newRecorder(t *testing.T) *recorder {
	t.Helper()
	r := &recorder{body: `{"model":"m","choices":[{"message":{"content":"billing"}}]}`}
	r.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		r.mu.Lock()
		defer r.mu.Unlock()
		r.auth = append(r.auth, req.Header.Values("Authorization"))
		fmt.Fprint(w, r.body)
	}))
	t.Cleanup(r.Close)
	return r
}

// take returns the Authorization headers received since the last call.
func (r *recorder) take() [][]string {
	r.mu.Lock()
	defer r.mu.Unlock()
	got := r.auth
	r.auth = nil
	return got
}

func compatibleSuite(url string) string {
	return fmt.Sprintf(`version: 1
suite_id: compatible
provider: openai-compatible
model: m
base_url: %q
timeout: 5s
tests:
  - id: route
    name: Route
    prompt: route this ticket
    assertions: [{type: contains, value: billing}]
`, url)
}

// runEnv runs the binary with extra environment variables.
func runEnv(t *testing.T, dir string, env []string, want int, args ...string) []byte {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	c := command(ctx, dir, args...)
	c.Env = append(c.Env, env...)
	out, err := c.CombinedOutput()
	code := 0
	if err != nil {
		e, ok := err.(*exec.ExitError)
		if !ok {
			t.Fatal(err)
		}
		code = e.ExitCode()
	}
	if code != want {
		t.Fatalf("%v exit=%d want=%d\n%s", args, code, want, out)
	}
	return out
}

func TestLoopbackEndpointNeedsNoKey(t *testing.T) {
	dir := t.TempDir()
	server := newRecorder(t)
	put(t, dir, "suite.yaml", compatibleSuite(server.URL))
	run(t, dir, 0, "run", "suite.yaml")
	if got := server.take(); len(got) != 1 || len(got[0]) != 0 {
		t.Fatalf("authorization headers = %v, want one request without a header", got)
	}
}

func TestHostedEndpointWithoutKeyFailsBeforeRequest(t *testing.T) {
	dir := t.TempDir()
	put(t, dir, "suite.yaml", compatibleSuite("https://api.openai.com/v1"))
	out := run(t, dir, 2, "run", "suite.yaml")
	if !bytes.Contains(out, []byte("OPENAI_API_KEY")) {
		t.Fatalf("the error must name the missing variable: %s", out)
	}
}

// TestMissingHeaderVariableIsNamed checks that a forgotten token, such as a CI
// secret that was never added, is named and is not retried.
func TestMissingHeaderVariableIsNamed(t *testing.T) {
	dir := t.TempDir()
	server := newRecorder(t)
	server.body = `{"text":"billing"}`
	config := strings.Replace(suite(server.URL), "  body:", "  headers: {Authorization: {env: DRIFTGATE_APP_TOKEN, prefix: \"Bearer \"}}\n  body:", 1)
	put(t, dir, "suite.yaml", strings.Replace(config, "max_retries: 0", "max_retries: 2", 1))

	const want = "provider request not sent: environment variable DRIFTGATE_APP_TOKEN is not set"
	for name, env := range map[string][]string{"unset": nil, "empty": {"DRIFTGATE_APP_TOKEN="}} {
		out := runEnv(t, dir, env, 3, "run", "suite.yaml", "--output", "run.json")
		for source, text := range map[string][]byte{
			"output": out, "run.json": read(t, dir, "run.json"),
		} {
			if !bytes.Contains(text, []byte(want)) {
				t.Errorf("%s: %s does not name the missing variable:\n%s", name, source, text)
			}
		}
		if !bytes.Contains(read(t, dir, "run.json"), []byte(`"attempts": 1`)) {
			t.Errorf("%s: a missing variable was retried", name)
		}
		if got := server.take(); len(got) != 0 {
			t.Errorf("%s: requests = %d, want 0", name, len(got))
		}
	}

	runEnv(t, dir, []string{"DRIFTGATE_APP_TOKEN=made-up"}, 0, "run", "suite.yaml")
	if got := server.take(); len(got) != 1 || len(got[0]) != 1 || got[0][0] != "Bearer made-up" {
		t.Fatalf("authorization headers = %v, want the token", got)
	}
}

func TestUndecodableResponseIsNotRetried(t *testing.T) {
	dir := t.TempDir()
	server := newRecorder(t)
	server.body = `<html>not json</html>`
	put(t, dir, "suite.yaml", compatibleSuite(server.URL))
	run(t, dir, 3, "run", "suite.yaml", "--output", "run.json")
	if got := len(server.take()); got != 1 {
		t.Fatalf("requests = %d, want 1", got)
	}
	if !bytes.Contains(read(t, dir, "run.json"), []byte("(decode)")) {
		t.Fatal("the artifact must record the decode failure class")
	}
}

func TestEmptyNumericEnvironmentIsUnset(t *testing.T) {
	dir := t.TempDir()
	server := newRecorder(t)
	put(t, dir, "suite.yaml", compatibleSuite(server.URL))
	runEnv(t, dir, []string{"DRIFTGATE_REPEAT=", "DRIFTGATE_CONCURRENCY=", "DRIFTGATE_MAX_REQUESTS="}, 0, "run", "suite.yaml")
}

// TestEarlierBaselineIsRefused checks that a baseline recorded before the
// default request changed cannot be compared as if nothing had changed.
func TestEarlierBaselineIsRefused(t *testing.T) {
	dir := t.TempDir()
	server := newRecorder(t)
	put(t, dir, "suite.yaml", compatibleSuite(server.URL))
	run(t, dir, 0, "run", "suite.yaml", "--output", "run.json")
	run(t, dir, 0, "baseline", "accept", "run.json", "--path", "baseline.json")
	run(t, dir, 0, "run", "suite.yaml", "--compare", "baseline.json")

	old := regexp.MustCompile(`"hash_version": \d+`).ReplaceAll(read(t, dir, "baseline.json"), []byte(`"hash_version": 2`))
	put(t, dir, "baseline.json", string(old))
	server.take()
	out := run(t, dir, 2, "run", "suite.yaml", "--compare", "baseline.json")
	if !bytes.Contains(out, []byte("accept a new baseline")) {
		t.Fatalf("the error must say how to recover: %s", out)
	}
	if got := len(server.take()); got != 0 {
		t.Fatalf("requests = %d, want none before the refusal", got)
	}
}

func TestEnvFileLoadsOnlyDocumentedSettings(t *testing.T) {
	dir := t.TempDir()
	server := newRecorder(t)
	put(t, dir, "suite.yaml", compatibleSuite(server.URL))
	put(t, dir, ".env", "OPENAI_API_KEY=file-key\nUNRELATED_SETTING=private-value\n")

	expect := func(name, auth string, out []byte, warned bool) {
		t.Helper()
		got := server.take()
		if len(got) != 1 {
			t.Fatalf("%s: requests = %d, want 1", name, len(got))
		}
		sent := ""
		if len(got[0]) > 0 {
			sent = got[0][0]
		}
		if sent != auth {
			t.Errorf("%s: authorization = %q, want %q", name, sent, auth)
		}
		if bytes.Contains(out, []byte("UNRELATED_SETTING")) != warned {
			t.Errorf("%s: warning present = %v, want %v\n%s", name, !warned, warned, out)
		}
		if bytes.Contains(out, []byte("private-value")) || bytes.Contains(out, []byte("file-key")) {
			t.Errorf("%s: a value from the file was printed", name)
		}
	}

	expect("default", "Bearer file-key", run(t, dir, 0, "run", "suite.yaml"), true)
	expect("environment wins", "Bearer real-key", runEnv(t, dir, []string{"OPENAI_API_KEY=real-key"}, 0, "run", "suite.yaml"), true)
	expect("off by flag", "", run(t, dir, 0, "run", "suite.yaml", "--no-env-file"), false)
	expect("off by variable", "", runEnv(t, dir, []string{"DRIFTGATE_NO_ENV_FILE=1"}, 0, "run", "suite.yaml"), false)

	if out := run(t, dir, 0, "validate", "suite.yaml"); !bytes.Contains(out, []byte("UNRELATED_SETTING")) {
		t.Errorf("validate must apply the same rule: %s", out)
	}
}

// TestIncompatibleBaselineIsExplained checks that a changed suite is refused
// with the name of the changed test, a way forward and a written report, and
// still without sending a request.
func TestIncompatibleBaselineIsExplained(t *testing.T) {
	dir := t.TempDir()
	server := newRecorder(t)
	config := compatibleSuite(server.URL)
	put(t, dir, "suite.yaml", config)
	run(t, dir, 0, "run", "suite.yaml", "--output", "run.json")
	run(t, dir, 0, "baseline", "accept", "run.json", "--path", "baseline.json")
	accepted := read(t, dir, "baseline.json")
	var baseline struct {
		Cases []struct {
			ID string `json:"id"`
		} `json:"cases"`
	}
	if err := json.Unmarshal(accepted, &baseline); err != nil || len(baseline.Cases) == 0 {
		t.Fatalf("no cases in the baseline: %v", err)
	}
	id := baseline.Cases[0].ID
	changed := strings.Replace(config, "type: contains", "type: equals", 1)
	if changed == config {
		t.Fatal("the suite did not change")
	}
	put(t, dir, "suite.yaml", changed)
	server.take()

	out := string(run(t, dir, 2, "run", "suite.yaml", "--compare", "baseline.json",
		"--compare-output", "out/comparison.json", "--compare-markdown", "out/comparison.md"))
	for _, want := range []string{"comparison: incompatible", "assertions_changed (" + id + ")", "driftgate baseline accept", "--force"} {
		if !strings.Contains(out, want) {
			t.Errorf("output does not contain %q:\n%s", want, out)
		}
	}
	if strings.Contains(out, "0x") {
		t.Errorf("output contains a memory address:\n%s", out)
	}
	var report struct {
		Status      string `json:"status"`
		Differences []struct {
			Code   string `json:"code"`
			CaseID string `json:"case_id"`
		} `json:"differences"`
	}
	if err := json.Unmarshal(read(t, dir, "out/comparison.json"), &report); err != nil {
		t.Fatal(err)
	}
	if report.Status != "incompatible" || len(report.Differences) != 1 || report.Differences[0].Code != "assertions_changed" || report.Differences[0].CaseID != id {
		t.Errorf("report = %+v", report)
	}
	if !strings.Contains(string(read(t, dir, "out/comparison.md")), "assertions_changed") {
		t.Error("the Markdown report does not name the difference")
	}

	stdout, err := command(t.Context(), dir, "run", "suite.yaml", "--compare", "baseline.json", "--output", "-").Output()
	if err == nil || len(stdout) != 0 {
		t.Errorf("--output - must keep stdout for JSON, got %q (%v)", stdout, err)
	}
	if got := len(server.take()); got != 0 {
		t.Errorf("requests = %d, want none before the refusal", got)
	}
	if !bytes.Equal(read(t, dir, "baseline.json"), accepted) {
		t.Error("the baseline changed")
	}
}
