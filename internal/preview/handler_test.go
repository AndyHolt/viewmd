package preview

import (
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
	h := viewHandler{host: testHost}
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

func TestViewerRoutes(t *testing.T) {
	h := viewHandler{host: testHost}
	for _, path := range []string{
		"/index.html", "/favicon.ico", "/doc/notes.md", "/api/view/", "/api/%76iew", "/assets/",
		"/assets/missing.js", "/assets/../index.html", "/assets/%2e%2e%2findex.html", "/webdist/index.html",
	} {
		get(t, h, path, http.StatusNotFound)
	}
	r := httptest.NewRequest(http.MethodPost, "http://"+testHost+"/api/view", nil)
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	if w.Code != http.StatusMethodNotAllowed || w.Header().Get("Allow") != http.MethodGet {
		t.Fatalf("POST got status %d, Allow %q", w.Code, w.Header().Get("Allow"))
	}
}

func TestBrowserBoundary(t *testing.T) {
	h := viewHandler{host: testHost}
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
			r := httptest.NewRequest(http.MethodGet, "http://"+testHost+"/api/view", nil)
			r.Host = tc.host
			for _, site := range tc.fetchSite {
				r.Header.Add("Sec-Fetch-Site", site)
			}
			w := httptest.NewRecorder()
			h.ServeHTTP(w, r)
			if w.Code != tc.want {
				t.Errorf("got status %d, want %d", w.Code, tc.want)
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
			for _, directive := range []string{"default-src 'none'", "script-src 'self'", "img-src 'none'", "frame-ancestors 'none'"} {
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
	h := viewHandler{host: testHost, source: resolveFile(t, path)}

	// Selecting another file is not possible, even if it shares the parent.
	v := getView(t, h, "/api/view?path=sibling.md")
	if v.Status != "ready" || v.SelectedPath != name ||
		!strings.Contains(v.DocumentHTML, `<h1 id="design">Design</h1>`) ||
		strings.Contains(v.DocumentHTML, "<div>") {
		t.Fatalf("unexpected document view: %+v", v)
	}
	get(t, h, "/doc/sibling.md", http.StatusNotFound)

	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	v = getView(t, h, "/api/view")
	if v.Status != "unavailable" || v.SelectedPath != name || v.DocumentHTML != "" || v.Message == "" || strings.Contains(v.Message, dir) {
		t.Fatalf("unexpected unavailable view: %+v", v)
	}

	writeFile(t, path, []byte("# Updated\n"))
	v = getView(t, h, "/api/view")
	if v.Status != "ready" || !strings.Contains(v.DocumentHTML, `<h1 id="updated">Updated</h1>`) {
		t.Fatalf("updated document not rendered: %+v", v)
	}
}

func TestSingleFileViewRejectsOutOfRootReplacement(t *testing.T) {
	path := filepath.Join(t.TempDir(), "selected.md")
	writeFile(t, path, nil)
	h := viewHandler{host: testHost, source: resolveFile(t, path)}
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

func TestDirectoryViewPlaceholder(t *testing.T) {
	source, err := Resolve(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	v := getView(t, viewHandler{host: testHost, source: source}, "/api/view")
	if v.Status != "no-selection" || v.Message == "" || v.SelectedPath != "" || v.DocumentHTML != "" {
		t.Fatalf("unexpected directory view: %+v", v)
	}
}

func get(t *testing.T, h viewHandler, path string, wantStatus int) *httptest.ResponseRecorder {
	t.Helper()
	r := httptest.NewRequest(http.MethodGet, "http://"+testHost+path, nil)
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	if w.Code != wantStatus {
		t.Fatalf("GET %s: status %d, want %d", path, w.Code, wantStatus)
	}
	return w
}

func getView(t *testing.T, h viewHandler, path string) view {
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
