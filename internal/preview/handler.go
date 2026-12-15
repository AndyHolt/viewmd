package preview

import (
	"embed"
	"encoding/json"
	"net/http"
	"strings"

	"github.com/AndyHolt/viewmd/internal/render"
)

//go:embed webdist/index.html webdist/assets/*.css webdist/assets/*.js
var frontend embed.FS

const contentSecurityPolicy = "default-src 'none'; script-src 'self'; style-src 'self'; " +
	"connect-src 'self'; img-src 'none'; base-uri 'none'; form-action 'none'; frame-ancestors 'none'"

type viewHandler struct {
	host   string
	source Source
}

func (h viewHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Security-Policy", contentSecurityPolicy)
	w.Header().Set("Cross-Origin-Resource-Policy", "same-origin")
	w.Header().Set("Referrer-Policy", "no-referrer")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("X-DNS-Prefetch-Control", "off")

	if r.Host != h.host || !localFetch(r.Header.Values("Sec-Fetch-Site")) {
		http.Error(w, "preview requests must be local and same-origin", http.StatusForbidden)
		return
	}
	if r.Method != http.MethodGet {
		w.Header().Set("Allow", http.MethodGet)
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}

	path := r.URL.EscapedPath()
	switch path {
	case "/":
		serveEmbedded(w, r, "webdist/index.html", "text/html; charset=utf-8")
	case "/api/view":
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		_ = json.NewEncoder(w).Encode(currentView(h.source))
	default:
		name, ok := strings.CutPrefix(path, "/assets/")
		if ok && !strings.ContainsAny(name, "/%\\") {
			switch {
			case strings.HasSuffix(name, ".css"):
				serveEmbedded(w, r, "webdist/assets/"+name, "text/css; charset=utf-8")
				return
			case strings.HasSuffix(name, ".js"):
				serveEmbedded(w, r, "webdist/assets/"+name, "text/javascript; charset=utf-8")
				return
			}
		}
		http.NotFound(w, r)
	}
}

func localFetch(values []string) bool {
	return len(values) == 0 || (len(values) == 1 && (values[0] == "same-origin" || values[0] == "none"))
}

func serveEmbedded(w http.ResponseWriter, r *http.Request, path, contentType string) {
	contents, err := frontend.ReadFile(path)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", contentType)
	_, _ = w.Write(contents)
}

type view struct {
	Status       string `json:"status"`
	SelectedPath string `json:"selectedPath,omitempty"`
	DocumentHTML string `json:"documentHTML"`
	Message      string `json:"message,omitempty"`
}

func currentView(source Source) view {
	file, ok := source.(FileSource)
	if !ok {
		return view{
			Status:  "no-selection",
			Message: "Directory browsing is not available yet. Start viewmd with a Markdown file to preview it.",
		}
	}
	contents, err := file.ReadMarkdown()
	if err != nil {
		return view{Status: "unavailable", SelectedPath: file.Name(), Message: "Could not read the selected document."}
	}
	// Only renderer output crosses the HTML boundary. Raw Markdown and errors
	// must not be passed through as HTML.
	html, err := render.HTML(file.Name(), contents)
	if err != nil {
		return view{Status: "unavailable", SelectedPath: file.Name(), Message: "Could not render the selected document."}
	}
	return view{Status: "ready", SelectedPath: file.Name(), DocumentHTML: string(html)}
}
