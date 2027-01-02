package cache

import (
	"context"
	"fmt"
	"log/slog"
	"time"
)

// The bounds of a [FirstRead] whose fields are zero.
const (
	FirstReadPause  = time.Second
	FirstReadWithin = 30 * time.Second
)

// FirstRead reads what a replica decides with before it serves (architecture.md R-ARCH-018, Q-MAL-132200): a snapshot without a safe
// value of its own is read until a read succeeds, and the start fails when none does. What keeps the last value after it is the
// snapshot's own reload.
type FirstRead struct {
	// Pause is the time between two reads, Within the time for all of them; zero is FirstReadPause and FirstReadWithin.
	Pause, Within time.Duration
}

// Do calls read until it succeeds. It returns the error of the last read, which names what, once Within is over, and at once when ctx
// ends, which a shutdown during the start does.
func (f FirstRead) Do(ctx context.Context, log *slog.Logger, what string, read func(context.Context) error) error {
	pause, within := f.Pause, f.Within
	if pause <= 0 {
		pause = FirstReadPause
	}
	if within <= 0 {
		within = FirstReadWithin
	}
	rctx, cancel := context.WithTimeout(ctx, within)
	defer cancel()
	for {
		err := read(rctx)
		if err == nil {
			return nil
		}
		if rctx.Err() == nil {
			log.Warn("the replica does not serve before it has read "+what+"; it is read again", "error", err)
		}
		t := time.NewTimer(pause)
		select {
		case <-rctx.Done():
			t.Stop()
			if ctx.Err() != nil {
				return fmt.Errorf("the start ended before the replica had read %s: %w", what, ctx.Err())
			}
			return fmt.Errorf("the replica could not read %s within %s: %w", what, within, err)
		case <-t.C:
		}
	}
}
