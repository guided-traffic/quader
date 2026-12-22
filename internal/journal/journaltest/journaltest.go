// Package journaltest signs and opens journal entries in tests that have no key ring.
package journaltest

import (
	"context"
	"crypto/sha256"
	"slices"
	"testing"

	"github.com/guided-traffic/quader/internal/journal"
)

// Installation is the installation the authenticators of this package belong to.
const Installation = "0192f0a1-0000-4000-8000-00000000000a"

// Ring is a key ring of key IDs, the first of them active. The key of an ID depends on the ID alone, so two rings that hold the same ID
// hold the same key.
type Ring []string

var _ journal.Keys = Ring{}

// Active implements [journal.Keys].
func (r Ring) Active() (string, []byte) { return r[0], keyOf(r[0]) }

// Key implements [journal.Keys].
func (r Ring) Key(id string) ([]byte, bool) { return keyOf(id), slices.Contains(r, id) }

func keyOf(id string) []byte { h := sha256.Sum256([]byte(id)); return h[:] }

// Auth is the authenticator of [Installation] over a ring of these key IDs, "2026-10" without any.
func Auth(ids ...string) *journal.Authenticator {
	if len(ids) == 0 {
		ids = []string{"2026-10"}
	}
	a, err := journal.NewAuthenticator(Ring(ids), Installation)
	if err != nil {
		panic(err)
	}
	return a
}

// Signer is [Auth] as a shipper takes it.
func Signer(ids ...string) func(context.Context) (*journal.Authenticator, error) {
	return func(context.Context) (*journal.Authenticator, error) { return Auth(ids...), nil }
}

// Sign is the stored form of an entry.
func Sign(tb testing.TB, a *journal.Authenticator, o journal.Object) []byte {
	tb.Helper()
	b, _, err := a.Sign(o)
	if err != nil {
		tb.Fatal(err)
	}
	return b
}
