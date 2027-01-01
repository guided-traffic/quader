// Package gomod is the data port of the Go format (Q-ARCH-193, formats/go.md R-GO-005, R-GO-007, R-GO-009, R-GO-012, Q-GO-2): the
// statements on gomod_versions (internal/meta/postgres/queries/gomod.sql, migration 00255) and on a remote's checksum database
// (gomod_sumdb.sql, migration 00258) behind the Store interface that internal/formats/go
// declares, and the event package.published of a publish. The format runs no SQL; this package holds it, and the composition root binds
// one value per replica. The values that cross it are those of internal/formats/go/rows, a leaf. Its directory is go, a keyword: the
// package clause is gomod (Q-GO-1).
package gomod

import (
	"context"
	"encoding/json"
	"errors"

	"github.com/guided-traffic/quader/internal/audit"
	"github.com/guided-traffic/quader/internal/backup/tables"
	"github.com/guided-traffic/quader/internal/cache"
	"github.com/guided-traffic/quader/internal/cluster"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats/go/rows"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
	"github.com/guided-traffic/quader/internal/storedtext"
)

// The table is data (R-BAK-004): a restore brings back the versions' rows with their items, and with them the tombstones of the deleted
// versions, so that a version stays taken across a restore (R-GO-007).
//
// A table registered twice panics at start-up, so the registration lives here and nowhere else. This package is linked by the
// composition root and by cmd/quader/registry.go, which `quader migrate` needs to check the migrated schema against the registry.
func init() {
	tables.Register("gomod_versions", tables.Data, tables.Options{})
}

// Options configure [New].
type Options struct {
	// DB reads outside a transaction.
	DB meta.Runner
	// Recorder records package.published in the transaction of a publish; nil records none.
	Recorder audit.Recorder
	// Source describes the request of an event; Actor its principal.
	Source func(ctx context.Context) audit.Source
	Actor  func(ctx context.Context) audit.Actor
	// Caches is the replica's registry, which holds the tiles of the checksum databases (R-GO-012); nil keeps none (a restore, an
	// administrator's command).
	Caches *cache.Registry
}

// Store implements the data port of the format.
type Store struct {
	o     Options
	tiles tiles
}

// New creates the store.
func New(o Options) (*Store, error) {
	if o.DB == nil {
		return nil, errs.E(errs.Internal, errs.CodeInternal, "go: the data port needs a database")
	}
	return &Store{o: o, tiles: newTiles(o.Caches)}, nil
}

var errForeignTx = errors.New("go: the transaction is not one of internal/meta/postgres")

func txQueries(tx meta.Tx) (*q.Queries, error) {
	ptx, ok := postgres.Unwrap(tx)
	if !ok {
		return nil, errForeignTx
	}
	return q.New(ptx), nil
}

// run runs fn in tx when there is one and in a short transaction of its own otherwise.
func (s *Store) run(ctx context.Context, tx meta.Tx, fn func(qs *q.Queries) error) error {
	in := func(tx meta.Tx) error {
		qs, err := txQueries(tx)
		if err != nil {
			return err
		}
		return fn(qs)
	}
	if tx != nil {
		return in(tx)
	}
	return s.o.DB.InTx(ctx, in)
}

// Version implements the port.
func (s *Store) Version(ctx context.Context, tx meta.Tx, repoID int64, module, version string) (rows.Version, bool, error) {
	var out rows.Version
	var found bool
	err := s.run(ctx, tx, func(qs *q.Queries) error {
		out, found = rows.Version{}, false
		rs, err := qs.GomodVersion(ctx, q.GomodVersionParams{RepoID: repoID, Module: module, Version: version})
		if err != nil || len(rs) == 0 {
			return err
		}
		r := rs[0]
		out = rows.Version{
			RepoID: repoID, Module: module, Version: version, ZipHash: r.ZipHash, ModHash: r.ModHash, State: r.State,
			PublishedAt: r.PublishedAt.Time,
		}
		found = true
		return nil
	})
	return out, found, err
}

// LockFolded implements the port. Its lock needs the transaction it is held in: without one it would end with its own.
func (s *Store) LockFolded(ctx context.Context, tx meta.Tx, repoID int64, folded string) error {
	if tx == nil {
		return errs.E(errs.Internal, errs.CodeInternal, "go: the lock of a module path's fold is taken in a transaction")
	}
	return cluster.LockRepositoryName(ctx, tx, cluster.LockGoModuleFold, repoID, folded)
}

// Confused implements the port.
func (s *Store) Confused(ctx context.Context, tx meta.Tx, repoID int64, module, folded string) (string, bool, error) {
	var held []string
	err := s.run(ctx, tx, func(qs *q.Queries) (err error) {
		held, err = qs.GomodConfused(ctx, q.GomodConfusedParams{RepoID: repoID, ModuleFolded: folded, Module: module})
		return err
	})
	if err != nil || len(held) == 0 {
		return "", false, err
	}
	return held[0], true, nil
}

// PutVersion implements the port.
func (s *Store) PutVersion(ctx context.Context, tx meta.Tx, v rows.Version) error {
	p := versionRow(v)
	return s.run(ctx, tx, func(qs *q.Queries) error { return qs.GomodPutVersion(ctx, p) })
}

// versionRow is the row of a version as the statement takes it: its facts are cleaned of what jsonb refuses (Q-ARCH-1596), its README is
// bytes and stays as published.
func versionRow(v rows.Version) q.GomodPutVersionParams {
	readme := v.Readme.Text
	if readme == nil {
		readme = []byte{}
	}
	return q.GomodPutVersionParams{
		RepoID: v.RepoID, Module: v.Module, ModuleFolded: v.Folded, Version: v.Version, ZipHash: v.ZipHash, ModHash: v.ModHash,
		Facts: storedtext.JSON(v.Facts), ReadmeName: v.Readme.Name, Readme: readme, ReadmeCut: v.Readme.Cut,
	}
}

// CopyVersion implements the port: the version's row, and the source's verified record of the checksum database where it is of the version's hashes (Q-GO-42,
// Q-GO-23371).
func (s *Store) CopyVersion(ctx context.Context, tx meta.Tx, fromRepoID, toRepoID int64, module, version string) (bool, error) {
	var n int64
	err := s.run(ctx, tx, func(qs *q.Queries) (err error) {
		n, err = qs.GomodCopyVersion(ctx, q.GomodCopyVersionParams{ToRepoID: toRepoID, FromRepoID: fromRepoID, Module: module, Version: version})
		if err != nil || n == 0 {
			return err
		}
		return qs.GomodCopySumRecord(ctx, q.GomodCopySumRecordParams{ToRepoID: toRepoID, FromRepoID: fromRepoID, Module: module, Version: version})
	})
	return n > 0, err
}

// CopySumRecord implements the port.
func (s *Store) CopySumRecord(ctx context.Context, tx meta.Tx, fromRepoID, toRepoID int64, module, version string) error {
	return s.run(ctx, tx, func(qs *q.Queries) error {
		return qs.GomodCopySumRecord(ctx, q.GomodCopySumRecordParams{ToRepoID: toRepoID, FromRepoID: fromRepoID, Module: module, Version: version})
	})
}

// RemoveVersion implements the port.
func (s *Store) RemoveVersion(ctx context.Context, tx meta.Tx, repoID int64, module, version, state string) (bool, error) {
	if state != rows.StateTrashed && state != rows.StateDeleted {
		return false, errs.E(errs.Internal, errs.CodeInternal, "go: a version is removed to the trash or to its tombstone")
	}
	var n int64
	err := s.run(ctx, tx, func(qs *q.Queries) (err error) {
		n, err = qs.GomodRemoveVersion(ctx, q.GomodRemoveVersionParams{State: state, RepoID: repoID, Module: module, Version: version})
		return err
	})
	return n > 0, err
}

// RestoreVersion implements the port.
func (s *Store) RestoreVersion(ctx context.Context, tx meta.Tx, repoID int64, module, version string) (bool, error) {
	var n int64
	err := s.run(ctx, tx, func(qs *q.Queries) (err error) {
		n, err = qs.GomodRestoreVersion(ctx, q.GomodRestoreVersionParams{RepoID: repoID, Module: module, Version: version})
		return err
	})
	return n > 0, err
}

// StoredVersions implements the port.
func (s *Store) StoredVersions(ctx context.Context, repoID int64, module string, limit int) ([]string, error) {
	var out []string
	err := s.run(ctx, nil, func(qs *q.Queries) (err error) {
		out, err = qs.GomodStoredVersions(ctx, q.GomodStoredVersionsParams{RepoID: repoID, Module: module, MaxRows: int64(max(limit, 0))})
		return err
	})
	return out, err
}

// RecordPublished writes package.published of a published module version, with the guards of a first version (audit.PublishGuards: the
// auto claim's outcome, an undetermined shadowing check), and repository.remote_package_shadowed when the version shadows a remote
// member's module on the strength of manage (R-REPO-048), in the transaction of the publish. The event names the zip and the .mod, the
// two h1: hashes and what the publish left out of the zip (R-GO-005).
func (s *Store) RecordPublished(ctx context.Context, tx meta.Tx, in rows.Published) error {
	if s.o.Recorder == nil {
		return nil
	}
	details := audit.Published{
		Package: in.Module, Version: in.Version,
		Files:   []audit.PublishedFile{audit.File(in.Path, in.SHA256, in.Size), audit.File(in.ModPath, in.ModSHA256, in.ModSize)},
		ZipHash: in.ZipHash, ModHash: in.ModHash, LeftOut: in.LeftOut,
		// The module is the unit its files' events name, so that the audit log shows a zip and its .mod as one row (R-OPS-056).
		Format: "go", Unit: in.Module, CopiedFrom: in.CopiedFrom,
	}
	details.Guards(in.Claim, in.ShadowUndetermined)
	raw, err := details.Data()
	if err != nil {
		return err
	}
	if err := s.o.Recorder.RecordTx(ctx, tx, s.event(ctx, audit.EventPackagePublished, in.RepoKey, in.Module, in.Actor, raw)); err != nil {
		return err
	}
	if len(in.Shadowed) == 0 {
		return nil
	}
	exposure := make([]map[string]string, len(in.Shadowed))
	for i, p := range in.Shadowed {
		exposure[i] = map[string]string{"virtual": p.Virtual, "remote": p.Remote}
	}
	raw, err = json.Marshal(map[string]any{"package": in.Module, "exposure": exposure})
	if err != nil {
		return err
	}
	return s.o.Recorder.RecordTx(ctx, tx, s.event(ctx, audit.EventRepositoryRemotePackageShadowed, in.RepoKey, in.Module, in.Actor, raw))
}

func (s *Store) event(ctx context.Context, typ, repoKey, module, actorID string, details []byte) audit.Event {
	ev := audit.Event{
		Type: typ, Outcome: audit.Success,
		Subject:    audit.Subject{Kind: "package", Name: repoKey + "/" + module},
		Repository: repoKey, Path: module, Details: details,
	}
	if s.o.Source != nil {
		ev.Source = s.o.Source(ctx)
	}
	ev.Actor = s.actorOf(ctx, actorID)
	return ev
}

// actorOf describes the actor of an event by the principal's id: the actor of the request when it is that principal, else a user with
// that id.
func (s *Store) actorOf(ctx context.Context, id string) audit.Actor {
	if s.o.Actor != nil {
		if a := s.o.Actor(ctx); a.Kind != "" && a.ID == id {
			return a
		}
	}
	if id == "" {
		return audit.Actor{Kind: "system", Name: "go"}
	}
	return audit.Actor{Kind: "user", ID: id}
}
