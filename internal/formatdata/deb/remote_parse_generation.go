package deb

import (
	"bufio"
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"strings"
	"time"

	"github.com/guided-traffic/quader/internal/cluster"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats/deb/control"
	"github.com/guided-traffic/quader/internal/formats/deb/rows"
	"github.com/guided-traffic/quader/internal/formats/untrusted"
	"github.com/guided-traffic/quader/internal/jobs"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
)

// The parse of an index writes a generation of its rows (formats/debian.md R-DEB-023, Q-DEB-175, Q-DEB-176, Q-DEB-179):
//
//	claim   one short transaction: take the pending generation of the same file over, or number the generation N and retire a pending
//	        one it supersedes
//	batch   per batchRows rows, one short transaction each: insert the rows of generation N and the cursor they reach
//	swap    one short transaction: N becomes the live generation, the one before it is retired
//	drop    per batchRows rows, one short transaction each: delete the rows of the retired generations
//
// No transaction is open while the index is fetched, decompressed or read, and a reader sees the live generation's rows until the swap.
//
// A parse that is cut (a drain, a killed worker, an error of the database or the object store) leaves its generation pending with the
// cursor, the paragraphs its committed batches cover, and the next parse of the same file continues there: it reads the file from its
// start, skips those paragraphs and writes the rest. A crossed bound or a paragraph that does not read ends the generation: N is retired
// and its rows are dropped, since every attempt would end the same. What nobody continues the remote's housekeeping drops (dropRetired).

const (
	// parseStalled is how long a pending generation may go without a committed batch before it counts as stopped: no parse yields to it
	// any more (claim). A batch commits every batchRows rows, within a second while the parse runs.
	parseStalled = time.Minute
	// parseKept is how long the housekeeping leaves a stopped generation whose file the release still lists: the time a parse has to
	// continue it (Q-DEB-180). One whose file the release lists no more goes after parseStalled.
	parseKept = 24 * time.Hour
	// cutGrace is how long the batch in flight and the paragraphs read since have to commit after the run was cancelled: a drain cancels
	// a job a few seconds before the replica's deadline (R-ARCH-024).
	cutGrace = 4 * time.Second
	// releaseTimeout bounds the transaction that lets a cut parse's generation go; without it the next parse waits parseStalled.
	releaseTimeout = 2 * time.Second
	// busyPoll is how often a parse outside the job looks whether the parse it waits for has ended.
	busyPoll = 250 * time.Millisecond
	// cleanupTimeout bounds the retirement and the deletion of a failed parse's generation, which run after its own context ended.
	cleanupTimeout = 30 * time.Second
)

// parseKind is what a parse runs in, the kind of its writer.
type parseKind string

const (
	parseInJob  parseKind = "job"  // the job deb-remote-parse: one at a time per index path (its key)
	parseInPass parseKind = "pass" // a mirror's pass: one at a time per repository (its fence)
	parseInRead parseKind = "read" // a person's read of the index (ReadIndex)
)

// alone reports whether two parses of the kind never write one index path at the same time: what another one left pending has stopped,
// however short its last batch lies back.
func (k parseKind) alone() bool { return k == parseInJob || k == parseInPass }

// writes reports whether the writer of a generation is of the kind.
func (k parseKind) writes(writer string) bool { return strings.HasPrefix(writer, string(k)+":") }

// token names one run of the kind as the writer of a generation.
func (k parseKind) token() string {
	b := make([]byte, 8)
	_, _ = rand.Read(b) // never fails
	return string(k) + ":" + hex.EncodeToString(b)
}

// ParseTuning changes how the parses of a store run; the zero value is how they run in a replica. A test sets it ([Store.TuneParses]).
type ParseTuning struct {
	// BatchRows is how many rows one transaction of a parse writes or deletes (Q-DEB-175); 0 is 5,000.
	BatchRows int
	// MaxParagraphs bounds the paragraphs of one index; 0 is the bound of R-DEB-034, 1,000,000.
	MaxParagraphs int
	// AfterBatch is called after each committed batch with the parse's context, the index path and the paragraphs its batches cover;
	// nil calls nothing.
	AfterBatch func(ctx context.Context, path string, paragraphs int64)
}

// TuneParses sets how every parse of the store runs from here on.
func (s *Store) TuneParses(t ParseTuning) { s.remoteStore.parses.Store(&t) }

func (j *RemoteJobs) tuned() ParseTuning {
	if j.Store != nil {
		if t := j.Store.remoteStore.parses.Load(); t != nil {
			return *t
		}
	}
	return j.Tuning
}

// The results of an index a parse took on (quader_deb_remote_index_parses_total, R-DEB-033).
const (
	IndexRead       = "read"       // parsed from its first paragraph
	IndexContinued  = "continued"  // parsed from the cursor a cut parse left
	IndexSuperseded = "superseded" // a pending generation given up: the release lists another file by now
)

// CountIndexes binds the replica's counter of the indexes its parses took on by their result, IndexRead, IndexContinued or
// IndexSuperseded, whichever job, pass or person's read they run in.
func (s *Store) CountIndexes(count func(result string)) { s.remoteStore.indexCount.Store(&count) }

func (j *RemoteJobs) countIndex(result string) {
	if j.Store == nil {
		return
	}
	if count := j.Store.remoteStore.indexCount.Load(); count != nil {
		(*count)(result)
	}
}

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

// claim is the generation a parse writes.
type claim struct {
	gen    int64
	writer string
	// from is the cursor the parse continues at: the paragraphs whose rows the generation holds already, 0 for a new one.
	from int64
	// superseded says that the claim gave up a pending generation of another file.
	superseded bool
	// readUS is the time the rows count for once they are the live ones (RemoteJobs.readAt).
	readUS int64
}

// generations is the store a parse writes a generation through; pgGenerations is PostgreSQL's, a unit test gives its own. Every method
// that writes a generation names its writer: nothing is written once another run took the generation over.
type generations interface {
	// claim takes over the pending generation of the index path when it is of ref's file and nobody writes it, else numbers a new one and
	// retires the pending one it supersedes, in one short transaction. A generation is taken only in the state claimed.
	claim(ctx context.Context, a ParseArgs, ref rows.IndexRef, kind parseKind) (c claim, state claimState, err error)
	// later enqueues the parse of the index path again, to run once a parse that is busy now has ended or counts as stopped.
	later(ctx context.Context, a ParseArgs) error
	// batch commits one batch of rows of the generation with the cursor it reaches, in one short transaction. current is false when the
	// generation was retired (a newer parse supersedes it) or taken over; nothing is written then.
	batch(ctx context.Context, a ParseArgs, c claim, b *batch, md5s, texts []string, to parseCursor) (current bool, err error)
	// swap makes the generation the live one of the index path in one short transaction and retires the one it replaces. current is
	// false when the generation was retired or taken over meanwhile; nothing changes then. newer says that a release stored during the
	// parse lists another file than ref's for the path.
	swap(ctx context.Context, a ParseArgs, ref rows.IndexRef, c claim, to parseCursor) (current, newer bool, err error)
	// release lets the pending generation of a parse that was cut go, for the next parse of the file to continue.
	release(ctx context.Context, a ParseArgs, c claim) error
	// retire retires the pending generation of a parse that failed.
	retire(ctx context.Context, a ParseArgs, c claim) error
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
	if n := j.tuned().BatchRows; n > 0 {
		return n
	}
	return insertBatch
}

// writeGeneration parses an index file into a generation of its path's rows and swaps it in; parsed says whether it did. again asks for
// another round: the release lists another file by now, or another parse has the generation. A failure that every attempt repeats
// retires the generation and drops its rows, any other leaves it for the next parse to continue; the live generation stays.
//
// A run of the job that meets a parse of the same file outside the job yields to it and leaves a job for the case that it stops; a parse
// outside the job, whose caller reads the rows next, waits for the swap of the one it meets (Q-DEB-176). readUS is the time the rows count
// for (readAt).
func (j *RemoteJobs) writeGeneration(ctx context.Context, a ParseArgs, ref rows.IndexRef, file indexFile, kind parseKind, readUS int64) (parsed, again bool, err error) {
	g := j.generations()
	cl, state, err := g.claim(ctx, a, ref, kind)
	for ; err == nil && state == claimBusy; cl, state, err = g.claim(ctx, a, ref, kind) {
		if kind == parseInJob {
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
	cl.readUS = readUS
	j.claimedIndex(a, cl)
	c, current, err := j.fillGeneration(ctx, g, a, ref, cl, file)
	newer := false
	if err == nil && current {
		current, newer, err = g.swap(ctx, a, ref, cl, c)
	}
	if err != nil {
		j.stopGeneration(ctx, g, a, cl, err)
		return false, false, err
	}
	if !current {
		return false, true, nil // the parse that has the generation, or superseded it, deletes its rows
	}
	if err := g.drop(ctx, a); err != nil {
		j.log().Warn("the rows of a replaced generation are left to the housekeeping", "repository_id", a.RepoID, "dir", a.Dir,
			"index", a.Path, "error", err)
	}
	return true, newer, nil
}

// claimedIndex counts and logs what a claim began: a parse from the start or one continued, and a generation it gave up.
func (j *RemoteJobs) claimedIndex(a ParseArgs, cl claim) {
	log := j.log().With("repository_id", a.RepoID, "dir", a.Dir, "index", a.Path, "generation", cl.gen)
	if cl.superseded {
		j.countIndex(IndexSuperseded)
		log.Info("a stopped parse of an index is given up: the release lists another file")
	}
	if cl.from == 0 {
		j.countIndex(IndexRead)
		return
	}
	j.countIndex(IndexContinued)
	log.Info("the parse of an index continues where it was cut", "paragraphs", cl.from)
}

// stopGeneration ends a parse that did not reach its swap. An error that every attempt repeats, a file whose stored copy is damaged
// among them, retires the generation and drops its rows; after any other error the generation stays with its cursor and has no writer.
func (j *RemoteJobs) stopGeneration(ctx context.Context, g generations, a ParseArgs, cl claim, cause error) {
	log := j.log().With("repository_id", a.RepoID, "dir", a.Dir, "index", a.Path, "generation", cl.gen)
	if jobs.IsPermanent(cause) || errors.Is(cause, errDamagedIndex) {
		cctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), cleanupTimeout)
		defer cancel()
		if err := errors.Join(g.retire(cctx, a, cl), g.drop(cctx, a)); err != nil {
			log.Warn("the rows of a failed parse are left to the housekeeping", "error", err)
		}
		return
	}
	cctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), releaseTimeout)
	defer cancel()
	if err := g.release(cctx, a, cl); err != nil {
		log.Warn("a cut parse of an index could not let its rows go; the next parse waits until they count as stopped", "error", err)
		return
	}
	log.Info("the parse of an index was cut; the next one continues it", "error", cause)
}

// indexFile is the compressed file of an index: open starts a stream of it from its first byte.
type indexFile func(ctx context.Context) (io.ReadCloser, error)

// errDamagedIndex is the failure of an index whose stored copy does not read as its digest says.
var errDamagedIndex = errors.New("the stored copy of the index is damaged")

// source is the compressed stream of an index; it keeps the error the store gave, so that a failed read is told from a file that does
// not decompress.
type source struct {
	r   io.Reader
	err error
}

func (s *source) Read(p []byte) (int, error) {
	n, err := s.r.Read(p)
	if err != nil && !errors.Is(err, io.EOF) {
		s.err = err
	}
	return n, err
}

// fault is the error of a read of the index: the end of the run, the store's failure or the memory guard's refusal (the parse was
// cut), or the file's own (permanent).
func (s *source) fault(ctx context.Context, err error) error {
	switch {
	case ctx.Err() != nil:
		return ctx.Err()
	case s.err != nil && errs.ContentLost(s.err):
		return fmt.Errorf("%w: %w", errDamagedIndex, s.err)
	case s.err != nil:
		return s.err
	case untrusted.NoRoom(err):
		return err
	}
	return jobs.Permanent(fmt.Errorf("the index does not read: %w", err))
}

// outlive is a context that ends grace after ctx did: what is being written when a run is cancelled commits.
func outlive(ctx context.Context, grace time.Duration) (context.Context, context.CancelFunc) {
	out, cancel := context.WithCancel(context.WithoutCancel(ctx))
	stop := context.AfterFunc(ctx, func() {
		select {
		case <-time.After(grace):
			cancel()
		case <-out.Done():
		}
	})
	return out, func() {
		stop()
		cancel()
	}
}

// indexRows is a parse of one index on its way: the cursor it reached, the rows since the last committed batch, and the long
// descriptions of the index (R-DEB-036, Q-CUR-269), an English translation's or those a Packages record carries inline.
type indexRows struct {
	c       parseCursor
	b       batch
	d       descriptions
	written int64 // the paragraphs the generation holds the rows of
}

// take adds the rows of the next paragraph.
func (x *indexRows) take(p control.Paragraph, sources, translation bool) {
	x.c.Paragraphs++
	n := 0
	switch {
	case translation:
		if translationEntry(p, &x.d) {
			n = 1
		}
	case sources:
		n = sourceEntries(p, &x.b)
	default:
		n = binaryEntryWith(p, &x.b, &x.d)
	}
	if n == 0 {
		x.c.Skipped++
	}
	x.c.Entries += n
}

// fillGeneration reads the index and commits its rows in batches, from the claim's cursor on: the paragraphs before it are read, counted
// and not written again. current is false when another parse superseded the generation or took it over. A run that is cut commits what it
// read since its last batch.
func (j *RemoteJobs) fillGeneration(ctx context.Context, g generations, a ParseArgs, ref rows.IndexRef, cl claim, file indexFile) (parseCursor, bool, error) {
	body, err := file(ctx)
	if err != nil {
		return parseCursor{}, false, err
	}
	defer func() { _ = body.Close() }()
	src := &source{r: body}
	r, err := decompress(ctx, ref.File, bufio.NewReaderSize(src, 64<<10))
	if err != nil {
		return parseCursor{}, false, src.fault(ctx, err)
	}
	wctx, done := outlive(ctx, cutGrace)
	defer done()
	tuning := j.tuned()
	var x indexRows
	flush := func() (bool, error) {
		x.written = x.c.Paragraphs
		md5s, texts := x.d.taken()
		x.c.DescriptionBytes = x.d.bytes
		x.b.arg.RepoID, x.b.arg.Dir, x.b.arg.IndexPath, x.b.arg.Generation = a.RepoID, a.Dir, a.Path, cl.gen
		current, err := g.batch(wctx, a, cl, &x.b, md5s, texts, x.c)
		x.b = batch{}
		if current && err == nil && tuning.AfterBatch != nil {
			tuning.AfterBatch(ctx, a.Path, x.c.Paragraphs)
		}
		return current, err
	}
	cut := func(err error) (parseCursor, bool, error) {
		if !jobs.IsPermanent(err) && !errors.Is(err, errDamagedIndex) && x.written < x.c.Paragraphs {
			if _, ferr := flush(); ferr != nil {
				j.log().Warn("the last rows of a cut parse are not kept", "repository_id", a.RepoID, "dir", a.Dir, "index", a.Path, "error", ferr)
			}
		}
		return x.c, false, err
	}
	sources, translation := rows.IsSources(a.Path), rows.IsTranslation(a.Path)
	limit := int64(maxIndexParagraphs)
	if tuning.MaxParagraphs > 0 {
		limit = int64(tuning.MaxParagraphs)
	}
	size := j.batchRows()
	cr := control.NewReader(untrusted.WithContext(ctx, r), false)
	for {
		if err := ctx.Err(); err != nil {
			return cut(err)
		}
		p, err := cr.Next()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return cut(src.fault(ctx, err))
		}
		if x.c.Paragraphs >= limit {
			return x.c, false, errTooMany
		}
		x.take(p, sources, translation)
		full := x.b.n >= size || x.d.pending() >= size
		if x.c.Paragraphs <= cl.from {
			// The generation holds these rows: only the counts and the descriptions seen are built again.
			if x.written = x.c.Paragraphs; full || x.written == cl.from {
				x.b = batch{}
				x.d.taken()
			}
			continue
		}
		// A batch ends at a paragraph's end, so the cursor names the paragraph a resumed parse continues at.
		if full {
			if current, err := flush(); err != nil || !current {
				return x.c, current, err
			}
		}
	}
	current := true
	if x.written < x.c.Paragraphs {
		if current, err = flush(); err != nil {
			return x.c, current, err
		}
	}
	if current && x.d.full {
		j.log().Warn("an index holds more long descriptions than the parse keeps; the rest are not searched",
			"repository_id", a.RepoID, "dir", a.Dir, "index", a.Path, "bound_bytes", maxDescriptionsBytes)
	}
	return x.c, current, nil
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

func (p pgGenerations) claim(ctx context.Context, a ParseArgs, ref rows.IndexRef, kind parseKind) (claim, claimState, error) {
	var c claim
	state := claimed
	not := func(s claimState) error { state = s; return errNotClaimed }
	err := p.inTx(ctx, func(tx meta.Tx, qs *q.Queries) error {
		c, state = claim{writer: kind.token()}, claimed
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
		for _, pg := range pending { // one at most
			switch pendingFor(sum32(pg.Sha256) == ref.SHA256, pg.Writer, pg.Alive, kind) {
			case pendingBusy:
				return not(claimBusy)
			case pendingContinued:
				c.gen = pg.Generation
				c.from, err = qs.DebRemoteTakeGeneration(ctx, q.DebRemoteTakeGenerationParams{
					RepoID: a.RepoID, Dir: a.Dir, Path: a.Path, Generation: pg.Generation, Writer: c.writer,
				})
				return err
			case pendingSuperseded:
				c.superseded = true
			}
		}
		if _, err := qs.DebRemoteRetirePending(ctx, q.DebRemoteRetirePendingParams{RepoID: a.RepoID, Dir: a.Dir, Path: a.Path}); err != nil {
			return err
		}
		c.gen = row.Next
		return qs.DebRemoteStartGeneration(ctx, q.DebRemoteStartGenerationParams{
			RepoID: a.RepoID, Dir: a.Dir, Path: a.Path, Generation: c.gen, Sha256: ref.SHA256[:], File: ref.File, Writer: c.writer,
		})
	})
	if errors.Is(err, errNotClaimed) {
		return claim{}, state, nil
	}
	return c, state, err
}

// pendingState is what a claim does with the pending generation it finds.
type pendingState int

const (
	pendingSuperseded pendingState = iota // it is of another file: it is given up
	pendingBusy                           // another parse writes it now
	pendingContinued                      // its parse has stopped: this one continues it
)

// pendingFor decides what a parse of the kind does with a pending generation (Q-DEB-179): sameFile says that it is of the file the
// release lists, writer who writes it, "" once its parse let it go, and alive that a batch of it committed within parseStalled.
func pendingFor(sameFile bool, writer string, alive bool, kind parseKind) pendingState {
	switch {
	case !sameFile:
		return pendingSuperseded
	case writer == "" || !alive || (kind.alone() && kind.writes(writer)):
		return pendingContinued
	}
	return pendingBusy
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

func (p pgGenerations) batch(ctx context.Context, a ParseArgs, cl claim, b *batch, md5s, texts []string, c parseCursor) (bool, error) {
	current := false
	err := p.inTx(ctx, func(_ meta.Tx, qs *q.Queries) error {
		// The progress first: its row lock orders the batch after a claim that retires the generation or takes it over, which then finds no row.
		n, err := qs.DebRemoteGenerationProgress(ctx, q.DebRemoteGenerationProgressParams{
			RepoID: a.RepoID, Dir: a.Dir, Path: a.Path, Generation: cl.gen, Writer: cl.writer, Paragraphs: c.Paragraphs,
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
			RepoID: a.RepoID, Dir: a.Dir, IndexPath: a.Path, Generation: cl.gen, Md5s: md5s, Texts: texts,
		})
	})
	return current && err == nil, err
}

func (p pgGenerations) swap(ctx context.Context, a ParseArgs, ref rows.IndexRef, cl claim, c parseCursor) (bool, bool, error) {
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
			RepoID: a.RepoID, Dir: a.Dir, Path: a.Path, Generation: cl.gen, Writer: cl.writer, Entries: clamp32(c.Entries), Skipped: clamp32(c.Skipped),
			ReadUs: cl.readUS,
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
		if err := cluster.LockRepositoryKey(ctx, tx, cluster.LockDebCoordinates, a.RepoID, true); err != nil {
			return err
		}
		recorded, err := qs.DebRecordParsedCoordinates(ctx, q.DebRecordParsedCoordinatesParams{
			RepoID: a.RepoID, Dir: a.Dir, IndexPath: a.Path, Generation: cl.gen,
		})
		if err != nil || recorded == 0 {
			return err
		}
		return enqueueVulnRescan(ctx, tx, qs, a.RepoID)
	})
	return current && err == nil, newer, err
}

func (p pgGenerations) release(ctx context.Context, a ParseArgs, cl claim) error {
	return p.inTx(ctx, func(_ meta.Tx, qs *q.Queries) error {
		_, err := qs.DebRemoteReleaseGeneration(ctx, q.DebRemoteReleaseGenerationParams{
			RepoID: a.RepoID, Dir: a.Dir, Path: a.Path, Generation: cl.gen, Writer: cl.writer,
		})
		return err
	})
}

func (p pgGenerations) retire(ctx context.Context, a ParseArgs, cl claim) error {
	return p.inTx(ctx, func(_ meta.Tx, qs *q.Queries) error {
		_, err := qs.DebRemoteRetirePending(ctx, q.DebRemoteRetirePendingParams{
			RepoID: a.RepoID, Dir: a.Dir, Path: a.Path, Generation: cl.gen, Writer: cl.writer,
		})
		return err
	})
}

func (p pgGenerations) drop(ctx context.Context, a ParseArgs) error {
	return p.s.dropRetired(ctx, a.RepoID, a.Dir, a.Path, 0, p.batchRows)
}

// dropRetired deletes the rows of a remote's retired generations, of one index path or (path "") of all, a batch per transaction,
// and then each generation's record. With stale above 0 a pending generation nobody continues is retired first: without a batch for that
// long and of a file the release does not list any more, or without one for parseKept (Q-DEB-180).
func (s *Store) dropRetired(ctx context.Context, repoID int64, dir, path string, stale time.Duration, batchRows int) error {
	var list []q.DebRemoteRetiredGenerationsRow
	if err := s.o.DB.InTx(ctx, func(tx meta.Tx) error {
		qs, err := queries(tx)
		if err != nil {
			return err
		}
		list, err = qs.DebRemoteRetiredGenerations(ctx, q.DebRemoteRetiredGenerationsParams{
			RepoID: repoID, Dir: dir, Path: path, StaleSeconds: stale.Seconds(), KeepSeconds: parseKept.Seconds(),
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
