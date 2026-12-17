package httpserver

import (
	"encoding/json"
	"io"
	"net/http"
	"sync"
)

// SSE writes an answer as server-sent events, each flushed at once: a turn of the assistant (agent.md R-AGENT-002) and a connection
// test (api-and-ui.md R-UI-288). An answer is one stream, not a resumable one: no event has an id, and a cut answer is asked for again.
// Its methods are safe for concurrent use, so a keep-alive can write beside the events.
type SSE struct {
	mu sync.Mutex
	w  io.Writer
	rc *http.ResponseController
}

// NewSSE writes the answer's head (200 text/event-stream, no caching, no buffering at a proxy) and returns the writer.
func NewSSE(w http.ResponseWriter) *SSE {
	h := w.Header()
	h.Set("Content-Type", "text/event-stream")
	h.Set("Cache-Control", "no-store")
	h.Set("X-Accel-Buffering", "no")
	w.WriteHeader(http.StatusOK)
	s := &SSE{w: w, rc: http.NewResponseController(w)}
	_ = s.rc.Flush()
	return s
}

// Event writes one event: its name, and its data as one line of JSON.
func (s *SSE) Event(name string, data any) error {
	b, err := json.Marshal(data)
	if err != nil {
		return err
	}
	return s.write("event: " + name + "\ndata: " + string(b) + "\n\n")
}

// KeepAlive writes a comment, which a client ignores: bytes that keep a proxy in front of the server from cutting an answer that waits
// longer than its idle timeout (HAProxy's server timeout, 50 s by default).
func (s *SSE) KeepAlive() error { return s.write(": keep-alive\n\n") }

func (s *SSE) write(text string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, err := io.WriteString(s.w, text); err != nil {
		return err
	}
	return s.rc.Flush()
}
