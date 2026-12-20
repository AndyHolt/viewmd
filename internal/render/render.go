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
	goldmarkhtml "github.com/yuin/goldmark/renderer/html"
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

// Document contains the sanitized HTML and the image sources it emits.
type Document struct {
	HTML      []byte
	ImageURLs []string
}

// HTML renders and sanitizes a document using the renderer registered for name.
// The URL policy is applied to links and images from both Markdown and raw HTML.
func HTML(name string, source []byte, urls URLPolicy) (Document, error) {
	render, ok := registry[extensionOf(name)]
	if !ok {
		return Document{}, fmt.Errorf("no renderer for %q", name)
	}
	output, err := render(source)
	if err != nil {
		return Document{}, err
	}
	return sanitize(output, urls)
}

func extensionOf(name string) string {
	return strings.ToLower(filepath.Ext(name))
}

// Raw HTML is only enabled upstream of the complete-output sanitizer.
var markdown = goldmark.New(
	goldmark.WithExtensions(extension.GFM),
	goldmark.WithParserOptions(parser.WithAutoHeadingID()),
	goldmark.WithRendererOptions(
		goldmarkhtml.WithUnsafe(),
		// Preserve GFM cell alignment without inline styles.
		extension.WithTableCellAlignMethod(extension.TableCellAlignAttribute),
	),
)

func markdownHTML(source []byte) ([]byte, error) {
	var html bytes.Buffer
	if err := markdown.Convert(source, &html); err != nil {
		return nil, err
	}
	return html.Bytes(), nil
}
