package store

import (
	"context"
	"slices"
	"testing"

	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
	"github.com/guided-traffic/quader/internal/signatures/anchors"
)

// rechecked answers SignatureRecheckInvalid with the number of rows it made due.
type rechecked int64

func (r rechecked) SignatureRecheckInvalid(context.Context) (int64, error) { return int64(r), nil }

// TestR_SIG_016_AnInvalidVerdictMadeDueAgainWakesTheCheck: a write that takes an anchor's material away and makes invalid verdicts due
// again wakes the job signature-verify in its transaction, which alone takes a due row; one that made none due wakes nothing. Without the
// wake the verdict waited for the task's next scheduled run, five minutes at most. Unit, milliseconds.
func TestR_SIG_016_AnInvalidVerdictMadeDueAgainWakesTheCheck(t *testing.T) {
	for _, c := range []struct {
		due   rechecked
		wakes int
	}{{1, 1}, {0, 0}} {
		wakes := 0
		s := New(Options{Wake: func(context.Context, meta.Tx) error { wakes++; return nil }})
		if err := s.recheckInvalid(context.Background(), c.due, nil); err != nil {
			t.Fatal(err)
		}
		if wakes != c.wakes {
			t.Errorf("%d verdicts made due: %d wakes, want %d", c.due, wakes, c.wakes)
		}
	}
}

// refutedRechecked answers the statements of recheckRefuted with the number of rows they made due and keeps what it was asked.
type refutedRechecked struct {
	rechecked
	got []string
}

func (r *refutedRechecked) SignatureRecheckInvalid(context.Context) (int64, error) {
	r.got = append(r.got, "every invalid verdict")
	return int64(r.rechecked), nil
}

func (r *refutedRechecked) SignatureRecheckMismatch(_ context.Context, arg q.SignatureRecheckMismatchParams) (int64, error) {
	r.got = append(r.got, arg.UpstreamKey+": "+arg.Project)
	return int64(r.rechecked), nil
}

// TestR_SIG_016_AnAddedPublicKeyAsksAgainInItsScope: a public key an anchor's write adds asks again for every invalid verdict when it is the
// installation's, and for what the project reaches alone when it is a project's; what it made due wakes the check in its transaction, and
// nothing due wakes nothing. Unit, milliseconds.
func TestR_SIG_016_AnAddedPublicKeyAsksAgainInItsScope(t *testing.T) {
	for _, c := range []struct {
		scope, project, asked string
		due                   rechecked
		wakes                 int
	}{
		{anchors.ScopeInstallation, "", "every invalid verdict", 1, 1},
		{anchors.ScopeShipped, "", "every invalid verdict", 0, 0},
		{anchors.ScopeProject, "p-web", "upstream: p-web", 2, 1},
		{anchors.ScopeProject, "", "upstream: ", 0, 0},
	} {
		wakes := 0
		s := New(Options{Wake: func(context.Context, meta.Tx) error { wakes++; return nil }})
		qs := &refutedRechecked{rechecked: c.due}
		if err := s.recheckRefuted(context.Background(), qs, nil, c.scope, c.project); err != nil {
			t.Fatal(err)
		}
		if wakes != c.wakes || !slices.Equal(qs.got, []string{c.asked}) {
			t.Errorf("scope %s, project %q, %d made due: asked %v, %d wakes; want %q, %d", c.scope, c.project, c.due, qs.got, wakes, c.asked, c.wakes)
		}
	}
}

// keyRechecked answers SignatureRecheckVSXKey with the number of rows it made due and keeps what it was asked.
type keyRechecked struct {
	n   int64
	got q.SignatureRecheckVSXKeyParams
}

func (r *keyRechecked) SignatureRecheckVSXKey(_ context.Context, arg q.SignatureRecheckVSXKeyParams) (int64, error) {
	r.got = arg
	return r.n, nil
}

// TestR_VSX_015_AKeyStoredLaterWakesTheCheckOfItsSignatures: a key a VS Code extension remote stores makes that remote's no_key
// signatures of the key due again and wakes the job signature-verify in the fill's transaction; a key that made none due wakes nothing.
// Unit, milliseconds.
func TestR_VSX_015_AKeyStoredLaterWakesTheCheckOfItsSignatures(t *testing.T) {
	for _, c := range []struct {
		due   int64
		wakes int
	}{{2, 1}, {0, 0}} {
		wakes := 0
		s := New(Options{Wake: func(context.Context, meta.Tx) error { wakes++; return nil }})
		qs := &keyRechecked{n: c.due}
		n, err := s.recheckVSXKey(context.Background(), qs, nil, 7, "key-1")
		if err != nil || n != c.due {
			t.Fatalf("%d made due: answered %d, %v", c.due, n, err)
		}
		if wakes != c.wakes || qs.got.RepoID != 7 || qs.got.KeyID != "key-1" {
			t.Errorf("%d made due: %d wakes, asked %+v; want %d wakes for repository 7 and key-1", c.due, wakes, qs.got, c.wakes)
		}
	}
}

// upstreamKeysRechecked answers SignatureRecheckUpstreamKeys with the number of rows it made due and keeps what it was asked.
type upstreamKeysRechecked struct {
	n   int64
	got q.SignatureRecheckUpstreamKeysParams
}

func (r *upstreamKeysRechecked) SignatureRecheckUpstreamKeys(_ context.Context, arg q.SignatureRecheckUpstreamKeysParams) (int64, error) {
	r.got = arg
	return r.n, nil
}

// TestR_SIG_006_ChangedUpstreamKeysWakeTheCheckOfTheRemotesSignatures: a change of a remote's upstream keys that makes signatures due
// wakes the job signature-verify in the save's transaction, one that makes none due wakes nothing, and the statement learns whether the
// change left no key. Unit, milliseconds.
func TestR_SIG_006_ChangedUpstreamKeysWakeTheCheckOfTheRemotesSignatures(t *testing.T) {
	for _, c := range []struct {
		due     int64
		emptied bool
		wakes   int
	}{{2, false, 1}, {1, true, 1}, {0, false, 0}} {
		wakes := 0
		s := New(Options{Wake: func(context.Context, meta.Tx) error { wakes++; return nil }})
		qs := &upstreamKeysRechecked{n: c.due}
		n, err := s.recheckUpstreamKeys(context.Background(), qs, nil, 7, c.emptied)
		if err != nil || n != c.due {
			t.Fatalf("%d made due: answered %d, %v", c.due, n, err)
		}
		if want := (q.SignatureRecheckUpstreamKeysParams{RepoID: 7, Emptied: c.emptied}); wakes != c.wakes || qs.got != want {
			t.Errorf("%d made due: %d wakes, asked %+v; want %d wakes and %+v", c.due, wakes, qs.got, c.wakes, want)
		}
	}
}
