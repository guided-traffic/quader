package repokeys

import (
	"context"
	"errors"
	"slices"
	"sync/atomic"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/meta"
)

// watchedKind is the fake kind that notes each generation: whether a transaction was open meanwhile, and the secret it returned.
// during runs while the key is made.
type watchedKind struct {
	fakeKind
	d       *fakeDB
	inTx    []bool
	secrets [][]byte
	during  func()
}

func (k *watchedKind) Generate(o Owner, created, now time.Time) (Material, error) {
	k.inTx = append(k.inTx, k.d.open)
	if k.during != nil {
		k.during()
	}
	m, err := k.fakeKind.Generate(o, created, now)
	k.secrets = append(k.secrets, m.Secret)
	return m, err
}

// cleared reports whether every secret the kind returned is overwritten.
func (k *watchedKind) cleared() bool {
	return !slices.ContainsFunc(k.secrets, func(s []byte) bool { return slices.ContainsFunc(s, func(b byte) bool { return b != 0 }) })
}

// setupWatched is setup with a repository that has its primary key and whose format's kind is watched from then on.
func setupWatched(t *testing.T) (*Custody, *fakeDB, *watchedKind) {
	t.Helper()
	c, d := setup(t)
	create(t, c, cosignLocal, "local")
	k := &watchedKind{d: d}
	f, _ := Declared("test-cosign")
	f.Kind = k
	if err := Bind("test-cosign", f); err != nil {
		t.Fatal(err)
	}
	return c, d, k
}

// TestR_REPO_080_ANextKeyIsGeneratedWithNoTransactionOpen: a key takes processor time, so no connection and no row lock is held while it
// is made, and a transaction the runner repeats stores the key made once.
func TestR_REPO_080_ANextKeyIsGeneratedWithNoTransactionOpen(t *testing.T) {
	c, d, k := setupWatched(t)
	d.rerun = true
	next := generateNext(t, c, cosignLocal)
	if !slices.Equal(k.inTx, []bool{false}) {
		t.Errorf("generations, true for one inside a transaction: %v, want one outside", k.inTx)
	}
	if next.State != StateNext || next.Origin != OriginGenerated || !next.KeyCreated.Equal(d.clock.Add(-keyLead)) {
		t.Errorf("the next key %+v", next)
	}
	if !k.cleared() {
		t.Error("the generated secret stays in memory after it was stored")
	}
	signers, err := c.Signers(context.Background(), cosignLocal)
	if err != nil || len(signers) != 2 || string(signers[1].Secret) != "secret "+next.Fingerprint {
		t.Errorf("the repeated transaction stored another secret than the key's: %+v, %v", signers, err)
	}
}

// TestR_REPO_080_ARefusedRequestGeneratesNoKey: what the repository or its keys refuse anyway is refused before a key is made.
func TestR_REPO_080_ARefusedRequestGeneratesNoKey(t *testing.T) {
	c, _, k := setupWatched(t)
	generateNext(t, c, cosignLocal)
	for id, code := range map[int64]string{cosignLocal: errs.CodeSigningKeyState, cosignRemote: errs.CodeNotApplicable, 99: errs.CodeNotFound} {
		if _, err := c.CreateNext(context.Background(), NewKey{RepoID: id, Generate: true}); codeOf(err) != code {
			t.Errorf("repository %d = %v, want %s", id, err, code)
		}
	}
	if len(k.inTx) != 1 {
		t.Errorf("%d generations, want the first request's alone", len(k.inTx))
	}
}

// TestR_REPO_080_AKeyMadeForNothingIsCleared: the state is checked again under the lock, so of two requests that generate at once one
// stores its key and the other answers signing_key_state; a request that ended while its key was made opens no transaction, and one that
// ended before makes none. No secret that was not stored stays.
func TestR_REPO_080_AKeyMadeForNothingIsCleared(t *testing.T) {
	t.Run("another request was first", func(t *testing.T) {
		c, _, k := setupWatched(t)
		k.during = func() {
			k.during = nil
			generateNext(t, c, cosignLocal)
		}
		if _, err := c.CreateNext(context.Background(), NewKey{RepoID: cosignLocal, Generate: true}); codeOf(err) != errs.CodeSigningKeyState {
			t.Errorf("the second of two requests = %v", err)
		}
		if got := states(t, c, cosignLocal); got != "primary,next" || len(k.secrets) != 2 || !k.cleared() {
			t.Errorf("states %q, %d keys made, cleared: %v", got, len(k.secrets), k.cleared())
		}
	})
	t.Run("the request ended meanwhile", func(t *testing.T) {
		c, d, k := setupWatched(t)
		ctx, cancel := context.WithCancel(context.Background())
		k.during = cancel
		before := d.opened
		if _, err := c.CreateNext(ctx, NewKey{RepoID: cosignLocal, Generate: true}); !errors.Is(err, context.Canceled) {
			t.Errorf("a request that ended = %v", err)
		}
		if d.opened != before+1 || !k.cleared() {
			t.Errorf("%d transactions, want the read before the key alone; cleared: %v", d.opened-before, k.cleared())
		}
		if _, err := c.CreateNext(ctx, NewKey{RepoID: cosignLocal, Generate: true}); !errors.Is(err, context.Canceled) || len(k.secrets) != 1 {
			t.Errorf("a request that had ended = %v, %d keys made", err, len(k.secrets))
		}
		if got := states(t, c, cosignLocal); got != "primary" {
			t.Errorf("states %q", got)
		}
	})
}

// gatedKind is the fake kind whose generation is costly: at most cap(places) run at once. It counts the generations that run and that were
// begun, reports each to began when that is set, and holds each until hold is closed. asked is told of every caller who comes to the gate.
type gatedKind struct {
	fakeKind
	places         chan struct{}
	asked          chan struct{}
	began          chan struct{}
	hold           chan struct{}
	running, calls atomic.Int32
	over           atomic.Bool
	err            error
}

func (k *gatedKind) gate() chan struct{} {
	if k.asked != nil {
		k.asked <- struct{}{}
	}
	return k.places
}

func (k *gatedKind) Generate(o Owner, created, now time.Time) (Material, error) {
	k.calls.Add(1)
	if int(k.running.Add(1)) > cap(k.places) {
		k.over.Store(true)
	}
	defer k.running.Add(-1)
	if k.began != nil {
		k.began <- struct{}{}
	}
	if k.hold != nil {
		<-k.hold
	}
	if k.err != nil {
		return Material{}, k.err
	}
	return k.fakeKind.Generate(o, created, now)
}

// createIn creates a repository as the repository service does: the place first, then the transaction with the first key.
func createIn(ctx context.Context, c *Custody, id int64, class string) error {
	held, give, err := ReservePlace(ctx, "test-cosign", class)
	if err != nil {
		return err
	}
	defer give()
	return c.o.DB.InTx(held, func(tx meta.Tx) error { return c.OnCreated(held, tx, id, "", class) })
}

// TestR_REPO_080_ACostlyKeyIsMadeBehindItsKindsGate: a kind whose keys cost processor time makes no more of them at once than its gate has
// places, for the first key of a repository and for a next one alike, and everybody who waits gets a key. A caller who gives up while it
// waits gets its own reason and no key. A creation has its place before its transaction opens (Q-REPO-234540). A place is given back however
// the generation ends, and a kind without a gate waits for none.
func TestR_REPO_080_ACostlyKeyIsMadeBehindItsKindsGate(t *testing.T) {
	now := time.Date(2027, 1, 1, 8, 0, 0, 0, time.UTC)
	t.Run("more callers than places", func(t *testing.T) {
		k := &gatedKind{places: make(chan struct{}, 2), began: make(chan struct{}), hold: make(chan struct{})}
		done := make(chan error)
		for range 6 {
			go func() {
				m, err := generate(context.Background(), k, Owner{}, now)
				if err == nil && len(m.Secret) == 0 {
					err = errors.New("no key")
				}
				done <- err
			}()
		}
		<-k.began
		<-k.began
		select {
		case <-k.began:
			t.Error("a third key is begun beside the two the gate has places for")
		case <-time.After(20 * time.Millisecond):
		}
		close(k.hold)
		for got := 0; got < 6; {
			select {
			case <-k.began:
			case err := <-done:
				got++
				if err != nil {
					t.Error(err)
				}
			}
		}
		if k.over.Load() || k.calls.Load() != 6 || len(k.places) != 0 {
			t.Errorf("more than the gate lets through: %v, %d keys made, %d places kept", k.over.Load(), k.calls.Load(), len(k.places))
		}
	})
	t.Run("a repository's first and next key wait too", func(t *testing.T) {
		c, _, _ := setupWatched(t)
		k := &gatedKind{places: make(chan struct{}, 1), asked: make(chan struct{})}
		k.places <- struct{}{}
		f, _ := Declared("test-cosign")
		f.Kind = k
		if err := Bind("test-cosign", f); err != nil {
			t.Fatal(err)
		}
		reason := errors.New("the request is over")
		for name, act := range map[string]func(context.Context) error{
			"first": func(ctx context.Context) error { return createIn(ctx, c, cosignVirtual, "virtual") },
			"next": func(ctx context.Context) error {
				_, err := c.CreateNext(ctx, NewKey{RepoID: cosignLocal, Generate: true})
				return err
			},
		} {
			ctx, cancel := context.WithCancelCause(context.Background())
			ended := make(chan error, 1)
			go func() { ended <- act(ctx) }()
			select {
			case err := <-ended:
				t.Errorf("%s: answered with every place taken: %v", name, err)
			case <-k.asked:
				cancel(reason)
				if err := <-ended; !errors.Is(err, reason) {
					t.Errorf("%s: a caller who gave up = %v", name, err)
				}
			}
			cancel(nil)
		}
		if k.calls.Load() != 0 {
			t.Errorf("%d keys made for callers who gave up", k.calls.Load())
		}
		<-k.places
		k.asked = nil
		generateNext(t, c, cosignLocal)
		if len(k.places) != 0 {
			t.Error("the place was not given back")
		}
	})
	t.Run("a creation waits before its transaction", func(t *testing.T) {
		c, d, _ := setupWatched(t)
		k := &gatedKind{places: make(chan struct{}, 1), asked: make(chan struct{}, 8)}
		k.places <- struct{}{}
		f, _ := Declared("test-cosign")
		f.Kind = k
		if err := Bind("test-cosign", f); err != nil {
			t.Fatal(err)
		}
		before, ended := d.opened, make(chan error, 1)
		go func() { ended <- createIn(context.Background(), c, cosignVirtual, "virtual") }()
		<-k.asked
		select {
		case err := <-ended:
			t.Fatalf("answered with every place taken: %v", err)
		case <-time.After(20 * time.Millisecond):
		}
		if d.opened != before { // no transaction runs: the creation has not reached one
			t.Errorf("%d transactions opened while the creation waits for its place", d.opened-before)
		}
		<-k.places
		if err := <-ended; err != nil || d.opened != before+1 || k.calls.Load() != 1 || len(k.places) != 0 {
			t.Errorf("a creation that got its place = %v, %d transactions, %d keys made, %d places kept", err, d.opened-before, k.calls.Load(), len(k.places))
		}
	})
	t.Run("one place serves a creation", func(t *testing.T) {
		c, d, _ := setupWatched(t)
		k := &gatedKind{places: make(chan struct{}, 1)}
		f, _ := Declared("test-cosign")
		f.Kind = k
		if err := Bind("test-cosign", f); err != nil {
			t.Fatal(err)
		}
		held, give, err := ReservePlace(context.Background(), "test-cosign", "local")
		if err != nil || len(k.places) != 1 {
			t.Fatalf("a free place = %v, %d taken", err, len(k.places))
		}
		// The second repository of the same write has its place already: with one place in all, a second wait would not end.
		if err := createIn(held, c, cosignVirtual, "virtual"); err != nil || len(k.places) != 1 {
			t.Errorf("a creation under a held place = %v, %d taken", err, len(k.places))
		}
		give()
		if err := d.InTx(held, func(tx meta.Tx) error { return c.OnCreated(context.Background(), tx, cosignVirtual, "", "virtual") }); !errors.Is(err, errNoPlace) {
			t.Errorf("a creation that reserved no place = %v, want errNoPlace, not a wait inside its transaction", err)
		}
		for _, who := range [][2]string{{"test-cosign", "remote"}, {"test-announce", "local"}, {"unknown", "local"}} {
			if _, _, err := ReservePlace(context.Background(), who[0], who[1]); err != nil || len(k.places) != 0 {
				t.Errorf("%v: %v, %d places taken, want none for a repository without a costly key", who, err, len(k.places))
			}
		}
	})
	t.Run("a failed generation gives its place back", func(t *testing.T) {
		k := &gatedKind{places: make(chan struct{}, 1), err: errors.New("no random source")}
		for range 2 {
			if _, err := generate(context.Background(), k, Owner{}, now); !errors.Is(err, k.err) {
				t.Fatalf("a generation that fails = %v", err)
			}
		}
	})
	t.Run("the kinds", func(t *testing.T) {
		if g, ok := Kind(rsaKind{}).(gated); !ok || cap(g.gate()) < 1 {
			t.Error("an RSA key is made behind no gate")
		}
		if _, ok := Kind(openPGP{}).(gated); ok {
			t.Error("an Ed25519 key waits behind a gate")
		}
	})
}
