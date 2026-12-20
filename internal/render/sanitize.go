package render

import (
	"bytes"
	"regexp"
	"strconv"
	"strings"

	"golang.org/x/net/html"
	"golang.org/x/net/html/atom"
)

type sanitizer struct {
	urls      URLPolicy
	imageURLs []string
}

func sanitize(output []byte, urls URLPolicy) (Document, error) {
	// Parse in the same context used by the viewer. Build a fresh tree from
	// allowed HTML nodes; never serialize original tags or attribute lists.
	article := &html.Node{Type: html.ElementNode, Data: "article", DataAtom: atom.Article}
	nodes, err := html.ParseFragment(bytes.NewReader(output), article)
	if err != nil {
		return Document{}, err
	}
	s := sanitizer{urls: urls}
	for _, node := range nodes {
		s.appendSafe(article, node)
	}
	var safe bytes.Buffer
	for node := article.FirstChild; node != nil; node = node.NextSibling {
		if err := html.Render(&safe, node); err != nil {
			return Document{}, err
		}
	}
	return Document{HTML: safe.Bytes(), ImageURLs: s.imageURLs}, nil
}

func (s *sanitizer) appendSafe(parent, node *html.Node) {
	if node.Type == html.TextNode {
		parent.AppendChild(&html.Node{Type: html.TextNode, Data: node.Data})
		return
	}
	if node.Type != html.ElementNode || node.Namespace != "" {
		return
	}

	var safe *html.Node
	switch node.DataAtom {
	case atom.Script, atom.Style, atom.Template, atom.Noscript, atom.Iframe, atom.Object,
		atom.Embed, atom.Textarea, atom.Select, atom.Button, atom.Audio, atom.Video:
		return // discard the contents as well
	case atom.A, atom.Abbr, atom.Article, atom.Aside, atom.B, atom.Blockquote, atom.Br,
		atom.Caption, atom.Cite, atom.Code, atom.Dd, atom.Del, atom.Details, atom.Dfn,
		atom.Div, atom.Dl, atom.Dt, atom.Em, atom.Figcaption, atom.Figure, atom.H1,
		atom.H2, atom.H3, atom.H4, atom.H5, atom.H6, atom.Hr, atom.I, atom.Img,
		atom.Input, atom.Kbd, atom.Li, atom.Mark, atom.Ol, atom.P, atom.Pre, atom.Q,
		atom.S, atom.Samp, atom.Section, atom.Small, atom.Span, atom.Strong, atom.Sub,
		atom.Summary, atom.Sup, atom.Table, atom.Tbody, atom.Td, atom.Tfoot, atom.Th,
		atom.Thead, atom.Tr, atom.U, atom.Ul, atom.Var, atom.Wbr:
		safe = safeElement(node)
	}
	if safe != nil {
		safe = applyURLPolicy(safe, node, s.urls)
	}
	if safe != nil {
		parent.AppendChild(safe)
		if safe.Type == html.TextNode {
			return // denied image replaced by its alt text
		}
		if safe.DataAtom == atom.Img {
			s.imageURLs = append(s.imageURLs, attribute(safe, "src"))
		}
		parent = safe
	}
	// Unwrap other elements (including denied links), keeping readable text.
	for child := node.FirstChild; child != nil; child = child.NextSibling {
		s.appendSafe(parent, child)
	}
}

func attribute(node *html.Node, key string) string {
	for _, attr := range node.Attr {
		if attr.Namespace == "" && attr.Key == key {
			return attr.Val
		}
	}
	return ""
}

var languageClass = regexp.MustCompile(`^language-[A-Za-z0-9_+.#-]+$`)

// safeElement copies the permitted non-URL attributes of an allowed tag.
// Destinations are never copied verbatim from the source node.
func safeElement(node *html.Node) *html.Node {
	safe := &html.Node{Type: html.ElementNode, Data: node.Data, DataAtom: node.DataAtom}
	add := func(key, value string) {
		safe.Attr = append(safe.Attr, html.Attribute{Key: key, Val: value})
	}
	if node.DataAtom == atom.Input {
		if attribute(node, "type") != "checkbox" {
			return nil
		}
		for _, attr := range node.Attr {
			if attr.Namespace == "" && attr.Key == "checked" {
				add("checked", "")
				break
			}
		}
		add("disabled", "")
		add("type", "checkbox")
		return safe
	}

	seen := make(map[string]bool)
	for _, attr := range node.Attr {
		if attr.Namespace != "" || seen[attr.Key] {
			continue
		}
		seen[attr.Key] = true
		val := attr.Val
		switch attr.Key {
		case "id":
			if val == "" || strings.ContainsAny(val, "\t\n\f\r ") {
				continue
			}
		case "title":
		case "class":
			if node.DataAtom != atom.Code || !languageClass.MatchString(val) {
				continue
			}
		case "open":
			if node.DataAtom != atom.Details {
				continue
			}
			val = ""
		case "start":
			if _, err := strconv.Atoi(val); node.DataAtom != atom.Ol || err != nil {
				continue
			}
		case "align":
			if (node.DataAtom != atom.Td && node.DataAtom != atom.Th) ||
				(val != "left" && val != "right" && val != "center") {
				continue
			}
		default:
			continue
		}
		add(attr.Key, val)
	}
	return safe
}
