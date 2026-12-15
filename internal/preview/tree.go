package preview

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path"
	"strings"
	"sync"
	"sync/atomic"

	"github.com/AndyHolt/viewmd/internal/render"
)

type treeEntry struct {
	Name     string      `json:"name"`
	Path     string      `json:"path"`
	URL      string      `json:"url,omitempty"`
	Children []treeEntry `json:"children,omitempty"`
}

type treeSnapshot struct {
	Entries    []treeEntry `json:"entries"`
	Incomplete int         `json:"incomplete"`
	landing    string
}

type directoryTree struct {
	root     *os.Root
	alias    string
	scanMu   sync.Mutex
	snapshot atomic.Pointer[treeSnapshot]
}

func (d *directoryTree) rescan(ctx context.Context) error {
	d.scanMu.Lock()
	defer d.scanMu.Unlock()

	next := scanTree(ctx, d.root.FS(), func(local string) (fs.FileInfo, error) {
		_, info, err := resolveInRoot(d.root, d.alias, local)
		return info, err
	})
	if err := ctx.Err(); err != nil {
		return err
	}
	d.snapshot.Store(next)
	return nil
}

// scanTree walks directory entries in filename order (fs.ReadDir sorts them),
// without recursing into symlinks. It reports entries it couldn't inspect.
func scanTree(ctx context.Context, filesystem fs.FS, statLink func(string) (fs.FileInfo, error)) *treeSnapshot {
	snapshot := &treeSnapshot{}
	var walk func(string) []treeEntry
	walk = func(dir string) []treeEntry {
		if ctx.Err() != nil {
			return nil
		}
		entries, err := fs.ReadDir(filesystem, dir)
		if err != nil {
			snapshot.Incomplete++
		}
		result := make([]treeEntry, 0)
		for _, entry := range entries {
			if ctx.Err() != nil {
				break
			}
			name := entry.Name()
			if !entry.IsDir() && !render.Supports(name) {
				continue
			}
			p := path.Join(dir, name)
			local, ok := relativePath(p)
			if !ok {
				snapshot.Incomplete++
				continue
			}
			if entry.IsDir() {
				children := walk(p)
				if len(children) != 0 {
					result = append(result, treeEntry{Name: name, Path: p, Children: children})
				}
				continue
			}

			var info fs.FileInfo
			var err error
			if entry.Type()&fs.ModeSymlink != 0 {
				info, err = statLink(local)
				// Out-of-scope, broken and cyclic symlinks are not documents.
				if errors.Is(err, errOutsideRoot) || errors.Is(err, errLinkLoop) ||
					errors.Is(err, fs.ErrNotExist) || errors.Is(err, errNotDir) {
					continue
				}
			} else {
				info, err = entry.Info()
			}
			if err != nil {
				snapshot.Incomplete++
			} else if info.Mode().IsRegular() {
				result = append(result, treeEntry{Name: name, Path: p, URL: docURL(p)})
			}
		}
		return result
	}
	snapshot.Entries = walk(".")
	for _, entry := range snapshot.Entries {
		stem := strings.TrimSuffix(entry.Name, path.Ext(entry.Name))
		if entry.URL != "" && strings.EqualFold(stem, "README") {
			snapshot.landing = entry.Path
			break
		}
	}
	return snapshot
}
