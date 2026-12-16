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

func TestDirectorySkipsNonRegularDocuments(t *testing.T) {
	dir := t.TempDir()
	if err := syscall.Mkfifo(filepath.Join(dir, "pipe.md"), 0o600); err != nil {
		t.Fatal(err)
	}
	createSymlink(t, "pipe.md", filepath.Join(dir, "alias.md"))
	createSymlink(t, "pipe.md", filepath.Join(dir, "pipe.png"))
	h := resolveDirectory(t, dir)
	get(t, h, "/image/pipe.png", 404)
	if v := getView(t, h, "/api/view"); len(v.Tree.Entries) != 0 || v.Tree.Incomplete != 0 {
		t.Fatalf("non-regular file in tree: %+v", v.Tree)
	}
	for _, name := range []string{"pipe.md", "alias.md"} {
		if v := getView(t, h, "/api/view/doc/"+name); v.Status != "unavailable" {
			t.Errorf("non-regular path %q returned %+v", name, v)
		}
	}
}
