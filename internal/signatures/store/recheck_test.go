package store

import (
	"context"
	"testing"

	"github.com/guided-traffic/quader/internal/meta"
)

// rechecked answers SignatureRecheckInvalid with the number of rows it made due.
type rechecked int64

func (r rechecked) SignatureRecheckInvalid(context.Context) (int64, error) { return int64(r), nil }

// TestR_SIG_016_AnInvalidVerdictMadeDueAgainWakesTheCheck: a write that takes an anchor's material away and makes invalid verdicts due
// again wakes the job signature-verify in its transaction, which alone takes a due row; one that made none due wakes nothing. Without the
// wake the verdict waited for the task's next scheduled run, five minutes at most. Unit, milliseconds.
func TestR_SIG_016_AnInvalidVerdictMadeDueAgainWakesTheCheck(t *testing.T) {
	for _, c := range []struct {
		due   rechecked
		wakes int
	}{{1, 1}, {0, 0}} {
		wakes := 0
		s := New(Options{Wake: func(context.Context, meta.Tx) error { wakes++; return nil }})
		if err := s.recheckInvalid(context.Background(), c.due, nil); err != nil {
			t.Fatal(err)
		}
		if wakes != c.wakes {
			t.Errorf("%d verdicts made due: %d wakes, want %d", c.due, wakes, c.wakes)
		}
	}
}
