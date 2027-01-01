package job

import (
	"bytes"
	"cmp"
	"context"
	"crypto/ecdsa"
	"crypto/ed25519"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/sha512"
	"crypto/x509"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"maps"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/prometheus/client_golang/prometheus"
	dto "github.com/prometheus/client_model/go"
	"github.com/secure-systems-lab/go-securesystemslib/dsse"

	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/signatures"
	"github.com/guided-traffic/quader/internal/signatures/anchors"
	"github.com/guided-traffic/quader/internal/signatures/gate"
	"github.com/guided-traffic/quader/internal/signatures/scheme"
	"github.com/guided-traffic/quader/internal/signatures/scheme/rawkey"
	"github.com/guided-traffic/quader/internal/signatures/scheme/rawkey/pki"
	"github.com/guided-traffic/quader/internal/signatures/scheme/rawkey/pki/pkitest"
	"github.com/guided-traffic/quader/internal/signatures/scheme/sigstore"
	"github.com/guided-traffic/quader/internal/signatures/scheme/sigstore/sigstoretest"
	"github.com/guided-traffic/quader/internal/signatures/shipped"
	"github.com/guided-traffic/quader/internal/signatures/store"
	"github.com/guided-traffic/quader/internal/signatures/trust"
)

// runner runs a transaction function without a database: the fake store takes the nil transaction.
type runner struct{}

func (runner) InTx(_ context.Context, fn func(tx meta.Tx) error) error { return fn(nil) }

// fakeStore records what the job writes; the methods a test does not reach panic through the nil interface.
type fakeStore struct {
	Store
	mu        sync.Mutex
	ordered   bool
	queue     []store.Check
	before    signatures.State
	defers    []store.Deferral
	results   map[int64]signatures.Result
	invalids  []int64
	parts     map[int64]int
	trustRows []store.TrustRow
	deleted   []int64
	integrity map[int64]signatures.State
	keyIDs    map[int64][]string
	sigs      map[int64]trust.Signature
	reach     map[int64][]string
	failed    []string
	failure   string
	stored    []shipped.Refreshed
	// notNewer makes StoreTrustRoot store nothing, as for a refresh whose TUF version is not newer; stats is what Stats answers.
	notNewer bool
	// keptRoot is what KeptTUFRoot answers; rootRefused is what StoreTrustRoot refuses a refresh with.
	keptRoot    []byte
	rootRefused error
	stats       store.Stats
	// rootsHeld, rootsRun and rootsErr are what RootsHeld answers.
	rootsHeld bool
	// trustPending is what TrustPending answers.
	trustPending bool
	rootsRun     time.Time
	rootsErr     error
	// epoch is the anchor epoch a write holds (HoldEpoch); a test raises it to stand for a change of anchors during a run.
	epoch int64
	// material is what TrustMaterial answers, at the epoch of now when live; batches are the sizes TrustMissing and TrustStale were asked
	// for, rows the epoch of each signature's trust rows.
	material store.TrustMaterial
	live     bool
	batches  []int
	rows     map[int64]int64
	// held is what Held answers, heldEpoch what HeldEpoch answers and SetHeldEpoch records.
	held      []int64
	heldEpoch int64
	// arrived are the rows whose deferral Defer does not write: a blob they wait for committed since the check's read.
	arrived map[int64]bool
	// renamed are the rows whose verdict WriteCheck does not write: a record renamed their object since the check's read (Q-SIG-497);
	// schemes is the scheme each WriteCheck was handed.
	renamed map[int64]bool
	schemes map[int64]string
	// keys is what the upstream keys of every signature are read from; a test changes it to stand for a save of them during a check.
	keys store.KeysSource
	// refused are the errors the database answers to a row's verdict.
	refused map[int64]error
}

func newFake() *fakeStore {
	return &fakeStore{
		results: map[int64]signatures.Result{}, parts: map[int64]int{}, integrity: map[int64]signatures.State{}, keyIDs: map[int64][]string{},
		sigs: map[int64]trust.Signature{}, reach: map[int64][]string{}, schemes: map[int64]string{},
		rows: map[int64]int64{},
	}
}

func (f *fakeStore) DueChecks(_ context.Context, limit int, inFlight []int64) ([]store.Check, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	queue := slices.Clone(f.queue)
	if f.ordered {
		byOrder(queue) // as SignatureDueRows orders them
	}
	var out []store.Check
	for _, c := range queue {
		if !slices.Contains(inFlight, c.Signature.ID) && len(out) < limit {
			out = append(out, c)
		}
	}
	return out, nil
}

func (f *fakeStore) take(id int64) {
	f.queue = slices.DeleteFunc(f.queue, func(c store.Check) bool { return c.Signature.ID == id })
}

func (f *fakeStore) WriteCheck(_ context.Context, _ meta.Tx, id int64, scheme string, r signatures.Result, _ time.Time) (signatures.State, bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.schemes[id] = scheme
	if err := f.refused[id]; err != nil {
		return "", false, err
	}
	if f.renamed[id] {
		return "", false, nil
	}
	f.results[id] = r
	f.take(id)
	return f.before, true, nil
}

func (f *fakeStore) Defer(_ context.Context, _ meta.Tx, d store.Deferral) (bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.arrived[d.ID] {
		return false, nil
	}
	f.defers = append(f.defers, d)
	f.take(d.ID)
	return true, nil
}

func (f *fakeStore) AddParts(_ context.Context, _ meta.Tx, id int64, parts int) (int64, error) {
	f.parts[id] = parts
	return int64(parts - 1), nil
}

func (f *fakeStore) RecordInvalid(_ context.Context, _ meta.Tx, id int64) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.invalids = append(f.invalids, id)
	return nil
}

func (f *fakeStore) UpstreamKeys(_ context.Context, ids []int64) (map[int64]store.UpstreamKeys, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	out := map[int64]store.UpstreamKeys{}
	for _, id := range ids {
		out[id] = store.UpstreamKeys{Source: f.keys}
	}
	return out, nil
}

func (f *fakeStore) KeysInForce(_ context.Context, _ meta.Tx, _ int64, source store.KeysSource) (bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return source == f.keys, nil
}

func (f *fakeStore) TrustOf(_ context.Context, _ meta.Tx, ids []int64) ([]trust.Signature, error) {
	var out []trust.Signature
	for _, id := range ids {
		if s, ok := f.sigs[id]; ok {
			out = append(out, s)
		}
	}
	return out, nil
}

func (f *fakeStore) HoldTrust(_ context.Context, _ meta.Tx, ids []int64) (map[int64]time.Time, error) {
	out := map[int64]time.Time{}
	for _, id := range ids {
		if s, ok := f.sigs[id]; ok {
			out[id] = s.CheckedAt
		}
	}
	return out, nil
}

func (f *fakeStore) ReachingProjects(_ context.Context, _ meta.Tx, ids []int64, projects []string) (map[int64][]string, error) {
	out := map[int64][]string{}
	for _, id := range ids {
		for _, p := range f.reach[id] {
			if slices.Contains(projects, p) {
				out[id] = append(out[id], p)
			}
		}
	}
	return out, nil
}

func (f *fakeStore) WriteTrust(_ context.Context, _ meta.Tx, epoch int64, ids []int64, rows []store.TrustRow) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, id := range ids {
		f.rows[id] = epoch
	}
	f.trustRows = append(f.trustRows, rows...)
	return nil
}

func (f *fakeStore) DeleteTrust(_ context.Context, _ meta.Tx, ids []int64) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.deleted = append(f.deleted, ids...)
	for _, id := range ids {
		delete(f.rows, id)
	}
	return nil
}

func (f *fakeStore) SetIntegrity(_ context.Context, _ meta.Tx, id int64, state signatures.State, _ string) (bool, error) {
	f.integrity[id] = state
	return true, nil
}

func (f *fakeStore) AddKeyIDs(_ context.Context, _ meta.Tx, id int64, keyIDs []string) error {
	f.keyIDs[id] = append(f.keyIDs[id], keyIDs...)
	return nil
}

func (f *fakeStore) TrustRootFailed(_ context.Context, code, detail string) error {
	f.failed, f.failure = append(f.failed, code), detail
	return nil
}

func (f *fakeStore) KeptTUFRoot(context.Context) ([]byte, error) { return f.keptRoot, nil }

// StoreTrustRoot records the refresh and, as the store does on every success, its confirmation at the job's clock (t0).
func (f *fakeStore) StoreTrustRoot(_ context.Context, r shipped.Refreshed) (bool, error) {
	if f.rootRefused != nil {
		return false, f.rootRefused
	}
	f.stored = append(f.stored, r)
	f.stats.RootCheckedAt = t0
	return !f.notNewer, nil
}

func (f *fakeStore) Stats(context.Context) (store.Stats, error) { return f.stats, nil }

func (f *fakeStore) HoldEpoch(context.Context, meta.Tx) (int64, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.epoch, nil
}

func (f *fakeStore) TrustMaterial(context.Context) (store.TrustMaterial, error) {
	m := f.material
	if f.live {
		m.Epoch = f.epoch
	}
	return m, nil
}

func (f *fakeStore) HoldTrustMaterial(ctx context.Context, _ meta.Tx) (store.TrustMaterial, bool, error) {
	m, err := f.TrustMaterial(ctx)
	return m, true, err
}

func (f *fakeStore) DropOtherTrust(context.Context, int) (int64, error) { return 0, nil }

func (f *fakeStore) HeldEpoch(context.Context) (int64, error) { return f.heldEpoch, nil }

func (f *fakeStore) Held(context.Context, meta.Tx) ([]int64, error) { return slices.Clone(f.held), nil }

// SetHeldEpoch records epoch while the anchor epoch a write holds is still it, as SignatureSetHeldEpoch does.
func (f *fakeStore) SetHeldEpoch(_ context.Context, _ meta.Tx, epoch int64) (bool, error) {
	if f.epoch != epoch {
		return false, nil
	}
	f.heldEpoch = epoch
	return true, nil
}

// TrustMissing answers the signatures of sigs after afterID without a row, in id order.
func (f *fakeStore) TrustMissing(_ context.Context, _ meta.Tx, afterID int64, limit int) ([]trust.Signature, error) {
	f.batches = append(f.batches, limit)
	var out []trust.Signature
	for id, s := range f.sigs {
		if _, ok := f.rows[id]; !ok && id > afterID {
			out = append(out, s)
		}
	}
	slices.SortFunc(out, func(a, b trust.Signature) int { return cmp.Compare(a.ID, b.ID) })
	return out[:min(limit, len(out))], nil
}

// TrustStale answers the signatures of sigs after a place whose row is older than epoch, the oldest first.
func (f *fakeStore) TrustStale(_ context.Context, _ meta.Tx, after store.StaleRow, epoch int64, limit int) ([]trust.Signature, []store.StaleRow, error) {
	f.batches = append(f.batches, limit)
	order := func(a, b store.StaleRow) int {
		return cmp.Or(cmp.Compare(a.Epoch, b.Epoch), cmp.Compare(a.SignatureID, b.SignatureID))
	}
	var places []store.StaleRow
	for id, at := range f.rows {
		if p := (store.StaleRow{Epoch: at, SignatureID: id}); at < epoch && order(p, after) > 0 {
			places = append(places, p)
		}
	}
	slices.SortFunc(places, order)
	places = places[:min(limit, len(places))]
	out := make([]trust.Signature, len(places))
	for i, p := range places {
		out[i] = f.sigs[p.SignatureID]
	}
	return out, places, nil
}

// rollback runs a transaction function as the database does: what it wrote to the fake store is undone when it fails. One transaction
// at a time (the tests that use it run one check in flight).
type rollback struct{ f *fakeStore }

func (r rollback) InTx(_ context.Context, fn func(tx meta.Tx) error) error {
	f := r.f
	f.mu.Lock()
	results, queue, invalids, rows, deleted := maps.Clone(f.results), slices.Clone(f.queue), slices.Clone(f.invalids),
		slices.Clone(f.trustRows), slices.Clone(f.deleted)
	integrity, epochs := maps.Clone(f.integrity), maps.Clone(f.rows)
	f.mu.Unlock()
	err := fn(nil)
	if err != nil {
		f.mu.Lock()
		f.results, f.queue, f.invalids, f.trustRows, f.deleted, f.integrity, f.rows = results, queue, invalids, rows, deleted, integrity, epochs
		f.mu.Unlock()
	}
	return err
}

type nopRun struct{ result any }

func (r *nopRun) SetResult(v any) error {
	r.result = v
	return nil
}

var t0 = time.Date(2026, 11, 21, 12, 0, 0, 0, time.UTC)

func (f *fakeStore) RootsHeld(context.Context) (bool, time.Time, error) {
	return f.rootsHeld, f.rootsRun, f.rootsErr
}

func (f *fakeStore) RemoveOrphans(context.Context, meta.Tx, int) (int64, int64, error) {
	return 0, 0, nil
}

func (f *fakeStore) Discovery(context.Context) (int64, time.Time, error) { return 0, t0, nil }

func (f *fakeStore) RetryFailed(context.Context) (int64, error) { return 0, nil }

func (f *fakeStore) TrustPending(context.Context) (bool, error) { return f.trustPending, nil }

func newJob(t *testing.T, f *fakeStore, o Options) *Job {
	t.Helper()
	o.DB, o.Store = runner{}, f
	o.Log = slog.New(slog.NewTextHandler(io.Discard, nil))
	if o.Now == nil {
		o.Now = func() time.Time { return t0 }
	}
	j, err := New(o)
	if err != nil {
		t.Fatal(err)
	}
	return j
}

func due(id int64, priority int, notBefore time.Time) store.Check {
	return store.Check{
		Signature:    signatures.Signature{ID: id, Priority: priority, NotBefore: notBefore, Role: signatures.RolePublisher, State: signatures.StatePending},
		Object:       signatures.Object{Scheme: signatures.SchemeNotationJWS, Size: 10, Raw: []byte("x")},
		ObjectStored: true, SubjectStored: true,
	}
}

// TestR_SIG_011_TheOrderTheBackoffAndTheAttempts: the due rows are worked by priority, then not_before, then id; a check that could not
// run spends an attempt and is due again after a doubling back-off from one minute; after the last attempt it is failed. The deferral
// carries the arrivals its read found, which the store compares (Q-SIG-494).
func TestR_SIG_011_TheOrderTheBackoffAndTheAttempts(t *testing.T) {
	t.Run("order by priority and time", func(t *testing.T) {
		cs := []store.Check{
			due(5, 3, t0), due(4, 1, t0.Add(time.Minute)), due(3, 1, t0), due(2, 0, t0.Add(time.Hour)), due(1, 1, t0),
		}
		byOrder(cs)
		var got []int64
		for _, c := range cs {
			got = append(got, c.Signature.ID)
		}
		if want := []int64{2, 1, 3, 4, 5}; !slices.Equal(got, want) {
			t.Fatalf("order %v, want %v", got, want)
		}
	})
	t.Run("the loop asks again for every free slot, so an upload that arrives meanwhile goes first", func(t *testing.T) {
		f := newFake()
		f.ordered = true
		f.queue = []store.Check{due(1, 3, t0), due(2, 1, t0), due(3, 1, t0.Add(-time.Minute))}
		var order []int64
		j := newJob(t, f, Options{Concurrency: 1})
		j.check = func(_ context.Context, in scheme.Input, _ time.Duration) (scheme.Output, error) {
			f.mu.Lock()
			order = append(order, in.ID)
			if in.ID == 3 {
				f.queue = append(f.queue, due(4, signatures.PriorityUpload, t0))
			}
			f.mu.Unlock()
			return scheme.Output{Result: signatures.Result{State: signatures.StateUnsupported, Role: in.Role}}, nil
		}
		w := &work{j: j, sc: buildScopes(store.TrustMaterial{}, scheme.Limits{}, j.o.Log)}
		n, more, err := w.loop(context.Background(), time.Time{})
		if err != nil || more || n != 4 {
			t.Fatalf("loop: %d, %v, %v", n, more, err)
		}
		if want := []int64{3, 4, 2, 1}; !slices.Equal(order, want) {
			t.Fatalf("checked %v, want %v", order, want)
		}
	})
	t.Run("the slice ends the loop and leaves the rest", func(t *testing.T) {
		f := newFake()
		f.queue = []store.Check{due(1, 1, t0), due(2, 1, t0)}
		now := t0
		j := newJob(t, f, Options{Concurrency: 1, Now: func() time.Time { return now }})
		j.check = func(_ context.Context, in scheme.Input, _ time.Duration) (scheme.Output, error) {
			now = now.Add(time.Hour)
			return scheme.Output{Result: signatures.Result{State: signatures.StateUnsupported, Role: in.Role}}, nil
		}
		w := &work{j: j, sc: buildScopes(store.TrustMaterial{}, scheme.Limits{}, j.o.Log)}
		n, more, err := w.loop(context.Background(), t0.Add(time.Minute))
		if err != nil || !more || n != 1 {
			t.Fatalf("loop: %d, %v, %v", n, more, err)
		}
	})
	t.Run("back-off", func(t *testing.T) {
		for attempt, want := range map[int]time.Duration{
			1: time.Minute, 2: 2 * time.Minute, 3: 4 * time.Minute, 4: 8 * time.Minute, 10: 6 * time.Hour, 40: 6 * time.Hour,
		} {
			if got := Backoff(attempt); got != want {
				t.Errorf("Backoff(%d) = %s, want %s", attempt, got, want)
			}
		}
	})
	t.Run("attempts", func(t *testing.T) {
		f := newFake()
		j := newJob(t, f, Options{MaxAttempts: 3})
		j.check = func(context.Context, scheme.Input, time.Duration) (scheme.Output, error) {
			return scheme.Output{}, scheme.ErrTransient
		}
		w := &work{j: j, sc: buildScopes(store.TrustMaterial{}, scheme.Limits{}, j.o.Log)}
		first := due(1, 1, t0)
		last := due(2, 1, t0)
		last.Signature.Attempts = 2
		first.Arrivals, last.Arrivals = 4, 9 // handed back as read: the store writes no deferral over a later arrival
		for _, c := range []store.Check{first, last} {
			if err := w.one(context.Background(), c); err != nil {
				t.Fatal(err)
			}
		}
		want := []store.Deferral{
			{ID: 1, Arrivals: 4, Spend: 1, NotBefore: t0.Add(time.Minute), Due: true, State: signatures.StatePending},
			{ID: 2, Arrivals: 9, Spend: 1, Due: false, State: signatures.StateFailed},
		}
		if !slices.Equal(f.defers, want) {
			t.Fatalf("deferred %+v, want %+v", f.defers, want)
		}
	})
	t.Run("a last attempt the store did not write tells no gate it failed", func(t *testing.T) {
		f := newFake()
		f.arrived = map[int64]bool{1: true}
		var signalled int
		j := newJob(t, f, Options{MaxAttempts: 1, Signal: func([32]byte) { signalled++ }})
		j.check = func(context.Context, scheme.Input, time.Duration) (scheme.Output, error) {
			return scheme.Output{}, scheme.ErrTransient
		}
		w := &work{j: j, sc: buildScopes(store.TrustMaterial{}, scheme.Limits{}, j.o.Log)}
		if err := w.one(context.Background(), due(1, 1, t0)); err != nil {
			t.Fatal(err)
		}
		if signalled != 0 || len(f.defers) != 0 {
			t.Fatalf("signalled %d, deferred %+v", signalled, f.defers)
		}
	})
}

// TestR_SIG_011_TheDecisionsOfOneRow: a subject that is not stored waits (pending, subject_missing, not due) without a check, except
// npm's registry signature, whose subject is its message; an invalid verdict records signature.invalid once; a verdict whose object
// holds more parts adds their rows; a verdict without a trust step removes the signature's trust rows.
func TestR_SIG_011_TheDecisionsOfOneRow(t *testing.T) {
	checked := 0
	setup := func(state signatures.State, parts int) (*fakeStore, *work) {
		f := newFake()
		f.epoch = 3
		j := newJob(t, f, Options{})
		j.check = func(_ context.Context, in scheme.Input, _ time.Duration) (scheme.Output, error) {
			checked++
			return scheme.Output{Result: signatures.Result{State: state, Role: in.Role}, Parts: parts}, nil
		}
		return f, &work{j: j, sc: buildScopes(store.TrustMaterial{Epoch: 3}, scheme.Limits{}, j.o.Log)}
	}
	t.Run("subject missing waits", func(t *testing.T) {
		f, w := setup(signatures.StateValid, 0)
		c := due(1, 1, t0)
		c.SubjectStored, c.Arrivals = false, 2
		if err := w.one(context.Background(), c); err != nil {
			t.Fatal(err)
		}
		want := []store.Deferral{{ID: 1, Arrivals: 2, Due: false, State: signatures.StatePending, Reason: signatures.ReasonSubjectMissing}}
		if !slices.Equal(f.defers, want) || checked != 0 {
			t.Fatalf("deferred %+v, checked %d", f.defers, checked)
		}
	})
	t.Run("npm's message needs no blob", func(t *testing.T) {
		c := due(1, 1, t0)
		c.SubjectStored, c.Signature.SubjectName, c.Signature.SignedDigest = false, "left-pad@1.3.0", make([]byte, 32)
		if waitsForSubject(c) {
			t.Fatal("an npm registry signature waits for a blob")
		}
	})
	t.Run("invalid records the event once", func(t *testing.T) {
		f, w := setup(signatures.StateInvalid, 0)
		if err := w.one(context.Background(), due(7, 1, t0)); err != nil {
			t.Fatal(err)
		}
		f.before = signatures.StateInvalid
		if err := w.one(context.Background(), due(7, 1, t0)); err != nil {
			t.Fatal(err)
		}
		if !slices.Equal(f.invalids, []int64{7}) {
			t.Fatalf("signature.invalid for %v, want once for 7", f.invalids)
		}
		if !slices.Equal(f.deleted, []int64{7, 7}) {
			t.Fatalf("trust rows removed for %v", f.deleted)
		}
	})
	t.Run("parts and trust rows", func(t *testing.T) {
		f, w := setup(signatures.StateValid, 3)
		f.sigs[9] = trust.Signature{ID: 9, State: signatures.StateValid, ReceivedAt: t0}
		if err := w.one(context.Background(), due(9, 1, t0)); err != nil {
			t.Fatal(err)
		}
		if f.parts[9] != 3 {
			t.Fatalf("parts %v", f.parts)
		}
		if len(f.trustRows) != 1 || f.trustRows[0].State != trust.StateUntrusted || f.trustRows[0].Project != "" {
			t.Fatalf("trust rows %+v", f.trustRows)
		}
	})
	t.Run("a verdict of a scheme the object no longer holds writes nothing beside it", func(t *testing.T) {
		f, w := setup(signatures.StateInvalid, 3)
		f.renamed = map[int64]bool{4: true}
		c := due(4, 1, t0)
		c.Object.Scheme = signatures.SchemeUnknown
		if err := w.one(context.Background(), c); err != nil {
			t.Fatal(err)
		}
		if f.schemes[4] != signatures.SchemeUnknown {
			t.Fatalf("the store was handed the scheme %q, want the one the check read", f.schemes[4])
		}
		if len(f.results)+len(f.parts)+len(f.invalids)+len(f.deleted)+len(f.trustRows) != 0 {
			t.Fatalf("beside a verdict not written: results %v, parts %v, invalid %v, trust removed %v, trust rows %v",
				f.results, f.parts, f.invalids, f.deleted, f.trustRows)
		}
	})
	t.Run("the receipt is the earlier of object and subject", func(t *testing.T) {
		c := due(1, 1, t0)
		c.Object.FirstSeenAt, c.SubjectCreatedAt = t0, t0.Add(-time.Hour)
		if got := receivedAt(c); !got.Equal(t0.Add(-time.Hour)) {
			t.Fatalf("received %s", got)
		}
	})
}

// TestR_SIG_011_ARowTheDatabaseRefusesNeverEndsTheRun: a verdict the database refuses for its data spends an attempt of its row
// alone, with the back-off, and is failed after the last; the run checks the row behind it and ends without an error, and the log names
// the signature and the SQLSTATE. Any other error of the database ends the run. Unit, the fake store, milliseconds.
func TestR_SIG_011_ARowTheDatabaseRefusesNeverEndsTheRun(t *testing.T) {
	run := func(t *testing.T, refusal error) (*fakeStore, string, int64, error) {
		t.Helper()
		f := newFake()
		f.ordered = true
		last := due(2, 1, t0)
		last.Signature.Attempts = 4
		f.queue = []store.Check{due(1, 1, t0), last, due(3, 1, t0)}
		f.refused = map[int64]error{1: refusal, 2: refusal}
		var log bytes.Buffer
		j := newJob(t, f, Options{Concurrency: 1, MaxAttempts: 5})
		j.o.Log = slog.New(slog.NewTextHandler(&log, nil))
		j.check = func(_ context.Context, in scheme.Input, _ time.Duration) (scheme.Output, error) {
			return scheme.Output{Result: signatures.Result{State: signatures.StateUnsupported, Role: in.Role}}, nil
		}
		n, _, err := (&work{j: j, sc: buildScopes(store.TrustMaterial{}, scheme.Limits{}, j.o.Log)}).loop(context.Background(), time.Time{})
		return f, log.String(), n, err
	}

	t.Run("refused for its data", func(t *testing.T) {
		f, log, n, err := run(t, fmt.Errorf("write: %w", &pgconn.PgError{Code: "23514", Message: "violates a check constraint"}))
		if err != nil || n != 3 {
			t.Fatalf("the run checked %d rows and ended with %v; want 3 and no error", n, err)
		}
		want := []store.Deferral{
			{ID: 1, Spend: 1, NotBefore: t0.Add(time.Minute), Due: true, State: signatures.StatePending},
			{ID: 2, Spend: 1, State: signatures.StateFailed},
		}
		if !slices.Equal(f.defers, want) {
			t.Errorf("deferred %+v, want %+v", f.defers, want)
		}
		if _, ok := f.results[3]; !ok || len(f.results) != 1 {
			t.Errorf("results %+v, want the third row's alone", f.results)
		}
		if !strings.Contains(log, "signature=1 ") || !strings.Contains(log, "SQLSTATE 23514") {
			t.Errorf("the log names neither the signature nor the SQLSTATE: %s", log)
		}
	})
	t.Run("another error of the database ends the run", func(t *testing.T) {
		gone := &pgconn.PgError{Code: "57P01", Message: "terminating connection"}
		f, _, n, err := run(t, gone)
		if !errors.Is(err, gone) || n != 1 || len(f.defers) != 0 {
			t.Fatalf("the run checked %d rows, deferred %+v and ended with %v; want 1, none and the database's error", n, f.defers, err)
		}
	})
}

// TestR_SIG_011_AnObjectNotStoredYetIsACheckThatCouldNotRun: a format names a signature's object by its digest before it stores it (a
// manifest a referrers tag lists, R-SIG-026; a chart's provenance layer, R-OCI-060), and the job checks the row in between. Such a check
// could not run: an attempt spent and due again after the back-off, the arrivals of its read handed to the store's compare (Q-SIG-494),
// never a verdict, so the object's commit takes it up (Q-SIG-496). An object whose blob has a row but whose content is gone is read and
// malformed; an attachment without a signature (scheme unknown, an SBOM a referrers tag lists) waits for nothing and is unsupported. Unit,
// milliseconds, the job's real check over an object store in memory that holds none of the objects.
func TestR_SIG_011_AnObjectNotStoredYetIsACheckThatCouldNotRun(t *testing.T) {
	manifest := sha256.Sum256([]byte("a cosign referrer's manifest the referrers tag lists"))
	layer := sha256.Sum256([]byte("a chart's provenance layer"))
	chart := sha256.Sum256([]byte("the chart layer"))
	listed := signatures.Object{SHA256: manifest, Scheme: signatures.SchemeCosignLegacy, ItemBlob: manifest, Size: 600}
	provenance := signatures.Object{SHA256: layer, Scheme: signatures.SchemeOpenPGP, ItemBlob: layer, Size: 600}
	sbom := signatures.Object{SHA256: manifest, Scheme: signatures.SchemeUnknown, ItemBlob: manifest, Size: 600}
	run := func(t *testing.T, o signatures.Object, stored bool, role string) *fakeStore {
		t.Helper()
		f := newFake()
		j := newJob(t, f, Options{Blobs: pkitest.NewBlobs()})
		w := &work{j: j, sc: buildScopes(store.TrustMaterial{}, scheme.Limits{}, j.o.Log)}
		c := due(1, 1, t0)
		c.Object, c.ObjectStored, c.Signature.Role, c.Arrivals = o, stored, role, 3
		if o.Scheme == signatures.SchemeOpenPGP {
			c.Signature.ContentBlob, c.Signature.ContentLocator = layer, "provenance:sha256:"+hex.EncodeToString(chart[:])
		}
		if err := w.one(context.Background(), c); err != nil {
			t.Fatal(err)
		}
		return f
	}
	for name, o := range map[string]signatures.Object{"a manifest the referrers tag lists": listed, "a chart's provenance layer": provenance} {
		t.Run(name+" not stored yet could not run", func(t *testing.T) {
			f := run(t, o, false, signatures.RolePublisher)
			want := []store.Deferral{{ID: 1, Arrivals: 3, Spend: 1, NotBefore: t0.Add(time.Minute), Due: true, State: signatures.StatePending}}
			if r, ok := f.results[1]; ok || !slices.Equal(f.defers, want) {
				t.Fatalf("verdict %+v (written %v), deferred %+v; want no verdict and %+v", r, ok, f.defers, want)
			}
		})
		t.Run(name+" whose content is gone is malformed", func(t *testing.T) {
			f := run(t, o, true, signatures.RolePublisher)
			if r := f.results[1]; r.State != signatures.StateMalformed || len(f.defers) != 0 {
				t.Fatalf("verdict %s %s, deferred %+v; want malformed", r.State, r.Reason, f.defers)
			}
		})
	}
	t.Run("an SBOM the referrers tag lists waits for nothing", func(t *testing.T) {
		f := run(t, sbom, false, signatures.RoleAttestation)
		if r := f.results[1]; r.State != signatures.StateUnsupported || r.Reason != signatures.ReasonSchemeUnknown || len(f.defers) != 0 {
			t.Fatalf("verdict %s %s, deferred %+v; want unsupported, scheme_unknown", r.State, r.Reason, f.defers)
		}
	})
}

// ecdsaAnchor is a public-key anchor of a key made by the test, with npm's keyid.
func ecdsaAnchor(t *testing.T, id int64, scope string) (*ecdsa.PrivateKey, anchors.Anchor) {
	t.Helper()
	k, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	der, err := x509.MarshalPKIXPublicKey(&k.PublicKey)
	if err != nil {
		t.Fatal(err)
	}
	m := anchors.Material{PublicKey: &anchors.PublicKeyMaterial{Keys: []anchors.PublicKeyEntry{{
		PEM: string(pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: der})), KeyID: testKeyID,
	}}}}
	p, err := anchors.Parse(anchors.KindPublicKey, m)
	if err != nil {
		t.Fatal(err)
	}
	return k, anchors.Anchor{ID: id, Scope: scope, Key: "k", Kind: anchors.KindPublicKey, Enabled: true, Material: m, Parsed: p}
}

func noKey(t *testing.T, id int64, k *ecdsa.PrivateKey, msg string) trust.Signature {
	t.Helper()
	d := sha256.Sum256([]byte(msg))
	sig, err := ecdsa.SignASN1(rand.Reader, k, d[:])
	if err != nil {
		t.Fatal(err)
	}
	other := sha256.Sum256([]byte("another message"))
	return trust.Signature{
		ID: id, Scheme: signatures.SchemeNPMRegistry, State: signatures.StateNoKey, SignedDigest: other[:], DigestAlg: "sha256",
		ReceivedAt: t0, KeyIDs: []string{testKeyID},
		Evidence: &scheme.Evidence{Key: &scheme.KeyEvidence{Kind: rawkey.KindECDSA, Signature: sig, KeyID: testKeyID, Hash: "sha256"}},
	}
}

// attestation is the row the check leaves of a DSSE envelope k signed, with no key known.
func attestation(t *testing.T, id int64, k ed25519.PrivateKey) trust.Signature {
	t.Helper()
	const payloadType = "application/vnd.in-toto+json"
	subject := sha256.Sum256([]byte("app"))
	stmt := fmt.Appendf(nil, `{"_type":"https://in-toto.io/Statement/v1","subject":[{"name":"app","digest":{"sha256":"%x"}}],`+
		`"predicateType":"https://slsa.dev/provenance/v1","predicate":{}}`, subject)
	doc := fmt.Appendf(nil, `{"mediaType":"application/vnd.dev.sigstore.bundle.v0.3+json","verificationMaterial":{"publicKey":{}},`+
		`"dsseEnvelope":{"payload":%q,"payloadType":%q,"signatures":[{"sig":%q}]}}`, base64.StdEncoding.EncodeToString(stmt), payloadType,
		base64.StdEncoding.EncodeToString(ed25519.Sign(k, dsse.PAE(payloadType, stmt))))
	out, err := sigstore.Check(context.Background(), scheme.Input{Scheme: signatures.SchemeSigstoreBundle, Raw: doc, Subject: subject})
	if err != nil || out.Result.State != signatures.StateNoKey {
		t.Fatalf("state %s, error %v", out.Result.State, err)
	}
	return trust.Signature{
		ID: id, Scheme: signatures.SchemeSigstoreBundle, State: out.Result.State, SignedDigest: out.Result.SignedDigest,
		DigestAlg: out.Result.DigestAlg, Evidence: out.Evidence, ReceivedAt: t0,
	}
}

// TestR_SIG_012_TheTrustStepPerSignature: the scopes are the installation's and one per project with anchors of its own while the
// switch is on; a signature gets a row in the installation's scope and in each project scope that reaches it; a block wins over every
// anchor; a no_key signature an anchor's key verifies becomes valid, one an installation anchor's key the issuer names refutes becomes
// invalid with no trust row and its event, unless a key of a project that reaches it verifies it; a project anchor's refuting key leaves it
// as it is and its project's row untrusted, and a project's keys are never handed to the integrity check (anchors only add).
func TestR_SIG_012_TheTrustStepPerSignature(t *testing.T) {
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	key, projectAnchor := ecdsaAnchor(t, 11, anchors.ScopeProject)
	material := func(switchOn bool) store.TrustMaterial {
		return store.TrustMaterial{
			Epoch: 4, ProjectAnchors: switchOn,
			Anchors: []store.ScopedAnchor{{Anchor: projectAnchor, Project: "p-web"}},
		}
	}
	t.Run("every scope has the installation's bounds", func(t *testing.T) {
		limits := scheme.Limits{MinRSABits: 3072}
		if sc := buildScopes(material(true), limits, log); sc.inst.Limits != limits || sc.projects["p-web"].Limits != limits {
			t.Fatalf("installation %+v, project %+v, want %+v", sc.inst.Limits, sc.projects["p-web"].Limits, limits)
		}
	})
	t.Run("scopes follow the switch", func(t *testing.T) {
		if sc := buildScopes(material(true), scheme.Limits{}, log); !slices.Equal(sc.projectIDs, []string{"p-web"}) || len(sc.inst.Anchors) != 0 ||
			len(sc.keys.Public) != 0 {
			t.Fatalf("scopes with the switch on: %v, %d installation anchors, %d keys", sc.projectIDs, len(sc.inst.Anchors), len(sc.keys.Public))
		}
		if sc := buildScopes(material(false), scheme.Limits{}, log); len(sc.projectIDs) != 0 {
			t.Fatalf("scopes with the switch off: %v", sc.projectIDs)
		}
	})
	t.Run("a project's key makes a no_key signature valid and internal in the project only, by the project's authority of its time", func(t *testing.T) {
		tsa, m := pkitest.NewTSA(t), material(true)
		m.Anchors = append(m.Anchors, store.ScopedAnchor{Project: "p-web", Anchor: anchors.Anchor{
			ID: 13, Scope: anchors.ScopeProject, Kind: anchors.KindCA, Enabled: true,
			Parsed: &anchors.Parsed{CA: &anchors.ParsedCA{Certificates: []*x509.Certificate{tsa.Root}, Use: anchors.UseTimestamping}},
		}})
		now := time.Now()
		expired := *m.Anchors[0].Anchor.Parsed
		expired.Public = slices.Clone(expired.Public)
		expired.Public[0].Expires = now.Add(-time.Hour)
		m.Anchors[0].Anchor.Parsed = &expired
		sc := buildScopes(m, scheme.Limits{}, log)
		sig := noKey(t, 1, key, "m")
		d := sha256.Sum256([]byte("m"))
		sig.SignedDigest, sig.ReceivedAt = d[:], now
		sig.Evidence.Timestamps = []scheme.Timestamp{{Time: now.Add(-2 * time.Hour), Chain: [][]byte{tsa.Leaf.Raw, tsa.Root.Raw}}}
		got := decide(sig, sc, []string{"p-web", "p-gone"})
		if got.integrity != signatures.StateValid || len(got.rows) != 2 {
			t.Fatalf("decision %+v", got)
		}
		if got.rows[0].Project != "" || got.rows[0].State != trust.StateUntrusted || len(got.rows[0].TimeAnchorIDs) != 0 {
			t.Errorf("installation row %+v", got.rows[0])
		}
		if got.rows[1].Project != "p-web" || got.rows[1].State != trust.StateInternal || !slices.Equal(got.rows[1].AnchorIDs, []int64{11}) ||
			!slices.Equal(got.rows[1].TimeAnchorIDs, []int64{13}) {
			t.Errorf("project row %+v", got.rows[1])
		}
	})
	t.Run("a project's Ed25519 key makes an attestation it signed valid and internal in the project only", func(t *testing.T) {
		pub, edKey, err := ed25519.GenerateKey(rand.Reader)
		if err != nil {
			t.Fatal(err)
		}
		a := projectAnchor
		a.Parsed = &anchors.Parsed{Public: []anchors.ParsedKey{{Key: pub, SHA256: pki.KeyID(pub)}}}
		sc := buildScopes(store.TrustMaterial{ProjectAnchors: true, Anchors: []store.ScopedAnchor{{Anchor: a, Project: "p-web"}}}, scheme.Limits{}, log)
		got := decide(attestation(t, 4, edKey), sc, []string{"p-web"})
		if got.integrity != signatures.StateValid || len(got.rows) != 2 || got.rows[0].State != trust.StateUntrusted ||
			got.rows[1].Project != "p-web" || got.rows[1].State != trust.StateInternal {
			t.Fatalf("decision %+v", got)
		}
	})
	t.Run("a project's refuting key leaves the verdict of every other project alone", func(t *testing.T) {
		f := newFake()
		sc := buildScopes(material(true), scheme.Limits{}, log)
		f.sigs[2] = noKey(t, 2, key, "signed something else")
		f.reach[2] = []string{"p-web"}
		if _, err := applyTrust(context.Background(), nil, f, sc, "", []int64{2}); err != nil {
			t.Fatal(err)
		}
		if _, ok := f.integrity[2]; ok || len(f.invalids) != 0 || len(f.deleted) != 0 || len(f.trustRows) != 2 ||
			f.trustRows[1].Project != "p-web" || f.trustRows[1].State != trust.StateUntrusted {
			t.Fatalf("integrity %v, events %v, removed %v, rows %+v", f.integrity, f.invalids, f.deleted, f.trustRows)
		}
	})
	t.Run("an installation anchor's refuting key makes it invalid, without rows, with its event", func(t *testing.T) {
		f := newFake()
		instKey, instAnchor := ecdsaAnchor(t, 12, anchors.ScopeInstallation)
		sc := buildScopes(store.TrustMaterial{Epoch: 4, Anchors: []store.ScopedAnchor{{Anchor: instAnchor}}}, scheme.Limits{}, log)
		f.sigs[2] = noKey(t, 2, instKey, "signed something else")
		f.reach[2] = []string{"p-web"}
		if _, err := applyTrust(context.Background(), nil, f, sc, "", []int64{2}); err != nil {
			t.Fatal(err)
		}
		if f.integrity[2] != signatures.StateInvalid || !slices.Equal(f.invalids, []int64{2}) || !slices.Equal(f.deleted, []int64{2}) ||
			len(f.trustRows) != 0 {
			t.Fatalf("integrity %v, events %v, removed %v, rows %+v", f.integrity, f.invalids, f.deleted, f.trustRows)
		}
	})
	t.Run("a project's key that verifies it wins over the installation's that refutes it, where the project reaches it", func(t *testing.T) {
		_, edKey, err := ed25519.GenerateKey(rand.Reader)
		if err != nil {
			t.Fatal(err)
		}
		signer := edKey.Public().(ed25519.PublicKey)
		a := projectAnchor
		a.Parsed = &anchors.Parsed{Public: []anchors.ParsedKey{{Key: signer, SHA256: pki.KeyID(signer)}}}
		_, named := ecdsaAnchor(t, 12, anchors.ScopeInstallation)
		sc := buildScopes(store.TrustMaterial{ProjectAnchors: true, Anchors: []store.ScopedAnchor{{Anchor: named}, {Anchor: a, Project: "p-web"}}},
			scheme.Limits{}, log)
		for name, sig := range map[string]trust.Signature{
			"asked by the trust step": misnamed(attestation(t, 5, edKey), func(k *scheme.KeyEvidence) { k.KeyID = testKeyID }),
			"asked by the check":      misnamed(attestation(t, 5, edKey), func(k *scheme.KeyEvidence) { k.Refuted = true }),
		} {
			got := decide(sig, sc, []string{"p-web"})
			if got.integrity != signatures.StateValid || len(got.rows) != 2 || got.rows[0].State != trust.StateUntrusted ||
				got.rows[1].Project != "p-web" || got.rows[1].State != trust.StateInternal {
				t.Errorf("%s: decision %+v", name, got)
			}
			f := newFake()
			f.sigs[5] = sig
			if _, err := applyTrust(context.Background(), nil, f, sc, "", []int64{5}); err != nil {
				t.Fatal(err)
			}
			if f.integrity[5] != signatures.StateInvalid || !slices.Equal(f.invalids, []int64{5}) || len(f.trustRows) != 0 {
				t.Errorf("%s, no project reaches it: integrity %v, events %v, rows %+v", name, f.integrity, f.invalids, f.trustRows)
			}
		}
	})
	t.Run("a block wins", func(t *testing.T) {
		sc := buildScopes(material(true), scheme.Limits{}, log)
		sc.blocks = []trust.Block{{ID: 5, Kind: trust.BlockKeyID, Value: testKeyID}}
		sig := noKey(t, 3, key, "m")
		d := sha256.Sum256([]byte("m"))
		sig.SignedDigest = d[:]
		got := decide(sig, sc, []string{"p-web"})
		for _, r := range got.rows {
			if r.State != trust.StateBlocked || r.BlockID != 5 {
				t.Errorf("row %+v is not blocked", r)
			}
		}
	})
}

// misnamed is sig with its key evidence changed.
func misnamed(sig trust.Signature, change func(*scheme.KeyEvidence)) trust.Signature {
	change(sig.Evidence.Key)
	return sig
}

// TestR_SIG_012_ARefutedSignatureIsInvalidOnce: a check that answers no_key with a named key that refuted leaves the signature invalid by
// the trust step of the same write. The event signature.invalid is recorded when it was not invalid before the check and never again, and
// evidence above its bound, which no later key could be asked about, makes it invalid by the check's own write. The metric of the checks
// counts it as invalid. Unit, milliseconds; one
// document of 700 KB, above the bound.
func TestR_SIG_012_ARefutedSignatureIsInvalidOnce(t *testing.T) {
	_, edKey, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name    string
		before  signatures.State
		tooLong bool
		events  []int64
	}{
		{"a first check", signatures.StatePending, false, []int64{1}},
		{"no_key before", signatures.StateNoKey, false, []int64{1}},
		{"invalid before", signatures.StateInvalid, false, nil},
		{"evidence above its bound", signatures.StatePending, true, []int64{1}},
		{"evidence above its bound, invalid before", signatures.StateInvalid, true, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			sig := misnamed(attestation(t, 1, edKey), func(k *scheme.KeyEvidence) { k.Refuted = true })
			f := newFake()
			f.before, f.queue = tc.before, []store.Check{due(1, 1, t0)}
			m, err := NewMetrics(prometheus.NewRegistry())
			if err != nil {
				t.Fatal(err)
			}
			j := newJob(t, f, Options{Concurrency: 1, Metrics: m})
			j.check = func(_ context.Context, in scheme.Input, _ time.Duration) (scheme.Output, error) {
				ev := *sig.Evidence
				if tc.tooLong {
					ev.Chain = [][]byte{make([]byte, maxEvidence)}
				} else {
					f.sigs[1] = sig
				}
				return scheme.Output{Result: signatures.Result{State: signatures.StateNoKey, Role: in.Role}, Evidence: &ev}, nil
			}
			w := &work{j: j, sc: buildScopes(store.TrustMaterial{}, scheme.Limits{}, j.o.Log)}
			if _, _, err := w.loop(context.Background(), time.Time{}); err != nil {
				t.Fatal(err)
			}
			state, reason := f.results[1].State, f.results[1].Reason
			if !tc.tooLong {
				state, reason = f.integrity[1], signatures.ReasonSignatureMismatch
			}
			if state != signatures.StateInvalid || reason != signatures.ReasonSignatureMismatch || !slices.Equal(f.invalids, tc.events) ||
				!slices.Equal(f.deleted, []int64{1}) || len(f.trustRows) != 0 {
				t.Fatalf("state %s (%s), events %v, rows removed %v, rows %+v; want invalid, events %v", state, reason, f.invalids, f.deleted, f.trustRows, tc.events)
			}
			var counted dto.Metric
			if err := m.checks.WithLabelValues(signatures.SchemeNotationJWS, string(signatures.StateInvalid)).Write(&counted); err != nil || counted.GetCounter().GetValue() != 1 {
				t.Errorf("the checks counted as invalid: %v, %v; want 1", counted.GetCounter().GetValue(), err)
			}
		})
	}
}

// TestR_SIG_066_AKeyTheTrustStepLearntIsBlockedAtOnce: a raw signature of cosign sign-blob carries no key ID and reads no_key at its
// check; the trust step verifies it with an installation anchor's key, makes it valid and adds the key's SHA-256 to its key IDs in the
// same write, so that a block of that key created after the trust row makes the gate's subtraction refuse it before the trust job runs
// again. Without the added identifier the subtraction kept it internal (the security read before the beta). Unit, milliseconds.
func TestR_SIG_066_AKeyTheTrustStepLearntIsBlockedAtOnce(t *testing.T) {
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	key, anchor := ecdsaAnchor(t, 21, anchors.ScopeInstallation)
	sc := buildScopes(store.TrustMaterial{Epoch: 4, Anchors: []store.ScopedAnchor{{Anchor: anchor}}}, scheme.Limits{}, log)
	sig := noKey(t, 7, key, "m")
	d := sha256.Sum256([]byte("m"))
	sig.SignedDigest, sig.KeyIDs, sig.Scheme = d[:], nil, signatures.SchemePublicKey
	sig.Evidence.Key.KeyID = ""
	f := newFake()
	f.sigs[7] = sig
	if _, err := applyTrust(context.Background(), nil, f, sc, "", []int64{7}); err != nil {
		t.Fatal(err)
	}
	keySHA := anchor.Parsed.Public[0].SHA256
	if f.integrity[7] != signatures.StateValid || !slices.Contains(f.keyIDs[7], keySHA) {
		t.Fatalf("integrity %v, key IDs added %v, want valid with %s", f.integrity[7], f.keyIDs[7], keySHA)
	}
	snap := &gate.Snapshot{
		Anchors: map[int64]gate.Anchor{21: {ID: 21, Scope: anchors.ScopeInstallation, Key: "k", Enabled: true}},
		Blocks:  []gate.Block{{ID: 1, Kind: signatures.BlockFingerprint, Value: keySHA, Epoch: 5}},
	}
	row := gate.Row{
		ID: 7, State: signatures.StateValid, KeyIDs: f.keyIDs[7], HasTrust: true, TrustState: gate.TrustInternal,
		TrustAnchors: []int64{21}, TrustEpoch: 4,
	}
	if state, _ := snap.Subtract(row); state != gate.TrustBlocked {
		t.Errorf("a block of the learnt key after the trust row: %s, want blocked", state)
	}
	row.KeyIDs = nil
	if state, _ := snap.Subtract(row); state != gate.TrustInternal {
		t.Errorf("the row without the learnt key reads %s; the test no longer shows what the stored key IDs change", state)
	}
}

// TestR_SIG_012_AVerdictDecidedUnderOlderAnchorsIsNotWritten: a check in flight when a write of anchors commits was decided with the keys
// and roots its run read before; the write's own recheck skips the row while it is due, so the check writes nothing, the row stays due and
// the run hands the rest to a run that reads the anchors again, which writes it. The trust step does the same per batch: a no_key verdict
// it decides is as much a verdict of the anchors. Without the hold a verdict of a removed anchor's key stood for good (R-SIG-016). Unit,
// milliseconds.
func TestR_SIG_012_AVerdictDecidedUnderOlderAnchorsIsNotWritten(t *testing.T) {
	t.Run("the verify job", func(t *testing.T) {
		f := newFake()
		f.queue = []store.Check{due(1, 1, t0), due(2, 1, t0)}
		j := newJob(t, f, Options{Concurrency: 1})
		j.o.DB = rollback{f}
		j.check = func(_ context.Context, in scheme.Input, _ time.Duration) (scheme.Output, error) {
			f.mu.Lock()
			f.epoch = 1 // an anchor removed while the check ran
			f.mu.Unlock()
			return scheme.Output{Result: signatures.Result{State: signatures.StateInvalid, Reason: signatures.ReasonSignatureMismatch, Role: in.Role}}, nil
		}
		w := &work{j: j, sc: buildScopes(store.TrustMaterial{}, scheme.Limits{}, j.o.Log)}
		n, more, err := w.loop(context.Background(), time.Time{})
		if err != nil || !more || n != 0 || len(f.results) != 0 || len(f.invalids) != 0 || len(f.queue) != 2 {
			t.Fatalf("under the older epoch: %d written, more %v, %v; results %v, events %v, due %d", n, more, err, f.results, f.invalids, len(f.queue))
		}
		w = &work{j: j, sc: buildScopes(store.TrustMaterial{Epoch: 1}, scheme.Limits{}, j.o.Log)}
		if n, more, err := w.loop(context.Background(), time.Time{}); err != nil || more || n != 2 || len(f.queue) != 0 {
			t.Fatalf("the next run: %d written, more %v, %v, %d due", n, more, err, len(f.queue))
		}
	})
	t.Run("the trust job", func(t *testing.T) {
		key, anchor := ecdsaAnchor(t, 21, anchors.ScopeInstallation)
		f := newFake()
		f.material, f.epoch = store.TrustMaterial{Epoch: 4, Anchors: []store.ScopedAnchor{{Anchor: anchor}}}, 5
		f.sigs[7] = noKey(t, 7, key, "m") // the anchor's key, which the signature names, refutes it: invalid under epoch 4
		enqueued := 0
		j := newJob(t, f, Options{EnqueueTrust: func(context.Context, meta.Tx) error { enqueued++; return nil }})
		j.o.DB = rollback{f}
		r := &nopRun{}
		if err := j.RunTrust(context.Background(), r); err != nil || len(f.integrity) != 0 || len(f.invalids) != 0 || enqueued != 1 {
			t.Fatalf("under the older epoch: %v, integrity %v, events %v, %d continuations", err, f.integrity, f.invalids, enqueued)
		}
		f.epoch = 4
		if err := j.RunTrust(context.Background(), r); err != nil || f.integrity[7] != signatures.StateInvalid || enqueued != 1 {
			t.Fatalf("under the epoch of the run: %v, integrity %v, %d continuations", err, f.integrity, enqueued)
		}
	})
}

// TestR_SIG_006_AVerdictIsWrittenUnderTheUpstreamKeysInForce: a check whose upstream keys changed while it ran writes no verdict and
// spends no attempt, its row stays due, and the same run checks it again with the keys in force. Unit, milliseconds.
func TestR_SIG_006_AVerdictIsWrittenUnderTheUpstreamKeysInForce(t *testing.T) {
	f := newFake()
	f.queue = []store.Check{due(1, 1, t0)}
	checks := 0
	j := newJob(t, f, Options{Concurrency: 1})
	j.o.DB = rollback{f}
	j.check = func(_ context.Context, in scheme.Input, _ time.Duration) (scheme.Output, error) {
		if checks++; checks > 1 {
			return scheme.Output{Result: signatures.Result{State: signatures.StateValid, Role: in.Role}}, nil
		}
		f.mu.Lock()
		f.keys = store.KeysSource{1} // a save of the remote's keys while the check ran
		f.mu.Unlock()
		return scheme.Output{Result: signatures.Result{State: signatures.StateInvalid, Reason: signatures.ReasonSignatureMismatch, Role: in.Role}}, nil
	}
	w := &work{j: j, sc: buildScopes(store.TrustMaterial{}, scheme.Limits{}, j.o.Log)}
	if err := w.one(context.Background(), f.queue[0]); err != nil || len(f.results)+len(f.invalids)+len(f.defers) != 0 || len(f.queue) != 1 {
		t.Fatalf("under the keys before: %v; results %v, events %v, deferred %+v, due %d", err, f.results, f.invalids, f.defers, len(f.queue))
	}
	if _, more, err := w.loop(context.Background(), time.Time{}); err != nil || more || checks != 2 || f.results[1].State != signatures.StateValid || len(f.queue) != 0 {
		t.Fatalf("under the keys in force: more %v, %v, %d checks, results %v, due %d", more, err, checks, f.results, len(f.queue))
	}
}

// TestR_SIG_017_TheTrustRootTask: the task is skipped while refresh is off; a failure is kept and the run ends without an error; a
// refresh starts its chain from the root the last one kept and hands the store its targets; one the store refuses for older metadata, or
// because it has not reached what a restore holds the root for, is a failure as any other, with its sentence (R-SIG-017, Q-SIG-45710).
func TestR_SIG_017_TheTrustRootTask(t *testing.T) {
	f := newFake()
	j := newJob(t, f, Options{})
	r := &nopRun{}
	if err := j.RunTrustRoot(context.Background(), r); err != nil || len(f.failed) != 0 {
		t.Fatalf("refresh off: %v, %v", err, f.failed)
	}
	j = newJob(t, f, Options{TrustRoot: TrustRootOptions{Refresh: true}})
	j.refresh = func(context.Context, shipped.RefreshOptions) (shipped.Refreshed, error) {
		return shipped.Refreshed{}, errors.New("the TUF repository answered 503")
	}
	if err := j.RunTrustRoot(context.Background(), r); err != nil || !slices.Equal(f.failed, []string{codeRefreshFailed}) {
		t.Fatalf("failure: %v, %v", err, f.failed)
	}
	f.keptRoot = []byte(`{"signed":{"version":999}}`)
	j.refresh = func(_ context.Context, o shipped.RefreshOptions) (shipped.Refreshed, error) {
		if o.URL != shipped.DefaultURL || !bytes.Equal(o.Root, f.keptRoot) {
			t.Errorf("url %q, from the root %s", o.URL, o.Root)
		}
		return shipped.Refreshed{TUFVersion: 99}, nil
	}
	if err := j.RunTrustRoot(context.Background(), r); err != nil || len(f.stored) != 1 || f.stored[0].TUFVersion != 99 {
		t.Fatalf("refresh: %v, %+v", err, f.stored)
	}
	f.rootRefused = &shipped.RollbackError{Role: "targets", Got: 13, Floor: 14}
	if err := j.RunTrustRoot(context.Background(), r); err != nil || !slices.Equal(f.failed, []string{codeRefreshFailed, codeRefreshFailed}) {
		t.Fatalf("older metadata: %v, %v", err, f.failed)
	}
	for want, back := range map[string]shipped.RollbackError{
		"the update repository served older metadata (snapshot version 14) than the public root is held for since a restore (15)": {Got: 14, Floor: 15},
		"the update repository still serves metadata of before a change of its keys, and the public root is held since a restore for a version of after it (5)": {
			Got: 15, Floor: 5,
		},
	} {
		back.Role, back.Held = shipped.RoleSnapshot, true
		f.rootRefused = &back
		if err := j.RunTrustRoot(context.Background(), r); err != nil || f.failure != want {
			t.Errorf("not what the root is held for: %v, %q, want %q", err, f.failure, want)
		}
	}
}

// TestR_SIG_017_AHeldRootsRefreshIsAskedForEveryHour: while a restore holds the public root or npm's keys and the refresh is on, a run of
// signature-verify queues a refresh when its last run, failed or not, is none or older than an hour; a read that fails asks for nothing and
// leaves the checks' run as it is. Unit, milliseconds, no data.
func TestR_SIG_017_AHeldRootsRefreshIsAskedForEveryHour(t *testing.T) {
	const held, refresh = true, true
	for _, c := range []struct {
		name          string
		held, refresh bool
		last          time.Duration // how long ago the last run was, 0 for none
		err           error
		want          int
	}{
		{"the last run is two hours old", held, refresh, 2 * time.Hour, nil, 1},
		{"no run yet", held, refresh, 0, nil, 1},
		{"the last run is an hour old", held, refresh, time.Hour, nil, 0},
		{"the last run is ten minutes old", held, refresh, 10 * time.Minute, nil, 0},
		{"nothing held", false, refresh, 2 * time.Hour, nil, 0},
		{"the refresh is off", held, false, 2 * time.Hour, nil, 0},
		{"the read fails", held, refresh, 2 * time.Hour, errors.New("the database went away"), 0},
	} {
		f := newFake()
		f.rootsHeld, f.rootsErr = c.held, c.err
		if c.last > 0 {
			f.rootsRun = t0.Add(-c.last)
		}
		asked := 0
		j := newJob(t, f, Options{
			TrustRoot:        TrustRootOptions{Refresh: c.refresh},
			EnqueueTrustRoot: func(context.Context, meta.Tx) error { asked++; return nil },
		})
		r := &nopRun{}
		if err := j.RunVerify(context.Background(), r); err != nil || asked != c.want {
			t.Errorf("%s: %d refreshes asked for, %v, want %d", c.name, asked, err, c.want)
		}
	}
}

// TestR_SIG_017_ARunWhoseChecksFailAsksForAHeldRootsRefresh: a run of signature-verify that ends with an error has asked for the refresh of a
// held root, and where the asking fails as well the run's own error is still in what it answers. Unit, milliseconds, no data.
func TestR_SIG_017_ARunWhoseChecksFailAsksForAHeldRootsRefresh(t *testing.T) {
	failed, notQueued := errors.New("the discovery failed"), errors.New("the job was not queued")
	for _, enqueue := range []error{nil, notQueued} {
		f := newFake()
		f.rootsHeld, f.rootsRun = true, t0.Add(-2*time.Hour)
		asked := 0
		j := newJob(t, f, Options{
			Discoverer:       failingDiscoverer{failed},
			TrustRoot:        TrustRootOptions{Refresh: true},
			EnqueueTrustRoot: func(context.Context, meta.Tx) error { asked++; return enqueue },
		})
		if err := j.RunVerify(context.Background(), &nopRun{}); asked != 1 || !errors.Is(err, failed) || enqueue != nil && !errors.Is(err, enqueue) {
			t.Errorf("the asking answers %v: %d refreshes asked for, the run answers %v", enqueue, asked, err)
		}
	}
}

// TestR_SIG_041_TheTrustStepIsAskedForBeforeTheChecks: where trust rows are missing, a run of signature-verify wakes the trust job before its
// own work, also when that work then fails, and asks for nothing when every row is there. Unit, milliseconds, no data.
func TestR_SIG_041_TheTrustStepIsAskedForBeforeTheChecks(t *testing.T) {
	failed := errors.New("the discovery failed")
	for _, pending := range []bool{true, false} {
		f := newFake()
		f.trustPending = pending
		asked := 0
		j := newJob(t, f, Options{
			Discoverer:   failingDiscoverer{failed},
			EnqueueTrust: func(context.Context, meta.Tx) error { asked++; return nil },
		})
		if err := j.RunVerify(context.Background(), &nopRun{}); !errors.Is(err, failed) || (asked == 1) != pending {
			t.Errorf("rows missing %v: the trust job was asked for %d times, %v", pending, asked, err)
		}
	}
}

// failingDiscoverer is a discovery that answers an error.
type failingDiscoverer struct{ err error }

func (d failingDiscoverer) Discover(context.Context, int64, int) (int64, error) { return 0, d.err }

// TestR_SIG_039_ARefreshWithoutANewerRootKeepsTheRootCurrent: a daily refresh that succeeds while Sigstore publishes no newer root
// leaves the gauge of the root's age near zero, so that QuaderSignatureTrustRootStale stays silent. Unit, milliseconds, no data.
func TestR_SIG_039_ARefreshWithoutANewerRootKeepsTheRootCurrent(t *testing.T) {
	f := newFake()
	f.notNewer = true
	f.stats = store.Stats{RootFetchedAt: t0.Add(-20 * 24 * time.Hour)}
	reg := prometheus.NewRegistry()
	m, err := NewMetrics(reg)
	if err != nil {
		t.Fatal(err)
	}
	j := newJob(t, f, Options{TrustRoot: TrustRootOptions{Refresh: true}, Metrics: m})
	j.refresh = func(context.Context, shipped.RefreshOptions) (shipped.Refreshed, error) {
		return shipped.Refreshed{TUFVersion: 7}, nil
	}
	if err := j.RunTrustRoot(context.Background(), &nopRun{}); err != nil {
		t.Fatal(err)
	}
	if got := rootAge(t, reg); got >= (14 * 24 * time.Hour).Seconds() {
		t.Fatalf("the root's age after a successful refresh is %v s, want under 14 days", got)
	}
}

// rootAge reads quader_signatures_trust_root_age_seconds from reg.
func rootAge(t *testing.T, reg *prometheus.Registry) float64 {
	t.Helper()
	families, err := reg.Gather()
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range families {
		if f.GetName() == "quader_signatures_trust_root_age_seconds" {
			return f.GetMetric()[0].GetGauge().GetValue()
		}
	}
	t.Fatal("quader_signatures_trust_root_age_seconds is not registered")
	return 0
}

// TestR_SIG_039_TheRootsAgeIsTheTimeSinceItsLastConfirmation: with the refresh on, the gauge counts from the task's last success, a
// newer root or not, or from the stored root's fetch when that is newer, and from the release snapshot's build before the first success;
// a refresh that fails for 15 days ages it past the alert's 14 days. With the refresh off, it counts from the stored root's fetch, else
// from the snapshot's build, whatever an earlier success recorded (H-1170). Unit, microseconds, no data.
func TestR_SIG_039_TheRootsAgeIsTheTimeSinceItsLastConfirmation(t *testing.T) {
	day := 24 * time.Hour
	built := t0.Add(-30 * day)
	for _, c := range []struct {
		name    string
		st      store.Stats
		refresh bool
		want    time.Duration
	}{
		{"a success without a newer root", store.Stats{RootFetchedAt: t0.Add(-20 * day), RootCheckedAt: t0.Add(-time.Hour)}, true, time.Hour},
		{"a success that stored a newer root", store.Stats{RootFetchedAt: t0.Add(-time.Hour), RootCheckedAt: t0.Add(-time.Hour)}, true, time.Hour},
		{"a newer release recorded after the last success", store.Stats{RootFetchedAt: t0.Add(-2 * day), RootCheckedAt: t0.Add(-5 * day)}, true, 2 * day},
		{"failing for 15 days", store.Stats{RootFetchedAt: t0.Add(-40 * day), RootCheckedAt: t0.Add(-15 * day)}, true, 15 * day},
		{"no success yet, nothing stored", store.Stats{}, true, 30 * day},
		{"no success yet, the release recorded", store.Stats{RootFetchedAt: built}, true, 30 * day},
		{"refresh off, nothing stored", store.Stats{RootCheckedAt: t0.Add(-time.Hour)}, false, 30 * day},
		{"refresh off, a root stored before", store.Stats{RootFetchedAt: t0.Add(-60 * day), RootCheckedAt: t0.Add(-time.Hour)}, false, 60 * day},
	} {
		if got := gaugesOf(c.st, t0, c.refresh, built).rootAge; got != c.want {
			t.Errorf("%s: %v, want %v", c.name, got, c.want)
		}
	}
}

// TestR_SIG_039_TheMetricsAreRegistered: the eight families of R-SIG-039 register once, a second registration hands them back, and the
// gauges and the remote counter record.
func TestR_SIG_039_TheMetricsAreRegistered(t *testing.T) {
	reg := prometheus.NewRegistry()
	m, err := NewMetrics(reg)
	if err != nil {
		t.Fatal(err)
	}
	if again, err := NewMetrics(reg); err != nil || again.checks != m.checks {
		t.Fatalf("second registration: %v", err)
	}
	m.check(signatures.SchemeOpenPGP, string(signatures.StateValid), time.Millisecond)
	m.RemoteRequest("oci", "ok")
	m.set(gaugesOf(store.Stats{Due: [4]int64{1, 2, 3, 4}, Invalid: 5, Stale: 6, RootFetchedAt: t0.Add(-time.Hour)}, t0, false, time.Time{}))
	families, err := reg.Gather()
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, f := range families {
		names = append(names, f.GetName())
	}
	for _, want := range []string{
		"quader_signatures_checks_total", "quader_signatures_check_duration_seconds", "quader_signatures_backlog",
		"quader_signatures_oldest_pending_seconds", "quader_signatures_invalid", "quader_signatures_trust_rows_stale",
		"quader_signatures_remote_requests_total", "quader_signatures_trust_root_age_seconds",
	} {
		if !slices.Contains(names, want) {
			t.Errorf("%s is not registered", want)
		}
	}
	gauge := func(name, priority string) float64 {
		for _, f := range families {
			if f.GetName() != name {
				continue
			}
			for _, s := range f.GetMetric() {
				if priority == "" || (len(s.GetLabel()) == 1 && s.GetLabel()[0].GetValue() == priority) {
					return s.GetGauge().GetValue()
				}
			}
		}
		return -1
	}
	if got := gauge("quader_signatures_trust_root_age_seconds", ""); got != 3600 {
		t.Errorf("trust root age %v, want 3600", got)
	}
	if got := gauge("quader_signatures_backlog", "3"); got != 4 {
		t.Errorf("backlog of priority 3 %v, want 4", got)
	}
}

// testKeyID is npm's keyid of the test's keys: "SHA256:" and the base64 of 32 bytes.
var testKeyID = "SHA256:" + base64.StdEncoding.EncodeToString(make([]byte, 32))

// TestR_SIG_084_TheJobRecordsThatThePublicRootVerifiedAHeldBundle: an npm provenance whose certificate names another repository than its
// statement is invalid by publisher_mismatch, and the job records in its evidence that the public root verified the bundle; under a public
// root that does not know the bundle it records nothing, and a valid one carries no record. Unit, milliseconds, a bundle of a virtual
// Sigstore made in the test (about 4 KB).
func TestR_SIG_084_TheJobRecordsThatThePublicRootVerifiedAHeldBundle(t *testing.T) {
	vs, err := sigstoretest.New()
	if err != nil {
		t.Fatal(err)
	}
	tarball := []byte("a tarball of acme-tools")
	sum := sha512.Sum512(tarball)
	sg, err := vs.Sign(sigstoretest.GitHub("acme/tools", "release.yml", "push"),
		sigstoretest.Statement(sigstoretest.PredicateSLSA, "pkg:npm/acme-tools@1.0.0", "sha512", sum[:]), t0.Add(-time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	bundle, err := sg.Bundle()
	if err != nil {
		t.Fatal(err)
	}
	public, err := vs.TrustedRoot()
	if err != nil {
		t.Fatal(err)
	}
	other, err := sigstoretest.New()
	if err != nil {
		t.Fatal(err)
	}
	otherRoot, err := other.TrustedRoot()
	if err != nil {
		t.Fatal(err)
	}
	run := func(t *testing.T, root []byte, repository string) signatures.Result {
		t.Helper()
		f := newFake()
		j := newJob(t, f, Options{})
		w := &work{j: j, sc: buildScopes(store.TrustMaterial{PublicRoot: root}, scheme.Limits{}, j.o.Log)}
		c := store.Check{
			Signature: signatures.Signature{
				ID: 5, Role: signatures.RoleProvenance, State: signatures.StatePending, Subject: sha256.Sum256(tarball),
				Publisher: []byte(`{"kind":"npm","repository":"` + repository + `"}`),
			},
			Object:       signatures.Object{Scheme: signatures.SchemeSigstoreBundle, Raw: bundle, Size: int64(len(bundle)), MediaType: "application/json"},
			ObjectStored: true, SubjectStored: true, SubjectSHA512: sum[:], SubjectSize: int64(len(tarball)),
		}
		if err := w.one(context.Background(), c); err != nil {
			t.Fatal(err)
		}
		return f.results[5]
	}
	recorded := func(r signatures.Result) bool {
		var ev scheme.Evidence
		return len(r.Evidence) > 0 && json.Unmarshal(r.Evidence, &ev) == nil && ev.PublicRoot
	}
	t.Run("held to another repository under the public root", func(t *testing.T) {
		r := run(t, public, "https://github.com/acme/other")
		if r.State != signatures.StateInvalid || r.Reason != signatures.ReasonPublisherMismatch || !recorded(r) {
			t.Fatalf("%s %s, recorded %v", r.State, r.Reason, recorded(r))
		}
	})
	t.Run("a public root that does not know the bundle", func(t *testing.T) {
		r := run(t, otherRoot, "https://github.com/acme/other")
		if r.Reason != signatures.ReasonPublisherMismatch || recorded(r) {
			t.Fatalf("%s %s, recorded %v", r.State, r.Reason, recorded(r))
		}
	})
	t.Run("the repository it names", func(t *testing.T) {
		r := run(t, public, "https://github.com/acme/tools")
		if r.State != signatures.StateValid || recorded(r) {
			t.Fatalf("%s %s, recorded %v", r.State, r.Reason, recorded(r))
		}
	})
}

// TestR_SIG_028_WhatFollowsAVerdictRunsAroundEveryWriteOfOne: Options.Follow is called with the signatures a transaction writes, before
// it writes their verdicts or trust rows, and the function it returns after them, in the same transaction: a check's verdict, a check
// that could not run, a signature that waits for its subject and a batch of the trust step. npm's local documents name dist.attestations
// by those verdicts and are keyed by the revision the follower raises (Q-SIG-103 revised). Milliseconds, no database.
func TestR_SIG_028_WhatFollowsAVerdictRunsAroundEveryWriteOfOne(t *testing.T) {
	setup := func() (*fakeStore, *Job, *[]string) {
		f := newFake()
		var calls []string
		written := func() int { return len(f.results) + len(f.defers) + len(f.trustRows) }
		j := newJob(t, f, Options{MaxAttempts: 5, Follow: func(_ context.Context, _ meta.Tx, ids []int64) (func(context.Context) error, error) {
			calls = append(calls, fmt.Sprintf("before %v: %d written", ids, written()))
			return func(context.Context) error {
				calls = append(calls, fmt.Sprintf("after: %d written", written()))
				return nil
			}, nil
		}})
		return f, j, &calls
	}
	one := func(t *testing.T, j *Job, c store.Check, out scheme.Output, err error) {
		t.Helper()
		j.check = func(context.Context, scheme.Input, time.Duration) (scheme.Output, error) { return out, err }
		if err := (&work{j: j, sc: buildScopes(store.TrustMaterial{}, scheme.Limits{}, j.o.Log)}).one(context.Background(), c); err != nil {
			t.Fatal(err)
		}
	}
	for _, tc := range []struct {
		name  string
		check func(t *testing.T, f *fakeStore, j *Job)
		want  []string
	}{
		{"a check's verdict and its trust rows", func(t *testing.T, f *fakeStore, j *Job) {
			f.sigs[9] = trust.Signature{ID: 9, State: signatures.StateValid, ReceivedAt: t0}
			one(t, j, due(9, 1, t0), scheme.Output{Result: signatures.Result{State: signatures.StateValid, Role: signatures.RoleProvenance}}, nil)
		}, []string{"before [9]: 0 written", "after: 2 written"}},
		{"a check that could not run", func(t *testing.T, _ *fakeStore, j *Job) {
			one(t, j, due(4, 1, t0), scheme.Output{}, errors.New("the blob store did not answer"))
		}, []string{"before [4]: 0 written", "after: 1 written"}},
		{"a signature that waits for its subject", func(t *testing.T, _ *fakeStore, j *Job) {
			c := due(5, 1, t0)
			c.SubjectStored = false
			one(t, j, c, scheme.Output{}, nil)
		}, []string{"before [5]: 0 written", "after: 1 written"}},
		{"a batch of the trust step", func(t *testing.T, f *fakeStore, j *Job) {
			for _, id := range []int64{3, 8} {
				f.sigs[id] = trust.Signature{ID: id, State: signatures.StateValid, ReceivedAt: t0}
			}
			if err := j.RunTrust(context.Background(), &nopRun{}); err != nil {
				t.Fatal(err)
			}
		}, []string{"before [3 8]: 0 written", "after: 2 written"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f, j, calls := setup()
			tc.check(t, f, j)
			if !slices.Equal(*calls, tc.want) {
				t.Fatalf("calls %q, want %q", *calls, tc.want)
			}
		})
	}
}

// TestR_SIG_028_TheTrustStepFollowsTheHeldProvenancesOncePerEpoch: a held provenance (invalid by publisher_mismatch alone, R-SIG-084) has
// no trust row, and npm's attestations endpoint matches the blocks and reads the switch of sigstore-public when it answers; the trust
// step that a block, its removal or the switch woke calls Options.Follow with every held provenance once per anchor epoch, so their
// packages' revisions move with what the endpoint serves (Q-SIG-103). A run at the epoch recorded follows nothing; a move of the epoch
// during the step records nothing and continues. Milliseconds, no database.
func TestR_SIG_028_TheTrustStepFollowsTheHeldProvenancesOncePerEpoch(t *testing.T) {
	f := newFake()
	f.held = []int64{6, 7}
	var calls []string
	enqueued := 0
	j := newJob(t, f, Options{
		EnqueueTrust: func(context.Context, meta.Tx) error { enqueued++; return nil },
		Follow: func(_ context.Context, _ meta.Tx, ids []int64) (func(context.Context) error, error) {
			calls = append(calls, fmt.Sprintf("before %v", ids))
			return func(context.Context) error { calls = append(calls, "after"); return nil }, nil
		},
	})
	run := func(t *testing.T, epoch, now int64, want []string, wantHeld int64, wantEnqueued int) {
		t.Helper()
		calls, enqueued = nil, 0
		f.material.Epoch, f.epoch = epoch, now
		if err := j.RunTrust(context.Background(), &nopRun{}); err != nil {
			t.Fatal(err)
		}
		if !slices.Equal(calls, want) || f.heldEpoch != wantHeld || enqueued != wantEnqueued {
			t.Fatalf("calls %q, held epoch %d, enqueued %d; want %q, %d, %d", calls, f.heldEpoch, enqueued, want, wantHeld, wantEnqueued)
		}
	}
	followed := []string{"before [6 7]", "after"}
	t.Run("a block raised the epoch", func(t *testing.T) { run(t, 3, 3, followed, 3, 0) })
	t.Run("a run of the same epoch", func(t *testing.T) { run(t, 3, 3, nil, 3, 0) })
	t.Run("the block lifted", func(t *testing.T) { run(t, 4, 4, followed, 4, 0) })
	t.Run("the epoch moved during the step", func(t *testing.T) { run(t, 5, 6, followed, 4, 1) })
	t.Run("without a follower the step is skipped", func(t *testing.T) {
		j.o.Follow = nil
		run(t, 6, 6, nil, 4, 0)
	})
}
