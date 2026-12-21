package deb

import (
	"context"
	"errors"
	"fmt"
	"io"
	"time"

	"github.com/guided-traffic/quader/internal/cluster"
	"github.com/guided-traffic/quader/internal/formats/deb/control"
	"github.com/guided-traffic/quader/internal/formats/deb/rows"
	"github.com/guided-traffic/quader/internal/jobs"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
)

// The parse of an index writes a generation of its rows (formats/debian.md R-DEB-023, Q-DEB-175, Q-DEB-176):
//
//	claim   one short transaction: number the generation N of the index path, retire a pending one it supersedes
//	batch   per batchRows rows, one short transaction each: insert the rows of generation N and the cursor they reach
//	swap    one short transaction: N becomes the live generation, the one before it is retired
//	drop    per batchRows rows, one short transaction each: delete the rows of the retired generations
//
// No transaction is open while the index is fetched, decompressed or read, and a reader sees the live generation's rows until the swap.
// A crossed bound, a paragraph that does not read or a cancelled run retires N and drops its rows; what a stopped replica leaves, the
// remote's housekeeping drops (dropRetired). A pending generation is what a resumed parse continues (H-746): deb_remote_index_generations
// names, per index path of a directory, the generation N being written, the file and digest it is parsed from and how many paragraphs of
// that file its committed batches cover.

const (
	// parseStalled is how long a pending generation may go without a committed batch before it counts as stopped: no parse yields to it
	// any more (claim), and the housekeeping retires it and drops its rows. A batch commits every batchRows rows, within a second while
	// the parse runs.
	parseStalled = time.Minute
	// busyPoll is how often a parse outside the job looks whether the parse it waits for has ended.
	busyPoll = 250 * time.Millisecond
	// cleanupTimeout bounds the retirement and the deletion of a failed parse's generation, which run after its own context ended.
	cleanupTimeout = 30 * time.Second
)

// claimState is what the claim of a parse found.
type claimState int

const (
	claimed       claimState = iota // the generation is this parse's
	claimUpToDate                   // the live generation is this file's: nothing to parse
	claimBusy                       // another parse writes this file now
	claimOutdated                   // the release the directory holds now lists another file for the path
)

// errNotClaimed rolls back a claim that takes no generation.
var errNotClaimed = errors.New("the generation is not claimed")

// parseCursor is where the committed batches of a pending generation stand: the paragraphs of the file they cover, the rows and the
// skipped paragraphs among them, and the bytes of the long descriptions kept (the bound of maxDescriptionsBytes).
type parseCursor struct {
	Paragraphs       int64
	Entries, Skipped int
	DescriptionBytes int
}

// generations is the store a parse writes a generation through; pgGenerations is PostgreSQL's, a unit test gives its own.
type generations interface {
	// claim numbers a new pending generation of the index path, in one short transaction, and retires the pending one it supersedes.
	// job is the ID of the job the parse runs in, "" outside deb-remote-parse. A generation is taken only in the state claimed.
	claim(ctx context.Context, a ParseArgs, ref rows.IndexRef, job string) (gen int64, state claimState, err error)
	// later enqueues the parse of the index path again, to run once a parse that is busy now has ended or counts as stopped.
	later(ctx context.Context, a ParseArgs) error
	// batch commits one batch of rows of the generation with the cursor it reaches, in one short transaction. current is false when the
	// generation was retired (a newer parse supersedes it); nothing is written then.
	batch(ctx context.Context, a ParseArgs, gen int64, b *batch, md5s, texts []string, c parseCursor) (current bool, err error)
	// swap makes the generation the live one of the index path in one short transaction and retires the one it replaces. current is
	// false when the generation was retired meanwhile; nothing changes then. newer says that a release stored during the parse lists
	// another file than ref's for the path.
	swap(ctx context.Context, a ParseArgs, ref rows.IndexRef, gen int64, c parseCursor) (current, newer bool, err error)
	// retire retires the pending generation of a parse that failed.
	retire(ctx context.Context, a ParseArgs, gen int64) error
	// drop deletes the rows of the retired generations of the index path, a batch per transaction.
	drop(ctx context.Context, a ParseArgs) error
}

func (j *RemoteJobs) generations() generations {
	if j.gens != nil {
		return j.gens
	}
	return pgGenerations{s: j.Store, batchRows: j.batchRows()}
}

func (j *RemoteJobs) batchRows() int {
	if j.BatchRows > 0 {
		return j.BatchRows
	}
	return insertBatch
}

// writeGeneration parses an index file into a new generation of its path's rows and swaps it in; parsed says whether it did. again asks
// for another round: the release lists another file by now, or a newer parse superseded this one. A failure retires the generation and
// drops its rows; the live generation stays.
//
// A run of the job (job is its ID) that meets a parse of the same file outside the job yields to it and leaves a job for the case that
// it stops; a parse outside the job, whose caller reads the rows next, waits for the swap of the one it meets (Q-DEB-176).
func (j *RemoteJobs) writeGeneration(ctx context.Context, a ParseArgs, ref rows.IndexRef, body []byte, job string) (parsed, again bool, err error) {
	g := j.generations()
	gen, state, err := g.claim(ctx, a, ref, job)
	for ; err == nil && state == claimBusy; gen, state, err = g.claim(ctx, a, ref, job) {
		if job != "" {
			return false, false, g.later(ctx, a)
		}
		select {
		case <-ctx.Done():
			return false, false, ctx.Err()
		case <-time.After(busyPoll):
		}
	}
	if err != nil || state != claimed {
		return false, state == claimOutdated, err
	}
	c, current, err := j.fillGeneration(ctx, g, a, ref, gen, body)
	newer := false
	if err == nil && current {
		current, newer, err = g.swap(ctx, a, ref, gen, c)
	}
	if err != nil {
		cctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), cleanupTimeout)
		defer cancel()
		if rerr := errors.Join(g.retire(cctx, a, gen), g.drop(cctx, a)); rerr != nil {
			j.log().Warn("the rows of a failed parse are left to the housekeeping", "repository_id", a.RepoID, "dir", a.Dir, "index", a.Path,
				"generation", gen, "error", rerr)
		}
		return false, false, err
	}
	if !current {
		return false, true, nil // the parse that superseded this one deletes its rows
	}
	if err := g.drop(ctx, a); err != nil {
		j.log().Warn("the rows of a replaced generation are left to the housekeeping", "repository_id", a.RepoID, "dir", a.Dir,
			"index", a.Path, "error", err)
	}
	return true, newer, nil
}

// fillGeneration reads the index and commits its rows in batches. current is false when a newer parse superseded the generation.
func (j *RemoteJobs) fillGeneration(ctx context.Context, g generations, a ParseArgs, ref rows.IndexRef, gen int64, body []byte) (parseCursor, bool, error) {
	r, err := decompress(ref.File, body)
	if err != nil {
		return parseCursor{}, false, jobs.Permanent(err)
	}
	var (
		c parseCursor
		b batch
		// The long descriptions of the index (R-DEB-036, Q-CUR-269): an English translation's, or those a Packages record carries inline.
		d descriptions
	)
	written := int64(0) // the paragraphs the committed batches cover
	flush := func() (bool, error) {
		written = c.Paragraphs
		md5s, texts := d.taken()
		c.DescriptionBytes = d.bytes
		b.arg.RepoID, b.arg.Dir, b.arg.IndexPath, b.arg.Generation = a.RepoID, a.Dir, a.Path, gen
		current, err := g.batch(ctx, a, gen, &b, md5s, texts, c)
		b = batch{}
		if current && err == nil && j.AfterBatch != nil {
			j.AfterBatch()
		}
		return current, err
	}
	sources, translation := rows.IsSources(a.Path), rows.IsTranslation(a.Path)
	limit := maxIndexParagraphs
	if j.MaxParagraphs > 0 {
		limit = j.MaxParagraphs
	}
	size := j.batchRows()
	cr := control.NewReader(r, false)
	for {
		if err := ctx.Err(); err != nil {
			return c, false, err
		}
		p, err := cr.Next()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return c, false, jobs.Permanent(fmt.Errorf("the index does not read: %w", err))
		}
		if c.Paragraphs >= int64(limit) {
			return c, false, errTooMany
		}
		c.Paragraphs++
		n := 0
		switch {
		case translation:
			if translationEntry(p, &d) {
				n = 1
			}
		case sources:
			n = sourceEntries(p, &b)
		default:
			n = binaryEntryWith(p, &b, &d)
		}
		if n == 0 {
			c.Skipped++
		}
		c.Entries += n
		// A batch ends at a paragraph's end, so the cursor names the paragraph a resumed parse continues at.
		if b.n >= size || d.pending() >= size {
			if current, err := flush(); err != nil || !current {
				return c, current, err
			}
		}
	}
	current := true
	if written < c.Paragraphs {
		if current, err = flush(); err != nil {
			return c, current, err
		}
	}
	if current && d.full {
		j.log().Warn("an index holds more long descriptions than the parse keeps; the rest are not searched",
			"repository_id", a.RepoID, "dir", a.Dir, "index", a.Path, "bound_bytes", maxDescriptionsBytes)
	}
	return c, current, nil
}

// pgGenerations writes the generations of a remote's index rows in PostgreSQL.
type pgGenerations struct {
	s         *Store
	batchRows int
}

func (p pgGenerations) inTx(ctx context.Context, fn func(tx meta.Tx, qs *q.Queries) error) error {
	return p.s.o.DB.InTx(ctx, func(tx meta.Tx) error {
		qs, err := queries(tx)
		if err != nil {
			return err
		}
		return fn(tx, qs)
	})
}

func (p pgGenerations) claim(ctx context.Context, a ParseArgs, ref rows.IndexRef, job string) (int64, claimState, error) {
	var gen int64
	state := claimed
	not := func(s claimState) error { state = s; return errNotClaimed }
	err := p.inTx(ctx, func(tx meta.Tx, qs *q.Queries) error {
		// A parse that read an older release does not supersede the parse of the file the release lists now.
		listed, found, err := p.s.ListedFile(ctx, tx, a.RepoID, a.Dir, ref.File)
		if err != nil {
			return err
		}
		if !found || listed.SHA256 != ref.SHA256 {
			return not(claimOutdated)
		}
		row, err := qs.DebRemoteClaimIndex(ctx, q.DebRemoteClaimIndexParams{RepoID: a.RepoID, Dir: a.Dir, Path: a.Path})
		if err != nil {
			return err
		}
		if row.Live > 0 && len(row.LiveSha256) == 32 && sum32(row.LiveSha256) == ref.SHA256 {
			return not(claimUpToDate)
		}
		pending, err := qs.DebRemotePendingGeneration(ctx, q.DebRemotePendingGenerationParams{
			RepoID: a.RepoID, Dir: a.Dir, Path: a.Path, AliveSeconds: parseStalled.Seconds(),
		})
		if err != nil {
			return err
		}
		for _, pg := range pending {
			// Jobs of one index path never run together, so what another run of the job left pending has stopped: only a parse outside
			// the job makes a job yield.
			if pg.Alive && sum32(pg.Sha256) == ref.SHA256 && (job == "" || pg.Job == "") {
				return not(claimBusy)
			}
		}
		if _, err := qs.DebRemoteRetirePending(ctx, q.DebRemoteRetirePendingParams{RepoID: a.RepoID, Dir: a.Dir, Path: a.Path}); err != nil {
			return err
		}
		gen = row.Next
		return qs.DebRemoteStartGeneration(ctx, q.DebRemoteStartGenerationParams{
			RepoID: a.RepoID, Dir: a.Dir, Path: a.Path, Generation: gen, Sha256: ref.SHA256[:], File: ref.File, Job: job,
		})
	})
	if errors.Is(err, errNotClaimed) {
		return 0, state, nil
	}
	return gen, state, err
}

func (p pgGenerations) later(ctx context.Context, a ParseArgs) error {
	if p.s.o.Jobs == nil {
		return nil
	}
	return p.s.o.DB.InTx(ctx, func(tx meta.Tx) error {
		spec := parseSpec(a)
		spec.Delay = parseStalled
		_, err := p.s.o.Jobs.Enqueue(ctx, tx, spec)
		return err
	})
}

func (p pgGenerations) batch(ctx context.Context, a ParseArgs, gen int64, b *batch, md5s, texts []string, c parseCursor) (bool, error) {
	current := false
	err := p.inTx(ctx, func(_ meta.Tx, qs *q.Queries) error {
		// The progress first: its row lock orders the batch after a claim that retires the generation, which then finds no row.
		n, err := qs.DebRemoteGenerationProgress(ctx, q.DebRemoteGenerationProgressParams{
			RepoID: a.RepoID, Dir: a.Dir, Path: a.Path, Generation: gen, Paragraphs: c.Paragraphs,
			Entries: clamp32(c.Entries), Skipped: clamp32(c.Skipped), DescriptionBytes: int64(c.DescriptionBytes),
		})
		if err != nil || n == 0 {
			return err
		}
		current = true
		if b.n > 0 {
			if err := qs.DebRemoteInsertEntries(ctx, b.arg); err != nil {
				return err
			}
		}
		if len(md5s) == 0 {
			return nil
		}
		return qs.DebRemoteInsertDescriptions(ctx, q.DebRemoteInsertDescriptionsParams{
			RepoID: a.RepoID, Dir: a.Dir, IndexPath: a.Path, Generation: gen, Md5s: md5s, Texts: texts,
		})
	})
	return current && err == nil, err
}

func (p pgGenerations) swap(ctx context.Context, a ParseArgs, ref rows.IndexRef, gen int64, c parseCursor) (bool, bool, error) {
	current, newer := false, false
	err := p.inTx(ctx, func(tx meta.Tx, qs *q.Queries) error {
		// The lock of the directory orders the swap with the record of a new release: a release recorded after it enqueues the parse of
		// every index whose hash it changes against this generation (Q-DEB-36), and one recorded during the parse is read here.
		if err := lockDir(ctx, tx, a.RepoID, a.Dir); err != nil {
			return err
		}
		listed, found, err := p.s.ListedFile(ctx, tx, a.RepoID, a.Dir, ref.File)
		if err != nil {
			return err
		}
		newer = !found || listed.SHA256 != ref.SHA256
		n, err := qs.DebRemoteSwapGeneration(ctx, q.DebRemoteSwapGenerationParams{
			RepoID: a.RepoID, Dir: a.Dir, Path: a.Path, Generation: gen, Entries: clamp32(c.Entries), Skipped: clamp32(c.Skipped),
		})
		if err != nil || n == 0 {
			return err
		}
		current = true
		if rows.IsSources(a.Path) || rows.IsTranslation(a.Path) {
			return nil
		}
		// The files the remote cached before this parse get the record a fill writes when the rows exist (R-DEB-025, Q-DEB-13); the lock
		// waits for the fills that run now, whose files the record then reads, and a later fill reads these rows.
		if err := cluster.LockRepositoryKey(ctx, tx, cluster.LockDebRemoteCoordinates, a.RepoID, true); err != nil {
			return err
		}
		recorded, err := qs.DebRecordParsedCoordinates(ctx, q.DebRecordParsedCoordinatesParams{
			RepoID: a.RepoID, Dir: a.Dir, IndexPath: a.Path, Generation: gen,
		})
		if err != nil || recorded == 0 {
			return err
		}
		return enqueueVulnRescan(ctx, tx, qs, a.RepoID)
	})
	return current && err == nil, newer, err
}

func (p pgGenerations) retire(ctx context.Context, a ParseArgs, gen int64) error {
	return p.inTx(ctx, func(_ meta.Tx, qs *q.Queries) error {
		_, err := qs.DebRemoteRetirePending(ctx, q.DebRemoteRetirePendingParams{RepoID: a.RepoID, Dir: a.Dir, Path: a.Path, Generation: gen})
		return err
	})
}

func (p pgGenerations) drop(ctx context.Context, a ParseArgs) error {
	return p.s.dropRetired(ctx, a.RepoID, a.Dir, a.Path, 0, p.batchRows)
}

// dropRetired deletes the rows of a remote's retired generations, of one index path or (path "") of all, a batch per transaction,
// and then each generation's record. With stale above 0 a pending generation without a batch for that long is retired first.
func (s *Store) dropRetired(ctx context.Context, repoID int64, dir, path string, stale time.Duration, batchRows int) error {
	var list []q.DebRemoteRetiredGenerationsRow
	if err := s.o.DB.InTx(ctx, func(tx meta.Tx) error {
		qs, err := queries(tx)
		if err != nil {
			return err
		}
		list, err = qs.DebRemoteRetiredGenerations(ctx, q.DebRemoteRetiredGenerationsParams{
			RepoID: repoID, Dir: dir, Path: path, StaleSeconds: stale.Seconds(),
		})
		return err
	}); err != nil {
		return err
	}
	for _, g := range list {
		if err := s.dropGeneration(ctx, repoID, g.Dir, g.Path, g.Generation, batchRows); err != nil {
			return err
		}
	}
	return nil
}

func (s *Store) dropGeneration(ctx context.Context, repoID int64, dir, path string, gen int64, batchRows int) error {
	step := func(fn func(qs *q.Queries) (int64, error)) (int64, error) {
		var n int64
		err := s.o.DB.InTx(ctx, func(tx meta.Tx) error {
			qs, err := queries(tx)
			if err != nil {
				return err
			}
			n, err = fn(qs)
			return err
		})
		return n, err
	}
	limit := clamp32(batchRows)
	for _, del := range []func(qs *q.Queries) (int64, error){
		func(qs *q.Queries) (int64, error) {
			return qs.DebRemoteDeleteGenerationEntries(ctx, q.DebRemoteDeleteGenerationEntriesParams{RepoID: repoID, Dir: dir, Path: path, Generation: gen, Batch: limit})
		},
		func(qs *q.Queries) (int64, error) {
			return qs.DebRemoteDeleteGenerationDescriptions(ctx, q.DebRemoteDeleteGenerationDescriptionsParams{RepoID: repoID, Dir: dir, Path: path, Generation: gen, Batch: limit})
		},
	} {
		for {
			if err := ctx.Err(); err != nil {
				return err
			}
			n, err := step(del)
			if err != nil {
				return err
			}
			if n < int64(limit) {
				break
			}
		}
	}
	_, err := step(func(qs *q.Queries) (int64, error) {
		return 0, qs.DebRemoteForgetGeneration(ctx, q.DebRemoteForgetGenerationParams{RepoID: repoID, Dir: dir, Path: path, Generation: gen})
	})
	return err
}

// clamp32 is n as an int32 column takes it.
func clamp32(n int) int32 {
	return int32(min(max(n, 0), 1<<31-1)) //nolint:gosec // bounded above
}
