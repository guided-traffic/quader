package httpserver

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"sync"
	"time"

	"github.com/guided-traffic/quader/internal/panics"
)

// KeepAliveEvery is how often a stream that waits writes a keep-alive: well below the 50 s HAProxy's server timeout gives a silent
// answer by default, so neither a model that is silent before its first token nor a connection test's slow stage is cut.
const KeepAliveEvery = 15 * time.Second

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

// KeepAliveDuring runs fn and writes a keep-alive every `every` while it runs; it returns once fn has and the keep-alive has ended, so
// nothing is written after the handler returns. A write that fails ends the keep-alive; fn learns of a gone client from its context.
func (s *SSE) KeepAliveDuring(ctx context.Context, every time.Duration, fn func(ctx context.Context)) {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	stopped := make(chan struct{})
	panics.Go(Logger(ctx), "an event stream's keep-alive", func() {
		t := time.NewTicker(every)
		defer t.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-t.C:
				if s.KeepAlive() != nil {
					return
				}
			}
		}
	}, func(error) { close(stopped) })
	fn(ctx)
	cancel()
	<-stopped
}

func (s *SSE) write(text string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, err := io.WriteString(s.w, text); err != nil {
		return err
	}
	return s.rc.Flush()
}
