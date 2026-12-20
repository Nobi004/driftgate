package safefile

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestResolveInRootRefusesEscapes(t *testing.T) {
	root := t.TempDir()

	cases := []string{
		"../outside.txt",
		"../../../../../../etc/hostname",
		"sub/../../outside.txt",
		"/etc/hostname",
		"/etc/passwd",
	}
	for _, name := range cases {
		if _, err := ResolveInRoot(root, name); err == nil {
			t.Errorf("ResolveInRoot(%q) was allowed to escape the root", name)
		}
	}
}

func TestResolveInRootAllowsInsidePaths(t *testing.T) {
	root := t.TempDir()

	for _, name := range []string{"prompt.txt", "sub/prompt.txt", "./prompt.txt", "sub/../prompt.txt"} {
		path, err := ResolveInRoot(root, name)
		if err != nil {
			t.Errorf("ResolveInRoot(%q) was rejected: %v", name, err)
			continue
		}
		if !strings.HasPrefix(path, root) {
			t.Errorf("ResolveInRoot(%q) = %q, want a path under %q", name, path, root)
		}
	}
}

func TestReadInRootRefusesEscapes(t *testing.T) {
	root := t.TempDir()
	outside := filepath.Join(filepath.Dir(root), "outside-secret.txt")
	if err := os.WriteFile(outside, []byte("secret"), 0600); err != nil {
		t.Fatalf("write outside file: %v", err)
	}
	defer os.Remove(outside)

	if _, err := ReadInRoot(root, "../outside-secret.txt"); err == nil {
		t.Error("ReadInRoot was allowed to read a file outside the root")
	}
}

func TestReadInRootRefusesSymlinkEscape(t *testing.T) {
	root := t.TempDir()
	outside := filepath.Join(filepath.Dir(root), "outside-secret.txt")
	if err := os.WriteFile(outside, []byte("secret"), 0600); err != nil {
		t.Fatalf("write outside file: %v", err)
	}
	defer os.Remove(outside)

	link := filepath.Join(root, "link.txt")
	if err := os.Symlink(outside, link); err != nil {
		t.Skipf("symlinks are not available: %v", err)
	}

	if _, err := ReadInRoot(root, "link.txt"); err == nil {
		t.Error("ReadInRoot followed a symbolic link out of the root")
	}
}

func TestReadInRootReadsInsideFile(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "prompt.txt"), []byte("hello"), 0600); err != nil {
		t.Fatalf("write file: %v", err)
	}

	data, err := ReadInRoot(root, "prompt.txt")
	if err != nil {
		t.Fatalf("ReadInRoot: %v", err)
	}
	if string(data) != "hello" {
		t.Errorf("content = %q, want %q", data, "hello")
	}
}
