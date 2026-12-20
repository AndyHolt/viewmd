package preview

import (
	"context"
	"maps"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/fsnotify/fsnotify"
)

const (
	watchDebounce = 75 * time.Millisecond
	watchRetry    = time.Second
)

// All names here are relative to the pinned root. Dirs include parents of
// symlinks and missing components so replacements and recreations are seen.
type watchPlan struct {
	entries map[string]struct{}
	dirs    map[string]os.FileInfo
	file    string
	info    os.FileInfo
}

func (p watchPlan) sameBinding(other watchPlan) bool {
	return p.file == other.file && (p.file == "" || os.SameFile(p.info, other.info)) &&
		maps.EqualFunc(p.dirs, other.dirs, os.SameFile)
}

func (h viewHandler) planWatch(name string) (watchPlan, bool) {
	local, ok := h.documentLocation(name)
	if !ok {
		return watchPlan{}, false
	}
	plan := watchPlan{entries: make(map[string]struct{}), dirs: make(map[string]os.FileInfo)}
	file, info, err := walkInRoot(h.root, h.rootAlias(), local, h.tree != nil, func(entry string) {
		plan.entries[entry] = struct{}{}
	})
	if watchFileVnode && err == nil && info.Mode().IsRegular() {
		plan.file, plan.info = file, info
	}
	for entry := range plan.entries {
		parent := filepath.Dir(entry)
		if _, ok := plan.dirs[parent]; ok {
			continue
		}
		info, err := h.root.Lstat(parent)
		if err != nil || !info.IsDir() {
			return plan, false
		}
		plan.dirs[parent] = info
	}
	return plan, len(plan.dirs) != 0
}

type filesystemWatch struct {
	events <-chan fsnotify.Event // absolute names
	errors <-chan error
	valid  func() bool
	close  func()
}

func (h viewHandler) followDocument(ctx context.Context, name string, watch *documentWatch) {
	var watcher *filesystemWatch
	var bound watchPlan
	stop := func() {
		if watcher != nil {
			watcher.close()
			watcher = nil
		}
	}
	defer stop()

	for ctx.Err() == nil {
		checked := watch.beginCheck()
		var plan watchPlan
		var healthy bool
		// Bind before reading the revision. If the lookup changed during
		// registration, try again. Repeated races or backend failures are
		// reported as degraded and retried at a bounded rate.
		for range 3 {
			var ok bool
			plan, ok = h.planWatch(name)
			if !ok {
				continue
			}
			if watcher == nil || !bound.sameBinding(plan) {
				stop()
				watcher = openFilesystemWatch(h.root, plan)
				if watcher == nil {
					continue
				}
				bound = plan
			}
			verified, ok := h.planWatch(name)
			if ok && bound.sameBinding(verified) && (watcher.valid == nil || watcher.valid()) {
				plan = verified
				healthy = true
				break
			}
			stop()
		}
		if !healthy {
			stop()
		}
		_, revision := h.documentContents(name)
		watch.publish(watchState{revision: revision, degraded: !healthy})
		if checked != nil {
			close(checked)
		}

		if watcher == nil {
			waitForRetry(ctx, watch.wake)
		} else if !watcher.wait(ctx, watch.wake, h.root.Name(), plan) {
			// A fresh watcher and read recover from overflow or other backend
			// failures without relying on any events that may have been lost.
			stop()
		}
	}
}

func waitForRetry(ctx context.Context, wake <-chan struct{}) {
	timer := time.NewTimer(watchRetry)
	defer timer.Stop()
	select {
	case <-ctx.Done():
	case <-wake:
	case <-timer.C:
	}
}

// Coalesce relevant events within a bounded window. Return false if the
// backend must be re-created, including when a watched directory is removed.
func (w *filesystemWatch) wait(ctx context.Context, wake <-chan struct{}, base string, plan watchPlan) bool {
	var timer *time.Timer
	var ready <-chan time.Time
	var invalidated bool
	for {
		select {
		case <-ctx.Done():
			return true
		case <-wake:
			return !invalidated
		case <-w.errors:
			return false
		case event, ok := <-w.events:
			if !ok {
				return false
			}
			name, err := filepath.Rel(base, event.Name)
			if err != nil {
				continue
			}
			if containsWatchPath(plan.dirs, name) {
				invalidated = invalidated || event.Has(fsnotify.Remove) || event.Has(fsnotify.Rename)
			} else if !containsWatchPath(plan.entries, name) {
				continue
			}
			if timer == nil {
				timer = time.NewTimer(watchDebounce)
				defer timer.Stop()
				ready = timer.C
			}
		case <-ready:
			return !invalidated
		}
	}
}

func containsWatchPath[V any](paths map[string]V, name string) bool {
	if _, ok := paths[name]; ok {
		return true
	}
	// On case-insensitive volumes the event can use a different spelling.
	// A false positive on a case-sensitive volume only rechecks the revision.
	if runtime.GOOS == "darwin" || runtime.GOOS == "windows" {
		for path := range paths {
			if strings.EqualFold(path, name) {
				return true
			}
		}
	}
	return false
}
