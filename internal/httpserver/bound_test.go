package httpserver

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/observability"
)

// TestR_API_017_ASlowHandlerIsCutOffAtItsBound: a synchronous handler that has not answered within its bound gets 503
// handler_timeout at the bound, its context ends with ErrHandlerTimeout, and what it writes after the cut is dropped. An exempt
// stream runs past the bound, and an answer whose status line left before the bound is not cut. Unit, about 0.2 s (three bounds of
// 40 ms and the waits behind them), no data.
func TestR_API_017_ASlowHandlerIsCutOffAtItsBound(t *testing.T) {
	const bound = 40 * time.Millisecond
	t.Run("R-API-017 a handler that waits past its bound is answered 503 handler_timeout", func(t *testing.T) {
		cause := make(chan error, 1)
		late := make(chan error, 1)
		h := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("X-Late", "yes")
			<-r.Context().Done()
			cause <- context.Cause(r.Context())
			_, err := w.Write([]byte("late"))
			late <- err
		})
		rec := httptest.NewRecorder()
		start := time.Now()
		Bound(h, bound, nil).ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/v1/slow", strings.NewReader("{}")))
		if took := time.Since(start); took > 20*bound {
			t.Fatalf("answered after %s", took)
		}
		var p struct {
			Code string `json:"code"`
		}
		_ = json.Unmarshal(rec.Body.Bytes(), &p)
		if rec.Code != http.StatusServiceUnavailable || p.Code != errs.CodeHandlerTimeout || rec.Header().Get("X-Late") != "" {
			t.Fatalf("status %d, code %q, X-Late %q", rec.Code, p.Code, rec.Header().Get("X-Late"))
		}
		if err := <-cause; !errors.Is(err, ErrHandlerTimeout) {
			t.Fatalf("the handler's context ended with %v", err)
		}
		if err := <-late; !errors.Is(err, ErrHandlerTimeout) || strings.Contains(rec.Body.String(), "late") {
			t.Fatalf("a write after the cut returned %v", err)
		}
	})
	t.Run("R-API-017 an exempt stream runs past the bound", func(t *testing.T) {
		h := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			time.Sleep(3 * bound)
			_, _ = w.Write([]byte("data: done\n\n"))
		})
		rec := httptest.NewRecorder()
		Bound(h, bound, func(*http.Request) bool { return true }).ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/v1/stream", nil))
		if rec.Code != http.StatusOK || rec.Body.String() != "data: done\n\n" {
			t.Fatalf("status %d, body %q", rec.Code, rec.Body.String())
		}
	})
	t.Run("R-API-017 an answer that started before the bound is not cut", func(t *testing.T) {
		h := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusOK)
			time.Sleep(3 * bound)
			_, _ = w.Write([]byte(`{"ok":true}`))
		})
		rec := httptest.NewRecorder()
		Bound(h, bound, nil).ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/v1/started", nil))
		if rec.Code != http.StatusOK || rec.Body.String() != `{"ok":true}` || rec.Header().Get("Content-Type") != "application/json" {
			t.Fatalf("status %d, body %q", rec.Code, rec.Body.String())
		}
	})
}

// TestR_API_017_ABoundedHandlersPanicReachesTheChain: a panic of a bounded handler is raised again on the request's goroutine, where
// the chain's recovery answers it; http.ErrAbortHandler as it is, so the connection is aborted. Unit, microseconds, no data.
func TestR_API_017_ABoundedHandlersPanicReachesTheChain(t *testing.T) {
	for name, v := range map[string]any{"a value": "boom", "the abort": http.ErrAbortHandler} {
		t.Run("R-API-017 "+name, func(t *testing.T) {
			h := Bound(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { panic(v) }), time.Minute, nil)
			defer func() {
				rec := recover()
				switch want := v.(type) {
				case error:
					if err, ok := rec.(error); !ok || !errors.Is(err, want) {
						t.Fatalf("recovered %v, want the abort itself", rec)
					}
				default:
					hp, ok := rec.(handlerPanic)
					if !ok || hp.value != want || !strings.Contains(hp.String(), "boom") {
						t.Fatalf("recovered %#v", rec)
					}
				}
			}()
			h.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/api/v1/panic", nil))
			t.Fatal("no panic reached the request's goroutine")
		})
	}
}

// TestR_API_017_ABoundedHandlerReadsItsCutFromItsContext: a bounded handler reads the time of its cut from its context, so that a
// wait of its own ends before it (R-DEB-014, Q-DEB-167); an exempt handler reads none. Unit, microseconds, no data.
func TestR_API_017_ABoundedHandlerReadsItsCutFromItsContext(t *testing.T) {
	const bound = time.Minute
	read := func(exempt bool) (time.Time, bool) {
		var cut time.Time
		var ok bool
		h := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			cut, ok = BoundDeadline(r.Context())
			w.WriteHeader(http.StatusNoContent)
		})
		Bound(h, bound, func(*http.Request) bool { return exempt }).ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/api/v1/x", nil))
		return cut, ok
	}
	before := time.Now()
	cut, ok := read(false)
	if !ok || cut.Before(before.Add(bound)) || cut.After(time.Now().Add(bound)) {
		t.Errorf("a bounded handler read the cut %v (%v), want about now + %s", cut, ok, bound)
	}
	if _, ok := read(true); ok {
		t.Error("an exempt handler read a cut")
	}
}

// TestR_API_017_ACutIsOneFailureInTheLog: the cut of a handler is one line at Error, the 503 the client got; the error the handler ends
// with after it is a line at Debug that says where it waited. A handler that answers in time logs its failure at Error.
func TestR_API_017_ACutIsOneFailureInTheLog(t *testing.T) {
	type line struct{ Level, Msg, Code, Op, Cause string }
	serve := func(h http.HandlerFunc, bound time.Duration) (int, []line) {
		var buf bytes.Buffer
		log := slog.New(slog.NewJSONHandler(&buf, &slog.HandlerOptions{Level: slog.LevelDebug}))
		ended := make(chan struct{})
		r := httptest.NewRequest(http.MethodGet, "/api/v1/slow", nil)
		r = r.WithContext(observability.ContextWithLogger(r.Context(), log))
		rec := httptest.NewRecorder()
		Bound(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			defer close(ended)
			h(w, r)
		}), bound, nil).ServeHTTP(rec, r)
		<-ended
		var lines []line
		for dec := json.NewDecoder(&buf); dec.More(); {
			var l line
			if err := dec.Decode(&l); err != nil {
				t.Fatal(err)
			}
			lines = append(lines, l)
		}
		slices.SortFunc(lines, func(a, b line) int { return strings.Compare(b.Level, a.Level) }) // the cut and the handler race for the log
		return rec.Code, lines
	}
	fails := func(w http.ResponseWriter, r *http.Request) {
		Problem(w, r, errs.Wrap(errors.New("the wait for a row ended"), "tokens.List"))
	}
	status, lines := serve(func(w http.ResponseWriter, r *http.Request) {
		<-r.Context().Done()
		fails(w, r)
	}, 20*time.Millisecond)
	if status != http.StatusServiceUnavailable || len(lines) != 2 || lines[0].Level != "ERROR" || lines[0].Code != errs.CodeHandlerTimeout {
		t.Fatalf("status %d, log %+v", status, lines)
	}
	if want := (line{"DEBUG", "the handler ended after its bound", errs.CodeInternal, "tokens.List", "the wait for a row ended"}); lines[1] != want {
		t.Fatalf("the handler's own end is logged as %+v, want %+v", lines[1], want)
	}
	status, lines = serve(fails, time.Minute)
	if status != http.StatusInternalServerError || len(lines) != 1 || lines[0].Level != "ERROR" || lines[0].Msg != "request failed" {
		t.Fatalf("status %d, log %+v", status, lines)
	}
}
