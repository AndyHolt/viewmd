package preview

import (
	"crypto/sha256"
	"embed"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"os"
	"strings"

	"github.com/AndyHolt/viewmd/internal/render"
)

//go:embed webdist/index.html webdist/diagram.html webdist/assets/*.css webdist/assets/*.js webdist/.vite/*license.md
var frontend embed.FS

//go:embed webdist/diagram-script.sha256
var diagramScriptHash string

const contentSecurityPolicy = "default-src 'none'; script-src 'self'; style-src 'self'; " +
	"connect-src 'self'; base-uri 'none'; form-action 'none'; frame-ancestors 'none'; img-src 'self'"

type viewHandler struct {
	host    string
	root    *os.Root
	file    FileSource
	tree    *directoryTree
	watches *documentWatches
	options Options
}

func (h viewHandler) routes() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /{$}", h.home)
	mux.HandleFunc("GET "+docPrefix+"{document...}", h.documentShell)
	mux.HandleFunc("GET /api/view", h.landingView)
	mux.HandleFunc("GET /api/view"+docPrefix+"{document...}", h.documentView)
	mux.HandleFunc("GET /api/events"+docPrefix+"{document...}", h.documentEvents)
	mux.HandleFunc("GET /assets/{file}", serveAsset)
	mux.HandleFunc("GET "+diagramPath, serveDiagram)
	mux.HandleFunc("GET "+imagePrefix+"{image...}", h.image)
	if h.tree != nil {
		mux.HandleFunc("POST /api/rescan", h.rescan)
	}
	return h.localRequests(mux)
}

func (h viewHandler) localRequests(next http.Handler) http.Handler {
	policy := contentSecurityPolicy
	if h.options.AllowRemoteImages {
		policy += " https:"
	}
	policy += "; frame-src http://" + h.host + diagramPath
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Security-Policy", policy)
		w.Header().Set("Cross-Origin-Resource-Policy", "same-origin")
		w.Header().Set("Referrer-Policy", "no-referrer")
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("X-DNS-Prefetch-Control", "off")

		if r.Host != h.host || !localFetch(r.Header.Values("Sec-Fetch-Site")) {
			http.Error(w, "preview requests must be local and same-origin", http.StatusForbidden)
			return
		}
		// Check encodings before the mux decodes wildcards or redirects. Let
		// the mux clean ordinary dot segments and repeated slashes.
		if ambiguousPathEncoding(r.URL.EscapedPath()) {
			http.NotFound(w, r)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func (h viewHandler) home(w http.ResponseWriter, r *http.Request) {
	if name := h.landing(); name != "" {
		http.Redirect(w, r, docURL(name), http.StatusTemporaryRedirect)
		return
	}
	serveShell(w, r)
}

func (h viewHandler) documentShell(w http.ResponseWriter, r *http.Request) {
	if _, ok := h.documentLocation(r.PathValue("document")); !ok {
		http.NotFound(w, r)
		return
	}
	serveShell(w, r)
}

func (h viewHandler) landingView(w http.ResponseWriter, _ *http.Request) {
	h.writeView(w, "")
}

func (h viewHandler) documentView(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("document")
	if _, ok := h.documentLocation(name); !ok {
		http.NotFound(w, r)
		return
	}
	h.writeView(w, name)
}

const diagramPath = "/diagram"

func serveDiagram(w http.ResponseWriter, r *http.Request) {
	// Inline styles are needed by Mermaid's SVG. Only the sandboxed page
	// gets them; its only permitted script is the bundled renderer.
	w.Header().Set("Content-Security-Policy", "sandbox allow-scripts; default-src 'none'; "+
		"base-uri 'none'; form-action 'none'; frame-ancestors 'self'; style-src 'unsafe-inline'; "+
		"script-src 'sha256-"+diagramScriptHash+"'")
	serveEmbedded(w, r, "webdist/diagram.html", "text/html; charset=utf-8")
}

func serveAsset(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("file")
	switch {
	case strings.HasSuffix(name, ".css"):
		serveEmbedded(w, r, "webdist/assets/"+name, "text/css; charset=utf-8")
	case strings.HasSuffix(name, ".js"):
		serveEmbedded(w, r, "webdist/assets/"+name, "text/javascript; charset=utf-8")
	default:
		http.NotFound(w, r)
	}
}

func localFetch(values []string) bool {
	return len(values) == 0 || (len(values) == 1 && (values[0] == "same-origin" || values[0] == "none"))
}

func (h viewHandler) localOrigin(r *http.Request) bool {
	origins := r.Header.Values("Origin")
	return len(origins) == 0 || (len(origins) == 1 && origins[0] == "http://"+h.host)
}

func (h viewHandler) rescan(w http.ResponseWriter, r *http.Request) {
	if !h.localOrigin(r) {
		http.Error(w, "rescan requests must be same-origin", http.StatusForbidden)
		return
	}
	if err := h.tree.rescan(r.Context()); err != nil {
		http.Error(w, "rescan interrupted", http.StatusServiceUnavailable)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func serveShell(w http.ResponseWriter, r *http.Request) {
	serveEmbedded(w, r, "webdist/index.html", "text/html; charset=utf-8")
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
	Status       string        `json:"status"`
	SelectedPath string        `json:"selectedPath,omitempty"`
	Revision     string        `json:"revision,omitempty"`
	DocumentHTML string        `json:"documentHTML"`
	Message      string        `json:"message,omitempty"`
	Tree         *treeSnapshot `json:"tree,omitempty"`
}

func (h viewHandler) landing() string {
	if h.tree == nil {
		return h.file.Name()
	}
	return h.tree.snapshot.Load().landing
}

func (h viewHandler) writeView(w http.ResponseWriter, name string) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	_ = json.NewEncoder(w).Encode(h.currentView(name))
}

func (h viewHandler) currentView(name string) view {
	var v view
	if h.tree != nil {
		v.Tree = h.tree.snapshot.Load()
	}
	if name == "" {
		if v.Tree == nil {
			name = h.file.Name()
		} else {
			name = v.Tree.landing
		}
	}
	if name == "" {
		v.Status = "no-selection"
		switch {
		case v.Tree == nil || (len(v.Tree.Entries) == 0 && v.Tree.Incomplete == 0):
			v.Message = "No Markdown documents found."
		case len(v.Tree.Entries) == 0:
			v.Message = "No Markdown documents found in the parts of the directory that could be read."
		default:
			v.Message = "Choose a Markdown document from the sidebar."
		}
		return v
	}

	v.SelectedPath = name
	contents, revision := h.documentContents(name)
	v.Revision = revision
	if revision == unavailableRevision {
		v.Status, v.Message = "unavailable", "Could not read the selected document."
		return v
	}
	// Only renderer output crosses the HTML boundary. Raw Markdown and errors
	// must not be passed through as HTML.
	rendered, err := h.renderDocument(name, contents)
	if err != nil {
		v.Status, v.Message = "unavailable", "Could not render the selected document."
		return v
	}
	v.Status, v.DocumentHTML = "ready", string(rendered.HTML)
	return v
}

const unavailableRevision = "unavailable"

func (h viewHandler) documentContents(name string) ([]byte, string) {
	contents, err := h.readDocument(name)
	if err != nil {
		return nil, unavailableRevision
	}
	sum := sha256.Sum256(contents)
	return contents, hex.EncodeToString(sum[:])
}

// documentLocation validates the URL name and maps it to the selected root.
// It does not require the document to exist: a watch can outlive the file.
func (h viewHandler) documentLocation(name string) (string, bool) {
	local, ok := relativePath(name)
	if !ok || !render.Supports(name) {
		return "", false
	}
	if h.tree != nil {
		return local, true
	}
	if name != h.file.Name() {
		return "", false
	}
	return h.file.filename, true
}

func (h viewHandler) rootAlias() string {
	if h.tree != nil {
		return h.tree.alias
	}
	return ""
}

func (h viewHandler) readDocument(name string) ([]byte, error) {
	local, ok := h.documentLocation(name)
	if !ok {
		return nil, os.ErrInvalid
	}
	if h.tree != nil {
		resolved, err := resolveRegularInRoot(h.root, h.rootAlias(), local)
		if err != nil {
			return nil, err
		}
		local = resolved
	}
	return readMarkdown(h.root, local)
}
