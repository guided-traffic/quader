// Package edgetest gives tests without a key ring the paging of the list endpoints.
package edgetest

import (
	"crypto/sha256"

	"github.com/guided-traffic/quader/internal/api/edge"
	"github.com/guided-traffic/quader/internal/config"
)

// Ring is a key ring of key IDs, the first of them active. The key of an ID depends on the ID alone, so two rings that hold the same
// ID hold the same key.
type Ring []string

var _ edge.CursorKeys = Ring{}

// Active implements [edge.CursorKeys].
func (r Ring) Active() (string, []byte) { return r[0], keyOf(r[0]) }

// Key implements [edge.CursorKeys].
func (r Ring) Key(id string) ([]byte, bool) {
	for _, have := range r {
		if have == id {
			return keyOf(id), true
		}
	}
	return nil, false
}

func keyOf(id string) []byte { h := sha256.Sum256([]byte(id)); return h[:] }

// Paging is the paging of cfg over a ring of these key IDs, "2026-10" without any: every test server of one ring opens the cursors of
// the others, as the replicas of an installation do.
func Paging(cfg config.API, ids ...string) edge.Paging {
	if len(ids) == 0 {
		ids = []string{"2026-10"}
	}
	p, err := edge.NewPaging(cfg, Ring(ids), Ring(ids))
	if err != nil {
		panic(err)
	}
	return p
}
