package downloads_test

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/bastion/downloads"
	"github.com/guided-traffic/quader/internal/bastion/iface"
	"github.com/guided-traffic/quader/internal/bastion/mainclient"
	"github.com/guided-traffic/quader/internal/bastion/maintest"
	"github.com/guided-traffic/quader/internal/config"
)

// clock is a replica's clock the test moves. It counts its reads: every flush of the reporter reads it to ask whether the minute of the
// served downloads has passed, so a test waits for flushes by its reads instead of sleeping.
type clock struct {
	mu    sync.Mutex
	now   time.Time
	reads int
}

func (c *clock) Now() time.Time { c.mu.Lock(); defer c.mu.Unlock(); c.reads++; return c.now }
func (c *clock) Reads() int     { c.mu.Lock(); defer c.mu.Unlock(); return c.reads }
func (c *clock) Advance(d time.Duration) {
	c.mu.Lock()
	c.now = c.now.Add(d)
	c.mu.Unlock()
}

// newServedEnv is an environment on a clock the test moves. The loop looks at the markers and the spool once, at its start, so that
// after the first report every read of the clock is a flush's.
func newServedEnv(t *testing.T, mut func(*config.BastionAudit, *downloads.ReporterOptions)) (*env, *clock) {
	t.Helper()
	clk := &clock{now: time.Date(2026, 11, 2, 10, 0, 0, 0, time.UTC)}
	return newEnv(t, func(c *config.BastionAudit, o *downloads.ReporterOptions) {
		o.Now, o.AdoptEvery = clk.Now, time.Hour
		if mut != nil {
			mut(c, o)
		}
	}), clk
}

// served are the reports of the served downloads the main installation took, in order.
func (s *sender) served() []iface.ServedReport {
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []iface.ServedReport
	for _, b := range s.batches {
		if b.Served != nil {
			out = append(out, *b.Served)
		}
	}
	return out
}

// withRows are the reports that carry rows or a loss, leaving out the ones that only say the replica reported.
func withRows(rs []iface.ServedReport) []iface.ServedReport {
	var out []iface.ServedReport
	for _, r := range rs {
		if len(r.Rows) > 0 || r.Lost > 0 {
			out = append(out, r)
		}
	}
	return out
}

func hit(repo string, sha byte, at time.Time) iface.DownloadEvent {
	return iface.DownloadEvent{At: at, Repository: repo, SHA256: strings.Repeat(string(sha), 64), Path: "/p", ClientAddress: "203.0.113.7", Replica: "replica-a"}
}

// TestR_BAS_140_AReplicaCountsItsServedDownloadsPerContentAndReportsThemEveryMinute: the count is kept whatever recordDownloads says,
// per repository and content with the last time; the first flush says only that the replica reports, and the next report comes once a
// minute of the replica's clock passed, with an ID, the rows in order and the time of sending; the main installation's acceptance sets
// the time of the last report.
func TestR_BAS_140_AReplicaCountsItsServedDownloadsPerContentAndReportsThemEveryMinute(t *testing.T) {
	e, clk := newServedEnv(t, nil)
	t0 := clk.Now()
	e.r.Add(hit("web/npm-all", 'b', t0.Add(time.Second)))
	e.r.Add(hit("web/npm-all", 'a', t0.Add(2*time.Second)))
	e.r.Add(hit("web/npm-all", 'a', t0.Add(3*time.Second)))
	e.r.Add(hit("web/oci-local", 'a', t0.Add(time.Second)))
	if n := len(e.snd.events()); n != 0 {
		t.Fatalf("%d events kept while recordDownloads is false", n)
	}
	e.run(t)
	// The first flush cuts what was counted at once: a replica's first report needs no minute.
	eventually(t, "the first report", func() bool { return len(withRows(e.snd.served())) == 1 })
	got := withRows(e.snd.served())[0]
	want := []iface.ServedRow{
		{Repository: "web/npm-all", SHA256: strings.Repeat("a", 64), Count: 2, Last: t0.Add(3 * time.Second)},
		{Repository: "web/npm-all", SHA256: strings.Repeat("b", 64), Count: 1, Last: t0.Add(time.Second)},
		{Repository: "web/oci-local", SHA256: strings.Repeat("a", 64), Count: 1, Last: t0.Add(time.Second)},
	}
	if fmt.Sprint(got.Rows) != fmt.Sprint(want) || got.ID == "" || !got.SentAt.Equal(t0) || got.Validate() != nil {
		t.Fatalf("report %+v, want rows %+v with an ID, sent at %v", got, want, t0)
	}
	if !e.r.LastServedReport().Equal(t0) || maintest.Value(e.m.ServedReported) != float64(t0.Unix()) ||
		maintest.Value(e.m.ServedDownloads.WithLabelValues("sent")) != 4 || maintest.Value(e.m.ServedContents) != 0 {
		t.Fatalf("after the report: last %v, gauge %v, sent %v", e.r.LastServedReport(), maintest.Value(e.m.ServedReported),
			maintest.Value(e.m.ServedDownloads.WithLabelValues("sent")))
	}

	e.r.Add(hit("web/npm-all", 'c', t0.Add(10*time.Second)))
	// Several flushes within the replica's same minute: when the clock has been read three more times, the two flushes before the
	// third have ended and sent whatever they cut.
	from := clk.Reads()
	eventually(t, "three flushes within the same minute", func() bool { return clk.Reads() >= from+3 })
	if n := len(withRows(e.snd.served())); n != 1 {
		t.Fatalf("%d reports before a minute passed", n)
	}
	clk.Advance(iface.ServedEvery)
	eventually(t, "the report of the next minute", func() bool { return len(withRows(e.snd.served())) == 2 })
	if r := withRows(e.snd.served())[1]; len(r.Rows) != 1 || r.Rows[0].Count != 1 || r.ID == got.ID {
		t.Fatalf("second report %+v", r)
	}
	// A minute without a download still reports: the main installation learns that nothing was missed.
	n := len(e.snd.served())
	clk.Advance(iface.ServedEvery)
	eventually(t, "a report without rows", func() bool { return len(e.snd.served()) > n })
	if r := e.snd.served()[n]; len(r.Rows) != 0 || r.ID != "" || r.Validate() != nil {
		t.Fatalf("a minute without downloads reported %+v", r)
	}
}

// TestR_BAS_140_AReportWaitsWithItsIDUntilTheMainInstallationTookIt: a report the main installation did not take is sent again with
// the same ID and a new time of sending, and what was counted meanwhile waits for the next cut; one it refused for good is lost and the
// next report says so with the time of the last lost download; a content beyond the bound is lost the same way.
func TestR_BAS_140_AReportWaitsWithItsIDUntilTheMainInstallationTookIt(t *testing.T) {
	e, clk := newServedEnv(t, nil)
	t0 := clk.Now()
	fail := true
	var mu sync.Mutex
	e.snd.fail = func(int) error {
		mu.Lock()
		defer mu.Unlock()
		if fail {
			return &mainclient.UnreachableError{Status: 503}
		}
		return nil
	}
	e.r.Add(hit("web/npm-all", 'a', t0))
	e.run(t)
	// The first minute's report was sent and not taken before the clock moves: a sleep here let a loaded host cut it after the
	// move, together with the next minute's download.
	eventually(t, "the first report, not taken", func() bool { return e.snd.tries() > 0 })
	clk.Advance(5 * time.Minute)
	e.r.Add(hit("web/npm-all", 'b', clk.Now()))
	mu.Lock()
	fail = false
	mu.Unlock()
	// The minute passed while the report waited, so the next cut is due at once: the flush after the one that sends the waiting report
	// sends it, and "one report taken" lasts a single flush interval. The test waits for at least as many reports as it reads.
	eventually(t, "the waiting report", func() bool { return len(withRows(e.snd.served())) >= 1 })
	first := withRows(e.snd.served())[0]
	if len(first.Rows) != 1 || first.Rows[0].SHA256[0] != 'a' || !first.SentAt.Equal(t0.Add(5*time.Minute)) {
		t.Fatalf("the report sent again: %+v, want the first minute's row sent at the new time", first)
	}
	eventually(t, "the next cut", func() bool { return len(withRows(e.snd.served())) >= 2 })
	if r := withRows(e.snd.served())[1]; len(r.Rows) != 1 || r.Rows[0].SHA256[0] != 'b' {
		t.Fatalf("the next cut: %+v", r)
	}

	// Refused for good: the downloads are lost and the next report carries the loss.
	refused := &mainclient.AnswerError{Status: 422}
	mu.Lock()
	e.snd.fail = func(int) error { return refused }
	mu.Unlock()
	last := clk.Now().Add(7 * time.Second)
	e.r.Add(hit("web/npm-all", 'c', last))
	clk.Advance(iface.ServedEvery)
	eventually(t, "the refusal", func() bool { return maintest.Value(e.m.ServedDownloads.WithLabelValues("lost")) == 1 })
	mu.Lock()
	e.snd.fail = nil
	mu.Unlock()
	clk.Advance(iface.ServedEvery)
	eventually(t, "the report of the loss", func() bool { return len(withRows(e.snd.served())) == 3 })
	if r := withRows(e.snd.served())[2]; r.Lost != 1 || r.LostLast == nil || !r.LostLast.Equal(last) || r.Validate() != nil {
		t.Fatalf("the loss was reported as %+v", r)
	}
}

// TestR_BAS_140_AFullCountLosesANewContentAndALargeCountTakesSeveralReports: past MaxServedContents a further content is lost and
// reported as lost; a cut of more than MaxServedRows rows goes in several reports, each with an ID of its own, the loss on the first.
func TestR_BAS_140_AFullCountLosesANewContentAndALargeCountTakesSeveralReports(t *testing.T) {
	e, clk := newServedEnv(t, nil)
	t0 := clk.Now()
	for i := 0; i < downloads.MaxServedContents+1; i++ {
		e.r.Add(iface.DownloadEvent{At: t0, Repository: "web/generic", SHA256: fmt.Sprintf("%064x", i)})
	}
	if v := maintest.Value(e.m.ServedDownloads.WithLabelValues("lost")); v != 1 {
		t.Fatalf("lost %v, want the one content beyond the bound", v)
	}
	e.run(t)
	want := downloads.MaxServedContents / iface.MaxServedRows
	eventually(t, "the reports of the cut", func() bool { return len(withRows(e.snd.served())) == want })
	ids := map[string]bool{}
	rows := 0
	for i, r := range withRows(e.snd.served()) {
		if err := r.Validate(); err != nil || ids[r.ID] || (i == 0) != (r.Lost == 1) {
			t.Fatalf("report %d: %v, lost %d", i, err, r.Lost)
		}
		ids[r.ID] = true
		rows += len(r.Rows)
	}
	if rows != downloads.MaxServedContents {
		t.Fatalf("%d rows reported, want %d", rows, downloads.MaxServedContents)
	}
}

// TestR_BAS_140_ADrainSpoolsTheCountAndAnotherReplicaDeliversIt: unreachable at shutdown, the drain writes the count as a spool line
// with its ID; another replica delivers it with its own time of sending, so the main installation measures the times from then.
func TestR_BAS_140_ADrainSpoolsTheCountAndAnotherReplicaDeliversIt(t *testing.T) {
	a, clk := newServedEnv(t, nil)
	a.reachable.Store(false)
	a.r.Add(hit("web/npm-all", 'a', clk.Now()))
	if err := a.r.Drain(context.Background()); err != nil {
		t.Fatal(err)
	}
	if maintest.Value(a.m.ServedDownloads.WithLabelValues("spooled")) != 1 {
		t.Fatal("the count was not spooled")
	}
	b, bclk := newServedEnv(t, func(_ *config.BastionAudit, o *downloads.ReporterOptions) { o.Spool = a.spool })
	bclk.Advance(time.Hour)
	if err := b.r.Adopt(context.Background()); err != nil {
		t.Fatal(err)
	}
	got := b.snd.served()
	if len(got) != 1 || len(got[0].Rows) != 1 || got[0].ID == "" || !got[0].SentAt.Equal(bclk.Now()) || got[0].Before(got[0].Rows[0].Last) != time.Hour {
		t.Fatalf("delivered %+v", got)
	}
	if len(a.spool.Files()) != 0 || maintest.Value(b.m.ServedDownloads.WithLabelValues("sent")) != 1 {
		t.Fatal("the spool file stays, or the delivery was not counted")
	}
}
