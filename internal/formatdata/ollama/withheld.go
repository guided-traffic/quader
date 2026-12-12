package ollama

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

// The names that carry a withheld mark (R-OLL-020, Q-OLL-35). The format's serve check asks this set first, so that a manifest, a tag or
// a blob of every other name costs no lookup on the routes of a pull (R-ARCH-027). The set is a registered cache of the replica
// (R-ARCH-032): read with one statement, kept until the change area ollama_tombstones moves or the safety period passes. Every writer of a
// mark notifies the area in its transaction: the journal replay and the reinstate command.

// CacheWithheldNames is the registered name of the set.
const CacheWithheldNames = "ollama_withheld_names"

// withheldNamesTTL is the safety period of the set (R-ARCH-018): a change the change log missed is read again after it.
const withheldNamesTTL = time.Minute

// withheldNamesRetry keeps a failed read from being repeated by every read of a model: the next try waits this long.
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
		MaxEntries: 1, SafetyTTL: withheldNamesTTL, Areas: []string{cluster.AreaOllamaTombstones},
	})}
}

// NameWithheld implements the port from the replica's memory. While the set is not read (at the start, after a change, after its safety
// period) it answers known false and reads the set in the background: the serve check then asks the rows, so nothing waits for the set
// and nothing is served that the rows refuse. A store without a cache registry (an administrator's command) never knows.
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
	panics.Go(s.o.Log, "the read of the withheld Ollama model names", func() {
		ctx, cancel := context.WithTimeout(context.Background(), withheldNamesTimeout)
		defer cancel()
		if _, err := w.c.Load(ctx, struct{}{}, s.loadWithheldNames); err != nil {
			w.failed.Store(time.Now().UnixNano())
			if s.o.Log != nil {
				s.o.Log.Warn("the model names with a withheld mark were not read; a read of a model asks the rows until they are", "error", err)
			}
		}
	}, func(error) { w.reading.Store(false) })
}

func (s *Store) loadWithheldNames(ctx context.Context) (map[nameKey]struct{}, error) {
	set := map[nameKey]struct{}{}
	err := s.read(ctx, nil, func(qs *q.Queries) error {
		rs, err := qs.OllamaWithheldNames(ctx)
		for _, r := range rs {
			set[nameKey{repo: r.RepoID, name: r.Name}] = struct{}{}
		}
		return err
	})
	return set, err
}

// ItemWithheld implements the port.
func (s *Store) ItemWithheld(ctx context.Context, repoID int64, name, path string) (withheld bool, err error) {
	err = s.read(ctx, nil, func(qs *q.Queries) error {
		withheld, err = qs.OllamaItemWithheld(ctx, q.OllamaItemWithheldParams{RepoID: repoID, Name: name, Path: path})
		return err
	})
	return withheld, err
}

// BlobServed implements the port.
func (s *Store) BlobServed(ctx context.Context, repoID int64, name string, blob [32]byte) (served bool, err error) {
	err = s.read(ctx, nil, func(qs *q.Queries) error {
		served, err = qs.OllamaBlobServed(ctx, q.OllamaBlobServedParams{RepoID: repoID, Name: name, Target: blob[:]})
		return err
	})
	return served, err
}

// WithheldAmong implements the port.
func (s *Store) WithheldAmong(ctx context.Context, tx meta.Tx, repoID int64, name string, ds [][32]byte) ([][32]byte, error) {
	if len(ds) == 0 {
		return nil, nil
	}
	in := make([][]byte, len(ds))
	for i := range ds {
		in[i] = ds[i][:]
	}
	var out [][32]byte
	err := s.read(ctx, tx, func(qs *q.Queries) error {
		rs, err := qs.OllamaWithheldAmong(ctx, q.OllamaWithheldAmongParams{RepoID: repoID, Name: name, Digests: in})
		out = digests(rs)
		return err
	})
	return out, err
}

// WithheldVersions implements the port.
func (s *Store) WithheldVersions(ctx context.Context, repos []string) ([]int64, error) {
	var out []int64
	err := s.read(ctx, nil, func(qs *q.Queries) (err error) {
		out, err = qs.OllamaWithheldVersions(ctx, repos)
		return err
	})
	return out, err
}

// notifyWithheld records, in the transaction that wrote or removed a mark, that the set of names with a mark changed.
func notifyWithheld(n Notifier, tx meta.Tx, repoID int64, name string) error {
	if n == nil {
		return nil
	}
	return n.Notify(tx, cluster.AreaOllamaTombstones, 1, map[string]any{"repository": repoID, "name": name})
}
