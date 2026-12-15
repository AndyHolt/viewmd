package preview

import (
	"bytes"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestResolveRelativeFile(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir)
	const name = "Design café.MARKDOWN"
	const markdown = "# Design\n"
	writeFile(t, name, []byte(markdown))

	source := resolveFile(t, name)
	if source.Name() != name || source.Root() != resolvedPath(t, dir) {
		t.Fatalf("unexpected file source: %+v", source)
	}
	contents, err := source.ReadMarkdown()
	if err != nil || string(contents) != markdown {
		t.Fatalf("ReadMarkdown = %q, %v", contents, err)
	}
}

func TestResolveDirectory(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir)
	source, err := Resolve(".")
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := source.(DirectorySource); !ok || source.Root() != resolvedPath(t, dir) {
		t.Fatalf("unexpected directory source: %T %+v", source, source)
	}
}

func TestResolveInvalidInput(t *testing.T) {
	dir := t.TempDir()
	unsupported := filepath.Join(dir, "plain.txt")
	writeFile(t, unsupported, nil)
	for _, tc := range []struct {
		path string
		want string
		kind error
	}{
		{"", "provide a Markdown file or directory", nil},
		{filepath.Join(dir, "missing.md"), "missing.md", fs.ErrNotExist},
		{unsupported, "choose a file with one of these extensions", nil},
	} {
		_, err := Resolve(tc.path)
		if err == nil || !strings.Contains(err.Error(), tc.want) || (tc.kind != nil && !errors.Is(err, tc.kind)) {
			t.Errorf("Resolve(%q) error = %v, want %q (kind %v)", tc.path, err, tc.want, tc.kind)
		}
	}
}

func TestResolveExplicitSymlinks(t *testing.T) {
	dir, targetDir := t.TempDir(), t.TempDir()
	target := filepath.Join(targetDir, "actual.md")
	writeFile(t, target, []byte("# Target\n"))
	fileLink := filepath.Join(dir, "Alias.md")
	createSymlink(t, target, fileLink)
	dirLink := filepath.Join(dir, "folder")
	createSymlink(t, targetDir, dirLink)

	fileSource := resolveFile(t, fileLink)
	wantRoot := resolvedPath(t, targetDir)
	if fileSource.Root() != wantRoot || fileSource.Name() != "Alias.md" {
		t.Fatalf("unexpected file source: %+v", fileSource)
	}
	if data, err := fileSource.ReadMarkdown(); string(data) != "# Target\n" || err != nil {
		t.Fatalf("ReadMarkdown = %q, %v", data, err)
	}

	dirSource, err := Resolve(dirLink)
	if _, ok := dirSource.(DirectorySource); err != nil || !ok || dirSource.Root() != wantRoot {
		t.Fatalf("Resolve(%q) = %T %+v, %v", dirLink, dirSource, dirSource, err)
	}

	if err := os.Remove(target); err != nil {
		t.Fatal(err)
	}
	if _, err := Resolve(fileLink); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("resolving a dangling link returned %v", err)
	}
}

func TestResolveParentAfterSymlink(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Unix path traversal semantics")
	}
	cwd, targetDir := t.TempDir(), t.TempDir()
	t.Chdir(cwd)
	subdir := filepath.Join(targetDir, "child")
	if err := os.Mkdir(subdir, 0o700); err != nil {
		t.Fatal(err)
	}
	createSymlink(t, subdir, "alias")
	writeFile(t, filepath.Join(targetDir, "doc.md"), nil)
	source := resolveFile(t, "alias/../doc.md")
	if source.Root() != resolvedPath(t, targetDir) {
		t.Fatalf("resolving through symlink parent = %+v", source)
	}
}

func TestReadRejectsOutOfRootReplacement(t *testing.T) {
	name := filepath.Join(t.TempDir(), "document.md")
	writeFile(t, name, nil)
	source := resolveFile(t, name)
	if err := os.Remove(name); err != nil {
		t.Fatal(err)
	}
	outside := filepath.Join(t.TempDir(), "outside.md")
	writeFile(t, outside, []byte("outside the root"))
	createSymlink(t, outside, name)
	if _, err := source.ReadMarkdown(); err == nil {
		t.Fatal("reading a replacement outside the resolved parent succeeded")
	}
}

func TestReadLargeMarkdownWithoutTruncation(t *testing.T) {
	name := filepath.Join(t.TempDir(), "document.md")
	contents := bytes.Repeat([]byte("x\n"), 3<<20) // 6 MiB
	writeFile(t, name, contents)
	source := resolveFile(t, name)
	got, err := source.ReadMarkdown()
	if err != nil || !bytes.Equal(got, contents) {
		t.Fatalf("ReadMarkdown returned %d bytes, %v; want all %d bytes", len(got), err, len(contents))
	}
}

func resolveFile(t *testing.T, path string) FileSource {
	t.Helper()
	source, err := Resolve(path)
	if err != nil {
		t.Fatal(err)
	}
	file, ok := source.(FileSource)
	if !ok {
		t.Fatalf("Resolve(%q) returned %T, want FileSource", path, source)
	}
	return file
}

func writeFile(t *testing.T, path string, data []byte) {
	t.Helper()
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}
}

func resolvedPath(t *testing.T, path string) string {
	t.Helper()
	resolved, err := filepath.EvalSymlinks(path)
	if err != nil {
		t.Fatal(err)
	}
	return resolved
}

func createSymlink(t *testing.T, target, link string) {
	t.Helper()
	if err := os.Symlink(target, link); err != nil {
		if runtime.GOOS == "windows" {
			t.Skipf("symlinks unavailable: %v", err)
		}
		t.Fatal(err)
	}
}
