package panics

import (
	"bytes"
	"errors"
	"log/slog"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"
)

// R-ARCH-028: a panic off a request's goroutine is an error that names the work, logged with its stack; the process goes on. Unit tier,
// microseconds, no data.
func TestR_ARCH_028_APanicOffTheRequestsGoroutineIsContained(t *testing.T) {
	t.Run("R-ARCH-028 Contain returns a panic as an error that names the work, never the value, and logs it with its stack", func(t *testing.T) {
		var buf bytes.Buffer
		log := slog.New(slog.NewTextHandler(&buf, nil))
		err := Contain(log, "a test's work", func() { panic("boom") })
		var pe *Error
		if !errors.As(err, &pe) || err.Error() != "panic in a test's work" {
			t.Fatalf("err = %v, want the contained panic of the work", err)
		}
		out := buf.String()
		for _, want := range []string{"panic in a test's work", "panic=boom", "stack=", "panics_test.go"} {
			if !strings.Contains(out, want) {
				t.Errorf("the log lacks %q:\n%s", want, out)
			}
		}
	})
	t.Run("R-ARCH-028 Contain returns nil when the work returns", func(t *testing.T) {
		if err := Contain(nil, "a test's work", func() {}); err != nil {
			t.Fatal(err)
		}
	})
	t.Run("R-ARCH-028 Try returns the work's own error, and its panic as Contain does", func(t *testing.T) {
		own := errors.New("the work's own")
		if err := Try(nil, "a test's work", func() error { return own }); !errors.Is(err, own) {
			t.Fatalf("err = %v, want the work's own", err)
		}
		var pe *Error
		if err := Try(nil, "a test's work", func() error { panic("boom") }); !errors.As(err, &pe) {
			t.Fatalf("err = %v, want the contained panic", err)
		}
	})
	t.Run("R-ARCH-028 Go hands the panic to then after the work's own defers ran, and an abort of a handler is contained too", func(t *testing.T) {
		var deferred atomic.Bool
		got := make(chan error, 1)
		Go(nil, "a test's work", func() {
			defer deferred.Store(true)
			panic(http.ErrAbortHandler)
		}, func(err error) {
			if !deferred.Load() {
				t.Error("then ran before the work's deferred calls")
			}
			got <- err
		})
		if err := <-got; err == nil || errors.Is(err, http.ErrAbortHandler) {
			t.Fatalf("then got %v, want the contained panic", err)
		}
	})
	t.Run("R-ARCH-028 Go calls then with nil when the work returns", func(t *testing.T) {
		got := make(chan error, 1)
		Go(nil, "a test's work", func() {}, func(err error) { got <- err })
		if err := <-got; err != nil {
			t.Fatal(err)
		}
	})
}
