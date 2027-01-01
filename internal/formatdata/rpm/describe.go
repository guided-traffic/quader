package rpm

import (
	"bufio"
	"context"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strconv"
	"time"

	"github.com/guided-traffic/quader/internal/formats/rpm/repodata"
	"github.com/guided-traffic/quader/internal/formats/rpm/rpmfile"
	"github.com/guided-traffic/quader/internal/formats/scripttext"
	"github.com/guided-traffic/quader/internal/jobs"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
	"github.com/guided-traffic/quader/internal/packages/scripts"
	"github.com/guided-traffic/quader/internal/workmem"
)

// The description of the package files a remote repository cached (R-RPM-026, Q-RPM-43190): the job rpm-remote-describe reads the header of
// every live package file a remote holds of a package that the reader has not read, out of the stored file with ranged reads, and writes the
// entries the version screens read (rpm_remote_descriptions) and, in the same transaction, the scripts the package runs (R-RPM-8530). The
// fill of a package file queues it in the fill's transaction; the rows go with their item. The job holds no transaction while it reads a blob.

// DescribeJobKind is the job that describes the cached package files of one package of a remote repository (queue index, coalesce, key
// "rpm-describe:<repository id>:<package>", see [DescribeKey]).
const DescribeJobKind = "rpm-remote-describe"

// DescribeReader is the version of the reader a row was written by: raise it when rpmfile takes a header it refused, or a description
// shows more of one, and the task describe has every cached file read again.
const DescribeReader = 4

const (
	describeAttempts = 5
	describeTimeout  = 10 * time.Minute
	// headerRead is what one ranged read of a stored package takes: more than most headers.
	headerRead = 256 << 10
)

// BlobRanges reads a stored blob with ranged reads, which are not verified against the digest: a description is display text, and the
// file was verified when it was fetched (R-RPM-016). The composition root implements it over the blob store.
type BlobRanges interface {
	ReaderAt(ctx context.Context, sha256 []byte, size int64) io.ReaderAt
}

// DescribeArgs are the arguments of the job rpm-remote-describe.
type DescribeArgs struct {
	RepoID  int64  `json:"repoId"`
	Package string `json:"package"`
}

// DescribeKey is the dedup key of the job of a package of a remote repository.
func DescribeKey(repoID int64, pkg string) string {
	return "rpm-describe:" + strconv.FormatInt(repoID, 10) + ":" + pkg
}

// describeKind declares DescribeJobKind: the data port enqueues it, also over the queue of a restore's replay, which writes only declared
// kinds (jobs.DeclaredQueue, Q-ARCH-1513).
var describeKind = jobs.DeclareKind(DescribeJobKind, jobs.KindSpec{Queue: "index", DedupMode: jobs.Coalesce, MaxAttempts: describeAttempts, Timeout: describeTimeout})

// RegisterDescribeJob registers the kind rpm-remote-describe in the registry the composition root freezes.
func RegisterDescribeJob(r *jobs.Registry, describe jobs.Handler) { r.Register(describeKind, describe) }

// DescribeHandler is the handler of rpm-remote-describe over the data port.
func DescribeHandler(s *Store) jobs.Handler {
	return func(ctx context.Context, run *jobs.Run) error {
		var a DescribeArgs
		if err := json.Unmarshal(run.Args, &a); err != nil {
			return jobs.Permanent(fmt.Errorf("rpm-remote-describe: the arguments do not read: %w", err))
		}
		return s.DescribeCached(ctx, a.RepoID, a.Package)
	}
}

// QueueDescribe implements the port (R-RPM-026). A file stored or read again loses a row without entries, so that its header is read once
// more. A data port without a queue queues nothing.
func (s *Store) QueueDescribe(ctx context.Context, tx meta.Tx, repoID, itemID int64, pkg string) error {
	if s.o.Jobs == nil {
		return nil
	}
	return s.runTx(ctx, tx, func(tx meta.Tx, qs *q.Queries) error {
		if err := qs.RpmForgetUnreadDescription(ctx, itemID); err != nil {
			return err
		}
		_, err := s.queueDescribe(ctx, tx, repoID, pkg, 0)
		return err
	})
}

func (s *Store) queueDescribe(ctx context.Context, tx meta.Tx, repoID int64, pkg string, priority int) (jobs.Result, error) {
	return s.o.Jobs.Enqueue(ctx, tx, jobs.EnqueueSpec{
		Kind: DescribeJobKind, Args: DescribeArgs{RepoID: repoID, Package: pkg}, DedupKey: DescribeKey(repoID, pkg), Priority: priority,
	})
}

// DescribeCached writes the row of every live package file a remote repository cached of the package that this reader has not read
// (R-RPM-026), with its scripts. A header Quader refuses gets a row without entries and unread scripts, so that it is read once; a file the
// blob store does not give fails the run once the package's other files are described, and the job tries again.
func (s *Store) DescribeCached(ctx context.Context, repoID int64, pkg string) error {
	if s.o.Blobs == nil {
		return jobs.Permanent(errors.New("rpm-remote-describe: this replica reads no blob"))
	}
	var files []q.RpmDescribeFilesRow
	if err := s.run(ctx, nil, func(qs *q.Queries) (err error) {
		files, err = qs.RpmDescribeFiles(ctx, q.RpmDescribeFilesParams{RepoID: repoID, Package: pkg, Reader: DescribeReader})
		return err
	}); err != nil {
		return err
	}
	var failed []error
	for _, f := range files {
		row, found, err := s.describeFile(ctx, f)
		if err != nil {
			failed = append(failed, fmt.Errorf("rpm-remote-describe: %s: %w", f.Path, err))
			continue
		}
		if err := s.run(ctx, nil, func(qs *q.Queries) error {
			return scripts.Beside(ctx, qs, f.ItemID, f.Sha256, func() (bool, error) {
				n, err := qs.RpmPutDescription(ctx, row)
				return n > 0, err
			}, found.read, found.list)
		}); err != nil {
			return err
		}
	}
	return errors.Join(failed...)
}

// describeFile reads the header of a stored package file into its row. A replica reads one header at a time: a dense one of 32 MiB takes
// hundreds of megabytes while it is read, so two jobs would wait for each other's room (Q-RPM-207). What the read charges to the replica's
// memory ends with the file (Q-ARCH-179560).
func (s *Store) describeFile(ctx context.Context, f q.RpmDescribeFilesRow) (q.RpmPutDescriptionParams, scriptsFound, error) {
	select {
	case s.reading <- struct{}{}:
		defer func() { <-s.reading }()
	case <-ctx.Done():
		return q.RpmPutDescriptionParams{}, scriptsFound{}, ctx.Err()
	}
	ctx, end := workmem.Scope(ctx)
	defer end()
	body := io.NewSectionReader(s.o.Blobs.ReaderAt(ctx, f.Sha256, f.Size), 0, f.Size)
	return describedRow(ctx, f, bufio.NewReaderSize(body, headerRead))
}

// scriptsFound are the scripts of a package file (R-RPM-8530); read is false where they are not known.
type scriptsFound struct {
	list []scripttext.Script
	read bool
}

// describedRow is the row of a file with the scripts its header names: its entries of primary and other, none for a header Quader
// refuses, whose scripts are not known then, and none for one whose architecture no upload could have ([repodata.IsArch]). Any other failure
// is body's.
func describedRow(ctx context.Context, f q.RpmDescribeFilesRow, body io.Reader) (q.RpmPutDescriptionParams, scriptsFound, error) {
	row := q.RpmPutDescriptionParams{ItemID: f.ItemID, Sha256: f.Sha256, Reader: DescribeReader}
	var found scriptsFound
	p, err := rpmfile.Read(ctx, body)
	if err == nil {
		found = scriptsFound{list: p.Scripts, read: p.ScriptsRead}
		if !repodata.IsArch(p.Arch) {
			return row, found, nil
		}
		var e repodata.Entries
		if e, err = repodata.RenderDescribed(p, repodata.Facts{PkgID: hex.EncodeToString(f.Sha256), Size: f.Size, Href: f.Path}); err == nil {
			row.Arch, row.Source, row.PrimaryXml, row.OtherXml = p.Arch, p.Source, e.Primary, e.Other
			return row, found, nil
		}
	}
	if errors.Is(err, rpmfile.ErrMalformed) {
		return row, found, nil
	}
	return row, scriptsFound{}, err
}

// QueueUndescribed queues rpm-remote-describe for at most limit packages of rpm remote repositories after the cursor that hold a live file
// this reader has not read, at the priority given, in one transaction (the task describe, R-RPM-026). It returns the cursor of the last
// package read, how many it queued, and done when it read fewer than limit.
func (s *Store) QueueUndescribed(ctx context.Context, after int64, limit, priority int) (next int64, queued int, done bool, err error) {
	next = after
	err = s.runTx(ctx, nil, func(tx meta.Tx, qs *q.Queries) error {
		next, queued, done = after, 0, false
		list, err := qs.RpmUndescribedPackages(ctx, q.RpmUndescribedPackagesParams{After: after, Reader: DescribeReader, RowLimit: lim(limit)})
		if err != nil {
			return err
		}
		done = len(list) < limit
		for _, p := range list {
			if s.o.Jobs != nil {
				r, err := s.queueDescribe(ctx, tx, p.RepoID, p.Name, priority)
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

// HasUndescribed reports whether an rpm remote repository holds a live file this reader has not read (the start of the task describe).
func (s *Store) HasUndescribed(ctx context.Context) (bool, error) {
	var left bool
	err := s.run(ctx, nil, func(qs *q.Queries) error {
		list, err := qs.RpmUndescribedPackages(ctx, q.RpmUndescribedPackagesParams{Reader: DescribeReader, RowLimit: 1})
		left = len(list) > 0
		return err
	})
	return left, err
}
