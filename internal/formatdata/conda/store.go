// Package conda is the data port of the conda format (Q-ARCH-193, formats/conda.md R-CONDA-005, R-CONDA-008 to R-CONDA-011): the
// statements on conda_records, conda_shards and conda_index_revisions (internal/meta/postgres/queries/conda.sql, migration 00298) behind
// the Store interface that internal/formats/conda declares, and the event package.published of an upload. The format runs no SQL; this
// package holds it, and the composition root binds one value per replica. The values that cross it are those of
// internal/formats/conda/rows, a leaf.
package conda

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"io"
	"slices"
	"time"

	"github.com/guided-traffic/quader/internal/audit"
	"github.com/guided-traffic/quader/internal/backup/tables"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats/conda/rows"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
)

// The tables are data (R-BAK-004): a restore brings back the package files' records with their items, the shards a client may still
// ask for by hash, and the revision, which a restore raises as every revision column.
//
// A table registered twice panics at start-up, so the registration lives here and nowhere else. This package is linked by the
// composition root and by cmd/quader/registry.go, which `quader migrate` needs to check the migrated schema against the registry.
func init() {
	tables.Register("conda_records", tables.Data, tables.Options{})
	tables.Register("conda_shards", tables.Data, tables.Options{})
	tables.Register("conda_index_revisions", tables.Data, tables.Options{})
	meta.RegisterRevisionColumn("conda_index_revisions", "revision")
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
	// Blobs reads a remote's stored indexes for the shadowing check (formats/conda.md R-CONDA-016); nil reads none.
	Blobs BlobReader
	// Ranges reads the link scripts of a stored .conda (R-CONDA-11570); nil reads none.
	Ranges BlobRanges
	// PageRows and PageBytes bound one page of a classic index's records (ClassicPage), and PageRows one of the caller's filter
	// (ListingPage); 0 is the default of each.
	PageRows, PageBytes int64
}

// BlobReader opens a stored blob whole, verified against its digest as it is read.
type BlobReader interface {
	Open(ctx context.Context, sha256 [32]byte, size int64) (io.ReadCloser, error)
}

// BlobRanges reads a stored blob by ranges.
type BlobRanges interface {
	ReaderAt(ctx context.Context, sha256 []byte, size int64) io.ReaderAt
}

// Store implements the data port of the format.
type Store struct {
	o Options
	// b is what the built classic index needs (BindBuilds).
	b Builds
}

// New creates the store.
func New(o Options) (*Store, error) {
	if o.DB == nil {
		return nil, errs.E(errs.Internal, errs.CodeInternal, "conda: the data port needs a database")
	}
	return &Store{o: o}, nil
}

var errForeignTx = errors.New("conda: the transaction is not one of internal/meta/postgres")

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

// us is a time in microseconds since the epoch, as the queries take it: the database's own resolution, and no driver type in the port.
func us(t time.Time) int64 { return t.UnixMicro() }

func digest(b []byte) (out [32]byte) {
	copy(out[:], b)
	return out
}

func record(itemID, repoID int64, subdir, file, name, version, build string, buildNumber int64, sum, rec []byte, state string) rows.Record {
	return rows.Record{
		ItemID: itemID, RepoID: repoID, Subdir: subdir, File: file, Name: name, Version: version, Build: build, BuildNumber: buildNumber,
		SHA256: digest(sum), JSON: rec, State: state,
	}
}

// Record implements the port.
func (s *Store) Record(ctx context.Context, tx meta.Tx, repoID int64, subdir, file string) (rows.Record, bool, error) {
	var out rows.Record
	var found bool
	err := s.run(ctx, tx, func(qs *q.Queries) error {
		out, found = rows.Record{}, false
		rs, err := qs.CondaRecord(ctx, q.CondaRecordParams{RepoID: repoID, Subdir: subdir, File: file})
		if err != nil || len(rs) == 0 {
			return err
		}
		r := rs[0]
		out = record(r.ItemID, r.RepoID, r.Subdir, r.File, r.Name, r.Version, r.Build, r.BuildNumber, r.Sha256, r.Record, r.State)
		found = true
		return nil
	})
	return out, found, err
}

// PutRecord implements the port.
func (s *Store) PutRecord(ctx context.Context, tx meta.Tx, r rows.Record) error {
	arg := q.CondaPutRecordParams{
		ItemID: r.ItemID, RepoID: r.RepoID, Subdir: r.Subdir, File: r.File, Name: r.Name, Version: r.Version, Build: r.Build,
		BuildNumber: r.BuildNumber, Sha256: r.SHA256[:], Record: r.JSON, Facts: r.Facts,
	}
	return s.run(ctx, tx, func(qs *q.Queries) error { return qs.CondaPutRecord(ctx, arg) })
}

// CopyRecords implements the port.
func (s *Store) CopyRecords(ctx context.Context, tx meta.Tx, from, to int64, files []rows.Copied) (missing []rows.Copied, err error) {
	arg := q.CondaCopyRecordsParams{SourceRepoID: from, TargetRepoID: to}
	for i := range files {
		c := &files[i]
		arg.SourceItems, arg.TargetItems = append(arg.SourceItems, c.Source), append(arg.TargetItems, c.Target)
		arg.Subdirs, arg.Files, arg.Sha256s = append(arg.Subdirs, c.Subdir), append(arg.Files, c.File), append(arg.Sha256s, c.SHA256[:])
	}
	var recorded []int64
	err = s.run(ctx, tx, func(qs *q.Queries) (err error) {
		recorded, err = qs.CondaCopyRecords(ctx, arg)
		return err
	})
	if err != nil {
		return nil, err
	}
	return slices.DeleteFunc(slices.Clone(files), func(c rows.Copied) bool { return slices.Contains(recorded, c.Target) }), nil
}

// CopiedRecords implements the port.
func (s *Store) CopiedRecords(ctx context.Context, tx meta.Tx, repoID int64, items []int64) (map[int64][]byte, error) {
	var out map[int64][]byte
	err := s.run(ctx, tx, func(qs *q.Queries) error {
		rs, err := qs.CondaCopiedRecords(ctx, q.CondaCopiedRecordsParams{ItemIds: items, RepoID: repoID})
		out = make(map[int64][]byte, len(rs))
		for _, r := range rs {
			out[r.ItemID] = r.Record
		}
		return err
	})
	return out, err
}

func (s *Store) setState(ctx context.Context, tx meta.Tx, repoID, itemID int64, state string) (rows.Record, bool, error) {
	var rs []q.CondaSetStateRow
	err := s.run(ctx, tx, func(qs *q.Queries) (err error) {
		rs, err = qs.CondaSetState(ctx, q.CondaSetStateParams{State: state, RepoID: repoID, ItemID: itemID})
		return err
	})
	if err != nil || len(rs) == 0 {
		return rows.Record{}, false, err
	}
	r := rs[0]
	return record(r.ItemID, r.RepoID, r.Subdir, r.File, r.Name, r.Version, r.Build, r.BuildNumber, r.Sha256, r.Record, r.State), true, nil
}

// TrashRecord implements the port.
func (s *Store) TrashRecord(ctx context.Context, tx meta.Tx, repoID, itemID int64) (rows.Record, bool, error) {
	return s.setState(ctx, tx, repoID, itemID, rows.StateTrashed)
}

// RestoreRecord implements the port.
func (s *Store) RestoreRecord(ctx context.Context, tx meta.Tx, repoID, itemID int64) (rows.Record, bool, error) {
	return s.setState(ctx, tx, repoID, itemID, rows.StateLive)
}

// RemoveRecords implements the port.
func (s *Store) RemoveRecords(ctx context.Context, tx meta.Tx, repoID int64, itemIDs []int64) error {
	if len(itemIDs) == 0 {
		return nil
	}
	return s.run(ctx, tx, func(qs *q.Queries) error {
		return qs.CondaRemoveRecords(ctx, q.CondaRemoveRecordsParams{RepoID: repoID, ItemIds: itemIDs})
	})
}

// Files implements the port.
func (s *Store) Files(ctx context.Context, tx meta.Tx, repoID int64, name, version string) (live, trashed int, err error) {
	err = s.run(ctx, tx, func(qs *q.Queries) error {
		r, err := qs.CondaFiles(ctx, q.CondaFilesParams{RepoID: repoID, Name: name, Version: version})
		live, trashed = int(r.Live), int(r.Trashed)
		return err
	})
	return live, trashed, err
}

// NameRecords implements the port.
func (s *Store) NameRecords(ctx context.Context, tx meta.Tx, repoID int64, subdir, name string) ([]rows.Record, error) {
	var out []rows.Record
	err := s.run(ctx, tx, func(qs *q.Queries) error {
		rs, err := qs.CondaNameRecords(ctx, q.CondaNameRecordsParams{RepoID: repoID, Subdir: subdir, Name: name})
		out = make([]rows.Record, 0, len(rs))
		for _, r := range rs {
			out = append(out, record(r.ItemID, r.RepoID, r.Subdir, r.File, r.Name, r.Version, r.Build, r.BuildNumber, r.Sha256, r.Record, r.State))
		}
		return err
	})
	return out, err
}

// NameSize implements the port.
func (s *Store) NameSize(ctx context.Context, tx meta.Tx, repoID int64, subdir, name string) (files, bytes int64, err error) {
	err = s.run(ctx, tx, func(qs *q.Queries) error {
		r, err := qs.CondaNameSize(ctx, q.CondaNameSizeParams{RepoID: repoID, Subdir: subdir, Name: name})
		files, bytes = r.Files, r.Bytes
		return err
	})
	return files, bytes, err
}

// RaiseRevision implements the port.
func (s *Store) RaiseRevision(ctx context.Context, tx meta.Tx, repoID int64) (rows.Revision, error) {
	var out rows.Revision
	err := s.run(ctx, tx, func(qs *q.Queries) error {
		r, err := qs.CondaRaiseRevision(ctx, repoID)
		out = rows.Revision{Revision: r.Revision, ChangedAt: r.ChangedAt.Time}
		return err
	})
	return out, err
}

// BeforeRevision implements the port.
func (s *Store) BeforeRevision(tx meta.Tx, fn func(ctx context.Context, tx meta.Tx) error) {
	tx.BeforeAt(meta.StageRepositoryRows, fn)
}

// Revision implements the port.
func (s *Store) Revision(ctx context.Context, repoID int64) (rows.Revision, error) {
	var rs []q.CondaRevisionRow
	err := s.run(ctx, nil, func(qs *q.Queries) (err error) {
		rs, err = qs.CondaRevision(ctx, repoID)
		return err
	})
	if err != nil || len(rs) == 0 {
		return rows.Revision{}, err
	}
	return rows.Revision{Revision: rs[0].Revision, ChangedAt: rs[0].ChangedAt.Time}, nil
}

// PutShard implements the port.
func (s *Store) PutShard(ctx context.Context, tx meta.Tx, sh rows.Shard, at time.Time) error {
	return s.run(ctx, tx, func(qs *q.Queries) error {
		err := qs.CondaReplaceShard(ctx, q.CondaReplaceShardParams{AtUs: us(at), RepoID: sh.RepoID, Subdir: sh.Subdir, Name: sh.Name, Keep: sh.SHA256[:]})
		if err != nil {
			return err
		}
		return qs.CondaPutShard(ctx, q.CondaPutShardParams{
			RepoID: sh.RepoID, Subdir: sh.Subdir, Sha256: sh.SHA256[:], Name: sh.Name, Body: sh.Body, AtUs: us(at),
		})
	})
}

// DropShard implements the port.
func (s *Store) DropShard(ctx context.Context, tx meta.Tx, repoID int64, subdir, name string, at time.Time) error {
	return s.run(ctx, tx, func(qs *q.Queries) error {
		return qs.CondaReplaceShard(ctx, q.CondaReplaceShardParams{AtUs: us(at), RepoID: repoID, Subdir: subdir, Name: name, Keep: []byte{}})
	})
}

// PruneShards implements the port.
func (s *Store) PruneShards(ctx context.Context, tx meta.Tx, repoID int64, before time.Time) (int64, error) {
	var n int64
	err := s.run(ctx, tx, func(qs *q.Queries) (err error) {
		n, err = qs.CondaPruneShards(ctx, q.CondaPruneShardsParams{RepoID: repoID, BeforeUs: us(before)})
		return err
	})
	return n, err
}

// Shard implements the port.
func (s *Store) Shard(ctx context.Context, repoID int64, subdir string, sum [32]byte, since time.Time) (rows.Shard, bool, error) {
	var rs []q.CondaShardRow
	err := s.run(ctx, nil, func(qs *q.Queries) (err error) {
		rs, err = qs.CondaShard(ctx, q.CondaShardParams{RepoID: repoID, Subdir: subdir, Sha256: sum[:], SinceUs: us(since)})
		return err
	})
	if err != nil || len(rs) == 0 {
		return rows.Shard{}, false, err
	}
	r := rs[0]
	return rows.Shard{RepoID: repoID, Subdir: subdir, Name: r.Name, SHA256: digest(r.Sha256), Body: r.Body}, true, nil
}

// ShardIndex implements the port: one statement, so the shards and their revision are one snapshot.
func (s *Store) ShardIndex(ctx context.Context, repoID int64, subdir string, begin func(rows.Revision) error, entry func(rows.ShardEntry) error) error {
	var rs []q.CondaShardIndexRow
	err := s.run(ctx, nil, func(qs *q.Queries) (err error) {
		rs, err = qs.CondaShardIndex(ctx, q.CondaShardIndexParams{RepoID: repoID, Subdir: subdir})
		return err
	})
	if err != nil {
		return err
	}
	if len(rs) == 0 {
		return begin(rows.Revision{})
	}
	if err := begin(rows.Revision{Revision: rs[0].Revision, ChangedAt: rs[0].ChangedAt.Time}); err != nil {
		return err
	}
	for _, r := range rs {
		if !r.Name.Valid {
			continue // a revision without a current shard in the subdir
		}
		if err := entry(rows.ShardEntry{Name: r.Name.String, SHA256: digest(r.Sha256)}); err != nil {
			return err
		}
	}
	return nil
}

// ListingPage implements the port: one statement in a transaction of its own, which has ended when the page is returned.
func (s *Store) ListingPage(ctx context.Context, repoID int64, subdir, afterName, afterFile string, limit int) (rows.ListingPage, error) {
	maxRows := min(int64(limit), cmp.Or(s.o.PageRows, int64(limit)))
	var out rows.ListingPage
	err := s.run(ctx, nil, func(qs *q.Queries) error {
		rs, err := qs.CondaListingPage(ctx, q.CondaListingPageParams{
			RepoID: repoID, Subdir: subdir, AfterName: afterName, AfterFile: afterFile, MaxRows: maxRows,
		})
		out = rows.ListingPage{Files: make([]rows.Listed, 0, len(rs)), More: int64(len(rs)) == maxRows}
		for _, r := range rs {
			out.Files = append(out.Files, rows.Listed{Name: r.Name, File: r.File, WrittenAt: r.WrittenAt.Time})
		}
		return err
	})
	return out, err
}

// The default bounds of one page of a classic index's records: what a render holds of the rows at a time.
const (
	classicPageRows  = 1000
	classicPageBytes = 1 << 20
)

// ClassicPage implements the port: one statement in a transaction of its own, which has ended when the page is returned.
func (s *Store) ClassicPage(ctx context.Context, repoID int64, subdir string, conda bool, after string) (rows.ClassicPage, error) {
	maxRows, maxBytes := cmp.Or(s.o.PageRows, classicPageRows), cmp.Or(s.o.PageBytes, classicPageBytes)
	var rs []q.CondaClassicPageRow
	err := s.run(ctx, nil, func(qs *q.Queries) (err error) {
		rs, err = qs.CondaClassicPage(ctx, q.CondaClassicPageParams{
			RepoID: repoID, Subdir: subdir, Conda: conda, After: after, MaxRows: maxRows, MaxBytes: maxBytes,
		})
		return err
	})
	if err != nil || len(rs) == 0 {
		return rows.ClassicPage{}, err
	}
	out := rows.ClassicPage{Revision: rows.Revision{Revision: rs[0].Revision, ChangedAt: rs[0].ChangedAt.Time}}
	if !rs[0].File.Valid {
		return out, nil // a revision without a record after the name
	}
	out.Records = make([]rows.Classic, len(rs))
	for i, r := range rs {
		out.Records[i] = rows.Classic{Name: r.Name.String, File: r.File.String, JSON: r.Record}
	}
	out.More = int64(len(rs)) == maxRows || int64(len(rs)) < rs[0].Found
	return out, nil
}

// StoredVersions implements the port.
func (s *Store) StoredVersions(ctx context.Context, repoID int64, name string, limit int) ([]string, error) {
	var out []string
	err := s.run(ctx, nil, func(qs *q.Queries) (err error) {
		out, err = qs.CondaStoredVersions(ctx, q.CondaStoredVersionsParams{RepoID: repoID, Name: name, MaxRows: int64(max(limit, 0))})
		return err
	})
	return out, err
}

// RecordPublished writes package.published of an uploaded or a copied package file, with the guards of a first version (audit.PublishGuards: the
// auto claim's outcome, an undetermined shadowing check), and repository.remote_package_shadowed when the version shadows a remote
// member's package on the strength of manage (R-REPO-048), in the transaction of the write.
func (s *Store) RecordPublished(ctx context.Context, tx meta.Tx, in rows.Published) error {
	if s.o.Recorder == nil {
		return nil
	}
	details := audit.Published{
		Package: in.Name, Version: in.Version, Files: []audit.PublishedFile{audit.File(in.Path, in.SHA256, in.Size)},
		// The package is the unit its files' events name, so that the audit log shows a version's files of several subdirs and builds
		// as one row (R-OPS-056).
		Format: "conda", Unit: in.Name, CopiedFrom: in.CopiedFrom,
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
		return audit.Actor{Kind: "system", Name: "conda"}
	}
	return audit.Actor{Kind: "user", ID: id}
}

// RemoteIndexes implements the remote part of the port (R-CONDA-016): the shard indexes and classic indexes a remote stores, by path.
func (s *Store) RemoteIndexes(ctx context.Context, repoID int64) ([]rows.StoredDocument, error) {
	var got []q.CondaRemoteIndexesRow
	err := s.run(ctx, nil, func(qs *q.Queries) (err error) {
		got, err = qs.CondaRemoteIndexes(ctx, repoID)
		return err
	})
	if err != nil {
		return nil, err
	}
	out := make([]rows.StoredDocument, 0, len(got))
	for _, r := range got {
		if len(r.BlobSha256) != 32 {
			continue
		}
		d := rows.StoredDocument{Path: r.Path, Size: r.Size, Lost: r.Lost}
		copy(d.SHA256[:], r.BlobSha256)
		out = append(out, d)
	}
	return out, nil
}

// OpenDocument implements the remote part of the port: a stored index as it is stored, verified against its digest as it is read.
func (s *Store) OpenDocument(ctx context.Context, d rows.StoredDocument) (io.ReadCloser, error) {
	if s.o.Blobs == nil {
		return nil, errs.E(errs.Internal, errs.CodeInternal, "conda: the data port reads no stored document without the blob store")
	}
	return s.o.Blobs.Open(ctx, d.SHA256, d.Size)
}
