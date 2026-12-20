package preview

import (
	"bufio"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestDocumentEventsForEditorSaves(t *testing.T) {
	root := t.TempDir()
	path := writeDoc(t, root, "Selected café.md", "# First\n")
	other := writeDoc(t, root, "other.md", "# Other\n")
	mtime := time.Now().Add(-time.Hour)
	if err := os.Chtimes(path, mtime, mtime); err != nil {
		t.Fatal(err)
	}
	s := servePreview(t, root)
	doc := docURL(filepath.Base(path))
	initial := fetchDocument(t, s, doc)
	stream := openEvents(t, s, doc, initial.Revision)
	stream.expect(t, "watch: watching")

	writeFile(t, other, []byte("# Unviewed\n"))
	touched := mtime.Add(time.Minute)
	if err := os.Chtimes(path, touched, mtime); err != nil {
		t.Fatal(err)
	}
	stream.expectQuiet(t)

	// Same size and mtime as the prior read, but different content.
	writeFile(t, path, []byte("# Other\n"))
	if err := os.Chtimes(path, touched, mtime); err != nil {
		t.Fatal(err)
	}
	next := fetchDocument(t, s, doc)
	if next.Revision == initial.Revision {
		t.Fatal("same-size edit retained its old revision")
	}
	stream.expect(t, "revision: "+next.Revision)
	stream.expectQuiet(t)

	replaceFile(t, path, "# Replaced\n")
	next = fetchDocument(t, s, doc)
	stream.expect(t, "revision: "+next.Revision)
	stream.expectQuiet(t)

	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	stream.expect(t, "revision: "+unavailableRevision)
	stream.cancel()
	unavailable := fetchDocument(t, s, doc)
	if unavailable.Status != "unavailable" || unavailable.SelectedPath != filepath.Base(path) || unavailable.Revision != unavailableRevision {
		t.Fatalf("missing document didn't retain its URL and revision: %+v", unavailable)
	}
	stream = openEvents(t, s, doc, unavailable.Revision)
	stream.expect(t, "watch: watching")
	writeFile(t, path, []byte("# Restored\n"))
	next = fetchDocument(t, s, doc)
	stream.expect(t, "revision: "+next.Revision)
	if next.Status != "ready" || !strings.Contains(next.DocumentHTML, "Restored") {
		t.Fatalf("restored document didn't render: %+v", next)
	}
}

func TestDocumentEventsCatchUpAndRelease(t *testing.T) {
	path := writeDoc(t, t.TempDir(), "notes.md", "# Rendered\n")
	s := servePreview(t, path)
	const doc = "/doc/notes.md"
	before := fetchDocument(t, s, doc).Revision
	writeFile(t, path, []byte("# Saved before first subscription\n"))
	after := fetchDocument(t, s, doc).Revision
	first := openEvents(t, s, doc, before)
	first.expect(t, "revision: "+after)
	first.expect(t, "watch: watching")

	second := openEvents(t, s, doc, after)
	second.expect(t, "watch: watching")
	watch := currentWatch(t, s, 2)
	first.cancel()
	if current := currentWatch(t, s, 1); current != watch {
		t.Fatal("closing one tab changed the shared watch")
	}
	second.cancel()
	await(t, watch.done)
	currentWatch(t, s, 0)

	writeFile(t, path, []byte("# Saved while disconnected\n"))
	latest := fetchDocument(t, s, doc).Revision
	reconnected := openEvents(t, s, doc, after)
	reconnected.expect(t, "revision: "+latest)
	reconnected.expect(t, "watch: watching")
	watch = currentWatch(t, s, 1)
	s.Close()
	await(t, watch.done)
}

func TestDocumentEventsRebindSymlinks(t *testing.T) {
	root := t.TempDir()
	first := writeDoc(t, root, "first/real.md", "# First\n")
	second := writeDoc(t, root, "second/real.md", "# Second\n")
	link := filepath.Join(root, "selected.md")
	createSymlink(t, first, link)
	s := servePreview(t, root)
	const doc = "/doc/selected.md"
	stream := openEvents(t, s, doc, fetchDocument(t, s, doc).Revision)
	stream.expect(t, "watch: watching")

	replaceFile(t, first, "# Replaced target\n")
	stream.expect(t, "revision: "+fetchDocument(t, s, doc).Revision)
	replaceLink := func(target string) {
		tmp := filepath.Join(root, "new-link")
		createSymlink(t, target, tmp)
		if err := os.Rename(tmp, link); err != nil {
			t.Fatal(err)
		}
	}
	replaceLink(second)
	stream.expect(t, "revision: "+fetchDocument(t, s, doc).Revision)
	writeFile(t, first, []byte("# No longer selected\n"))
	stream.expectQuiet(t)
	writeFile(t, second, []byte("# Updated current target\n"))
	stream.expect(t, "revision: "+fetchDocument(t, s, doc).Revision)

	outside := writeDoc(t, t.TempDir(), "outside.md", "# Outside\n")
	replaceLink(outside)
	stream.expect(t, "revision: "+unavailableRevision)
	v := fetchDocument(t, s, doc)
	if v.Status != "unavailable" || v.DocumentHTML != "" {
		t.Fatalf("exposed out-of-root replacement: %+v", v)
	}
	replaceLink(second)
	stream.expect(t, "revision: "+fetchDocument(t, s, doc).Revision)
}

func TestDocumentEventsRecoverMissingParent(t *testing.T) {
	root := t.TempDir()
	path := writeDoc(t, root, "docs/nested/notes.md", "# Original\n")
	s := servePreview(t, root)
	const doc = "/doc/docs/nested/notes.md"
	stream := openEvents(t, s, doc, fetchDocument(t, s, doc).Revision)
	stream.expect(t, "watch: watching")

	if err := os.RemoveAll(filepath.Join(root, "docs")); err != nil {
		t.Fatal(err)
	}
	stream.expect(t, "revision: "+unavailableRevision)
	// A new nested file may already exist by the time the first ancestor's
	// create event is delivered. The watch must catch subsequent edits too.
	writeDoc(t, root, "docs/nested/notes.md", "# Recreated\n")
	stream.expect(t, "revision: "+fetchDocument(t, s, doc).Revision)
	writeFile(t, path, []byte("# Re-edited\n"))
	stream.expect(t, "revision: "+fetchDocument(t, s, doc).Revision)
}

func TestDocumentEventBoundary(t *testing.T) {
	path := writeDoc(t, t.TempDir(), "notes.md", "# Notes\n")
	h := testHandler(t, resolveFile(t, path))
	for _, path := range []string{
		"/api/events", "/api/events/doc/other.md?revision=unavailable",
		"/api/events/doc/%2e%2e/notes.md?revision=unavailable",
		"/api/events/doc/sub%2fnotes.md?revision=unavailable",
	} {
		get(t, h, path, http.StatusNotFound)
	}
	get(t, h, "/api/events/doc/notes.md?revision=bad", http.StatusBadRequest)
	for header, value := range map[string]string{"Sec-Fetch-Site": "same-site", "Origin": "http://127.0.0.1:74"} {
		r := httptest.NewRequest(http.MethodGet, "http://"+testHost+"/api/events/doc/notes.md?revision=unavailable", nil)
		r.Header.Set(header, value)
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != http.StatusForbidden {
			t.Errorf("%s=%q: got %d, want 403", header, value, w.Code)
		}
	}
}

func servePreview(t *testing.T, path string) *Server {
	t.Helper()
	source, err := Resolve(path)
	if err != nil {
		t.Fatal(err)
	}
	s, err := Listen(t.Context(), source, Options{})
	if err != nil {
		t.Fatal(err)
	}
	done := make(chan struct{})
	go func() {
		defer close(done)
		if err := s.Serve(t.Context()); err != nil {
			t.Error(err)
		}
	}()
	t.Cleanup(func() { s.Close(); await(t, done) })
	return s
}

func fetchDocument(t *testing.T, s *Server, doc string) view {
	t.Helper()
	client := &http.Client{Timeout: 5 * time.Second}
	resp, err := client.Get("http://" + s.listener.Addr().String() + "/api/view" + doc)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("document view returned %s", resp.Status)
	}
	var v view
	if err := json.NewDecoder(resp.Body).Decode(&v); err != nil {
		t.Fatal(err)
	}
	return v
}

type testStream struct {
	messages <-chan string
	cancel   context.CancelFunc
}

func openEvents(t *testing.T, s *Server, doc, revision string) testStream {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
	t.Cleanup(cancel)
	request, err := http.NewRequestWithContext(ctx, http.MethodGet,
		"http://"+s.listener.Addr().String()+"/api/events"+doc+"?revision="+url.QueryEscape(revision), nil)
	if err != nil {
		t.Fatal(err)
	}
	resp, err := http.DefaultClient.Do(request)
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != http.StatusOK || !strings.HasPrefix(resp.Header.Get("Content-Type"), "text/event-stream") {
		resp.Body.Close()
		t.Fatalf("event stream got %s, type %q", resp.Status, resp.Header.Get("Content-Type"))
	}
	messages := make(chan string, 8)
	go func() {
		defer resp.Body.Close()
		defer close(messages)
		scanner := bufio.NewScanner(resp.Body)
		var event, data string
		for scanner.Scan() {
			line := scanner.Text()
			if line == "" && event != "" {
				select {
				case messages <- event + ": " + data:
				case <-ctx.Done():
					return
				}
				event, data = "", ""
			} else if value, ok := strings.CutPrefix(line, "event: "); ok {
				event = value
			} else if value, ok := strings.CutPrefix(line, "data: "); ok {
				data = value
			}
		}
	}()
	return testStream{messages: messages, cancel: cancel}
}

func (s testStream) expect(t *testing.T, want string) {
	t.Helper()
	timeout := time.NewTimer(5 * time.Second)
	defer timeout.Stop()
	for {
		select {
		case got := <-s.messages:
			if got == want {
				return
			}
			// A transient rebind failure can report health separately.
			if strings.HasPrefix(want, "revision: ") && strings.HasPrefix(got, "watch: ") {
				continue
			}
			t.Fatalf("stream event = %q, want %q", got, want)
		case <-timeout.C:
			t.Fatalf("no stream event, want %q", want)
		}
	}
}

func (s testStream) expectQuiet(t *testing.T) {
	t.Helper()
	select {
	case got := <-s.messages:
		t.Fatalf("unexpected stream event %q", got)
	case <-time.After(4 * watchDebounce):
	}
}

func await(t *testing.T, done <-chan struct{}) {
	t.Helper()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("timed out waiting for completion")
	}
}

func currentWatch(t *testing.T, server *Server, refs int) *documentWatch {
	t.Helper()
	m := server.watches
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		m.mu.Lock()
		if refs == 0 && len(m.workers) == 0 {
			m.mu.Unlock()
			return nil
		}
		if w := m.workers["notes.md"]; len(m.workers) == 1 && w != nil && w.refs == refs {
			m.mu.Unlock()
			return w
		}
		m.mu.Unlock()
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatalf("never reached %d subscriptions", refs)
	return nil
}

func replaceFile(t *testing.T, path, content string) {
	t.Helper()
	tmp := path + ".tmp"
	writeFile(t, tmp, []byte(content))
	if err := os.Rename(tmp, path); err != nil {
		t.Fatal(err)
	}
}
