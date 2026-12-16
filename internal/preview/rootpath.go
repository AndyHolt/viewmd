package preview

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
)

var (
	errOutsideRoot = errors.New("path escapes the selected directory")
	errLinkLoop    = errors.New("too many symbolic links")
	errNotDir      = errors.New("path component is not a directory")
)

// resolveInRoot expands symlinks using only metadata read through root. Unlike
// os.Root alone, this accepts absolute symlinks that name a location beneath
// the selected root. Use the result only with operations on that same root;
// the filesystem may change between this lookup and the eventual open.
func resolveInRoot(root *os.Root, alias, local string) (string, os.FileInfo, error) {
	return walkInRoot(root, alias, local, true, nil)
}

// resolveRegularInRoot checks the resolved path without opening the file.
// Readers must still verify the type of the opened handle.
func resolveRegularInRoot(root *os.Root, alias, local string) (string, error) {
	resolved, info, err := resolveInRoot(root, alias, local)
	if err != nil {
		return "", err
	}
	if !info.Mode().IsRegular() {
		return "", errNotRegularFile
	}
	return resolved, nil
}

// visit, if given, records entries whose replacement could change this lookup.
// It sees symlinks and the first missing component, not just the final target.
func walkInRoot(root *os.Root, alias, local string, allowAbsolute bool, visit func(string)) (string, os.FileInfo, error) {
	parts := strings.Split(filepath.ToSlash(local), "/")
	var resolved []string
	links := 0
	for len(parts) > 0 {
		part := parts[0]
		parts = parts[1:]
		switch part {
		case "", ".":
			continue
		case "..":
			if len(resolved) == 0 {
				return "", nil, errOutsideRoot
			}
			resolved = resolved[:len(resolved)-1]
			continue
		}
		name := filepath.Join(append(resolved, part)...)
		if visit != nil {
			visit(name)
		}
		info, err := root.Lstat(name)
		if err != nil {
			return "", nil, err
		}
		if info.Mode()&os.ModeSymlink == 0 {
			if len(parts) == 0 {
				return name, info, nil
			}
			if !info.IsDir() {
				return "", nil, errNotDir
			}
			resolved = append(resolved, part)
			continue
		}

		links++
		if links > 40 {
			return "", nil, errLinkLoop
		}
		target, err := root.Readlink(name)
		if err != nil {
			return "", nil, err
		}
		switch {
		case filepath.IsAbs(target):
			if !allowAbsolute {
				return "", nil, errOutsideRoot
			}
			relative, ok := absoluteLinkInRoot(root.Name(), target)
			if !ok && alias != "" {
				relative, ok = absoluteLinkInRoot(alias, target)
			}
			if !ok {
				return "", nil, errOutsideRoot
			}
			target = relative
			resolved = nil
		case filepath.VolumeName(target) != "" || (target != "" && os.IsPathSeparator(target[0])):
			return "", nil, errOutsideRoot
		}
		parts = append(strings.Split(filepath.ToSlash(target), "/"), parts...)
	}

	// A symlink ending in "." or ".." can resolve to a directory, not a file.
	name := filepath.Join(append([]string{"."}, resolved...)...)
	info, err := root.Lstat(name)
	return name, info, err
}

func absoluteLinkInRoot(root, target string) (string, bool) {
	base := strings.TrimSuffix(filepath.ToSlash(root), "/")
	target = filepath.ToSlash(target)
	if target == base {
		return ".", true
	}
	// Do not clean the target before walking it. A preceding component may
	// be a symlink, so collapsing "link/.." can change which file it names.
	return strings.CutPrefix(target, base+"/")
}
