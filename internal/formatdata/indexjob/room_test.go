package indexjob_test

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/blob"
	"github.com/guided-traffic/quader/internal/formatdata/indexjob"
	"github.com/guided-traffic/quader/internal/formatdata/indexjob/indexjobtest"
	"github.com/guided-traffic/quader/internal/formats/indexbuild"
	"github.com/guided-traffic/quader/internal/items"
	"github.com/guided-traffic/quader/internal/repository"
)

// buildOf is a build that writes one file of 1 KiB into the port's spool and publishes it, as the builds of the formats do.
func buildOf(port *indexjobtest.Port) func() (string, error) {
	return func() (string, error) {
		spools := indexjob.NewSpools(port, nil)
		defer spools.Close()
		f := spools.File(context.Background())
		if _, err := f.Write(make([]byte, 1<<10)); err != nil {
			return indexbuild.OutcomeFailed, err
		}
		body, err := f.Finish()
		if err != nil {
			return indexbuild.OutcomeFailed, fmt.Errorf("the index: %w", err)
		}
		file := indexjob.GeneratedSpooled("Packages", body, "text/plain", time.Unix(0, 0))
		return indexbuild.OutcomePublished, port.Publish(context.Background(), items.RepoRef{}, []items.GeneratedFile{file}, []repository.Cleaned{}, nil)
	}
}

// TestR_REPO_081_ABuildThatFindsNoRoomWaitsForIt: a build the spool refuses for want of room has given its files back, waits and builds
// again, twice as long each time; after the last wait it ends with spool_busy, and the next unit of the same job does not wait again. Unit
// tier, files of 1 KiB, a sleep that only counts.
func TestR_REPO_081_ABuildThatFindsNoRoomWaitsForIt(t *testing.T) {
	all := []time.Duration{15 * time.Second, 30 * time.Second, time.Minute, 2 * time.Minute, 4 * time.Minute}
	for _, c := range []struct {
		name    string
		refused int
		waits   []time.Duration
		outcome string
	}{
		{"room at once", 0, nil, indexbuild.OutcomePublished},
		{"room after two refusals", 2, all[:2], indexbuild.OutcomePublished},
		{"no room", 100, all, indexbuild.OutcomeFailed},
	} {
		port := indexjobtest.New(t)
		port.SpoolErr = func(n int) error {
			if n <= c.refused {
				return blob.ErrSpoolFull
			}
			return nil
		}
		var waits []time.Duration
		room := indexjob.NewRoom(nil, func(_ context.Context, d time.Duration) error {
			port.Empty(c.name + ", while it waits")
			waits = append(waits, d)
			return nil
		})
		outcome, err := room.Build(context.Background(), buildOf(port))
		if outcome != c.outcome || (err == nil) != (c.outcome == indexbuild.OutcomePublished) || !slices.Equal(waits, c.waits) {
			t.Errorf("%s: %s, %v, after the waits %v; want %s after %v", c.name, outcome, err, waits, c.outcome, c.waits)
		}
		if err != nil {
			if got := indexjob.Reason(err); got != indexjob.ReasonSpoolBusy {
				t.Errorf("%s: the reason is %s", c.name, got)
			}
			if _, err := room.Build(context.Background(), buildOf(port)); err == nil || len(waits) != len(all) {
				t.Errorf("%s: the next unit of the job: %v after %d waits, want its failure and no wait of its own", c.name, err, len(waits)-len(all))
			}
		}
		port.Empty(c.name)
	}
}

// TestR_REPO_081_OneBuildOfAReplicaWaitsForRoom: while a build waits, a second one that finds no room ends at once with spool_busy, so it
// keeps no further slot of the queue; when the first is done, the next may wait. A wait the job ends is the job's interruption. Unit tier.
func TestR_REPO_081_OneBuildOfAReplicaWaitsForRoom(t *testing.T) {
	full := indexjobtest.New(t)
	full.SpoolErr = func(int) error { return blob.ErrSpoolFull }
	counting := func(waits *int) func(context.Context, time.Duration) error {
		return func(context.Context, time.Duration) error { *waits++; return nil }
	}
	var first, second int
	waiting := indexjob.NewRoom(nil, func(ctx context.Context, d time.Duration) error {
		if _, err := indexjob.NewRoom(nil, counting(&second)).Build(ctx, buildOf(full)); indexjob.Reason(err) != indexjob.ReasonSpoolBusy || second != 0 {
			t.Errorf("a second build beside one that waits: %v after %d waits, want spool_busy at once", err, second)
		}
		return counting(&first)(ctx, d)
	})
	if _, err := waiting.Build(context.Background(), buildOf(full)); err == nil || first != 5 {
		t.Errorf("the build that waits: %v after %d waits", err, first)
	}
	if _, err := indexjob.NewRoom(nil, counting(&second)).Build(context.Background(), buildOf(full)); err == nil || second != 5 {
		t.Errorf("a build after it: %v after %d waits", err, second)
	}

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := indexjob.NewRoom(nil, indexjob.Sleep).Build(ctx, buildOf(full)); !errors.Is(err, context.Canceled) || indexjob.Reason(err) != "interrupted" {
		t.Errorf("a wait the job ends: %v", err)
	}
}

// TestR_REPO_081_AnIndexLargerThanTheSpoolDoesNotWait: a file above the whole spool, which no wait changes, ends the build at once with a
// reason of its own, as any other error does with its own. Unit tier.
func TestR_REPO_081_AnIndexLargerThanTheSpoolDoesNotWait(t *testing.T) {
	for _, c := range []struct {
		err    error
		reason string
	}{{blob.ErrBeyondSpool, indexjob.ReasonSpoolTooSmall}, {errors.New("the store is down"), "build_error"}} {
		port := indexjobtest.New(t)
		port.SpoolErr = func(int) error { return c.err }
		room := indexjob.NewRoom(nil, func(context.Context, time.Duration) error { t.Errorf("%v: the build waits", c.err); return nil })
		if _, err := room.Build(context.Background(), buildOf(port)); indexjob.Reason(err) != c.reason {
			t.Errorf("%v: the reason is %s, want %s", c.err, indexjob.Reason(err), c.reason)
		}
	}
}
