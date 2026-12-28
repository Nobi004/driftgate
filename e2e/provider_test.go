package e2e

import (
	"bytes"
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os/exec"
	"regexp"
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
