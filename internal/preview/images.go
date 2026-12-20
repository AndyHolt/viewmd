package preview

import (
	"bytes"
	"image"
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"
	"io"
	"net/http"
	"slices"
	"time"

	_ "golang.org/x/image/webp"
)

const (
	maxImageBytes  = 16 << 20 // 16 MiB
	maxImagePixels = 32_000_000
)

func (h viewHandler) image(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("image")
	local, ok := relativePath(name)
	if !ok || (h.tree == nil && !h.referencesImage(name)) {
		http.NotFound(w, r)
		return
	}
	resolved, err := resolveRegularInRoot(h.root, h.rootAlias(), local)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	file, info, err := openRegular(h.root, resolved)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	defer file.Close()
	if info.Size() > maxImageBytes {
		http.Error(w, "image is too large", http.StatusRequestEntityTooLarge)
		return
	}
	contents, err := io.ReadAll(io.LimitReader(file, maxImageBytes+1))
	if err != nil {
		http.NotFound(w, r)
		return
	}
	if len(contents) > maxImageBytes {
		http.Error(w, "image is too large", http.StatusRequestEntityTooLarge)
		return
	}
	config, format, err := image.DecodeConfig(bytes.NewReader(contents))
	if err != nil || !rasterFormat(format) || config.Width <= 0 || config.Height <= 0 {
		http.Error(w, "unsupported image type", http.StatusUnsupportedMediaType)
		return
	}
	if config.Width > maxImagePixels/config.Height {
		http.Error(w, "image dimensions are too large", http.StatusRequestEntityTooLarge)
		return
	}
	w.Header().Set("Content-Type", "image/"+format)
	http.ServeContent(w, r, "", time.Time{}, bytes.NewReader(contents))
}

func rasterFormat(format string) bool {
	switch format {
	case "png", "jpeg", "gif", "webp":
		return true
	}
	return false
}

// Single-file authorization uses the current sanitized document, not a list of
// paths from the browser or permissions retained from a previous revision.
func (h viewHandler) referencesImage(name string) bool {
	doc := h.file.Name()
	if doc == "" {
		return false
	}
	contents, err := h.readDocument(doc)
	if err != nil {
		return false
	}
	rendered, err := h.renderDocument(doc, contents)
	return err == nil && slices.Contains(rendered.ImageURLs, pathURL(imagePrefix, name))
}
