package gomod

import (
	"bytes"
	"context"
	"time"

	"github.com/guided-traffic/quader/internal/backup/tables"
	"github.com/guided-traffic/quader/internal/cache"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats/go/rows"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
)

// The checksum database's rows (formats/go.md R-GO-012, migration 00258) are data (R-BAK-004): a restore brings back a remote's records
// with its items, and the installation's newest verified tree heads, so that a database that forked its log meanwhile is still caught.
func init() {
	tables.Register("gomod_sumdb_records", tables.Data, tables.Options{})
	tables.Register("gomod_sumdb_heads", tables.Data, tables.Options{})
}

// CacheTiles is the registered name of the replica's cache of the checksum databases' tiles (R-GO-012).
const CacheTiles = "gomod_sumdb_tiles"

// The bound of the tiles' cache and its safety period (R-ARCH-018). A tile the client proved never changes, so the period only bounds
// how long a tile nobody reads stays in memory; 16 MiB keep the tiles of some thousand lookups, and a tile not kept is read again through
// the remote's query cache.
const (
	tilesBytes = 16 << 20
	tilesTTL   = time.Hour
)

// tiles is the port's [rows.TileCache] over the registered cache; nil keeps nothing.
type tiles struct{ c *cache.Cache[string, []byte] }

func newTiles(caches *cache.Registry) tiles {
	if caches == nil {
		return tiles{}
	}
	return tiles{c: cache.Register(caches, CacheTiles, cache.Options[string, []byte]{
		MaxBytes: tilesBytes, SafetyTTL: tilesTTL,
		Weigh: func(k string, b []byte) int64 { return int64(len(k) + len(b)) },
	})}
}

// Get implements [rows.TileCache].
func (t tiles) Get(key string) ([]byte, bool) {
	if t.c == nil {
		return nil, false
	}
	return t.c.Get(key)
}

// Put implements [rows.TileCache].
func (t tiles) Put(key string, data []byte) {
	if t.c != nil {
		t.c.Set(key, bytes.Clone(data))
	}
}

// SumTiles implements the port.
func (s *Store) SumTiles() rows.TileCache { return s.tiles }

// SumRecord implements the port.
func (s *Store) SumRecord(ctx context.Context, tx meta.Tx, repoID int64, module, version string) (rows.SumRecord, bool, error) {
	var (
		out   rows.SumRecord
		found bool
	)
	err := s.run(ctx, tx, func(qs *q.Queries) error {
		rs, err := qs.GomodSumRecord(ctx, q.GomodSumRecordParams{RepoID: repoID, Module: module, Version: version})
		if err != nil || len(rs) == 0 {
			found = false
			return err
		}
		r := rs[0]
		out, found = rows.SumRecord{State: r.State, ZipHash: r.ZipHash, ModHash: r.ModHash, Database: r.Database, RecordedAt: r.RecordedAt.Time}, true
		return nil
	})
	return out, found, err
}

// SumServed implements the port.
func (s *Store) SumServed(ctx context.Context, repoID int64, module, version string) (rows.SumServed, error) {
	var out rows.SumServed
	err := s.run(ctx, nil, func(qs *q.Queries) error {
		rs, err := qs.GomodSumServed(ctx, q.GomodSumServedParams{RepoID: repoID, Module: module, Version: version})
		if err != nil {
			return err
		}
		if len(rs) == 0 {
			return errs.E(errs.NotFound, errs.CodeNotFound, "The repository does not exist.")
		}
		r := rs[0]
		out = rows.SumServed{
			Policy: r.Policy, Database: r.ChecksumDatabase, Private: r.PrivatePaths, ZipHash: r.StoredZipHash,
			Record: rows.SumRecord{State: r.State, ZipHash: r.ZipHash, ModHash: r.ModHash, Database: r.Database, RecordedAt: r.RecordedAt.Time},
		}
		return nil
	})
	return out, err
}

// PutSumRecord implements the port: the record replaces the version's.
func (s *Store) PutSumRecord(ctx context.Context, tx meta.Tx, repoID int64, module, version string, r rows.SumRecord) error {
	if err := knownState(r); err != nil {
		return err
	}
	return s.run(ctx, tx, func(qs *q.Queries) error {
		return qs.GomodPutSumRecord(ctx, q.GomodPutSumRecordParams{
			RepoID: repoID, Module: module, Version: version, State: r.State, ZipHash: r.ZipHash, ModHash: r.ModHash, Database: r.Database,
		})
	})
}

// AddSumRecord implements the port: a version recorded before keeps its record.
func (s *Store) AddSumRecord(ctx context.Context, tx meta.Tx, repoID int64, module, version string, r rows.SumRecord) error {
	if err := knownState(r); err != nil {
		return err
	}
	return s.run(ctx, tx, func(qs *q.Queries) error {
		return qs.GomodAddSumRecord(ctx, q.GomodAddSumRecordParams{
			RepoID: repoID, Module: module, Version: version, State: r.State, ZipHash: r.ZipHash, ModHash: r.ModHash, Database: r.Database,
		})
	})
}

// knownState refuses a record whose state the column does not take.
func knownState(r rows.SumRecord) error {
	switch r.State {
	case rows.SumVerified, rows.SumAbsent, rows.SumUnchecked:
		return nil
	}
	return errs.E(errs.Internal, errs.CodeInternal, "go: no state of a version against the checksum database: "+r.State)
}

// HoldsUnverified implements the port.
func (s *Store) HoldsUnverified(ctx context.Context, repoID int64, module, database string) (bool, error) {
	var out bool
	err := s.run(ctx, nil, func(qs *q.Queries) (err error) {
		out, err = qs.GomodHoldsUnverified(ctx, q.GomodHoldsUnverifiedParams{RepoID: repoID, Module: module, Database: database})
		return err
	})
	return out, err
}

// SumHead implements the port: nil while the installation verified no tree head of the database.
func (s *Store) SumHead(ctx context.Context, key string) ([]byte, error) {
	var out []byte
	err := s.run(ctx, nil, func(qs *q.Queries) error {
		rs, err := qs.GomodSumHead(ctx, key)
		if err != nil || len(rs) == 0 {
			out = nil
			return err
		}
		out = rs[0]
		return nil
	})
	return out, err
}

// SwapSumHead implements the port: the first head of a database is inserted, a later one replaces the head the caller read; ok is false
// when another request wrote one meanwhile.
func (s *Store) SwapSumHead(ctx context.Context, key string, old, next []byte) (bool, error) {
	var n int64
	err := s.run(ctx, nil, func(qs *q.Queries) (err error) {
		if len(old) == 0 {
			n, err = qs.GomodInsertSumHead(ctx, q.GomodInsertSumHeadParams{Key: key, Note: next})
			return err
		}
		n, err = qs.GomodSwapSumHead(ctx, q.GomodSwapSumHeadParams{Key: key, Old: old, Next: next})
		return err
	})
	return n == 1, err
}
