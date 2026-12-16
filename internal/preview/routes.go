package preview

import (
	"io/fs"
	"net/url"
	"path/filepath"
	"runtime"
	"strings"
)

const (
	docPrefix   = "/doc/"
	imagePrefix = "/image/"
)

// relativePath converts a slash-separated name to a local path.
func relativePath(name string) (string, bool) {
	if !fs.ValidPath(name) || name == "." || strings.ContainsAny(name, "\\\x00") {
		return "", false
	}
	// Reject drive-relative and drive-absolute spellings on every platform.
	if len(name) >= 2 && name[1] == ':' && ((name[0] >= 'A' && name[0] <= 'Z') || (name[0] >= 'a' && name[0] <= 'z')) {
		return "", false
	}
	if runtime.GOOS == "windows" {
		for part := range strings.SplitSeq(name, "/") {
			if strings.HasSuffix(part, ".") || strings.HasSuffix(part, " ") {
				return "", false
			}
		}
	}
	local, err := filepath.Localize(name)
	return local, err == nil
}

// ambiguousPathEncoding rejects per-segment escapes that would turn into
// separators, a NUL, or a dot segment when ServeMux decodes a wildcard.
func ambiguousPathEncoding(escaped string) bool {
	for part := range strings.SplitSeq(escaped, "/") {
		if !strings.Contains(part, "%") {
			continue
		}
		decoded, err := url.PathUnescape(part)
		if err != nil || decoded == "." || decoded == ".." || strings.ContainsAny(decoded, "/\\\x00") {
			return true
		}
	}
	return false
}

func docURL(name string) string { return pathURL(docPrefix, name) }

// pathURL escapes a validated slash-separated name one segment at a time.
func pathURL(prefix, name string) string {
	parts := strings.Split(name, "/")
	for i, part := range parts {
		parts[i] = url.PathEscape(part)
	}
	return prefix + strings.Join(parts, "/")
}
