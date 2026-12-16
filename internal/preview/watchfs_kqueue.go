//go:build darwin || dragonfly || freebsd || netbsd || openbsd

package preview

import (
	"errors"
	"os"
	"path/filepath"

	"github.com/fsnotify/fsnotify"
	"golang.org/x/sys/unix"
)

const watchFileVnode = true

// fsnotify's kqueue backend opens all immediate directory children to emulate
// inotify. That can follow unselected symlinks and hides directory writes when
// a symlink is replaced under the same name. Use raw directory notifications
// and one file vnode, opened through the pinned root. The watcher is still
// rebound on each replace, so the vnode is never the source of document data.
func openFilesystemWatch(root *os.Root, plan watchPlan) *filesystemWatch {
	queue, err := unix.Kqueue()
	if err != nil {
		return nil
	}
	unix.CloseOnExec(queue)
	reader, writer, err := os.Pipe()
	if err != nil {
		_ = unix.Close(queue)
		return nil
	}
	files := []*os.File{reader, writer}
	closeFiles := func() {
		for _, file := range files {
			_ = file.Close()
		}
		_ = unix.Close(queue)
	}
	ready := false
	defer func() {
		if !ready {
			closeFiles()
		}
	}()

	stopFD := int(reader.Fd())
	changes := make([]unix.Kevent_t, 1, len(plan.dirs)+2)
	unix.SetKevent(&changes[0], stopFD, unix.EVFILT_READ, unix.EV_ADD|unix.EV_CLEAR)
	names := make(map[int]string)
	add := func(name string, expected os.FileInfo) bool {
		file, err := root.OpenFile(name, os.O_RDONLY|unix.O_NONBLOCK, 0)
		if err != nil {
			return false
		}
		files = append(files, file)
		info, err := file.Stat()
		if err != nil || !os.SameFile(info, expected) {
			return false
		}
		fd := int(file.Fd())
		names[fd] = filepath.Join(root.Name(), name)
		var event unix.Kevent_t
		unix.SetKevent(&event, fd, unix.EVFILT_VNODE, unix.EV_ADD|unix.EV_CLEAR)
		event.Fflags = unix.NOTE_WRITE | unix.NOTE_ATTRIB | unix.NOTE_EXTEND | unix.NOTE_LINK |
			unix.NOTE_DELETE | unix.NOTE_RENAME | unix.NOTE_REVOKE
		changes = append(changes, event)
		return true
	}
	for name, info := range plan.dirs {
		if !add(name, info) {
			return nil
		}
	}
	if plan.file != "" && !add(plan.file, plan.info) {
		return nil
	}
	if _, err := unix.Kevent(queue, changes, nil, nil); err != nil {
		return nil
	}

	ready = true
	events := make(chan fsnotify.Event, 64)
	stop, done := make(chan struct{}), make(chan struct{})
	go func() {
		defer close(done)
		defer close(events)
		var batch [16]unix.Kevent_t
		for {
			count, err := unix.Kevent(queue, nil, batch[:], nil)
			if errors.Is(err, unix.EINTR) {
				continue
			}
			if err != nil {
				return
			}
			for _, event := range batch[:count] {
				fd := int(event.Ident)
				if fd == stopFD || event.Flags&unix.EV_ERROR != 0 || event.Fflags&unix.NOTE_REVOKE != 0 {
					return
				}
				name, ok := names[fd]
				if !ok {
					continue
				}
				op := fsnotify.Write
				if event.Fflags&unix.NOTE_DELETE != 0 {
					op |= fsnotify.Remove
				}
				if event.Fflags&unix.NOTE_RENAME != 0 {
					op |= fsnotify.Rename
				}
				select {
				case events <- fsnotify.Event{Name: name, Op: op}:
				case <-stop:
					return
				}
			}
		}
	}()
	return &filesystemWatch{events: events, close: func() {
		close(stop)
		_ = writer.Close() // Wake a blocked kevent with EOF on the pipe.
		<-done
		closeFiles()
	}}
}
