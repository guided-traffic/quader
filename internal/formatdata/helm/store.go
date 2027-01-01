// Package helm is the data port of the Helm format (Q-ARCH-193, formats/helm.md R-HELM-005, R-HELM-006, R-HELM-010): the statements on
// helm_versions and helm_index_revisions (internal/meta/postgres/queries/helm.sql, migration 00249) behind the Store interface that
// internal/formats/helm declares, and the event package.published of an upload. The format runs no SQL; this package holds it, and the
// composition root binds one value per replica. The values that cross it are those of internal/formats/helm/rows, a leaf.
package helm

import (
	"context"
	"encoding/json"
	"errors"
	"io"

	"github.com/guided-traffic/quader/internal/audit"
	"github.com/guided-traffic/quader/internal/backup/tables"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats/chartarchive"
	"github.com/guided-traffic/quader/internal/formats/helm/rows"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
)

// Both tables are data (R-BAK-004): a restore brings back the versions' rows with their items, and with them the tombstones of the
// deleted versions, so that a version stays taken across a restore (R-HELM-010). Clients and the rendition cache hold an index by the
// repository's revision (R-HELM-006): a restore raises it by 2^32, so that no revision repeats with other versions (R-BAK-022).
//
// A table registered twice panics at start-up, so the registration lives here and nowhere else. This package is linked by the
// composition root and by cmd/quader/registry.go, which `quader migrate` needs to check the migrated schema against the registry.
func init() {
	tables.Register("helm_versions", tables.Data, tables.Options{})
	tables.Register("helm_index_revisions", tables.Data, tables.Options{})
	meta.RegisterRevisionColumn("helm_index_revisions", "revision")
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
	// Blobs opens the provenance file a copy brings (StoredProvenance, formats/helm.md Q-HELM-900); nil opens none, and the copy fails.
	Blobs BlobOpener
	// Jobs queues the fill of a remote's index that the shadowing check asks for (remote_names.go); nil queues none.
	Jobs Jobs
}

// BlobOpener opens a stored blob by its SHA-256 and size, verified as it is read.
type BlobOpener interface {
	Open(ctx context.Context, sha256 [32]byte, size int64) (io.ReadCloser, error)
}

// StoredProvenance implements the port: the whole file from the blob store, verified as it is read.
func (s *Store) StoredProvenance(ctx context.Context, sha256 [32]byte, size int64) ([]byte, error) {
	if s.o.Blobs == nil {
		return nil, errs.E(errs.Internal, errs.CodeInternal, "helm: the data port reads no blob")
	}
	rc, err := s.o.Blobs.Open(ctx, sha256, size)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rc.Close() }()
	return io.ReadAll(io.LimitReader(rc, chartarchive.MaxProvenanceBytes+1))
}

// Store implements the data port of the format.
type Store struct{ o Options }

// New creates the store.
func New(o Options) (*Store, error) {
	if o.DB == nil {
		return nil, errs.E(errs.Internal, errs.CodeInternal, "helm: the data port needs a database")
	}
	return &Store{o: o}, nil
}

var errForeignTx = errors.New("helm: the transaction is not one of internal/meta/postgres")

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
func (s *Store) Version(ctx context.Context, tx meta.Tx, repoID int64, name, version string) (rows.Version, bool, error) {
	var out rows.Version
	var found bool
	err := s.run(ctx, tx, func(qs *q.Queries) error {
		out, found = rows.Version{}, false
		rs, err := qs.HelmVersion(ctx, q.HelmVersionParams{RepoID: repoID, Name: name, Version: version})
		if err != nil || len(rs) == 0 {
			return err
		}
		r := rs[0]
		out = rows.Version{
			RepoID: repoID, Name: name, Version: version, Display: r.DisplayVersion, SHA256: digest(r.Sha256), Size: r.Size,
			State: r.State, UploadedAt: r.UploadedAt.Time,
		}
		found = true
		return nil
	})
	return out, found, err
}

// Confused implements the port.
func (s *Store) Confused(ctx context.Context, tx meta.Tx, repoID int64, name, folded string) (string, bool, error) {
	var held []string
	err := s.run(ctx, tx, func(qs *q.Queries) (err error) {
		held, err = qs.HelmConfused(ctx, q.HelmConfusedParams{RepoID: repoID, NameFolded: folded, Name: name})
		return err
	})
	if err != nil || len(held) == 0 {
		return "", false, err
	}
	return held[0], true, nil
}

// PutVersion implements the port.
func (s *Store) PutVersion(ctx context.Context, tx meta.Tx, v rows.Version) error {
	p := q.HelmPutVersionParams{
		RepoID: v.RepoID, Name: v.Name, NameFolded: v.Folded, Version: v.Version, DisplayVersion: v.Display,
		Sha256: v.SHA256[:], Size: v.Size, Chart: v.Chart, ChartFiles: v.Files,
	}
	return s.run(ctx, tx, func(qs *q.Queries) error { return qs.HelmPutVersion(ctx, p) })
}

// ArchiveRead implements the port.
func (s *Store) ArchiveRead(ctx context.Context, tx meta.Tx, repoID int64, name, version string) (rows.ArchiveRead, bool, error) {
	var out rows.ArchiveRead
	var found bool
	err := s.run(ctx, tx, func(qs *q.Queries) error {
		out, found = rows.ArchiveRead{}, false
		rs, err := qs.HelmArchiveRead(ctx, q.HelmArchiveReadParams{RepoID: repoID, Name: name, Version: version})
		if len(rs) > 0 {
			out, found = rows.ArchiveRead{Done: rs[0].Done, Unreadable: rs[0].Unreadable}, true
		}
		return err
	})
	return out, found, err
}

// CopyVersion implements the port.
func (s *Store) CopyVersion(ctx context.Context, tx meta.Tx, fromRepoID, toRepoID int64, name, version string) (bool, error) {
	var n int64
	err := s.run(ctx, tx, func(qs *q.Queries) (err error) {
		n, err = qs.HelmCopyVersion(ctx, q.HelmCopyVersionParams{ToRepoID: toRepoID, FromRepoID: fromRepoID, Name: name, Version: version})
		return err
	})
	return n > 0, err
}

// RemoveVersion implements the port.
func (s *Store) RemoveVersion(ctx context.Context, tx meta.Tx, repoID int64, name, version, state string) (bool, error) {
	if state != rows.StateTrashed && state != rows.StateDeleted {
		return false, errs.E(errs.Internal, errs.CodeInternal, "helm: a version is removed to the trash or to its tombstone")
	}
	var n int64
	err := s.run(ctx, tx, func(qs *q.Queries) (err error) {
		n, err = qs.HelmRemoveVersion(ctx, q.HelmRemoveVersionParams{State: state, RepoID: repoID, Name: name, Version: version})
		return err
	})
	return n > 0, err
}

// RestoreVersion implements the port.
func (s *Store) RestoreVersion(ctx context.Context, tx meta.Tx, repoID int64, name, version string) (bool, error) {
	var n int64
	err := s.run(ctx, tx, func(qs *q.Queries) (err error) {
		n, err = qs.HelmRestoreVersion(ctx, q.HelmRestoreVersionParams{RepoID: repoID, Name: name, Version: version})
		return err
	})
	return n > 0, err
}

// RaiseRevision implements the port.
func (s *Store) RaiseRevision(ctx context.Context, tx meta.Tx, repoID int64) (rows.Revision, error) {
	var out rows.Revision
	err := s.run(ctx, tx, func(qs *q.Queries) error {
		r, err := qs.HelmRaiseRevision(ctx, repoID)
		out = rows.Revision{Revision: r.Revision, ChangedAt: r.ChangedAt.Time}
		return err
	})
	return out, err
}

// Revision implements the port.
func (s *Store) Revision(ctx context.Context, repoID int64) (rows.Revision, error) {
	var out rows.Revision
	err := s.run(ctx, nil, func(qs *q.Queries) error {
		rs, err := qs.HelmRevision(ctx, repoID)
		if err != nil || len(rs) == 0 {
			out = rows.Revision{}
			return err
		}
		out = rows.Revision{Revision: rs[0].Revision, ChangedAt: rs[0].ChangedAt.Time}
		return nil
	})
	return out, err
}

// IndexRows implements the port: HelmIndexRows read as its rows arrive, in a transaction of its own, so that an index of tens of
// thousands of versions is never held as rows (R-HELM-006).
func (s *Store) IndexRows(ctx context.Context, repoID int64, begin func(rows.Revision) error, row func(*rows.IndexRow) error) error {
	return s.o.DB.InTx(ctx, func(tx meta.Tx) error {
		ptx, ok := postgres.Unwrap(tx)
		if !ok {
			return errForeignTx
		}
		rs, err := ptx.Query(ctx, q.HelmIndexRowsSQL, repoID)
		if err != nil {
			return err
		}
		defer rs.Close()
		begun := false
		var r q.HelmIndexRowsRow
		var out rows.IndexRow
		for rs.Next() {
			if err := rs.Scan(&r.Revision, &r.ChangedAt, &r.Name, &r.DisplayVersion, &r.Sha256, &r.Chart, &r.UploadedAt); err != nil {
				return err
			}
			if !begun {
				begun = true
				if err := begin(rows.Revision{Revision: r.Revision, ChangedAt: r.ChangedAt.Time}); err != nil {
					return err
				}
			}
			if !r.Name.Valid {
				continue // a revision without a live version
			}
			out = rows.IndexRow{
				Name: r.Name.String, Display: r.DisplayVersion.String, SHA256: digest(r.Sha256), Chart: r.Chart,
				UploadedAt: r.UploadedAt.Time,
			}
			if err := row(&out); err != nil {
				return err
			}
		}
		if err := rs.Err(); err != nil {
			return err
		}
		if !begun {
			return begin(rows.Revision{})
		}
		return nil
	})
}

// StoredFile implements the port.
func (s *Store) StoredFile(ctx context.Context, tx meta.Tx, repoID int64, path string) (int64, bool, error) {
	var ids []int64
	err := s.run(ctx, tx, func(qs *q.Queries) (err error) {
		ids, err = qs.HelmStoredFile(ctx, q.HelmStoredFileParams{RepoID: repoID, Path: path})
		return err
	})
	if err != nil || len(ids) == 0 {
		return 0, false, err
	}
	return ids[0], true, nil
}

// StoredVersions implements the port.
func (s *Store) StoredVersions(ctx context.Context, repoID int64, name string, limit int) ([]string, error) {
	var out []string
	err := s.run(ctx, nil, func(qs *q.Queries) (err error) {
		out, err = qs.HelmStoredVersions(ctx, q.HelmStoredVersionsParams{RepoID: repoID, Name: name, MaxRows: int64(max(limit, 0))})
		return err
	})
	return out, err
}

// RecordPublished writes package.published of an uploaded chart version, with the guards of a first version (audit.PublishGuards: the
// auto claim's outcome, an undetermined shadowing check), and repository.remote_package_shadowed when the version shadows a remote
// member's chart on the strength of manage (R-REPO-048), in the transaction of the upload.
func (s *Store) RecordPublished(ctx context.Context, tx meta.Tx, in rows.Published) error {
	if s.o.Recorder == nil {
		return nil
	}
	details := audit.Published{
		Package: in.Name, Version: in.Version, Files: []audit.PublishedFile{audit.File(in.Path, in.SHA256, in.Size)},
		// The chart is the unit its files' events name, so that the audit log shows an archive and its provenance file as one row
		// (R-OPS-056).
		Format: "helm", Unit: in.Name, CopiedFrom: in.CopiedFrom,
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
		return audit.Actor{Kind: "system", Name: "helm"}
	}
	return audit.Actor{Kind: "user", ID: id}
}

func digest(b []byte) [32]byte {
	var d [32]byte
	copy(d[:], b)
	return d
}
