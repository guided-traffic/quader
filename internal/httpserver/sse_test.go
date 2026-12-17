package httpserver

import (
	"context"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"
)

// lockedWriter is a ResponseWriter whose body may be read while the keep-alive writes to it.
type lockedWriter struct {
	mu     sync.Mutex
	header http.Header
	body   strings.Builder
}

func (w *lockedWriter) Header() http.Header { return w.header }
func (w *lockedWriter) WriteHeader(int)     {}
func (w *lockedWriter) Flush()              {}

func (w *lockedWriter) Write(p []byte) (int, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.body.Write(p)
}

func (w *lockedWriter) String() string {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.body.String()
}

func TestR_AGENT_002_R_UI_288_AStreamWritesKeepAlivesWhileItsWorkIsSilent(t *testing.T) {
	const every = 2 * time.Millisecond
	const keepAlive = ": keep-alive\n\n"

	t.Run("R-AGENT-002 a model silent before its first token: keep-alives stand before the first event", func(t *testing.T) {
		w := &lockedWriter{header: http.Header{}}
		s := NewSSE(w)
		s.KeepAliveDuring(context.Background(), every, func(ctx context.Context) {
			// The model says nothing until the stream has kept the connection alive twice.
			deadline := time.Now().Add(5 * time.Second)
			for strings.Count(w.String(), keepAlive) < 2 {
				if time.Now().After(deadline) {
					t.Errorf("no keep-alive while the work was silent: %q", w.String())
					return
				}
				time.Sleep(every)
			}
			if err := s.Event("text", map[string]string{"text": "Hello"}); err != nil {
				t.Error(err)
			}
		})
		body := w.String()
		if !strings.HasPrefix(body, keepAlive+keepAlive) || !strings.Contains(body, "event: text\n") {
			t.Fatalf("want two keep-alives, then the event: %q", body)
		}
	})

	t.Run("R-UI-288 nothing is written once the work has returned", func(t *testing.T) {
		w := &lockedWriter{header: http.Header{}}
		s := NewSSE(w)
		s.KeepAliveDuring(context.Background(), every, func(context.Context) { time.Sleep(5 * every) })
		after := w.String()
		time.Sleep(10 * every)
		if got := w.String(); got != after {
			t.Fatalf("written after the work returned: %q", strings.TrimPrefix(got, after))
		}
	})
}
