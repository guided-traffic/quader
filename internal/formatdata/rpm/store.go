// Package rpm is the data port of the rpm format (Q-ARCH-193, formats/rpm.md R-RPM-009 to R-RPM-013): the statements on rpm_packages,
// rpm_roots, rpm_root_generations and rpm_root_files (internal/meta/postgres/queries/rpm.sql and rpm_index.sql, migrations 00299 and
// 00302) behind the Store interface that internal/formats/rpm declares, the public keys of the platform's custody (R-RPM-006), the
// format's part of a key change, the event package.published of an upload, the attached documents of a root (R-RPM-011), the change of
// the folder depth (R-RPM-002) and the index build rpm-index (build.go, index.go, R-RPM-012). The format runs no SQL; this package holds
// it, and the composition root binds one value per replica. The values that cross it are those of internal/formats/rpm/rows, a leaf.
package rpm

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
	"sync/atomic"
	"time"

	"github.com/guided-traffic/quader/internal/audit"
	"github.com/guided-traffic/quader/internal/backup/tables"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formatdata/indexjob"
	"github.com/guided-traffic/quader/internal/formats/rpm/build"
	"github.com/guided-traffic/quader/internal/formats/rpm/repodata"
	"github.com/guided-traffic/quader/internal/formats/rpm/rows"
	"github.com/guided-traffic/quader/internal/formats/rpm/rpmfile"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
	"github.com/guided-traffic/quader/internal/packages/scripts"
	"github.com/guided-traffic/quader/internal/repokeys"
)

// The tables are data (R-BAK-004): a restore brings back the package files' rows with their items, and the roots' marks with them.
//
// A table registered twice panics at start-up, so the registration lives here and nowhere else. This package is linked by the
// composition root and by cmd/quader/registry.go, which `quader migrate` needs to check the migrated schema against the registry.
func init() {
	tables.Register("rpm_packages", tables.Data, tables.Options{})
	tables.Register("rpm_roots", tables.Data, tables.Options{})
	tables.Register("rpm_root_generations", tables.Data, tables.Options{})
	tables.Register("rpm_root_files", tables.Data, tables.Options{})
	// Clients hold a root's changeSeq for the index state read (R-RPM-012, R-API-090): a restore raises both numbers by 2^32 so that
	// none repeats with different content (R-ARCH-009, R-BAK-022).
	meta.RegisterRevisionColumn("rpm_roots", "change_seq")
	meta.RegisterRevisionColumn("rpm_roots", "built_seq")
}

// KeyCustody is what the data port reads of the platform's custody of the signing keys (internal/repokeys, R-REPO-080): the public
// block its key files serve (R-RPM-006) and the key that signs a build, opened; under the rotation model announce the primary alone
// (R-RPM-008).
type KeyCustody interface {
	PublicBlock(ctx context.Context, repoID int64) ([]byte, [32]byte, error)
	Signers(ctx context.Context, repoID int64) ([]repokeys.SigningKey, error)
}

// Options configure [New].
type Options struct {
	// DB reads outside a transaction.
	DB meta.Runner
	// Keys is the custody the public keys are read from; nil serves none.
	Keys KeyCustody
	// Recorder records package.published in the transaction of an upload; nil records none.
	Recorder audit.Recorder
	// Source describes the request of an event; Actor its principal.
	Source func(ctx context.Context) audit.Source
	Actor  func(ctx context.Context) audit.Actor
	// Jobs is the queue the index builds are enqueued on (R-RPM-012); nil enqueues none.
	Jobs indexjob.Queue
	// Blobs reads the stored package files whose headers the job rpm-remote-describe reads (R-RPM-026); nil on a replica that reads none.
	Blobs BlobRanges
	// IndexDelay is rpm.index_delay; 0 is DefaultIndexDelay.
	IndexDelay time.Duration
	// Replay says that the store works in a restore's replay: the metadata of a root a file left are withheld until the next build
	// (indexjob.Raiser.Left, Q-ARCH-1534), and a root takes back what it held at the source, whatever it lists meanwhile (rootHolds).
	Replay bool
}

// Store implements the data port of the format.
type Store struct {
	o Options
	indexjob.Holds
	// reading holds the one header rpm-remote-describe reads at a time.
	reading chan struct{}
	// rollbacks counts a root whose upstream went back to older metadata (BindRollbackCounter); nil on a port nobody bound.
	rollbacks atomic.Pointer[func(repo string)]
}

// New creates the store.
func New(o Options) (*Store, error) {
	if o.DB == nil {
		return nil, errs.E(errs.Internal, errs.CodeInternal, "rpm: the data port needs a database")
	}
	return &Store{o: o, Holds: indexjob.Holds{DB: o.DB}, reading: make(chan struct{}, 1)}, nil
}

var errForeignTx = errors.New("rpm: the transaction is not one of internal/meta/postgres")

func txQueries(tx meta.Tx) (*q.Queries, error) {
	ptx, ok := postgres.Unwrap(tx)
	if !ok {
		return nil, errForeignTx
	}
	return q.New(ptx), nil
}

// changing runs a write of fn like run and enqueues the repository's build in the transaction's pre-commit step (R-RPM-012): the
// triggers mark the roots it changed there, so every writer of the rows enqueues the build that publishes them.
func (s *Store) changing(ctx context.Context, tx meta.Tx, repoID int64, fn func(tx meta.Tx, qs *q.Queries) error) error {
	return s.runTx(ctx, tx, func(tx meta.Tx, qs *q.Queries) error {
		if err := fn(tx, qs); err != nil {
			return err
		}
		s.raiser().Add(tx, repoID, nil, true, nil)
		return nil
	})
}

// runTx runs fn in tx when there is one and in a short transaction of its own otherwise, with the transaction.
func (s *Store) runTx(ctx context.Context, tx meta.Tx, fn func(tx meta.Tx, qs *q.Queries) error) error {
	in := func(tx meta.Tx) error {
		qs, err := txQueries(tx)
		if err != nil {
			return err
		}
		return fn(tx, qs)
	}
	if tx != nil {
		return in(tx)
	}
	return s.o.DB.InTx(ctx, in)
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

// rowOf is the port's value of a row read without its frames.
func rowOf(r q.RpmPackageRow) rows.Package {
	p := rows.Package{
		ItemID: r.ItemID, RepoID: r.RepoID, VersionID: r.VersionID, Path: r.Path, Root: r.Root, Name: r.Name, EVR: r.Evr, Arch: r.Arch,
		NEVRA: r.Nevra, Source: r.Source, SourceRPM: r.SourceRpm, Size: r.Size, State: r.State,
	}
	copy(p.SHA256[:], r.Sha256)
	return p
}

// Package implements the port.
func (s *Store) Package(ctx context.Context, tx meta.Tx, repoID int64, path string) (rows.Package, bool, error) {
	var out rows.Package
	var found bool
	err := s.run(ctx, tx, func(qs *q.Queries) error {
		rs, err := qs.RpmPackage(ctx, q.RpmPackageParams{RepoID: repoID, Path: path})
		if err != nil || len(rs) == 0 {
			return err
		}
		out, found = rowOf(rs[0]), true
		return nil
	})
	return out, found, err
}

// NEVRAPath implements the port.
func (s *Store) NEVRAPath(ctx context.Context, tx meta.Tx, repoID int64, root, nevra string) (string, bool, error) {
	var paths []string
	err := s.run(ctx, tx, func(qs *q.Queries) (err error) {
		paths, err = qs.RpmNEVRAPath(ctx, q.RpmNEVRAPathParams{RepoID: repoID, Root: root, Nevra: nevra})
		return err
	})
	if err != nil || len(paths) == 0 {
		return "", false, err
	}
	return paths[0], true, nil
}

// PutPackage implements the port; in the commit step the insert's trigger marks the root changed and counts the package, the root is held
// to its bounds, and the build is enqueued.
func (s *Store) PutPackage(ctx context.Context, tx meta.Tx, p rows.Package) error {
	arg := q.RpmPutPackageParams{
		ItemID: p.ItemID, RepoID: p.RepoID, VersionID: p.VersionID, Path: p.Path, Root: p.Root, Name: p.Name, Evr: p.EVR, Arch: p.Arch,
		Nevra: p.NEVRA, Source: p.Source, SourceRpm: p.SourceRPM, Sha256: p.SHA256[:], Size: p.Size,
		PrimaryXml: p.Primary, FilelistsXml: p.Filelists, OtherXml: p.Other,
		PrimaryBytes: p.PrimaryBytes, FilelistsBytes: p.FilelistsBytes, OtherBytes: p.OtherBytes, KeptBytes: p.KeptBytes,
	}
	return s.changing(ctx, tx, p.RepoID, func(tx meta.Tx, qs *q.Queries) error {
		if err := qs.RpmPutPackage(ctx, arg); err != nil {
			return err
		}
		s.holdRoot(tx, p.RepoID, p.Root, false)
		return nil
	})
}

// Trash implements the port; the update's trigger marks the root changed.
func (s *Store) Trash(ctx context.Context, tx meta.Tx, repoID, itemID int64) (bool, error) {
	found := false
	err := s.changing(ctx, tx, repoID, func(tx meta.Tx, qs *q.Queries) error {
		rs, err := qs.RpmSetState(ctx, q.RpmSetStateParams{State: rows.StateTrashed, RepoID: repoID, ItemID: itemID})
		if err != nil || len(rs) == 0 {
			return err
		}
		found = true
		ownOf(tx).add(repoID, rs[0].Root, repodata.RootSums{}.Less(countOf(rs[0])))
		return nil
	})
	return found, err
}

// Restore implements the port; the update's trigger marks the root changed and counts the package. A row a change of the folder depth
// left in another root moves to its root first (Q-RPM-35380). A root that is full by what is committed and what this transaction did is
// refused here, for this file alone; the commit step decides beside other writers (holdRoot).
func (s *Store) Restore(ctx context.Context, tx meta.Tx, repoID, itemID int64) error {
	return s.changing(ctx, tx, repoID, func(tx meta.Tx, qs *q.Queries) error {
		if err := s.moveTrashed(ctx, tx, qs, repoID, itemID); err != nil {
			return err
		}
		rs, err := qs.RpmSetState(ctx, q.RpmSetStateParams{State: rows.StateLive, RepoID: repoID, ItemID: itemID})
		if err != nil || len(rs) == 0 || s.o.Replay {
			return err
		}
		own := ownOf(tx).add(repoID, rs[0].Root, countOf(rs[0]))
		if err := rootTakes(ctx, qs, repoID, rs[0].Root, repodata.RootSums{}, own); err != nil {
			return err
		}
		s.holdRoot(tx, repoID, rs[0].Root, true)
		return nil
	})
}

// Left implements the port: in a restore's replay it withholds the metadata of the roots above the files that left, a retired root's
// included, whose published generation may name them (Q-ARCH-1534). A file's row may be gone with its item, so the roots are found by its
// path.
func (s *Store) Left(ctx context.Context, tx meta.Tx, repoID int64, paths []string) error {
	if !s.o.Replay || len(paths) == 0 {
		return nil
	}
	dirs := map[string]bool{}
	for _, p := range paths {
		for p != "" {
			i := max(strings.LastIndexByte(p, '/'), 0)
			p = p[:i]
			dirs[p] = true
		}
	}
	return s.run(ctx, tx, func(qs *q.Queries) error {
		roots, err := qs.RpmRootsAmong(ctx, q.RpmRootsAmongParams{RepoID: repoID, Dirs: slices.Sorted(maps.Keys(dirs))})
		if err == nil {
			s.raiser().Left(tx, repoID, roots)
		}
		return err
	})
}

// Trashed implements the port, with the root of the folder depth the write of tx goes by (heldDepth): the one Restore puts the package
// into.
func (s *Store) Trashed(ctx context.Context, tx meta.Tx, repoID, itemID int64) (rows.Package, bool, error) {
	var out rows.Package
	var found bool
	err := s.runTx(ctx, tx, func(tx meta.Tx, qs *q.Queries) error {
		depth, err := s.heldDepth(ctx, tx, qs, repoID)
		if err != nil {
			return err
		}
		rs, err := qs.RpmTrashedPackage(ctx, q.RpmTrashedPackageParams{RepoID: repoID, ItemID: itemID})
		if err != nil || len(rs) == 0 {
			return err
		}
		out = rowOf(q.RpmPackageRow(rs[0]))
		out.Root, _, found = build.RootOf(out.Path, int(depth))
		if !found {
			return fmt.Errorf("rpm: %s lies above the folder depth %d", out.Path, depth)
		}
		return nil
	})
	return out, found, err
}

// Drop implements the port.
func (s *Store) Drop(ctx context.Context, tx meta.Tx, repoID int64, itemIDs []int64) error {
	if len(itemIDs) == 0 {
		return nil
	}
	return s.changing(ctx, tx, repoID, func(tx meta.Tx, qs *q.Queries) error {
		ownOf(tx).dropped[repoID] = true
		return qs.RpmDropPackages(ctx, q.RpmDropPackagesParams{RepoID: repoID, ItemIds: itemIDs})
	})
}

// VersionFiles implements the port.
func (s *Store) VersionFiles(ctx context.Context, tx meta.Tx, versionID int64) (live, trashed int, err error) {
	err = s.run(ctx, tx, func(qs *q.Queries) error {
		r, err := qs.RpmVersionFiles(ctx, versionID)
		live, trashed = int(r.Live), int(r.Trashed)
		return err
	})
	return live, trashed, err
}

// StoredVersions implements the port.
func (s *Store) StoredVersions(ctx context.Context, repoID int64, name string, limit int) ([]string, error) {
	var out []string
	err := s.run(ctx, nil, func(qs *q.Queries) (err error) {
		out, err = qs.RpmStoredVersions(ctx, q.RpmStoredVersionsParams{RepoID: repoID, Name: name, MaxRows: int64(max(limit, 0))})
		return err
	})
	return out, err
}

// Describe implements the port.
func (s *Store) Describe(ctx context.Context, versionIDs []int64) ([]rows.Package, error) {
	var out []rows.Package
	err := s.run(ctx, nil, func(qs *q.Queries) error {
		rs, err := qs.RpmDescribe(ctx, versionIDs)
		for _, r := range rs {
			p := rows.Package{
				ItemID: r.ItemID, VersionID: r.VersionID, Path: r.Path, Root: r.Root, Arch: r.Arch, Source: r.Source, Size: r.Size, State: rows.StateLive,
			}
			copy(p.SHA256[:], r.Sha256)
			out = append(out, p)
		}
		return err
	})
	return out, err
}

// Frames implements the port.
func (s *Store) Frames(ctx context.Context, itemIDs []int64, other bool) (map[int64]rows.Frames, error) {
	out := make(map[int64]rows.Frames, len(itemIDs))
	err := s.run(ctx, nil, func(qs *q.Queries) error {
		rs, err := qs.RpmDescribeFrames(ctx, q.RpmDescribeFramesParams{Other: other, ItemIds: itemIDs})
		for _, r := range rs {
			out[r.ItemID] = rows.Frames{Primary: r.PrimaryXml, Other: r.OtherXml}
		}
		return err
	})
	return out, err
}

// ScriptNames implements the port.
func (s *Store) ScriptNames(ctx context.Context, versionIDs []int64) (map[int64][]string, error) {
	var out map[int64][]string
	err := s.run(ctx, nil, func(qs *q.Queries) (err error) {
		out, err = scripts.Names(ctx, qs, rpmfile.ScriptOrder(), versionIDs)
		return err
	})
	return out, err
}

// ScriptFiles implements the port.
func (s *Store) ScriptFiles(ctx context.Context, repoID int64, name, version string) ([]rows.ScriptFile, error) {
	var out []rows.ScriptFile
	err := s.run(ctx, nil, func(qs *q.Queries) error {
		rs, err := qs.RpmScriptFiles(ctx, q.RpmScriptFilesParams{RepoID: repoID, Package: name, Version: version})
		for _, r := range rs {
			out = append(out, rows.ScriptFile{Path: r.Path, Arch: r.Arch, Source: r.Source, NoScripts: r.NoScripts})
		}
		return err
	})
	return out, err
}

// PublicKeys returns what signing-key.asc and every repomd.xml.key serve (R-RPM-006): the custody's armoured block of the primary and,
// while one exists, the next key, and its SHA-256. A store without a custody serves none.
func (s *Store) PublicKeys(ctx context.Context, repoID int64) ([]byte, [32]byte, error) {
	if s.o.Keys == nil {
		return nil, [32]byte{}, errs.E(errs.Internal, errs.CodeInternal, "rpm: the data port reads the signing keys from a custody it was not given")
	}
	return s.o.Keys.PublicBlock(ctx, repoID)
}

// KeysChanged is the format's part of a change of a repository's keys, the custody's hook (repokeys.Format.Changed): it raises
// change_seq of every root, so the next build signs with the keys now in force and repomd.xml.key serves them (R-RPM-007, R-RPM-008),
// and enqueues that build without delay where the queue runs; a restore's replay raises the sequences only.
func (s *Store) KeysChanged(ctx context.Context, tx meta.Tx, repoID int64) error {
	qs, err := txQueries(tx)
	if err != nil {
		return err
	}
	if err := qs.RpmRaiseChangeSeq(ctx, repoID); err != nil {
		return err
	}
	return indexjob.Enqueue(ctx, tx, s.o.Jobs, IndexJobKind, repoID, 0)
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
		// The package is the unit its files' events name, so that the audit log shows a version's files of several architectures and
		// roots as one row (R-OPS-056).
		Format: "rpm", Unit: in.Name,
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
		return audit.Actor{Kind: "system", Name: "rpm"}
	}
	return audit.Actor{Kind: "user", ID: id}
}
