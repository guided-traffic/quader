package httpserver

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/errs"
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
