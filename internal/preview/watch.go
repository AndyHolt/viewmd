package preview

import (
	"context"
	"sync"
)

// One worker per selected URL, not per tab. There is no event backlog: each
// stream compares the latest snapshot with the revision it last saw.
type documentWatches struct {
	follow  func(context.Context, string, *documentWatch)
	mu      sync.Mutex
	workers map[string]*documentWatch
	closed  bool
	wg      sync.WaitGroup
}

type watchState struct {
	revision string
	degraded bool
}

type documentWatch struct {
	refs   int // guarded by documentWatches.mu
	cancel context.CancelFunc
	done   chan struct{}

	mu      sync.Mutex
	state   watchState
	changed chan struct{}
	pending chan struct{}
	wake    chan struct{}
}

// Connections share a fresh check if they arrive before it starts. Until
// then they must not compare against a snapshot older than their page.
func (w *documentWatch) requestCheck() <-chan struct{} {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.pending == nil {
		w.pending = make(chan struct{})
		w.wake <- struct{}{}
	}
	return w.pending
}

func (w *documentWatch) beginCheck() chan struct{} {
	w.mu.Lock()
	defer w.mu.Unlock()
	select {
	case <-w.wake:
	default:
	}
	pending := w.pending
	w.pending = nil
	return pending
}

func (w *documentWatch) publish(state watchState) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if state != w.state {
		w.state = state
		close(w.changed)
		w.changed = make(chan struct{})
	}
}

func (w *documentWatch) snapshot() (watchState, <-chan struct{}) {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.state, w.changed
}

func (m *documentWatches) subscribe(name string) (*documentWatch, <-chan struct{}, func()) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.closed {
		return nil, nil, nil
	}
	if m.workers == nil {
		m.workers = make(map[string]*documentWatch)
	}
	w := m.workers[name]
	start := w == nil
	var ctx context.Context
	if start {
		var cancel context.CancelFunc
		ctx, cancel = context.WithCancel(context.Background())
		w = &documentWatch{cancel: cancel, changed: make(chan struct{}), done: make(chan struct{}), wake: make(chan struct{}, 1)}
		m.workers[name] = w
	}
	checked := w.requestCheck()
	if start {
		m.wg.Go(func() {
			defer close(w.done)
			m.follow(ctx, name, w)
		})
	}
	w.refs++
	return w, checked, func() {
		m.mu.Lock()
		defer m.mu.Unlock()
		w.refs--
		if w.refs == 0 {
			delete(m.workers, name)
			w.cancel()
		}
	}
}

func (m *documentWatches) close() {
	m.mu.Lock()
	m.closed = true
	for _, w := range m.workers {
		w.cancel()
	}
	m.mu.Unlock()
	m.wg.Wait()
}
