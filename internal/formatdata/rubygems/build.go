package rubygems

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/guided-traffic/quader/internal/backup/tables"
	"github.com/guided-traffic/quader/internal/blob"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats/rubygems/rows"
	"github.com/guided-traffic/quader/internal/jobs"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
)

// The built index of a virtual repository and of a remote with delivery rules (formats/rubygems.md R-GEMS-020): the rows of
// rubygems_builds and rubygems_build_files (migration 00317), the blobs they name, and the job rubygems-index that writes them. The job's
// handler is the composition root's (internal/app/wire_rubygems_index.go): it reads the repository through the repository model and
// builds through the format's code (internal/formats/rubygems/build.go); this file holds the queue's side and the rows.
//
// A build is transient (R-BAK-004): a restore brings back no row, and the next request builds again from the members.
func init() {
	tables.Register("rubygems_builds", tables.Transient, tables.Options{})
	tables.Register("rubygems_build_files", tables.Transient, tables.Options{})
}

// IndexJobKind is the kind of the job that builds a repository's index (queue index, coalesce, key "index:<repository id>").
const IndexJobKind = "rubygems-index"

// IndexDedupKey is the dedup key of a repository's index job: "index:<repository id>".
func IndexDedupKey(repoID int64) string { return "index:" + strconv.FormatInt(repoID, 10) }

// indexTimeout bounds one attempt: a build reads what the members appended and writes the files once, holding no transaction meanwhile;
// the bound only stops a run that hangs.
const indexTimeout = 30 * time.Minute

// IndexJobSpec is the kind's registration; handler is the composition root's.
func IndexJobSpec(handler jobs.Handler) jobs.KindSpec {
	return jobs.KindSpec{Queue: "index", DedupMode: jobs.Coalesce, MaxAttempts: 5, Timeout: indexTimeout, Handler: handler}
}

// Jobs enqueues a job in the caller's transaction; *jobs.Queue implements it.
type Jobs interface {
	Enqueue(ctx context.Context, tx meta.Tx, e jobs.EnqueueSpec) (jobs.Result, error)
}

// BuildBlobs stores a build's files; *blob.Store implements it.
type BuildBlobs interface {
	Ingest(ctx context.Context, body io.Reader, o blob.IngestOptions) (*blob.Spooled, error)
	CommitAll(ctx context.Context, sps []*blob.Spooled, link blob.LinkFunc) ([]blob.CommitResult, error)
}

// Builds is what the data port needs for the built index: the queue the requests enqueue the builds in, the blob store the builds go to,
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

// PutBuild implements the port: each file's bytes go to the blob store as they are read, and the build's row and its files' rows name
// them in one commit, so a build is stored whole or not at all.
func (s *Store) PutBuild(ctx context.Context, b rows.Build, files map[string]io.Reader) error {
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
				CreatedUnix: b.CreatedAt.Unix(), Cursors: cursors,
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
			return nil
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

// RequestBuild implements the port: the job of the repository is enqueued, after the delay that keeps rubygems.virtual_index_interval
// since its last build. A job that waits under the key moves to the earlier run time; a running one is not touched, and the new job waits
// behind it. Without a queue it does nothing.
func (s *Store) RequestBuild(ctx context.Context, repoID int64) error {
	if s.b.Jobs == nil {
		return nil
	}
	return s.o.DB.InTx(ctx, func(tx meta.Tx) error {
		qs, err := txQueries(tx)
		if err != nil {
			return err
		}
		delay, err := qs.RubyGemsBuildDelay(ctx, q.RubyGemsBuildDelayParams{IntervalUs: s.b.Interval.Microseconds(), RepoID: repoID})
		if err != nil {
			return err
		}
		_, err = s.b.Jobs.Enqueue(ctx, tx, jobs.EnqueueSpec{
			Kind: IndexJobKind, DedupKey: IndexDedupKey(repoID), Args: struct{}{}, Delay: time.Duration(delay) * time.Microsecond,
			TargetKind: "repository", TargetKey: strconv.FormatInt(repoID, 10),
		})
		return err
	})
}

// ClaimsFingerprint implements the port.
func (s *Store) ClaimsFingerprint(ctx context.Context) (string, error) {
	var out string
	err := s.run(ctx, nil, func(qs *q.Queries) (err error) {
		out, err = qs.RubyGemsClaimsFingerprint(ctx)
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
