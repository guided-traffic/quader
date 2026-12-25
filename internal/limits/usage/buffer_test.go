package usage

import (
	"context"
	"errors"
	"math"
	"strconv"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/limits"
	"github.com/guided-traffic/quader/internal/meta"
)

// TestR_LIM_027_AWellKnownMemberThroughTwoVirtualRepositoriesIsTwoRows: via_repository_id is part of the row's key (Q-LIM-63), so the
// usage of one serving repository reached through two virtual repositories, and directly, stays three rows, each naming its own.
func TestR_LIM_027_AWellKnownMemberThroughTwoVirtualRepositoriesIsTwoRows(t *testing.T) {
	b := NewBuffer(Options{})
	at := time.Unix(1_800_000_000, 0)
	user := limits.Subject{Kind: limits.KindUser, Ref: "u-1", Credential: "session"}
	for _, via := range []int64{5, 9, 0, 5} {
		b.Add(limits.UsageDelta{At: at, Subject: user, Place: limits.InstancePlace(), RepoID: 6, ViaRepoID: via, Requests: 1, Cached: 1024})
	}
	if len(b.rows) != 3 {
		t.Fatalf("%d rows, want 3", len(b.rows))
	}
	got := map[int64]int64{}
	for k, c := range b.rows {
		r := rowOf("5m", k, c)
		if r.Repo != 6 {
			t.Fatalf("row %+v names another serving repository", r)
		}
		got[r.Via] = r.RQ
	}
	if got[5] != 2 || got[9] != 1 || got[0] != 1 {
		t.Fatalf("requests by via = %v", got)
	}
}

// TestR_CLAMAV_010_ACertificateSubjectsRowNamesTheSerial: the usage row of a certificate subject keeps the certificate's serial as its
// credential, so a renewed certificate of the same subject is a second credential of one budget (Q-CLAMAV-12); an anonymous row keeps none.
func TestR_CLAMAV_010_ACertificateSubjectsRowNamesTheSerial(t *testing.T) {
	b := NewBuffer(Options{})
	at := time.Unix(1_800_000_000, 0)
	for _, s := range []limits.Subject{
		{Kind: limits.KindCertificate, Ref: "CN=scan-01.example.com", Credential: "a1b2c"},
		{Kind: limits.KindCertificate, Ref: "CN=scan-01.example.com", Credential: "a1b2d"},
		{Kind: limits.KindAnonymous, Ref: "198.51.100.7", Credential: "x"},
	} {
		b.Add(limits.UsageDelta{At: at, Subject: s, Place: limits.InstancePlace(), RepoID: 6, Requests: 1})
	}
	creds := map[string]bool{}
	for k := range b.rows {
		creds[string(k.kind)+"/"+k.credential] = true
	}
	if len(creds) != 3 || !creds["certificate/a1b2c"] || !creds["certificate/a1b2d"] || !creds["anonymous/"] {
		t.Fatalf("rows %v", creds)
	}
}

// TestR_LIM_028_ASumHoldsAtTheLargestCountAndAFlushSplitsWithoutLoss: two deltas of the largest count of one key, a Bastion's report
// of the security pass's D1, sum to the largest count instead of wrapping to a negative one, in the five-minute row, the hourly row
// and the limit events; the halves a flush writes when the store refuses a share hold every key once. The store's refusal and the
// set-aside are TestR_LIM_028_OneRowTheStoreRefusesHoldsNoOther (integration). Microseconds, no database.
func TestR_LIM_028_ASumHoldsAtTheLargestCountAndAFlushSplitsWithoutLoss(t *testing.T) {
	b := NewBuffer(Options{})
	at := time.Unix(1_800_000_000, 0)
	poisoned := limits.UsageDelta{
		At: at, Subject: limits.Subject{Kind: limits.KindAnonymous, Ref: "198.51.100.1"}, Place: limits.BastionPlace("b-1", "partners"),
		Requests: math.MaxInt64, Cached: math.MaxInt64, Events: []limits.EventDelta{{Figure: "requestsPerHour", Mode: limits.ModeEnforce, Count: math.MaxInt64}},
	}
	b.Add(poisoned)
	b.Add(poisoned)
	for i := range 7 {
		b.Add(limits.UsageDelta{At: at, Subject: limits.Subject{Kind: limits.KindAnonymous, Ref: "203.0.113." + strconv.Itoa(i)}, Place: limits.InstancePlace(), Requests: 1})
	}
	p := part{rows: b.rows, events: b.events}
	rows, events := p.statements()
	for _, r := range rows {
		if r.R == "198.51.100.1" && (r.RQ != math.MaxInt64 || r.CB != math.MaxInt64) {
			t.Fatalf("the %s row of the largest counts: %+v", r.G, r)
		}
	}
	for _, e := range events {
		if e.N != math.MaxInt64 {
			t.Fatalf("the %s limit event: %+v", e.G, e)
		}
	}
	if sum(math.MinInt64, -1) != math.MinInt64 || sum(3, -5) != -2 {
		t.Fatal("sum does not hold at the lower bound")
	}
	l, r := p.halves()
	if l.size()+r.size() != p.size() || l.size() == 0 || r.size() == 0 {
		t.Fatalf("halves of %d keys: %d and %d", p.size(), l.size(), r.size())
	}
	if back := l.with(r); back.size() != p.size() {
		t.Fatalf("the halves together hold %d of %d keys", back.size(), p.size())
	}
}

// failingRunner is a database that takes no flush; during a flush four new addresses are charged, each with a limit event.
type failingRunner struct {
	charge func()
}

func (r failingRunner) InTx(context.Context, func(meta.Tx) error) error {
	r.charge()
	return errors.New("no connection")
}

// TestR_LIM_028_TheBoundHoldsAcrossFailedFlushes: a batch the database did not take comes back by the rule of a new charge, so the
// buffer holds at most MaxKeys keys beside its overflow rows after any number of failed flushes, and no count is lost. Four addresses
// per flush, no database.
func TestR_LIM_028_TheBoundHoldsAcrossFailedFlushes(t *testing.T) {
	const maxKeys, flushes = 4, 3
	at := time.Unix(1_800_000_000, 0)
	added := 0
	var b *Buffer
	charge := func() {
		for range maxKeys {
			added++
			b.Add(limits.UsageDelta{
				At: at, Subject: limits.Subject{Kind: limits.KindAnonymous, Ref: "203.0.113." + strconv.Itoa(added)}, Place: limits.InstancePlace(),
				Requests: 1, Limits: limits.Figures{limits.RequestsPerHour: 7},
				Events: []limits.EventDelta{{Figure: "requestsPerHour", Mode: limits.ModeEnforce, Count: 1}},
			})
		}
	}
	b = NewBuffer(Options{MaxKeys: maxKeys, Runner: failingRunner{charge: charge}})
	charge()
	for range flushes {
		if err := b.Flush(context.Background()); err == nil {
			t.Fatal("the flush did not fail")
		}
	}
	keys, requests := 0, int64(0)
	for k, c := range b.rows {
		if requests += c.requests; k.ref != OverflowRef {
			keys++
		}
		if c.limits[limits.RequestsPerHour] != 7 {
			t.Errorf("the row of %s lost its limits", k.ref)
		}
	}
	eventKeys, events := 0, int64(0)
	for k, n := range b.events {
		if events += n; k.ref != OverflowRef {
			eventKeys++
		}
	}
	if keys > maxKeys || eventKeys > maxKeys {
		t.Errorf("%d rows and %d limit events beside the overflow rows, want at most %d", keys, eventKeys, maxKeys)
	}
	if requests != int64(added) || events != int64(added) {
		t.Errorf("%d requests and %d events of %d are left", requests, events, added)
	}
}
