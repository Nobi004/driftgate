// Package atomicfile writes a file in one step, so a reader never sees a
// half-written file.
package atomicfile

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
)

// Write writes the bytes produced by write to path.
//
// The content is written to a temporary file in the same directory and then
// renamed over the target. A reader either sees the previous content or the
// new content, never a truncated file.
func Write(path string, write func(w io.Writer) error) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0755); err != nil && dir != "." {
		return fmt.Errorf("create output directory: %w", err)
	}

	file, err := os.CreateTemp(dir, ".driftgate-*")
	if err != nil {
		return fmt.Errorf("create output: %w", err)
	}
	tempPath := file.Name()
	defer os.Remove(tempPath)

	if err := write(file); err != nil {
		file.Close()
		return err
	}
	if err := file.Sync(); err != nil {
		file.Close()
		return fmt.Errorf("flush output: %w", err)
	}
	if err := file.Close(); err != nil {
		return fmt.Errorf("close output: %w", err)
	}
	if err := os.Rename(tempPath, path); err != nil {
		return fmt.Errorf("replace output: %w", err)
	}
	return nil
}
