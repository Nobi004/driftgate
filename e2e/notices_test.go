package e2e

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

// The program contains other projects' code, and their licenses require the
// notices to be passed on with it.
func TestThirdPartyNoticesAreCurrent(t *testing.T) {
	command := exec.Command("go", "run", "./scripts/notices", "-check")
	command.Dir = ".."
	if output, err := command.CombinedOutput(); err != nil {
		t.Fatalf("%v\n%s", err, output)
	}
}

// Packaging sets DRIFTGATE_TEST_BINARY to the program in the extracted archive.
func TestArchiveContainsLicenses(t *testing.T) {
	program := os.Getenv("DRIFTGATE_TEST_BINARY")
	if program == "" {
		t.Skip("not testing a packaged program")
	}
	for _, name := range []string{"LICENSE", "THIRD_PARTY_NOTICES.txt"} {
		packaged := read(t, filepath.Dir(program), name)
		if string(packaged) != string(read(t, "..", name)) {
			t.Errorf("the archive has a different %s", name)
		}
	}
}
