package e2e

import (
	"encoding/json"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"
)

type actionStep struct {
	Name string            `yaml:"name"`
	Uses string            `yaml:"uses"`
	Env  map[string]string `yaml:"env"`
	With map[string]string `yaml:"with"`
}

func actionStepNamed(t *testing.T, name string) actionStep {
	t.Helper()
	var action struct {
		Runs struct {
			Steps []actionStep `yaml:"steps"`
		} `yaml:"runs"`
	}
	if err := yaml.Unmarshal(read(t, "..", "action.yml"), &action); err != nil {
		t.Fatal(err)
	}
	for _, step := range action.Runs.Steps {
		if step.Name == name {
			return step
		}
	}
	t.Fatalf("action.yml has no step %q", name)
	return actionStep{}
}

// Every action is pinned to a full commit, with its version in a comment, and
// all files use the same pin. The versions listed are the first on Node 24.
func TestActionsArePinned(t *testing.T) {
	node24 := map[string]int{
		"actions/checkout": 5, "actions/setup-go": 6, "actions/github-script": 8,
		"actions/upload-artifact": 6, "actions/download-artifact": 7,
		"actions/attest": 4,
	}
	uses := regexp.MustCompile(`(?m)^\s*(?:- )?uses: (\S+)(.*)$`)
	pin := regexp.MustCompile(`^([\w-]+/[\w-]+)@[0-9a-f]{40} # v(\d+)\.\d+\.\d+$`)
	paths, err := filepath.Glob("../.github/workflows/*.yml")
	if err != nil {
		t.Fatal(err)
	}
	pins := map[string]string{}
	for _, path := range append(paths, "../action.yml") {
		for _, match := range uses.FindAllStringSubmatch(string(read(t, filepath.Dir(path), filepath.Base(path))), -1) {
			used := strings.TrimSpace(match[1] + match[2])
			if used == "./" {
				continue
			}
			parts := pin.FindStringSubmatch(used)
			if parts == nil {
				t.Errorf("%s: %q is not pinned to a commit and version", path, used)
				continue
			}
			first, known := node24[parts[1]]
			if major, _ := strconv.Atoi(parts[2]); !known || major < first {
				t.Errorf("%s: %q does not run on Node 24, or is not listed in this test", path, used)
			}
			if earlier, found := pins[parts[1]]; found && earlier != used {
				t.Errorf("%s: %q differs from %q", path, used, earlier)
			}
			pins[parts[1]] = used
		}
	}
	if len(pins) != len(node24) {
		t.Errorf("found pins %v", pins)
	}
}

// Two gates in one run need their own upload. A rerun replaces its own upload,
// but a first run must fail on a name that is already taken.
func TestActionUploadName(t *testing.T) {
	with := actionStepNamed(t, "Upload reports").With
	if with["name"] != "${{ inputs.artifact-name }}" {
		t.Errorf("upload name = %q", with["name"])
	}
	if with["overwrite"] != "${{ github.run_attempt > 1 }}" {
		t.Errorf("overwrite = %q", with["overwrite"])
	}
}

// Runs the comment script of action.yml twice for each of two gates.
func TestActionCommentsOncePerGate(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("Node.js is not installed")
	}
	step := actionStepNamed(t, "Comment on pull request")
	if step.Env["DRIFTGATE_ARTIFACT_NAME"] != "${{ inputs.artifact-name }}" {
		t.Errorf("the comment step does not receive the artifact name: %v", step.Env)
	}
	dir := t.TempDir()
	put(t, dir, "artifacts/run.json", `{"verdict":{"passed":true},"summary":{"passed":2}}`)
	put(t, dir, "script.js", step.With["script"])
	put(t, dir, "main.js", `
const fs = require('fs');
const comments = [{ id: 1, body: 'a person wrote this' }];
const github = { rest: { issues: {
  listComments: async ({ page }) => ({ data: page === 1 ? comments : [] }),
  createComment: async ({ body }) => { comments.push({ id: comments.length + 1, body }); },
  updateComment: async ({ comment_id, body }) => { comments.find((c) => c.id === comment_id).body = body + 'updated'; },
} } };
const context = { repo: { owner: 'o', repo: 'r' }, issue: { number: 1 } };
const AsyncFunction = Object.getPrototypeOf(async () => {}).constructor;
const script = new AsyncFunction('github', 'context', 'require', fs.readFileSync('script.js', 'utf8'));
(async () => {
  for (const name of ['driftgate-reports', 'reports-a', 'driftgate-reports', 'reports-a']) {
    process.env.DRIFTGATE_ARTIFACT_NAME = name;
    await script(github, context, require);
  }
  console.log(JSON.stringify(comments.map((c) => c.body)));
})();
`)
	command := exec.Command(node, "main.js")
	command.Dir = dir
	output, err := command.CombinedOutput()
	if err != nil {
		t.Fatalf("%v\n%s", err, output)
	}
	var bodies []string
	if err := json.Unmarshal(output, &bodies); err != nil {
		t.Fatalf("%v\n%s", err, output)
	}
	if len(bodies) != 3 {
		t.Fatalf("%d comments, want the person's and one per gate: %q", len(bodies), bodies)
	}
	if bodies[0] != "a person wrote this" {
		t.Errorf("changed another comment: %q", bodies[0])
	}
	for i, title := range []string{"## DriftGate\n", "## DriftGate: reports-a\n"} {
		body := bodies[i+1]
		if !strings.Contains(body, title) || !strings.Contains(body, "Run verdict: **pass**") || !strings.HasSuffix(body, "updated") {
			t.Errorf("comment %d = %q", i+1, body)
		}
	}
}

// TestActionCommentExplainsAnIncompatibleBaseline checks that the comment names
// the changed test and says what to do, and that other verdicts do not say it.
func TestActionCommentExplainsAnIncompatibleBaseline(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("Node.js is not installed")
	}
	dir := t.TempDir()
	put(t, dir, "script.js", actionStepNamed(t, "Comment on pull request").With["script"])
	put(t, dir, "main.js", `
const fs = require('fs');
let written = '';
const github = { rest: { issues: {
  listComments: async () => ({ data: [] }),
  createComment: async ({ body }) => { written = body; },
} } };
const context = { repo: { owner: 'o', repo: 'r' }, issue: { number: 1 } };
const AsyncFunction = Object.getPrototypeOf(async () => {}).constructor;
new AsyncFunction('github', 'context', 'require', fs.readFileSync('script.js', 'utf8'))(github, context, require)
  .then(() => console.log(written));
`)
	const hint = "accept a new baseline"
	for status, want := range map[string]bool{"incompatible": true, "fail": false, "pass": false} {
		put(t, dir, "artifacts/comparison.json", `{"status":"`+status+`","differences":[{"code":"assertions_changed","case_id":"refund","message":"changed"}]}`)
		command := exec.Command(node, "main.js")
		command.Dir = dir
		output, err := command.CombinedOutput()
		if err != nil {
			t.Fatalf("%v\n%s", err, output)
		}
		body := string(output)
		if !strings.Contains(body, "Comparison: **"+status+"**") || !strings.Contains(body, "| refund |") {
			t.Errorf("%s: the comment does not name the difference:\n%s", status, body)
		}
		if strings.Contains(body, hint) != want {
			t.Errorf("%s: advice shown = %v, want %v:\n%s", status, !want, want, body)
		}
	}
}
