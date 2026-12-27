package downloads_test

import (
	"context"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/bastion/downloads"
	"github.com/guided-traffic/quader/internal/bastion/iface"
	"github.com/guided-traffic/quader/internal/bastion/maintest"
	"github.com/guided-traffic/quader/internal/config"
)

// The marker of a running replica (R-BAS-140, Q-BAS-30160). No loop runs: each test looks and flushes itself on a clock it moves, over
// an in-memory backend.

// replicaOn is a replica of the name on a backend and a clock it shares with others.
func replicaOn(t *testing.T, name string, spool *maintest.MemSpool, clk *clock) *env {
	t.Helper()
	spool.Now = clk.Now
	e := newEnv(t, func(_ *config.BastionAudit, o *downloads.ReporterOptions) {
		o.Replica, o.Spool, o.Now = name, spool, clk.Now
	})
	e.spool = spool
	return e
}

func newClock() *clock { return &clock{now: time.Date(2026, 11, 2, 10, 0, 0, 0, time.UTC)} }

// turn is one look and one flush.
func (e *env) turn(t *testing.T) {
	t.Helper()
	if err := downloads.Look(t.Context(), e.r); err != nil {
		t.Fatal(err)
	}
	downloads.Flush(t.Context(), e.r)
}

func markers(t *testing.T, s *maintest.MemSpool) int {
	t.Helper()
	ms, err := s.RunList(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	return len(ms)
}

func lostIn(rs []iface.ServedReport) int64 {
	var n int64
	for _, r := range rs {
		n += r.Lost
	}
	return n
}

// TestR_BAS_140_AReplicaStartedAgainAfterACrashReportsTheLossWithItsFirstReport: a process that counted a download during an outage and
// ended without its drain leaves its marker; the next one under the same name says in its first report that downloads were lost, up to
// now, once, and only its own marker stands.
func TestR_BAS_140_AReplicaStartedAgainAfterACrashReportsTheLossWithItsFirstReport(t *testing.T) {
	spool, clk := maintest.NewMemSpool(), newClock()
	crashed := replicaOn(t, "bastion-0", spool, clk)
	crashed.reachable.Store(false)
	crashed.turn(t)
	crashed.r.Add(hit("web/npm-all", 'a', clk.Now()))
	clk.Advance(10 * time.Second)

	again := replicaOn(t, "bastion-0", spool, clk)
	again.turn(t)
	got := again.snd.served()
	if len(got) != 1 || got[0].Lost != 1 || got[0].LostLast == nil || !got[0].LostLast.Equal(clk.Now()) || got[0].Validate() != nil {
		t.Fatalf("the first report after the crash: %+v", got)
	}
	clk.Advance(iface.ServedEvery)
	again.turn(t)
	if got := again.snd.served(); len(got) != 2 || got[1].Lost != 0 || markers(t, spool) != 1 {
		t.Fatalf("a minute later: %+v, %d markers", got, markers(t, spool))
	}
}

// TestR_BAS_140_AnotherReplicaReportsTheLossOfOneThatEnded: on a backend both use, a replica leaves a marker alone while it is renewed
// and reports the loss once it was not for more than five minutes; a new replica that finds one so old reports it at once.
func TestR_BAS_140_AnotherReplicaReportsTheLossOfOneThatEnded(t *testing.T) {
	spool, clk := maintest.NewMemSpool(), newClock()
	a, b := replicaOn(t, "bastion-a", spool, clk), replicaOn(t, "bastion-b", spool, clk)
	for range 10 {
		a.turn(t)
		b.turn(t)
		clk.Advance(iface.ServedEvery)
	}
	if lostIn(a.snd.served())+lostIn(b.snd.served()) != 0 || markers(t, spool) != 2 {
		t.Fatal("two running replicas reported a loss")
	}
	// a ends without its drain; its last renewal was a minute ago.
	for range 5 {
		b.turn(t)
		clk.Advance(iface.ServedEvery)
	}
	if n := lostIn(b.snd.served()); n != 0 {
		t.Fatalf("a loss of %d within five minutes of the last renewal", n)
	}
	late := replicaOn(t, "bastion-c", spool, clk)
	late.turn(t)
	if n := lostIn(late.snd.served()); n != 1 || markers(t, spool) != 2 {
		t.Fatalf("a new replica reported a loss of %d, %d markers stand", n, markers(t, spool))
	}
	b.turn(t)
	if n := lostIn(b.snd.served()); n != 0 {
		t.Fatalf("the loss was reported by both: %d", n)
	}
}

// TestR_BAS_140_ARunningReplicaWhoseStoresClockIsOffIsMistakenOnce: a marker that looks an hour old and is renewed all the same
// belongs to a replica that runs; it costs one loss, not one a minute.
func TestR_BAS_140_ARunningReplicaWhoseStoresClockIsOffIsMistakenOnce(t *testing.T) {
	spool, clk := maintest.NewMemSpool(), newClock()
	a, b := replicaOn(t, "bastion-a", spool, clk), replicaOn(t, "bastion-b", spool, clk)
	spool.Now = func() time.Time { return clk.Now().Add(-time.Hour) }
	for range 5 {
		a.turn(t)
		b.turn(t)
		clk.Advance(iface.ServedEvery)
	}
	if n := lostIn(b.snd.served()); n != 1 {
		t.Fatalf("a loss of %d, want one", n)
	}
}

// TestR_BAS_140_ADrainRemovesTheMarkerOnlyWhenItKeptTheCount: a drain that sent or spooled the count takes the marker away, and no look
// brings it back; one that could do neither leaves it, so the loss is found.
func TestR_BAS_140_ADrainRemovesTheMarkerOnlyWhenItKeptTheCount(t *testing.T) {
	for _, tc := range []struct {
		name                 string
		reachable, spoolable bool
		want                 int
	}{{"sent", true, true, 0}, {"spooled", false, true, 0}, {"lost", false, false, 1}} {
		t.Run(tc.name, func(t *testing.T) {
			spool, clk := maintest.NewMemSpool(), newClock()
			e := replicaOn(t, "bastion-a", spool, clk)
			e.turn(t)
			e.reachable.Store(tc.reachable)
			spool.FailWrites = !tc.spoolable
			e.r.Add(hit("web/npm-all", 'a', clk.Now()))
			if err := e.r.Drain(t.Context()); (err == nil) != (tc.want == 0) {
				t.Fatal(err)
			}
			clk.Advance(iface.ServedEvery)
			if err := downloads.Look(t.Context(), e.r); err != nil || markers(t, spool) != tc.want {
				t.Fatalf("%d markers after the drain, want %d (%v)", markers(t, spool), tc.want, err)
			}
		})
	}
}

// TestR_BAS_140_NoReportGoesBeforeTheMarkersWereRead: while the backend does not list the markers, the served downloads wait and the
// main installation holds the condition back as for an overdue report; the first look that reads them lets the count go.
func TestR_BAS_140_NoReportGoesBeforeTheMarkersWereRead(t *testing.T) {
	spool, clk := maintest.NewMemSpool(), newClock()
	e := replicaOn(t, "bastion-a", spool, clk)
	e.r.Add(hit("web/npm-all", 'a', clk.Now()))
	spool.FailRuns.Store(true)
	if err := downloads.Look(t.Context(), e.r); err == nil {
		t.Fatal("a look at a backend that fails succeeded")
	}
	downloads.Flush(t.Context(), e.r)
	if got := e.snd.served(); len(got) != 0 {
		t.Fatalf("reported %+v before the markers were read", got)
	}
	spool.FailRuns.Store(false)
	e.turn(t)
	if got := e.snd.served(); len(got) != 1 || len(got[0].Rows) != 1 || got[0].Lost != 0 {
		t.Fatalf("reported %+v", got)
	}
}
