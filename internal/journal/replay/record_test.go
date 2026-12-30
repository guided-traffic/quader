package replay

import (
	"bytes"
	"context"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/journal"
	"github.com/guided-traffic/quader/internal/meta"
)

// TestR_HA_054_ARecordIsPassedOverByTheReplayAndHandedToItsReader: the entry of a handler that only records costs a replay no
// transaction, no line and no count, and Check returns it beside what the replay would leave out. No database.
func TestR_HA_054_ARecordIsPassedOverByTheReplayAndHandedToItsReader(t *testing.T) {
	applied := 0
	journal.Register(journal.Handler{Domain: "test", Events: []string{"recordtest.record"}, Record: true})
	journal.Register(journal.Handler{
		Domain: "test", Events: []string{"recordtest.removal"},
		Apply: func(_ context.Context, _ meta.Tx, _ journal.Env, o journal.Object) (journal.Result, error) {
			applied++
			return o.Result(journal.Applied, ""), nil
		},
	})
	s := &memStore{objs: map[string][]byte{}}
	now := time.Date(2026, 10, 28, 12, 0, 0, 0, time.UTC)
	put(t, s, 1, now.Add(time.Second), "recordtest.record")
	put(t, s, 2, now.Add(2*time.Second), "recordtest.removal")
	put(t, s, 3, now.Add(3*time.Second), "recordtest.record")
	broken := put(t, s, 4, now.Add(4*time.Second), "recordtest.record")
	s.objs[journal.Key(prefix, broken)] = []byte(`{}`) // does not authenticate

	r := New(Options{DB: &fakeRunner{}, Reader: reader(s, now)})
	found, err := r.Check(t.Context(), journal.ReplayOptions{RestoredTo: now})
	if err != nil || len(found.LeftOut) != 1 || len(found.Records) != 2 || found.Records[0].ID != id(1) || found.Records[1].ID != id(3) {
		t.Fatalf("Check = %+v, %v; want the two records and the object that does not authenticate", found, err)
	}
	if applied != 0 {
		t.Fatal("Check applied an entry")
	}
	var out bytes.Buffer
	sum, err := r.Replay(t.Context(), journal.ReplayOptions{RestoredTo: now, Out: &out})
	if err != nil || applied != 1 || len(sum.Results) != 1 || sum.Counts[journal.Applied] != 1 || sum.Counts[journal.Skipped] != 1 {
		t.Fatalf("Replay = %+v, %v; want one entry applied, one object left out and no result of a record", sum, err)
	}
	if strings.Contains(out.String(), "recordtest.record") || strings.Contains(out.String(), id(1)) {
		t.Errorf("the replay printed a record:\n%s", out.String())
	}
}
