package scrub

import (
	"context"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/blob"
	"github.com/guided-traffic/quader/internal/blob/blobtest"
)

// panicOnGet makes every read of the object of d panic.
func panicOnGet(s *blobtest.Store, d blob.Digest) {
	s.SetFault(func(op, key string) error {
		if op == "get" && key == blob.Key("quader", d) {
			panic("a defect of the read")
		}
		return nil
	})
}

// R-ARCH-028, R-STOR-027: a panic in the read of one copy counts that copy as an error and leaves it due, and the reader goes on, also
// after a look at a copy marked missing; a panic of the reader itself ends that connection with an error, the others go on. Unit tier,
// under 0.01 s, objects of 1 KiB.
func TestR_ARCH_028_APanicInTheReadOfACopyIsThatCopysError(t *testing.T) {
	ids := []string{"default", "secondary"}
	t.Run("a due copy", func(t *testing.T) {
		l, first := newLedger(), blobtest.New()
		bad := put(l, data(1024, 1), ids[:1], first)
		put(l, data(1024, 2), ids[:1], first)
		panicOnGet(first, bad)
		res, err := newScrubber(t, l, newClock(), connection("default", first, 50<<20)).Run(t.Context(), RunOptions{})
		if err != nil {
			t.Fatal(err)
		}
		if r := result(t, res, "default"); r.Read != 2 || r.Errors != 1 || r.Verified != 1 || r.Ended != EndedDone {
			t.Fatalf("default = %+v, want one copy as an error and one verified", r)
		}
		if _, damaged, _ := l.recorded(); len(damaged) != 0 {
			t.Errorf("damaged = %v, a panic is no evidence", damaged)
		}
	})
	t.Run("a copy marked missing", func(t *testing.T) {
		l, first := newLedger(), blobtest.New()
		gone := put(l, data(1024, 3), ids[:1], first)
		l.copies[gone][0].State, l.due["default"] = blob.CopyMissing, nil
		put(l, data(1024, 4), ids[:1], first)
		s := newScrubber(t, l, newClock(), connection("default", first, 50<<20))
		s.o.Ledger = onePage{l}
		panicOnGet(first, gone)
		res, err := s.Run(t.Context(), RunOptions{})
		if err != nil {
			t.Fatal(err)
		}
		if r := result(t, res, "default"); r.MissingLooked != 0 || r.Verified != 1 || r.Ended != EndedDone {
			t.Fatalf("default = %+v, want the look not counted and the due copy verified", r)
		}
	})
	t.Run("the reader itself", func(t *testing.T) {
		l, first, second := newLedger(), blobtest.New(), blobtest.New()
		put(l, data(1024, 5), ids, first, second)
		s := newScrubber(t, l, newClock(), connection("default", first, 50<<20), connection("secondary", second, 50<<20))
		s.o.Ledger = panickingDue{l}
		res, err := s.Run(t.Context(), RunOptions{})
		if err == nil {
			t.Fatal("the run reads as whole although a reader ended with a panic")
		}
		if r := result(t, res, "default"); r.Ended != EndedError || r.Error == "" {
			t.Errorf("default = %+v, want it ended with an error", r)
		}
		if r := result(t, res, "secondary"); r.Ended != EndedDone || r.Verified != 1 {
			t.Errorf("secondary = %+v, want it read whole", r)
		}
	})
}

// R-ARCH-028, R-STOR-027: a panic in the recheck of one copy leaves that copy as it is; the others are read. Unit tier, under 0.01 s,
// objects of 1 KiB.
func TestR_ARCH_028_APanicInARecheckLeavesTheCopy(t *testing.T) {
	l, first, second := newLedger(), blobtest.New(), blobtest.New()
	d := put(l, data(1024, 6), []string{"default", "secondary"}, first, second)
	second.Set(blob.Key("quader", d), data(1024, 7), time.Now())
	panicOnGet(first, d)
	copies, err := newScrubber(t, l, newClock(), connection("default", first, 50<<20), connection("secondary", second, 50<<20)).Recheck(t.Context(), d)
	if err != nil || len(copies) != 2 || copies[0].State != blob.CopyPresent || copies[1].State != blob.CopyCorrupt {
		t.Fatalf("%+v, %v; want the first copy as it was and the second corrupt", copies, err)
	}
}

// onePage hands out each missing copy once, as the database does for a page after the last digest.
type onePage struct{ *fakeLedger }

func (l onePage) Missing(ctx context.Context, conn string, every time.Duration, after blob.Digest, first bool, limit int) ([]Gone, error) {
	if !first {
		return nil, nil
	}
	return l.fakeLedger.Missing(ctx, conn, every, after, first, limit)
}

// panickingDue panics where the reader of the connection default asks for its due copies.
type panickingDue struct{ *fakeLedger }

func (l panickingDue) Due(ctx context.Context, conn string, period time.Duration, cur Cursor, limit int) ([]Due, Cursor, error) {
	if conn == "default" {
		panic("a defect of the reader")
	}
	return l.fakeLedger.Due(ctx, conn, period, cur, limit)
}
