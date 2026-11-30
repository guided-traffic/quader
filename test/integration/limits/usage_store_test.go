//go:build integration

package limits

import (
	"context"
	"encoding/json"
	"math"
	"sync"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/audit"
	"github.com/guided-traffic/quader/internal/limits"
	"github.com/guided-traffic/quader/internal/limits/usage"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
	"github.com/guided-traffic/quader/test/integration/testenv"
)

// setAsides keeps the limits.usage.set_aside events it is given.
type setAsides struct {
	mu      sync.Mutex
	details []map[string]any
}

func (s *setAsides) RecordTx(context.Context, meta.Tx, audit.Event) error { return nil }
func (s *setAsides) Record(_ context.Context, ev audit.Event) {
	if ev.Type != audit.EventLimitsUsageSetAside {
		return
	}
	var d map[string]any
	_ = json.Unmarshal(ev.Details, &d)
	s.mu.Lock()
	s.details = append(s.details, d)
	s.mu.Unlock()
}

func (s *setAsides) tables() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []string
	for _, d := range s.details {
		t, _ := d["table"].(string)
		out = append(out, t)
	}
	return out
}

// TestR_LIM_028_OneRowTheStoreRefusesHoldsNoOther (the security pass's D1, against PostgreSQL): a Bastion's place holds a row of the
// largest count, and a second report of it brings its sum past the range of bigint (22003, which the same test confirmed on the code
// before the repair: every flush failed and kept the main installation's own row, the read failed, the cleanup stopped at its fold).
// The flush sets the poisoned key aside with limits.usage.set_aside and writes the main installation's row beside it; a read of a
// subject whose rows sum past the range answers the largest count; the cleanup sets aside the fold's group that the store refuses,
// folds the other one and runs its later steps. Rows only, about 1 s with the stack.
func TestR_LIM_028_OneRowTheStoreRefusesHoldsNoOther(t *testing.T) {
	st := testenv.NewStack(t, testenv.StackOptions{Name: "usagestore"})
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	db, err := postgres.Open(ctx, st.DatabaseConfig(), "usagestore", "worker", testenv.Quiet())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(db.Close)
	aside := &setAsides{}
	now := time.Now().UTC()
	bastion := limits.BastionPlace("0192f1c4-0000-7000-8000-0000000000b1", "partners")
	poisoned := limits.UsageDelta{At: now, Subject: limits.Subject{Kind: limits.KindAnonymous, Ref: "198.51.100.1"}, Place: bastion, Requests: math.MaxInt64}
	own := limits.UsageDelta{
		At: now, Subject: limits.Subject{Kind: limits.KindAnonymous, Ref: "203.0.113.9"}, Place: limits.InstancePlace(), Requests: 1,
		Events: []limits.EventDelta{{Figure: "requestsPerHour", Mode: limits.ModeAudit, Count: 1}},
	}

	b := usage.NewBuffer(usage.Options{Runner: db, Audit: aside})
	b.Add(poisoned)
	if err := b.Flush(ctx); err != nil {
		t.Fatalf("the first flush: %v", err)
	}
	b.Add(poisoned)
	b.Add(own)
	if err := b.Flush(ctx); err != nil {
		t.Fatalf("the flush with the poisoned key: %v", err)
	}
	if got := aside.tables(); len(got) != 1 || got[0] != "usage_bucket" {
		t.Fatalf("set aside %v, want the one poisoned key", got)
	}
	if n := st.Number(`SELECT count(*) FROM usage_bucket WHERE place = 'instance' AND subject_ref = '203.0.113.9' AND requests = 1`); n != 2 {
		t.Fatalf("%d rows of the main installation's own place, want its five-minute and its hourly row", n)
	}
	if n := st.Number(`SELECT count(*) FROM usage_limit_event WHERE place = 'instance'`); n != 2 {
		t.Fatalf("%d limit events of the main installation's own place, want 2", n)
	}
	if err := b.Flush(ctx); err != nil {
		t.Fatalf("a later flush: %v", err)
	}

	// A second five-minute row of the poisoned subject: its sum is past the range, the read answers the largest count.
	st.Exec(`INSERT INTO usage_bucket (granularity, bucket_start, subject_kind, subject_ref, place, requests)
	         VALUES ('5m', to_timestamp($2) - interval '5 minutes', 'anonymous', '198.51.100.1', $1, 9223372036854775807)`,
		bastion.Key(), now.Unix()-now.Unix()%300)
	err = db.InTx(ctx, func(tx meta.Tx) error {
		ptx, _ := postgres.Unwrap(tx)
		rows, err := q.New(ptx).UsageTotals(ctx, q.UsageTotalsParams{
			Granularity: "5m", Since: now.Add(-time.Hour).Format(time.RFC3339), Repos: []int64{}, Kinds: []string{"anonymous"}, Place: bastion.Key(),
		})
		if err == nil && (len(rows) != 1 || rows[0].Requests != math.MaxInt64) {
			t.Errorf("the read of the Bastion's place: %+v", rows)
		}
		return err
	})
	if err != nil {
		t.Fatalf("the read of a sum past the range: %v", err)
	}

	// Thirty days later: one group of the fold sums past the range and is set aside, the other is folded, the later steps run.
	st.Exec(`INSERT INTO usage_bucket (granularity, bucket_start, subject_kind, subject_ref, place, requests)
	         VALUES ('1h', $2::timestamptz - interval '31 days', 'anonymous', '198.51.100.3', $1, 9223372036854775807),
	                ('1h', $2::timestamptz - interval '31 days', 'anonymous', '198.51.100.4', $1, 9223372036854775807),
	                ('1h', $2::timestamptz - interval '31 days', 'technical_token', 'tt-1', $1, 5),
	                ('5m', $2::timestamptz - interval '26 hours', 'anonymous', '198.51.100.5', 'instance', 1)`, bastion.Key(), now)
	res, err := usage.Cleanup(ctx, db, aside, now, 0)
	if err != nil || res.SetAside != 1 || res.Folded != 1 {
		t.Fatalf("cleanup: %+v %v", res, err)
	}
	if got := aside.tables(); len(got) != 2 || got[1] != "usage_daily_summary" {
		t.Fatalf("set aside %v, want the anonymous group of the fold", got)
	}
	if n := st.Number(`SELECT count(*) FROM usage_daily_summary WHERE subject_kind = 'technical_token' AND requests = 5`); n != 1 {
		t.Fatalf("%d daily sums of the group the store takes, want 1", n)
	}
	if n := st.Number(`SELECT count(*) FROM usage_bucket WHERE (granularity = '1h' AND bucket_start < $1::timestamptz - interval '30 days')
	                     OR (granularity = '5m' AND bucket_start < $1::timestamptz - interval '25 hours')`, now); n != 0 {
		t.Fatalf("%d rows past their retention left", n)
	}
}
