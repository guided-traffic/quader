// Package cargo is the data port of the Cargo format (Q-ARCH-193, formats/cargo.md R-CARGO-004, R-CARGO-006, R-CARGO-010 to R-CARGO-016,
// R-CARGO-024): the statements on cargo_versions and a remote's stored index files (internal/meta/postgres/queries/cargo.sql, migration 00301) behind
// the Store interface that internal/formats/cargo declares, and the events package.published of a publish and package.metadata_changed of a yank. The format
// runs no SQL; this package holds it, and the composition root binds one value per replica. The values that cross it are those of
// internal/formats/cargo/rows, a leaf.
package cargo

import (
	"context"
	"encoding/json"
	"errors"

	"github.com/guided-traffic/quader/internal/audit"
	"github.com/guided-traffic/quader/internal/backup/tables"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formatdata/marks"
	"github.com/guided-traffic/quader/internal/formats/cargo/rows"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
	"github.com/guided-traffic/quader/internal/storedtext"
)

// The table is data (R-BAK-004): a restore brings back the versions' rows with their items, and with them the tombstones of the deleted
// versions, so that a version stays taken across a restore (R-CARGO-011).
//
// A table registered twice panics at start-up, so the registration lives here and nowhere else. This package is linked by the
// composition root and by cmd/quader/registry.go, which `quader migrate` needs to check the migrated schema against the registry.
func init() {
	tables.Register("cargo_versions", tables.Data, tables.Options{})
}

// Options configure [New].
type Options struct {
	// DB reads outside a transaction.
	DB meta.Runner
	// Recorder records package.published and package.metadata_changed in the transaction of a publish or a yank; nil records none.
	Recorder audit.Recorder
	// Source describes the request of an event; Actor its principal.
	Source func(ctx context.Context) audit.Source
	Actor  func(ctx context.Context) audit.Actor
	// Blobs reads a remote's stored index file whole, verified against its digest (remote.go); nil reads none.
	Blobs BlobReader
}

// Store implements the data port of the format.
type Store struct{ o Options }

// New creates the store.
func New(o Options) (*Store, error) {
	if o.DB == nil {
		return nil, errs.E(errs.Internal, errs.CodeInternal, "cargo: the data port needs a database")
	}
	return &Store{o: o}, nil
}

var errForeignTx = errors.New("cargo: the transaction is not one of internal/meta/postgres")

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
func (s *Store) Version(ctx context.Context, tx meta.Tx, repoID int64, canonical, versionCanon string) (rows.Version, bool, error) {
	var out rows.Version
	var found bool
	err := s.run(ctx, tx, func(qs *q.Queries) error {
		out, found = rows.Version{}, false
		rs, err := qs.CargoVersion(ctx, q.CargoVersionParams{RepoID: repoID, NameCanon: canonical, VersionCanon: versionCanon})
		if err != nil || len(rs) == 0 {
			return err
		}
		r := rs[0]
		out = rows.Version{
			RepoID: repoID, Canonical: canonical, Name: r.Name, VersionCanon: versionCanon, Version: r.Version, Line: r.Line,
			Yanked: r.Yanked, YankReason: r.YankReason, State: r.State, PublishedAt: r.PublishedAt.Time, ChangedAt: r.ChangedAt.Time,
		}
		copy(out.Cksum[:], r.Cksum)
		found = true
		return nil
	})
	return out, found, err
}

// Spelling implements the port.
func (s *Store) Spelling(ctx context.Context, tx meta.Tx, repoID int64, canonical string) (string, bool, error) {
	var held []string
	err := s.run(ctx, tx, func(qs *q.Queries) (err error) {
		held, err = qs.CargoSpelling(ctx, q.CargoSpellingParams{RepoID: repoID, NameCanon: canonical})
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
	return s.run(ctx, tx, func(qs *q.Queries) error { return qs.CargoPutVersion(ctx, p) })
}

// versionRow is the row of a version as the statement takes it: its facts are cleaned of what jsonb refuses (Q-ARCH-1596), its line and
// its README are bytes and stay as published.
func versionRow(v rows.Version) q.CargoPutVersionParams {
	readme := v.Readme.Text
	if readme == nil {
		readme = []byte{}
	}
	return q.CargoPutVersionParams{
		RepoID: v.RepoID, NameCanon: v.Canonical, Name: v.Name, VersionCanon: v.VersionCanon, Version: v.Version, Cksum: v.Cksum[:],
		Line: v.Line, Yanked: v.Yanked, Facts: storedtext.JSON(v.Facts), Readme: readme, ReadmeCut: v.Readme.Cut,
	}
}

// RemoveVersion implements the port.
func (s *Store) RemoveVersion(ctx context.Context, tx meta.Tx, repoID int64, canonical, versionCanon, state string) (bool, error) {
	qs, err := txQueries(tx)
	if err != nil {
		return false, err
	}
	n, err := qs.CargoRemoveVersion(ctx, q.CargoRemoveVersionParams{
		State: state, RepoID: repoID, NameCanon: canonical, VersionCanon: versionCanon,
	})
	return n > 0, err
}

// RestoreVersion implements the port.
func (s *Store) RestoreVersion(ctx context.Context, tx meta.Tx, repoID int64, canonical, versionCanon string) (bool, error) {
	qs, err := txQueries(tx)
	if err != nil {
		return false, err
	}
	n, err := qs.CargoRestoreVersion(ctx, q.CargoRestoreVersionParams{RepoID: repoID, NameCanon: canonical, VersionCanon: versionCanon})
	return n > 0, err
}

// CopyVersion implements the port.
func (s *Store) CopyVersion(ctx context.Context, tx meta.Tx, fromRepoID, toRepoID int64, canonical, versionCanon string) (bool, error) {
	qs, err := txQueries(tx)
	if err != nil {
		return false, err
	}
	n, err := qs.CargoCopyVersion(ctx, q.CargoCopyVersionParams{
		ToRepoID: toRepoID, FromRepoID: fromRepoID, NameCanon: canonical, VersionCanon: versionCanon,
	})
	return n > 0, err
}

// Lines implements the port.
func (s *Store) Lines(ctx context.Context, tx meta.Tx, repoID int64, canonical string) ([]rows.Line, error) {
	var out []rows.Line
	err := s.run(ctx, tx, func(qs *q.Queries) error {
		rs, err := qs.CargoLines(ctx, q.CargoLinesParams{RepoID: repoID, NameCanon: canonical})
		out = make([]rows.Line, len(rs))
		for i, r := range rs {
			out[i] = rows.Line{Name: r.Name, Version: r.Version, Line: r.Line, ChangedAt: r.ChangedAt.Time}
		}
		return err
	})
	return out, err
}

// SetYank implements the port: the row's yanked, its line and its reason, and package.metadata_changed with the change yank (with the
// reason where there is one) or unyank, in tx, which holds the crate's lock.
func (s *Store) SetYank(ctx context.Context, tx meta.Tx, c rows.YankChange) (bool, error) {
	qs, err := txQueries(tx)
	if err != nil {
		return false, err
	}
	n, err := qs.CargoSetYank(ctx, q.CargoSetYankParams{
		Yanked: c.Yanked, YankReason: c.Reason, Line: c.Line, RepoID: c.RepoID, NameCanon: c.Canonical, VersionCanon: c.VersionCanon,
	})
	if err != nil || n == 0 || s.o.Recorder == nil {
		return n > 0, err
	}
	details := map[string]any{"package": c.Canonical, "version": c.Version, "change": audit.ChangeUnyank}
	if c.Yanked {
		details["change"] = audit.ChangeYank
		if c.Reason != "" {
			details["reason"] = c.Reason
		}
	}
	raw, err := json.Marshal(details)
	if err != nil {
		return false, err
	}
	ev := s.event(ctx, audit.EventPackageMetadataChanged, c.RepoKey, c.Canonical, c.Actor, raw)
	e, mark := yankEntry(c)
	ev.Journal, err = marks.EncodeVersion(ctx, qs, e, mark)
	if err != nil {
		return false, err
	}
	return true, s.o.Recorder.RecordTx(ctx, tx, ev)
}

// Search implements the port.
func (s *Store) Search(ctx context.Context, repoID int64, query string, limit int) ([]rows.Crate, error) {
	var out []rows.Crate
	err := s.run(ctx, nil, func(qs *q.Queries) error {
		rs, err := qs.CargoSearch(ctx, q.CargoSearchParams{RepoID: repoID, Query: query, MaxCrates: int64(max(limit, 0))})
		out = make([]rows.Crate, len(rs))
		for i, r := range rs {
			c := rows.Crate{Canonical: r.NameCanon, Name: r.Name, Versions: make([]rows.CrateVersion, len(r.Versions))}
			for j, v := range r.Versions {
				c.Versions[j] = rows.CrateVersion{Version: v, Yanked: r.Yanked[j], Copied: r.Upstream[j], Description: r.Descriptions[j]}
			}
			out[i] = c
		}
		return err
	})
	return out, err
}

// StoredVersions implements the port.
func (s *Store) StoredVersions(ctx context.Context, repoID int64, canonical string, limit int) ([]string, error) {
	var out []string
	err := s.run(ctx, nil, func(qs *q.Queries) (err error) {
		out, err = qs.CargoStoredVersions(ctx, q.CargoStoredVersionsParams{RepoID: repoID, NameCanon: canonical, MaxRows: int64(max(limit, 0))})
		return err
	})
	return out, err
}

// RecordPublished writes package.published of a published or copied crate version, with the guards of a first version
// (audit.PublishGuards: the auto claim's outcome, an undetermined shadowing check), and repository.remote_package_shadowed when the
// version shadows a remote member's crate on the strength of manage (R-REPO-048), in the transaction of the publish or the copy.
func (s *Store) RecordPublished(ctx context.Context, tx meta.Tx, in rows.Published) error {
	if s.o.Recorder == nil {
		return nil
	}
	details := audit.Published{
		Package: in.Canonical, Version: in.Version, Files: []audit.PublishedFile{audit.File(in.Path, in.SHA256, in.Size)}, Format: "cargo",
		Unit: in.Canonical, CopiedFrom: in.CopiedFrom,
	}
	details.Guards(in.Claim, in.ShadowUndetermined)
	raw, err := details.Data()
	if err != nil {
		return err
	}
	if err := s.o.Recorder.RecordTx(ctx, tx, s.event(ctx, audit.EventPackagePublished, in.RepoKey, in.Canonical, in.Actor, raw)); err != nil {
		return err
	}
	if len(in.Shadowed) == 0 {
		return nil
	}
	exposure := make([]map[string]string, len(in.Shadowed))
	for i, p := range in.Shadowed {
		exposure[i] = map[string]string{"virtual": p.Virtual, "remote": p.Remote}
	}
	raw, err = json.Marshal(map[string]any{"package": in.Canonical, "exposure": exposure})
	if err != nil {
		return err
	}
	return s.o.Recorder.RecordTx(ctx, tx, s.event(ctx, audit.EventRepositoryRemotePackageShadowed, in.RepoKey, in.Canonical, in.Actor, raw))
}

func (s *Store) event(ctx context.Context, typ, repoKey, canonical, actorID string, details []byte) audit.Event {
	ev := audit.Event{
		Type: typ, Outcome: audit.Success,
		Subject:    audit.Subject{Kind: "package", Name: repoKey + "/" + canonical},
		Repository: repoKey, Path: canonical, Details: details,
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
		return audit.Actor{Kind: "system", Name: "cargo"}
	}
	return audit.Actor{Kind: "user", ID: id}
}
