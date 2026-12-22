package ship

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/journal"
	"github.com/guided-traffic/quader/internal/journal/journaltest"
)

type fakeOutbox struct {
	rows    []journal.OutboxRow
	deleted []string
	claims  int
}

func (o *fakeOutbox) Claim(_ context.Context, after string, limit int) ([]journal.OutboxRow, error) {
	o.claims++
	var out []journal.OutboxRow
	for _, r := range o.rows {
		if r.ID > after && len(out) < limit {
			r.Shipped = slices.Clone(r.Shipped)
			out = append(out, r)
		}
	}
	return out, nil
}

func (o *fakeOutbox) MarkShipped(_ context.Context, marks []journal.Shipped) error {
	for _, m := range marks {
		for i := range o.rows {
			if o.rows[i].ID == m.ID && !slices.Contains(o.rows[i].Shipped, m.Connection) {
				o.rows[i].Shipped = append(o.rows[i].Shipped, m.Connection)
			}
		}
	}
	return nil
}

func (o *fakeOutbox) Delete(_ context.Context, ids []string) error {
	o.deleted = append(o.deleted, ids...)
	o.rows = slices.DeleteFunc(o.rows, func(r journal.OutboxRow) bool { return slices.Contains(ids, r.ID) })
	return nil
}

func (o *fakeOutbox) Pending(context.Context) (int64, time.Duration, error) {
	return int64(len(o.rows)), 0, nil
}

// pendingOn is what quader_revocation_journal_pending{connection} counts: the rows whose object the connection does not hold.
func (o *fakeOutbox) pendingOn(conn string) int {
	n := 0
	for _, r := range o.rows {
		if !slices.Contains(r.Shipped, conn) {
			n++
		}
	}
	return n
}

// one is the target list of one connection default.
func one(st journal.Store, prefix string) []Target {
	return []Target{{Connection: "default", Store: st, Prefix: prefix}}
}

type fakeStore struct {
	puts   []string
	bodies map[string][]byte
	failAt int // the 1-based put that fails, 0 for none
}

func (s *fakeStore) Put(_ context.Context, key string, body []byte) error {
	if s.failAt > 0 && len(s.puts)+1 == s.failAt {
		return errors.New("store down")
	}
	s.puts = append(s.puts, key)
	if s.bodies == nil {
		s.bodies = map[string][]byte{}
	}
	s.bodies[key] = body
	return nil
}
func (s *fakeStore) List(context.Context, string, func(string) error) error { return nil }
func (s *fakeStore) Get(context.Context, string) ([]byte, error)            { return nil, errors.New("unused") }

func rows(n int) []journal.OutboxRow {
	at := time.Date(2026, 10, 28, 12, 0, 3, 0, time.UTC)
	ids := []string{"0192f0c4-0000-7000-8000-000000000001", "0192f0c4-0000-7000-8000-000000000002", "0192f0c4-0000-7000-8000-000000000003"}
	var out []journal.OutboxRow
	for i := range n {
		out = append(out, journal.OutboxRow{ID: ids[i], At: at.Add(time.Duration(i) * time.Second), Event: "token.revoked", Entry: json.RawMessage(`{"tokenId":"x"}`)})
	}
	return out
}

func TestR_HA_054_ShipWritesInIdOrderAndDeletesAfterTheObject(t *testing.T) {
	ob, st := &fakeOutbox{rows: rows(3)}, &fakeStore{}
	n, err := New(Options{Outbox: ob, Signer: journaltest.Signer(), Targets: one(st, "quader")}).Ship(t.Context())
	if err != nil || n != 3 {
		t.Fatalf("Ship = %d, %v; want 3", n, err)
	}
	want := []string{
		"quader/_journal/revocations/2026/10/28/0192f0c4-0000-7000-8000-000000000001.json",
		"quader/_journal/revocations/2026/10/28/0192f0c4-0000-7000-8000-000000000002.json",
		"quader/_journal/revocations/2026/10/28/0192f0c4-0000-7000-8000-000000000003.json",
	}
	if !slices.Equal(st.puts, want) {
		t.Errorf("keys = %v, want %v", st.puts, want)
	}
	if len(ob.rows) != 0 || len(ob.deleted) != 3 {
		t.Errorf("the outbox keeps %d rows after %d deletions", len(ob.rows), len(ob.deleted))
	}
}

func TestR_HA_054_ShipStopsAtTheFirstFailureAndKeepsTheRest(t *testing.T) {
	ob, st := &fakeOutbox{rows: rows(3)}, &fakeStore{failAt: 2}
	n, err := New(Options{Outbox: ob, Signer: journaltest.Signer(), Targets: one(st, "quader")}).Ship(t.Context())
	if err == nil || n != 1 {
		t.Fatalf("Ship = %d, %v; want one shipped and an error", n, err)
	}
	if len(ob.rows) != 2 || ob.rows[0].ID != "0192f0c4-0000-7000-8000-000000000002" {
		t.Errorf("the rows from the failed one on must stay: %v", ob.rows)
	}
	st.failAt = 0
	if n, err := New(Options{Outbox: ob, Signer: journaltest.Signer(), Targets: one(st, "quader")}).Ship(t.Context()); err != nil || n != 2 {
		t.Fatalf("Ship after the store returned = %d, %v; want 2", n, err)
	}
}

func TestR_HA_054_ShipIsIdempotentInBytes(t *testing.T) {
	st := &fakeStore{}
	for range 2 {
		ob := &fakeOutbox{rows: rows(1)}
		if _, err := New(Options{Outbox: ob, Signer: journaltest.Signer(), Targets: one(st, "")}).Ship(t.Context()); err != nil {
			t.Fatal(err)
		}
	}
	if len(st.puts) != 2 || st.puts[0] != st.puts[1] || len(st.bodies) != 1 {
		t.Errorf("a row shipped twice must produce one key: %v", st.puts)
	}
}

func TestR_HA_054_DiscardDeletesWithoutObjects(t *testing.T) {
	ob := &fakeOutbox{rows: rows(2)}
	n, err := New(Options{Outbox: ob, Discard: true}).Ship(t.Context())
	if err != nil || n != 2 || len(ob.rows) != 0 {
		t.Fatalf("Ship = %d, %v, rows left %d; want the journal switched off to drain the outbox", n, err, len(ob.rows))
	}
}

// recordingOutbox is an outbox that keeps what [journal.SignedRecorder] was told.
type recordingOutbox struct {
	*fakeOutbox
	signed map[string]time.Time
	fail   error
}

func (o *recordingOutbox) RecordSigned(_ context.Context, newest map[string]time.Time) error {
	if o.fail != nil {
		return o.fail
	}
	for id, at := range newest {
		o.signed[id] = at
	}
	return nil
}

// TestR_ARCH_021_TheOutboxLearnsWhichKeySignedUntilWhen: the time of the newest entry per signing key is recorded before a row leaves
// the outbox, so no entry is in the journal alone whose key the status does not know (Q-HA-590). Unit, milliseconds, entries of a few
// bytes.
func TestR_ARCH_021_TheOutboxLearnsWhichKeySignedUntilWhen(t *testing.T) {
	ob, st := &recordingOutbox{fakeOutbox: &fakeOutbox{rows: rows(3)}, signed: map[string]time.Time{}, fail: errors.New("database down")}, &fakeStore{}
	last := ob.rows[2].At
	if n, err := New(Options{Outbox: ob, Signer: journaltest.Signer(), Targets: one(st, "quader")}).Ship(t.Context()); err == nil || n != 0 || len(ob.rows) != 3 {
		t.Fatalf("Ship = %d, %v with %d rows left; want no row deleted while the key is not recorded", n, err, len(ob.rows))
	}
	ob.fail = nil
	// The active key changed before the rows went out for good: they are signed again, under the same keys of the bucket.
	if n, err := New(Options{Outbox: ob, Signer: journaltest.Signer("2027-01", "2026-10"), Targets: one(st, "quader")}).Ship(t.Context()); err != nil || n != 3 {
		t.Fatalf("Ship = %d, %v; want 3", n, err)
	}
	if len(ob.signed) != 1 || !ob.signed["2027-01"].Equal(last) {
		t.Errorf("recorded %v, want 2027-01 until %s", ob.signed, last)
	}
	if len(st.puts) != 6 || len(st.bodies) != 3 {
		t.Errorf("%d puts to %d keys, want 6 to 3", len(st.puts), len(st.bodies))
	}
}

// TestR_HA_054_NothingIsShippedUnsigned: without the installation's id or its keys the rows wait in the outbox. Unit, milliseconds.
func TestR_HA_054_NothingIsShippedUnsigned(t *testing.T) {
	ob, st := &fakeOutbox{rows: rows(2)}, &fakeStore{}
	signer := func(context.Context) (*journal.Authenticator, error) { return nil, errors.New("database down") }
	if n, err := New(Options{Outbox: ob, Signer: signer, Targets: one(st, "")}).Ship(t.Context()); err == nil || n != 0 || len(st.puts) != 0 || len(ob.rows) != 2 {
		t.Fatalf("Ship = %d, %v, %d puts, %d rows left", n, err, len(st.puts), len(ob.rows))
	}
}
