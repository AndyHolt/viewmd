package preview

import (
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

const testHost = "127.0.0.1:43210"

func TestViewerAssets(t *testing.T) {
	h := (viewHandler{host: testHost}).routes()
	shell := get(t, h, "/", http.StatusOK)
	if got := shell.Header().Get("Content-Type"); !strings.HasPrefix(got, "text/html") {
		t.Fatalf("shell content type = %q", got)
	}
	for _, asset := range []struct {
		ext, contentType string
	}{
		{"js", "text/javascript"}, {"css", "text/css"},
	} {
		match := regexp.MustCompile(`"(/assets/[^"/]+\.` + asset.ext + `)"`).FindStringSubmatch(shell.Body.String())
		if match == nil {
			t.Fatalf("shell doesn't reference an embedded %s file", asset.ext)
		}
		result := get(t, h, match[1], http.StatusOK)
		if got := result.Header().Get("Content-Type"); !strings.HasPrefix(got, asset.contentType) || result.Body.Len() == 0 {
			t.Errorf("%s: content type = %q, size = %d", match[1], got, result.Body.Len())
		}
	}
}

func TestDiagramPolicy(t *testing.T) {
	h := (viewHandler{host: testHost, options: Options{AllowRemoteImages: true}}).routes()
	main := get(t, h, "/", http.StatusOK).Header().Get("Content-Security-Policy")
	if !strings.Contains(main, "frame-src http://"+testHost+"/diagram") || strings.Contains(main, "unsafe-inline") {
		t.Fatalf("unexpected main CSP: %s", main)
	}
	frame := get(t, h, "/diagram", http.StatusOK)
	_, script, ok := strings.Cut(frame.Body.String(), "<script>")
	script, _, ended := strings.Cut(script, "</script>")
	if !ok || !ended || script == "" {
		t.Fatal("diagram shell has no bundled script")
	}
	sum := sha256.Sum256([]byte(script))
	expected := "sandbox allow-scripts; default-src 'none'; base-uri 'none'; form-action 'none'; " +
		"frame-ancestors 'self'; style-src 'unsafe-inline'; script-src 'sha256-" + base64.StdEncoding.EncodeToString(sum[:]) + "'"
	if got := frame.Header().Get("Content-Security-Policy"); got != expected {
		t.Fatalf("diagram CSP = %q, want %q", got, expected)
	}
	get(t, h, "/assets/mermaid.js", http.StatusNotFound)
}

func TestViewerRoutes(t *testing.T) {
	h := (viewHandler{host: testHost}).routes()
	for _, path := range []string{
		"/index.html", "/favicon.ico", "/doc/notes.md", "/api/view/", "/assets/",
		"/assets/missing.js", "/assets/%2e%2e%2findex.html", "/webdist/index.html",
	} {
		get(t, h, path, http.StatusNotFound)
	}
	r := httptest.NewRequest(http.MethodPost, "http://"+testHost+"/api/view", nil)
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	if w.Code != http.StatusMethodNotAllowed || w.Header().Get("Allow") != "GET, HEAD" {
		t.Fatalf("POST got status %d, Allow %q", w.Code, w.Header().Get("Allow"))
	}
}

func TestBrowserBoundary(t *testing.T) {
	h := (viewHandler{host: testHost}).routes()
	for _, tc := range []struct {
		name, host string
		fetchSite  []string
		want       int
	}{
		{"non-browser", testHost, nil, 200},
		{"address bar", testHost, []string{"none"}, 200},
		{"same origin", testHost, []string{"same-origin"}, 200},
		{"missing port", "127.0.0.1", nil, 403},
		{"other port", "127.0.0.1:43211", nil, 403},
		{"unexpected host", "localhost:43210", nil, 403},
		{"cross site", testHost, []string{"cross-site"}, 403},
		{"same site but different origin", testHost, []string{"same-site"}, 403},
		{"empty metadata", testHost, []string{""}, 403},
		{"conflicting metadata", testHost, []string{"same-origin", "cross-site"}, 403},
	} {
		t.Run(tc.name, func(t *testing.T) {
			path := "/api/view"
			if tc.want == http.StatusForbidden {
				// The checks must apply before ServeMux can redirect.
				path = "/api//view"
			}
			r := httptest.NewRequest(http.MethodGet, "http://"+testHost+path, nil)
			r.Host = tc.host
			for _, site := range tc.fetchSite {
				r.Header.Add("Sec-Fetch-Site", site)
			}
			w := httptest.NewRecorder()
			h.ServeHTTP(w, r)
			if w.Code != tc.want || w.Header().Get("Location") != "" {
				t.Errorf("got status %d and Location %q, want %d with no redirect", w.Code, w.Header().Get("Location"), tc.want)
			}
			for header, want := range map[string]string{
				"Cross-Origin-Resource-Policy": "same-origin",
				"Referrer-Policy":              "no-referrer",
				"Cache-Control":                "no-store",
				"X-Content-Type-Options":       "nosniff",
				"X-DNS-Prefetch-Control":       "off",
				"Access-Control-Allow-Origin":  "",
			} {
				if got := w.Header().Get(header); got != want {
					t.Errorf("%s = %q, want %q", header, got, want)
				}
			}
			csp := w.Header().Get("Content-Security-Policy")
			for _, directive := range []string{"default-src 'none'", "script-src 'self'", "img-src 'self'", "frame-ancestors 'none'"} {
				if !strings.Contains(csp, directive) {
					t.Errorf("CSP missing %q: %s", directive, csp)
				}
			}
			if strings.Contains(csp, "'unsafe-inline'") {
				t.Errorf("CSP permits inline scripts or styles: %s", csp)
			}
		})
	}
}

func TestSingleFileViewRereadsDocument(t *testing.T) {
	const name = "Design café.MARKDOWN"
	dir := t.TempDir()
	path := filepath.Join(dir, name)
	writeFile(t, path, []byte("# Design\n\n<div>Raw HTML</div>\n"))
	writeFile(t, filepath.Join(dir, "sibling.md"), []byte("# Sibling\n"))
	h := testHandler(t, resolveFile(t, path))

	landing := get(t, h, "/", http.StatusTemporaryRedirect)
	const doc = "/doc/Design%20caf%C3%A9.MARKDOWN"
	if got := landing.Header().Get("Location"); got != doc {
		t.Fatalf("file landing location = %q, want %q", got, doc)
	}
	get(t, h, doc, http.StatusOK)
	// Selecting another file is not possible, even if it shares the parent.
	v := getView(t, h, "/api/view"+doc+"?path=sibling.md")
	if v.Status != "ready" || v.SelectedPath != name ||
		!strings.Contains(v.DocumentHTML, `<h1 id="design">Design</h1>`) ||
		!strings.Contains(v.DocumentHTML, "<div>Raw HTML</div>") {
		t.Fatalf("unexpected document view: %+v", v)
	}
	get(t, h, "/doc/sibling.md", http.StatusNotFound)
	get(t, h, "/api/view/doc/sibling.md", http.StatusNotFound)
	get(t, h, "/api/rescan", http.StatusNotFound)

	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	v = getView(t, h, "/api/view"+doc)
	if v.Status != "unavailable" || v.SelectedPath != name || v.DocumentHTML != "" || v.Message == "" || strings.Contains(v.Message, dir) {
		t.Fatalf("unexpected unavailable view: %+v", v)
	}

	writeFile(t, path, []byte("# Updated\n"))
	v = getView(t, h, "/api/view"+doc)
	if v.Status != "ready" || !strings.Contains(v.DocumentHTML, `<h1 id="updated">Updated</h1>`) {
		t.Fatalf("updated document not rendered: %+v", v)
	}
}

func TestSingleFileViewRejectsOutOfRootReplacement(t *testing.T) {
	path := filepath.Join(t.TempDir(), "selected.md")
	writeFile(t, path, nil)
	h := testHandler(t, resolveFile(t, path))
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	outside := filepath.Join(t.TempDir(), "outside.md")
	writeFile(t, outside, []byte("# Outside\n"))
	createSymlink(t, outside, path)
	if got := getView(t, h, "/api/view"); got.Status != "unavailable" || got.DocumentHTML != "" {
		t.Fatalf("opened an out-of-root replacement: %+v", got)
	}
}

func TestExplicitSymlinkPreviewUsesSelectedTarget(t *testing.T) {
	root, targets := t.TempDir(), t.TempDir()
	writeDoc(t, targets, "README.md", "# Target\n")
	fileLink := filepath.Join(root, "Selected.md")
	createSymlink(t, filepath.Join(targets, "README.md"), fileLink)
	createSymlink(t, targets, filepath.Join(root, "selected-directory"))

	file := testHandler(t, resolveFile(t, fileLink))
	if v := getView(t, file, "/api/view/doc/Selected.md"); v.Status != "ready" || v.SelectedPath != "Selected.md" || !strings.Contains(v.DocumentHTML, "Target") {
		t.Fatalf("unexpected alias view: %+v", v)
	}
	get(t, file, "/doc/README.md", http.StatusNotFound)
	dir := resolveDirectory(t, filepath.Join(root, "selected-directory"))
	if v := getView(t, dir, "/api/view"); v.Status != "ready" || v.SelectedPath != "README.md" || !strings.Contains(v.DocumentHTML, "Target") {
		t.Fatalf("unexpected directory alias view: %+v", v)
	}
}

func testHandler(t *testing.T, source Source) http.Handler {
	t.Helper()
	return testHandlerWithOptions(t, source, Options{})
}

func testHandlerWithOptions(t *testing.T, source Source, options Options) http.Handler {
	t.Helper()
	root, err := os.OpenRoot(source.Root())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { root.Close() })
	h, _, err := prepareView(t.Context(), root, source)
	if err != nil {
		t.Fatal(err)
	}
	h.host = testHost
	h.options = options
	h.watches = &documentWatches{follow: h.followDocument}
	t.Cleanup(h.watches.close)
	return h.routes()
}

func get(t *testing.T, h http.Handler, path string, wantStatus int) *httptest.ResponseRecorder {
	t.Helper()
	r := httptest.NewRequest(http.MethodGet, "http://"+testHost+path, nil)
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	if w.Code != wantStatus {
		t.Fatalf("GET %s: status %d, want %d", path, w.Code, wantStatus)
	}
	return w
}

func getView(t *testing.T, h http.Handler, path string) view {
	t.Helper()
	w := get(t, h, path, http.StatusOK)
	if got := w.Header().Get("Content-Type"); !strings.HasPrefix(got, "application/json") {
		t.Fatalf("view content type = %q", got)
	}
	var v view
	if err := json.NewDecoder(w.Body).Decode(&v); err != nil {
		t.Fatal(err)
	}
	return v
}
