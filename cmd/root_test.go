package cmd

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestExecute(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir)
	if err := os.Mkdir("completion", 0o700); err != nil {
		t.Fatal(err)
	}
	const doc, other, dashDoc = "notes.md", "notes.txt", "-notes.md"
	for _, path := range []string{doc, other, dashDoc} {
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
		{name: "flag before file", args: []string{"--no-open", doc}, code: 1, err: "browser preview is not available"},
		{name: "flag after file", args: []string{doc, "--no-open"}, code: 1, err: "browser preview is not available"},
		{name: "file beginning with dash", args: []string{"--", dashDoc}, code: 1, err: "browser preview is not available"},
		{name: "directory named like a subcommand", args: []string{"--", "completion"}, code: 1, err: "browser preview is not available"},
		{name: "valid directory", args: []string{dir}, code: 1, err: "browser preview is not available"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			code := Execute(tc.args, &stdout, &stderr)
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
			if code := Execute([]string{"completion", shell}, &stdout, &stderr); code != 0 || stderr.Len() != 0 {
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
			var stdout, stderr bytes.Buffer
			code := Execute([]string{doc}, &stdout, &stderr)
			if code != 1 || !strings.Contains(stderr.String(), "browser preview is not available") {
				t.Fatalf("CLI did not continue after reading: exit %d, stderr %q", code, &stderr)
			}
			if tc.wantSizeMiB == "" {
				if strings.Contains(stderr.String(), "warning:") {
					t.Errorf("unexpected warning: %s", &stderr)
				}
			} else {
				assertOutput(t, "stderr", stderr.String(), `warning: "large.md" is `+tc.wantSizeMiB+" MiB")
			}
			assertOutput(t, "stdout", stdout.String(), "")
		})
	}
}

func assertOutput(t *testing.T, stream, got, want string) {
	t.Helper()
	if (want == "" && got != "") || !strings.Contains(got, want) {
		t.Errorf("%s = %q, want %q", stream, got, want)
	}
}
