//go:build darwin || linux

package preview

import (
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
)

func TestRejectNonRegularFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "pipe.md")
	writeFile(t, path, nil)
	source := resolveFile(t, path)
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if err := syscall.Mkfifo(path, 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := Resolve(path); err == nil || !strings.Contains(err.Error(), "not a regular file") {
		t.Errorf("resolving a FIFO returned %v", err)
	}
	if _, err := source.ReadMarkdown(); err == nil || !strings.Contains(err.Error(), "not a regular file") {
		t.Errorf("reading a FIFO returned %v", err)
	}
}
