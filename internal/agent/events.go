package agent

import (
	"encoding/json"
	"io"
	"net/http"
)

// Sink receives a turn's events in order (R-AGENT-002). An error ends the turn: the browser has gone.
type Sink interface {
	Event(name string, data any) error
}

// SSE writes events as server-sent events, each flushed at once. A turn is one answer, not a resumable stream: no event has an id,
// and a cut turn is sent again (Q-AGENT-27).
type SSE struct {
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
	if _, err := io.WriteString(s.w, "event: "+name+"\ndata: "); err != nil {
		return err
	}
	if _, err := s.w.Write(b); err != nil {
		return err
	}
	if _, err := io.WriteString(s.w, "\n\n"); err != nil {
		return err
	}
	return s.rc.Flush()
}
