package render_test

import (
	"strings"
	"testing"

	"github.com/AndyHolt/viewmd/internal/render"
)

func TestRegisteredExtensionsRender(t *testing.T) {
	for _, name := range []string{"doc.md", "doc.markdown"} {
		if !render.Supports(name) {
			t.Errorf("%q should be supported", name)
		}
	}
	for _, ext := range render.Extensions() {
		for _, variant := range []string{ext, strings.ToUpper(ext)} {
			name := "doc" + variant
			t.Run(name, func(t *testing.T) {
				if !render.Supports(name) {
					t.Fatalf("%q was not recognized", name)
				}
				doc, err := render.HTML(name, []byte("# Heading\n"), nil)
				if err != nil {
					t.Fatal(err)
				}
				if !strings.Contains(string(doc.HTML), `<h1 id="heading">Heading</h1>`) {
					t.Errorf("unexpected HTML: %s", doc.HTML)
				}
			})
		}
	}
}

func TestUnsupportedExtension(t *testing.T) {
	if render.Supports("doc.md.txt") {
		t.Fatal("a Markdown extension must be the final extension")
	}
	if _, err := render.HTML("doc.txt", nil, nil); err == nil {
		t.Fatal("rendering an unsupported filename succeeded")
	}
}

func TestMarkdownFeatures(t *testing.T) {
	markdown := `# A heading

# A heading

~~~go
fmt.Println("<tag>")
~~~

| Column | Right |
| ------ | -----:|
| value  |     1 |

- [x] Done
- [ ] Pending

~~removed~~

<aside>Included as semantic HTML</aside>

Text with <mark>raw inline HTML</mark>.
`
	doc, err := render.HTML("doc.md", []byte(markdown), nil)
	if err != nil {
		t.Fatal(err)
	}
	got := string(doc.HTML)
	for _, want := range []string{
		`<h1 id="a-heading">A heading</h1>`,
		`<h1 id="a-heading-1">A heading</h1>`,
		`<pre><code class="language-go">`,
		`&lt;tag&gt;`,
		`<table>`, `<th>Column</th>`, `<td>value</td>`, `<td align="right">1</td>`,
		`<input checked="" disabled="" type="checkbox"/>`,
		`<input disabled="" type="checkbox"/>`,
		`<del>removed</del>`, `<aside>Included as semantic HTML</aside>`, `<mark>raw inline HTML</mark>`,
	} {
		if !strings.Contains(got, want) {
			t.Errorf("HTML missing %q:\n%s", want, got)
		}
	}
	if strings.Contains(got, `style="`) {
		t.Errorf("HTML unexpectedly contains inline styles:\n%s", got)
	}
}
