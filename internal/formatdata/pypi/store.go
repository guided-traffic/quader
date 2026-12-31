// Package pypi is the data port of the PyPI format (Q-ARCH-193, formats/pypi.md R-PYPI-006, R-PYPI-009, R-PYPI-010, R-PYPI-012): the
// statements on pypi_files and pypi_yanks (internal/meta/postgres/queries/pypi.sql, migrations 00246, 00247 and 00250) behind the Store interface
// that internal/formats/pypi declares, and the events package.published of an upload and package.metadata_changed of a yank. The format runs no SQL; this package holds it, and the composition root binds one value per
// replica. The values that cross it are those of internal/formats/pypi/rows, a leaf.
package pypi

import (
	"context"
	"encoding/json"
	"errors"

	"github.com/guided-traffic/quader/internal/audit"
	"github.com/guided-traffic/quader/internal/backup/tables"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formatdata/marks"
	"github.com/guided-traffic/quader/internal/formats/pypi/rows"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
	"github.com/guided-traffic/quader/internal/storedtext"
)

// The table is data (R-BAK-004): a restore brings back the rows of the stored files with their items, and with them the tombstones of
// the deleted names, so that a name stays taken across a restore (R-PYPI-010).
// A yank goes with its version row (R-PYPI-012).
func init() {
	tables.Register("pypi_files", tables.Data, tables.Options{})
	tables.Register("pypi_yanks", tables.Data, tables.Options{})
}

// Options configure [New].
type Options struct {
	// DB reads outside a transaction.
	DB meta.Runner
	// Recorder records package.published in the transaction of an upload and package.metadata_changed in that of a yank; nil records
	// none.
	Recorder audit.Recorder
	// Source describes the request of an event; Actor its principal.
	Source func(ctx context.Context) audit.Source
	Actor  func(ctx context.Context) audit.Actor
	// Blobs reads a stored file whole, verified against its digest: the core metadata a version's page reads its README from
	// (facts.go); nil reads none.
	Blobs BlobReader
	// Signatures queues the background fetch of a remote file's provenance (formats/pypi.md R-PYPI-029); nil queues none.
	Signatures SignatureFetchQueue
	// Background gives a copy out of a remote its upstream (formats/pypi.md Q-PYPI-62, remote_copy.go); nil asks none.
	Background Background
}

// SignatureFetchQueue is the queue of the background fetch of a remote's signatures; *fetch.Queue of internal/signatures/fetch
// implements it.
type SignatureFetchQueue interface {
	EnqueueAgain(ctx context.Context, tx meta.Tx, repoID int64, format, target string, subject [32]byte) error
}

// EnqueueSignatureFetchAgain implements the port: the fetch of a remote file's provenance, queued in the fill's transaction through the
// queue the composition root wired (signatures.md R-SIG-026).
func (s *Store) EnqueueSignatureFetchAgain(ctx context.Context, tx meta.Tx, repoID int64, target string, subject [32]byte) error {
	if s.o.Signatures == nil {
		return nil
	}
	return s.o.Signatures.EnqueueAgain(ctx, tx, repoID, "pypi", target, subject)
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
		out.CoreMetadata, out.Provenance = optionalDigest(r.CoreMetadataSha256), optionalDigest(r.ProvenanceSha256)
		found = true
		return nil
	})
	return out, found, err
}

// PutFile implements the port.
func (s *Store) PutFile(ctx context.Context, tx meta.Tx, f rows.File) error {
	p := fileRow(f)
	return s.run(ctx, tx, func(qs *q.Queries) error { return qs.PyPIPutFile(ctx, p) })
}

// SetCompanions implements the port.
func (s *Store) SetCompanions(ctx context.Context, tx meta.Tx, f rows.File) (named bool, err error) {
	p := q.PyPISetCompanionsParams{RepoID: f.RepoID, Project: f.Project, Filename: f.Filename, Sha256: f.SHA256[:]}
	if f.CoreMetadata != nil {
		p.CoreMetadataSha256 = f.CoreMetadata[:]
	}
	if f.Provenance != nil {
		p.ProvenanceSha256 = f.Provenance[:]
	}
	err = s.run(ctx, tx, func(qs *q.Queries) error {
		n, err := qs.PyPISetCompanions(ctx, p)
		named = n > 0
		return err
	})
	return named, err
}

// fileRow is the row of a file as the statement takes it: its Requires-Python is cleaned of what a text column refuses (Q-ARCH-1596).
func fileRow(f rows.File) q.PyPIPutFileParams {
	p := q.PyPIPutFileParams{
		RepoID: f.RepoID, Project: f.Project, Filename: f.Filename, Version: f.Version, Kind: f.Kind,
		Sha256: f.SHA256[:], Size: f.Size, RequiresPython: storedtext.Clean(f.RequiresPython),
	}
	if f.CoreMetadata != nil {
		p.CoreMetadataSha256 = f.CoreMetadata[:]
	}
	if f.Provenance != nil {
		p.ProvenanceSha256 = f.Provenance[:]
	}
	return p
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
	details := audit.Published{
		Package: in.Project, Version: in.Version, Files: []audit.PublishedFile{audit.File(in.Path, in.SHA256, in.Size)},
		// The project is the unit its files' events name, so that the audit log shows a release's files as one row (R-OPS-056).
		Format: "pypi", Unit: in.Project, CopiedFrom: in.CopiedFrom,
	}
	details.Guards(in.Claim, in.ShadowUndetermined)
	raw, err := details.Data()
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

// ProjectFiles implements the port.
func (s *Store) ProjectFiles(ctx context.Context, tx meta.Tx, repoID int64, project string) ([]rows.File, error) {
	var out []rows.File
	err := s.run(ctx, tx, func(qs *q.Queries) error {
		rs, err := qs.PyPIProjectFiles(ctx, q.PyPIProjectFilesParams{RepoID: repoID, Project: project})
		if err != nil {
			return err
		}
		out = make([]rows.File, len(rs))
		for i, r := range rs {
			out[i] = rows.File{
				RepoID: repoID, Project: project, Filename: r.Filename, Version: r.Version, Kind: r.Kind, SHA256: digest(r.Sha256),
				Size: r.Size, RequiresPython: r.RequiresPython, State: rows.StateLive, UploadedAt: r.UploadedAt.Time.UTC(),
			}
			out[i].CoreMetadata, out[i].Provenance = optionalDigest(r.CoreMetadataSha256), optionalDigest(r.ProvenanceSha256)
		}
		return nil
	})
	return out, err
}

// HeldItems implements the port.
func (s *Store) HeldItems(ctx context.Context, repoID int64, paths []string) (map[string]bool, error) {
	out := map[string]bool{}
	if len(paths) == 0 {
		return out, nil
	}
	err := s.run(ctx, nil, func(qs *q.Queries) error {
		ps, err := qs.PyPIHeldItems(ctx, q.PyPIHeldItemsParams{RepoID: repoID, Paths: paths})
		for _, p := range ps {
			out[p] = true
		}
		return err
	})
	return out, err
}

// LiveFilesOfRepo implements the port.
func (s *Store) LiveFilesOfRepo(ctx context.Context, repoID int64) ([]rows.LiveFile, error) {
	var out []rows.LiveFile
	err := s.run(ctx, nil, func(qs *q.Queries) error {
		rs, err := qs.PyPILiveFilesOfRepo(ctx, repoID)
		if err != nil {
			return err
		}
		out = make([]rows.LiveFile, len(rs))
		for i, r := range rs {
			out[i] = rows.LiveFile{Project: r.Project, Filename: r.Filename}
		}
		return nil
	})
	return out, err
}

// Yanks implements the port.
func (s *Store) Yanks(ctx context.Context, versionIDs []int64) (map[int64]string, error) {
	out := map[int64]string{}
	if len(versionIDs) == 0 {
		return out, nil
	}
	err := s.run(ctx, nil, func(qs *q.Queries) error {
		rs, err := qs.PyPIYanks(ctx, versionIDs)
		for _, r := range rs {
			out[r.VersionID] = r.Reason
		}
		return err
	})
	return out, err
}

// SetYank implements the port: the row of the version's yank and package.metadata_changed with the change yank (with the reason where
// there is one) or unyank, in tx, which holds the package's lock.
func (s *Store) SetYank(ctx context.Context, tx meta.Tx, c rows.YankChange) (bool, error) {
	qs, err := txQueries(tx)
	if err != nil {
		return false, err
	}
	held, err := qs.PyPIYank(ctx, c.VersionID)
	if err != nil {
		return false, err
	}
	details := map[string]any{"package": c.Project, "version": c.Version, "change": audit.ChangeUnyank}
	switch {
	case c.Yanked && len(held) == 1 && held[0] == c.Reason, !c.Yanked && len(held) == 0:
		return false, nil
	case c.Yanked:
		details["change"] = audit.ChangeYank
		if c.Reason != "" {
			details["reason"] = c.Reason
		}
		err = qs.PyPIPutYank(ctx, q.PyPIPutYankParams{VersionID: c.VersionID, Reason: c.Reason})
	default:
		_, err = qs.PyPIDeleteYank(ctx, c.VersionID)
	}
	if err != nil || s.o.Recorder == nil {
		return true, err
	}
	raw, err := json.Marshal(details)
	if err != nil {
		return false, err
	}
	ev := s.event(ctx, audit.EventPackageMetadataChanged, c.RepoKey, c.Project, c.Actor, raw)
	e, mark := yankEntry(c)
	ev.Journal, err = marks.EncodeVersion(ctx, qs, e, mark)
	if err != nil {
		return false, err
	}
	return true, s.o.Recorder.RecordTx(ctx, tx, ev)
}

// SetRemoteYanks implements the port: the rows of the upstream's yanks, a reason that did not change left as it is, and no event.
func (s *Store) SetRemoteYanks(ctx context.Context, tx meta.Tx, yanked map[int64]string, unyanked []int64) (bool, error) {
	qs, err := txQueries(tx)
	if err != nil {
		return false, err
	}
	var n int64
	if len(yanked) > 0 {
		ids, reasons := make([]int64, 0, len(yanked)), make([]string, 0, len(yanked))
		for id, r := range yanked {
			ids, reasons = append(ids, id), append(reasons, r)
		}
		if n, err = qs.PyPIPutRemoteYanks(ctx, q.PyPIPutRemoteYanksParams{VersionIds: ids, Reasons: reasons}); err != nil {
			return false, err
		}
	}
	if len(unyanked) > 0 {
		m, err := qs.PyPIDeleteYanks(ctx, unyanked)
		if err != nil {
			return false, err
		}
		n += m
	}
	return n > 0, nil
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

// optionalDigest is a nullable digest column: nil for NULL.
func optionalDigest(b []byte) *[32]byte {
	if len(b) != 32 {
		return nil
	}
	d := digest(b)
	return &d
}
