//go:build integration

package audit

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/audit"
	"github.com/guided-traffic/quader/internal/errs"
)

// TestR_OPS_017_TheLogFindsAToken_AnAddressAndANetwork_AndCountsTheirEvents: the four questions of the audit log's search (R-UI-037) are
// each one filter of the list, the rows, the export's read and the strip: what a user did, how a token was used, what an address and a
// network did, in IPv4 and IPv6; the strip counts a burst into one cell and an even spread into every cell. 63 events written as rows of
// the table; no client, no replica.
func TestR_OPS_017_TheLogFindsAToken_AnAddressAndANetwork_AndCountsTheirEvents(t *testing.T) {
	e := newEnv(t)
	s := audit.NewStore(e.open())
	ctx := context.Background()
	if _, err := e.admin.Exec(ctx, "SELECT quader.audit_create_partitions(now() - interval '2 days', now())"); err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC().Truncate(time.Second)
	const tokenA, tokenB = "c41d7a3e-2b8f-4c1a-9e0d-7f6b5a4c3d21", "0b6e2a4c-8d1f-4e3a-b5c7-9a1d2e3f4a5b"
	put := func(at time.Time, actor, token, addr string) {
		t.Helper()
		_, err := e.admin.Exec(ctx, `INSERT INTO quader.audit_event (id, occurred_at, action, category, outcome, actor_type, actor_name,
			token_id, source_ip, details) VALUES (gen_random_uuid(), $1, 'probe.thing.read', 'system', 'success', 'user', $2,
			NULLIF($3, '')::uuid, NULLIF($4, '')::inet, '{}')`, at, actor, token, addr)
		if err != nil {
			t.Fatal(err)
		}
	}
	// ann: one event in each hour of the day, from 10.40.0.12 with token A, and one from 2001:db8::7.
	for i := range 24 {
		put(now.Add(-time.Duration(i)*time.Hour-30*time.Minute), "ann", tokenA, "10.40.0.12")
	}
	put(now.Add(-10*time.Minute), "ann", "", "2001:db8::7")
	// bob: 30 events in five minutes from a minute after six hours ago, with token B, from 10.40.0.99 and 10.41.0.1, and from 2001:db8:1::5.
	for i := range 30 {
		addr := "10.40.0.99"
		if i%10 == 0 {
			addr = "10.41.0.1"
		}
		put(now.Add(-6*time.Hour+time.Minute+time.Duration(i)*10*time.Second), "bob", tokenB, addr)
	}
	put(now.Add(-20*time.Minute), "bob", "", "2001:db8:1::5")
	// An event without an address or a token, and one outside the day.
	put(now.Add(-5*time.Minute), "system", "", "")
	put(now.Add(-30*time.Hour), "ann", tokenA, "10.40.0.12")

	day := audit.Filter{From: now.Add(-24 * time.Hour), To: now}
	with := func(f func(*audit.Filter)) audit.Filter {
		c := day
		f(&c)
		return c
	}
	for _, c := range []struct {
		name string
		f    audit.Filter
		want int
	}{
		{"R-UI-037 what a user did: the actor", with(func(f *audit.Filter) { f.Actor = "ann" }), 25},
		{"R-UI-037 how a token was used: the token, in any case", with(func(f *audit.Filter) { f.Token = "C41D7A3E-2B8F-4C1A-9E0D-7F6B5A4C3D21" }), 24},
		{"R-UI-037 what an address did", with(func(f *audit.Filter) { f.Address = "10.40.0.12" }), 24},
		{"R-UI-037 what a network did: a /24 holds two addresses", with(func(f *audit.Filter) { f.Address = "10.40.0.0/24" }), 24 + 27},
		{"R-UI-037 a network's host bits are ignored", with(func(f *audit.Filter) { f.Address = "10.40.0.77/24" }), 24 + 27},
		{"R-UI-037 a /15 holds the next network too", with(func(f *audit.Filter) { f.Address = "10.40.0.0/15" }), 24 + 30},
		{"R-UI-037 an IPv6 address", with(func(f *audit.Filter) { f.Address = "2001:db8::7" }), 1},
		{"R-UI-037 an IPv6 network", with(func(f *audit.Filter) { f.Address = "2001:db8::/32" }), 2},
		{"R-UI-037 an IPv6 /48 leaves the other /48 out", with(func(f *audit.Filter) { f.Address = "2001:db8::/48" }), 1},
		{"R-UI-037 an IPv4 network holds no IPv6 address", with(func(f *audit.Filter) { f.Address = "0.0.0.0/0" }), 24 + 30},
		{"R-UI-037 the filters combine", with(func(f *audit.Filter) { f.Actor, f.Address = "bob", "10.41.0.0/16" }), 3},
	} {
		t.Run(c.name, func(t *testing.T) {
			events := pageAll(t, s, c.f, 100, false)
			rows, err := s.Rows(ctx, c.f, audit.Page{Limit: 1000})
			if err != nil {
				t.Fatal(err)
			}
			tl, err := s.Timeline(ctx, c.f)
			if err != nil {
				t.Fatal(err)
			}
			var counted int64
			for _, cell := range tl.Cells {
				counted += cell.Events
			}
			if len(events) != c.want || len(rows.Items) != c.want || counted != int64(c.want) {
				t.Fatalf("events %d, rows %d, counted %d, want %d", len(events), len(rows.Items), counted, c.want)
			}
		})
	}
	t.Run("R-UI-037 the strip of a day is 24 cells of an hour: an even spread fills each, a burst one", func(t *testing.T) {
		spread, err := s.Timeline(ctx, with(func(f *audit.Filter) { f.Token = tokenA }))
		if err != nil {
			t.Fatal(err)
		}
		if spread.Cell != time.Hour || len(spread.Cells) != 24 || !spread.Cells[23].Start.Add(time.Hour).Equal(spread.To) {
			t.Fatalf("cells %v × %d ending %v, to %v", spread.Cell, len(spread.Cells), spread.Cells[len(spread.Cells)-1].Start, spread.To)
		}
		for i, c := range spread.Cells {
			if c.Events != 1 {
				t.Fatalf("cell %d (%v): %d events, want 1", i, c.Start, c.Events)
			}
		}
		burst, err := s.Timeline(ctx, with(func(f *audit.Filter) { f.Token = tokenB }))
		if err != nil {
			t.Fatal(err)
		}
		for i, c := range burst.Cells {
			// The burst lies in the five minutes after a minute past six hours before the range's end: the cell that starts six hours before it.
			want := int64(0)
			if c.Start.Equal(burst.To.Add(-6 * time.Hour)) {
				want = 30
			}
			if c.Events != want {
				t.Fatalf("cell %d (%v): %d events, want %d", i, c.Start, c.Events, want)
			}
		}
	})
	t.Run("R-OPS-017 a malformed token or network is refused naming its parameter", func(t *testing.T) {
		for _, f := range []audit.Filter{with(func(f *audit.Filter) { f.Address = "10.40.0.0/33" }), with(func(f *audit.Filter) { f.Token = "abc" })} {
			_, err := s.Timeline(ctx, f)
			var ee *errs.Error
			if !errors.As(err, &ee) || len(ee.Fields) != 1 {
				t.Fatalf("%+v: %v", f, err)
			}
			if _, err := s.Rows(ctx, f, audit.Page{}); err == nil {
				t.Fatalf("rows of %+v answered", f)
			}
		}
		if _, err := s.Timeline(ctx, audit.Filter{From: now.Add(-401 * 24 * time.Hour), To: now}); errs.KindOf(err) != errs.Invalid {
			t.Fatalf("a range of 401 days: %v", err)
		}
	})
}
