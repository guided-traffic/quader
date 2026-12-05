package downloads_test

import (
	"context"
	"regexp"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/bastion/downloads"
	"github.com/guided-traffic/quader/internal/bastion/iface"
	"github.com/guided-traffic/quader/internal/bastion/mainclient"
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
