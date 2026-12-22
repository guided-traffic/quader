package ansible

import (
	"context"
	"errors"
	"log/slog"
	"strconv"
	"time"

	"github.com/guided-traffic/quader/internal/formats/ansible/docgen"
	"github.com/guided-traffic/quader/internal/formats/ansible/rows"
	"github.com/guided-traffic/quader/internal/jobs"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
	"github.com/guided-traffic/quader/internal/observability"
)

// The reindex in the request (Q-ANS-166): a restore and a copy queue the narrowed reindex in their transaction (Q-ANS-159), and once
// that transaction has committed, the request itself writes the row and the documentation of the first versions it brought, within
// the bound below, so that the version is in the documents when the request answers. The queued job still runs and does the rest;
// it is queued a budget later, so that it normally finds the request's versions done.

const (
	// nowVersions, nowBytes and nowBudget bound the reindex in the request: the first four versions the request noted whose archives
	// hold at most 32 MiB together, read within five seconds. A version past the bound, and one the budget cuts short, are the queued
	// job's.
	nowVersions = 4
	nowBytes    = 32 << 20
	nowBudget   = 5 * time.Second
)

// withinBound reports whether the request reindexes a version whose archive holds size bytes after done versions whose archives held
// bytes together.
func withinBound(done int, held, size int64) bool {
	return done < nowVersions && held+size <= nowBytes
}

// nowVersion is a version a restore or a copy brought into a local repository.
type nowVersion struct {
	repoID        int64
	name, version string
}

// pending is the slot of a transaction that lists the versions its request reindexes once it committed. It is rewindable: a unit of a
// copy or a restore rolled back to its savepoint takes its versions back (Q-STOR-776).
type pending struct{ list []nowVersion }

type pendingKey struct{}

// Checkpoint implements meta.Rewindable.
func (p *pending) Checkpoint() func() {
	n := len(p.list)
	return func() { p.list = p.list[:n] }
}

var _ meta.Rewindable = (*pending)(nil)

// reindexes reports whether the request reindexes what it queues: the port has a reader of the stored archives.
func (s localStore) reindexes() bool { return s.o.Archives != nil }

// queueMissing enqueues the narrowed reindex in tx and notes the version for the request's own reindex once tx committed. A job that waits
// under the key already does at least as much, whole or narrowed, since both read what is missing when they run; it is left as it is,
// at the earlier of its run time and this one.
func (s localStore) queueMissing(ctx context.Context, tx meta.Tx, repoID int64, name, version, by string) error {
	var delay time.Duration
	if s.reindexes() {
		delay = nowBudget
		s.note(ctx, tx, nowVersion{repoID: repoID, name: name, version: version})
	}
	_, err := s.o.Jobs.Enqueue(ctx, tx, missingSpec(repoID, by, delay))
	return err
}

// missingSpec is the narrowed reindex of a repository (Q-ANS-159): what a restore, a copy and the replay of a restore's clearing queue.
func missingSpec(repoID int64, by string, delay time.Duration) jobs.EnqueueSpec {
	return jobs.EnqueueSpec{
		Kind: ReindexJobKind, Args: ReindexArgs{Missing: true}, DedupKey: ReindexDedupKey(repoID), TargetKind: "repository",
		TargetKey: strconv.FormatInt(repoID, 10), CreatedBy: by, Delay: delay,
	}
}

// note lists a version in the transaction's slot; the first registers the reindex that runs once the transaction committed. A retried
// attempt starts with an empty slot and notes again; a rolled-back one reindexes nothing.
func (s localStore) note(ctx context.Context, tx meta.Tx, v nowVersion) {
	p, _ := tx.Value(pendingKey{}).(*pending)
	if p == nil {
		p = new(pending)
		tx.SetValue(pendingKey{}, p)
		// The reindex belongs to the committed write, not to the attempt or the client's connection: its own budget bounds it.
		bg := context.WithoutCancel(ctx)
		tx.After(func() { s.reindexNow(bg, p.list) })
	}
	p.list = append(p.list, v)
}

// reindexNow writes the rows and the documentation of the versions in the order the request noted them, until four are done, the next
// archive would pass 32 MiB or the budget has passed. A failure ends it and is logged with the request's logger: the commit stands, and
// the queued job does what is left.
func (s localStore) reindexNow(ctx context.Context, list []nowVersion) {
	ctx, cancel := context.WithTimeout(ctx, nowBudget)
	defer cancel()
	done, held := 0, int64(0)
	for _, v := range list {
		a, found, err := s.archiveOf(ctx, v)
		if err == nil && found && !withinBound(done, held, a.Size) {
			return
		}
		if err == nil && found {
			err = s.reindexVersion(ctx, v, a)
			done, held = done+1, held+a.Size
		}
		if err != nil {
			level := slog.LevelWarn
			if errors.Is(err, context.DeadlineExceeded) {
				level = slog.LevelInfo
			}
			observability.LoggerFrom(ctx).Log(ctx, level, "ansible: the reindex in the request stopped; the queued reindex does the rest",
				"repository", v.repoID, "collection", v.name, "version", v.version, "error", err)
			return
		}
	}
}

// archiveOf reads the live archive of a version; found is false when it is gone again.
func (s localStore) archiveOf(ctx context.Context, v nowVersion) (q.AnsibleArchivesAfterRow, bool, error) {
	ns, coll, _ := splitName(v.name)
	var at []q.AnsibleArchiveAtRow
	err := s.read(ctx, nil, func(qs *q.Queries) (err error) {
		at, err = qs.AnsibleArchiveAt(ctx, q.AnsibleArchiveAtParams{RepoID: v.repoID, Path: archivePath(ns, coll, v.version)})
		return err
	})
	if err != nil || len(at) == 0 {
		return q.AnsibleArchivesAfterRow{}, false, err
	}
	return q.AnsibleArchivesAfterRow(at[0]), true, nil
}

// reindexVersion writes the row of a version whose archive has none, then its documentation where it has none current, as the job's
// steps do.
func (s localStore) reindexVersion(ctx context.Context, v nowVersion, a q.AnsibleArchivesAfterRow) error {
	if !a.HasRow {
		var res RebuildResult
		if err := s.rebuildArchive(ctx, v.repoID, s.o.Archives, a, &res); err != nil {
			return err
		}
	}
	dr, ok := s.o.Archives.(rows.DocsReader)
	if !ok {
		return nil
	}
	var stale []q.AnsibleDocsStaleVersionRow
	if err := s.read(ctx, nil, func(qs *q.Queries) (err error) {
		stale, err = qs.AnsibleDocsStaleVersion(ctx, q.AnsibleDocsStaleVersionParams{
			RepoID: v.repoID, Name: v.name, Version: v.version, Generator: docgen.Version,
		})
		return err
	}); err != nil || len(stale) == 0 {
		return err
	}
	return docsStore(s).rebuildVersionDocs(ctx, v.repoID, dr, q.AnsibleDocsStaleVersionsRow(stale[0]))
}
