package deb

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"path"
	"strconv"
	"strings"
	"time"

	"github.com/guided-traffic/quader/internal/blob/object"
	"github.com/guided-traffic/quader/internal/cluster"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats/deb/debfile"
	"github.com/guided-traffic/quader/internal/formats/deb/rows"
	"github.com/guided-traffic/quader/internal/formats/untrusted"
	"github.com/guided-traffic/quader/internal/jobs"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
	"github.com/guided-traffic/quader/internal/packages"
)

// The description of the package files a remote repository cached (R-DEB-037): the job deb-remote-describe reads the control paragraph
// of every live package file a remote holds of a package and has no row of deb_binaries for, out of the stored file with ranged reads
// (the ar headers and the control archive; the data archive is read by the job deb-contents it queues then, R-DEB-039), and writes the
// row a local file has. The fill of
// a package file queues it in the fill's transaction; the removal of a cached file takes its row in the removal's transaction. The job
// holds no transaction while it reads a blob.

// DescribeJobKind is the job that describes the cached package files of one package of a remote repository (queue index, coalesce, key
// "deb-describe:<repository id>:<package>", see [DescribeKey]).
const DescribeJobKind = "deb-remote-describe"

const (
	describeAttempts = 5
	describeTimeout  = 10 * time.Minute
)

// BlobRanges reads a stored blob with ranged reads, which are not verified against the digest: the control paragraph is display text
// and the stored file was verified against its index when it was fetched (R-DEB-022). The composition root implements it over the blob
// store.
type BlobRanges interface {
	ReaderAt(ctx context.Context, sha256 []byte, size int64) io.ReaderAt
}

// DescribeArgs are the arguments of the job deb-remote-describe.
type DescribeArgs struct {
	RepoID  int64  `json:"repoId"`
	Package string `json:"package"`
}

// DescribeKey is the dedup key of the job of a package of a remote repository.
func DescribeKey(repoID int64, pkg string) string {
	return "deb-describe:" + strconv.FormatInt(repoID, 10) + ":" + pkg
}

// RegisterDescribeJob registers the kind deb-remote-describe in the registry the composition root freezes; a nil handler answers the
// permanent failure of a job this replica cannot run.
func RegisterDescribeJob(r *jobs.Registry, describe jobs.Handler) {
	if describe == nil {
		describe = func(context.Context, *jobs.Run) error {
			return jobs.Permanent(errNotBuilt("the description of a cached file"))
		}
	}
	r.Register(describeKind, describe)
}

// describeKind declares DescribeJobKind: a format's data port enqueues it, also over the queue of a restore's replay, which writes only
// declared kinds (jobs.DeclaredQueue, Q-ARCH-1513).
var describeKind = jobs.DeclareKind(DescribeJobKind, jobs.KindSpec{Queue: "index", DedupMode: jobs.Coalesce, MaxAttempts: describeAttempts, Timeout: describeTimeout})

// DescribeHandler is the handler of deb-remote-describe over the data port.
func DescribeHandler(s *Store) jobs.Handler {
	return func(ctx context.Context, run *jobs.Run) error {
		var a DescribeArgs
		if err := json.Unmarshal(run.Args, &a); err != nil {
			return jobs.Permanent(fmt.Errorf("deb-remote-describe: the arguments do not read: %w", err))
		}
		return s.DescribeCached(ctx, a.RepoID, a.Package)
	}
}

// QueueDescribe queues the job deb-remote-describe of a package of a remote repository in the transaction tx (R-DEB-037). A data port
// without a queue queues nothing.
func (s remoteStore) QueueDescribe(ctx context.Context, tx meta.Tx, repoID int64, pkg string) error {
	if s.o.Jobs == nil {
		return nil
	}
	_, err := s.o.Jobs.Enqueue(ctx, tx, jobs.EnqueueSpec{
		Kind: DescribeJobKind, Args: DescribeArgs{RepoID: repoID, Package: pkg}, DedupKey: DescribeKey(repoID, pkg),
	})
	return err
}

// QueueDescribeAgain queues deb-remote-describe of a package of a remote repository in a transaction of its own (npm.md Q-NPM-132): a
// copy refused for a cached file without its row queues it, outside the refused unit or the copy's plan, so that the copy works once the
// job ran, also after a job that ended after its attempts. A job that waits takes it (coalesce). A data port whose queue cannot queue
// outside a transaction queues nothing.
func (s remoteStore) QueueDescribeAgain(ctx context.Context, repoID int64, pkg string) error {
	queue, ok := s.o.Jobs.(ownTxJobs)
	if !ok {
		return nil
	}
	_, err := queue.EnqueueNow(ctx, jobs.EnqueueSpec{
		Kind: DescribeJobKind, Args: DescribeArgs{RepoID: repoID, Package: pkg}, DedupKey: DescribeKey(repoID, pkg),
	})
	return err
}

// ownTxJobs is the queue that inserts a job in a transaction of its own; *jobs.Queue implements it.
type ownTxJobs interface {
	EnqueueNow(ctx context.Context, e jobs.EnqueueSpec) (jobs.Result, error)
}

var _ ownTxJobs = (*jobs.Queue)(nil)

// RecordCoordinates records the suites and components the parsed indexes list a package file the remote just cached in, with the digest
// it was stored with, in the fill's transaction (R-DEB-025, Q-DEB-13): where a virtual repository that never listed the file lists it
// after the upstream dropped it. A parse of an index that lists the file and commits at the same time writes the record instead
// (the lock of the coordinates, cluster.LockDebCoordinates, which a fill shares and the parse takes exclusively).
func (s remoteStore) RecordCoordinates(ctx context.Context, tx meta.Tx, repoID, itemID int64) error {
	return s.g().readTx(ctx, tx, func(tx meta.Tx, qs *q.Queries) error {
		if err := cluster.LockRepositoryKey(ctx, tx, cluster.LockDebCoordinates, repoID, false); err != nil {
			return err
		}
		_, err := qs.DebRecordCachedCoordinates(ctx, q.DebRecordCachedCoordinatesParams{RepoID: repoID, ItemID: itemID})
		return err
	})
}

// ForgetCached deletes the rows of package files a remote repository removed from its cache, in the removal's transaction (R-DEB-037).
func (s remoteStore) ForgetCached(ctx context.Context, tx meta.Tx, repoID int64, itemIDs []int64) error {
	if len(itemIDs) == 0 {
		return nil
	}
	return s.g().read(ctx, tx, func(qs *q.Queries) error {
		_, err := qs.DebDeleteCachedRows(ctx, q.DebDeleteCachedRowsParams{RepoID: repoID, ItemIds: itemIDs})
		return err
	})
}

// PackagesOfVersions reads the names of the packages the versions of a remote repository belong to (Q-DEB-17230).
func (s remoteStore) PackagesOfVersions(ctx context.Context, tx meta.Tx, repoID int64, versionIDs []int64) (names []string, err error) {
	err = s.g().read(ctx, tx, func(qs *q.Queries) (err error) {
		names, err = qs.DebRemotePackagesOfVersions(ctx, q.DebRemotePackagesOfVersionsParams{RepoID: repoID, VersionIds: versionIDs})
		return err
	})
	return names, err
}

// DescribeCached writes the row of deb_binaries of every live package file a remote repository cached of the package and has no row for
// (R-DEB-037). A file whose control data Quader refuses (a package an upload would be refused for, or a stored object that is lost) gets
// the paragraph its parsed index row gives (cachedParagraph), so that no file is tried again for ever; a blob store that fails is an
// error, and the job tries again.
func (s *Store) DescribeCached(ctx context.Context, repoID int64, pkg string) error {
	if s.o.Blobs == nil {
		return jobs.Permanent(errors.New("deb-remote-describe: this replica reads no blob"))
	}
	var files []q.DebDescribeFilesRow
	if err := s.remoteStore.read(ctx, nil, func(qs *q.Queries) (err error) {
		files, err = qs.DebDescribeFiles(ctx, q.DebDescribeFilesParams{RepoID: repoID, Package: pkg})
		return err
	}); err != nil {
		return err
	}
	for _, f := range files {
		row, err := describeFile(ctx, s.o.Blobs, f)
		if err != nil {
			return err
		}
		row.ItemID, row.RepoID = f.ItemID, repoID
		if err := s.putCached(ctx, pkg, row); err != nil {
			return err
		}
	}
	if len(files) == 0 {
		return nil
	}
	// The rows exist now: the data archives of the files are read by a job of their own, which needs them (R-DEB-039).
	return s.o.DB.InTx(ctx, func(tx meta.Tx) error {
		_, err := s.remoteStore.queueContents(ctx, tx, repoID, pkg, 0)
		return err
	})
}

// putCached writes the row of a cached file of the package in place of the rows of files of the same version and architecture the remote
// holds no more, and raises the package when it wrote one: the item, then the package, then the rows. A file gone meanwhile changes nothing.
func (s *Store) putCached(ctx context.Context, pkg string, row q.DebPutCachedRowParams) error {
	return s.remoteStore.readTx(ctx, nil, func(tx meta.Tx, qs *q.Queries) error {
		held, err := qs.DebHoldCachedFile(ctx, q.DebHoldCachedFileParams{ItemID: row.ItemID, RepoID: row.RepoID})
		if err != nil || len(held) == 0 {
			return err
		}
		return packages.Describe(ctx, tx, s.o.Raised, row.RepoID, pkg, func() (bool, error) {
			if _, err := qs.DebForgetCachedRow(ctx, q.DebForgetCachedRowParams{
				RepoID: row.RepoID, Package: row.Package, Version: row.Version, Architecture: row.Architecture, ItemID: row.ItemID,
			}); err != nil {
				return false, err
			}
			n, err := qs.DebPutCachedRow(ctx, row)
			if err != nil {
				return false, err
			}
			// Who depends on what (R-API-086): the version's relations with this file's.
			return n > 0, putDependencies(ctx, qs, row.ItemID)
		})
	})
}

// describeFile reads the control archive of a cached file, under the bounds of an upload, into its row. A stored object that is gone is read
// as a file without content: no later run finds more.
func describeFile(ctx context.Context, blobs BlobRanges, f q.DebDescribeFilesRow) (q.DebPutCachedRowParams, error) {
	var p *debfile.Package
	readErr := errNoBlob
	if len(f.Sha256) == 32 {
		p, readErr = debfile.Read(ctx, blobs.ReaderAt(ctx, f.Sha256, f.Size), f.Size, debfile.ControlLimits())
	}
	if errors.Is(readErr, object.ErrNotFound) {
		readErr = errNoBlob
	}
	return cachedParagraph(f, p, readErr)
}

// errNoBlob is the read of a file whose item names no blob: a refusal, as for a file the reader refuses.
var errNoBlob error = errs.E(errs.Unprocessable, errs.CodeDebInvalidArchive, "The cached file has no stored content.")

// cachedParagraph is the row of a cached file: the paragraph of its control archive, or, when the reader refused the file (untrusted.UnreadCode:
// a package an upload would be refused for, a lost object), or its Package and Version are not those the file is stored as, or its Package,
// Version, Architecture or Source is none an entry of an index has (rows.ValidEntry), the paragraph its parsed index row gives: Package and
// Version of its version, the Source the row names, the architecture of the index (else of the file name) and the short description. Any
// other error (a blob store that fails, whatever its code) is returned, and the job tries again.
func cachedParagraph(f q.DebDescribeFilesRow, p *debfile.Package, readErr error) (q.DebPutCachedRowParams, error) {
	if readErr == nil {
		if control, err := p.Control.Bytes(); err == nil && p.Name == f.Package && p.Version == f.Version &&
			rows.ValidEntry(p.Name, p.Version, p.Architecture) && rows.ValidEntryName(p.Source) {
			return q.DebPutCachedRowParams{
				Package: p.Name, Version: p.Version, Architecture: p.Architecture, Source: p.Source, Control: string(control),
			}, nil
		}
	} else if _, refused := untrusted.UnreadCode(readErr); !refused {
		return q.DebPutCachedRowParams{}, readErr
	}
	arch := f.Architecture
	if arch == "" {
		base := strings.TrimSuffix(path.Base(f.Path), ".deb")
		arch = base[strings.LastIndexByte(base, '_')+1:]
	}
	line := func(v string) string { return strings.Join(strings.Fields(v), " ") }
	control, source := "Package: "+line(f.Package)+"\n", f.Package
	if s := line(f.Source); s != "" {
		control += "Source: " + s + "\n"
		source, _, _ = strings.Cut(s, " ") // the name, without the version in parentheses
	}
	control += "Version: " + line(f.Version) + "\nArchitecture: " + line(arch) + "\n"
	if d := line(f.Description); d != "" {
		control += "Description: " + d + "\n"
	}
	return q.DebPutCachedRowParams{
		Package: f.Package, Version: f.Version, Architecture: line(arch), Source: source, Control: control,
	}, nil
}

// QueueUndescribed queues deb-remote-describe for at most limit packages of Debian remote repositories after the cursor that hold a
// live file without its row, at the priority given, in one transaction (the task describe, R-DEB-037). It returns the cursor of
// the last package read, how many it queued, and done when it read fewer than limit.
func (s *Store) QueueUndescribed(ctx context.Context, after int64, limit, priority int) (next int64, queued int, done bool, err error) {
	next = after
	err = s.o.DB.InTx(ctx, func(tx meta.Tx) error {
		next, queued, done = after, 0, false
		qs, err := txQueries(tx)
		if err != nil {
			return err
		}
		list, err := qs.DebUndescribedPackages(ctx, q.DebUndescribedPackagesParams{After: after, RowLimit: int32(min(limit, 1<<20))}) //nolint:gosec // bounded above
		if err != nil {
			return err
		}
		done = len(list) < limit
		for _, p := range list {
			if s.o.Jobs != nil {
				r, err := s.o.Jobs.Enqueue(ctx, tx, jobs.EnqueueSpec{
					Kind: DescribeJobKind, Args: DescribeArgs{RepoID: p.RepoID, Package: p.Name}, DedupKey: DescribeKey(p.RepoID, p.Name),
					Priority: priority,
				})
				if err != nil {
					return err
				}
				if r.Created {
					queued++ // a package whose job waits already is not queued again
				}
			}
			next = p.ID
		}
		return nil
	})
	return next, queued, done, err
}

// HasUndescribed reports whether a Debian remote repository holds a live file without its row (the start of the task describe).
func (s *Store) HasUndescribed(ctx context.Context) (bool, error) {
	var left bool
	err := s.remoteStore.read(ctx, nil, func(qs *q.Queries) error {
		list, err := qs.DebUndescribedPackages(ctx, q.DebUndescribedPackagesParams{After: 0, RowLimit: 1})
		left = len(list) > 0
		return err
	})
	return left, err
}
