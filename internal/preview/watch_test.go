package preview

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/fsnotify/fsnotify"
)

func TestDocumentWatchCoalescesChecksAndPublishesChanges(t *testing.T) {
	w := documentWatch{wake: make(chan struct{}, 1), changed: make(chan struct{})}
	first, second := w.requestCheck(), w.requestCheck()
	if first != second || w.beginCheck() != first {
		t.Fatal("checks requested before work starts should be shared")
	}
	third := w.requestCheck()
	if third == first || w.beginCheck() != third {
		t.Fatal("a new subscriber must not reuse a check already in progress")
	}

	_, changed := w.snapshot()
	initial := watchState{revision: "initial"}
	w.publish(initial)
	await(t, changed)
	state, changed := w.snapshot()
	if state != initial {
		t.Fatalf("snapshot = %+v, want %+v", state, initial)
	}
	w.publish(initial)
	select {
	case <-changed:
		t.Fatal("identical revision and health woke streams")
	default:
	}
	degraded := initial
	degraded.degraded = true
	w.publish(degraded)
	await(t, changed)
}

func TestWatcherWaitRequiresRebindAfterOverflowOrClose(t *testing.T) {
	events := make(chan fsnotify.Event)
	failures := make(chan error, 1)
	w := filesystemWatch{events: events, errors: failures}
	failures <- fsnotify.ErrEventOverflow
	ctx, cancel := context.WithTimeout(t.Context(), watchRetry)
	defer cancel()
	if w.wait(ctx, nil, t.TempDir(), watchPlan{}) {
		t.Fatal("overflow didn't invalidate the watch")
	}
	close(events)
	if w.wait(ctx, nil, t.TempDir(), watchPlan{}) {
		t.Fatal("closed backend didn't invalidate the watch")
	}
}

func TestWatchPlanStaysInsideRoot(t *testing.T) {
	root, outside := t.TempDir(), t.TempDir()
	external := writeDoc(t, outside, "nested/notes.md", "# Outside\n")
	createSymlink(t, external, filepath.Join(root, "selected.md"))
	source, err := Resolve(root)
	if err != nil {
		t.Fatal(err)
	}
	pinned, err := os.OpenRoot(source.Root())
	if err != nil {
		t.Fatal(err)
	}
	defer pinned.Close()
	h, _, err := prepareView(t.Context(), pinned, source)
	if err != nil {
		t.Fatal(err)
	}
	plan, ok := h.planWatch("selected.md")
	if !ok || len(plan.dirs) != 1 || plan.dirs["."] == nil || plan.file != "" || len(plan.entries) != 1 {
		t.Fatalf("expected only the named link's parent, got %+v", plan)
	}
}
