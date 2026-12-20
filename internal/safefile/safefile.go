// Package safefile holds the file access rules that keep a suite file from
// reaching outside its own directory.
package safefile

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// ResolveInRoot resolves a path that a suite file named, and refuses to leave
// the root directory.
//
// A suite is a file in the repository, so anyone who can open a pull request
// can name any path in it. A prompt read from outside the suite directory is
// then sent to the provider, which turns a path into a way to exfiltrate a
// file from the runner.
func ResolveInRoot(root, name string) (string, error) {
	if name == "" {
		return "", fmt.Errorf("path is required")
	}
	if filepath.IsAbs(name) || isRootedPath(name) {
		return "", fmt.Errorf("path %q must be relative to the suite directory", name)
	}

	cleanRoot, err := filepath.Abs(root)
	if err != nil {
		return "", fmt.Errorf("resolve suite directory: %w", err)
	}

	target := filepath.Clean(filepath.Join(cleanRoot, name))
	if !isWithin(cleanRoot, target) {
		return "", fmt.Errorf("path %q escapes the suite directory", name)
	}
	return target, nil
}

// isRootedPath reports whether a path starts at a filesystem root.
//
// filepath.IsAbs only reports true for a path with a volume name, so on
// Windows a rooted path such as /etc/passwd would pass the check and be
// joined onto the root instead of being refused.
func isRootedPath(name string) bool {
	if name == "" {
		return false
	}
	if strings.HasPrefix(name, "/") || strings.HasPrefix(name, `\`) {
		return true
	}
	// A Windows volume name such as C: on its own is rooted.
	if len(name) >= 2 && name[1] == ':' {
		return true
	}
	return false
}

// isWithin reports whether target sits inside root.
func isWithin(root, target string) bool {
	rel, err := filepath.Rel(root, target)
	if err != nil {
		return false
	}
	if rel == "." {
		return true
	}
	if rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return false
	}
	return true
}

// ReadInRoot reads a file that a suite file named, refusing to leave the root
// directory and refusing to read a symbolic link that points outside it.
func ReadInRoot(root, name string) ([]byte, error) {
	path, err := ResolveInRoot(root, name)
	if err != nil {
		return nil, err
	}

	// A symbolic link can point outside the suite directory even when the
	// path itself does not.
	resolved, err := filepath.EvalSymlinks(path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, err
		}
		return nil, fmt.Errorf("resolve %q: %w", name, err)
	}
	cleanRoot, err := filepath.EvalSymlinks(cleanRootOrSelf(root))
	if err != nil {
		cleanRoot = cleanRootOrSelf(root)
	}
	if !isWithin(cleanRoot, resolved) {
		return nil, fmt.Errorf("path %q escapes the suite directory", name)
	}

	return os.ReadFile(path)
}

// cleanRootOrSelf returns the absolute form of a directory, falling back to
// the input when it cannot be resolved.
func cleanRootOrSelf(root string) string {
	abs, err := filepath.Abs(root)
	if err != nil {
		return root
	}
	return abs
}
