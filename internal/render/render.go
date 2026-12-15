// Package render selects a document renderer by filename extension.
package render

import (
	"bytes"
	"fmt"
	"path/filepath"
	"slices"
	"strings"

	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/extension"
	"github.com/yuin/goldmark/parser"
)

var registry = map[string]func([]byte) ([]byte, error){
	".md":       markdownHTML,
	".markdown": markdownHTML,
}

// Extensions returns the supported filename extensions in sorted order.
func Extensions() []string {
	extensions := make([]string, 0, len(registry))
	for ext := range registry {
		extensions = append(extensions, ext)
	}
	slices.Sort(extensions)
	return extensions
}

// Supports reports whether name has a registered extension, ignoring case.
func Supports(name string) bool {
	_, ok := registry[extensionOf(name)]
	return ok
}

// HTML renders a document using the renderer registered for name. Renderers
// must not emit active content from the source; the viewer inserts this HTML.
func HTML(name string, source []byte) ([]byte, error) {
	render, ok := registry[extensionOf(name)]
	if !ok {
		return nil, fmt.Errorf("no renderer for %q", name)
	}
	return render(source)
}

func extensionOf(name string) string {
	return strings.ToLower(filepath.Ext(name))
}

// Keep Goldmark's default HTML renderer options: raw HTML is not emitted.
var markdown = goldmark.New(
	goldmark.WithExtensions(extension.GFM),
	goldmark.WithParserOptions(parser.WithAutoHeadingID()),
	// Preserve GFM cell alignment without inline styles, which the viewer blocks.
	goldmark.WithRendererOptions(extension.WithTableCellAlignMethod(extension.TableCellAlignAttribute)),
)

func markdownHTML(source []byte) ([]byte, error) {
	var html bytes.Buffer
	if err := markdown.Convert(source, &html); err != nil {
		return nil, err
	}
	return html.Bytes(), nil
}
