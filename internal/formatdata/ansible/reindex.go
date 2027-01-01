package ansible

import (
	"context"
	"encoding/json"
	"errors"
	"strconv"

	"github.com/guided-traffic/quader/internal/formats/ansible/collection"
	"github.com/guided-traffic/quader/internal/formats/ansible/rows"
	"github.com/guided-traffic/quader/internal/formats/ansible/version"
	"github.com/guided-traffic/quader/internal/jobs"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
	"github.com/guided-traffic/quader/internal/workmem"
)

// The reindex of a local repository (R-ANS-012, Q-ANS-26, Q-ANS-32): the job ansible-reindex reads the manifest of every stored archive
// and rewrites the version rows from it, creates the rows of archives that have none (an import by copy, a restore) and raises the
// revision of the collections it changed. It checkpoints by archive path and never changes stored bytes.

// Jobs enqueues a job in the caller's transaction; *jobs.Queue implements it.
type Jobs interface {
	Enqueue(ctx context.Context, tx meta.Tx, e jobs.EnqueueSpec) (jobs.Result, error)
	// Running returns the job that runs under a dedup key.
	Running(ctx context.Context, tx meta.Tx, key string) (jobs.Job, bool, error)
}

// ReindexDedupKey is the dedup key of the reindex job of a repository: "index:<repository id>", the key R-REPO-016 uses.
func ReindexDedupKey(repoID int64) string { return "index:" + strconv.FormatInt(repoID, 10) }

// ReindexArgs are the arguments of the job ansible-reindex (Q-ANS-159). Missing narrows it to what a restore and a copy leave behind: the
// archives without a version row, then, as every reindex, the versions without current documentation. The empty object is the whole
// reindex of R-REPO-016, which reads every archive.
type ReindexArgs struct {
	Missing bool `json:"missing,omitempty"`
}

// narrowed reports whether a job's arguments are the narrowed reindex.
func narrowed(args json.RawMessage) bool {
	var a ReindexArgs
	_ = json.Unmarshal(args, &a) //nolint:errcheck // arguments we wrote; a malformed one is the whole reindex
	return a.Missing
}

// ReindexKind is the kind of the job of the Ansible Galaxy reindex (R-REPO-016, Q-NUGET-183). It implements api/v1.Reindexer.
func (s *Store) ReindexKind() string { return ReindexJobKind }

// Reindex enqueues the reindex the endpoint asks for (R-REPO-016), in the caller's transaction. It implements api/v1.Reindexer. A
// whole reindex that waits or runs enqueues nothing and is reported as the conflict with that job. A narrowed one that waits is
// upgraded to the whole reindex and returned (Q-ARCH-384, Q-ANS-159); one that runs gets the whole reindex queued behind it.
func (s *Store) Reindex(ctx context.Context, tx meta.Tx, repoID int64, by string) (job jobs.Job, conflict bool, err error) {
	if s.o.Jobs == nil {
		return jobs.Job{}, false, errNotBuilt("the reindex queue")
	}
	key := ReindexDedupKey(repoID)
	if running, ok, err := s.o.Jobs.Running(ctx, tx, key); err != nil {
		return jobs.Job{}, false, err
	} else if ok && !narrowed(running.Args) {
		return running, true, nil
	}
	waitingWhole := false
	merge := func(waiting json.RawMessage) (json.RawMessage, bool) {
		if !narrowed(waiting) {
			waitingWhole = true
			return waiting, false
		}
		return json.RawMessage(`{}`), true
	}
	id := strconv.FormatInt(repoID, 10)
	res, err := s.o.Jobs.Enqueue(ctx, tx, jobs.EnqueueSpec{
		Kind: ReindexJobKind, DedupKey: key, TargetKind: "repository", TargetKey: id, CreatedBy: by, MergeArgs: merge,
	})
	if err != nil {
		return jobs.Job{}, false, err
	}
	return res.Job, !res.Created && waitingWhole, nil
}

// reindexBatch is the number of archives one step reads.
const reindexBatch = 50

// RebuildResult counts what a step of the reindex did.
type RebuildResult struct {
	// Read, Created and Rewritten count the archives read, the rows created and the rows rewritten.
	Read, Created, Rewritten int
	// Skipped counts the archives left alone: a tombstoned number, a path that is not the canonical path of the archive's identity and
	// an archive the reader refused. They are findings of the repository, not failures of the job.
	Skipped int
	// Next is the checkpoint to continue from and Done says the step reached the last archive.
	Next string
	Done bool
}

// RebuildRows is one step of the whole job (the LocalStore method): see [Store.RebuildStep].
func (s localStore) RebuildRows(ctx context.Context, repoID int64, reader rows.ArchiveReader, checkpoint string) (string, bool, error) {
	res, err := s.RebuildStep(ctx, repoID, reader, checkpoint, false)
	return res.Next, res.Done, err
}

// RebuildStep reads the next archives after the checkpoint and rewrites their rows; missingOnly reads only those without a row (the
// narrowed reindex, Q-ANS-159). Each archive is one transaction of its own, so a drain between two leaves rows that are all current.
func (s localStore) RebuildStep(ctx context.Context, repoID int64, reader rows.ArchiveReader, checkpoint string, missingOnly bool) (RebuildResult, error) {
	var list []q.AnsibleArchivesAfterRow
	if err := s.read(ctx, nil, func(qs *q.Queries) (err error) {
		list, err = qs.AnsibleArchivesAfter(ctx, q.AnsibleArchivesAfterParams{
			RepoID: repoID, After: checkpoint, MissingOnly: missingOnly, RowLimit: reindexBatch,
		})
		return err
	}); err != nil {
		return RebuildResult{}, err
	}
	res := RebuildResult{Next: checkpoint, Done: len(list) < reindexBatch}
	for _, a := range list {
		res.Next = a.Path
		res.Read++
		if err := s.rebuildArchive(ctx, repoID, reader, a, &res); err != nil {
			return res, err
		}
	}
	return res, nil
}

// rebuildArchive reads one archive and writes its row, counting the outcome in res. An archive the reader refuses, a version that does
// not parse and a path that is not the canonical path of the archive's identity are skipped.
func (s localStore) rebuildArchive(ctx context.Context, repoID int64, reader rows.ArchiveReader, a q.AnsibleArchivesAfterRow, res *RebuildResult) error {
	ctx, end := workmem.Scope(ctx) // what the read charges to the replica's memory ends with the archive (Q-ARCH-179560)
	defer end()
	facts, err := reader.ReadArchive(ctx, rows.ArchiveRef{ItemID: a.ItemID, Path: a.Path, SHA256: digestOf(a.Sha256), Size: a.Size})
	if err != nil {
		var ce *collection.Error
		if errors.As(err, &ce) {
			res.Skipped++
			return nil
		}
		return err
	}
	name := facts.Namespace + "." + facts.Name
	sv, verr := version.Parse(facts.Version)
	if verr != nil || a.Path != archivePath(facts.Namespace, facts.Name, facts.Version) {
		res.Skipped++
		return nil //nolint:nilerr // an archive whose identity is not its path's is a finding of the repository, counted, not a failure
	}
	created, rewritten, skipped, err := s.rebuildOne(ctx, repoID, a, name, facts, sv)
	if err != nil {
		return err
	}
	switch {
	case skipped:
		res.Skipped++
	case created:
		res.Created++
	case rewritten:
		res.Rewritten++
	}
	return nil
}

// archivePath is the canonical path of a collection version's archive.
func archivePath(ns, name, version string) string {
	return "collections/" + ns + "/" + name + "/" + collection.FileName(ns, name, version)
}

func (s localStore) rebuildOne(ctx context.Context, repoID int64, a q.AnsibleArchivesAfterRow, name string, facts rows.ArchiveFacts, sv version.Semver) (created, rewritten, skipped bool, err error) {
	err = s.o.DB.InTx(ctx, func(tx meta.Tx) error {
		qs, err := txQueries(tx)
		if err != nil {
			return err
		}
		created, rewritten, skipped, err = writeArchive(ctx, qs, repoID, a, name, facts, sv)
		return err
	})
	return created, rewritten, skipped, err
}

// writeArchive writes the row of one archive and raises the revision of its package. It takes the package's row first, as a publish and a
// removal do (Q-ARCH-207040).
func writeArchive(ctx context.Context, qs *q.Queries, repoID int64, a q.AnsibleArchivesAfterRow, name string, facts rows.ArchiveFacts, sv version.Semver) (created, rewritten, skipped bool, err error) {
	if _, err := qs.LockPackage(ctx, q.LockPackageParams{RepoID: repoID, Name: name}); err != nil {
		return false, false, false, err
	}
	if t, err := qs.AnsibleGetTombstone(ctx, q.AnsibleGetTombstoneParams{RepoID: repoID, Name: name, Version: version.Number(facts.Version)}); err != nil {
		return created, rewritten, skipped, err
	} else if len(t) > 0 {
		skipped = true // a deleted number stays withheld, whatever archive is left behind (R-ANS-029)
		return created, rewritten, skipped, nil
	}
	deps, err := jsonOf(facts.Dependencies)
	if err != nil {
		return created, rewritten, skipped, err
	}
	info := facts.Info
	if len(info) == 0 {
		info = []byte(`{}`)
	}
	sa, sb, sc := CollectionSearch(name, info)
	if a.HasRow {
		n, err := qs.AnsibleRewriteVersion(ctx, q.AnsibleRewriteVersionParams{
			SortKey: version.SortKey(sv), RequiresAnsible: facts.RequiresAnsible, Dependencies: deps, CollectionInfo: info, ItemID: a.ItemID,
			SearchA: sa, SearchB: sb, SearchC: sc,
		})
		if err != nil || n == 0 {
			return created, rewritten, skipped, err
		}
		rewritten = true
	} else {
		if err := qs.AnsibleInsertVersionFromItem(ctx, q.AnsibleInsertVersionFromItemParams{
			Name: name, Version: facts.Version, SortKey: version.SortKey(sv), RequiresAnsible: facts.RequiresAnsible, Dependencies: deps,
			CollectionInfo: info, ItemID: a.ItemID, SearchA: sa, SearchB: sb, SearchC: sc,
		}); err != nil {
			return created, rewritten, skipped, err
		}
		created = true
	}
	// Who depends on what (R-API-086) and the runtime it declares (R-VULN-038): the archive's manifest, as the reindex read it again.
	if err := putFacts(ctx, qs, a.ItemID, Dependencies(facts.Dependencies), facts.RequiresAnsible); err != nil {
		return created, rewritten, skipped, err
	}
	_, err = qs.AnsibleBumpPackage(ctx, q.AnsibleBumpPackageParams{RepoID: repoID, Name: name})
	return created, rewritten, skipped, err
}

// remoteArchiveTexts is the reindex of a remote repository (R-ANS-053, R-ANS-063, R-ANS-052): the texts of every cached archive that was not
// read by this generator; the rest of a remote's documentation is the upstream's and is not read from the archive. A reader
// without ReadArchiveTexts reads nothing.
func remoteArchiveTexts(ctx context.Context, run *jobs.Run, st *Store, reader rows.ArchiveReader, repoID int64, cp *reindexCheckpoint) error {
	tr, ok := reader.(rows.ArchiveTextsReader)
	if !ok {
		return nil
	}
	for {
		next, done, err := st.RebuildArchiveTexts(ctx, repoID, tr, cp.DocsAfter)
		if err != nil {
			return err
		}
		cp.DocsAfter = next
		if err := run.SaveCheckpoint(ctx, cp); err != nil {
			return err
		}
		if done {
			return nil
		}
	}
}

// reindexCheckpoint is the state of the job a drain resumes from.
type reindexCheckpoint struct {
	After string `json:"after"`
	// RowsDone says the version rows are rebuilt; DocsAfter is the checkpoint of the documentation step that follows (R-ANS-044).
	RowsDone  bool   `json:"rowsDone,omitempty"`
	DocsAfter string `json:"docsAfter,omitempty"`
	// RolesAfter is the item of the last role archive a remote's reindex read.
	RolesAfter int64 `json:"rolesAfter,omitempty"`
}

// ReindexHandler is the handler of the job ansible-reindex: it reads the repository named by the job's target and steps through its
// archives with reader until the last (R-ANS-012). For a remote repository it reads the changelogs, the fragments and the roles' argument
// specs of the cached collection archives (R-ANS-053, R-ANS-063, R-ANS-052) and the facts of the cached role archives (R-ANS-056); a job
// for any other repository has nothing to rebuild (the endpoint refuses a virtual one, R-REPO-016).
func ReindexHandler(st *Store, reader rows.ArchiveReader) jobs.Handler {
	return func(ctx context.Context, run *jobs.Run) error {
		repoID, err := strconv.ParseInt(run.TargetKey, 10, 64)
		if err != nil {
			return jobs.Permanent(errNotBuilt("a reindex without a repository"))
		}
		classes, err := q.New(run.DB()).AnsibleReindexRepository(ctx, repoID)
		if err != nil {
			return err
		}
		var cp reindexCheckpoint
		if _, err := run.LoadCheckpoint(&cp); err != nil {
			return err
		}
		switch {
		case len(classes) == 1 && classes[0] == "remote":
			if err := remoteArchiveTexts(ctx, run, st, reader, repoID, &cp); err != nil {
				return err
			}
			return remoteRoleArchives(ctx, run, st, reader, repoID, &cp)
		case len(classes) == 0 || classes[0] != "local":
			return nil
		}
		var total RebuildResult
		missing := narrowed(run.Args)
		for !cp.RowsDone {
			res, err := st.RebuildStep(ctx, repoID, reader, cp.After, missing)
			total.Read += res.Read
			total.Created += res.Created
			total.Rewritten += res.Rewritten
			total.Skipped += res.Skipped
			if err != nil {
				return err
			}
			cp.After, cp.RowsDone = res.Next, res.Done
			if err := run.SaveCheckpoint(ctx, cp); err != nil {
				return err
			}
		}
		for {
			next, done, err := st.RebuildDocs(ctx, repoID, reader, cp.DocsAfter)
			if err != nil {
				return err
			}
			cp.DocsAfter = next
			if err := run.SaveCheckpoint(ctx, cp); err != nil {
				return err
			}
			if done {
				break
			}
		}
		return run.SetResult(map[string]int{"read": total.Read, "created": total.Created, "rewritten": total.Rewritten, "skipped": total.Skipped})
	}
}
