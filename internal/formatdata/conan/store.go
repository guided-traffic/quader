// Package conan is the data port of the Conan format (Q-ARCH-193, formats/conan.md R-CONAN-005, R-CONAN-011 to R-CONAN-015): the
// statements on conan_revisions and conan_files (internal/meta/postgres/queries/conan.sql) behind the Store interface that
// internal/formats/conan declares, and the event package.published of a completed revision. The format runs no SQL; this package holds it,
// and the composition root binds one value per replica. The values that cross it are those of internal/formats/conan/rows, a leaf.
package conan

import (
	"context"
	"encoding/json"
	"errors"
	"math"
	"time"

	"github.com/guided-traffic/quader/internal/audit"
	"github.com/guided-traffic/quader/internal/backup/tables"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats/conan/manifest"
	"github.com/guided-traffic/quader/internal/formats/conan/rows"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
)

// The tables are data (R-BAK-004): a restore brings back the revisions with their times, which a lockfile names, and their files with
// their items.
//
// A table registered twice panics at start-up, so the registration lives here and nowhere else. This package is linked by the
// composition root and by cmd/quader/registry.go, which `quader migrate` needs to check the migrated schema against the registry.
func init() {
	tables.Register("conan_revisions", tables.Data, tables.Options{})
	tables.Register("conan_files", tables.Data, tables.Options{})
}

// Options configure [New].
type Options struct {
	// DB reads outside a transaction.
	DB meta.Runner
	// Recorder records package.published in the transaction that completes a revision; nil records none.
	Recorder audit.Recorder
	// Source describes the request of an event; Actor its principal.
	Source func(ctx context.Context) audit.Source
	Actor  func(ctx context.Context) audit.Actor
	// Blobs reads what a remote stores: its upstream's documents and the manifests its files are held to; nil finds none.
	Blobs BlobReader
}

// Store implements the data port of the format.
type Store struct{ o Options }

// New creates the store.
func New(o Options) (*Store, error) {
	if o.DB == nil {
		return nil, errs.E(errs.Internal, errs.CodeInternal, "conan: the data port needs a database")
	}
	return &Store{o: o}, nil
}

var errForeignTx = errors.New("conan: the transaction is not one of internal/meta/postgres")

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

const stateComplete = "complete"

// Revision implements the port.
func (s *Store) Revision(ctx context.Context, tx meta.Tx, k rows.Key) (rows.Revision, bool, error) {
	var out rows.Revision
	var found bool
	err := s.run(ctx, tx, func(qs *q.Queries) (err error) {
		out, found, err = revision(ctx, qs, k)
		return err
	})
	return out, found, err
}

func revision(ctx context.Context, qs *q.Queries, k rows.Key) (rows.Revision, bool, error) {
	rs, err := qs.ConanRevision(ctx, q.ConanRevisionParams{
		Manifest: manifest.FileName, RepoID: k.RepoID, Name: k.Name, Version: k.Version, Rrev: k.RRev, PackageID: k.PackageID, Prev: k.PRev,
	})
	if err != nil || len(rs) == 0 {
		return rows.Revision{}, false, err
	}
	r := rs[0]
	out := rows.Revision{ID: r.ID, Complete: r.State == stateComplete, Held: r.Held, LastFileAt: r.LastFileAt.Time.UTC()}
	if r.RevisedAt.Valid {
		out.RevisedAt = r.RevisedAt.Time.UTC()
	}
	return out, true, nil
}

// TakeRevision implements the port: the row written or its arrival noted, which locks it, then read again under the lock.
func (s *Store) TakeRevision(ctx context.Context, tx meta.Tx, k rows.Key) (rows.Revision, error) {
	return s.TakeFetched(ctx, tx, k, false)
}

// TakeFetched implements the port.
func (s *Store) TakeFetched(ctx context.Context, tx meta.Tx, k rows.Key, unlisted bool) (rows.Revision, error) {
	qs, err := txQueries(tx)
	if err != nil {
		return rows.Revision{}, err
	}
	if err := qs.ConanTakeRevision(ctx, q.ConanTakeRevisionParams{
		RepoID: k.RepoID, Name: k.Name, Version: k.Version, Rrev: k.RRev, PackageID: k.PackageID, Prev: k.PRev, Unlisted: unlisted,
	}); err != nil {
		return rows.Revision{}, err
	}
	r, found, err := revision(ctx, qs, k)
	if err == nil && !found {
		err = errs.E(errs.Internal, errs.CodeInternal, "conan: a revision taken has no row")
	}
	return r, err
}

// PutFile implements the port.
func (s *Store) PutFile(ctx context.Context, tx meta.Tx, revisionID, itemID int64, path string) error {
	return s.run(ctx, tx, func(qs *q.Queries) error {
		return qs.ConanPutFile(ctx, q.ConanPutFileParams{ItemID: itemID, RevisionID: revisionID, Path: path})
	})
}

// Files implements the port.
func (s *Store) Files(ctx context.Context, tx meta.Tx, revisionID int64) ([]rows.File, error) {
	var out []rows.File
	err := s.run(ctx, tx, func(qs *q.Queries) error {
		rs, err := qs.ConanFiles(ctx, revisionID)
		out = make([]rows.File, 0, len(rs))
		for _, r := range rs {
			f := rows.File{ItemID: r.ItemID, Path: r.Path, Stored: r.Stored, Size: r.Size}
			if copy(f.SHA256[:], r.BlobSha256) != len(f.SHA256) {
				return errs.E(errs.Internal, errs.CodeInternal, "conan: a stored file has no SHA-256")
			}
			out = append(out, f)
		}
		return err
	})
	return out, err
}

// Complete implements the port.
func (s *Store) Complete(ctx context.Context, tx meta.Tx, revisionID int64, at time.Time, conaninfo, recipe []byte) error {
	return s.run(ctx, tx, func(qs *q.Queries) error {
		return qs.ConanCompleteRevision(ctx, q.ConanCompleteRevisionParams{
			ID: revisionID, RevisedUs: at.UnixMicro(), Conaninfo: conaninfo, Recipe: recipe,
		})
	})
}

// Pending implements the port.
func (s *Store) Pending(ctx context.Context, itemID int64) (bool, error) {
	var pending bool
	err := s.run(ctx, nil, func(qs *q.Queries) error {
		rs, err := qs.ConanItemPending(ctx, q.ConanItemPendingParams{Manifest: manifest.FileName, ItemID: itemID})
		pending = len(rs) > 0 && rs[0]
		return err
	})
	return pending, err
}

// StoredVersions implements the port.
func (s *Store) StoredVersions(ctx context.Context, repoID int64, name string, limit int) ([]string, error) {
	var out []string
	err := s.run(ctx, nil, func(qs *q.Queries) (err error) {
		out, err = qs.ConanStoredVersions(ctx, q.ConanStoredVersionsParams{
			Manifest: manifest.FileName, RepoID: repoID, Name: name, MaxRows: atMost(limit),
		})
		return err
	})
	return out, err
}

// Revisions implements the port.
func (s *Store) Revisions(ctx context.Context, tx meta.Tx, k rows.Key, limit int) ([]rows.Dated, error) {
	var out []rows.Dated
	err := s.run(ctx, tx, func(qs *q.Queries) error {
		out = nil
		if k.IsRecipe() {
			rs, err := qs.ConanRecipeRevisions(ctx, q.ConanRecipeRevisionsParams{
				Manifest: manifest.FileName, RepoID: k.RepoID, Name: k.Name, Version: k.Version, MaxRows: atMost(limit),
			})
			for _, r := range rs {
				out = append(out, rows.Dated{Revision: r.Revision, RevisedAt: r.RevisedAt.Time.UTC(), GoneAt: goneAt(r.UpstreamGoneAt.Valid, r.UpstreamGoneAt.Time)})
			}
			return err
		}
		rs, err := qs.ConanPackageRevisions(ctx, q.ConanPackageRevisionsParams{
			Manifest: manifest.FileName, RepoID: k.RepoID, Name: k.Name, Version: k.Version, Rrev: k.RRev, PackageID: k.PackageID,
			MaxRows: atMost(limit),
		})
		for _, r := range rs {
			out = append(out, rows.Dated{Revision: r.Revision, RevisedAt: r.RevisedAt.Time.UTC(), GoneAt: goneAt(r.UpstreamGoneAt.Valid, r.UpstreamGoneAt.Time)})
		}
		return err
	})
	return out, err
}

// goneAt is the time of a revision's mark of R-REPO-079, zero for none. It takes the nullable column's two fields, not its
// type, so that this package does not import the driver (R-ARCH-002).
func goneAt(valid bool, at time.Time) time.Time {
	if !valid {
		return time.Time{}
	}
	return at.UTC()
}

// Binaries implements the port.
func (s *Store) Binaries(ctx context.Context, k rows.Key, maxBytes int64) ([]rows.Binary, error) {
	var out []rows.Binary
	err := s.run(ctx, nil, func(qs *q.Queries) error {
		rs, err := qs.ConanBinaries(ctx, q.ConanBinariesParams{
			Manifest: manifest.FileName, RepoID: k.RepoID, Name: k.Name, Version: k.Version, Rrev: k.RRev, MaxBytes: maxBytes,
		})
		out = make([]rows.Binary, 0, len(rs))
		for _, r := range rs {
			out = append(out, rows.Binary{PackageID: r.PackageID, Conaninfo: r.Conaninfo})
		}
		return err
	})
	return out, err
}

// References implements the port.
func (s *Store) References(ctx context.Context, repoID int64, after rows.Reference, to string, limit int) ([]rows.Reference, error) {
	var out []rows.Reference
	err := s.run(ctx, nil, func(qs *q.Queries) error {
		rs, err := qs.ConanReferences(ctx, q.ConanReferencesParams{
			Manifest: manifest.FileName, RepoID: repoID, AfterName: after.Name, AfterVersion: after.Version, ToName: to,
			MaxRows: atMost(limit),
		})
		out = make([]rows.Reference, 0, len(rs))
		for _, r := range rs {
			out = append(out, rows.Reference{Name: r.Name, Version: r.Version})
		}
		return err
	})
	return out, err
}

// atMost is a limit as a statement takes it.
func atMost(limit int) int32 {
	return int32(min(max(limit, 0), math.MaxInt32)) //nolint:gosec // bounded here
}

// maxPublishedFiles is the most files package.published names of one revision (audit.Published): its files are a handful, the metadata
// files a client may add have no bound.
const maxPublishedFiles = 1000

// RecordPublished implements the port: package.published of a completed revision, whose files' paths name the revision, and
// repository.remote_package_shadowed for each pair of a virtual repository and its remote member whose package a first version shadows
// (R-REPO-048).
func (s *Store) RecordPublished(ctx context.Context, tx meta.Tx, in rows.Published) error {
	if s.o.Recorder == nil {
		return nil
	}
	name := in.Key.Name
	details := audit.Published{Package: name, Version: in.Key.Version, Format: "conan", Unit: name, CopiedFrom: in.CopiedFrom}
	for _, f := range in.Files[:min(len(in.Files), maxPublishedFiles)] {
		details.Files = append(details.Files, audit.File(f.Stored, f.SHA256, f.Size))
	}
	details.Guards(in.Claim, in.ShadowUndetermined)
	raw, err := details.Data()
	if err != nil {
		return err
	}
	if err := s.o.Recorder.RecordTx(ctx, tx, s.event(ctx, audit.EventPackagePublished, in.RepoKey, name, in.Actor, raw)); err != nil {
		return err
	}
	if len(in.Shadowed) == 0 {
		return nil
	}
	exposure := make([]map[string]string, len(in.Shadowed))
	for i, p := range in.Shadowed {
		exposure[i] = map[string]string{"virtual": p.Virtual, "remote": p.Remote}
	}
	if raw, err = json.Marshal(map[string]any{"package": name, "exposure": exposure}); err != nil {
		return err
	}
	return s.o.Recorder.RecordTx(ctx, tx, s.event(ctx, audit.EventRepositoryRemotePackageShadowed, in.RepoKey, name, in.Actor, raw))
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
		return audit.Actor{Kind: "system", Name: "conan"}
	}
	return audit.Actor{Kind: "user", ID: id}
}
