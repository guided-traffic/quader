// Package apk is the data port of the apk format (Q-ARCH-193, formats/alpine.md R-APK-006 to R-APK-014): the statements on apk_packages
// and apk_index_dirs (internal/meta/postgres/queries/apk.sql and apk_index.sql, migrations 00297 and 00300) behind the Store interface
// that internal/formats/apk declares, the event package.published of an upload, and the index build of a local repository's
// architecture directories on the shared frame (internal/formatdata/indexjob, index.go and build.go). The format runs no SQL; this
// package holds it, and the composition root binds one value per replica. The values that cross it are those of
// internal/formats/apk/rows, a leaf.
package apk

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/guided-traffic/quader/internal/audit"
	"github.com/guided-traffic/quader/internal/backup/tables"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formatdata/docstamp"
	"github.com/guided-traffic/quader/internal/formatdata/indexjob"
	"github.com/guided-traffic/quader/internal/formats/apk/apkfile"
	"github.com/guided-traffic/quader/internal/formats/apk/rows"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
	"github.com/guided-traffic/quader/internal/packages/scripts"
	"github.com/guided-traffic/quader/internal/textfold"
)

// The tables are data (R-BAK-004): a restore brings back the package files' rows with their items, and the architecture directories with
// their sequence numbers; the signing keys are the custody's (internal/repokeys). Clients hold a directory's changeSeq for the index
// state read (R-API-090): a restore raises both numbers by 2^32 so that none repeats with different content (R-ARCH-009), and the
// fix-up apk-index rebuilds every directory (internal/backup/fixup).
//
// A table registered twice panics at start-up, so the registration lives here and nowhere else. This package is linked by the
// composition root and by cmd/quader/registry.go, which `quader migrate` needs to check the migrated schema against the registry.
func init() {
	tables.Register("apk_packages", tables.Data, tables.Options{})
	tables.Register("apk_index_dirs", tables.Data, tables.Options{})
	meta.RegisterRevisionColumn("apk_index_dirs", "change_seq")
	meta.RegisterRevisionColumn("apk_index_dirs", "built_seq")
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
	// Jobs is the queue the index builds are enqueued on (R-APK-009); nil enqueues none.
	Jobs indexjob.Queue
	// Keys is the custody of the repositories' signing keys (R-APK-010); IndexDelay is apk.index_delay, DefaultIndexDelay when zero.
	Keys       KeyCustody
	IndexDelay time.Duration
	// Replay says that the store works in a restore's replay: the indexes of a directory a file left are withheld until the next build
	// (indexjob.Raiser.Left, Q-ARCH-1534).
	Replay bool
}

// Store implements the data port of the format.
type Store struct {
	o Options
	indexjob.Holds
	docstamp.Stamps
}

// New creates the store.
func New(o Options) (*Store, error) {
	if o.DB == nil {
		return nil, errs.E(errs.Internal, errs.CodeInternal, "apk: the data port needs a database")
	}
	return &Store{o: o, Holds: indexjob.Holds{DB: o.DB}, Stamps: docstamp.Stamps{DB: o.DB}}, nil
}

var errForeignTx = errors.New("apk: the transaction is not one of internal/meta/postgres")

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
func (s *Store) Package(ctx context.Context, tx meta.Tx, repoID int64, path string) (rows.Package, bool, error) {
	var out rows.Package
	var found bool
	err := s.run(ctx, tx, func(qs *q.Queries) error {
		out, found = rows.Package{}, false
		rs, err := qs.ApkPackage(ctx, q.ApkPackageParams{RepoID: repoID, Path: path})
		if err != nil || len(rs) == 0 {
			return err
		}
		r := rs[0]
		out = rows.Package{
			ItemID: r.ItemID, RepoID: r.RepoID, Path: r.Path, Dir: r.Dir, Arch: r.Arch, Name: r.Name, Version: r.Version,
			PackageArch: r.PackageArch, Format: r.Format, Identity: r.Identity, DataHash: r.Datahash, Size: r.Size,
			InstalledSize: r.InstalledSize, Description: r.Description, URL: r.Url, License: r.License, Origin: r.Origin,
			Maintainer: r.Maintainer, Commit: r.Commit, BuildTime: r.BuildTime, ProviderPriority: r.ProviderPriority,
			Depends: r.Depends, Provides: r.Provides, InstallIf: r.InstallIf, Replaces: r.Replaces, State: r.State,
		}
		copy(out.SHA256[:], r.Sha256)
		if err := json.Unmarshal(r.Signatures, &out.Signatures); err != nil {
			return err
		}
		found = true
		return nil
	})
	return out, found, err
}

// PutPackage implements the port.
func (s *Store) PutPackage(ctx context.Context, tx meta.Tx, p rows.Package) error {
	sigs := p.Signatures
	if sigs == nil {
		sigs = []rows.Signature{}
	}
	raw, err := json.Marshal(sigs)
	if err != nil {
		return err
	}
	arg := q.ApkPutPackageParams{
		ItemID: p.ItemID, RepoID: p.RepoID, Path: p.Path, Dir: p.Dir, Arch: p.Arch, Name: p.Name, Version: p.Version,
		PackageArch: p.PackageArch, Format: p.Format, Identity: p.Identity, Datahash: p.DataHash, Sha256: p.SHA256[:], Size: p.Size,
		InstalledSize: p.InstalledSize, Description: p.Description, Url: p.URL, License: p.License, Origin: p.Origin,
		Maintainer: p.Maintainer, Commit: p.Commit, BuildTime: p.BuildTime, ProviderPriority: p.ProviderPriority,
		Depends: texts(p.Depends), Provides: texts(p.Provides), InstallIf: texts(p.InstallIf), Replaces: texts(p.Replaces), Signatures: raw,
		V2Bytes: p.Takes.V2Bytes, V2Decoded: p.Takes.V2Decoded, V3Bytes: p.Takes.V3Bytes, V3Decoded: p.Takes.V3Decoded,
	}
	return s.run(ctx, tx, func(qs *q.Queries) error { return qs.ApkPutPackage(ctx, arg) })
}

// texts is a relation list as the column takes it: never NULL.
func texts(s []string) []string {
	if s == nil {
		return []string{}
	}
	return s
}

func (s *Store) setState(ctx context.Context, tx meta.Tx, repoID, itemID int64, state string) (takes rows.Entries, found bool, err error) {
	err = s.run(ctx, tx, func(qs *q.Queries) error {
		rs, err := qs.ApkSetState(ctx, q.ApkSetStateParams{State: state, RepoID: repoID, ItemID: itemID})
		for _, r := range rs {
			found = true
			takes = rows.Entries{Packages: 1, V2Bytes: r.V2Bytes, V2Decoded: r.V2Decoded, V3Bytes: r.V3Bytes, V3Decoded: r.V3Decoded}
		}
		return err
	})
	return takes, found, err
}

// TrashPackage implements the port.
func (s *Store) TrashPackage(ctx context.Context, tx meta.Tx, repoID, itemID int64) (bool, error) {
	_, found, err := s.setState(ctx, tx, repoID, itemID, rows.StateTrashed)
	return found, err
}

// RestorePackage implements the port.
func (s *Store) RestorePackage(ctx context.Context, tx meta.Tx, repoID, itemID int64) (takes rows.Entries, found bool, err error) {
	return s.setState(ctx, tx, repoID, itemID, rows.StateLive)
}

// RemovePackages implements the port.
func (s *Store) RemovePackages(ctx context.Context, tx meta.Tx, repoID int64, itemIDs []int64) error {
	if len(itemIDs) == 0 {
		return nil
	}
	return s.run(ctx, tx, func(qs *q.Queries) error {
		return qs.ApkRemovePackages(ctx, q.ApkRemovePackagesParams{RepoID: repoID, ItemIds: itemIDs})
	})
}

// Files implements the port.
func (s *Store) Files(ctx context.Context, tx meta.Tx, repoID int64, name, version string) (live, trashed int, err error) {
	err = s.run(ctx, tx, func(qs *q.Queries) error {
		r, err := qs.ApkFiles(ctx, q.ApkFilesParams{RepoID: repoID, Name: name, Version: version})
		live, trashed = int(r.Live), int(r.Trashed)
		return err
	})
	return live, trashed, err
}

// StoredVersions implements the port.
func (s *Store) StoredVersions(ctx context.Context, repoID int64, name string, limit int) ([]string, error) {
	var out []string
	err := s.run(ctx, nil, func(qs *q.Queries) (err error) {
		out, err = qs.ApkStoredVersions(ctx, q.ApkStoredVersionsParams{RepoID: repoID, Name: name, MaxRows: int64(max(limit, 0))})
		return err
	})
	return out, err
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
		// The package is the unit its files' events name, so that the audit log shows a version's files of several directories as one
		// row (R-OPS-056).
		Format: "apk", Unit: in.Name,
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
		return audit.Actor{Kind: "system", Name: "apk"}
	}
	return audit.Actor{Kind: "user", ID: id}
}

// ScriptNames implements the port.
func (s *Store) ScriptNames(ctx context.Context, versionIDs []int64) (map[int64][]string, error) {
	var out map[int64][]string
	err := s.run(ctx, nil, func(qs *q.Queries) (err error) {
		out, err = scripts.Names(ctx, qs, apkfile.ScriptOrder(), versionIDs)
		return err
	})
	return out, err
}

// ViewRows implements the port: the live package rows of the versions, by version id (R-APK-022).
func (s *Store) ViewRows(ctx context.Context, versionIDs []int64) (map[int64][]rows.Package, error) {
	out := map[int64][]rows.Package{}
	if len(versionIDs) == 0 {
		return out, nil
	}
	err := s.run(ctx, nil, func(qs *q.Queries) error {
		rs, err := qs.ApkViewRows(ctx, versionIDs)
		if err != nil {
			return err
		}
		for _, r := range rs {
			if !r.VersionID.Valid {
				continue
			}
			p := rows.Package{
				Path: r.Path, Dir: r.Dir, Arch: r.Arch, PackageArch: r.PackageArch, Format: r.Format, Identity: r.Identity,
				DataHash: r.Datahash, Size: r.Size, InstalledSize: r.InstalledSize, Description: r.Description, URL: r.Url,
				License: r.License, Origin: r.Origin, Maintainer: r.Maintainer, Commit: r.Commit, BuildTime: r.BuildTime,
				ProviderPriority: r.ProviderPriority, Depends: r.Depends, Provides: r.Provides, InstallIf: r.InstallIf,
				Replaces: r.Replaces, State: rows.StateLive,
			}
			copy(p.SHA256[:], r.Sha256)
			out[r.VersionID.Int64] = append(out[r.VersionID.Int64], p)
		}
		return nil
	})
	return out, err
}

// FindVersions implements the port (R-APK-022).
func (s *Store) FindVersions(ctx context.Context, repos []string, text, origin string, limit int) ([]int64, error) {
	if len(repos) == 0 || (text == "" && origin == "") {
		return nil, nil
	}
	var out []int64
	err := s.run(ctx, nil, func(qs *q.Queries) error {
		ids, err := qs.ApkFindVersions(ctx, q.ApkFindVersionsParams{
			Repos: repos, Origin: origin, Needle: textfold.Pattern(text), MaxRows: int64(limit),
		})
		for _, id := range ids {
			if id.Valid {
				out = append(out, id.Int64)
			}
		}
		return err
	})
	return out, err
}
