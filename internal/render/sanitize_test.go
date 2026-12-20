package render_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/AndyHolt/viewmd/internal/render"
)

func TestHTMLAllowlist(t *testing.T) {
	source := `# Heading

<details open style="display:none" onclick="noop()"><summary>More</summary><p><mark>Marked</mark></p></details>

<a id="handwritten"></a><span id="target" class="overlay" style="display:none">Target</span>

<form action="https://example.test/save"><input type="text" name="p"><input type="checkbox" checked name="q"><button>Send</button></form>
<script>script text</script>
<style>style text</style>
<iframe src="https://example.test/frame">frame text</iframe>
<object data="file.bin">object text</object>
<svg viewBox="0 0 1 1"><foreignObject><p>foreign tree</p></foreignObject></svg>
<math><mtext>math tree</mtext></math>
<template><img src="template.png"></template>

<img src="first.png" src="duplicate.png" srcset="hidden.png 2x" onerror="noop()" alt="Missing &lt;b&gt;">

[Lost *link*](lost.md)

~~~mermaid
flowchart TD
  A["<img src='not-an-image.png'>"] --> B["&lt;literal&gt;"]
~~~
`
	var checked []string
	doc, err := render.HTML("doc.md", []byte(source), func(_ render.URLKind, raw string) string {
		checked = append(checked, raw)
		return ""
	})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Join(checked, ",") != "first.png,lost.md" {
		t.Errorf("URL policy saw unexpected destinations: %v", checked)
	}
	if len(doc.ImageURLs) != 0 {
		t.Errorf("denied images reported as emitted: %v", doc.ImageURLs)
	}
	got := string(doc.HTML)
	for _, want := range []string{
		`<h1 id="heading">Heading</h1>`, `<details open=""><summary>More</summary>`, `<mark>Marked</mark>`,
		`<span id="handwritten"></span>`, `<span id="target">Target</span>`, `<input checked="" disabled="" type="checkbox"/>`,
		`Missing &lt;b&gt;`, `Lost <em>link</em>`, `<pre><code class="language-mermaid">flowchart TD`,
		`&lt;img src=&#39;not-an-image.png&#39;&gt;`, `&amp;lt;literal&amp;gt;`,
	} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q in:\n%s", want, got)
		}
	}
	for _, unwanted := range []string{
		`<script`, `script text`, `<style`, `style text`, `<iframe`, `frame text`, `<object`, `object text`,
		`<svg`, `foreign tree`, `<math`, `math tree`, `<template`, `<form`, `<button`, `type="text"`, `name=`,
		`style=`, `onclick=`, `onerror=`, `srcset=`, `<img`, `class="overlay"`, `href=`,
	} {
		if strings.Contains(got, unwanted) {
			t.Errorf("unexpected %q in:\n%s", unwanted, got)
		}
	}
}

func TestImageURLsReportOnlyEmittedSources(t *testing.T) {
	source := `![Markdown](visible.png)

<img src="raw.png" alt="HTML" srcset="alternative.png 2x">

<template><img src="inert.png"></template>

<a href="linked.png">Link</a>

![Denied](denied.png)
`
	doc, err := render.HTML("doc.md", []byte(source), func(_ render.URLKind, raw string) string {
		if raw == "denied.png" {
			return ""
		}
		return "/image/" + raw
	})
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"/image/visible.png", "/image/raw.png"}
	if !slices.Equal(doc.ImageURLs, want) {
		t.Errorf("image URLs = %v, want %v", doc.ImageURLs, want)
	}
	for _, src := range want {
		if !strings.Contains(string(doc.HTML), `<img src="`+src+`"`) {
			t.Errorf("image %q missing from HTML:\n%s", src, doc.HTML)
		}
	}
}
