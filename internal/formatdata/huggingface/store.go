// Package huggingface is the data port of the huggingface format (Q-ARCH-193, formats/huggingface.md R-HF-002): the format has no side
// tables, and the port reads the generic package rows a remote's fill wrote, behind the Store interface that internal/formats/huggingface
// declares, and holds the replica's cache of commit listings (Q-HF-18). The composition root binds one value per replica.
package huggingface

import (
	"cmp"
	"context"
	"slices"
	"time"

	"github.com/guided-traffic/quader/internal/cache"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/packages"
)

// CacheListings is the registered name of the replica's cache of commit listings.
const CacheListings = "huggingface_listings"

// The bounds of the cache: what the listings' pages held in sum, and the safety period (R-ARCH-018). A commit's listing never changes,
// so the period only bounds how long a listing nobody reads stays in memory.
const (
	listingsBytes = 128 << 20
	listingsTTL   = time.Hour
)

// listing is a cached listing: the format's value and its weight.
type listing struct {
	v     any
	bytes int64
}

// Store implements the data port of the format.
type Store struct {
	pkgs     *packages.Store
	listings *cache.Cache[string, listing]
}

// New creates the store over the database. caches is the replica's registry, which holds the cache of listings; nil keeps none (an
// administrator's command, a restore).
func New(db meta.Runner, caches *cache.Registry) (*Store, error) {
	if db == nil {
		return nil, errs.E(errs.Internal, errs.CodeInternal, "huggingface: the data port needs a database")
	}
	pkgs, err := packages.NewStore(db)
	if err != nil {
		return nil, err
	}
	s := &Store{pkgs: pkgs}
	if caches != nil {
		s.listings = cache.Register(caches, CacheListings, cache.Options[string, listing]{
			MaxBytes: listingsBytes, SafetyTTL: listingsTTL,
			Weigh: func(k string, l listing) int64 { return int64(len(k)) + l.bytes },
		})
	}
	return s, nil
}

// Stored implements the port: the live versions of the model, newest first by the time each was stored, the later row first among
// two of one time.
func (s *Store) Stored(ctx context.Context, repoID int64, name string, limit int) ([]string, error) {
	vs, _, err := s.pkgs.Versions(ctx, repoID, name)
	if err != nil || limit <= 0 {
		return nil, err
	}
	slices.SortFunc(vs, func(a, b packages.Version) int {
		if c := b.CreatedAt.Compare(a.CreatedAt); c != 0 {
			return c
		}
		return cmp.Compare(b.ID, a.ID)
	})
	out := make([]string, 0, min(len(vs), limit))
	for _, v := range vs[:min(len(vs), limit)] {
		out = append(out, v.Version)
	}
	return out, nil
}

// CachedListing implements the port: the listing kept under key.
func (s *Store) CachedListing(key string) (any, bool) {
	if s.listings == nil {
		return nil, false
	}
	l, ok := s.listings.Get(key)
	return l.v, ok
}

// CacheListing implements the port: keeps v under key, weighed at bytes.
func (s *Store) CacheListing(key string, v any, bytes int64) {
	if s.listings != nil {
		s.listings.Set(key, listing{v: v, bytes: bytes})
	}
}
