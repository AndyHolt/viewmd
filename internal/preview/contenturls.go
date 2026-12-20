package preview

import (
	"net/url"
	"path"
	"strings"

	"github.com/AndyHolt/viewmd/internal/render"
)

func (h viewHandler) renderDocument(name string, source []byte) (render.Document, error) {
	return render.HTML(name, source, func(kind render.URLKind, raw string) string {
		return h.contentURL(name, kind, raw)
	})
}

func (h viewHandler) contentURL(document string, kind render.URLKind, raw string) string {
	if raw == "" || raw != strings.TrimSpace(raw) || strings.ContainsAny(raw, "\\\t\r\n\x00") {
		return ""
	}
	u, err := url.Parse(raw)
	if err != nil || u.Opaque != "" || u.User != nil {
		return ""
	}
	if u.Scheme != "" {
		if u.Hostname() != "" && (u.Scheme == "https" || (kind == render.LinkURL && u.Scheme == "http")) &&
			(kind == render.LinkURL || h.options.AllowRemoteImages) {
			return u.String()
		}
		return ""
	}
	if u.Host != "" || strings.HasPrefix(raw, "/") || u.RawQuery != "" || u.ForceQuery {
		return ""
	}
	fragment := (&url.URL{Fragment: u.Fragment}).String()
	if u.Path == "" && kind == render.LinkURL {
		return fragment
	}
	if ambiguousPathEncoding(u.EscapedPath()) {
		return ""
	}
	if u.Path == "" || strings.HasSuffix(u.Path, "/") || strings.Contains(u.Path, "//") {
		return ""
	}
	// URLs collapse dot segments before following symlinks. Joining relative
	// paths preserves any leading "..", which the local path checks reject.
	name := path.Join(path.Dir(document), u.Path)
	var local string
	var ok bool
	if kind == render.LinkURL {
		local, ok = h.documentLocation(name)
	} else {
		local, ok = relativePath(name)
	}
	if !ok {
		return ""
	}
	// In single-file mode a valid document link can only refer to the very
	// document being rendered, so there's no separate target to look up.
	if h.tree != nil || kind == render.ImageURL {
		if _, err := resolveRegularInRoot(h.root, h.rootAlias(), local); err != nil {
			return ""
		}
	}
	if kind == render.ImageURL {
		return pathURL(imagePrefix, name)
	}
	return docURL(name) + fragment
}
