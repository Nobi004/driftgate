package e2e

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"gopkg.in/yaml.v3"
)

// script runs a release script and returns its output and whether it passed.
func script(t *testing.T, name string, env []string, args ...string) (string, bool) {
	t.Helper()
	shell, err := exec.LookPath("pwsh")
	if err != nil {
		if shell, err = exec.LookPath("powershell"); err != nil {
			t.Skip("PowerShell is not installed")
		}
	}
	path, err := filepath.Abs(filepath.Join("..", "scripts", name))
	if err != nil {
		t.Fatal(err)
	}
	command := exec.Command(shell, append([]string{"-NoProfile", "-ExecutionPolicy", "Bypass", "-File", path}, args...)...)
	command.Env = append(os.Environ(), env...)
	output, err := command.CombinedOutput()
	if _, failed := err.(*exec.ExitError); err != nil && !failed {
		t.Fatal(err)
	}
	return string(output), err == nil
}

func TestReleaseTagNames(t *testing.T) {
	for tag, valid := range map[string]bool{
		"v0.4.0":      true,
		"v0.4.0-rc.2": true,
		"v0.4-rc.2":   false, // The tag that failed on every target.
		"0.4.0":       false,
		"V0.4.0":      false,
		"v0.4.0-rc2":  false,
		"v0.4.0-beta": false,
		"v0.04.0":     false,
		"v9.9.0":      false, // No release notes.
	} {
		t.Run(tag, func(t *testing.T) {
			t.Parallel()
			outputs := filepath.Join(t.TempDir(), "outputs")
			message, passed := script(t, "check-release-tag.ps1", []string{"GITHUB_OUTPUT=" + outputs}, "-Tag", tag)
			if passed != valid {
				t.Fatalf("passed=%v want=%v\n%s", passed, valid, message)
			}
			if !valid {
				return
			}
			written, err := os.ReadFile(outputs)
			if err != nil {
				t.Fatal(err)
			}
			want := "version=" + tag + "\nnotes=docs/releases/v0.4-release-notes.md\n"
			if got := strings.ReplaceAll(string(written), "\r\n", "\n"); got != want {
				t.Errorf("outputs = %q, want %q", got, want)
			}
		})
	}
}

const releaseCommit = "0123456789012345678901234567890123456789"

func fakePackages(t *testing.T, targets ...string) string {
	t.Helper()
	dir := t.TempDir()
	for _, target := range targets {
		archive := "driftgate-v0.4.0-" + target + ".tar.gz"
		put(t, dir, "package-"+target+"/"+archive, target)
		evidence, err := json.Marshal(map[string]string{
			"version": "v0.4.0", "commit": releaseCommit, "native_e2e": "passed",
			"archive": archive, "sha256": fmt.Sprintf("%x", sha256.Sum256([]byte(target))),
		})
		if err != nil {
			t.Fatal(err)
		}
		put(t, dir, "package-"+target+"/evidence-"+target+".json", string(evidence))
	}
	return dir
}

func TestAssembleRelease(t *testing.T) {
	all := []string{"linux-amd64", "linux-arm64", "darwin-amd64", "darwin-arm64", "windows-amd64"}
	assemble := func(t *testing.T, packages, version string) (string, string, bool) {
		out := filepath.Join(t.TempDir(), "release")
		message, passed := script(t, "assemble-release.ps1", nil, "-PackageDir", packages, "-OutputDir", out, "-Version", version, "-Commit", releaseCommit)
		return out, message, passed
	}
	t.Run("complete", func(t *testing.T) {
		t.Parallel()
		out, message, passed := assemble(t, fakePackages(t, all...), "v0.4.0")
		if !passed {
			t.Fatal(message)
		}
		files, err := os.ReadDir(out)
		if err != nil {
			t.Fatal(err)
		}
		if len(files) != 11 {
			t.Errorf("assembled %d files, want 11", len(files))
		}
		if lines := strings.Fields(string(read(t, out, "SHA256SUMS"))); len(lines) != 10 {
			t.Errorf("SHA256SUMS = %q", lines)
		}
	})
	t.Run("missing target", func(t *testing.T) {
		t.Parallel()
		if _, message, passed := assemble(t, fakePackages(t, all[:4]...), "v0.4.0"); passed || !strings.Contains(message, "windows-amd64") {
			t.Errorf("passed=%v, message must name the missing target:\n%s", passed, message)
		}
	})
	t.Run("other version", func(t *testing.T) {
		t.Parallel()
		if _, _, passed := assemble(t, fakePackages(t, all...), "v0.4.1"); passed {
			t.Error("assembled packages of another version")
		}
	})
	// GitHub sometimes has no Apple-chip Mac. A candidate may then include that
	// archive without a native test. A final release may not, and no other
	// target may.
	for _, tc := range []struct {
		name, version, untested string
		want                    bool
	}{
		{"untested arm Mac in a candidate", "v0.4.0-rc.3", "darwin-arm64", true},
		{"untested arm Mac in a release", "v0.4.0", "darwin-arm64", false},
		{"other untested target", "v0.4.0-rc.3", "linux-arm64", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			packages := fakePackages(t, all...)
			for _, target := range all {
				name := "package-" + target + "/evidence-" + target + ".json"
				evidence := strings.Replace(string(read(t, packages, name)), `"version":"v0.4.0"`, `"version":"`+tc.version+`"`, 1)
				if target == tc.untested {
					evidence = strings.Replace(evidence, `"native_e2e":"passed"`, `"native_e2e":"not run"`, 1)
				}
				put(t, packages, name, evidence)
			}
			_, message, passed := assemble(t, packages, tc.version)
			if passed != tc.want || !strings.Contains(message, tc.untested) {
				t.Errorf("passed=%v, want %v, and the message must name %s:\n%s", passed, tc.want, tc.untested, message)
			}
		})
	}
	t.Run("changed archive", func(t *testing.T) {
		t.Parallel()
		packages := fakePackages(t, all...)
		put(t, packages, "package-linux-amd64/driftgate-v0.4.0-linux-amd64.tar.gz", "changed")
		if _, _, passed := assemble(t, packages, "v0.4.0"); passed {
			t.Error("assembled an archive that does not match its checksum")
		}
	})
}

// fakeGitHub records the calls that change releases.
type fakeGitHub struct {
	sync.Mutex
	existing   string
	failUpload bool
	calls      []string
	created    map[string]any
}

func (f *fakeGitHub) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.Lock()
	defer f.Unlock()
	body, _ := io.ReadAll(r.Body)
	if r.Method != http.MethodGet {
		f.calls = append(f.calls, r.Method+" "+r.URL.Path)
	}
	w.Header().Set("Content-Type", "application/json")
	release := fmt.Sprintf(`{"id":7,"html_url":"x","draft":true,"assets":[],"upload_url":"http://%s/upload{?name,label}"}`, r.Host)
	switch {
	case r.Method == http.MethodDelete:
		w.WriteHeader(http.StatusNoContent)
	case r.URL.Path == "/upload" && f.failUpload:
		w.WriteHeader(http.StatusBadGateway)
	case r.URL.Path == "/upload":
		fmt.Fprintf(w, `{"name":%q,"size":%d}`, r.URL.Query().Get("name"), len(body))
	case r.Method == http.MethodGet && r.URL.Path == "/repos/o/r/releases":
		fmt.Fprint(w, f.existing)
	case r.Method == http.MethodPost:
		if err := json.Unmarshal(body, &f.created); err != nil {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		fmt.Fprint(w, release)
	default:
		fmt.Fprint(w, release)
	}
}

func TestCreateDraftRelease(t *testing.T) {
	const other = `{"id":1,"tag_name":"v0.3.0","name":"DriftGate v0.3.0","draft":false}`
	for name, test := range map[string]struct {
		tag        string
		existing   string
		failUpload bool
		passed     bool
		prerelease bool
		calls      string
	}{
		"candidate":     {tag: "v0.4.0-rc.2", existing: "[" + other + "]", passed: true, prerelease: true, calls: "POST /repos/o/r/releases,POST /upload"},
		"final":         {tag: "v0.4.0", existing: "[]", passed: true, calls: "POST /repos/o/r/releases,POST /upload"},
		"same tag":      {tag: "v0.4.0", existing: `[` + other + `,{"id":2,"tag_name":"v0.4.0","name":"x","draft":true}]`},
		"same title":    {tag: "v0.4.0", existing: `[{"id":2,"tag_name":"untagged-1","name":"DriftGate v0.4.0","draft":true}]`},
		"failed upload": {tag: "v0.4.0", existing: "[]", failUpload: true, calls: "POST /repos/o/r/releases,POST /upload,DELETE /repos/o/r/releases/7"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			fake := &fakeGitHub{existing: test.existing, failUpload: test.failUpload}
			server := httptest.NewServer(fake)
			defer server.Close()
			dir := t.TempDir()
			put(t, dir, "notes.md", "notes")
			put(t, dir, "assets/a.txt", "a")
			message, passed := script(t, "create-draft-release.ps1",
				[]string{"GITHUB_API_URL=" + server.URL, "GITHUB_REPOSITORY=o/r"},
				"-Tag", test.tag, "-NotesFile", filepath.Join(dir, "notes.md"), "-AssetDir", filepath.Join(dir, "assets"), "-Token", "test")
			if passed != test.passed {
				t.Fatalf("passed=%v want=%v\n%s", passed, test.passed, message)
			}
			if got := strings.Join(fake.calls, ","); got != test.calls {
				t.Errorf("calls = %s, want %s", got, test.calls)
			}
			if test.passed && (fake.created["draft"] != true || fake.created["prerelease"] != test.prerelease) {
				t.Errorf("created %v", fake.created)
			}
		})
	}
}

// One target can be run again only if its uploads replace the earlier ones.
// Nothing may be built before the tag has been checked.
func TestReleaseWorkflowCanBeRerun(t *testing.T) {
	var workflow struct {
		Jobs map[string]struct {
			Needs       any               `yaml:"needs"`
			Permissions map[string]string `yaml:"permissions"`
			Steps       []struct {
				Uses string         `yaml:"uses"`
				With map[string]any `yaml:"with"`
			} `yaml:"steps"`
		} `yaml:"jobs"`
	}
	if err := yaml.Unmarshal(read(t, "..", ".github/workflows/release-build.yml"), &workflow); err != nil {
		t.Fatal(err)
	}
	if workflow.Jobs["verify"].Needs != "check" {
		t.Errorf("verify needs %v, want check", workflow.Jobs["verify"].Needs)
	}
	uploads := 0
	for name, job := range workflow.Jobs {
		// Only the job that signs may ask for an identity, and it builds nothing.
		if _, signs := job.Permissions["id-token"]; signs != (name == "assemble") {
			t.Errorf("%s: id-token permission = %v", name, signs)
		}
		for _, step := range job.Steps {
			if strings.HasPrefix(step.Uses, "actions/upload-artifact@") {
				uploads++
				if step.With["overwrite"] != true {
					t.Errorf("%s: upload of %v does not overwrite", name, step.With["name"])
				}
			}
		}
	}
	if uploads == 0 {
		t.Error("found no uploads")
	}
}
