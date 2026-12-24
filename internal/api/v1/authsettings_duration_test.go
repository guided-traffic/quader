package v1

import (
	"math"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/config"
)

// TestR_AUTH_040_ALifetimeOfAnyNumberOfSecondsStaysOutsideItsBounds: a number of seconds whose product with a second wraps is no
// lifetime inside the bounds, so the settings refuse it like any other above or below them. Unit, microseconds.
func TestR_AUTH_040_ALifetimeOfAnyNumberOfSecondsStaysOutsideItsBounds(t *testing.T) {
	if duration(nil) != nil {
		t.Error("a member that is not sent is a value")
	}
	n := 300
	if d := duration(&n); *d != 300*time.Second {
		t.Errorf("300 seconds: %s", *d)
	}
	for _, n := range []int{18446744374, math.MaxInt} {
		if d := duration(&n); *d <= config.MaxTokenLifetime {
			t.Errorf("%d seconds: %s", n, *d)
		}
	}
	for _, n := range []int{-1, -18446744074, math.MinInt} {
		if d := duration(&n); *d >= time.Minute {
			t.Errorf("%d seconds: %s", n, *d)
		}
	}
}
