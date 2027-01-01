package indexjob

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"github.com/guided-traffic/quader/internal/blob"
	"github.com/guided-traffic/quader/internal/workmem"
)

// The reasons of a build the replica's spool had no room for (storage.md R-STOR-114): busy when others held it, or the index's files
// together are larger than it; too small when one file is larger than all of it, which no wait changes.
const (
	ReasonSpoolBusy     = "spool_busy"
	ReasonSpoolTooSmall = "spool_too_small"
)

// roomWaits is the waits of a job for room, each twice the one before: every new try renders the index again and takes room until it is
// refused. Together they stay below [Timeout].
func roomWaits() []time.Duration {
	return []time.Duration{15 * time.Second, 30 * time.Second, time.Minute, 2 * time.Minute, 4 * time.Minute}
}

// roomWaiter is held by the one build of the replica that waits for room, so the other slots of the queue index stay free for builds that
// need little of it.
var roomWaiter = make(chan struct{}, 1)

// Room is the wait of one job for room in the replica's spool, which its units share: a job waits roomWaits at the most, however many
// units it builds. One goroutine uses it.
type Room struct {
	log   *slog.Logger
	sleep func(ctx context.Context, d time.Duration) error
	waits []time.Duration
}

// NewRoom is the wait of a job; log may be nil, sleep is [Sleep] but in a unit test.
func NewRoom(log *slog.Logger, sleep func(ctx context.Context, d time.Duration) error) *Room {
	return &Room{log: log, sleep: sleep, waits: roomWaits()}
}

// Build runs build, which builds one unit and returns its outcome. A build the spool refused for want of room ([blob.ErrSpoolFull]) has
// closed its [Spools], so it holds none while this waits, and is run again after each wait that is left. It returns the last run's error when
// no wait is left, and at once while another build of the replica waits.
func (r *Room) Build(ctx context.Context, build func() (outcome string, err error)) (string, error) {
	waiting := false
	for {
		outcome, err := build()
		if !errors.Is(err, blob.ErrSpoolFull) || len(r.waits) == 0 {
			return outcome, err
		}
		if !waiting {
			select {
			case roomWaiter <- struct{}{}:
				waiting = true
				defer func() { <-roomWaiter }()
			default:
				return outcome, err
			}
		}
		workmem.Last(ctx).Release() // what the run read last
		wait := r.waits[0]
		r.waits = r.waits[1:]
		if r.log != nil {
			r.log.Info("an index build found no temporary room and waits", "wait", wait, "error", err)
		}
		if err := r.sleep(ctx, wait); err != nil {
			return outcome, err
		}
	}
}
