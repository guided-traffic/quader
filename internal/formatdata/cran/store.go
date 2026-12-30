// Package cran is the data port of the CRAN format (Q-ARCH-193, formats/cran.md R-CRAN-003, R-CRAN-008, R-CRAN-010 to R-CRAN-012): the
// statements on cran_files, cran_names and cran_directories (internal/meta/postgres/queries/cran.sql, migration 00327) behind the Store
// interface that internal/formats/cran declares: the rows an upload writes, the files and the revision an index is rendered from
// (R-CRAN-008, R-CRAN-009), and the event package.published of an upload. The format runs no SQL; this package holds
// it, and the composition root binds one value per replica. The values that cross it are those of internal/formats/cran/rows, a leaf.
package cran

import (
	"context"
	"encoding/json"
	"errors"
	"strings"

	"github.com/guided-traffic/quader/internal/audit"
	"github.com/guided-traffic/quader/internal/backup/tables"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats/cran/rows"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
)

// The tables are data (R-BAK-004): a restore brings back the package files' rows with their items, the spellings of the names, and the
// revisions of the contrib directories, which a restore raises as every revision column.
//
// A table registered twice panics at start-up, so the registration lives here and nowhere else. This package is linked by the
// composition root and by cmd/quader/registry.go, which `quader migrate` needs to check the migrated schema against the registry.
func init() {
	tables.Register("cran_files", tables.Data, tables.Options{})
	tables.Register("cran_names", tables.Data, tables.Options{})
	tables.Register("cran_directories", tables.Data, tables.Options{})
	meta.RegisterRevisionColumn("cran_directories", "revision")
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
	// Blobs reads the package lists a remote stores for the shadowing check (remote_index.go); nil reads none.
	Blobs BlobReader
	// Jobs queues the fill of a remote's source index that the shadowing check asks for (remote_index.go); nil queues none.
	Jobs Jobs
}

// Store implements the data port of the format.
type Store struct{ o Options }

// New creates the store.
func New(o Options) (*Store, error) {
	if o.DB == nil {
		return nil, errs.E(errs.Internal, errs.CodeInternal, "cran: the data port needs a database")
	}
	return &Store{o: o}, nil
}

var errForeignTx = errors.New("cran: the transaction is not one of internal/meta/postgres")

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

func fileOf(r q.CranFile) rows.File {
	f := rows.File{
		ItemID: r.ItemID, RepoID: r.RepoID, Dir: r.Dir, File: r.File, Name: r.Name, Version: r.Version, Canon: r.VersionCanon,
		Size: r.Size, Built: r.Built, Description: r.Description, StoredAt: r.StoredAt.Time, State: r.State,
	}
	copy(f.SHA256[:], r.Sha256)
	copy(f.MD5[:], r.Md5)
	return f
}

// VersionFile implements the port.
func (s *Store) VersionFile(ctx context.Context, tx meta.Tx, repoID int64, dir, name, canon string) (rows.File, bool, error) {
	var out rows.File
	var found bool
	err := s.run(ctx, tx, func(qs *q.Queries) error {
		out, found = rows.File{}, false
		rs, err := qs.CranVersionFile(ctx, q.CranVersionFileParams{RepoID: repoID, Dir: dir, Name: name, VersionCanon: canon})
		if err != nil || len(rs) == 0 {
			return err
		}
		out, found = fileOf(rs[0]), true
		return nil
	})
	return out, found, err
}

// PutFile implements the port: the file's row, then the dependency rows of its version from all of its live files.
func (s *Store) PutFile(ctx context.Context, tx meta.Tx, r rows.File) error {
	arg := q.CranPutFileParams{
		ItemID: r.ItemID, RepoID: r.RepoID, Dir: r.Dir, File: r.File, Name: r.Name, Version: r.Version, VersionCanon: r.Canon,
		Sha256: r.SHA256[:], Md5: r.MD5[:], Size: r.Size, Built: r.Built, Description: r.Description,
	}
	return s.run(ctx, tx, func(qs *q.Queries) error {
		if err := qs.CranPutFile(ctx, arg); err != nil {
			return err
		}
		// The version's dependencies with the file's (R-API-086): every writer of a file links its item to the version first.
		return putDependencies(ctx, qs, r.ItemID)
	})
}

// fold is a name as cran_names keys it (R-CRAN-003): R's names are ASCII letters, digits and dots, so lower case is the whole fold, done
// here and not by the database (R-HA-013).
func fold(name string) string { return strings.ToLower(name) }

// Spelling implements the port.
func (s *Store) Spelling(ctx context.Context, repoID int64, name string) (string, error) {
	var held string
	err := s.run(ctx, nil, func(qs *q.Queries) error {
		rs, err := qs.CranSpelling(ctx, q.CranSpellingParams{RepoID: repoID, NameFold: fold(name)})
		if err == nil && len(rs) > 0 {
			held = rs[0]
		}
		return err
	})
	return held, err
}

// TakeName implements the port: the folded row is written or locked first, so that the spelling it holds is read under its lock.
func (s *Store) TakeName(ctx context.Context, tx meta.Tx, repoID int64, name string) (string, error) {
	var out string
	err := s.run(ctx, tx, func(qs *q.Queries) error {
		held, err := qs.CranLockName(ctx, q.CranLockNameParams{RepoID: repoID, NameFold: fold(name), Name: name})
		if err != nil || held == name {
			out = held
			return err
		}
		kept, err := qs.CranNameKept(ctx, q.CranNameKeptParams{RepoID: repoID, Name: held})
		if err != nil {
			return err
		}
		if kept {
			out = held
			return nil
		}
		out = name
		return qs.CranRespell(ctx, q.CranRespellParams{RepoID: repoID, NameFold: fold(name), Name: name})
	})
	return out, err
}

// RaiseRevision implements the port.
func (s *Store) RaiseRevision(ctx context.Context, tx meta.Tx, repoID int64, dir string) (rows.Revision, error) {
	var out rows.Revision
	err := s.run(ctx, tx, func(qs *q.Queries) error {
		r, err := qs.CranRaiseRevision(ctx, q.CranRaiseRevisionParams{RepoID: repoID, Dir: dir})
		out = rows.Revision{Revision: r.Revision, ChangedAt: r.ChangedAt.Time}
		return err
	})
	return out, err
}

// StoredVersions implements the port.
func (s *Store) StoredVersions(ctx context.Context, repoID int64, name string, limit int) ([]string, error) {
	var out []string
	err := s.run(ctx, nil, func(qs *q.Queries) error {
		var err error
		out, err = qs.CranStoredVersions(ctx, q.CranStoredVersionsParams{RepoID: repoID, Name: name, MaxRows: int64(limit)})
		return err
	})
	return out, err
}

// Revision implements the port.
func (s *Store) Revision(ctx context.Context, repoID int64, dir string) (rows.Revision, error) {
	var out rows.Revision
	err := s.run(ctx, nil, func(qs *q.Queries) error {
		rs, err := qs.CranDirectoryRevision(ctx, q.CranDirectoryRevisionParams{RepoID: repoID, Dir: dir})
		if err == nil && len(rs) > 0 {
			out = rows.Revision{Revision: rs[0].Revision, ChangedAt: rs[0].ChangedAt.Time}
		}
		return err
	})
	return out, err
}

// Directory implements the port: one statement read as its rows arrive, so that the revision and the files are of one snapshot and a
// directory's rows are never all held at once.
func (s *Store) Directory(ctx context.Context, repoID int64, dir string, begin func(rows.Revision) error, file func(*rows.File) error) error {
	return s.o.DB.InTx(ctx, func(tx meta.Tx) error {
		ptx, ok := postgres.Unwrap(tx)
		if !ok {
			return errForeignTx
		}
		rs, err := ptx.Query(ctx, q.CranDirectoryFilesSQL, repoID, dir)
		if err != nil {
			return err
		}
		defer rs.Close()
		var (
			r     q.CranDirectoryFilesRow
			out   rows.File
			begun bool
		)
		for rs.Next() {
			if err := rs.Scan(&r.Revision, &r.ChangedAt, &r.ItemID, &r.File, &r.Name, &r.Version, &r.Sha256, &r.Md5, &r.Size, &r.Built,
				&r.Description, &r.StoredAt); err != nil {
				return err
			}
			if !begun {
				begun = true
				if err := begin(rows.Revision{Revision: r.Revision, ChangedAt: r.ChangedAt.Time}); err != nil {
					return err
				}
			}
			if r.ItemID == 0 {
				continue // a revision without a live file in the directory
			}
			out = rows.File{
				ItemID: r.ItemID, RepoID: repoID, Dir: dir, File: r.File, Name: r.Name, Version: r.Version, Size: r.Size, Built: r.Built,
				Description: r.Description, StoredAt: r.StoredAt.Time, State: rows.StateLive,
			}
			copy(out.SHA256[:], r.Sha256)
			copy(out.MD5[:], r.Md5)
			if err := file(&out); err != nil {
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

// NameFiles implements the port.
func (s *Store) NameFiles(ctx context.Context, repoID int64, dir, name string) ([]rows.File, error) {
	var out []rows.File
	err := s.run(ctx, nil, func(qs *q.Queries) error {
		rs, err := qs.CranNameFiles(ctx, q.CranNameFilesParams{RepoID: repoID, Dir: dir, Name: name})
		out = make([]rows.File, 0, len(rs))
		for _, r := range rs {
			out = append(out, rows.File{
				ItemID: r.ItemID, RepoID: repoID, Dir: dir, File: r.File, Name: name, Version: r.Version, Size: r.Size,
				StoredAt: r.StoredAt.Time, State: rows.StateLive,
			})
		}
		return err
	})
	return out, err
}

// SetFileState implements the port.
func (s *Store) SetFileState(ctx context.Context, tx meta.Tx, repoID int64, items []int64, state string) error {
	if len(items) == 0 {
		return nil
	}
	return s.run(ctx, tx, func(qs *q.Queries) error {
		return qs.CranSetFileState(ctx, q.CranSetFileStateParams{State: state, RepoID: repoID, ItemIds: items})
	})
}

// RemoveFiles implements the port.
func (s *Store) RemoveFiles(ctx context.Context, tx meta.Tx, repoID int64, items []int64) error {
	if len(items) == 0 {
		return nil
	}
	return s.run(ctx, tx, func(qs *q.Queries) error {
		return qs.CranRemoveFiles(ctx, q.CranRemoveFilesParams{RepoID: repoID, ItemIds: items})
	})
}

// VersionCounts implements the port.
func (s *Store) VersionCounts(ctx context.Context, tx meta.Tx, repoID int64, name, canon string) (live, trashed int64, err error) {
	err = s.run(ctx, tx, func(qs *q.Queries) error {
		r, err := qs.CranVersionCounts(ctx, q.CranVersionCountsParams{RepoID: repoID, Name: name, VersionCanon: canon})
		live, trashed = r.Live, r.Trashed
		return err
	})
	return live, trashed, err
}

// FileByItem implements the port.
func (s *Store) FileByItem(ctx context.Context, tx meta.Tx, repoID, itemID int64) (rows.File, bool, error) {
	var out rows.File
	var found bool
	err := s.run(ctx, tx, func(qs *q.Queries) error {
		out, found = rows.File{}, false
		rs, err := qs.CranFileByItem(ctx, q.CranFileByItemParams{RepoID: repoID, ItemID: itemID})
		if err != nil || len(rs) == 0 {
			return err
		}
		out, found = fileOf(rs[0]), true
		return nil
	})
	return out, found, err
}

// RecordPublished writes package.published of an uploaded package file, with the guards of a first version (audit.PublishGuards: the
// auto claim's outcome, an undetermined shadowing check), and repository.remote_package_shadowed when the version shadows a remote
// member's package on the strength of manage (R-REPO-048), in the transaction of the upload.
func (s *Store) RecordPublished(ctx context.Context, tx meta.Tx, in rows.Published) error {
	if s.o.Recorder == nil {
		return nil
	}
	details := audit.Published{
		Package: in.Name, Version: in.Version, Files: []audit.PublishedFile{audit.File(in.Path, in.SHA256, in.Size)},
		// The package is the unit its files' events name, so that the audit log shows a version's source package and binaries as one
		// row (R-OPS-056).
		Format: "cran", Unit: in.Name, CopiedFrom: in.CopiedFrom,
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
	if raw, err = json.Marshal(map[string]any{"package": in.Name, "exposure": exposure}); err != nil {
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
		return audit.Actor{Kind: "system", Name: "cran"}
	}
	return audit.Actor{Kind: "user", ID: id}
}
