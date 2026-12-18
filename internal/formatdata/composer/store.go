// Package composer is the data port of the Composer format (Q-ARCH-193, formats/composer.md R-COMPOSER-005, R-COMPOSER-009,
// R-COMPOSER-011): the statements on composer_versions (internal/meta/postgres/queries/composer.sql, migration 00312) behind the Store
// interface that internal/formats/composer declares, and the event package.published of an upload. The format runs no SQL; this package
// holds it, and the composition root binds one value per replica. The values that cross it are those of internal/formats/composer/rows,
// a leaf.
package composer

import (
	"context"
	"encoding/json"
	"errors"

	"github.com/guided-traffic/quader/internal/audit"
	"github.com/guided-traffic/quader/internal/backup/tables"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats/composer/rows"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
)

// The table is data (R-BAK-004): a restore brings back the versions' rows with their items, so that the documents list what the
// restored items hold and a version stays taken across a restore (R-COMPOSER-011).
//
// A table registered twice panics at start-up, so the registration lives here and nowhere else. This package is linked by the
// composition root and by cmd/quader/registry.go, which `quader migrate` needs to check the migrated schema against the registry.
func init() {
	tables.Register("composer_versions", tables.Data, tables.Options{})
}

// Options configure [New].
type Options struct {
	// DB reads outside a transaction.
	DB meta.Runner
	// Recorder records package.published in the transaction of an upload; nil records none.
	Recorder audit.Recorder
	// Source describes the request of an event; Actor its principal.
	Source func(ctx context.Context) audit.Source
	Actor  func(ctx context.Context) audit.Actor
}

// Store implements the data port of the format.
type Store struct{ o Options }

// New creates the store.
func New(o Options) (*Store, error) {
	if o.DB == nil {
		return nil, errs.E(errs.Internal, errs.CodeInternal, "composer: the data port needs a database")
	}
	return &Store{o: o}, nil
}

var errForeignTx = errors.New("composer: the transaction is not one of internal/meta/postgres")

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
func (s *Store) Version(ctx context.Context, tx meta.Tx, repoID int64, name, normalized string) (rows.Version, bool, error) {
	var out rows.Version
	var found bool
	err := s.run(ctx, tx, func(qs *q.Queries) error {
		out, found = rows.Version{}, false
		rs, err := qs.ComposerVersion(ctx, q.ComposerVersionParams{RepoID: repoID, Name: name, VersionNormalized: normalized})
		if err != nil || len(rs) == 0 {
			return err
		}
		r := rs[0]
		out = rows.Version{
			RepoID: repoID, Name: name, Normalized: normalized, Version: r.Version, SortKey: r.SortKey, Entry: r.Entry, State: r.State,
			PublishedAt: r.PublishedAt.Time,
		}
		copy(out.SHA1[:], r.Sha1)
		copy(out.SHA256[:], r.Sha256)
		found = true
		return nil
	})
	return out, found, err
}

// PutVersion implements the port.
func (s *Store) PutVersion(ctx context.Context, tx meta.Tx, v rows.Version) error {
	p := q.ComposerPutVersionParams{
		RepoID: v.RepoID, Name: v.Name, VersionNormalized: v.Normalized, Version: v.Version, SortKey: v.SortKey, Sha1: v.SHA1[:],
		Sha256: v.SHA256[:], Entry: v.Entry,
	}
	return s.run(ctx, tx, func(qs *q.Queries) error { return qs.ComposerPutVersion(ctx, p) })
}

// Entries implements the port: the rows are read as they arrive, in one read transaction, and the row handed to visit is reused.
func (s *Store) Entries(ctx context.Context, repoID int64, name string, visit func(*rows.Version) error) error {
	return s.o.DB.InTx(ctx, func(tx meta.Tx) error {
		ptx, ok := postgres.Unwrap(tx)
		if !ok {
			return errForeignTx
		}
		rs, err := ptx.Query(ctx, q.ComposerEntriesSQL, repoID, name)
		if err != nil {
			return err
		}
		defer rs.Close()
		var r q.ComposerEntriesRow
		out := rows.Version{RepoID: repoID, Name: name, State: rows.StateLive}
		for rs.Next() {
			if err := rs.Scan(&r.VersionNormalized, &r.Version, &r.SortKey, &r.Sha1, &r.Sha256, &r.Entry, &r.PublishedAt); err != nil {
				return err
			}
			out.Normalized, out.Version, out.SortKey, out.Entry, out.PublishedAt = r.VersionNormalized, r.Version, r.SortKey, r.Entry,
				r.PublishedAt.Time
			copy(out.SHA1[:], r.Sha1)
			copy(out.SHA256[:], r.Sha256)
			if err := visit(&out); err != nil {
				return err
			}
		}
		return rs.Err()
	})
}

// StoredVersions implements the port.
func (s *Store) StoredVersions(ctx context.Context, repoID int64, name string, limit int) ([]string, error) {
	var out []string
	err := s.run(ctx, nil, func(qs *q.Queries) (err error) {
		out, err = qs.ComposerStoredVersions(ctx, q.ComposerStoredVersionsParams{RepoID: repoID, Name: name, MaxRows: int64(max(limit, 0))})
		return err
	})
	return out, err
}

// RecordPublished writes package.published of an uploaded version, with the guards of a first version (audit.PublishGuards: the auto
// claim's outcome, an undetermined shadowing check), and repository.remote_package_shadowed when the version shadows a remote member's
// package on the strength of manage (R-REPO-048), in the transaction of the upload.
func (s *Store) RecordPublished(ctx context.Context, tx meta.Tx, in rows.Published) error {
	if s.o.Recorder == nil {
		return nil
	}
	details := audit.Published{
		Package: in.Name, Version: in.Version, Files: []audit.PublishedFile{audit.File(in.Path, in.SHA256, in.Size)}, Format: "composer",
		Unit: in.Name,
	}
	details.Guards(in.Claim, in.ShadowUndetermined)
	raw, err := details.Data()
	if err != nil {
		return err
	}
	if err := s.o.Recorder.RecordTx(ctx, tx, s.event(ctx, audit.EventPackagePublished, in.RepoKey, in.Name, in.Actor, raw)); err != nil {
		return err
	}
	if len(in.Shadowed) == 0 {
		return nil
	}
	exposure := make([]map[string]string, len(in.Shadowed))
	for i, p := range in.Shadowed {
		exposure[i] = map[string]string{"virtual": p.Virtual, "remote": p.Remote}
	}
	raw, err = json.Marshal(map[string]any{"package": in.Name, "exposure": exposure})
	if err != nil {
		return err
	}
	return s.o.Recorder.RecordTx(ctx, tx, s.event(ctx, audit.EventRepositoryRemotePackageShadowed, in.RepoKey, in.Name, in.Actor, raw))
}

func (s *Store) event(ctx context.Context, typ, repoKey, name, actorID string, details []byte) audit.Event {
	ev := audit.Event{
		Type: typ, Outcome: audit.Success,
		Subject:    audit.Subject{Kind: "package", Name: repoKey + "/" + name},
		Repository: repoKey, Path: name, Details: details,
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
		return audit.Actor{Kind: "system", Name: "composer"}
	}
	return audit.Actor{Kind: "user", ID: id}
}
