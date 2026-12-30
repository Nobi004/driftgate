package e2e

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"
)

// currentDocs are the pages a user follows today. Release records and old
// plans describe the version they were written for, so they are not checked.
var currentDocs = []string{
	"README.md",
	"ABOUT.md",
	"docs/CI_QUICKSTART.md",
	"docs/TRY_IT.md",
	"docs/MIGRATION_V0.2.md",
	"docs/MIGRATION_V0.4.md",
}

type fence struct {
	language string
	text     string
}

var fencePattern = regexp.MustCompile("(?ms)^```([a-z]*)\r?\n(.*?)^```")

func fences(t *testing.T, doc string) []fence {
	t.Helper()
	var found []fence
	for _, match := range fencePattern.FindAllStringSubmatch(string(read(t, "..", doc)), -1) {
		found = append(found, fence{match[1], strings.ReplaceAll(match[2], "\r\n", "\n")})
	}
	if len(found) == 0 {
		t.Fatalf("%s has no code blocks", doc)
	}
	return found
}

func TestExampleSuitesValidate(t *testing.T) {
	dir := t.TempDir()
	count := 0
	for _, pattern := range []string{"../docs/examples/*.yaml", "../demo/*.yaml", "../.driftgate/suite.yaml"} {
		paths, err := filepath.Glob(pattern)
		if err != nil || len(paths) == 0 {
			t.Fatalf("no suites match %s: %v", pattern, err)
		}
		for _, path := range paths {
			absolute, err := filepath.Abs(path)
			if err != nil {
				t.Fatal(err)
			}
			run(t, dir, 0, "validate", absolute)
			count++
		}
	}
	t.Logf("%d suites are valid", count)
}

func TestSuitesInDocsValidate(t *testing.T) {
	dir := t.TempDir()
	count := 0
	for _, doc := range currentDocs {
		for _, block := range fences(t, doc) {
			// Other YAML blocks are workflows or fragments of a suite.
			if block.language != "yaml" || !strings.HasPrefix(block.text, "version: 1\n") {
				continue
			}
			put(t, dir, "suite.yaml", block.text)
			run(t, dir, 0, "validate", "suite.yaml")
			count++
		}
	}
	if count < 2 {
		t.Errorf("checked %d suites; the README and the v0.2 guide each have one", count)
	}
}

// Cobra parses the flags before it handles --help, so adding --help rejects an
// unknown command or flag without running anything.
func TestCommandsInDocsParse(t *testing.T) {
	dir := t.TempDir()
	count := 0
	for _, doc := range currentDocs {
		for _, block := range fences(t, doc) {
			if block.language != "bash" && block.language != "yaml" {
				continue
			}
			for _, args := range documentedCommands(block.text) {
				run(t, dir, 0, append(args, "--help")...)
				if args[0] == "init" && !strings.Contains(strings.Join(args, " "), "--provider") {
					t.Errorf("%s: init needs --provider", doc)
				}
				count++
			}
		}
	}
	if count < 20 {
		t.Errorf("found only %d commands; the search is broken", count)
	}
}

var commandPattern = regexp.MustCompile(`^(?:- )?(?:run: )?driftgate ([a-z].*)$`)

func documentedCommands(text string) [][]string {
	var commands [][]string
	lines := strings.Split(text, "\n")
	for i := 0; i < len(lines); i++ {
		match := commandPattern.FindStringSubmatch(strings.TrimSpace(lines[i]))
		if match == nil {
			continue
		}
		args := strings.Fields(match[1])
		// A folded YAML command continues on lines that start with a flag.
		for i+1 < len(lines) && strings.HasPrefix(strings.TrimSpace(lines[i+1]), "--") {
			i++
			args = append(args, strings.Fields(lines[i])...)
		}
		commands = append(commands, args)
	}
	return commands
}

// A CI example must name one exact release, and the action must be a release
// that contains action.yml. v0.2.0 does not.
func TestWorkflowsInDocsPinARelease(t *testing.T) {
	const release = `v\d+\.\d+\.\d+(-[0-9A-Za-z.]+)?`
	pinned := regexp.MustCompile(`(?:Nobi004/driftgate@|nobi004/driftgate@|DRIFTGATE_VERSION: |^\s+version: )(\S+)`)
	exact := regexp.MustCompile(`^` + release + `$`)
	count := 0
	for _, doc := range currentDocs {
		for _, block := range fences(t, doc) {
			if block.language != "yaml" || !strings.Contains(block.text, "steps:") {
				continue
			}
			for _, line := range strings.Split(block.text, "\n") {
				match := pinned.FindStringSubmatch(line)
				if match == nil {
					continue
				}
				count++
				if !exact.MatchString(match[1]) || strings.HasPrefix(match[1], "v0.2.") {
					t.Errorf("%s: %q does not pin a release that has the action", doc, strings.TrimSpace(line))
				}
			}
		}
	}
	if count == 0 {
		t.Error("no pinned release found; the search is broken")
	}
}

// Links to files in this repository must not be broken.
func TestLinksInDocsExist(t *testing.T) {
	link := regexp.MustCompile(`\]\(([^)#\s]+)(?:#[^)]*)?\)`)
	comment := regexp.MustCompile(`(?s)<!--.*?-->`)
	for _, doc := range append([]string{"SECURITY.md", "CHANGELOG.md", "docs/RELEASE_CHECKLIST.md", "docs/RELEASING.md", "docs/releases/v0.4-release-notes.md"}, currentDocs...) {
		text := comment.ReplaceAllString(string(read(t, "..", doc)), "")
		for _, match := range link.FindAllStringSubmatch(text, -1) {
			if strings.Contains(match[1], "://") {
				continue
			}
			if _, err := os.Stat(filepath.Join("..", filepath.Dir(doc), match[1])); err != nil {
				t.Errorf("%s: broken link %s", doc, match[1])
			}
		}
	}
}

// The action must start its scripts through bash. They are not marked
// executable in git, so running one directly fails on Linux and macOS. The
// quotes keep a path with a space in one piece.
func TestActionStartsScriptsThroughBash(t *testing.T) {
	var action struct {
		Runs struct {
			Steps []struct {
				Run string `yaml:"run"`
			} `yaml:"steps"`
		} `yaml:"runs"`
	}
	if err := yaml.Unmarshal(read(t, "..", "action.yml"), &action); err != nil {
		t.Fatal(err)
	}
	started := map[string]bool{}
	for _, step := range action.Runs.Steps {
		if strings.Contains(step.Run, "github.action_path") {
			started[step.Run] = true
		}
	}
	for _, script := range []string{"install.sh", "run.sh"} {
		want := `bash "${{ github.action_path }}/action/` + script + `"`
		if !started[want] {
			t.Errorf("action.yml does not run %s; it has %v", want, started)
		}
	}
}
