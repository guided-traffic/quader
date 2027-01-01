package terraform

import (
	"context"
	"errors"
	"io"
	"strconv"
	"strings"
	"time"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats/terraform/moduledoc"
	"github.com/guided-traffic/quader/internal/formats/terraform/rows"
	"github.com/guided-traffic/quader/internal/formats/terraform/version"
	"github.com/guided-traffic/quader/internal/formats/untrusted"
	"github.com/guided-traffic/quader/internal/jobs"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
)

// The reindex of a local repository (R-TF-011): the job terraform-reindex walks the stored module archives in path order and writes the
// rows of tf_versions and tf_files from each archive's path and item, and the README and the views from its bytes (R-TF-022), creating the rows of an
// archive that has none (an import by copy, a restore of the items alone) and raising the revision of the packages it touched. A version
// stored before the README was read gets it here; a number with a tombstone stays withheld. Then it walks the provider versions the same
// way (reindex_providers.go). It checkpoints by path and never changes stored bytes.

// Jobs enqueues a job in the caller's transaction; *jobs.Queue implements it.
type Jobs interface {
	Enqueue(ctx context.Context, tx meta.Tx, e jobs.EnqueueSpec) (jobs.Result, error)
	// Running returns the job that runs under a dedup key.
	Running(ctx context.Context, tx meta.Tx, key string) (jobs.Job, bool, error)
}

// ReindexJobKind rebuilds the rows of a local repository from its archives (queue index, coalesce, key "index:<repository id>", the key
// R-REPO-016 uses for a reindex).
const ReindexJobKind = "terraform-reindex"

// ReindexDedupKey is the dedup key of the reindex job of a repository: "index:<repository id>".
func ReindexDedupKey(repoID int64) string { return "index:" + strconv.FormatInt(repoID, 10) }

// ReindexKind is the kind of the job of the Terraform reindex. It implements api/v1.Reindexer.
func (s *Store) ReindexKind() string { return ReindexJobKind }

// Reindex enqueues the reindex the endpoint asks for (R-REPO-016), in the caller's transaction. It implements api/v1.Reindexer. A
// reindex that waits or runs enqueues nothing and is reported as the conflict with that job.
func (s *Store) Reindex(ctx context.Context, tx meta.Tx, repoID int64, by string) (job jobs.Job, conflict bool, err error) {
	if s.o.Jobs == nil {
		return jobs.Job{}, false, errNotBuilt("the reindex queue")
	}
	key := ReindexDedupKey(repoID)
	if running, ok, err := s.o.Jobs.Running(ctx, tx, key); err != nil {
		return jobs.Job{}, false, err
	} else if ok {
		return running, true, nil
	}
	id := strconv.FormatInt(repoID, 10)
	res, err := s.o.Jobs.Enqueue(ctx, tx, jobs.EnqueueSpec{Kind: ReindexJobKind, DedupKey: key, TargetKind: "repository", TargetKey: id, CreatedBy: by})
	if err != nil {
		return jobs.Job{}, false, err
	}
	return res.Job, !res.Created, nil
}

// QueueReindex queues the reindex of a repository in tx (R-TF-011): a restore from the trash queues it for a provider version it could not
// sign itself, whose live files do not prove it or whose keys changed while it signed (R-TF-021, Q-TF-59). The kind coalesces, so a reindex that waits takes it with it and one that runs gets one
// queued behind it; unlike Reindex, a running job is no conflict.
func (s *Store) QueueReindex(ctx context.Context, tx meta.Tx, repoID int64) error {
	if s.o.Jobs == nil {
		return errNotBuilt("the reindex queue")
	}
	id := strconv.FormatInt(repoID, 10)
	_, err := s.o.Jobs.Enqueue(ctx, tx, jobs.EnqueueSpec{Kind: ReindexJobKind, DedupKey: ReindexDedupKey(repoID), TargetKind: "repository", TargetKey: id})
	return err
}

func errNotBuilt(what string) error {
	return errs.E(errs.NotImplemented, errs.CodeNotImplemented, "terraform: "+what+" is not built yet.")
}

// reindexBatch is the number of archives one step reads.
const reindexBatch = 200

// RebuildResult counts what a step of the reindex did.
type RebuildResult struct {
	// Read and Written count the archives (the provider versions) read and the versions whose rows were written; one whose rows are as
	// it is counts as read alone.
	Read, Written int
	// Skipped counts the archives and provider versions left alone: a tombstoned number, a path that is no version's, and a provider
	// version whose stored files do not prove it. They are findings of the repository, not failures of the job.
	Skipped int
	// Next is the checkpoint to continue from and Done says the step reached the last archive.
	Next string
	Done bool
}

// add counts a step into a total.
func (r *RebuildResult) add(step RebuildResult) {
	r.Read += step.Read
	r.Written += step.Written
	r.Skipped += step.Skipped
}

// archiveAt is the identity a stored archive's path names: modules/<namespace>/<name>/<system>/<version>/archive.<type>, the package
// in lower case as the format writes it.
func archiveAt(p string) (name, ver, file string, ok bool) {
	seg := strings.Split(p, "/")
	if len(seg) != 6 || seg[0] != "modules" || (seg[5] != "archive.zip" && seg[5] != "archive.tar.gz") || !version.Valid(seg[4]) {
		return "", "", "", false
	}
	for _, s := range seg[1:4] {
		if s == "" || s != strings.ToLower(s) {
			return "", "", "", false
		}
	}
	return strings.Join(seg[1:4], "/"), seg[4], seg[5], true
}

// RebuildStep reads the next archives after the checkpoint (reindex_read.go) and writes their rows, all in one transaction.
func (s *Store) RebuildStep(ctx context.Context, repoID int64, checkpoint string) (RebuildResult, error) {
	res := RebuildResult{Next: checkpoint}
	after := q.TerraformArchivesAfterParams{RepoID: repoID, After: checkpoint, RowLimit: reindexBatch}
	var due []q.TerraformArchivesAfterRow
	if err := s.read(ctx, nil, func(qs *q.Queries) (err error) {
		due, err = qs.TerraformArchivesAfter(ctx, after)
		return err
	}); err != nil {
		return res, err
	}
	docs := s.moduleDocs(ctx, due, stepBytes)
	err := s.o.DB.InTx(ctx, func(tx meta.Tx) error {
		res = RebuildResult{Next: checkpoint}
		qs, err := txQueries(tx)
		if err != nil {
			return err
		}
		list, err := qs.TerraformArchivesAfter(ctx, after)
		if err != nil {
			return err
		}
		res, err = s.writeArchives(ctx, qs, repoID, list, docs, checkpoint)
		return err
	})
	return res, err
}

// writeArchives writes the rows of a step's archives and raises the revision of every package whose rows changed.
func (s *Store) writeArchives(ctx context.Context, qs *q.Queries, repoID int64, list []q.TerraformArchivesAfterRow, docs readOf[moduledoc.Module],
	checkpoint string,
) (RebuildResult, error) {
	res := RebuildResult{Next: checkpoint, Done: len(list) < reindexBatch}
	var names []string
	for _, a := range list {
		if name, _, _, ok := archiveAt(a.Path); ok {
			names = append(names, name)
		}
	}
	if err := lockPackages(ctx, qs, repoID, names); err != nil {
		return res, err
	}
	touched := map[string]bool{}
	for _, a := range list {
		name, outcome, err := s.rebuildOne(ctx, qs, repoID, a, docs)
		if err != nil {
			return res, err
		}
		if outcome == unread {
			res.Done = false
			break
		}
		res.count(a.Path, name, outcome, touched)
	}
	return res, bumpPackages(ctx, qs, repoID, touched)
}

// count counts what was done with the archive or the provider version that ends at the path.
func (r *RebuildResult) count(path, name string, outcome int, touched map[string]bool) {
	r.Next = path
	r.Read++
	switch outcome {
	case skipped:
		r.Skipped++
	case written:
		r.Written++
		touched[name] = true
	}
}

// lockPackages takes the package rows of a step before it writes the rows of their versions, as a publish and a removal do (Q-ARCH-207040).
func lockPackages(ctx context.Context, qs *q.Queries, repoID int64, names []string) error {
	_, err := qs.LockPackagesOfNames(ctx, q.LockPackagesOfNamesParams{RepoID: repoID, Names: names})
	return err
}

func bumpPackages(ctx context.Context, qs *q.Queries, repoID int64, touched map[string]bool) error {
	for name := range touched {
		if _, err := qs.TerraformBumpPackage(ctx, q.TerraformBumpPackageParams{RepoID: repoID, Name: name}); err != nil {
			return err
		}
	}
	return nil
}

// What rebuildOne did with an archive.
const (
	unchanged = iota
	written
	skipped
	unread // the step has not read a file of it: the next step begins with it
)

// rebuildOne writes the rows of one archive and returns its package and what it did.
func (s *Store) rebuildOne(ctx context.Context, qs *q.Queries, repoID int64, a q.TerraformArchivesAfterRow, docs readOf[moduledoc.Module]) (string, int, error) {
	name, ver, file, ok := archiveAt(a.Path)
	if !ok {
		return "", skipped, nil
	}
	dead, err := qs.TerraformTombstoned(ctx, q.TerraformTombstonedParams{RepoID: repoID, Name: name, Version: ver})
	if err != nil || dead {
		return "", skipped, err // a deleted number stays withheld, whatever archive is left behind (R-TF-003)
	}
	doc, ok, err := docs.of(a.Sha256)
	if err != nil || !ok {
		return "", unread, err
	}
	at := time.Now().UTC()
	if a.CreatedAt.Valid {
		at = a.CreatedAt.Time
	}
	v := rows.Version{
		RepoID: repoID, Name: name, Version: ver, Kind: rows.KindModule, SortKey: version.Key(ver), PublishedBy: a.CreatedBy, PublishedAt: at,
		Readme: doc.Readme, Interface: doc.Interface, Views: doc.Views, Files: []rows.File{{Name: file, ItemID: a.ItemID, Size: a.Size}},
	}
	copy(v.Files[0].SHA256[:], a.Sha256)
	wrote, err := putVersion(ctx, qs, v)
	if err != nil || !wrote {
		return name, unchanged, err
	}
	return name, written, nil
}

// BlobRanges reads a stored blob with ranged reads, not verified against its digest: a module's README is display text, and the archive
// was checked when it was stored. The composition root implements it over the blob store.
type BlobRanges interface {
	ReaderAt(ctx context.Context, sha256 []byte, size int64) io.ReaderAt
}

// moduleDoc reads what a stored module archive of a local repository documents (R-TF-022) as the publish read it: at the archive's
// root, through the bounded readers with the format's limits. An archive the readers refuse or that crosses a bound documents nothing,
// one whose read runs out of time what was read of it until then; a failure of the blob store fails the step, which the job runs again.
func (s *Store) moduleDoc(ctx context.Context, file string, sha256 []byte, size int64) (moduledoc.Module, error) {
	if s.o.Ranges == nil {
		return moduledoc.Module{}, errNotBuilt("the reindex of the modules without the blob store")
	}
	actx, cancel := moduledoc.Limits.Context(ctx)
	defer cancel()
	ra := s.o.Ranges.ReaderAt(actx, sha256, size)
	var doc moduledoc.Module
	var err error
	if file == "archive.zip" {
		doc, err = moduledoc.FromZip(actx, ra, size, moduledoc.Limits, "")
	} else {
		doc, err = moduledoc.FromTarGz(actx, io.NewSectionReader(ra, 0, size), moduledoc.Limits, "")
	}
	switch {
	case err == nil:
		return doc, nil
	case ctx.Err() != nil:
		return moduledoc.Module{}, ctx.Err()
	case untrusted.IsRefused(err) || untrusted.IsTooLarge(err) || errors.Is(err, context.DeadlineExceeded):
		return doc, nil // what was read before, as at the publish: nothing of an archive that does not open or of a tar archive
	}
	return moduledoc.Module{}, err
}

// reindexCheckpoint is the state of the job a drain resumes from: the last module archive, whether the modules are done, and the last
// file of the providers.
type reindexCheckpoint struct {
	After          string `json:"after"`
	ModulesDone    bool   `json:"modulesDone"`
	ProvidersAfter string `json:"providersAfter"`
}

// ReindexHandler is the handler of the job terraform-reindex: it reads the repository named by the job's target and steps through its
// module archives, then its provider versions, until the last (R-TF-011). A job about any other repository has nothing to rebuild.
func ReindexHandler(st *Store) jobs.Handler {
	return func(ctx context.Context, run *jobs.Run) error {
		repoID, err := strconv.ParseInt(run.TargetKey, 10, 64)
		if err != nil {
			return jobs.Permanent(errNotBuilt("a reindex without a repository"))
		}
		classes, err := q.New(run.DB()).TerraformReindexRepository(ctx, repoID)
		if err != nil {
			return err
		}
		if len(classes) == 0 || classes[0] != "local" {
			return nil
		}
		var cp reindexCheckpoint
		if _, err := run.LoadCheckpoint(&cp); err != nil {
			return err
		}
		var modules, providers RebuildResult
		for !cp.ModulesDone {
			res, err := st.RebuildStep(ctx, repoID, cp.After)
			if err != nil {
				return err
			}
			modules.add(res)
			cp.After, cp.ModulesDone = res.Next, res.Done
			if err := run.SaveCheckpoint(ctx, cp); err != nil {
				return err
			}
		}
		for {
			res, err := st.ProviderRebuildStep(ctx, repoID, cp.ProvidersAfter)
			if err != nil {
				return err
			}
			providers.add(res)
			cp.ProvidersAfter = res.Next
			if err := run.SaveCheckpoint(ctx, cp); err != nil {
				return err
			}
			if res.Done {
				break
			}
		}
		return run.SetResult(map[string]int{
			"read": modules.Read, "written": modules.Written, "skipped": modules.Skipped,
			"providersRead": providers.Read, "providersWritten": providers.Written, "providersSkipped": providers.Skipped,
		})
	}
}

// reindexTimeout bounds one attempt: it only stops a run that hangs.
const reindexTimeout = 30 * time.Minute

// The kinds of the format's jobs, declared because a format's data port enqueues them, also over the queue of a restore's replay, which
// writes only declared kinds (jobs.DeclaredQueue, Q-ARCH-1513); RegisterJobs adds their handlers.
var (
	reindexKind = jobs.DeclareKind(ReindexJobKind, jobs.KindSpec{Queue: "index", DedupMode: jobs.Coalesce, MaxAttempts: 5, Timeout: reindexTimeout})
	resignKind  = jobs.DeclareKind(ResignJobKind, jobs.KindSpec{Queue: "index", DedupMode: jobs.Coalesce, MaxAttempts: 5, Timeout: resignTimeout})
	docsKind    = jobs.DeclareKind(ProviderDocsJobKind, jobs.KindSpec{
		Queue: "index", DedupMode: jobs.Coalesce, MaxAttempts: docsAttempts, Timeout: docsTimeout,
	})
)

// RegisterJobs registers the kinds in the registry the composition root freezes. reindex is the handler of terraform-reindex
// ([ReindexHandler]), resign the one of terraform-resign ([ResignHandler]), docs the one of terraform-provider-docs
// ([ProviderDocsHandler]); nil answers the permanent not_implemented of a job nothing can run.
func RegisterJobs(r *jobs.Registry, reindex, resign, docs jobs.Handler) {
	if reindex == nil {
		reindex = func(context.Context, *jobs.Run) error { return jobs.Permanent(errNotBuilt("the reindex")) }
	}
	if resign == nil {
		resign = func(context.Context, *jobs.Run) error { return jobs.Permanent(errNotBuilt("the re-signing")) }
	}
	if docs == nil {
		docs = func(context.Context, *jobs.Run) error { return jobs.Permanent(errNotBuilt("the documentation fetch")) }
	}
	r.Register(reindexKind, reindex)
	r.Register(resignKind, resign)
	r.Register(docsKind, docs)
}
