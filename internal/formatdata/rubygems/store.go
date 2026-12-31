// Package rubygems is the data port of the RubyGems format (Q-ARCH-193, formats/rubygems.md R-GEMS-003, R-GEMS-005, R-GEMS-006,
// R-GEMS-009, R-GEMS-010, R-GEMS-012, R-GEMS-024, R-GEMS-025): the statements on rubygems_gems and rubygems_files
// (internal/meta/postgres/queries/rubygems.sql) behind the Store interface that internal/formats/rubygems declares, the events
// package.published of a push and package.metadata_changed of a yank, and the extractor of a version's dependencies and runtime
// (facts.go). The format runs no SQL; this package holds it, and the composition root binds one value per replica. The values that cross
// it are those of internal/formats/rubygems/rows, a leaf.
package rubygems

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/guided-traffic/quader/internal/audit"
	"github.com/guided-traffic/quader/internal/backup/tables"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats/rubygems/rows"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
	"github.com/guided-traffic/quader/internal/storedtext"
)

// The tables are data (R-BAK-004): a restore brings back the gems' and files' rows with their items, and with them the tombstones of the
// deleted files, so that a file stays taken across a restore (R-GEMS-010).
//
// A table registered twice panics at start-up, so the registration lives here and nowhere else. This package is linked by the
// composition root and by cmd/quader/registry.go, which `quader migrate` needs to check the migrated schema against the registry.
func init() {
	tables.Register("rubygems_gems", tables.Data, tables.Options{})
	tables.Register("rubygems_files", tables.Data, tables.Options{})
}

// Options configure [New].
type Options struct {
	// DB reads outside a transaction.
	DB meta.Runner
	// Recorder records package.published and package.metadata_changed in the transaction of a push or a yank; nil records none.
	Recorder audit.Recorder
	// Source describes the request of an event; Actor its principal.
	Source func(ctx context.Context) audit.Source
	Actor  func(ctx context.Context) audit.Actor
	// Blobs reads a remote's stored upstream document and a build's files (remote.go, build.go); nil reads none.
	Blobs BlobReader
}

// Store implements the data port of the format.
type Store struct {
	o Options
	// b is what the built index needs (build.go).
	b Builds
}

// New creates the store.
func New(o Options) (*Store, error) {
	if o.DB == nil {
		return nil, errs.E(errs.Internal, errs.CodeInternal, "rubygems: the data port needs a database")
	}
	return &Store{o: o}, nil
}

var errForeignTx = errors.New("rubygems: the transaction is not one of internal/meta/postgres")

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

// Gem implements the port.
func (s *Store) Gem(ctx context.Context, tx meta.Tx, repoID int64, fold string) (rows.Gem, bool, error) {
	var out rows.Gem
	var found bool
	err := s.run(ctx, tx, func(qs *q.Queries) error {
		rs, err := qs.RubyGemsGem(ctx, q.RubyGemsGemParams{RepoID: repoID, NameFold: fold})
		if err != nil || len(rs) == 0 {
			return err
		}
		out, found = rows.Gem{RepoID: repoID, Fold: fold, Name: rs[0].Name, InfoMD5: rs[0].InfoMd5}, true
		return nil
	})
	return out, found, err
}

// LockGem implements the port: the fold's row inserted with the spelling where the repository never held it, then locked and read.
func (s *Store) LockGem(ctx context.Context, tx meta.Tx, repoID int64, fold, name string) (string, error) {
	qs, err := txQueries(tx)
	if err != nil {
		return "", err
	}
	if err := qs.RubyGemsInsertGem(ctx, q.RubyGemsInsertGemParams{RepoID: repoID, NameFold: fold, Name: name}); err != nil {
		return "", err
	}
	return qs.RubyGemsLockGem(ctx, q.RubyGemsLockGemParams{RepoID: repoID, NameFold: fold})
}

// Files implements the port.
func (s *Store) Files(ctx context.Context, tx meta.Tx, repoID int64, fold string) ([]rows.File, error) {
	var out []rows.File
	err := s.run(ctx, tx, func(qs *q.Queries) error {
		rs, err := qs.RubyGemsFiles(ctx, q.RubyGemsFilesParams{RepoID: repoID, NameFold: fold})
		out = make([]rows.File, len(rs))
		for i, r := range rs {
			f := rows.File{
				RepoID: repoID, Fold: fold, Name: r.Name, Version: r.Version, Platform: r.Platform,
				Size: r.Size, Prerelease: r.Prerelease, Unread: r.Unread, Line: r.InfoLine, Attestations: r.Attestations, Yanked: r.Yanked,
				YankReason: r.YankReason, State: r.State, PublishedAt: r.PublishedAt.Time, RemovedAt: r.RemovedAt.Time,
			}
			copy(f.SHA256[:], r.Sha256)
			out[i] = f
		}
		return err
	})
	return out, err
}

// PutFile implements the port.
func (s *Store) PutFile(ctx context.Context, tx meta.Tx, f rows.File) error {
	p := fileRow(f)
	return s.run(ctx, tx, func(qs *q.Queries) error {
		n, err := qs.RubyGemsPutFile(ctx, p)
		if err == nil && n == 0 {
			err = fmt.Errorf("rubygems: %s %s %s is live already", f.Name, f.Version, f.Platform)
		}
		return err
	})
}

// fileRow is the row of a file as the statement takes it: its specification is cleaned of what jsonb refuses (Q-ARCH-1596).
func fileRow(f rows.File) q.RubyGemsPutFileParams {
	return q.RubyGemsPutFileParams{
		RepoID: f.RepoID, NameFold: f.Fold, Version: f.Version, Platform: f.Platform,
		Sha256: f.SHA256[:], Size: f.Size, Prerelease: f.Prerelease, Spec: storedtext.JSON(f.Spec), Unread: f.Unread, InfoLine: f.Line, Attestations: f.Attestations,
		Yanked: f.Yanked, YankReason: f.YankReason, PublishedAtUs: f.PublishedAt.UnixMicro(),
	}
}

// SetInfoMD5 implements the port. Every change of a local repository's list ends here (a push, a yank and its withdrawal, of one
// platform's file too, a deletion, a restore, a copy), so it is the one place that asks for the builds of the virtual repositories above
// it (R-GEMS-020, Q-GEMS-19940).
func (s *Store) SetInfoMD5(ctx context.Context, tx meta.Tx, repoID int64, fold, md5 string) error {
	s.listChanged(tx, repoID)
	return s.run(ctx, tx, func(qs *q.Queries) error {
		n, err := qs.RubyGemsSetInfoMD5(ctx, q.RubyGemsSetInfoMD5Params{InfoMd5: md5, RepoID: repoID, NameFold: fold})
		if err == nil && n == 0 {
			err = fmt.Errorf("rubygems: the repository holds no gem %s", fold)
		}
		return err
	})
}

// SetYank implements the port: the files' yank and its reason, and package.metadata_changed with the change yank (with the reason where
// there is one) or unyank and the platform where the change was asked for one, in tx, which holds the gem's lock.
func (s *Store) SetYank(ctx context.Context, tx meta.Tx, c rows.YankChange) (bool, error) {
	qs, err := txQueries(tx)
	if err != nil {
		return false, err
	}
	n, err := qs.RubyGemsSetYank(ctx, q.RubyGemsSetYankParams{
		Yanked: c.Yanked, YankReason: c.Reason, RepoID: c.RepoID, NameFold: c.Fold, Version: c.Version, Files: c.Files,
	})
	if err != nil || n == 0 || s.o.Recorder == nil {
		return n > 0, err
	}
	details := map[string]any{"package": c.Name, "version": c.Version, "change": audit.ChangeUnyank}
	if c.Platform != "" {
		details["platform"] = c.Platform
	}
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
	entries, err := yankEntries(ctx, qs, c)
	if err != nil {
		return false, err
	}
	for _, entry := range entries {
		ev := s.event(ctx, audit.EventPackageMetadataChanged, c.RepoKey, c.Name, c.Actor, raw)
		ev.Journal = entry
		if err := s.o.Recorder.RecordTx(ctx, tx, ev); err != nil {
			return false, err
		}
	}
	return true, nil
}

// Listed implements the port. It reads the rows as they arrive, so that no second list of them is held (Q-GEMS-38490).
func (s *Store) Listed(ctx context.Context, repoID int64) ([]rows.Listed, error) {
	var out []rows.Listed
	err := s.o.DB.InTx(ctx, func(tx meta.Tx) error {
		out = nil
		ptx, ok := postgres.Unwrap(tx)
		if !ok {
			return errs.E(errs.Internal, errs.CodeInternal, "rubygems: the transaction is not the database's")
		}
		rs, err := ptx.Query(ctx, q.RubyGemsListedSQL, repoID)
		if err != nil {
			return err
		}
		defer rs.Close()
		for rs.Next() {
			var l rows.Listed
			if err := rs.Scan(&l.Fold, &l.Name, &l.InfoMD5, &l.Version, &l.Platform, &l.Prerelease); err != nil {
				return err
			}
			out = append(out, l)
		}
		return rs.Err()
	})
	return out, err
}

// ListedSize implements the port.
func (s *Store) ListedSize(ctx context.Context, repoID int64) (files, texts int64, err error) {
	err = s.run(ctx, nil, func(qs *q.Queries) error {
		r, err := qs.RubyGemsListedSize(ctx, repoID)
		files, texts = r.Files, r.Texts
		return err
	})
	return files, texts, err
}

// Spec implements the port.
func (s *Store) Spec(ctx context.Context, repoID int64, fold, version, platform string) (rows.File, bool, error) {
	var out rows.File
	var found bool
	err := s.run(ctx, nil, func(qs *q.Queries) error {
		rs, err := qs.RubyGemsSpec(ctx, q.RubyGemsSpecParams{RepoID: repoID, NameFold: fold, Version: version, Platform: platform})
		if err != nil || len(rs) == 0 {
			return err
		}
		r := rs[0]
		out = rows.File{
			RepoID: repoID, Fold: fold, Name: r.Name, Version: version, Platform: platform,
			Size: r.Size, Prerelease: r.Prerelease, Spec: []byte(r.Spec), Line: r.InfoLine, Attestations: r.Attestations,
			Yanked: r.Yanked, YankReason: r.YankReason, State: rows.StateLive, PublishedAt: r.PublishedAt.Time,
		}
		copy(out.SHA256[:], r.Sha256)
		found = true
		return nil
	})
	return out, found, err
}

// StoredVersions implements the port.
func (s *Store) StoredVersions(ctx context.Context, repoID int64, fold string, limit int) ([]string, error) {
	var out []string
	err := s.run(ctx, nil, func(qs *q.Queries) (err error) {
		out, err = qs.RubyGemsStoredVersions(ctx, q.RubyGemsStoredVersionsParams{RepoID: repoID, NameFold: fold, MaxRows: int64(max(limit, 0))})
		return err
	})
	return out, err
}

// RemoveFile implements the port.
func (s *Store) RemoveFile(ctx context.Context, tx meta.Tx, repoID int64, fold, version, platform, state string) (bool, error) {
	qs, err := txQueries(tx)
	if err != nil {
		return false, err
	}
	n, err := qs.RubyGemsRemoveFile(ctx, q.RubyGemsRemoveFileParams{State: state, RepoID: repoID, NameFold: fold, Version: version, Platform: platform})
	return n > 0, err
}

// RestoreFile implements the port.
func (s *Store) RestoreFile(ctx context.Context, tx meta.Tx, repoID int64, fold, version, platform string) (bool, error) {
	qs, err := txQueries(tx)
	if err != nil {
		return false, err
	}
	n, err := qs.RubyGemsRestoreFile(ctx, q.RubyGemsRestoreFileParams{RepoID: repoID, NameFold: fold, Version: version, Platform: platform})
	return n > 0, err
}

// CopyFile implements the port.
func (s *Store) CopyFile(ctx context.Context, tx meta.Tx, c rows.CopiedFile) (bool, error) {
	qs, err := txQueries(tx)
	if err != nil {
		return false, err
	}
	n, err := qs.RubyGemsCopyFile(ctx, q.RubyGemsCopyFileParams{
		ToRepoID: c.ToRepoID, Yanked: c.Yanked, YankReason: c.YankReason, FromRepoID: c.FromRepoID, FromFold: c.FromFold, ToFold: c.Fold, Version: c.Version,
		Platform: c.Platform,
	})
	return n > 0, err
}

// SetAttestations implements the port.
func (s *Store) SetAttestations(ctx context.Context, tx meta.Tx, f rows.File) (bool, error) {
	qs, err := txQueries(tx)
	if err != nil {
		return false, err
	}
	n, err := qs.RubyGemsSetAttestations(ctx, q.RubyGemsSetAttestationsParams{
		RepoID: f.RepoID, NameFold: f.Fold, Version: f.Version, Platform: f.Platform, Sha256: f.SHA256[:],
	})
	return n > 0, err
}

// RecordPublished writes package.published of a pushed or copied .gem, with the guards of a first version (audit.PublishGuards: the auto claim's
// outcome, an undetermined shadowing check), and repository.remote_package_shadowed when the version shadows a remote member's gem on
// the strength of manage (R-REPO-048), in the transaction of the push.
func (s *Store) RecordPublished(ctx context.Context, tx meta.Tx, in rows.Published) error {
	if s.o.Recorder == nil {
		return nil
	}
	details := audit.Published{
		Package: in.Name, Version: in.Version, Files: []audit.PublishedFile{audit.File(in.Path, in.SHA256, in.Size)}, Format: "rubygems",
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
		return audit.Actor{Kind: "system", Name: "rubygems"}
	}
	return audit.Actor{Kind: "user", ID: id}
}
