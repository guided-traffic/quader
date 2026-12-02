package oci

import (
	"context"
	"sync/atomic"
	"time"

	"github.com/guided-traffic/quader/internal/cache"
	"github.com/guided-traffic/quader/internal/cluster"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
	"github.com/guided-traffic/quader/internal/panics"
)

// The image names that carry a withheld mark (R-OCI-033, Q-OCI-278). A blob of such a name is served only while a manifest of the name
// that is not withheld references it; the format's serve check asks this set before it names the rows of a blob to the item lookup, so
// the blob of every other name costs no lookup on the hottest route (R-ARCH-027). The set is a registered cache of the replica
// (R-ARCH-032): read with one statement, kept until the change area oci_tombstones moves or the safety period passes. Every writer of
// a mark notifies the area in its transaction: the journal replay and the reinstate command.

// CacheWithheldNames is the registered name of the set.
const CacheWithheldNames = "oci_withheld_names"

// withheldNamesTTL is the safety period of the set (R-ARCH-018): a change the change log missed is read again after it.
const withheldNamesTTL = time.Minute

// withheldNamesRetry keeps a failed read from being repeated by every blob read: the next try waits this long.
const withheldNamesRetry = time.Second

// withheldNamesTimeout bounds the read of the set.
const withheldNamesTimeout = 10 * time.Second

// Notifier records a change of a change area in the transaction that makes it; *cluster.Changes and journal.Env implement it.
type Notifier interface {
	Notify(tx meta.Tx, area string, version int, payload any) error
}

type nameKey struct {
	repo int64
	name string
}

// withheldNames is the replica's set and the state of its read in the background.
type withheldNames struct {
	c       *cache.Cache[struct{}, map[nameKey]struct{}]
	reading atomic.Bool
	failed  atomic.Int64 // unix nanoseconds of the last failed read
}

func newWithheldNames(r *cache.Registry) *withheldNames {
	if r == nil {
		return nil
	}
	return &withheldNames{c: cache.Register(r, CacheWithheldNames, cache.Options[struct{}, map[nameKey]struct{}]{
		MaxEntries: 1, SafetyTTL: withheldNamesTTL, Areas: []string{cluster.AreaOCITombstones},
	})}
}

// NameWithheld implements the format's Store: whether the image name carries a withheld mark in the repository, from the replica's
// memory. While the set is not read (at the start, after a change, after its safety period) it answers known false and reads the set
// in the background: the serve check then names the blob's rows to the item lookup, which decides from them, so nothing waits for
// the set and nothing is served that the rows refuse. A store without a cache registry (an administrator's command) never knows.
func (s *Store) NameWithheld(repoID int64, name string) (withheld, known bool) {
	w := s.withheld
	if w == nil {
		return false, false
	}
	set, ok := w.c.Get(struct{}{})
	if !ok {
		s.readWithheldNames()
		return false, false
	}
	_, withheld = set[nameKey{repo: repoID, name: name}]
	return withheld, true
}

// readWithheldNames reads the set on a goroutine of its own, one read at a time, and not again within a second of a failed one.
func (s *Store) readWithheldNames() {
	w := s.withheld
	if time.Since(time.Unix(0, w.failed.Load())) < withheldNamesRetry || !w.reading.CompareAndSwap(false, true) {
		return
	}
	panics.Go(s.o.Log, "the read of the withheld OCI image names", func() {
		ctx, cancel := context.WithTimeout(context.Background(), withheldNamesTimeout)
		defer cancel()
		if _, err := w.c.Load(ctx, struct{}{}, s.loadWithheldNames); err != nil {
			w.failed.Store(time.Now().UnixNano())
			if s.o.Log != nil {
				s.o.Log.Warn("the image names with a withheld mark were not read; a blob read asks the rows until they are", "error", err)
			}
		}
	}, func(error) { w.reading.Store(false) })
}

func (s *Store) loadWithheldNames(ctx context.Context) (map[nameKey]struct{}, error) {
	set := map[nameKey]struct{}{}
	err := s.read(ctx, nil, func(qs *q.Queries) error {
		rs, err := qs.OCIWithheldNames(ctx)
		if err != nil {
			return err
		}
		for _, r := range rs {
			set[nameKey{repo: r.RepoID, name: r.Name}] = struct{}{}
		}
		return nil
	})
	return set, err
}

// BlobServed implements the format's Store: whether a blob of the image name is served, that is the name carries no withheld mark or a
// manifest of it that is not withheld references the blob.
func (s *Store) BlobServed(ctx context.Context, repoID int64, name string, blob [32]byte) (bool, error) {
	var kept bool
	err := s.read(ctx, nil, func(qs *q.Queries) error {
		var err error
		kept, err = qs.OCIBlobServed(ctx, q.OCIBlobServedParams{RepoID: repoID, Name: name, Target: blob[:]})
		return err
	})
	return kept, err
}

// notifyWithheld records, in the transaction that wrote or removed a mark, that the set of image names with a mark changed.
func notifyWithheld(n Notifier, tx meta.Tx, repoID int64, name string) error {
	if n == nil {
		return nil
	}
	return n.Notify(tx, cluster.AreaOCITombstones, 1, map[string]any{"repository": repoID, "name": name})
}
