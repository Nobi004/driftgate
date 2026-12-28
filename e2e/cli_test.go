package e2e

import (
	"bytes"
	"context"
	"encoding/json"
	"encoding/xml"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

var binary string

func TestMain(m *testing.M) {
	binary = os.Getenv("DRIFTGATE_TEST_BINARY")
	cleanup := func() {}
	if binary == "" {
		dir, err := os.MkdirTemp("", "driftgate-e2e-")
		if err != nil {
			panic(err)
		}
		cleanup = func() { os.RemoveAll(dir) }
		binary = filepath.Join(dir, "driftgate")
		if runtime.GOOS == "windows" {
			binary += ".exe"
		}
		cmd := exec.Command("go", "build", "-buildvcs=false", "-o", binary, "..")
		if out, err := cmd.CombinedOutput(); err != nil {
			fmt.Fprintf(os.Stderr, "%s: %v", out, err)
			cleanup()
			os.Exit(1)
		}
	} else {
		var err error
		binary, err = filepath.Abs(binary)
		if err != nil {
			panic(err)
		}
	}
	code := m.Run()
	cleanup()
	os.Exit(code)
}

func command(ctx context.Context, dir string, args ...string) *exec.Cmd {
	c := exec.CommandContext(ctx, binary, args...)
	c.Dir = dir
	for _, entry := range os.Environ() {
		name, _, _ := strings.Cut(entry, "=")
		upper := strings.ToUpper(name)
		if !strings.HasPrefix(upper, "DRIFTGATE_") && !strings.HasSuffix(upper, "API_KEY") {
			c.Env = append(c.Env, entry)
		}
	}
	return c
}

func run(t *testing.T, dir string, want int, args ...string) []byte {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	out, err := command(ctx, dir, args...).CombinedOutput()
	code := 0
	if err != nil {
		if e, ok := err.(*exec.ExitError); ok {
			code = e.ExitCode()
		} else {
			t.Fatal(err)
		}
	}
	if code != want {
		t.Fatalf("%v exit=%d want=%d\n%s", args, code, want, out)
	}
	return out
}

func put(t *testing.T, dir, name, value string) string {
	t.Helper()
	p := filepath.Join(dir, name)
	if err := os.MkdirAll(filepath.Dir(p), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(value), 0600); err != nil {
		t.Fatal(err)
	}
	return p
}

func read(t *testing.T, dir, name string) []byte {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(dir, name))
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func suite(url string) string {
	return fmt.Sprintf(`version: 1
suite_id: release-smoke
provider: http
timeout: 1s
concurrency: 1
repeat: 1
max_requests: 10
retry: {max_retries: 0}
http:
  url: %q
  body: {prompt: "{{.Prompt}}"}
  response_pointer: /text
tests:
  - id: route
    name: Route
    prompt: route this ticket
    assertions:
      - type: contains
        value: billing
`, url)
}

func TestReleaseWorkflow(t *testing.T) {
	dir := t.TempDir()
	var mode atomic.Int32
	var requests atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		switch mode.Load() {
		case 1:
			fmt.Fprint(w, `{"text":"wrong PRIVATE_RESPONSE_MARKER"}`)
		case 2:
			w.WriteHeader(500)
			fmt.Fprint(w, "PRIVATE_RESPONSE_MARKER")
		case 3:
			fmt.Fprint(w, `{"text":"billing"} trailing`)
		case 4:
			select {
			case <-r.Context().Done():
			case <-time.After(2 * time.Second):
			}
		default:
			fmt.Fprint(w, `{"text":"billing PRIVATE_RESPONSE_MARKER"}`)
		}
	}))
	defer server.Close()
	config := suite(server.URL)
	put(t, dir, "suite.yaml", config)
	run(t, dir, 0, "version")
	run(t, dir, 0, "validate", "suite.yaml")
	run(t, dir, 0, "run", "suite.yaml", "--output", "run.json", "--markdown", "run.md", "--junit", "junit.xml")
	var artifact map[string]any
	if err := json.Unmarshal(read(t, dir, "run.json"), &artifact); err != nil {
		t.Fatal(err)
	}
	summary := artifact["summary"].(map[string]any)
	if summary["passed"] != float64(1) || summary["samples"] != float64(1) || artifact["hash_version"] != float64(3) {
		t.Fatalf("unexpected run summary: %v", summary)
	}
	if !bytes.Contains(read(t, dir, "run.md"), []byte("1 passed")) {
		t.Fatal("Markdown count mismatch")
	}
	var junit struct {
		Tests int `xml:"tests,attr"`
	}
	if err := xml.Unmarshal(read(t, dir, "junit.xml"), &junit); err != nil || junit.Tests != 1 {
		t.Fatalf("JUnit: %+v %v", junit, err)
	}
	for _, name := range []string{"run.json", "run.md", "junit.xml"} {
		if bytes.Contains(read(t, dir, name), []byte("PRIVATE_RESPONSE_MARKER")) {
			t.Fatalf("response leaked in %s", name)
		}
	}
	run(t, dir, 0, "baseline", "accept", "run.json", "--path", "baseline.json")
	before := read(t, dir, "baseline.json")
	nBefore := requests.Load()
	run(t, dir, 2, "run", "suite.yaml", "--compare", "baseline.json", "--output", "baseline.json")
	if requests.Load() != nBefore || !bytes.Equal(before, read(t, dir, "baseline.json")) {
		t.Fatal("output collision touched baseline or endpoint")
	}
	run(t, dir, 2, "compare", "baseline.json", "run.json", "--output", "baseline.json")
	run(t, dir, 2, "baseline", "accept", "run.json", "--path", "baseline.json")
	if !bytes.Equal(before, read(t, dir, "baseline.json")) {
		t.Fatal("baseline changed")
	}
	run(t, dir, 0, "run", "suite.yaml", "--compare", "baseline.json", "--compare-output", "comparison.json")
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	stdout, err := command(ctx, dir, "run", "suite.yaml", "--compare", "baseline.json", "--output", "-").Output()
	if err != nil || !json.Valid(stdout) {
		t.Fatalf("JSON stdout corrupted: %s %v", stdout, err)
	}
	put(t, dir, "suite.yaml", strings.Replace(config, "route this ticket", "route changed ticket", 1))
	out := run(t, dir, 0, "run", "suite.yaml", "--compare", "baseline.json")
	if !bytes.Contains(out, []byte("prompt_changed")) {
		t.Fatalf("missing prompt change: %s", out)
	}
	for _, changed := range []string{
		strings.Replace(config, "type: contains", "type: equals", 1),
		strings.Replace(config, server.URL, server.URL+"/other", 1),
		config + "\npolicy: {min_case_pass_rate: 0.5}\n",
	} {
		put(t, dir, "suite.yaml", changed)
		n := requests.Load()
		run(t, dir, 2, "run", "suite.yaml", "--compare", "baseline.json")
		if requests.Load() != n {
			t.Fatal("incompatible baseline sent requests")
		}
	}
	put(t, dir, "suite.yaml", config)
	mode.Store(1)
	run(t, dir, 1, "run", "suite.yaml", "--output", "failed.json", "--compare", "baseline.json", "--compare-output", "failed-comparison.json")
	if !bytes.Contains(read(t, dir, "failed-comparison.json"), []byte("case_regressed")) {
		t.Fatal("missing regression")
	}
	run(t, dir, 2, "baseline", "accept", "failed.json", "--path", "bad-baseline.json")
	for _, state := range []int32{2, 3, 4} {
		mode.Store(state)
		out := run(t, dir, 3, "run", "suite.yaml", "--output", "error.json")
		if bytes.Contains(out, []byte("PRIVATE_RESPONSE_MARKER")) || bytes.Contains(read(t, dir, "error.json"), []byte("PRIVATE_RESPONSE_MARKER")) {
			t.Fatal("error response leaked")
		}
	}
	mode.Store(0)
	for _, invalid := range []string{strings.Replace(config, "contains", "unknown", 1), config + "\nunknown: true", config + "\npolicy: {min_case_pass_rate: .nan}", "version: ["} {
		put(t, dir, "suite.yaml", invalid)
		n := requests.Load()
		run(t, dir, 2, "run", "suite.yaml")
		if requests.Load() != n {
			t.Fatal("invalid suite sent requests")
		}
	}
	put(t, dir, "suite.yaml", config)
	n := requests.Load()
	run(t, dir, 2, "run", "suite.yaml", "--tag", "missing")
	if requests.Load() != n {
		t.Fatal("empty selection sent requests")
	}
	run(t, dir, 2, "run", "suite.yaml", "--baseline")
	put(t, dir, "invalid.json", string(before)+"{}")
	run(t, dir, 2, "compare", "invalid.json", "run.json")
	put(t, dir, "invalid.json", strings.Replace(string(before), `"schema_version": 1`, `"schema_version": 1, "schema_version": 1`, 1))
	run(t, dir, 2, "compare", "invalid.json", "run.json")
	run(t, dir, 2, "compare", "missing.json", "run.json")
	run(t, dir, 2, "unknown-command")
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	run(t, dir, 0, "demo")
	afterDemo, err := os.ReadDir(dir)
	if err != nil || len(entries) != len(afterDemo) {
		t.Fatal("demo wrote default files")
	}
	run(t, dir, 0, "demo", "--output-dir", "demo")
	exports, err := os.ReadDir(filepath.Join(dir, "demo"))
	if err != nil || len(exports) != 3 {
		t.Fatal("demo must export three files")
	}
	run(t, dir, 2, "demo", "--output-dir", "demo")
	run(t, dir, 2, "baseline", "accept", "demo/demo-candidate.json", "--path", "bad-baseline.json")
	run(t, dir, 2, "compare", "demo/demo-baseline.json", "demo/demo-candidate.json")
	if err := os.Mkdir(filepath.Join(dir, "output-directory"), 0700); err != nil {
		t.Fatal(err)
	}
	run(t, dir, 3, "run", "suite.yaml", "--output", "output-directory")
}

func TestRepeatPolicy(t *testing.T) {
	for _, allowed := range []int{0, 1} {
		t.Run(fmt.Sprint(allowed), func(t *testing.T) {
			dir := t.TempDir()
			var calls atomic.Int32
			var mixed atomic.Bool
			s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				n := calls.Add(1)
				if mixed.Load() && n%2 == 0 {
					fmt.Fprint(w, `{"text":"wrong"}`)
				} else {
					fmt.Fprint(w, `{"text":"billing"}`)
				}
			}))
			defer s.Close()
			config := strings.Replace(suite(s.URL), "repeat: 1", "repeat: 2", 1) + fmt.Sprintf("\npolicy: {min_case_pass_rate: 0.5, max_regressed_cases: %d}\n", allowed)
			put(t, dir, "suite.yaml", config)
			run(t, dir, 0, "run", "suite.yaml", "--output", "run.json")
			run(t, dir, 0, "baseline", "accept", "run.json", "--path", "baseline.json")
			mixed.Store(true)
			run(t, dir, 0, "run", "suite.yaml", "--output", "mixed.json")
			run(t, dir, 1-allowed, "compare", "baseline.json", "mixed.json")
			put(t, dir, "suite.yaml", strings.Replace(config, "min_case_pass_rate: 0.5", "min_case_pass_rate: 1.0", 1))
			run(t, dir, 1, "run", "suite.yaml")
		})
	}
}

func TestInterrupt(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Go os.Interrupt delivery is unsupported on Windows")
	}
	dir := t.TempDir()
	started := make(chan struct{}, 1)
	var requests atomic.Int32
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		select {
		case started <- struct{}{}:
		default:
		}
		select {
		case <-r.Context().Done():
		case <-time.After(12 * time.Second):
		}
	}))
	defer s.Close()
	put(t, dir, "suite.yaml", strings.Replace(strings.Replace(suite(s.URL), "timeout: 1s", "timeout: 10s", 1), "repeat: 1", "repeat: 3", 1))
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	c := command(ctx, dir, "run", "suite.yaml", "--output", "canceled.json")
	if err := c.Start(); err != nil {
		t.Fatal(err)
	}
	select {
	case <-started:
	case <-ctx.Done():
		c.Wait()
		t.Fatal("request did not start")
	}
	if err := c.Process.Signal(os.Interrupt); err != nil {
		c.Process.Kill()
		c.Wait()
		t.Fatal(err)
	}
	err := c.Wait()
	e, ok := err.(*exec.ExitError)
	if !ok || e.ExitCode() != 130 {
		t.Fatalf("interrupt: %v", err)
	}
	if requests.Load() != 1 {
		t.Fatal("requests continued after cancellation")
	}
}

func TestObjectResponseSupportsSchemaAssertion(t *testing.T) {
	dir := t.TempDir()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// The endpoint returns an object, not a bare string. Keys are returned
		// in a different order than the canonical serialisation to prove the
		// assertion is not order-sensitive.
		fmt.Fprint(w, `{"urgent":true,"label":"billing"}`)
	}))
	defer server.Close()

	put(t, dir, "suite.yaml", fmt.Sprintf(`version: 1
suite_id: object-response
provider: http
timeout: 2s
concurrency: 1
repeat: 1
max_requests: 10
retry: {max_retries: 0}
http:
  url: %q
  body: {prompt: "{{.Prompt}}"}
tests:
  - id: extract
    name: Extract label
    prompt: classify this ticket
    assertions:
      - type: json_schema
        schema:
          type: object
          properties:
            label:
              type: string
              enum: [billing, support]
            urgent:
              type: boolean
          required: [label, urgent]
          additionalProperties: false
`, server.URL))

	run(t, dir, 0, "validate", "suite.yaml")
	run(t, dir, 0, "run", "suite.yaml", "--output", "run.json")

	var artifact map[string]any
	if err := json.Unmarshal(read(t, dir, "run.json"), &artifact); err != nil {
		t.Fatalf("parse artifact: %v", err)
	}
	if artifact["verdict"].(map[string]any)["passed"] != true {
		t.Fatalf("expected a passing verdict, got %v", artifact["verdict"])
	}
}

func TestObjectResponseFailingSchemaBlocksTheGate(t *testing.T) {
	dir := t.TempDir()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// The endpoint returns an object missing the required field.
		fmt.Fprint(w, `{"label":"billing"}`)
	}))
	defer server.Close()

	put(t, dir, "suite.yaml", fmt.Sprintf(`version: 1
suite_id: object-response-fail
provider: http
timeout: 2s
concurrency: 1
repeat: 1
max_requests: 10
retry: {max_retries: 0}
http:
  url: %q
  body: {prompt: "{{.Prompt}}"}
tests:
  - id: extract
    name: Extract label
    prompt: classify this ticket
    assertions:
      - type: json_schema
        schema:
          type: object
          properties:
            label:
              type: string
            urgent:
              type: boolean
          required: [label, urgent]
`, server.URL))

	run(t, dir, 0, "validate", "suite.yaml")
	run(t, dir, 1, "run", "suite.yaml", "--output", "run.json")
}
