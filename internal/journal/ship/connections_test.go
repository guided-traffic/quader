package ship

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/blob"
	"github.com/guided-traffic/quader/internal/blob/blobtest"
	"github.com/guided-traffic/quader/internal/blob/object"
	"github.com/guided-traffic/quader/internal/config"
	"github.com/guided-traffic/quader/internal/journal/journaltest"
)

// TestR_STOR_059_TheJournalGoesToEveryConnection ships over two in-memory stores through the connection store (unit, about
// 0.01 s, entries of less than 1 KiB).
func TestR_STOR_059_TheJournalGoesToEveryConnection(t *testing.T) {
	first, second := blobtest.New(), blobtest.New()
	down := errors.New("connection down")
	second.SetFault(func(op, _ string) error {
		if op == "put" {
			return &object.StoreError{Op: op, Kind: object.KindTransient, Err: down}
		}
		return nil
	})
	targets := []Target{
		{Connection: "default", Store: NewConnectionStore(first, "sha256"), Prefix: "quader"},
		{Connection: "secondary", Store: NewConnectionStore(second, "md5"), Prefix: "q2"},
	}
	ob := &fakeOutbox{rows: rows(1)}
	key := "_journal/revocations/2026/10/28/0192f0c4-0000-7000-8000-000000000001.json"

	n, err := New(Options{Outbox: ob, Signer: journaltest.Signer(), Targets: targets}).Ship(t.Context())
	if n != 0 || !errors.Is(err, down) || !strings.Contains(err.Error(), "secondary") {
		t.Fatalf("Ship with the second store failing = %d, %v; want nothing deleted and the second connection named", n, err)
	}
	if _, ok := first.Data("quader/" + key); !ok {
		t.Fatal("the entry did not reach the first connection")
	}
	if len(ob.rows) != 1 || len(ob.rows[0].Shipped) != 1 || ob.rows[0].Shipped[0] != "default" {
		t.Fatalf("the outbox row must stay with one shipped mark: %+v", ob.rows)
	}
	if ob.pendingOn("secondary") != 1 || ob.pendingOn("default") != 0 {
		t.Fatalf("pending: default %d, secondary %d; want 0 and 1", ob.pendingOn("default"), ob.pendingOn("secondary"))
	}

	second.SetFault(nil)
	puts := first.Count("put")
	if n, err := New(Options{Outbox: ob, Signer: journaltest.Signer(), Targets: targets}).Ship(t.Context()); n != 1 || err != nil {
		t.Fatalf("Ship after the fault was lifted = %d, %v; want the row deleted", n, err)
	}
	a, _ := first.Data("quader/" + key)
	b, ok := second.Data("q2/" + key)
	if !ok || string(a) != string(b) || len(ob.rows) != 0 {
		t.Fatalf("the entry is not on both connections (%v) or the row stays (%d)", ok, len(ob.rows))
	}
	if first.Count("put") != puts {
		t.Error("the connection that held the object was written again")
	}
}

// TestR_STOR_059_AConnectionThatIsDownDelaysOnlyItsOwnCopies: one run walks the whole outbox past the rows a connection that is
// down cannot take, and writes every row to the connection that answers.
func TestR_STOR_059_AConnectionThatIsDownDelaysOnlyItsOwnCopies(t *testing.T) {
	up, down := &fakeStore{}, &fakeStore{failAt: 1}
	ob := &fakeOutbox{rows: rows(3)}
	_, err := New(Options{Outbox: ob, Signer: journaltest.Signer(), Targets: []Target{
		{Connection: "default", Store: down, Prefix: "quader"}, {Connection: "secondary", Store: up, Prefix: "quader"},
	}, Batch: 2}).Ship(t.Context())
	if err == nil {
		t.Fatal("no error for the connection that is down")
	}
	if len(up.puts) != 3 || len(down.puts) != 0 || ob.claims != 2 {
		t.Fatalf("puts on the answering connection %d, on the one down %d, claims %d; want 3, 0, 2", len(up.puts), len(down.puts), ob.claims)
	}
	if ob.pendingOn("default") != 3 || ob.pendingOn("secondary") != 0 {
		t.Fatalf("pending: default %d, secondary %d", ob.pendingOn("default"), ob.pendingOn("secondary"))
	}
}

// TestR_BAK_025_ADisplacedReplicaShipsNoJournalEntry ships through a connection's guard whose fence a restore set (backup-and-restore.md
// Q-BAK-137, Q-BAK-139): the guard refuses the write before a request leaves, the row stays in the old database's outbox, nothing lies
// below _journal/ that a later restore of the restored installation would replay, and the run ends without an error, so the job does
// not fail (unit, about 0.01 s, one entry of less than 1 KiB).
func TestR_BAK_025_ADisplacedReplicaShipsNoJournalEntry(t *testing.T) {
	m := blobtest.New()
	fence := &blob.Fence{}
	fence.Displace(blob.Displacement{Connection: "default", Incarnation: "inc-of-the-restore", At: time.Now()})
	g := blob.NewGuard(m, config.StorageS3Breaker{FailureThreshold: 1, OpenDuration: time.Minute}, blob.WithGuardFence(fence))
	ob := &fakeOutbox{rows: rows(1)}

	s := New(Options{Outbox: ob, Signer: journaltest.Signer(), Targets: []Target{{Connection: "default", Store: NewConnectionStore(g, "sha256"), Prefix: "quader"}}})
	n, err := s.Ship(t.Context())
	if n != 0 || err != nil || !s.Stopped() {
		t.Fatalf("Ship on a displaced replica = %d, %v, stopped %v; want nothing shipped, no error, the shipper stopped", n, err, s.Stopped())
	}
	if keys := m.Keys("quader/_journal/"); len(keys) != 0 || m.Count("put") != 0 {
		t.Fatalf("a displaced replica wrote %v (%d puts)", keys, m.Count("put"))
	}
	if len(ob.rows) != 1 || len(ob.rows[0].Shipped) != 0 || len(ob.deleted) != 0 {
		t.Fatalf("the row must stay unshipped in the outbox: %+v, deleted %v", ob.rows, ob.deleted)
	}
	if g.Open() {
		t.Error("the fence's refusal opened the circuit")
	}
}

// displacingStore displaces the replica's fence once the store under it took after objects: a restore that claims the location while
// a run ships.
type displacingStore struct {
	*ConnectionStore
	fence *blob.Fence
	after int
	puts  int
}

func (s *displacingStore) Put(ctx context.Context, key string, body []byte) error {
	if s.puts == s.after {
		s.fence.Displace(blob.Displacement{Connection: "default", Incarnation: "inc-of-the-restore", At: time.Now()})
	}
	s.puts++
	return s.ConnectionStore.Put(ctx, key, body)
}

// TestR_BAK_025_ADisplacedShipperLogsOnceAndStopsRetrying: a restore displaces the replica in the middle of a run (Q-BAK-139). The rows
// shipped before stay shipped, the run ends at the first refusal without an error, one ERROR line says so, and the runs the trigger
// would start every ship_interval afterwards neither read the outbox nor write, log or fail. Unit, milliseconds, three entries of less
// than 1 KiB.
func TestR_BAK_025_ADisplacedShipperLogsOnceAndStopsRetrying(t *testing.T) {
	m := blobtest.New()
	fence := &blob.Fence{}
	g := blob.NewGuard(m, config.StorageS3Breaker{FailureThreshold: 1, OpenDuration: time.Minute}, blob.WithGuardFence(fence))
	ob := &fakeOutbox{rows: rows(3)}
	var logs bytes.Buffer
	s := New(Options{
		Outbox: ob, Signer: journaltest.Signer(), Targets: []Target{{Connection: "default", Store: &displacingStore{ConnectionStore: NewConnectionStore(g, "sha256"), fence: fence, after: 1}, Prefix: "quader"}},
		Log: slog.New(slog.NewTextHandler(&logs, nil)),
	})

	n, err := s.Ship(t.Context())
	if n != 1 || err != nil || !s.Stopped() {
		t.Fatalf("the run a restore displaced = %d, %v, stopped %v; want the first row shipped, no error, the shipper stopped", n, err, s.Stopped())
	}
	if len(ob.rows) != 2 || m.Count("put") != 1 {
		t.Fatalf("%d rows stay and %d objects were written; want the two the fence refused and the one before it", len(ob.rows), m.Count("put"))
	}
	claims := ob.claims
	for range 3 {
		if n, err := s.Ship(t.Context()); n != 0 || err != nil {
			t.Fatalf("a run after the displacement = %d, %v; want nothing and no error", n, err)
		}
	}
	if ob.claims != claims || m.Count("put") != 1 || len(ob.rows) != 2 {
		t.Fatalf("the runs after the displacement read the outbox %d times and wrote %d objects", ob.claims-claims, m.Count("put")-1)
	}
	if got := strings.Count(logs.String(), "level=ERROR"); got != 1 || !strings.Contains(logs.String(), "inc-of-the-restore") ||
		strings.Contains(logs.String(), "level=WARN") {
		t.Fatalf("the log has %d ERROR lines, want one that names the marker and no warning:\n%s", got, logs.String())
	}
}
