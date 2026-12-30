//go:build integration

package bastioniface

import (
	"context"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/bastion/iface"
	"github.com/guided-traffic/quader/internal/bastionmain"
	"github.com/guided-traffic/quader/internal/limits/usage"
)

// TestR_BAS_133_AStatusKeepsTheGoodbyeAndTheConfirmationOfADisable: a goodbye sets left_at, a handshake in the moment after it changes
// nothing, a second goodbye does not move it, and the next ordinary status takes it back. The confirmation of a disable is the first
// status that names it: none while the Bastion works, unmoved by the second status and by a handshake, new after soft became hard, and
// taken back by a status that does not name the way in force. A status that changes neither writes no contact. One row.
func TestR_BAS_133_AStatusKeepsTheGoodbyeAndTheConfirmationOfADisable(t *testing.T) {
	e := newEnv(t)
	s := e.newSite(siteOpts{})
	bid := e.registration("partners")
	ctx := context.Background()
	rec := bastionmain.Recognition{Bastion: "partners", BastionID: bid, Interface: iface.InterfaceVersion, Replica: "bastion-0"}
	contacts := bastionmain.NewContacts(bastionmain.ContactOptions{DB: s.db, Audit: s.rec})
	handshake := func(release string) {
		t.Helper()
		rep := bastionmain.Report{ClientAddress: "198.51.100.20", UserAgent: "quader-bastion/" + release, ResponseBaseURL: "https://packages.example.com"}
		if err := contacts.Record(ctx, rec, rep); err != nil {
			t.Fatal(err)
		}
	}
	in := bastionmain.NewIntake(bastionmain.IntakeOptions{DB: s.db, MaxBatch: 10, MaxAge: time.Hour, Usage: bastionmain.UsageOptions{
		Sink: usage.NewBuffer(usage.Options{Runner: s.db, Interval: time.Hour}), Writer: s.db,
	}})
	report := func(leaving bool, mode iface.DisableMode) {
		t.Helper()
		st := iface.ReplicaStatus{
			Replica: rec.Replica, At: time.Now(), Leaving: leaving, SharedState: iface.SharedState{State: iface.SharingPerReplica, Replicas: 1},
		}
		if mode != "" {
			st.Operation.Disabled = &mode
		}
		if _, err := in.Accept(ctx, rec, iface.DownloadsRequest{Events: []iface.DownloadEvent{}, Usage: iface.UsageReport{BucketSeconds: 300}, Status: st}); err != nil {
			t.Fatal(err)
		}
	}
	column := func(name string) string {
		t.Helper()
		return e.text("SELECT coalesce(" + name + "::text, '') FROM bastion_contact WHERE replica = 'bastion-0'")
	}
	disable := func(mode string) {
		t.Helper()
		e.exec("UPDATE bastion SET disabled = $1, disabled_at = now() WHERE principal_id = $2::uuid", mode, bid)
	}

	handshake("0.1.0")
	report(false, "")
	version := column("xmin")
	report(false, "")
	if left, confirmed, again := column("left_at"), column("disable_confirmed_at"), column("xmin"); left != "" || confirmed != "" || again != version {
		t.Fatalf("ordinary statuses: left %q, confirmed %q, the row written %v", left, confirmed, again != version)
	}
	report(true, "")
	left := column("left_at")
	if left == "" {
		t.Fatal("a goodbye sets no left_at")
	}
	handshake("0.1.1")
	report(true, "")
	if got := column("left_at"); got != left {
		t.Fatalf("a handshake and a second goodbye move left_at from %s to %q", left, got)
	}
	report(false, "")
	if got := column("left_at"); got != "" {
		t.Fatalf("a replica that reports again is still gone since %s", got)
	}

	disable("soft")
	report(false, "")
	if got := column("disable_confirmed_at"); got != "" {
		t.Fatalf("a status that names no disable confirms it at %s", got)
	}
	report(false, iface.DisableSoft)
	soft := column("disable_confirmed_at")
	if soft == "" {
		t.Fatal("the first status that names the disable does not confirm it")
	}
	report(false, iface.DisableSoft)
	handshake("0.1.2")
	if got := column("disable_confirmed_at"); got != soft {
		t.Fatalf("a second status and a handshake move the confirmation from %s to %q", soft, got)
	}
	disable("hard")
	report(false, iface.DisableSoft)
	if got := column("disable_confirmed_at"); got != "" {
		t.Fatalf("a replica that still applies soft confirms hard at %s", got)
	}
	report(false, iface.DisableHard)
	if got := column("disable_confirmed_at"); got == "" || got == soft {
		t.Fatalf("the confirmation of hard is %q, that of soft was %s", got, soft)
	}
	report(false, "")
	if got := column("disable_confirmed_at"); got != "" {
		t.Fatalf("a status that names no disable leaves the confirmation at %s", got)
	}
}
