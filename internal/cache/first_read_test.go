package cache

import (
	"context"
	"errors"
	"log/slog"
	"strings"
	"testing"
	"testing/synctest"
	"time"
)

// TestR_ARCH_018_TheFirstReadIsTriedUntilItsBound: a read that fails is tried again after the pause, its success ends the wait, one that
// never succeeds ends in an error that names what was read once the bound is over, and the end of the start ends it at once. On the test's
// own clock.
func TestR_ARCH_018_TheFirstReadIsTriedUntilItsBound(t *testing.T) {
	log, away := slog.New(slog.DiscardHandler), errors.New("the database does not answer")
	synctest.Test(t, func(t *testing.T) {
		begin, calls := time.Now(), 0
		err := FirstRead{}.Do(t.Context(), log, "the switch", func(context.Context) error {
			if calls++; calls < 3 {
				return away
			}
			return nil
		})
		if took := time.Since(begin); err != nil || calls != 3 || took != 2*FirstReadPause {
			t.Errorf("a third read that succeeds: %v after %d reads and %s", err, calls, took)
		}

		begin = time.Now()
		err = FirstRead{Pause: time.Second, Within: 5500 * time.Millisecond}.Do(t.Context(), log, "the switch", func(context.Context) error { return away })
		if took := time.Since(begin); !errors.Is(err, away) || !strings.Contains(err.Error(), "the switch") || took != 5500*time.Millisecond {
			t.Errorf("reads that never succeed: %v after %s", err, took)
		}

		ctx, cancel := context.WithCancel(t.Context())
		begin = time.Now()
		err = FirstRead{}.Do(ctx, log, "the switch", func(context.Context) error { cancel(); return away })
		if took := time.Since(begin); !errors.Is(err, context.Canceled) || took != 0 {
			t.Errorf("a shutdown during the start: %v after %s", err, took)
		}
	})
}
