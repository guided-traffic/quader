package downloads_test

import (
	"context"
	"errors"
	"regexp"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/bastion/downloads"
	"github.com/guided-traffic/quader/internal/bastion/iface"
	"github.com/guided-traffic/quader/internal/bastion/mainclient"
	"github.com/guided-traffic/quader/internal/bastion/maintest"
	"github.com/guided-traffic/quader/internal/config"
)

var uuidV4 = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$`)

// spoolLines returns the lines of the one file of the spool, decoded.
func spoolLines(t *testing.T, e *env) (raw []string, reqs []iface.DownloadsRequest) {
	t.Helper()
	files := e.spool.Files()
	if len(files) != 1 {
		t.Fatalf("%d spool files, want 1", len(files))
	}
	for _, content := range files {
		raw = strings.Split(strings.TrimSpace(content), "\n")
	}
	for _, line := range raw {
		var req iface.DownloadsRequest
		if err := iface.DecodeStrict(strings.NewReader(line), &req); err != nil {
			t.Fatal(err)
		}
		reqs = append(reqs, req)
	}
	return raw, reqs
}

// TestR_BAS_039_ASpooledEventCarriesAnIDThatEveryDeliveryKeeps (Q-BAS-546): a drain gives every spooled event an ID of its own; the
// file that replaces a partly delivered one holds the undelivered lines byte for byte, so their events keep their IDs, and the
// delivery sends every ID once; an event sent from the buffer carries none.
func TestR_BAS_039_ASpooledEventCarriesAnIDThatEveryDeliveryKeeps(t *testing.T) {
	ctx := context.Background()
	live := newEnv(t, nil)
	live.r.SetEnabled(true)
	live.r.Add(ev(1))
	if err := live.r.Drain(ctx); err != nil {
		t.Fatal(err)
	}
	if got := live.snd.events(); len(got) != 1 || got[0].ID != "" {
		t.Fatalf("an event sent from the buffer: %+v", got)
	}

	a := newEnv(t, func(c *config.BastionAudit, _ *downloads.ReporterOptions) { c.BatchSize = 5 })
	a.reachable.Store(false)
	a.r.SetEnabled(true)
	for i := 0; i < 15; i++ {
		a.r.Add(ev(i))
	}
	if err := a.r.Drain(ctx); err != nil {
		t.Fatal(err)
	}
	raw, reqs := spoolLines(t, a)
	ids := map[string]bool{}
	for _, req := range reqs {
		for _, e := range req.Events {
			if !uuidV4.MatchString(e.ID) || ids[e.ID] {
				t.Fatalf("event %s has the ID %q, not a UUID of its own", e.Path, e.ID)
			}
			ids[e.ID] = true
		}
	}
	if len(ids) != 15 {
		t.Fatalf("%d IDs for 15 spooled events", len(ids))
	}

	b := newEnv(t, func(_ *config.BastionAudit, o *downloads.ReporterOptions) { o.Spool = a.spool })
	b.snd.fail = func(n int) error {
		if n == 2 {
			return &mainclient.UnreachableError{Status: 503}
		}
		return nil
	}
	if err := b.r.Adopt(ctx); err == nil {
		t.Fatal("a failed delivery was not reported")
	}
	rest, _ := spoolLines(t, a)
	if strings.Join(rest, "\n") != strings.Join(raw[1:], "\n") {
		t.Fatalf("the rewritten file is not the undelivered lines as they were:\n%s\nwant\n%s", strings.Join(rest, "\n"), strings.Join(raw[1:], "\n"))
	}
	b.snd.fail = nil
	if err := b.r.Adopt(ctx); err != nil {
		t.Fatal(err)
	}
	sent := map[string]bool{}
	for _, e := range b.snd.events() {
		sent[e.ID] = true
	}
	if len(sent) != 15 || len(b.snd.events()) != 15 {
		t.Fatalf("delivered %d events with %d IDs, want the 15 spooled IDs once each", len(b.snd.events()), len(sent))
	}
	for id := range ids {
		if !sent[id] {
			t.Errorf("the spooled ID %s was not delivered", id)
		}
	}
}

// TestR_BAS_016_ABatchWithoutAnAnswerIsSentAgainAsItWas (Q-BAS-30161): a batch whose answer was lost goes first the next time, with its
// number, its events, its dropped count and its usage, beside the new state, whatever was added meanwhile; its events count in the
// buffer's bound. A stop before the next sending writes it as the spool's first line, without its usage, and the loss no batch reported
// as the second with the next number; another replica sends both as they are. Recording turned off empties it. Bytes, milliseconds.
func TestR_BAS_016_ABatchWithoutAnAnswerIsSentAgainAsItWas(t *testing.T) {
	ctx := context.Background()
	counted := func(req iface.DownloadsRequest) string {
		t.Helper()
		req.Status, req.Served = iface.ReplicaStatus{}, nil
		b, err := iface.Marshal(req)
		if err != nil {
			t.Fatal(err)
		}
		return string(b)
	}
	// begin is a replica with room for 4 events that lost one, and whose first batch of two events, the loss and a usage row was taken
	// without an answer.
	begin := func() (e *env, lost *iface.DownloadsRequest) {
		lost = &iface.DownloadsRequest{}
		cuts := 0
		e = newEnv(t, func(c *config.BastionAudit, o *downloads.ReporterOptions) {
			c.BufferEvents, c.BatchSize = 4, 2
			o.Usage = func() iface.UsageReport {
				cuts++
				return iface.UsageReport{BucketSeconds: 300, Rows: []iface.UsageRow{{Subject: "user:u1", Repository: "web/npm-all", Requests: int64(cuts)}}}
			}
			o.Status = stateOnly
		})
		e.snd.lose = func(n int, req iface.DownloadsRequest) error {
			if n == 1 {
				*lost = req
				return errors.New("the connection was cut")
			}
			return nil
		}
		e.r.SetEnabled(true)
		for i := range 5 {
			e.r.Add(ev(i))
		}
		downloads.Flush(ctx, e.r)
		if lost.Sequence != 1 || len(lost.Events) != 2 || lost.Dropped != 1 || lost.Usage.Empty() {
			t.Fatalf("the first batch %+v", lost)
		}
		return e, lost
	}

	e, lost := begin()
	if n := maintest.Value(e.m.AuditBuffer); n != 4 {
		t.Errorf("the buffer's gauge says %v events, want the 2 of the waiting batch and 2", n)
	}
	e.r.Add(ev(5)) // no room beside the waiting batch
	downloads.Flush(ctx, e.r)
	all := e.snd.all()
	if len(all) != 2 || counted(all[0]) != counted(*lost) || all[0].Status.Replica != "replica-a" {
		t.Fatalf("%d batches, the first %s, want %s", len(all), counted(all[0]), counted(*lost))
	}
	if b := all[1]; b.Stream != lost.Stream || b.Sequence != 2 || len(b.Events) != 2 || b.Events[0].Path != ev(2).Path || b.Dropped != 1 {
		t.Fatalf("the batch after it %+v", b)
	}

	e, lost = begin()
	e.r.Add(ev(5))
	e.reachable.Store(false)
	if err := e.r.Drain(ctx); err != nil {
		t.Fatal(err)
	}
	raw, reqs := spoolLines(t, e)
	first := *lost
	first.Usage = iface.UsageReport{}
	if len(reqs) != 4 || counted(reqs[0]) != counted(first) {
		t.Fatalf("%d lines, the first %s, want %s", len(reqs), raw[0], counted(first))
	}
	if l := reqs[1]; l.Stream != lost.Stream || l.Sequence != 2 || l.Dropped != 1 || len(l.Events) != 0 || len(reqs[2].Events) != 2 || reqs[2].Stream != "" || reqs[3].Served == nil {
		t.Fatalf("the lines after it: %v", raw[1:])
	}
	other := newEnv(t, func(_ *config.BastionAudit, o *downloads.ReporterOptions) { o.Spool = e.spool })
	if err := other.r.Adopt(ctx); err != nil {
		t.Fatal(err)
	}
	for i, got := range other.snd.all() {
		if counted(got) != counted(reqs[i]) {
			t.Errorf("line %d was delivered as %s", i+1, counted(got))
		}
	}

	e, _ = begin()
	e.r.SetEnabled(false)
	if n := maintest.Value(e.m.AuditBuffer); n != 0 {
		t.Errorf("recording turned off leaves %v events", n)
	}
	downloads.Flush(ctx, e.r)
	if b := e.snd.all()[0]; b.Sequence != 1 || len(b.Events) != 0 || b.Dropped != 0 || b.Usage.Rows[0].Requests != 1 {
		t.Errorf("recording turned off: the waiting batch became %+v", b)
	}

	// Turned off while a batch is on its way.
	for _, answer := range []error{nil, &mainclient.AnswerError{Status: 422}} {
		e := newEnv(t, nil)
		e.r.SetEnabled(true)
		e.snd.lose = func(int, iface.DownloadsRequest) error { e.r.SetEnabled(false); return answer }
		e.r.Add(ev(1))
		downloads.Flush(ctx, e.r)
		if n := maintest.Value(e.m.AuditDropped); n != 0 || e.snd.tries() != 1 {
			t.Errorf("answer %v: %d sendings, %v events lost", answer, e.snd.tries(), n)
		}
	}
}

// TestR_BAS_039_ARefusedLossIsReportedByTheNextFlush: a batch that only reports a loss and is refused for good leaves the loss to the next
// flush; one flush sends it once.
func TestR_BAS_039_ARefusedLossIsReportedByTheNextFlush(t *testing.T) {
	e := newEnv(t, nil)
	e.r.SetEnabled(true)
	e.r.Add(ev(1))
	e.snd.fail = func(n int) error {
		if n < 3 {
			return &mainclient.AnswerError{Status: 400}
		}
		return nil
	}
	downloads.Flush(t.Context(), e.r)
	if n := e.snd.tries(); n != 2 {
		t.Fatalf("one flush tried %d times, want the event's batch and the loss", n)
	}
	downloads.Flush(t.Context(), e.r)
	if all := e.snd.all(); len(all) != 1 || all[0].Dropped != 1 || all[0].Sequence != 3 {
		t.Fatalf("the next flush sent %+v", all)
	}
}

// TestR_BAS_009_AnInterfaceMismatchKeepsTheEventsAndTheSpool: a main installation of another interface version (a rollout with skew,
// Q-BAS-546) answers 400 bastion_interface_mismatch, which is no refusal of the batch: the buffer keeps its events and a spool file
// stays whole, so both are delivered once the versions agree.
func TestR_BAS_009_AnInterfaceMismatchKeepsTheEventsAndTheSpool(t *testing.T) {
	ctx := context.Background()
	mismatch := func(int) error { return &mainclient.MismatchError{Main: iface.InterfaceVersion - 1} }

	e := newEnv(t, nil)
	e.r.SetEnabled(true)
	e.snd.fail = mismatch
	e.r.Add(ev(1))
	e.r.Add(ev(2))
	if err := e.r.Drain(ctx); err != nil {
		t.Fatal(err)
	}
	// The second line is the count of the served downloads (R-BAS-140).
	if _, reqs := spoolLines(t, e); len(reqs) != 2 || len(reqs[0].Events) != 2 || reqs[1].Served == nil {
		t.Fatalf("the drain after a mismatch spooled %+v, want both events and the count", reqs)
	}

	b := newEnv(t, func(_ *config.BastionAudit, o *downloads.ReporterOptions) { o.Spool = e.spool })
	b.snd.fail = mismatch
	if err := b.r.Adopt(ctx); err == nil {
		t.Fatal("a delivery refused for the version was not reported")
	}
	if _, reqs := spoolLines(t, e); len(reqs) != 2 || len(reqs[0].Events) != 2 {
		t.Fatalf("the spool after a mismatch: %+v", reqs)
	}
	b.snd.fail = nil
	if err := b.r.Adopt(ctx); err != nil || len(b.snd.events()) != 2 || len(e.spool.Files()) != 0 {
		t.Fatalf("once the versions agree: %v, %d events, %d files", err, len(b.snd.events()), len(e.spool.Files()))
	}
}
