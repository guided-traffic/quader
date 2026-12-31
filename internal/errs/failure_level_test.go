package errs

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// TestR_ARCH_023_TheEndOfARequestItsClientLeftIsNoError: the level of an answered failure. An error for what failed at Quader, debug where
// the client has left and the cancelled context is the cause, and no failure at all for a refusal and for an operation the server does not
// implement. A failure of another cause stays an error when nobody waits for the answer. Unit tier, microseconds, no data.
func TestR_ARCH_023_TheEndOfARequestItsClientLeftIsNoError(t *testing.T) {
	gone, leave := context.WithCancel(context.Background())
	leave()
	late, end := context.WithTimeout(context.Background(), 0)
	defer end()
	stage, stop := context.WithCancelCause(context.Background())
	stop(errors.New("the stage gave up"))
	cancelled, other := fmt.Errorf("the read: %w", context.Canceled), errors.New("the pool ran dry")
	for _, c := range []struct {
		name   string
		ctx    context.Context
		err    *Error
		level  slog.Level
		failed bool
	}{
		{"a failure a client waits for", context.Background(), E(Internal, CodeInternal, "", WithCause(other)), slog.LevelError, true},
		{"a dependency's failure a client waits for", context.Background(), E(Unavailable, CodeDatabaseUnavailable, "down", WithCause(cancelled)), slog.LevelError, true},
		{"the end of a request whose client left", gone, E(Internal, CodeInternal, "", WithCause(cancelled)), slog.LevelDebug, true},
		{"the same as a dependency's failure", gone, E(Unavailable, CodeDatabaseUnavailable, "down", WithCause(cancelled)), slog.LevelDebug, true},
		{"another failure of a request whose client left", gone, E(Internal, CodeInternal, "", WithCause(other)), slog.LevelError, true},
		{"the drain of a request whose client left", gone, E(Unavailable, CodeShuttingDown, "draining"), slog.LevelError, true},
		{"a request at its own deadline", late, E(Internal, CodeInternal, "", WithCause(cancelled)), slog.LevelError, true},
		{"a context a stage ended", stage, E(Internal, CodeInternal, "", WithCause(cancelled)), slog.LevelError, true},
		{"a refusal", gone, E(NotFound, CodeNotFound, "none", WithCause(cancelled)), slog.LevelDebug, false},
		{"an operation the server does not implement", context.Background(), E(NotImplemented, CodeNotImplemented, "none"), slog.LevelDebug, false},
	} {
		t.Run("R-ARCH-023 "+c.name, func(t *testing.T) {
			r := httptest.NewRequestWithContext(c.ctx, http.MethodGet, "/", nil)
			if level, failed := FailureLevel(r, c.err.Status(), c.err); level != c.level || failed != c.failed {
				t.Errorf("FailureLevel = %s, %v, want %s, %v", level, failed, c.level, c.failed)
			}
			var buf bytes.Buffer
			Write(httptest.NewRecorder(), r, c.err, "id", slog.New(slog.NewTextHandler(&buf, &slog.HandlerOptions{Level: slog.LevelDebug})))
			msg := "request rejected"
			if c.failed {
				msg = "request failed"
			}
			if line := buf.String(); strings.Count(line, "\n") != 1 || !strings.Contains(line, "level="+c.level.String()+" ") || !strings.Contains(line, msg) {
				t.Errorf("the line: %q, want one at %s: %s", line, c.level, msg)
			}
		})
	}
}
