// Package preview serves a loopback preview for the source explicitly selected by the user.
package preview

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/AndyHolt/viewmd/internal/render"
)

const largeMarkdownThreshold = 4 << 20 // 4 MiB

// IsLargeMarkdown reports whether a Markdown document of sizeBytes warrants
// a size warning. The document is still read in full.
func IsLargeMarkdown(sizeBytes int) bool {
	return sizeBytes > largeMarkdownThreshold
}

var errNotRegularFile = errors.New("not a regular file")

// Source is an explicitly selected file or directory.
type Source interface {
	// Root returns the resolved directory that bounds filesystem access.
	Root() string
}

// FileSource is a single Markdown file within its resolved parent directory.
type FileSource struct {
	root     string
	filename string // basename of the resolved file
	name     string // basename of the user-supplied path
}

func (s FileSource) Root() string { return s.root }

// Name is the display name of the selected file.
func (s FileSource) Name() string { return s.name }

// DirectorySource is a resolved directory selected for browsing.
type DirectorySource struct {
	root  string
	alias string // explicitly supplied absolute spelling, if safe to reuse as a link prefix
}

func (s DirectorySource) Root() string { return s.root }

// Resolve follows an explicitly selected symlink and returns a DirectorySource
// or a FileSource for a regular file with a supported display name.
func Resolve(path string) (Source, error) {
	if path == "" {
		return nil, errors.New("provide a Markdown file or directory path")
	}
	absolute, err := absolutePath(path)
	if err != nil {
		return nil, fmt.Errorf("make %q absolute: %w", path, err)
	}
	resolved, err := filepath.EvalSymlinks(absolute)
	if err != nil {
		return nil, fmt.Errorf("resolve %q: %w", path, err)
	}
	info, err := os.Stat(resolved)
	if err != nil {
		return nil, fmt.Errorf("stat %q: %w", path, err)
	}
	if info.IsDir() {
		alias := filepath.Clean(absolute)
		for part := range strings.SplitSeq(filepath.ToSlash(absolute), "/") {
			if part == ".." {
				// The cleaned spelling need not name the selected root.
				alias = ""
				break
			}
		}
		return DirectorySource{root: resolved, alias: alias}, nil
	}
	if !info.Mode().IsRegular() {
		return nil, fmt.Errorf("%q is not a regular file or directory", path)
	}
	name := filepath.Base(path)
	if !render.Supports(name) {
		return nil, fmt.Errorf("unsupported document %q; choose a file with one of these extensions: %s",
			path, strings.Join(render.Extensions(), ", "))
	}
	return FileSource{root: filepath.Dir(resolved), filename: filepath.Base(resolved), name: name}, nil
}

// absolutePath makes path absolute without collapsing parent components before
// following symlinks. For example, link/.. refers to the parent of the target.
func absolutePath(path string) (string, error) {
	if !filepath.IsAbs(path) {
		if filepath.VolumeName(path) == "" && !os.IsPathSeparator(path[0]) {
			cwd, err := os.Getwd()
			if err != nil {
				return "", err
			}
			if !os.IsPathSeparator(cwd[len(cwd)-1]) {
				cwd += string(filepath.Separator)
			}
			path = cwd + path
		} else {
			// Let the OS resolve drive-relative and drive-rooted paths on Windows.
			var err error
			path, err = filepath.Abs(path)
			if err != nil {
				return "", err
			}
		}
	}
	return path, nil
}

// ReadMarkdown reads the explicitly selected file without opening other documents.
func (s FileSource) ReadMarkdown() ([]byte, error) {
	root, err := os.OpenRoot(s.root)
	if err != nil {
		return nil, fmt.Errorf("open directory for %q: %w", s.name, err)
	}
	defer root.Close()

	contents, err := readMarkdown(root, s.filename)
	if err != nil {
		return nil, fmt.Errorf("read %q: %w", s.name, err)
	}
	return contents, nil
}

func readMarkdown(root *os.Root, name string) ([]byte, error) {
	file, _, err := openRegular(root, name)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	return io.ReadAll(file)
}

func openRegular(root *os.Root, name string) (*os.File, os.FileInfo, error) {
	info, err := root.Stat(name)
	if err != nil {
		return nil, nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, nil, errNotRegularFile
	}

	file, err := root.OpenFile(name, regularOpenFlags, 0)
	if err != nil {
		return nil, nil, err
	}
	info, err = file.Stat()
	if err == nil && !info.Mode().IsRegular() {
		err = errNotRegularFile
	}
	if err != nil {
		file.Close()
		return nil, nil, err
	}
	return file, info, nil
}
