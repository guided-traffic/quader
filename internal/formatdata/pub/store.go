// Package pub is the data port of the pub format (Q-ARCH-193, formats/pub.md R-PUB-003, R-PUB-007, R-PUB-009, R-PUB-010): the statements
// on pub_packages and pub_versions (internal/meta/postgres/queries/pub.sql) behind the Store interface that internal/formats/pub declares,
// and the event package.published of a publish. The format runs no SQL; this package holds it, and the composition root binds one value per
// replica. The values that cross it are those of internal/formats/pub/rows, a leaf.
package pub

import (
	"context"
	"encoding/json"
	"errors"
	"math"

	"github.com/guided-traffic/quader/internal/audit"
	"github.com/guided-traffic/quader/internal/backup/tables"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats/pub/rows"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
)

// The tables are data (R-BAK-004): a restore brings back the packages' and versions' rows with their items, and with them the tombstones
// of the deleted versions, so that a version stays taken across a restore (R-PUB-010).
//
// A table registered twice panics at start-up, so the registration lives here and nowhere else. This package is linked by the
// composition root and by cmd/quader/registry.go, which `quader migrate` needs to check the migrated schema against the registry.
func init() {
	tables.Register("pub_packages", tables.Data, tables.Options{})
	tables.Register("pub_versions", tables.Data, tables.Options{})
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
	// Blobs reads the upstream listing a remote stores (StoredListing); nil reads none.
	Blobs BlobReader
}

// Store implements the data port of the format.
type Store struct{ o Options }

// New creates the store.
func New(o Options) (*Store, error) {
	if o.DB == nil {
		return nil, errs.E(errs.Internal, errs.CodeInternal, "pub: the data port needs a database")
	}
	return &Store{o: o}, nil
}

var errForeignTx = errors.New("pub: the transaction is not one of internal/meta/postgres")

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

// Package implements the port.
func (s *Store) Package(ctx context.Context, tx meta.Tx, repoID int64, fold string) (rows.Package, bool, error) {
	var out rows.Package
	var found bool
	err := s.run(ctx, tx, func(qs *q.Queries) error {
		rs, err := qs.PubPackage(ctx, q.PubPackageParams{RepoID: repoID, NameFold: fold})
		if err != nil || len(rs) == 0 {
			return err
		}
		r := rs[0]
		out, found = rows.Package{RepoID: repoID, Fold: fold, Name: r.Name, Discontinued: r.Discontinued, ReplacedBy: r.ReplacedBy}, true
		return nil
	})
	return out, found, err
}

// LockPackage implements the port: the fold's row inserted with the spelling where the repository never held it, then locked and read.
func (s *Store) LockPackage(ctx context.Context, tx meta.Tx, repoID int64, fold, name string) (string, error) {
	qs, err := txQueries(tx)
	if err != nil {
		return "", err
	}
	if err := qs.PubInsertPackage(ctx, q.PubInsertPackageParams{RepoID: repoID, NameFold: fold, Name: name}); err != nil {
		return "", err
	}
	return qs.PubLockPackage(ctx, q.PubLockPackageParams{RepoID: repoID, NameFold: fold})
}

// Versions implements the port.
func (s *Store) Versions(ctx context.Context, tx meta.Tx, repoID int64, fold string) ([]rows.Version, error) {
	var out []rows.Version
	err := s.run(ctx, tx, func(qs *q.Queries) error {
		rs, err := qs.PubVersions(ctx, q.PubVersionsParams{RepoID: repoID, NameFold: fold})
		out = make([]rows.Version, len(rs))
		for i, r := range rs {
			v := rows.Version{
				RepoID: repoID, Fold: fold, Name: r.Name, Version: r.Version, Canonical: r.VersionCanon, SortKey: r.SortKey, Size: r.Size,
				Pubspec: []byte(r.Pubspec), SDK: r.Sdk, Flutter: r.Flutter, Retracted: r.Retracted, RetractReason: r.RetractReason,
				State: r.State, PublishedAt: r.PublishedAt.Time, RemovedAt: r.RemovedAt.Time,
			}
			copy(v.SHA256[:], r.Sha256)
			out[i] = v
		}
		return err
	})
	return out, err
}

// PutVersion implements the port.
func (s *Store) PutVersion(ctx context.Context, tx meta.Tx, v rows.Version) error {
	p := q.PubPutVersionParams{
		RepoID: v.RepoID, NameFold: v.Fold, VersionCanon: v.Canonical, Version: v.Version, SortKey: v.SortKey, Sha256: v.SHA256[:],
		Size: v.Size, Pubspec: string(v.Pubspec), Sdk: v.SDK, Flutter: v.Flutter, PublishedAtUs: v.PublishedAt.UnixMicro(),
	}
	if t := v.Readme; t != nil {
		p.ReadmeName, p.Readme, p.ReadmeSize, p.ReadmeCut = t.Name, nonNil(t.Text), t.Size, t.Cut
	}
	if t := v.Changelog; t != nil {
		p.ChangelogName, p.Changelog, p.ChangelogSize, p.ChangelogCut = t.Name, nonNil(t.Text), t.Size, t.Cut
	}
	if t := v.License; t != nil {
		p.LicenseName, p.License, p.LicenseSize, p.LicenseCut = t.Name, nonNil(t.Text), t.Size, t.Cut
	}
	return s.run(ctx, tx, func(qs *q.Queries) error { return qs.PubPutVersion(ctx, p) })
}

// nonNil keeps an empty text an empty value, not the NULL of a file the archive does not hold.
func nonNil(b []byte) []byte {
	if b == nil {
		return []byte{}
	}
	return b
}

// StoredVersions implements the port.
func (s *Store) StoredVersions(ctx context.Context, repoID int64, fold string, limit int) ([]string, error) {
	var out []string
	err := s.run(ctx, nil, func(qs *q.Queries) (err error) {
		out, err = qs.PubStoredVersions(ctx, q.PubStoredVersionsParams{
			RepoID: repoID, NameFold: fold, MaxRows: int32(min(max(limit, 0), math.MaxInt32)), //nolint:gosec // bounded above
		})
		return err
	})
	return out, err
}

// RecordPublished implements the port: package.published of a publish, and repository.remote_package_shadowed for each pair of a virtual
// repository and its remote member whose package a first version shadows (R-REPO-048).
func (s *Store) RecordPublished(ctx context.Context, tx meta.Tx, in rows.Published) error {
	if s.o.Recorder == nil {
		return nil
	}
	details := audit.Published{
		Package: in.Name, Version: in.Version, Files: []audit.PublishedFile{audit.File(in.Path, in.SHA256, in.Size)}, Format: "pub",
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
		return audit.Actor{Kind: "system", Name: "pub"}
	}
	return audit.Actor{Kind: "user", ID: id}
}
