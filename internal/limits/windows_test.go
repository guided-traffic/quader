package limits

import (
	"context"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/qname"
)

// download runs one download of n cached bytes for the address through the engine's check before a download starts, and flushes
// what it counted; it answers the check's refusal.
func (r *rig) download(t *testing.T, addr string, n int) error {
	t.Helper()
	ctx := context.Background()
	c := r.e.Begin(anonCaller(addr), qname.Repo{})
	if err := r.e.Admit(ctx, c); err != nil {
		r.e.Finish(c)
		return err
	}
	c.AddCached(n)
	r.e.Finish(c)
	r.e.Flush(ctx)
	return nil
}

// TestR_LIM_018_TheHourAndTheDayRollByTheTwoWindowEstimate: the byte windows of an hour and of a day are rolling, estimated as
// previous × (1 − elapsed ÷ W) + current against the limit, with W 3,600 s and 86,400 s and the windows' boundaries at multiples of W
// since the Unix epoch (R-LIM-018, Q-LIM-11). The clock is the rig's, counters in memory, payloads are numbers.
func TestR_LIM_018_TheHourAndTheDayRollByTheTwoWindowEstimate(t *testing.T) {
	t.Run("R-LIM-018 the hour: what the last hour took weighs by the part of it that is still inside the rolling hour", func(t *testing.T) {
		f := BuiltinProfiles()[ProfileAnonymous]
		f[CachedBytesPerHour], f[BytesPerDay] = 100*mb, 0
		r := newRig(t, ModeEnforce, f) // 10:00:00 UTC, a boundary of the hour window
		const addr = "198.51.100.40"
		if err := r.download(t, addr, 100*mb); err != nil {
			t.Fatal(err)
		}
		r.clk.add(59 * time.Minute)
		if err := r.download(t, addr, 1); codeOf(err) != CodeDownloadLimitReached {
			t.Fatalf("10:59, 100 MB in the current window: %v", err)
		}
		r.clk.add(31 * time.Minute) // 11:30: half of the previous window's 100 MB is inside the rolling hour
		if err := r.download(t, addr, 50*mb); err != nil {
			t.Fatalf("11:30, an estimate of 50 MB: %v", err)
		}
		if err := r.download(t, addr, 1); codeOf(err) != CodeDownloadLimitReached {
			t.Fatalf("11:30, an estimate of 50 MB + 50 MB: %v", err)
		}
		r.clk.add(75 * time.Minute) // 12:45: a quarter of the previous window's 50 MB
		if err := r.download(t, addr, 80*mb); err != nil {
			t.Fatalf("12:45, an estimate of 12.5 MB: %v", err)
		}
	})
	t.Run("R-LIM-018 the day: its window is 86,400 s from midnight UTC and rolls the same way", func(t *testing.T) {
		f := BuiltinProfiles()[ProfileAnonymous]
		f[CachedBytesPerHour], f[BytesPerDay] = 0, 1000*mb
		r := newRig(t, ModeEnforce, f)
		const addr = "198.51.100.41"
		if err := r.download(t, addr, 1000*mb); err != nil {
			t.Fatal(err)
		}
		r.clk.add(13*time.Hour + 59*time.Minute) // 23:59 of the same day
		if err := r.download(t, addr, 1); codeOf(err) != CodeDownloadLimitReached {
			t.Fatalf("23:59, the day's 1,000 MB in the current window: %v", err)
		}
		r.clk.add(12*time.Hour + time.Minute) // 12:00 of the next day: half of the previous day
		if err := r.download(t, addr, 400*mb); err != nil {
			t.Fatalf("noon of the next day, an estimate of 500 MB: %v", err)
		}
		if err := r.download(t, addr, 100*mb); err != nil {
			t.Fatalf("noon of the next day, an estimate of 500 MB + 400 MB: %v", err)
		}
		if err := r.download(t, addr, 1); codeOf(err) != CodeDownloadLimitReached {
			t.Fatalf("noon of the next day, an estimate of 500 MB + 500 MB: %v", err)
		}
	})
}

// TestR_LIM_007_ARequestHoldsOneLeaseAndADocumentIsNoDownload: a miss that took the parallel lease at step 9a is served from the
// stored item and passes the check before a download without a second one, also with the byte hour used up; a document is never
// checked against the byte figures, and its bytes count (R-LIM-007). Counters in memory.
func TestR_LIM_007_ARequestHoldsOneLeaseAndADocumentIsNoDownload(t *testing.T) {
	f := BuiltinProfiles()[ProfileAnonymous]
	f[ParallelTransfers], f[CachedBytesPerHour], f[BytesPerDay] = 1, 10*mb, 0
	r := newRig(t, ModeEnforce, f)
	ctx := context.Background()
	const addr = "198.51.100.42"
	if err := r.download(t, addr, 20*mb); err != nil {
		t.Fatal(err)
	}
	if err := r.download(t, addr, 1); codeOf(err) != CodeDownloadLimitReached {
		t.Fatalf("a download with the byte hour used up: %v", err)
	}
	t.Run("R-LIM-007 a miss with the lease of step 9a passes the check before its download without a second one", func(t *testing.T) {
		c := r.e.Begin(anonCaller(addr), qname.Repo{})
		if err := r.e.MayFetch(ctx, c, 5, true); err != nil {
			t.Fatalf("step 9a: %v", err)
		}
		trips := r.store.trips.Load()
		if err := r.e.Admit(ctx, c); err != nil {
			t.Fatalf("the miss served from the stored item: %v", err)
		}
		if got := r.store.trips.Load() - trips; got != 0 {
			t.Fatalf("the check before the download took %d round trips, want none", got)
		}
		r.e.Finish(c)
		r.e.Flush(ctx)
	})
	t.Run("R-LIM-007 a document is not checked against the byte figures and its bytes count", func(t *testing.T) {
		_, _, before, _, _, _ := r.usage.sum()
		c := r.e.Begin(anonCaller(addr), qname.Repo{})
		if st := r.e.Check(ctx, c, time.Time{}, nil); st.Err != nil {
			t.Fatalf("the document's request: %v", st.Err)
		}
		c.AddCached(3 * mb)
		if c.Download() {
			t.Fatal("a document is counted as a download")
		}
		r.e.Finish(c)
		r.e.Flush(ctx)
		if _, _, after, _, _, _ := r.usage.sum(); after-before != 3*mb {
			t.Fatalf("the document counted %d bytes, want %d", after-before, 3*mb)
		}
	})
}
