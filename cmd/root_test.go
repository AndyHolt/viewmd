package cmd

import (
	"bytes"
	"context"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestExecute(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir)
	const doc, other = "notes.md", "notes.txt"
	for _, path := range []string{doc, other} {
		if err := os.WriteFile(path, []byte("# Notes\n"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	for _, tc := range []struct {
		name     string
		args     []string
		code     int
		out, err string
	}{
		{name: "help", args: []string{"--help"}, out: "viewmd PATH [flags]"},
		{name: "no path", code: 2, err: "provide exactly one"},
		{name: "empty path", args: []string{""}, code: 2, err: "provide exactly one"},
		{name: "too many paths", args: []string{doc, dir}, code: 2, err: "provide exactly one"},
		{name: "unknown option", args: []string{"--unknown"}, code: 2, err: "unknown flag: --unknown"},
		{name: "missing file", args: []string{"missing.md"}, code: 1, err: "missing.md"},
		{name: "unsupported file", args: []string{other}, code: 1, err: "unsupported document"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			code := Execute(t.Context(), tc.args, &stdout, &stderr)
			if code != tc.code {
				t.Errorf("exit code = %d, want %d", code, tc.code)
			}
			assertOutput(t, "stdout", stdout.String(), tc.out)
			assertOutput(t, "stderr", stderr.String(), tc.err)
		})
	}
}

func TestExecuteCompletion(t *testing.T) {
	for _, shell := range []string{"bash", "zsh", "fish", "powershell"} {
		t.Run(shell, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			if code := Execute(t.Context(), []string{"completion", shell}, &stdout, &stderr); code != 0 || stderr.Len() != 0 {
				t.Fatalf("completion exited %d: %s", code, &stderr)
			}
			if !strings.Contains(stdout.String(), "__complete") || !strings.Contains(stdout.String(), "viewmd") {
				t.Fatal("expected a generated completion script for viewmd")
			}
		})
	}
}

func TestExecuteLargeMarkdownWarning(t *testing.T) {
	doc := filepath.Join(t.TempDir(), "large.md")
	if err := os.WriteFile(doc, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name        string
		size        int64
		wantSizeMiB string
	}{
		{"at threshold", 4 << 20, ""},
		{"one byte above threshold", (4 << 20) + 1, "4.0"},
		{"actual size in warning", 13 << 19, "6.5"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if err := os.Truncate(doc, tc.size); err != nil {
				t.Fatal(err)
			}
			_, stderr := startPreview(t, []string{"--no-open", doc}, unexpectedOpen(t))
			// Any startup warning was printed before the URL.
			var warning string
			select {
			case warning = <-stderr:
			default:
			}
			want := ""
			if tc.wantSizeMiB != "" {
				want = `warning: "large.md" is ` + tc.wantSizeMiB + " MiB"
			}
			assertOutput(t, "stderr", warning, want)
		})
	}
}

func TestExecuteServesWithoutOpening(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir)
	const doc, dashDoc = "notes.md", "-notes.md"
	for _, path := range []string{doc, dashDoc} {
		if err := os.WriteFile(path, []byte("# Notes\n"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Mkdir("completion", 0o700); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name string
		args []string
	}{
		{"flag before file", []string{"--no-open", doc}},
		{"flag after file", []string{doc, "--no-open"}},
		{"file beginning with dash", []string{"--no-open", "--", dashDoc}},
		{"directory named like a subcommand", []string{"--no-open", "--", "completion"}},
		{"directory", []string{"--no-open", dir}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			url, _ := startPreview(t, tc.args, unexpectedOpen(t))
			assertServing(t, url)
		})
	}
}

func TestAllowRemoteImages(t *testing.T) {
	server, _ := startPreview(t, []string{"--no-open", "--allow-remote-images", t.TempDir()}, unexpectedOpen(t))
	client := http.Client{Timeout: 5 * time.Second}
	resp, err := client.Get(server)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if got := resp.Header.Get("Content-Security-Policy"); !strings.Contains(got, "img-src 'self' https:") {
		t.Fatalf("remote images not enabled in CSP: %s", got)
	}
}

func TestOpenerFailureLeavesPreviewRunning(t *testing.T) {
	opened := make(chan string, 1)
	url, stderr := startPreview(t, []string{t.TempDir()}, func(url string) error {
		opened <- url
		return errors.New("opener failed")
	})
	if got := receive(t, opened); got != url {
		t.Fatalf("opener got URL %q, want %q", got, url)
	}
	assertOutput(t, "stderr", receive(t, stderr), "could not open browser: opener failed")
	assertServing(t, url)
}

type messages chan string

func (m messages) Write(p []byte) (int, error) {
	m <- string(p)
	return len(p), nil
}

func startPreview(t *testing.T, args []string, open func(string) error) (string, messages) {
	t.Helper()
	ctx, cancel := context.WithCancel(t.Context())
	stdout, stderr := make(messages, 4), make(messages, 4)
	done := make(chan int, 1)
	go func() { done <- execute(ctx, args, stdout, stderr, open) }()
	t.Cleanup(func() {
		cancel()
		if code := receive(t, done); code != 0 {
			t.Errorf("preview exited with code %d", code)
		}
	})
	return strings.TrimSpace(receive(t, stdout)), stderr
}

func receive[T any](t *testing.T, ch <-chan T) T {
	t.Helper()
	select {
	case value := <-ch:
		return value
	case <-time.After(5 * time.Second):
		t.Fatal("timed out waiting for running CLI")
		var zero T
		return zero
	}
}

func unexpectedOpen(t *testing.T) func(string) error {
	return func(url string) error {
		t.Errorf("unexpected browser opener call for %s", url)
		return nil
	}
}

func assertServing(t *testing.T, url string) {
	t.Helper()
	client := http.Client{Timeout: 5 * time.Second}
	resp, err := client.Get(url)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("serving %s: HTTP %d", url, resp.StatusCode)
	}
}

func assertOutput(t *testing.T, stream, got, want string) {
	t.Helper()
	if (want == "" && got != "") || !strings.Contains(got, want) {
		t.Errorf("%s = %q, want %q", stream, got, want)
	}
}
