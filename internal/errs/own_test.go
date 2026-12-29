package errs

import (
	"errors"
	"fmt"
	"testing"
	"time"
)

// TestR_ARCH_023_AnErrorOfOneRequestIsMarkedAndReadsAsBefore: the mark is found through every wrapping a format gives an error, and hides
// nothing of it: kind, code, status, Retry-After, cause, text and the classifiers. An error without it, nil included, has none.
// Microseconds.
func TestR_ARCH_023_AnErrorOfOneRequestIsMarkedAndReadsAsBefore(t *testing.T) {
	cause := errors.New("the object is gone")
	plain := E(Unavailable, CodeContentUnavailable, "No stored copy.", WithRetryAfter(time.Second), WithCause(cause))
	own := Own(plain)
	for what, err := range map[string]error{
		"the mark": own, "through %w": fmt.Errorf("a format: %w", own), "marked twice": Own(own),
		"through WithCause": E(UpstreamFailed, CodeUpstreamError, "Not one the client reads.", WithCause(own)),
	} {
		if !IsOwn(err) {
			t.Errorf("%s is not found", what)
		}
	}
	if e, ok := As(own); !ok || e != plain || KindOf(own) != Unavailable || own.Error() != plain.Error() {
		t.Errorf("the marked error reads %v", own)
	}
	if !ContentLost(own) || !IsMemberFailure(own) || !errors.Is(own, cause) {
		t.Error("the mark hides the error from a classifier")
	}
	if Own(nil) != nil || IsOwn(nil) || IsOwn(plain) || IsOwn(cause) {
		t.Error("an error nobody marked is one request's own")
	}
}
