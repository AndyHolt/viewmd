package render

import (
	"golang.org/x/net/html"
	"golang.org/x/net/html/atom"
)

type URLKind uint8

const (
	LinkURL URLKind = iota
	ImageURL
)

// URLPolicy returns a browser-safe rewritten destination, or an empty string
// to omit it.
type URLPolicy func(URLKind, string) string

// applyURLPolicy sets destinations on allowed elements or replaces a denied
// link or image with its readable fallback.
func applyURLPolicy(safe, source *html.Node, urls URLPolicy) *html.Node {
	switch safe.DataAtom {
	case atom.A:
		href := rewriteURL(urls, LinkURL, attribute(source, "href"))
		if href != "" {
			safe.Attr = append(safe.Attr, html.Attribute{Key: "href", Val: href})
		} else if attribute(source, "id") != "" {
			// Retain explicit fragment targets without retaining a denied link.
			safe.Data, safe.DataAtom = "span", atom.Span
		} else {
			return nil // unwrap the link, keeping its children
		}
	case atom.Img:
		alt := attribute(source, "alt")
		src := rewriteURL(urls, ImageURL, attribute(source, "src"))
		if src == "" {
			return &html.Node{Type: html.TextNode, Data: alt}
		}
		safe.Attr = append(safe.Attr,
			html.Attribute{Key: "src", Val: src},
			html.Attribute{Key: "alt", Val: alt},
			html.Attribute{Key: "referrerpolicy", Val: "no-referrer"},
		)
	}
	return safe
}

func rewriteURL(policy URLPolicy, kind URLKind, value string) string {
	if policy == nil || value == "" {
		return ""
	}
	return policy(kind, value)
}
