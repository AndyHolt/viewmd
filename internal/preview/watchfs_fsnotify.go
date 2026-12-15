//go:build !darwin && !dragonfly && !freebsd && !netbsd && !openbsd

package preview

import (
	"os"
	"path/filepath"

	"github.com/fsnotify/fsnotify"
)

const watchFileVnode = false

func openFilesystemWatch(root *os.Root, plan watchPlan) *filesystemWatch {
	// fsnotify takes pathnames on these platforms. Check identities before
	// and after registration; events are only hints, and the document is
	// always reopened through os.Root.
	valid := func() bool {
		for name, expected := range plan.dirs {
			info, err := os.Lstat(filepath.Join(root.Name(), name))
			if err != nil || !info.IsDir() || !os.SameFile(info, expected) {
				return false
			}
		}
		return true
	}
	if !valid() {
		return nil
	}
	watcher, err := fsnotify.NewBufferedWatcher(64)
	if err != nil {
		return nil
	}
	for name := range plan.dirs {
		if err := watcher.Add(filepath.Join(root.Name(), name)); err != nil {
			_ = watcher.Close()
			return nil
		}
	}
	return &filesystemWatch{
		events: watcher.Events,
		errors: watcher.Errors,
		valid:  valid,
		close:  func() { _ = watcher.Close() },
	}
}
