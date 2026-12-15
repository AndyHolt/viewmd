package preview

import (
	"context"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"
	"testing/fstest"
)

func TestDirectoryLandingAndHiddenBranches(t *testing.T) {
	dir := t.TempDir()
	for name, contents := range map[string]string{
		"readme.MARKDOWN":         "# Welcome\n",
		"notes.md":                "# Notes\n",
		"docs/plan.md":            "# Plan\n",
		".hidden/café and tea.MD": "# Hidden\n",
		"empty/notes.txt":         "not Markdown",
	} {
		writeDoc(t, dir, name, contents)
	}
	h := resolveDirectory(t, dir)
	landing := get(t, h, "/", http.StatusTemporaryRedirect)
	if got := landing.Header().Get("Location"); got != "/doc/readme.MARKDOWN" {
		t.Fatalf("landing redirect to %q", got)
	}
	v := getView(t, h, "/api/view/doc/readme.MARKDOWN")
	if v.SelectedPath != "readme.MARKDOWN" || v.Status != "ready" || !strings.Contains(v.DocumentHTML, "Welcome") || v.Tree == nil || v.Tree.Incomplete != 0 {
		t.Fatalf("unexpected landing view: %+v", v)
	}
	want := []string{".hidden", ".hidden/café and tea.MD", "docs", "docs/plan.md", "notes.md", "readme.MARKDOWN"}
	if got := entryPaths(v.Tree.Entries); !reflect.DeepEqual(got, want) {
		t.Fatalf("tree paths = %q, want %q", got, want)
	}
	const hiddenURL = "/doc/.hidden/caf%C3%A9%20and%20tea.MD"
	if got := v.Tree.Entries[0].Children[0].URL; got != hiddenURL {
		t.Errorf("hidden document link = %q, want %q", got, hiddenURL)
	}
	get(t, h, hiddenURL, http.StatusOK)
	if got := getView(t, h, "/api/view"+hiddenURL); got.SelectedPath != ".hidden/café and tea.MD" || !strings.Contains(got.DocumentHTML, "Hidden") {
		t.Errorf("hidden document URL gave %+v", got)
	}
}

func TestDirectorySelectionAndEmptyTree(t *testing.T) {
	for _, tc := range []struct {
		name, doc, message string
	}{
		{"only nested files", "docs/README.md", "Choose a Markdown document"},
		{"empty tree", "docs/file.txt", "No Markdown documents found"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			writeDoc(t, dir, tc.doc, "# Contents\n")
			h := resolveDirectory(t, dir)
			get(t, h, "/", http.StatusOK)
			v := getView(t, h, "/api/view")
			if v.Tree == nil || v.Tree.Entries == nil || v.Status != "no-selection" || v.SelectedPath != "" || v.DocumentHTML != "" || !strings.Contains(v.Message, tc.message) {
				t.Fatalf("unexpected directory view: %+v", v)
			}
		})
	}
}

func TestDirectorySnapshotChangesOnlyOnRescan(t *testing.T) {
	dir := t.TempDir()
	writeDoc(t, dir, "docs/old.md", "# Old\n")
	h := resolveDirectory(t, dir)
	if err := os.Remove(filepath.Join(dir, "docs", "old.md")); err != nil {
		t.Fatal(err)
	}
	writeDoc(t, dir, "README.md", "# New landing\n")
	writeDoc(t, dir, "docs/new.md", "# New\n")

	get(t, h, "/", http.StatusOK)
	get(t, h, "/doc/docs/new.md", http.StatusOK)
	v := getView(t, h, "/api/view/doc/docs/new.md")
	if v.Status != "ready" || !strings.Contains(v.DocumentHTML, "New") {
		t.Fatalf("could not open new path before rescan: %+v", v)
	}
	if got := entryPaths(v.Tree.Entries); !reflect.DeepEqual(got, []string{"docs", "docs/old.md"}) {
		t.Fatalf("snapshot changed during view load: %q", got)
	}
	v = getView(t, h, "/api/view/doc/docs/old.md")
	if v.Status != "unavailable" || v.SelectedPath != "docs/old.md" {
		t.Fatalf("removed file didn't retain its selection: %+v", v)
	}

	get(t, h, "/api/rescan", http.StatusMethodNotAllowed)
	if status := postRescan(h, "http://elsewhere.example", ""); status != http.StatusForbidden {
		t.Fatalf("foreign origin rescan returned %d", status)
	}
	if status := postRescan(h, "", "cross-site"); status != http.StatusForbidden {
		t.Fatalf("cross-site rescan returned %d", status)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	r := httptest.NewRequestWithContext(ctx, http.MethodPost, "http://"+testHost+"/api/rescan", nil)
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	if w.Code != http.StatusServiceUnavailable {
		t.Fatalf("canceled rescan returned %d", w.Code)
	}
	v = getView(t, h, "/api/view")
	if got := entryPaths(v.Tree.Entries); !reflect.DeepEqual(got, []string{"docs", "docs/old.md"}) {
		t.Fatalf("canceled rescan replaced the snapshot: %q", got)
	}

	if status := postRescan(h, "http://"+testHost, "same-origin"); status != http.StatusNoContent {
		t.Fatalf("same-origin rescan returned %d", status)
	}
	landing := get(t, h, "/", http.StatusTemporaryRedirect)
	if got := landing.Header().Get("Location"); got != "/doc/README.md" {
		t.Errorf("rescan didn't update landing location: %q", got)
	}
	v = getView(t, h, "/api/view")
	if got := entryPaths(v.Tree.Entries); !reflect.DeepEqual(got, []string{"README.md", "docs", "docs/new.md"}) {
		t.Errorf("rescanned snapshot = %q", got)
	}

}

func TestDirectorySymlinksStayInRoot(t *testing.T) {
	dir, outside := t.TempDir(), t.TempDir()
	writeDoc(t, dir, "real/letters.md", "# Letters\n")
	writeDoc(t, dir, "real/other.txt", "# Same renderer via alias\n")
	writeDoc(t, dir, "real/under/last.md", "# Last\n")
	writeDoc(t, outside, "private.md", "# Private\n")
	createSymlink(t, filepath.Join(dir, "real", "letters.md"), filepath.Join(dir, "absolute.md"))
	createSymlink(t, filepath.Join("real", "other.txt"), filepath.Join(dir, "local.md"))
	createSymlink(t, filepath.Join(dir, "real"), filepath.Join(dir, "directory-alias.md"))
	createSymlink(t, filepath.Join(outside, "private.md"), filepath.Join(dir, "outside.md"))
	createSymlink(t, outside, filepath.Join(dir, "elsewhere"))
	createSymlink(t, "loop.md", filepath.Join(dir, "loop.md"))
	if runtime.GOOS != "windows" {
		createSymlink(t, "not-here.md", filepath.Join(dir, "broken.md"))
		createSymlink(t, "real/under", filepath.Join(dir, "inner"))
		createSymlink(t, "inner/../letters.md", filepath.Join(dir, "parent.md"))
	}
	h := resolveDirectory(t, dir)
	tree := getView(t, h, "/api/view").Tree
	want := []string{"absolute.md", "local.md"}
	if runtime.GOOS != "windows" {
		want = append(want, "parent.md")
	}
	want = append(want, "real", "real/letters.md", "real/under", "real/under/last.md")
	if got := entryPaths(tree.Entries); !reflect.DeepEqual(got, want) || tree.Incomplete != 0 {
		t.Fatalf("tree = %q, incomplete = %d; want %q", got, tree.Incomplete, want)
	}
	valid := []string{"absolute.md", "local.md", "directory-alias.md/letters.md"}
	if runtime.GOOS != "windows" {
		valid = append(valid, "parent.md")
	}
	for _, name := range valid {
		if v := getView(t, h, "/api/view"+docURL(name)); v.Status != "ready" || v.SelectedPath != name {
			t.Errorf("in-root alias %q gave %+v", name, v)
		}
	}
	for _, name := range []string{"outside.md", "elsewhere/private.md", "directory-alias.md", "loop.md"} {
		if v := getView(t, h, "/api/view"+docURL(name)); v.Status != "unavailable" || v.DocumentHTML != "" {
			t.Errorf("unavailable document %q gave %+v", name, v)
		}
	}
	for _, route := range []string{"/doc/%2e%2e/private.md", "/doc/elsewhere%2fprivate.md", "/doc/elsewhere%5cprivate.md", "/doc/real/other.txt"} {
		get(t, h, route, http.StatusNotFound)
		get(t, h, "/api/view"+route, http.StatusNotFound)
	}
}

func TestDirectoryUsesPinnedRoot(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("open Windows directory handles prevent renaming the root")
	}
	parent := t.TempDir()
	dir := filepath.Join(parent, "root")
	writeDoc(t, dir, "notes.md", "# Original\n")
	h := resolveDirectory(t, dir)
	if err := os.Rename(dir, filepath.Join(parent, "moved")); err != nil {
		t.Fatal(err)
	}
	other := t.TempDir()
	writeDoc(t, other, "notes.md", "# Outside\n")
	writeDoc(t, other, "elsewhere.md", "# Other\n")
	createSymlink(t, other, dir)
	if status := postRescan(h, "", ""); status != http.StatusNoContent {
		t.Fatalf("rescan returned %d", status)
	}
	v := getView(t, h, "/api/view/doc/notes.md")
	if v.Status != "ready" || !strings.Contains(v.DocumentHTML, "Original") || !reflect.DeepEqual(entryPaths(v.Tree.Entries), []string{"notes.md"}) {
		t.Fatalf("replaced path changed preview scope: %+v", v)
	}
}

func TestScanReportsUnreadableBranch(t *testing.T) {
	filesystem := unreadableDir{MapFS: fstest.MapFS{
		"blocked/hide.md": {},
		"visible.md":      {},
	}}
	snapshot := scanTree(t.Context(), filesystem, nil)
	if got := entryPaths(snapshot.Entries); !reflect.DeepEqual(got, []string{"visible.md"}) || snapshot.Incomplete != 1 {
		t.Fatalf("paths = %q, incomplete = %d", got, snapshot.Incomplete)
	}
}

type unreadableDir struct{ fstest.MapFS }

func (u unreadableDir) ReadDir(dir string) ([]fs.DirEntry, error) {
	if dir == "blocked" {
		return nil, fs.ErrPermission
	}
	return u.MapFS.ReadDir(dir)
}

func resolveDirectory(t *testing.T, path string) http.Handler {
	t.Helper()
	source, err := Resolve(path)
	if err != nil {
		t.Fatal(err)
	}
	return testHandler(t, source)
}

func writeDoc(t *testing.T, dir, name, contents string) string {
	t.Helper()
	name = filepath.Join(dir, name)
	if err := os.MkdirAll(filepath.Dir(name), 0o700); err != nil {
		t.Fatal(err)
	}
	writeFile(t, name, []byte(contents))
	return name
}

func entryPaths(entries []treeEntry) []string {
	var paths []string
	for _, entry := range entries {
		paths = append(paths, entry.Path)
		paths = append(paths, entryPaths(entry.Children)...)
	}
	return paths
}

func postRescan(h http.Handler, origin, fetchSite string) int {
	r := httptest.NewRequest(http.MethodPost, "http://"+testHost+"/api/rescan", nil)
	if origin != "" {
		r.Header.Set("Origin", origin)
	}
	if fetchSite != "" {
		r.Header.Set("Sec-Fetch-Site", fetchSite)
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	return w.Code
}
