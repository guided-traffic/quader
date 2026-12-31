package rubygems

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"maps"
	"slices"
	"strings"
	"time"

	"github.com/guided-traffic/quader/internal/backup/tables"
	"github.com/guided-traffic/quader/internal/blob"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formatdata/indexjob"
	"github.com/guided-traffic/quader/internal/formats/rubygems/rows"
	"github.com/guided-traffic/quader/internal/jobs"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
	"github.com/guided-traffic/quader/internal/repository"
)

// The built index of a virtual repository and of a remote with delivery rules (formats/rubygems.md R-GEMS-020): the rows of
// rubygems_builds and rubygems_build_files (migrations 00317 and 00417) and rubygems_build_names (migration 00379), the blobs they name, and the job
// rubygems-index that writes them; who asks for a build is enqueue.go's. The job's handler is the composition root's (internal/app/wire_rubygems_index.go): it reads the repository through the repository model and
// builds through the format's code (internal/formats/rubygems/build.go); this file holds the queue's side and the rows.
//
// A build is transient (R-BAK-004): a restore brings back no row, and the next request builds again from the members.
func init() {
	tables.Register("rubygems_builds", tables.Transient, tables.Options{})
	tables.Register("rubygems_build_files", tables.Transient, tables.Options{})
	tables.Register("rubygems_build_names", tables.Transient, tables.Options{})
}

// IndexJobKind is the kind of every job of a repository's built index (queue index, coalesce, key "index:<repository id>", the key
// R-REPO-016 uses for a reindex): the build a change or a request asks for, which reads what each member appended, and the reindex, which
// rewrites the build whole. Its arguments are indexjob.Args: Full (implied by Reindex) asks for the whole rewrite.
const IndexJobKind = "rubygems-index"

// IndexKind declares rubygems-index on the shared frame (indexjob.DeclareKind), which the composition root registers with its handler: a
// format's data port enqueues it, also over the queue of a restore's replay, which writes only declared kinds (jobs.DeclaredQueue,
// Q-ARCH-1513).
var IndexKind = indexjob.DeclareKind(IndexJobKind)

// Jobs enqueues a job in the caller's transaction and finds the one that runs under a key; *jobs.Queue implements it.
type Jobs interface{ indexjob.Queue }

// BuildBlobs stores a build's files; *blob.Store implements it.
type BuildBlobs interface {
	Ingest(ctx context.Context, body io.Reader, o blob.IngestOptions) (*blob.Spooled, error)
	CommitAll(ctx context.Context, sps []*blob.Spooled, link blob.LinkFunc) ([]blob.CommitResult, error)
}

// Builds is what the data port needs for the built index: the queue the changes and the requests enqueue the builds in, the blob store the builds go to,
// and rubygems.virtual_index_interval. A process without them (the restore's) enqueues and stores no build.
type Builds struct {
	Jobs     Jobs
	Blobs    BuildBlobs
	Interval time.Duration
}

// BindBuilds sets what the built index needs. The composition root calls it once, before the port serves.
func (s *Store) BindBuilds(b Builds) { s.b = b }

// Build implements the port.
func (s *Store) Build(ctx context.Context, repoID int64) (rows.Build, bool, error) {
	var b rows.Build
	found := false
	err := s.run(ctx, nil, func(qs *q.Queries) error {
		b, found = rows.Build{}, false
		rs, err := qs.RubyGemsBuild(ctx, repoID)
		if err != nil || len(rs) == 0 {
			return err
		}
		r := rs[0]
		found = true
		b = rows.Build{
			RepoID: repoID, Fingerprint: r.Fingerprint, Config: r.Config, Members: r.Members, Failed: r.FailedFingerprint, Failure: r.Failure,
			Files: map[string]rows.Blob{},
		}
		if r.BuiltAt.Valid && r.CreatedAt.Valid {
			b.BuiltAt, b.CreatedAt = r.BuiltAt.Time, r.CreatedAt.Time
		}
		if err := json.Unmarshal([]byte(r.Cursors), &b.Cursors); err != nil {
			return errs.E(errs.Internal, errs.CodeInternal, "rubygems: the cursors of a build do not read", errs.WithCause(err))
		}
		fs, err := qs.RubyGemsBuildFiles(ctx, repoID)
		for _, f := range fs {
			b.Files[f.File] = rows.Blob{SHA256: [32]byte(f.BlobSha256), Size: f.Size}
		}
		return err
	})
	return b, found, err
}

// buildNamesBatch is how many names of a build one statement writes, so that none grows with the build (rubygems.org lists 190,000
// names).
const buildNamesBatch = 10_000

// putBuildNames writes the members of the names a run changed, in the batches of buildNamesBatch in the names' order.
func putBuildNames(ctx context.Context, qs *q.Queries, repoID int64, ns rows.NameMembers) error {
	if ns.Whole {
		if err := qs.RubyGemsDropBuildNames(ctx, repoID); err != nil {
			return err
		}
	}
	for names := range slices.Chunk(slices.Sorted(maps.Keys(ns.Members)), buildNamesBatch) {
		put := q.RubyGemsPutBuildNamesParams{RepoID: repoID}
		var gone []string
		for _, n := range names {
			if m := ns.Members[n]; m != 0 {
				put.Names, put.Members = append(put.Names, n), append(put.Members, m)
			} else {
				gone = append(gone, n)
			}
		}
		if len(put.Names) > 0 {
			if err := qs.RubyGemsPutBuildNames(ctx, put); err != nil {
				return err
			}
		}
		if len(gone) > 0 {
			if err := qs.RubyGemsRemoveBuildNames(ctx, q.RubyGemsRemoveBuildNamesParams{RepoID: repoID, Names: gone}); err != nil {
				return err
			}
		}
	}
	return nil
}

// BuildMember implements the port.
func (s *Store) BuildMember(ctx context.Context, repoID int64, name string) (int64, bool, error) {
	var ms []int64
	err := s.run(ctx, nil, func(qs *q.Queries) (err error) {
		ms, err = qs.RubyGemsBuildNameMember(ctx, q.RubyGemsBuildNameMemberParams{RepoID: repoID, Name: name})
		return err
	})
	if err != nil || len(ms) == 0 {
		return 0, false, err
	}
	return ms[0], true, nil
}

// PutBuild implements the port: each file's bytes go to the blob store as they are read, and the build's row, its files' rows, which
// name them, and its names' members are written in one commit, so a build is stored whole or not at all.
func (s *Store) PutBuild(ctx context.Context, b rows.Build, files map[string]io.Reader, ns rows.NameMembers) error {
	if s.b.Blobs == nil {
		return errs.E(errs.Internal, errs.CodeInternal, "rubygems: the data port stores no build without the blob store")
	}
	names := make([]string, 0, len(files))
	for n := range files {
		names = append(names, n)
	}
	slices.Sort(names)
	sps := make([]*blob.Spooled, 0, len(names))
	defer func() {
		for _, sp := range sps {
			_ = sp.Close()
		}
	}()
	for _, n := range names {
		sp, err := s.b.Blobs.Ingest(ctx, files[n], blob.IngestOptions{ContentLength: -1})
		if err != nil {
			return err
		}
		sps = append(sps, sp)
	}
	cursors, err := json.Marshal(b.Cursors)
	if err != nil {
		return errs.E(errs.Internal, errs.CodeInternal, "", errs.WithCause(err))
	}
	if b.Cursors == nil {
		cursors = []byte("[]")
	}
	link := func(ctx context.Context, tx meta.Tx) error {
		return s.run(ctx, tx, func(qs *q.Queries) error {
			if err := qs.RubyGemsPutBuild(ctx, q.RubyGemsPutBuildParams{
				RepoID: b.RepoID, Fingerprint: b.Fingerprint, Config: b.Config, Members: slices.Clone(b.Members),
				CreatedUnix: b.CreatedAt.Unix(), Cursors: cursors, TookMs: max(0, time.Since(b.Started).Milliseconds()),
			}); err != nil {
				return err
			}
			for i, n := range names {
				if err := qs.RubyGemsPutBuildFile(ctx, q.RubyGemsPutBuildFileParams{
					RepoID: b.RepoID, File: n, BlobSha256: sps[i].SHA256.Bytes(), Size: sps[i].Size,
				}); err != nil {
					return err
				}
			}
			return putBuildNames(ctx, qs, b.RepoID, ns)
		})
	}
	if len(sps) == 0 {
		// A run that changed no file moves the cursors and the time alone.
		return s.o.DB.InTx(ctx, func(tx meta.Tx) error { return link(ctx, tx) })
	}
	_, err = s.b.Blobs.CommitAll(ctx, sps, link)
	return err
}

// FailBuild implements the port.
func (s *Store) FailBuild(ctx context.Context, repoID int64, fingerprint, reason string) error {
	return s.run(ctx, nil, func(qs *q.Queries) error {
		return qs.RubyGemsFailBuild(ctx, q.RubyGemsFailBuildParams{RepoID: repoID, Fingerprint: fingerprint, Failure: reason})
	})
}

// ReindexKind is the kind of every job of a RubyGems repository's built index, the requested builds and the reindex (R-REPO-016). It
// implements api/v1.Reindexer.
func (s *Store) ReindexKind() string { return IndexJobKind }

// KeepsIndex reports that a virtual RubyGems repository and a remote with delivery rules keep a built index of their own (R-GEMS-020),
// which their reindex rewrites whole (R-REPO-016, Q-REPO-681). A local repository's index is rendered from its rows at each request
// (R-GEMS-005) and a remote without rules serves its stored upstream index: neither has a reindex. It implements api/v1.OwnIndexer.
func (s *Store) KeepsIndex(r *repository.Repository) bool {
	return r.Class == repository.Virtual || (r.Class == repository.Remote && r.Delivery() != nil)
}

// Reindex enqueues the whole rewrite of the build the reindex endpoint asks for on the shared frame (indexjob.Reindex, R-REPO-016,
// Q-ARCH-384), in the caller's transaction: a build that waits is upgraded to it and moved to now.
func (s *Store) Reindex(ctx context.Context, tx meta.Tx, repoID int64, by string) (job jobs.Job, conflict bool, err error) {
	if s.b.Jobs == nil {
		return jobs.Job{}, false, errs.E(errs.Unavailable, errs.CodeUnavailable, "The reindex of a RubyGems repository is not available on this replica.")
	}
	return indexjob.Reindex(ctx, tx, s.b.Jobs, IndexJobKind, repoID, by)
}

// ClaimsFingerprint implements the port.
func (s *Store) ClaimsFingerprint(ctx context.Context, repos []int64) (string, error) {
	var out string
	err := s.run(ctx, nil, func(qs *q.Queries) (err error) {
		out, err = qs.RubyGemsClaimsFingerprint(ctx, repos)
		return err
	})
	return out, err
}

// StoredBlob implements the port: the blob of the document a remote stores at path, unread.
func (s *Store) StoredBlob(ctx context.Context, repoID int64, path string) (rows.Blob, bool, error) {
	var r q.RubyGemsStoredDocumentRow
	err := s.run(ctx, nil, func(qs *q.Queries) (err error) {
		r, err = qs.RubyGemsStoredDocument(ctx, q.RubyGemsStoredDocumentParams{RepoID: repoID, Path: path})
		return err
	})
	switch {
	case postgres.IsNoRows(err):
		return rows.Blob{}, false, nil
	case err != nil:
		return rows.Blob{}, false, err
	case len(r.BlobSha256) != 32:
		return rows.Blob{}, false, nil
	}
	return rows.Blob{SHA256: [32]byte(r.BlobSha256), Size: r.Size}, true, nil
}

// OpenBlob implements the port: n bytes of a stored blob from off, the whole blob verified against its digest.
func (s *Store) OpenBlob(ctx context.Context, b rows.Blob, off, n int64) (io.ReadCloser, error) {
	if s.o.Blobs == nil {
		return nil, errs.E(errs.Internal, errs.CodeInternal, "rubygems: the data port reads no blob without the blob store")
	}
	if off < 0 || n < 0 || off+n > b.Size {
		return nil, errors.New("rubygems: a range outside the blob")
	}
	if n == 0 {
		// An object store refuses an empty range (416); a cursor at a file's end asks for one.
		return io.NopCloser(strings.NewReader("")), nil
	}
	if off == 0 && n == b.Size {
		return s.o.Blobs.Open(ctx, b.SHA256, b.Size)
	}
	return s.o.Blobs.OpenRange(ctx, b.SHA256, b.Size, off, n)
}
