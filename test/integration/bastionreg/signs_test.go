//go:build integration

package bastionreg

import (
	"context"
	"net/netip"
	"slices"
	"strconv"
	"sync"
	"testing"
	"time"

	dto "github.com/prometheus/client_model/go"

	"github.com/guided-traffic/quader/internal/audit"
	"github.com/guided-traffic/quader/internal/auth/principal"
	"github.com/guided-traffic/quader/internal/bastion/iface"
	"github.com/guided-traffic/quader/internal/bastionmain"
	"github.com/guided-traffic/quader/internal/errs"
)

// TestR_BAS_9350_ASignIsOneRowWithItsEvents: the row of a rule at a registration against PostgreSQL: two replicas that raise it at once
// open it once and count both, an hour later it says that it goes on, an acknowledgement closes the opening it names and no
// later one, only a younger case opens it again, a sign that is not certain closes after a quiet day, and the registration takes its signs with it.
func TestR_BAS_9350_ASignIsOneRowWithItsEvents(t *testing.T) {
	e := newEnv(t)
	r := e.newReplica("web-1", replicaOpts{})
	ctx := context.Background()
	admin := principal.Caller{Actor: audit.Actor{Kind: "user", ID: r.user("alice").ID, Name: "alice"}}
	reg, err := r.regs.Create(ctx, admin, bastionmain.NewRegistration{Name: "edge", Source: "api"})
	if err != nil {
		t.Fatal(err)
	}
	signs := bastionmain.NewSigns(r.db, r.writer)
	cases := func(rule bastionmain.SignRule, n int64, age time.Duration) bastionmain.Cases {
		return bastionmain.Cases{
			Case: bastionmain.Case{
				Bastion: "edge", BastionID: reg.ID, Rule: rule, Replica: "edge-0", Address: netip.MustParseAddr("198.51.100.20"),
				Seen: bastionmain.SignSeen{What: "path", Family: "api", Method: "GET"},
			},
			Count: n, FirstAge: age, LastAge: age,
		}
	}
	raise := func(c bastionmain.Cases) {
		t.Helper()
		if err := signs.Raise(ctx, c); err != nil {
			t.Fatal(err)
		}
	}
	events := func(typ string, want int) []auditRow {
		t.Helper()
		got := e.events(typ)
		if len(got) != want {
			t.Fatalf("%s: %d events, want %d: %v", typ, len(got), want, got)
		}
		return got
	}
	count := func(rule bastionmain.SignRule) int64 {
		t.Helper()
		return e.number(`SELECT count FROM bastion_sign WHERE rule = $1 AND closed_at IS NULL`, string(rule))
	}

	// Two connections at once.
	var wg sync.WaitGroup
	failed := make([]error, 2)
	for i := range failed {
		wg.Go(func() { failed[i] = signs.Raise(ctx, cases(bastionmain.SignForbiddenCall, int64(i+2), 0)) })
	}
	wg.Wait()
	for _, err := range failed {
		if err != nil {
			t.Fatal(err)
		}
	}
	if n := count(bastionmain.SignForbiddenCall); n != 5 {
		t.Fatalf("two replicas counted %d, want 5", n)
	}
	opened := events("bastion.sign.opened", 1)[0]
	if d := opened.Details; opened.ResourceType != "bastion" || opened.ResourceID != reg.ID || d["rule"] != "forbidden_call" || d["kind"] != "certain" ||
		d["replica"] != "edge-0" || d["address"] != "198.51.100.20" || d["seen"].(map[string]any)["what"] != "path" {
		t.Fatalf("bastion.sign.opened = %+v", opened)
	}
	events("bastion.sign.continued", 0)

	// The gauge says the open signs, and none that is closed.
	gauge := func() string {
		t.Helper()
		ms, err := signs.GaugeSource().Collect(ctx)
		if err != nil {
			t.Fatal(err)
		}
		out := ""
		for _, m := range ms {
			var d dto.Metric
			if err := m.Write(&d); err != nil {
				t.Fatal(err)
			}
			for _, l := range d.GetLabel() {
				out += l.GetName() + "=" + l.GetValue() + " "
			}
			out += strconv.FormatFloat(d.GetGauge().GetValue(), 'f', -1, 64) + "\n"
		}
		return out
	}
	if got := gauge(); got != "bastion=edge kind=certain reason=forbidden_call 1\n" {
		t.Fatalf("the gauge says %q", got)
	}

	// The registration shows it, read alone and in the list.
	alone, err := r.regs.Get(ctx, "edge")
	if err != nil {
		t.Fatal(err)
	}
	all, err := r.regs.List(ctx)
	if err != nil || len(all) != 1 {
		t.Fatalf("the list = %d registrations, %v", len(all), err)
	}
	for how, got := range map[string][]bastionmain.Sign{"alone": alone.Signs, "in the list": all[0].Signs} {
		if len(got) != 1 || got[0].Rule != bastionmain.SignForbiddenCall || got[0].Kind != bastionmain.SignCertain || got[0].Count != 5 ||
			got[0].Seen.What != "path" || got[0].Replica != "edge-0" || got[0].Address != "198.51.100.20" || got[0].FirstAt.IsZero() {
			t.Fatalf("the signs %s = %+v", how, got)
		}
	}

	// The names that made a handshake, as the rule of the missing one asks for them.
	if err := bastionmain.NewContacts(bastionmain.ContactOptions{DB: r.db}).Record(ctx, bastionmain.Recognition{
		Bastion: "edge", BastionID: reg.ID, Replica: "edge-0", Interface: iface.InterfaceVersion,
	}, bastionmain.Report{UserAgent: "quader-bastion/0.1.0"}); err != nil {
		t.Fatal(err)
	}
	if known, err := bastionmain.ReplicasKnown(r.db)(ctx, reg.ID, []string{"edge-0", "edge-1"}); err != nil || !slices.Equal(known, []string{"edge-0"}) {
		t.Fatalf("the known replicas = %v, %v", known, err)
	}

	// One event an hour, whichever replica adds.
	e.exec(`UPDATE bastion_sign SET event_at = event_at - interval '61 minutes', event_count = 5`)
	raise(cases(bastionmain.SignForbiddenCall, 4, 0))
	raise(cases(bastionmain.SignForbiddenCall, 1, 0))
	if d := events("bastion.sign.continued", 1)[0].Details; d["count"] != float64(4) || d["rule"] != "forbidden_call" {
		t.Fatalf("bastion.sign.continued = %v", d)
	}

	// The acknowledgement of the opening that was read, once; an older case after it changes nothing, a younger one opens the sign anew.
	read := alone.Signs[0].FirstAt
	for range 2 {
		if err := signs.Acknowledge(ctx, admin, "edge", bastionmain.SignForbiddenCall, read); err != nil {
			t.Fatal(err)
		}
	}
	if d := events("bastion.sign.closed", 1)[0].Details; d["reason"] != "acknowledged" || d["count"] != float64(10) ||
		d["firstAt"] != read.UTC().Format(time.RFC3339Nano) {
		t.Fatalf("bastion.sign.closed = %v", d)
	}
	if n := e.number(`SELECT count(*) FROM audit_event WHERE action = 'bastion.sign.closed' AND actor_name = 'alice'`); n != 1 {
		t.Fatal("the acknowledgement does not name the administrator")
	}
	if got := gauge(); got != "" {
		t.Fatalf("the gauge says %q of a closed sign", got)
	}
	if got, err := r.regs.Get(ctx, "edge"); err != nil || len(got.Signs) != 0 {
		t.Fatalf("a closed sign is shown: %+v, %v", got.Signs, err)
	}
	raise(cases(bastionmain.SignForbiddenCall, 1, time.Minute))
	events("bastion.sign.opened", 1)
	raise(cases(bastionmain.SignForbiddenCall, 2, 0))
	events("bastion.sign.opened", 2)
	if n := count(bastionmain.SignForbiddenCall); n != 2 {
		t.Fatalf("the sign opened again with %d, want 2", n)
	}
	// The first opening's acknowledgement does not close the second, which nobody read.
	err = signs.Acknowledge(ctx, admin, "edge", bastionmain.SignForbiddenCall, read)
	if got, ok := errs.As(err); !ok || got.Kind != errs.Conflict || got.Code != errs.CodeSignReopened {
		t.Errorf("acknowledging the opening before = %v, want 409 %s", err, errs.CodeSignReopened)
	}
	events("bastion.sign.closed", 1)
	if n := count(bastionmain.SignForbiddenCall); n != 2 {
		t.Errorf("the second opening has %d calls, want 2", n)
	}
	for name, rule := range map[string]bastionmain.SignRule{"edge": "other", "none": bastionmain.SignForbiddenCall} {
		err := signs.Acknowledge(ctx, admin, name, rule, read)
		if got, ok := errs.As(err); !ok || got.Kind != errs.NotFound {
			t.Errorf("acknowledging %s of %s = %v, want a 404", rule, name, err)
		}
	}

	// A quiet day closes a sign that is not certain. No rule makes one yet, so the row is turned into one.
	raise(cases(bastionmain.SignNoHandshake, 1, 0))
	e.exec(`UPDATE bastion_sign SET last_at = last_at - interval '25 hours'`)
	e.exec(`UPDATE bastion_sign SET kind = 'likely' WHERE rule = 'no_handshake'`)
	for range 2 {
		if err := signs.CloseQuiet(ctx); err != nil {
			t.Fatal(err)
		}
	}
	if d := events("bastion.sign.closed", 2)[1].Details; d["reason"] != "quiet" || d["rule"] != "no_handshake" {
		t.Fatalf("bastion.sign.closed = %v", d)
	}
	if n := count(bastionmain.SignForbiddenCall); n != 2 {
		t.Fatal("a certain sign closed by itself")
	}

	if err := r.regs.Delete(ctx, admin, "edge"); err != nil {
		t.Fatal(err)
	}
	raise(cases(bastionmain.SignForbiddenCall, 1, 0)) // of a registration that is gone: no error, no row
	if n := e.number(`SELECT count(*) FROM bastion_sign`); n != 0 {
		t.Fatalf("%d signs outlived the registration", n)
	}
}
