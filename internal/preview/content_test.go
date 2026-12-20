package preview

import (
	"bytes"
	"encoding/base64"
	"image"
	"image/gif"
	"image/jpeg"
	"image/png"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestRelativeContentURLs(t *testing.T) {
	root := t.TempDir()
	outside := t.TempDir()
	writeDoc(t, root, "Guide café.MARKDOWN", "# Guide")
	writeDoc(t, outside, "secret.md", "# Outside")
	if err := os.Mkdir(filepath.Join(root, "shots"), 0o700); err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(root, "shots", "overview #1.png"), makePNG(t))
	writeFile(t, filepath.Join(outside, "outside.png"), makePNG(t))
	createSymlink(t, filepath.Join(outside, "secret.md"), filepath.Join(root, "outside.md"))
	createSymlink(t, outside, filepath.Join(root, "external"))
	createSymlink(t, filepath.Join(root, "shots"), filepath.Join(root, "images"))
	writeDoc(t, root, "notes/plan.md", `# A heading

[Jump](#a-heading) [Guide](../Guide%20caf%C3%A9.MARKDOWN#guide) [Outside](../outside.md)

<a href="../Guide café.MARKDOWN#guide">HTML guide</a>

[Lexical parent](../external/../Guide%20caf%C3%A9.MARKDOWN)

![Markdown image](../images/overview%20%231.png)

<img src="../shots/overview%20%231.png" srcset="https://example.test/other.png 2x" alt="HTML image">

![Out-of-root image](../external/outside.png) ![Escaping](../../shots/overview%20%231.png)
![Repeated slash](../shots//overview%20%231.png)

[Absolute route](/doc/Guide%20caf%C3%A9.MARKDOWN) [Encoded dot](%2e%2e/Guide%20caf%C3%A9.MARKDOWN)

[Encoded slash](..%2fGuide%20caf%C3%A9.MARKDOWN) [Non-document](../shots/overview%20%231.png)
`)
	h := resolveDirectory(t, root)
	html := getView(t, h, "/api/view/doc/notes/plan.md").DocumentHTML
	assertContent(t, html, []string{
		`<a href="#a-heading">Jump</a>`,
		`<a href="/doc/Guide%20caf%C3%A9.MARKDOWN#guide">Guide</a>`,
		`<a href="/doc/Guide%20caf%C3%A9.MARKDOWN#guide">HTML guide</a>`,
		`<a href="/doc/Guide%20caf%C3%A9.MARKDOWN">Lexical parent</a>`,
		`src="/image/images/overview%20%231.png" alt="Markdown image"`,
		`src="/image/shots/overview%20%231.png" alt="HTML image"`,
		`Out-of-root image`, `Escaping`, `Repeated slash`, `Outside`, `Absolute route`, `Encoded dot`, `Encoded slash`, `Non-document`,
	}, []string{`srcset=`, `/image/external`, `alt="Out-of-root`, `<a href="/doc/outside`, `href="../`})
	if strings.Count(html, "href=") != 4 || strings.Count(html, "src=") != 2 {
		t.Fatalf("unexpected link or image: %s", html)
	}
	get(t, h, "/image/images/overview%20%231.png", http.StatusOK)
	get(t, h, "/image/external/outside.png", http.StatusNotFound)
	get(t, h, "/image/shots%2foverview%20%231.png", http.StatusNotFound)
	get(t, h, "/image/shots/%2e/overview%20%231.png", http.StatusNotFound)
}

func TestExternalContentPolicy(t *testing.T) {
	root := t.TempDir()
	writeDoc(t, root, "README.md", `[HTTPS](https://example.test/a) <http://example.test/b> www.example.test

<a href="https://example.test/c" ping="https://example.test/ping" target="_blank">HTML link</a>

[Script](javascript:alert%281%29) <a href="jav&#x61;script:alert(1)">Entity</a>

[Network path](//example.test/a) [Mail](mailto:user@example.test)

![Remote Markdown](https://example.test/remote.png)

<img src="https://example.test/html.png" alt="Remote HTML" srcset="https://example.test/retina.png 2x">

<img src="http://example.test/insecure.png" alt="Insecure">
<img src="//example.test/protocol-relative.png" alt="Protocol relative">
<img src="https://user@example.test/credentials.png" alt="Credentials">
<img src="data:image/png;base64,abcd" alt="Data">
`)
	source, err := Resolve(root)
	if err != nil {
		t.Fatal(err)
	}
	for _, remote := range []bool{false, true} {
		h := testHandlerWithOptions(t, source, Options{AllowRemoteImages: remote})
		csp := get(t, h, "/doc/README.md", 200).Header().Get("Content-Security-Policy")
		if strings.Contains(csp, "img-src 'self' https:") != remote {
			t.Fatalf("remote opt-in = %t, CSP = %s", remote, csp)
		}
		html := getView(t, h, "/api/view").DocumentHTML
		assertContent(t, html, []string{
			`href="https://example.test/a"`, `href="http://example.test/b"`, `href="http://www.example.test"`,
			`href="https://example.test/c"`, `Remote Markdown`, `Remote HTML`, `Insecure`, `Protocol relative`, `Credentials`, `Data`,
		}, []string{`ping=`, `target=`, `srcset=`, `javascript:`, `href="//`, `mailto:`, `insecure.png`, `credentials.png`, `data:image`})
		if got := strings.Count(html, `src="https://example.test/`); (remote && got != 2) || (!remote && got != 0) {
			t.Errorf("remote opt-in = %t, unexpected image sources: %s", remote, html)
		}
		if got := strings.Count(html, `referrerpolicy="no-referrer"`); remote && got != 2 {
			t.Errorf("remote images missing referrer policy: %s", html)
		}
	}
}

func TestSingleFileImageAuthorizationTracksRenderedReferences(t *testing.T) {
	dir := t.TempDir()
	outside := t.TempDir()
	path := filepath.Join(dir, "notes.md")
	png := makePNG(t)
	if err := os.Mkdir(filepath.Join(dir, "shots"), 0o700); err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(dir, "shots", "linked.png"), png)
	writeFile(t, filepath.Join(dir, "unreferenced.png"), png)
	writeFile(t, filepath.Join(dir, "sibling.md"), []byte("# Other"))
	createSymlink(t, filepath.Join("shots", "linked.png"), filepath.Join(dir, "alias.png"))
	alias := filepath.Join(outside, "selected.md")
	writeFile(t, path, []byte(`![Visible](alias.png)

[Other doc](sibling.md) [Selected doc](selected.md#heading)

<template><img src="unreferenced.png"></template>

~~~html
<img src="unreferenced.png">
~~~
`))
	createSymlink(t, path, alias)
	h := testHandler(t, resolveFile(t, alias))
	html := getView(t, h, "/api/view").DocumentHTML
	assertContent(t, html, []string{`src="/image/alias.png"`, `Other doc`, `href="/doc/selected.md#heading"`}, []string{`href="/doc/sibling.md`})
	// Being in scope or mentioned in source does not grant permission. Only
	// the spelling used for an actual rendered image is authorized.
	get(t, h, "/image/unreferenced.png", http.StatusNotFound)
	get(t, h, "/image/shots/linked.png", http.StatusNotFound)
	get(t, h, "/doc/sibling.md", http.StatusNotFound)
	if got := get(t, h, "/image/alias.png", http.StatusOK); !bytes.Equal(got.Body.Bytes(), png) {
		t.Fatal("did not get the image relative to the resolved document")
	}
	writeFile(t, filepath.Join(outside, "outside.png"), png)
	if err := os.Remove(filepath.Join(dir, "alias.png")); err != nil {
		t.Fatal(err)
	}
	createSymlink(t, filepath.Join(outside, "outside.png"), filepath.Join(dir, "alias.png"))
	get(t, h, "/image/alias.png", http.StatusNotFound)
	writeFile(t, path, []byte("![Now visible](unreferenced.png)"))
	get(t, h, "/image/unreferenced.png", http.StatusOK)
	writeFile(t, path, []byte("# No image"))
	get(t, h, "/image/unreferenced.png", http.StatusNotFound)
}

func TestImageTypesAndLimits(t *testing.T) {
	root := t.TempDir()
	webp, err := base64.StdEncoding.DecodeString("UklGRiIAAABXRUJQVlA4IBYAAAAwAQCdASoBAAEADsD+JaQAA3AAAAAA")
	if err != nil {
		t.Fatal(err)
	}
	pixel := image.NewRGBA(image.Rect(0, 0, 1, 1))
	for _, tc := range []struct {
		name   string
		mime   string
		encode func(io.Writer) error
	}{
		{"png.no-extension-needed", "image/png", func(w io.Writer) error { return png.Encode(w, pixel) }},
		{"jpeg.jpg", "image/jpeg", func(w io.Writer) error { return jpeg.Encode(w, pixel, nil) }},
		{"gif.gif", "image/gif", func(w io.Writer) error { return gif.Encode(w, pixel, nil) }},
		{"webp.webp", "image/webp", func(w io.Writer) error { _, err := w.Write(webp); return err }},
	} {
		t.Run(tc.mime, func(t *testing.T) {
			var b bytes.Buffer
			if err := tc.encode(&b); err != nil {
				t.Fatal(err)
			}
			writeFile(t, filepath.Join(root, tc.name), b.Bytes())
			h := resolveDirectory(t, root)
			res := get(t, h, "/image/"+tc.name, http.StatusOK)
			if res.Header().Get("Content-Type") != tc.mime || res.Header().Get("X-Content-Type-Options") != "nosniff" || !bytes.Equal(res.Body.Bytes(), b.Bytes()) {
				t.Fatalf("unexpected raster response headers or bytes: %v", res.Header())
			}
		})
	}
	writeFile(t, filepath.Join(root, "svg-as.png"), []byte(`<svg xmlns="http://www.w3.org/2000/svg"/>`))
	writeFile(t, filepath.Join(root, "README.md"), []byte("# Markdown is not an image"))
	writeFile(t, filepath.Join(root, "bad.gif"), []byte("GIF89a"))
	// A GIF logical screen with 65535 x 65535 dimensions, no global palette.
	writeFile(t, filepath.Join(root, "huge.gif"), []byte("GIF89a\xff\xff\xff\xff\x00\x00\x00"))
	large := filepath.Join(root, "over-limit.png")
	writeFile(t, large, makePNG(t))
	if err := os.Truncate(large, maxImageBytes+1); err != nil {
		t.Fatal(err)
	}
	h := resolveDirectory(t, root)
	get(t, h, "/image/svg-as.png", http.StatusUnsupportedMediaType)
	get(t, h, "/image/bad.gif", http.StatusUnsupportedMediaType)
	get(t, h, "/image/README.md", http.StatusUnsupportedMediaType)
	get(t, h, "/image/over-limit.png", http.StatusRequestEntityTooLarge)
	get(t, h, "/image/huge.gif", http.StatusRequestEntityTooLarge)
	get(t, h, "/image/not-there.png", http.StatusNotFound)

	r := httptest.NewRequest(http.MethodGet, "http://"+testHost+"/image/gif.gif", nil)
	r.Header.Set("Sec-Fetch-Site", "cross-site")
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	if w.Code != http.StatusForbidden {
		t.Fatalf("cross-origin image request got %d", w.Code)
	}
}

func makePNG(t *testing.T) []byte {
	t.Helper()
	var b bytes.Buffer
	if err := png.Encode(&b, image.NewRGBA(image.Rect(0, 0, 1, 1))); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

func assertContent(t *testing.T, html string, wanted, unwanted []string) {
	t.Helper()
	for _, value := range wanted {
		if !strings.Contains(html, value) {
			t.Errorf("missing %q in:\n%s", value, html)
		}
	}
	for _, value := range unwanted {
		if strings.Contains(html, value) {
			t.Errorf("unexpected %q in:\n%s", value, html)
		}
	}
}
