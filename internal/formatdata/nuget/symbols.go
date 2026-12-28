package nuget

import (
	"archive/zip"
	"compress/flate"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"strconv"

	"github.com/guided-traffic/quader/internal/blob"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats/nuget/nupkg"
	"github.com/guided-traffic/quader/internal/formats/nuget/rows"
	"github.com/guided-traffic/quader/internal/formats/nuget/symbols"
	"github.com/guided-traffic/quader/internal/items"
	"github.com/guided-traffic/quader/internal/jobs"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
	"github.com/guided-traffic/quader/internal/qname"
	"github.com/guided-traffic/quader/internal/repository"
)

// IndexJobKind is the job kind that indexes one symbol package (Q-NUGET-11, R-NUGET-021): queue index, so the packages of one
// repository spread over every worker replica, and exclusive per symbol package (dedup key IndexJobKind + ":" + item id,
// R-ARCH-016).
const IndexJobKind = "nuget-symbol-index"

// Job states the indexing job records as its result.
const (
	// IndexGone: the symbol package was removed, alone or with its version, before the job ended.
	IndexGone = "gone"
	// IndexDone: the symbol package carried indexed_at already, set by an earlier run.
	IndexDone = "indexed"
	// IndexIndexed: this run extracted the PDBs, recorded their keys and set indexed_at.
	IndexIndexed = "indexed_now"
	// IndexFailed: this run set indexed_at with index_error; the package's keys answer 404.
	IndexFailed = "failed"
)

// The reasons of index_error (R-NUGET-021).
const (
	// ReasonUnparseable: a .pdb's streams cannot be read as its kind declares them, or an archive no longer reads.
	ReasonUnparseable = "unparseable"
	// ReasonTooLarge: a .pdb, or an assembly the run has to read, is larger than the worker's spool can ever reserve, or the
	// assemblies name more PDBs than a run keeps.
	ReasonTooLarge = "too_large"
	// ReasonNoAssembly: no assembly of the version's .nupkg names a .pdb of the symbol package (Q-NUGET-34920).
	ReasonNoAssembly = "no_assembly"
)

// IndexArgs are the arguments of an indexing job.
type IndexArgs struct {
	// ItemID is the .snupkg item.
	ItemID       int64 `json:"item_id"`
	RepositoryID int64 `json:"repository_id"`
}

// IndexResult is what the indexing job records (jobs.Run.SetResult) for the job API.
type IndexResult struct {
	State string `json:"state"`
	// Files is the number of symbol files the run extracted and recorded.
	Files int `json:"files"`
	// Reason is index_error of a failed package.
	Reason string `json:"reason,omitempty"`
}

// RegisterIndexJob registers the kind nuget-symbol-index with the handler the composition root builds on a replica that
// claims jobs ([Indexer.Run]); a nil handler answers the permanent failure of a job this replica cannot run.
func RegisterIndexJob(r *jobs.Registry, run jobs.Handler) {
	if run == nil {
		run = func(context.Context, *jobs.Run) error {
			return jobs.Permanent(errors.New("nuget-symbol-index: this replica does not index symbol packages"))
		}
	}
	r.Register(indexKind, run)
}

// indexKind declares IndexJobKind: a format's data port enqueues it, also over the queue of a restore's replay, which writes only
// declared kinds (jobs.DeclaredQueue, Q-ARCH-1513).
var indexKind = jobs.DeclareKind(IndexJobKind, jobs.KindSpec{Queue: "index", DedupMode: jobs.Exclusive})

// Jobs is the part of the job queue the store uses: an enqueue in the caller's transaction, so the job exists exactly if the
// symbol package commits (R-ARCH-016), and the job that runs under a dedup key, which the reindex endpoint reports as its
// conflict (R-REPO-016). *jobs.Queue implements it.
type Jobs interface {
	Enqueue(ctx context.Context, tx meta.Tx, e jobs.EnqueueSpec) (jobs.Result, error)
	Running(ctx context.Context, tx meta.Tx, key string) (jobs.Job, bool, error)
}

// IndexDedupKey is the dedup key of the indexing job of one symbol package: "nuget-symbol-index:<item id>", so that the job of one in the
// trash can never stands for the one pushed after it (Q-NUGET-262).
func IndexDedupKey(itemID int64) string {
	return IndexJobKind + ":" + strconv.FormatInt(itemID, 10)
}

// enqueueIndex enqueues the indexing job of one symbol package in the caller's transaction (the push's, a reindex step's or a
// batch of the task describe) at the priority given, 0 for the queue's default. An enqueue that meets a queued or running job
// of the package returns that job and reports false.
func (s *Store) enqueueIndex(ctx context.Context, tx meta.Tx, itemID, repoID int64, priority int) (bool, error) {
	r, err := s.o.Jobs.Enqueue(ctx, tx, jobs.EnqueueSpec{
		Kind: IndexJobKind, DedupKey: IndexDedupKey(itemID), Priority: priority,
		Args: IndexArgs{ItemID: itemID, RepositoryID: repoID},
	})
	return r.Created, err
}

// ItemStore is what the indexing writes through: the spool of the replica, from which each extracted PDB is read before it is
// published, and the publication port of generated items (Q-STOR-182). *items.Store implements it.
type ItemStore interface {
	items.Publisher
	Spool(ctx context.Context, body io.Reader, o items.IngestOptions) (*items.Spooled, error)
}

// Indexer is the handler of nuget-symbol-index on a replica that claims jobs (R-NUGET-021).
type Indexer struct {
	Store *Store
	// Items is the item store; a func, because the composition root builds it after the job kinds.
	Items func() ItemStore
	// SpoolBudget is the replica's spool budget: a .pdb or an assembly larger than it can never be spooled, and its package ends
	// with too_large instead of being retried.
	SpoolBudget int64
	// Limits are the bounds a push read both archives within.
	Limits nupkg.Limits
	// Failed counts a package that ended with index_error (quader_nuget_symbol_index_failures_total, R-NUGET-028); nil counts
	// nothing.
	Failed func(repo qname.Repo, reason string)
	Log    *slog.Logger
}

// indexTarget is the symbol package a run indexes.
type indexTarget struct {
	itemID int64
	row    q.NuGetSymbolPackageForIndexRow
}

func (t indexTarget) repo() items.RepoRef {
	return items.RepoRef{
		ID: t.row.RepositoryID, Name: qname.Repo{Project: t.row.ProjectKey, Key: t.row.RepositoryKey},
		Class: t.row.RepositoryClass, Format: "nuget",
	}
}

// errIndexFailed carries the reason a package cannot be indexed: the run records it and succeeds.
type errIndexFailed struct {
	reason string
	err    error
}

func (e *errIndexFailed) Error() string { return e.reason + ": " + e.err.Error() }
func (e *errIndexFailed) Unwrap() error { return e.err }

func failed(reason string, err error) error { return &errIndexFailed{reason: reason, err: err} }

// Run indexes one symbol package (R-NUGET-021). It reads the stored .snupkg with ranged reads (the central directory, then each
// .pdb entry), spools one .pdb at a time, reads its key and, for a Portable PDB, its checksum, and, if an assembly of the version's
// .nupkg names it, publishes it as a generated item of the version with its key in the same transaction. The last transaction locks the
// symbol package's row and sets indexed_at, unless an earlier run did: a key is served only once it is set, so a run that was cut off
// serves nothing it did not finish, and a retried run writes the same items and rows again. A .pdb that cannot be parsed, that no
// assembly names or that no spool can take ends the package with index_error, removes what the run published of it, is logged and
// counted, and the job succeeds; an object store or a spool that fails for now fails the attempt, and the queue retries it.
func (x *Indexer) Run(ctx context.Context, run *jobs.Run) error {
	var args IndexArgs
	if err := json.Unmarshal(run.Args, &args); err != nil || args.ItemID <= 0 {
		return jobs.Permanent(fmt.Errorf("nuget-symbol-index: the arguments do not read: %w", errors.Join(err, errNoItem)))
	}
	res, err := x.index(ctx, args.ItemID)
	if err != nil {
		return err
	}
	return run.SetResult(res)
}

var errNoItem = errors.New("the arguments name no symbol package")

func (x *Indexer) index(ctx context.Context, itemID int64) (IndexResult, error) {
	t, found, err := x.target(ctx, itemID)
	switch {
	case err != nil:
		return IndexResult{}, err
	case !found:
		return IndexResult{State: IndexGone}, nil
	case t.row.IndexedAt.Valid:
		return IndexResult{State: IndexDone, Reason: t.row.IndexError}, nil
	}
	st := x.Items()
	if st == nil || x.Store.o.Blobs == nil {
		return IndexResult{}, errs.E(errs.Unavailable, errs.CodeUnavailable, "nuget-symbol-index: the item store is not wired on this replica yet")
	}
	published, err := x.extract(ctx, st, t)
	var fail *errIndexFailed
	switch {
	case errors.Is(err, items.ErrSuperseded):
		return IndexResult{State: IndexGone}, nil
	case errors.As(err, &fail):
		return x.finish(ctx, st, t, published, fail)
	case err != nil:
		return IndexResult{}, err
	}
	return x.finish(ctx, st, t, published, nil)
}

// target reads the symbol package of an item.
func (x *Indexer) target(ctx context.Context, itemID int64) (indexTarget, bool, error) {
	var rows []q.NuGetSymbolPackageForIndexRow
	err := x.Store.o.DB.InTx(ctx, func(tx meta.Tx) error {
		qs, err := queries(tx)
		if err != nil {
			return err
		}
		rows, err = qs.NuGetSymbolPackageForIndex(ctx, itemID)
		return err
	})
	if err != nil || len(rows) == 0 || !rows[0].Size.Valid || !rows[0].PackageSize.Valid {
		return indexTarget{}, false, err
	}
	return indexTarget{itemID: itemID, row: rows[0]}, true, nil
}

// extract publishes every .pdb of the symbol package and returns the paths it published, also those of a run that ends with a
// failure, so that finish removes them.
func (x *Indexer) extract(ctx context.Context, st ItemStore, t indexTarget) ([]repository.Cleaned, error) {
	a, err := x.open(ctx, t.row.BlobSha256, t.row.Size.Int64)
	if err != nil {
		return nil, err
	}
	pkg, err := x.open(ctx, t.row.PackageSha256, t.row.PackageSize.Int64)
	if err != nil {
		return nil, err
	}
	asm := newAssemblies(pkg.Archive, func(ctx context.Context, e nupkg.Entry) ([]string, error) { return x.namedBy(ctx, st, pkg, e) })
	var published []repository.Cleaned
	for _, e := range a.Entries() {
		if e.Dir || !symbols.IsPDB(e.Path) {
			continue
		}
		p, err := x.publishNamed(ctx, st, t, a, e, asm)
		if err != nil {
			return published, err
		}
		published = append(published, p)
	}
	return published, nil
}

// open opens a stored archive.
func (x *Indexer) open(ctx context.Context, sha256 []byte, size int64) (*storedArchive, error) {
	return openStored(ctx, x.Store.o.Blobs.ReaderAt(ctx, sha256, size), size, x.Limits)
}

// errUnnamed: no assembly read so far names the PDB of this index.
type errUnnamed struct{ index string }

func (e *errUnnamed) Error() string { return "no assembly read so far names the PDB " + e.index }

// publishNamed publishes one .pdb if an assembly of the package names it. The assembly at the .pdb's own path is read first, where a build
// puts it, and the others only for a .pdb that one does not name. The run holds one spooled file at a time, so that two that fit the spool
// budget one by one never wait for each other: a .pdb the others have to be read for is spooled again.
func (x *Indexer) publishNamed(ctx context.Context, st ItemStore, t indexTarget, a *storedArchive, e nupkg.Entry, asm *assemblies) (repository.Cleaned, error) {
	if err := asm.beside(ctx, e.Path); err != nil {
		return repository.Cleaned{}, err
	}
	p, err := x.publish(ctx, st, t, a, e, asm)
	var unnamed *errUnnamed
	if !errors.As(err, &unnamed) {
		return p, err
	}
	named, err := asm.find(ctx, unnamed.index)
	switch {
	case err != nil:
		return repository.Cleaned{}, err
	case !named:
		return repository.Cleaned{}, failed(ReasonNoAssembly, fmt.Errorf("%s: no assembly of the package names this PDB", e.Path))
	}
	return x.publish(ctx, st, t, a, e, asm)
}

// namedBy spools one assembly and reads which PDBs it names. One whose bytes do not inflate as declared names none.
func (x *Indexer) namedBy(ctx context.Context, st ItemStore, pkg *storedArchive, e nupkg.Entry) ([]string, error) {
	sp, ra, err := x.spool(ctx, st, pkg, e)
	var fail *errIndexFailed
	switch {
	case errors.As(err, &fail) && fail.reason == ReasonUnparseable:
		return nil, nil
	case err != nil:
		return nil, err
	}
	defer func() { _ = sp.Close() }()
	return symbols.AssemblyIndexes(ra, sp.Size)
}

// spool spools one entry of an archive; the caller closes it.
func (x *Indexer) spool(ctx context.Context, st ItemStore, a *storedArchive, e nupkg.Entry) (*items.Spooled, io.ReaderAt, error) {
	if x.SpoolBudget > 0 && e.Size > x.SpoolBudget {
		return nil, nil, failed(ReasonTooLarge, fmt.Errorf("%s holds %d bytes, more than the spool budget of %d", e.Path, e.Size, x.SpoolBudget))
	}
	body, err := a.Stream(ctx, e)
	if err != nil {
		return nil, nil, a.fault(err)
	}
	sp, err := st.Spool(ctx, body, items.IngestOptions{ContentLength: e.Size, MaxSize: e.Size})
	_ = body.Close()
	switch {
	case errors.Is(err, blob.ErrTooLarge):
		return nil, nil, failed(ReasonTooLarge, err)
	case err != nil:
		if cerr := ctx.Err(); cerr != nil {
			return nil, nil, cerr
		}
		// A spool that is full for now and an object store that failed are retried; an entry whose bytes do not inflate as declared is
		// broken for good.
		if a.from.err != nil || errors.Is(err, blob.ErrSpoolFull) || !isBodyFault(err) {
			return nil, nil, a.fault(err)
		}
		return nil, nil, failed(ReasonUnparseable, err)
	}
	ra, ok := sp.ReaderAt()
	if !ok {
		_ = sp.Close()
		return nil, nil, errs.E(errs.Internal, errs.CodeInternal, "nuget-symbol-index: the spooled file cannot be read")
	}
	return sp, ra, nil
}

// publish spools one .pdb, reads its identity and publishes it with its key; one that no assembly read so far names is errUnnamed.
func (x *Indexer) publish(ctx context.Context, st ItemStore, t indexTarget, a *storedArchive, e nupkg.Entry, asm *assemblies) (repository.Cleaned, error) {
	sp, ra, err := x.spool(ctx, st, a, e)
	if err != nil {
		return repository.Cleaned{}, err
	}
	defer func() { _ = sp.Close() }()
	id, err := symbols.Identify(ctx, ra, sp.Size)
	if errors.Is(err, symbols.ErrUnparseable) {
		return repository.Cleaned{}, failed(ReasonUnparseable, fmt.Errorf("%s: %w", e.Path, err))
	}
	if err != nil {
		return repository.Cleaned{}, err
	}
	if !asm.names(id.Index) {
		return repository.Cleaned{}, &errUnnamed{index: id.Index}
	}
	p := repository.Cleaned{Path: symbols.FilePath(t.row.LowerID, t.row.LowerVersion, e.Path)}
	key := id.Key(e.Path)
	err = st.Publish(ctx, t.repo(), []items.GeneratedFile{{Path: p, Spooled: sp, Size: sp.Size, MediaType: "application/octet-stream"}}, nil,
		func(ctx context.Context, tx meta.Tx) error {
			qs, err := queries(tx)
			if err != nil {
				return err
			}
			linked, err := qs.NuGetLinkSymbolFile(ctx, q.NuGetLinkSymbolFileParams{
				RepositoryID: t.row.RepositoryID, SymbolKey: key, PackageItemID: t.itemID, PdbKind: string(id.Kind), Checksum: id.Checksum, Path: p.Path,
			})
			if err != nil {
				return err
			}
			if len(linked) == 0 {
				return items.ErrSuperseded // the symbol package went while the job ran
			}
			return nil
		})
	return p, err
}

// isBodyFault reports whether the spool refused the body for what its bytes are: a length that differs from the declaration,
// or a stream that does not inflate, ends early or whose CRC-32 differs (the errors of the standard library's ZIP reader), as opposed to
// a fault of the spool, which may pass. The caller asks it only where no read of the object store failed.
func isBodyFault(err error) bool {
	var corrupt flate.CorruptInputError
	return errors.Is(err, blob.ErrLengthMismatch) || errors.Is(err, io.ErrUnexpectedEOF) || errors.Is(err, zip.ErrChecksum) ||
		errors.Is(err, zip.ErrFormat) || errors.As(err, &corrupt)
}

// finish sets indexed_at, with the reason of a failure. A failed package keeps no key: the generated items the run published
// are removed in the same transaction as its rows.
func (x *Indexer) finish(ctx context.Context, st ItemStore, t indexTarget, published []repository.Cleaned, fail *errIndexFailed) (IndexResult, error) {
	reason := ""
	var remove []repository.Cleaned
	if fail != nil {
		reason, remove = fail.reason, published
	}
	setNow := false
	err := st.Publish(ctx, t.repo(), nil, remove, func(ctx context.Context, tx meta.Tx) error {
		qs, err := queries(tx)
		if err != nil {
			return err
		}
		set, err := qs.NuGetFinishSymbolIndex(ctx, q.NuGetFinishSymbolIndexParams{ItemID: t.itemID, IndexError: reason})
		if err != nil {
			return err
		}
		if len(set) == 0 {
			return items.ErrSuperseded
		}
		setNow = set[0]
		return nil
	})
	switch {
	case errors.Is(err, items.ErrSuperseded):
		return IndexResult{State: IndexGone}, nil
	case err != nil:
		return IndexResult{}, err
	case !setNow:
		return IndexResult{State: IndexDone}, nil
	case fail != nil:
		repo := t.repo().Name
		if x.Log != nil {
			x.Log.Warn("a NuGet symbol package cannot be indexed; its symbol files answer 404", "repo", repo.String(),
				"package", t.row.LowerID, "version", t.row.LowerVersion, "reason", fail.reason, "error", fail.err)
		}
		if x.Failed != nil {
			x.Failed(repo, fail.reason)
		}
		return IndexResult{State: IndexFailed, Reason: fail.reason}, nil
	}
	return IndexResult{State: IndexIndexed, Files: len(published)}, nil
}

// SymbolFiles implements the symbol server's read (R-NUGET-021): the files of a lower-cased key in one repository, from every
// version whose symbol package is indexed without an error, the symbol package pushed first in front; with checksums, which are nil for
// a request that names none, without the Portable PDBs of another checksum.
func (s *Store) SymbolFiles(ctx context.Context, repoID int64, key string, checksums [][]byte) ([]rows.SymbolFile, error) {
	var out []rows.SymbolFile
	err := s.o.DB.InTx(ctx, func(tx meta.Tx) error {
		qs, err := queries(tx)
		if err != nil {
			return err
		}
		found, err := qs.NuGetSymbolFiles(ctx, q.NuGetSymbolFilesParams{RepositoryID: repoID, SymbolKey: key, Checksums: checksums})
		if err != nil {
			return err
		}
		out = make([]rows.SymbolFile, 0, len(found))
		for _, f := range found {
			out = append(out, rows.SymbolFile{LowerID: f.LowerID, LowerVersion: f.LowerVersion, Path: f.Path, Kind: f.PdbKind, Checksum: f.Checksum})
		}
		return nil
	})
	return out, err
}
