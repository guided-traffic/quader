//go:build integration

package bastioniface

import (
	"bytes"
	"context"
	"fmt"
	"log/slog"
	"net/netip"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/audit"
	"github.com/guided-traffic/quader/internal/bastion/iface"
	"github.com/guided-traffic/quader/internal/bastionmain"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
)

// TestR_BAS_010_TheContactRowsOfARegistrationAreBounded: the name of a replica is what the Bastion reports, so the
// writer keeps the newest 256 rows of a registration and no more, and another registration's rows are untouched.
func TestR_BAS_010_TheContactRowsOfARegistrationAreBounded(t *testing.T) {
	e := newEnv(t)
	s := e.newSite(siteOpts{})
	bid, other := e.registration("partners"), e.registration("others")
	c := bastionmain.NewContacts(bastionmain.ContactOptions{DB: s.db, Audit: s.rec})
	ctx := context.Background()
	rep := bastionmain.Report{ClientAddress: "198.51.100.20", UserAgent: "quader-bastion/0.14.0", ResponseBaseURL: "https://packages.example.com"}
	if err := c.Record(ctx, bastionmain.Recognition{Bastion: "others", BastionID: other, Interface: iface.InterfaceVersion, Replica: "other-0"}, rep); err != nil {
		t.Fatal(err)
	}
	for i := range 300 {
		rec := bastionmain.Recognition{Bastion: "partners", BastionID: bid, Interface: iface.InterfaceVersion, Replica: "replica-" + strconv.Itoa(i)}
		if err := c.Record(ctx, rec, rep); err != nil {
			t.Fatal(err)
		}
	}
	if n := e.number("SELECT count(*) FROM bastion_contact WHERE bastion_id = $1::uuid", bid); n != 256 {
		t.Errorf("%d rows for the registration, want 256", n)
	}
	if n := e.number("SELECT count(*) FROM bastion_contact WHERE bastion_id = $1::uuid AND replica = 'replica-299'", bid); n != 1 {
		t.Error("the newest replica was trimmed")
	}
	if n := e.number("SELECT count(*) FROM bastion_contact WHERE bastion_id = $1::uuid", other); n != 1 {
		t.Errorf("another registration has %d rows", n)
	}
}

// TestR_BAS_010_AContactFromOutsideTheNetworksTakesNothingOfAReplicaInside: while the registration lists networks, a contact and a
// goodbye from any other address change nothing of a replica heard from inside them within the last three minutes, bring no base URL, and
// their rows are the first the bound removes; a replica from outside under a name of its own is recorded, with its state. Once the
// replica has been silent for longer a contact from outside takes its name, and a state from outside changes nothing until then. Without a
// list every address counts.
func TestR_BAS_010_AContactFromOutsideTheNetworksTakesNothingOfAReplicaInside(t *testing.T) {
	e := newEnv(t)
	s := e.newSite(siteOpts{})
	bid := e.registration("partners")
	const inside, outside = "198.51.100.20", "203.0.113.9"
	const ours, theirs = "https://packages.example.com", "https://elsewhere.example.com"
	e.exec("UPDATE bastion SET egress = '{198.51.100.16/28}' WHERE principal_id = $1::uuid", bid)
	ctx := context.Background()
	var log bytes.Buffer
	sig := &recordedSignals{}
	contacts := bastionmain.NewContacts(bastionmain.ContactOptions{DB: s.db, Audit: s.rec, Signals: sig, Log: slog.New(slog.NewTextHandler(&log, nil))})
	recognized := func(replica, from string) bastionmain.Recognition {
		return bastionmain.Recognition{
			Bastion: "partners", BastionID: bid, Interface: iface.InterfaceVersion, Replica: replica,
			From: netip.MustParseAddr(from), FromEgress: from == inside,
		}
	}
	contact := func(replica, from, base string) {
		t.Helper()
		rep := bastionmain.Report{ClientAddress: from, UserAgent: "quader-bastion/0.14.0", ResponseBaseURL: base}
		if err := contacts.Record(ctx, recognized(replica, from), rep); err != nil {
			t.Fatal(err)
		}
	}
	in := bastionmain.NewIntake(bastionmain.IntakeOptions{DB: s.db, MaxBatch: 10, MaxAge: time.Hour, Usage: bastionmain.UsageOptions{Writer: s.db}})
	state := func(replica, from string, leaving bool) {
		t.Helper()
		st := iface.ReplicaStatus{
			Replica: replica, At: time.Now(), Leaving: leaving, SharedState: iface.SharedState{State: iface.SharingPerReplica, Replicas: 1},
		}
		if _, err := in.Accept(ctx, recognized(replica, from), iface.DownloadsRequest{
			Events: []iface.DownloadEvent{}, Usage: iface.UsageReport{BucketSeconds: 300}, Status: st,
		}); err != nil {
			t.Fatal(err)
		}
	}
	row := func(replica string) string {
		t.Helper()
		return e.text(`SELECT coalesce((SELECT host(client_address) || ' ' || base_url || CASE WHEN left_at IS NULL THEN '' ELSE ' left' END
			FROM bastion_contact WHERE bastion_id = $1::uuid AND replica = $2), '')`, bid, replica)
	}
	states := func(replica string) int64 {
		t.Helper()
		return e.number("SELECT count(*) FROM bastion_status WHERE bastion_id = $1::uuid AND replica = $2", bid, replica)
	}
	reported := func(replica string) string {
		t.Helper()
		return e.text("SELECT coalesce((SELECT reported_at::text FROM bastion_status WHERE bastion_id = $1::uuid AND replica = $2), '')", bid, replica)
	}
	baseURLs := func() string {
		t.Helper()
		var urls []string
		if err := s.db.Read(ctx, func(d q.DBTX) (err error) {
			urls, err = q.New(d).BastionRecentBaseURLs(ctx, "partners")
			return err
		}); err != nil {
			t.Fatal(err)
		}
		return strings.Join(urls, " ")
	}

	e.repository("it/npm-one", "local")
	s.distribute()
	addresses := func() string {
		t.Helper()
		var lists [3][]string
		if err := s.db.Read(ctx, func(d q.DBTX) error {
			qs := q.New(d)
			offered, err := qs.ProjectBastionsOffered(ctx, "it")
			if err != nil {
				return err
			}
			all, err := qs.RepositoryBastionsAll(ctx)
			if err != nil {
				return err
			}
			of, err := qs.RepositoryBastionsOf(ctx, []int64{all[0].RepositoryID})
			if err != nil {
				return err
			}
			lists = [3][]string{offered[0].BaseUrls, all[0].BaseUrls, of[0].BaseUrls}
			return nil
		}); err != nil {
			t.Fatal(err)
		}
		return fmt.Sprint(lists)
	}

	contact("web-0", inside, ours)
	sig.take()
	recorded := len(s.rec.named(audit.EventBastionContact))
	contact("web-0", outside, theirs)
	contact("web-0", outside, theirs)
	if got := row("web-0"); got != inside+" "+ours {
		t.Errorf("after a contact from outside the row of web-0 is %q", got)
	}
	if n := len(s.rec.named(audit.EventBastionContact)); n != recorded {
		t.Errorf("a contact that changed no row wrote %d events", n-recorded)
	}
	if n := strings.Count(log.String(), "a contact from outside the registration's networks names a replica that is heard from inside them"); n != 1 {
		t.Errorf("two such contacts within the hour left %d lines: %s", n, log.String())
	}
	state("web-0", outside, true)
	if got := row("web-0"); got != inside+" "+ours || states("web-0") != 0 {
		t.Errorf("after a goodbye from outside the row of web-0 is %q, with %d states", got, states("web-0"))
	}
	if n, err := contacts.Deployments(ctx, bid); err != nil || n != 1 {
		t.Errorf("%d deployments: %v", n, err)
	}

	contact("other-0", outside, theirs)
	if got := row("other-0"); got != outside+" "+theirs {
		t.Errorf("the row of a replica from outside under a name of its own is %q", got)
	}
	if state("other-0", outside, false); states("other-0") != 1 {
		t.Error("the state of a replica from outside under a name of its own is not stored")
	}
	if got := baseURLs(); got != ours {
		t.Errorf("the registration's base URLs are %q", got)
	}
	if got, want := addresses(), fmt.Sprintf("[[%[1]s] [%[1]s] [%[1]s]]", ours); got != want {
		t.Errorf("the addresses of the project's and the repository's Bastion are %s, want %s", got, want)
	}
	if got := sig.take(); len(got) != 0 {
		t.Errorf("contacts from outside raised %q", got)
	}

	// The bound: 256 newer rows from outside, then one more contact.
	e.exec(`INSERT INTO bastion_contact (bastion_id, replica, contact_at, client_address, interface_version)
		SELECT $1::uuid, 'many-' || n, now() + interval '1 second', $2::text::inet, 1 FROM generate_series(1, 256) n`, bid, outside)
	contact("other-1", outside, theirs)
	if got, n := row("web-0"), e.number("SELECT count(*) FROM bastion_contact WHERE bastion_id = $1::uuid", bid); got == "" || n != 256 {
		t.Errorf("the bound leaves %d rows, and of web-0 %q", n, got)
	}

	// Its own goodbye counts. A replica not heard for longer than the window keeps its state too; its name is anybody's.
	state("web-0", inside, true)
	if got := row("web-0"); got != inside+" "+ours+" left" || states("web-0") != 1 {
		t.Errorf("after its own goodbye the row of web-0 is %q, with %d states", got, states("web-0"))
	}
	e.exec("UPDATE bastion_contact SET contact_at = now() - interval '4 minutes' WHERE replica = 'web-0'")
	before := reported("web-0")
	state("web-0", outside, false)
	if got := row("web-0"); got != inside+" "+ours+" left" || reported("web-0") != before {
		t.Errorf("a state from outside, four minutes after its goodbye: the row of web-0 is %q, its state of %s is now of %s", got, before, reported("web-0"))
	}
	contact("web-0", outside, theirs)
	if got := row("web-0"); got != outside+" "+theirs+" left" {
		t.Errorf("the name of a replica silent for four minutes is %q after a contact from outside", got)
	}

	// Without a list every address counts.
	e.exec("UPDATE bastion SET egress = '{}' WHERE principal_id = $1::uuid", bid)
	contact("web-0", inside, ours)
	contact("web-0", outside, theirs)
	if got := row("web-0"); got != outside+" "+theirs+" left" {
		t.Errorf("without a list the row of web-0 is %q", got)
	}
	if got := baseURLs(); got != theirs {
		t.Errorf("without a list the registration's base URLs are %q", got)
	}
}
