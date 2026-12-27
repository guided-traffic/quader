package app

import (
	"context"
	"errors"
	"log/slog"
	"testing"
	"testing/synctest"
	"time"
)

// TestR_AUTH_009_AWorkerRepeatsTheEndOfRemovedProviders: the worker ends what a removed login provider left once after its start, and
// not before the last live replica that lists the provider is gone.
func TestR_AUTH_009_AWorkerRepeatsTheEndOfRemovedProviders(t *testing.T) {
	const every = 15 * time.Second
	run := func(t *testing.T, elsewhere func(call int) ([]string, error), end func(call int) error) (calls, ends int, endedAfter time.Duration, stop func()) {
		t.Helper()
		started := time.Now()
		c := &removedProviders{
			every: every, log: slog.New(slog.DiscardHandler),
			elsewhere: func(context.Context) ([]string, error) { calls++; return elsewhere(calls) },
			end: func(context.Context) error {
				ends++
				if err := end(ends); err != nil {
					return err
				}
				endedAfter = time.Since(started)
				return nil
			},
		}
		if err := c.Start(context.Background()); err != nil {
			t.Fatal(err)
		}
		time.Sleep(10 * every)
		synctest.Wait()
		return calls, ends, endedAfter, func() { _ = c.Stop(context.Background()) }
	}
	ok := func(int) error { return nil }
	none := func(int) ([]string, error) { return nil, nil }

	t.Run("R-AUTH-009 with no replica that lists another provider it runs once, at the start", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			calls, ends, after, stop := run(t, none, ok)
			defer stop()
			if calls != 1 || ends != 1 || after != 0 {
				t.Fatalf("%d looks, %d ends, the end after %s", calls, ends, after)
			}
		})
	})
	t.Run("R-AUTH-009 it waits for the last replica that still lists the removed provider", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			_, ends, after, stop := run(t, func(call int) ([]string, error) {
				if call <= 3 {
					return []string{"corp"}, nil
				}
				return nil, nil
			}, ok)
			defer stop()
			if ends != 1 || after != 3*every {
				t.Fatalf("%d ends, the end after %s, want one after %s", ends, after, 3*every)
			}
		})
	})
	t.Run("R-AUTH-009 a failed look and a failed end are tried again", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			away := errors.New("the database is away")
			_, ends, after, stop := run(t, func(call int) ([]string, error) {
				if call == 1 {
					return nil, away
				}
				return nil, nil
			}, func(call int) error {
				if call == 1 {
					return away
				}
				return nil
			})
			defer stop()
			if ends != 2 || after != 2*every {
				t.Fatalf("%d ends, the last after %s", ends, after)
			}
		})
	})
	t.Run("R-AUTH-009 a stop ends the wait", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			_, ends, _, stop := run(t, func(int) ([]string, error) { return []string{"corp"}, nil }, ok)
			stop()
			if ends != 0 {
				t.Fatalf("%d ends while a replica lists the provider", ends)
			}
		})
	})
}
