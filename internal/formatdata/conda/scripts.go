package conda

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strconv"
	"time"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats/conda/condapkg"
	"github.com/guided-traffic/quader/internal/formats/scripttext"
	"github.com/guided-traffic/quader/internal/jobs"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
	"github.com/guided-traffic/quader/internal/packages/scripts"
	"github.com/guided-traffic/quader/internal/workmem"
)

// The link scripts of a stored package file (formats/conda.md R-CONDA-11570). The commit of an upload, a fill or a copy writes their names,
// which the package's list of files gives, into the host's rows (internal/packages/scripts) and queues the job conda-link-scripts for a
// package that has one; the job reads their texts from the payload of the stored file (condapkg.ReadLinkScripts, with its bounds). It holds
// no transaction while it reads a blob. A package without a link script starts no job.

// LinkScriptsJobKind is the job that reads the texts of the link scripts of one package of a repository (queue contents, coalesce, key
// "conda-link-scripts:<repository id>:<package>", see [LinkScriptsKey]).
const LinkScriptsJobKind = "conda-link-scripts"

const (
	linkScriptsAttempts = 5
	linkScriptsTimeout  = 30 * time.Minute
)

// LinkScriptsArgs are the arguments of the job conda-link-scripts.
type LinkScriptsArgs struct {
	RepoID  int64  `json:"repoId"`
	Package string `json:"package"`
}

// LinkScriptsKey is the dedup key of the job of a package of a repository.
func LinkScriptsKey(repoID int64, pkg string) string {
	return LinkScriptsJobKind + ":" + strconv.FormatInt(repoID, 10) + ":" + pkg
}

// LinkScriptsKind declares conda-link-scripts, which the composition root registers with its handler: the data port enqueues it, also over
// the queue of a restore's replay, which writes only declared kinds (jobs.DeclaredQueue, Q-ARCH-1513).
var LinkScriptsKind = jobs.DeclareKind(LinkScriptsJobKind, jobs.KindSpec{
	Queue: "contents", DedupMode: jobs.Coalesce, MaxAttempts: linkScriptsAttempts, Timeout: linkScriptsTimeout,
})

// LinkScriptsHandler is the handler of conda-link-scripts over the data port.
func LinkScriptsHandler(s *Store) jobs.Handler {
	return func(ctx context.Context, run *jobs.Run) error {
		var a LinkScriptsArgs
		if err := json.Unmarshal(run.Args, &a); err != nil {
			return jobs.Permanent(fmt.Errorf("%s: the arguments do not read: %w", LinkScriptsJobKind, err))
		}
		return s.ReadLinkScripts(ctx, a.RepoID, a.Package)
	}
}

// ScriptNames implements the port.
func (s *Store) ScriptNames(ctx context.Context, versionIDs []int64) (map[int64][]string, error) {
	var out map[int64][]string
	err := s.run(ctx, nil, func(qs *q.Queries) (err error) {
		out, err = scripts.Names(ctx, qs, nil, versionIDs)
		return err
	})
	return out, err
}

// LinkScripts implements the port.
func (s *Store) LinkScripts(ctx context.Context, tx meta.Tx, itemID int64) (state string, list []scripttext.Script, err error) {
	err = s.run(ctx, tx, func(qs *q.Queries) (err error) {
		state, list, err = scripts.Of(ctx, qs, itemID)
		return err
	})
	return state, list, err
}

// QueueLinkScripts implements the port; a process without a queue queues nothing, and the task describe finds the file.
func (s *Store) QueueLinkScripts(ctx context.Context, tx meta.Tx, repoID int64, name string) error {
	_, err := s.queueLinkScripts(ctx, tx, repoID, name, 0)
	return err
}

// queueLinkScripts reports whether a job was created: one that waits already takes the package.
func (s *Store) queueLinkScripts(ctx context.Context, tx meta.Tx, repoID int64, name string, priority int) (bool, error) {
	if s.b.Jobs == nil {
		return false, nil
	}
	r, err := s.b.Jobs.Enqueue(ctx, tx, jobs.EnqueueSpec{
		Kind: LinkScriptsJobKind, Args: LinkScriptsArgs{RepoID: repoID, Package: name}, DedupKey: LinkScriptsKey(repoID, name), Priority: priority,
	})
	return r.Created, err
}

// ReadLinkScripts reads the texts of the link scripts of every stored file of the package in the repository that has one waiting, and writes
// them (R-CONDA-11570). What the reader could not read of a file is written as such. A file that fails, by the blob store or the database,
// holds back no other: the first error is returned once every file had its turn, and the job tries again. The end of ctx ends the run.
func (s *Store) ReadLinkScripts(ctx context.Context, repoID int64, name string) error {
	if s.o.Blobs == nil || s.o.Ranges == nil {
		return jobs.Permanent(errors.New(LinkScriptsJobKind + ": this replica reads no blob"))
	}
	var files []q.CondaLinkScriptFilesRow
	if err := s.run(ctx, nil, func(qs *q.Queries) (err error) {
		files, err = qs.CondaLinkScriptFiles(ctx, q.CondaLinkScriptFilesParams{RepoID: repoID, Name: name})
		return err
	}); err != nil {
		return err
	}
	var first error
	for _, f := range files {
		if err := s.readLinkScripts(ctx, f); first == nil {
			first = err
		}
		if ctx.Err() != nil {
			break
		}
	}
	return first
}

// readLinkScripts reads and writes the link scripts of one stored file. What the read charges to the replica's memory ends with the file
// (Q-ARCH-179560); without room the job's next attempt reads it.
func (s *Store) readLinkScripts(ctx context.Context, f q.CondaLinkScriptFilesRow) error {
	ctx, end := workmem.Scope(ctx)
	defer end()
	fn, err := condapkg.ParseFileName(f.File)
	if err != nil {
		return errs.E(errs.Internal, errs.CodeInternal, "conda: the record of "+f.File+" names no package file", errs.WithCause(err))
	}
	list, err := condapkg.ReadLinkScripts(ctx, storedPackage{ctx: ctx, o: s.o, sha256: f.Sha256, size: f.Size}, fn, f.Scripts)
	if err != nil {
		return err
	}
	return s.run(ctx, nil, func(qs *q.Queries) error {
		return scripts.Beside(ctx, qs, f.ItemID, f.Sha256, func() (bool, error) { return true, nil }, true, list)
	})
}

// storedPackage is a stored package file as condapkg reads one: a .tar.bz2 from its beginning, a .conda by ranges.
type storedPackage struct {
	ctx    context.Context
	o      Options
	sha256 []byte
	size   int64
}

func (p storedPackage) Size() int64 { return p.size }
func (p storedPackage) Open() (io.ReadCloser, error) {
	return p.o.Blobs.Open(p.ctx, digest(p.sha256), p.size)
}

func (p storedPackage) ReaderAt() (io.ReaderAt, error) {
	return p.o.Ranges.ReaderAt(p.ctx, p.sha256, p.size), nil
}

// LinkScriptsPort is the part of the task describe for the link scripts whose texts wait to be read (R-CONDA-11570): the packages it queues
// conda-link-scripts for, whose job ended after its attempts or was not restored.
type LinkScriptsPort struct{ S *Store }

// QueueUndescribed queues conda-link-scripts for at most limit packages after the cursor, at the priority given, in one transaction.
func (p LinkScriptsPort) QueueUndescribed(ctx context.Context, after int64, limit, priority int) (next int64, queued int, done bool, err error) {
	next = after
	err = p.S.o.DB.InTx(ctx, func(tx meta.Tx) error {
		next, queued, done = after, 0, false
		qs, err := txQueries(tx)
		if err != nil {
			return err
		}
		list, err := pendingLinkScripts(ctx, qs, after, limit)
		if err != nil {
			return err
		}
		done = len(list) < limit
		for _, pk := range list {
			created, err := p.S.queueLinkScripts(ctx, tx, pk.RepoID, pk.Name, priority)
			if err != nil {
				return err
			}
			if created {
				queued++
			}
			next = pk.ID
		}
		return nil
	})
	return next, queued, done, err
}

// HasUndescribed reports whether a link script waits to be read.
func (p LinkScriptsPort) HasUndescribed(ctx context.Context) (bool, error) {
	var left bool
	err := p.S.run(ctx, nil, func(qs *q.Queries) error {
		list, err := pendingLinkScripts(ctx, qs, 0, 1)
		left = len(list) > 0
		return err
	})
	return left, err
}

func pendingLinkScripts(ctx context.Context, qs *q.Queries, after int64, limit int) ([]q.CondaPendingLinkScriptsRow, error) {
	return qs.CondaPendingLinkScripts(ctx, q.CondaPendingLinkScriptsParams{After: after, RowLimit: int32(min(limit, 1<<20))}) //nolint:gosec // bounded here
}
