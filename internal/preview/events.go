package preview

import (
	"crypto/sha256"
	"encoding/hex"
	"io"
	"net/http"
	"time"
)

func (h viewHandler) documentEvents(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("document")
	if _, ok := h.documentLocation(name); !ok {
		http.NotFound(w, r)
		return
	}
	if !h.localOrigin(r) {
		http.Error(w, "event requests must be same-origin", http.StatusForbidden)
		return
	}
	revision := r.URL.Query().Get("revision")
	if !validRevision(revision) {
		http.Error(w, "a document revision is required", http.StatusBadRequest)
		return
	}
	if r.Method == http.MethodHead {
		w.Header().Set("Content-Type", "text/event-stream; charset=utf-8")
		return
	}
	watch, checked, unsubscribe := h.watches.subscribe(name)
	if watch == nil {
		http.Error(w, "preview is shutting down", http.StatusServiceUnavailable)
		return
	}
	defer unsubscribe()

	w.Header().Set("Content-Type", "text/event-stream; charset=utf-8")
	response := http.NewResponseController(w)
	if !writeEvent(w, response, ": connected\n\n") {
		return
	}
	var lastStatus string
	heartbeat := time.NewTicker(15 * time.Second)
	defer heartbeat.Stop()
	for {
		var state watchState
		var changed <-chan struct{}
		if checked == nil {
			state, changed = watch.snapshot()
		}
		if state.revision != "" {
			if revision != state.revision {
				if !writeEvent(w, response, "event: revision\ndata: "+state.revision+"\n\n") {
					return
				}
				revision = state.revision
			}
			status := "watching"
			if state.degraded {
				status = "degraded"
			}
			if status != lastStatus {
				if !writeEvent(w, response, "event: watch\ndata: "+status+"\n\n") {
					return
				}
				lastStatus = status
			}
		}
		select {
		case <-r.Context().Done():
			return
		case <-watch.done:
			return
		case <-checked:
			checked = nil
		case <-changed:
		case <-heartbeat.C:
			if !writeEvent(w, response, ": heartbeat\n\n") {
				return
			}
		}
	}
}

func validRevision(revision string) bool {
	if revision == unavailableRevision {
		return true
	}
	var sum [sha256.Size]byte
	if len(revision) != hex.EncodedLen(len(sum)) {
		return false
	}
	_, err := hex.Decode(sum[:], []byte(revision))
	return err == nil
}

func writeEvent(w http.ResponseWriter, response *http.ResponseController, frame string) bool {
	// Bound each write to a slow client, not the stream's lifetime.
	_ = response.SetWriteDeadline(time.Now().Add(5 * time.Second))
	_, err := io.WriteString(w, frame)
	if err != nil || response.Flush() != nil {
		return false
	}
	_ = response.SetWriteDeadline(time.Time{})
	return true
}
