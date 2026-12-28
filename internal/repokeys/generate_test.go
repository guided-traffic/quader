package repokeys

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/errs"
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
