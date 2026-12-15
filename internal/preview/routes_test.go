package preview

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestDocumentURLRoundTrip(t *testing.T) {
	dir := t.TempDir()
	names := []string{"README.MD", ".hidden/Design café.MARKDOWN", "a #/100% and %2F.md"}
	for _, name := range names {
		writeDoc(t, dir, name, "# Document\n")
	}
	h := resolveDirectory(t, dir)
	for _, name := range names {
		get(t, h, docURL(name), http.StatusOK)
		if got := getView(t, h, "/api/view"+docURL(name)); got.Status != "ready" || got.SelectedPath != name {
			t.Errorf("document URL %q returned %+v, want %q", docURL(name), got, name)
		}
	}
}

func TestCanonicalDocumentRedirects(t *testing.T) {
	dir := t.TempDir()
	writeDoc(t, dir, "notes.md", "# Notes\n")
	h := resolveDirectory(t, dir)
	for _, prefix := range []string{"", "/api/view"} {
		for _, path := range []string{"/doc/sub/../notes.md", "/doc/./notes.md", "/doc//notes.md"} {
			r := httptest.NewRequest(http.MethodGet, "http://"+testHost+prefix+path+"?test=1", nil)
			w := httptest.NewRecorder()
			h.ServeHTTP(w, r)
			if want := prefix + "/doc/notes.md?test=1"; w.Code/100 != 3 || w.Header().Get("Location") != want {
				t.Errorf("%s: got %d and Location %q, want redirect to %q", r.URL, w.Code, w.Header().Get("Location"), want)
			}
			if w.Header().Get("Cache-Control") != "no-store" {
				t.Errorf("%s: missing no-store on redirect", r.URL)
			}
		}
	}
}

func TestRejectInvalidDocumentPaths(t *testing.T) {
	h := resolveDirectory(t, t.TempDir())
	for _, route := range []string{
		"/doc/", "/doc/file.md/", "/doc/%2E/file.md", "/doc/%2e%2E/file.md", "/doc/a%2fb.md",
		"/doc/%2Fetc/file.md", "/doc/a%5Cb.md", `/doc/a\b.md`, "/doc/a%00.md", "/doc/%FF.md",
		"/doc/C:/file.md", "/doc/C%3Afile.md", "/doc/%5C%5Cserver/file.md", "/doc/file.txt", "/docs/file.md",
		"/doc//%2e%2e/file.md", "/doc/a%2fb/../file.md",
	} {
		for _, prefix := range []string{"", "/api/view"} {
			get(t, h, prefix+route, http.StatusNotFound)
		}
	}
}
