// Package pypi is the data port of the PyPI format (Q-ARCH-193, formats/pypi.md R-PYPI-009, R-PYPI-010): the statements on pypi_files
// (internal/meta/postgres/queries/pypi.sql, migration 00246) behind the Store interface that internal/formats/pypi declares, and the
// event package.published of an upload. The format runs no SQL; this package holds it, and the composition root binds one value per
// replica. The values that cross it are those of internal/formats/pypi/rows, a leaf.
package pypi

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"errors"

	"github.com/guided-traffic/quader/internal/audit"
	"github.com/guided-traffic/quader/internal/backup/tables"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats/pypi/rows"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
)

// The table is data (R-BAK-004): a restore brings back the rows of the stored files with their items, and with them the tombstones of
// the deleted names, so that a name stays taken across a restore (R-PYPI-010).
func init() {
	tables.Register("pypi_files", tables.Data, tables.Options{})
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
		return nil, errs.E(errs.Internal, errs.CodeInternal, "pypi: the data port needs a database")
	}
	return &Store{o: o}, nil
}

var errForeignTx = errors.New("pypi: the transaction is not one of internal/meta/postgres")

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

// File implements the port.
func (s *Store) File(ctx context.Context, tx meta.Tx, repoID int64, project, filename string) (rows.File, bool, error) {
	var out rows.File
	var found bool
	err := s.run(ctx, tx, func(qs *q.Queries) error {
		out, found = rows.File{}, false
		rs, err := qs.PyPIFile(ctx, q.PyPIFileParams{RepoID: repoID, Project: project, Filename: filename})
		if err != nil || len(rs) == 0 {
			return err
		}
		r := rs[0]
		out = rows.File{
			RepoID: repoID, Project: project, Filename: filename, Version: r.Version, Kind: r.Kind,
			SHA256: digest(r.Sha256), Size: r.Size, RequiresPython: r.RequiresPython, State: r.State,
		}
		if len(r.CoreMetadataSha256) == 32 {
			d := digest(r.CoreMetadataSha256)
			out.CoreMetadata = &d
		}
		found = true
		return nil
	})
	return out, found, err
}

// PutFile implements the port.
func (s *Store) PutFile(ctx context.Context, tx meta.Tx, f rows.File) error {
	p := q.PyPIPutFileParams{
		RepoID: f.RepoID, Project: f.Project, Filename: f.Filename, Version: f.Version, Kind: f.Kind,
		Sha256: f.SHA256[:], Size: f.Size, RequiresPython: f.RequiresPython,
	}
	if f.CoreMetadata != nil {
		p.CoreMetadataSha256 = f.CoreMetadata[:]
	}
	return s.run(ctx, tx, func(qs *q.Queries) error { return qs.PyPIPutFile(ctx, p) })
}

// RemoveFile implements the port.
func (s *Store) RemoveFile(ctx context.Context, tx meta.Tx, repoID int64, project, filename, state string) (string, bool, error) {
	if state != rows.StateTrashed && state != rows.StateDeleted {
		return "", false, errs.E(errs.Internal, errs.CodeInternal, "pypi: a file is removed to the trash or to its tombstone")
	}
	var vs []string
	err := s.run(ctx, tx, func(qs *q.Queries) (err error) {
		vs, err = qs.PyPIRemoveFile(ctx, q.PyPIRemoveFileParams{State: state, RepoID: repoID, Project: project, Filename: filename})
		return err
	})
	if err != nil || len(vs) == 0 {
		return "", false, err
	}
	return vs[0], true, nil
}

// RestoreFile implements the port.
func (s *Store) RestoreFile(ctx context.Context, tx meta.Tx, repoID int64, project, filename string) (string, bool, error) {
	var vs []string
	err := s.run(ctx, tx, func(qs *q.Queries) (err error) {
		vs, err = qs.PyPIRestoreFile(ctx, q.PyPIRestoreFileParams{RepoID: repoID, Project: project, Filename: filename})
		return err
	})
	if err != nil || len(vs) == 0 {
		return "", false, err
	}
	return vs[0], true, nil
}

// LiveFiles implements the port.
func (s *Store) LiveFiles(ctx context.Context, tx meta.Tx, repoID int64, project, version string) (int, error) {
	var n int64
	err := s.run(ctx, tx, func(qs *q.Queries) (err error) {
		n, err = qs.PyPILiveFiles(ctx, q.PyPILiveFilesParams{RepoID: repoID, Project: project, Version: version})
		return err
	})
	return int(n), err
}

// StoredVersions implements the port.
func (s *Store) StoredVersions(ctx context.Context, repoID int64, project string, limit int) ([]string, error) {
	var out []string
	err := s.run(ctx, nil, func(qs *q.Queries) (err error) {
		out, err = qs.PyPIStoredVersions(ctx, q.PyPIStoredVersionsParams{RepoID: repoID, Project: project, MaxRows: int64(max(limit, 0))})
		return err
	})
	return out, err
}

// RecordPublished writes package.published of an uploaded file, with the guards of a first version (audit.PublishGuards: the auto
// claim's outcome, an undetermined shadowing check), and repository.remote_package_shadowed when the version shadows a remote member's
// project on the strength of manage (R-REPO-048), in the transaction of the upload.
func (s *Store) RecordPublished(ctx context.Context, tx meta.Tx, in rows.Published) error {
	if s.o.Recorder == nil {
		return nil
	}
	details := map[string]any{
		"package": in.Project, "version": in.Version,
		"files": []map[string]any{{"path": in.Path, "sha256": hex.EncodeToString(in.SHA256[:]), "size": in.Size}},
		// The project is the unit its files' events name, so that the audit log shows a release's files as one row (R-OPS-056).
		"format": "pypi", "unit": in.Project,
	}
	audit.PublishGuards(details, in.Claim, in.ShadowUndetermined)
	raw, err := json.Marshal(details)
	if err != nil {
		return err
	}
	if err := s.o.Recorder.RecordTx(ctx, tx, s.event(ctx, audit.EventPackagePublished, in.RepoKey, in.Project, in.Actor, raw)); err != nil {
		return err
	}
	if len(in.Shadowed) == 0 {
		return nil
	}
	exposure := make([]map[string]string, len(in.Shadowed))
	for i, p := range in.Shadowed {
		exposure[i] = map[string]string{"virtual": p.Virtual, "remote": p.Remote}
	}
	raw, err = json.Marshal(map[string]any{"package": in.Project, "exposure": exposure})
	if err != nil {
		return err
	}
	return s.o.Recorder.RecordTx(ctx, tx, s.event(ctx, audit.EventRepositoryRemotePackageShadowed, in.RepoKey, in.Project, in.Actor, raw))
}

func (s *Store) event(ctx context.Context, typ, repoKey, project, actorID string, details []byte) audit.Event {
	ev := audit.Event{
		Type: typ, Outcome: audit.Success,
		Subject:    audit.Subject{Kind: "package", Name: repoKey + "/" + project},
		Repository: repoKey, Path: project, Details: details,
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
		return audit.Actor{Kind: "system", Name: "pypi"}
	}
	return audit.Actor{Kind: "user", ID: id}
}

func digest(b []byte) [32]byte {
	var d [32]byte
	copy(d[:], b)
	return d
}
