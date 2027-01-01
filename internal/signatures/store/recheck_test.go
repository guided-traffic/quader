package store

import (
	"context"
	"testing"

	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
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
