// Package composer is the data port of the Composer format (Q-ARCH-193, formats/composer.md R-COMPOSER-005, R-COMPOSER-009,
// R-COMPOSER-011 to R-COMPOSER-016): the statements on composer_versions and composer_abandoned (internal/meta/postgres/queries/composer.sql,
// migrations 00312 and 00314) and a remote's stored documents behind the Store interface that internal/formats/composer declares, the
// event package.published of an upload or a copy and package.metadata_changed of an abandoned mark. The format runs no SQL; this package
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
	"github.com/guided-traffic/quader/internal/formatdata/docstamp"
	"github.com/guided-traffic/quader/internal/formatdata/marks"
	"github.com/guided-traffic/quader/internal/formats/composer/rows"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
)

// The tables are data (R-BAK-004): a restore brings back the versions' rows with their items, so that the documents list what the
// restored items hold and a version stays taken across a restore (R-COMPOSER-011), and the packages' abandoned marks (R-COMPOSER-012).
//
// A table registered twice panics at start-up, so the registration lives here and nowhere else. This package is linked by the
// composition root and by cmd/quader/registry.go, which `quader migrate` needs to check the migrated schema against the registry.
func init() {
	tables.Register("composer_versions", tables.Data, tables.Options{})
	tables.Register("composer_abandoned", tables.Data, tables.Options{})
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
	// Blobs reads a remote's stored upstream document whole, verified against its digest (remote.go); nil reads none.
	Blobs BlobReader
}

// Store implements the data port of the format.
type Store struct {
	o Options
	docstamp.Stamps
}

// New creates the store.
func New(o Options) (*Store, error) {
	if o.DB == nil {
		return nil, errs.E(errs.Internal, errs.CodeInternal, "composer: the data port needs a database")
	}
	return &Store{o: o, Stamps: docstamp.Stamps{DB: o.DB}}, nil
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
		Sha256: v.SHA256[:], Entry: v.Entry, Readme: readmeText(v.Readme), ReadmeFile: v.Readme.File,
	}
	return s.run(ctx, tx, func(qs *q.Queries) error { return qs.ComposerPutVersion(ctx, p) })
}

// readmeText is the README's column: empty bytes, never NULL, for a version without one.
func readmeText(r rows.Readme) []byte {
	if r.Text == nil {
		return []byte{}
	}
	return r.Text
}

// Entries implements the port: the rows are read as they arrive, in one read transaction, and the row handed to visit is reused. begin runs
// at the start of every attempt, because a retried transaction starts over.
func (s *Store) Entries(ctx context.Context, repoID int64, name string, begin func(), visit func(*rows.Version) error) error {
	return s.o.DB.InTx(ctx, func(tx meta.Tx) error {
		begin()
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
		Unit: in.Name, CopiedFrom: in.CopiedFrom,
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

// RemoveVersion implements the port.
func (s *Store) RemoveVersion(ctx context.Context, tx meta.Tx, repoID int64, name, normalized, state string) (bool, error) {
	var n int64
	err := s.run(ctx, tx, func(qs *q.Queries) (err error) {
		n, err = qs.ComposerRemoveVersion(ctx, q.ComposerRemoveVersionParams{State: state, RepoID: repoID, Name: name, VersionNormalized: normalized})
		return err
	})
	return n > 0, err
}

// RestoreVersion implements the port.
func (s *Store) RestoreVersion(ctx context.Context, tx meta.Tx, repoID int64, name, normalized string) (bool, error) {
	var n int64
	err := s.run(ctx, tx, func(qs *q.Queries) (err error) {
		n, err = qs.ComposerRestoreVersion(ctx, q.ComposerRestoreVersionParams{RepoID: repoID, Name: name, VersionNormalized: normalized})
		return err
	})
	return n > 0, err
}

// CopyVersion implements the port.
func (s *Store) CopyVersion(ctx context.Context, tx meta.Tx, fromRepo, toRepo int64, name, normalized string, entry []byte) (bool, error) {
	var n int64
	err := s.run(ctx, tx, func(qs *q.Queries) (err error) {
		n, err = qs.ComposerCopyVersion(ctx, q.ComposerCopyVersionParams{
			ToRepoID: toRepo, FromRepoID: fromRepo, Name: name, VersionNormalized: normalized, Entry: entry,
		})
		return err
	})
	return n > 0, err
}

// Abandoned implements the port.
func (s *Store) Abandoned(ctx context.Context, tx meta.Tx, repoID int64, name string) (rows.Abandoned, bool, error) {
	var out rows.Abandoned
	found := false
	err := s.run(ctx, tx, func(qs *q.Queries) error {
		out, found = rows.Abandoned{}, false
		rs, err := qs.ComposerAbandoned(ctx, q.ComposerAbandonedParams{RepoID: repoID, Name: name})
		if err != nil || len(rs) == 0 {
			return err
		}
		out, found = rows.Abandoned{Replacement: rs[0].Replacement, By: rs[0].AbandonedBy}, true
		return nil
	})
	return out, found, err
}

// SetAbandoned implements the port: package.metadata_changed with the change deprecate or undeprecate, the package and no version, and
// the replacement as alternatePackage where there is one (operations-and-observability.md, R-API-085).
func (s *Store) SetAbandoned(ctx context.Context, tx meta.Tx, repoID int64, repoKey, name string, a *rows.Abandoned, actor string) (bool, error) {
	qs, err := txQueries(tx)
	if err != nil {
		return false, err
	}
	details := map[string]any{"package": name, "change": audit.ChangeUndeprecate}
	var n int64
	if a == nil {
		n, err = qs.ComposerClearAbandoned(ctx, q.ComposerClearAbandonedParams{RepoID: repoID, Name: name})
	} else {
		details["change"] = audit.ChangeDeprecate
		if a.Replacement != "" {
			details["alternatePackage"] = map[string]any{"name": a.Replacement}
		}
		n, err = qs.ComposerSetAbandoned(ctx, q.ComposerSetAbandonedParams{
			RepoID: repoID, Name: name, Replacement: a.Replacement, AbandonedBy: a.By,
		})
	}
	if err != nil || n == 0 {
		return false, err
	}
	if s.o.Recorder == nil {
		return true, nil
	}
	raw, err := json.Marshal(details)
	if err != nil {
		return false, err
	}
	ev := s.event(ctx, audit.EventPackageMetadataChanged, repoKey, name, actor, raw)
	ev.Journal, err = marks.Encode(abandonmentEntry(repoID, name, a))
	if err != nil {
		return false, err
	}
	return true, s.o.Recorder.RecordTx(ctx, tx, ev)
}

// AbandonedOf implements the port.
func (s *Store) AbandonedOf(ctx context.Context, keys []rows.PackageKey) (map[rows.PackageKey]rows.Abandoned, error) {
	out := map[rows.PackageKey]rows.Abandoned{}
	if len(keys) == 0 {
		return out, nil
	}
	p := q.ComposerAbandonedOfParams{RepoIds: make([]int64, len(keys)), Names: make([]string, len(keys))}
	for i, k := range keys {
		p.RepoIds[i], p.Names[i] = k.RepoID, k.Name
	}
	err := s.run(ctx, nil, func(qs *q.Queries) error {
		rs, err := qs.ComposerAbandonedOf(ctx, p)
		for _, r := range rs {
			out[rows.PackageKey{RepoID: r.RepoID, Name: r.Name}] = rows.Abandoned{Replacement: r.Replacement}
		}
		return err
	})
	return out, err
}

// ViewAbandoned implements the port.
func (s *Store) ViewAbandoned(ctx context.Context, repos []string, limit int) ([]int64, error) {
	var out []int64
	err := s.run(ctx, nil, func(qs *q.Queries) (err error) {
		out, err = qs.ComposerViewAbandoned(ctx, q.ComposerViewAbandonedParams{Repos: repos, RowLimit: int32(min(max(limit, 0), 1<<20))}) //nolint:gosec // bounded above
		return err
	})
	return out, err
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
