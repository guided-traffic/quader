package sync

import (
	"bytes"
	"context"
	"crypto/sha256"
	"io"
	"slices"
	"sort"
	"time"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/jobs"
	"github.com/guided-traffic/quader/internal/meta/postgres"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
	"github.com/guided-traffic/quader/internal/vuln"
	"github.com/guided-traffic/quader/internal/vuln/runtimeeol"
	"github.com/guided-traffic/quader/internal/vuln/store"
)

// eolPath is the file of the mirror repository (R-VULN-005, R-VULN-056).
const eolPath = "eol/products-full.json"

// EOLResult is what a run of vuln-sync-eol did.
type EOLResult struct {
	Outcome string `json:"outcome"`
	// Lines is the number of release lines stored of the kept products.
	Lines int `json:"lines"`
	// GradesDue says that the set of the lines that have ended changed, by the import or by the day, and every package of the formats
	// whose versions declare a runtime was made due for its stored grade.
	GradesDue bool   `json:"gradesDue,omitempty"`
	Note      string `json:"note,omitempty"`
}

// RunEOL is the body of the job vuln-sync-eol (R-VULN-056): it fetches endoflife.date's document with If-None-Match (or reads it from
// the mirror repository in mode repository), keeps the release lines of the products the formats declare (runtimeeol.Products), replaces
// runtime_eol_line in one transaction, and compares the lines that have ended today with those of the last run: a difference makes the
// stored grades of the formats that declare runtimes due. With the source off it only compares, so a line still ends on its day.
func (s *Service) RunEOL(ctx context.Context, run Run, p Params) error {
	cfg := s.o.Config
	if !cfg.Enabled {
		return run.SetResult(map[string]string{"skipped": "the vulnerability scanning is disabled"})
	}
	if cfg.Sources.EOL.Mode == "off" {
		due, err := s.compareEnded(ctx)
		if err != nil {
			return err
		}
		return run.SetResult(EOLResult{Outcome: outcomeUnchanged, GradesDue: due, Note: "the source is off; the stored lines were compared with today"})
	}
	var at attempt
	res, err := guarded(ctx, s, store.SourceEOL, "", kindFull, &at, func() (EOLResult, error) { return s.syncEOL(ctx, p, &at) })
	if err != nil {
		if released(ctx) {
			return context.Cause(ctx)
		}
		if ctx.Err() != nil {
			s.recordEnd(ctx, store.SourceEOL, "", kindFull, at.at, context.Cause(ctx))
			return context.Cause(ctx)
		}
		s.recordFailure(ctx, store.SourceEOL, "", kindFull, at.at, err)
		return err
	}
	return run.SetResult(res)
}

func (s *Service) syncEOL(ctx context.Context, p Params, at *attempt) (EOLResult, error) {
	cfg := s.o.Config.Sources.EOL
	if err := s.o.DB.InTx(ctx, func(tx metaTx) error {
		db, err := store.DBOf(tx)
		if err != nil {
			return err
		}
		if err := s.st.Ensure(ctx, db, store.SourceEOL, ""); err != nil {
			return err
		}
		at.at, err = s.st.Attempt(ctx, db, store.SourceEOL, "")
		return err
	}); err != nil {
		return EOLResult{}, err
	}
	var st store.SyncState
	var stored []string
	if err := s.o.DB.Read(ctx, func(db q.DBTX) (err error) {
		if st, _, err = s.st.Get(ctx, db, store.SourceEOL, ""); err != nil {
			return err
		}
		stored, err = q.New(db).RuntimeEOLStoredProducts(ctx)
		return err
	}); err != nil {
		return EOLResult{}, err
	}
	// The stored data answers for the document only while it holds every product kept now: a product added to the table since the last
	// import makes the run read the whole document, whatever its ETag or the mirror file's digest says (Q-VULN-340).
	current := st.Complete()
	for _, p := range runtimeeol.Products() {
		current = current && slices.Contains(stored, p)
	}
	var body []byte
	var etag string
	var mirror *mirrorFacts
	switch cfg.Mode {
	case "repository":
		item, err := s.stat(ctx, cfg.Repository, eolPath)
		if err != nil {
			return EOLResult{}, err
		}
		if item == nil {
			due, err := s.compareEnded(ctx)
			s.countRun(store.SourceEOL, "", kindFull, outcomeUnchanged)
			return EOLResult{Outcome: outcomeUnchanged, GradesDue: due, Note: eolPath + " is not in the mirror repository"}, err
		}
		if current && bytes.Equal(st.ArchiveSHA256, item.SHA256[:]) {
			return s.eolUnchanged(ctx)
		}
		if item.Size > runtimeeol.MaxDumpBytes {
			return EOLResult{}, problemf(errs.CodeArchiveTooLarge, "the end-of-life data is larger than 64 MiB", nil)
		}
		rc, err := item.Open(ctx)
		if err != nil {
			return EOLResult{}, err
		}
		defer rc.Close()
		if body, err = io.ReadAll(io.LimitReader(rc, runtimeeol.MaxDumpBytes+1)); err != nil {
			return EOLResult{}, err
		}
		mirror = &mirrorFacts{sha256: item.SHA256, deployedBy: item.DeployedBy}
	default:
		ifNone := ""
		if current {
			ifNone = st.ETag
		}
		dctx, cancel := context.WithTimeout(ctx, s.o.Config.Sources.OSV.Timeout)
		b, tag, notModified, err := s.fetchDocument(dctx, cfg.URL, "application/json", ifNone, runtimeeol.MaxDumpBytes)
		cancel()
		if err != nil {
			return EOLResult{}, err
		}
		if notModified {
			return s.eolUnchanged(ctx)
		}
		body, etag = b, tag
	}
	lines, err := runtimeeol.Decode(body, runtimeeol.Products())
	if err != nil {
		return EOLResult{}, problemf(errs.CodeUpstreamError, "the end-of-life data is not valid: "+err.Error(), err)
	}
	return s.applyEOL(ctx, p, st, lines, etag, mirror)
}

// eolUnchanged ends a run that found the document as it was: the state's time moves, and the ended lines are compared with today's.
func (s *Service) eolUnchanged(ctx context.Context) (EOLResult, error) {
	now := s.now()
	var res EOLResult
	err := s.o.DB.InTx(ctx, func(tx metaTx) error {
		db, err := store.DBOf(tx)
		if err != nil {
			return err
		}
		cur, err := s.st.Lock(ctx, db, store.SourceEOL, "")
		if err != nil {
			return err
		}
		next := cur
		next.SyncedAt = now
		res = EOLResult{Outcome: outcomeUnchanged, Lines: cur.Records}
		if err := s.st.Save(ctx, db, next); err != nil {
			return err
		}
		res.GradesDue, err = s.markEnded(ctx, tx)
		return err
	})
	if err == nil {
		s.countRun(store.SourceEOL, "", kindFull, outcomeUnchanged)
	}
	return res, err
}

// applyEOL replaces the stored lines, completes the state and compares the ended lines in one transaction (R-VULN-056).
func (s *Service) applyEOL(ctx context.Context, p Params, st store.SyncState, lines map[string][]runtimeeol.Line, etag string, mirror *mirrorFacts) (EOLResult, error) {
	now := s.now()
	put := q.RuntimeEOLPutParams{}
	products := make([]string, 0, len(lines))
	for product := range lines {
		products = append(products, product)
	}
	sort.Strings(products)
	for _, product := range products {
		for _, l := range lines[product] {
			put.Products = append(put.Products, product)
			put.Lines = append(put.Lines, l.Line)
			put.ReleaseDates = append(put.ReleaseDates, dayText(l.ReleaseDate))
			put.EolFroms = append(put.EolFroms, dayText(l.EOLFrom))
			put.Endeds = append(put.Endeds, l.Ended)
			put.Latests = append(put.Latests, l.Latest)
			put.Codenames = append(put.Codenames, l.Codename)
		}
	}
	res := EOLResult{Lines: len(put.Lines)}
	err := s.o.DB.InTx(ctx, func(tx metaTx) error {
		db, err := store.DBOf(tx)
		if err != nil {
			return err
		}
		cur, err := s.st.Lock(ctx, db, store.SourceEOL, "")
		if err != nil {
			return err
		}
		qs := q.New(db)
		if err := qs.RuntimeEOLClear(ctx); err != nil {
			return err
		}
		if err := qs.RuntimeEOLPut(ctx, put); err != nil {
			return err
		}
		next := cur
		next.State, next.ETag, next.SyncedAt, next.Records = store.StateComplete, etag, now, len(put.Lines)
		next.ArchiveSHA256 = nil
		if mirror != nil {
			next.ArchiveSHA256 = mirror.sha256[:]
		}
		if err := s.st.Save(ctx, db, next); err != nil {
			return err
		}
		if res.GradesDue, err = s.markEnded(ctx, tx); err != nil {
			return err
		}
		if mirror != nil {
			return s.recordImported(ctx, tx, p, store.SourceEOL, "", mirror.sha256[:], mirror, false)
		}
		return nil
	})
	if err != nil {
		return EOLResult{}, err
	}
	res.Outcome = outcomeUnchanged
	if res.GradesDue || st.Records != len(put.Lines) || !st.Complete() {
		res.Outcome = outcomeChanged
	}
	s.countRun(store.SourceEOL, "", kindFull, res.Outcome)
	s.count(store.SourceEOL, "", "written", len(put.Lines))
	return res, nil
}

// compareEnded is markEnded in a transaction of its own, for a run with the source off.
func (s *Service) compareEnded(ctx context.Context) (bool, error) {
	var due bool
	err := s.o.DB.InTx(ctx, func(tx metaTx) (err error) {
		due, err = s.markEnded(ctx, tx)
		return err
	})
	return due, err
}

// markEnded computes the digest of the stored lines with whether each has ended on the server's day, and, when it differs from the one
// of the last comparison, makes every package of the formats that declare runtimes due for vuln-grade and wakes the job (R-VULN-056: a
// day passes without a new download). Nothing while the source never ran (no state row).
func (s *Service) markEnded(ctx context.Context, tx metaTx) (bool, error) {
	db, err := store.DBOf(tx)
	if err != nil {
		return false, err
	}
	qs := q.New(db)
	prev, err := qs.RuntimeEOLEndedDigest(ctx)
	if postgres.IsNoRows(err) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	rows, err := qs.RuntimeEOLLines(ctx, runtimeeol.Products())
	if err != nil {
		return false, err
	}
	today := runtimeeol.Day(s.now())
	lines := store.LinesOf(rows)
	products := make([]string, 0, len(lines))
	for p := range lines {
		products = append(products, p)
	}
	sort.Strings(products)
	h := sha256.New()
	for _, p := range products {
		for _, l := range lines[p] {
			ended := "0"
			if !l.Supported(today) {
				ended = "1"
			}
			h.Write([]byte(l.Product + "\x00" + l.Line + "\x00" + ended + "\n"))
		}
	}
	digest := h.Sum(nil)
	if bytes.Equal(prev, digest) {
		return false, nil
	}
	if err := qs.RuntimeEOLSetEndedDigest(ctx, digest); err != nil {
		return false, err
	}
	if s.o.RuntimeFormats == nil {
		return true, nil
	}
	formats := s.o.RuntimeFormats()
	if len(formats) == 0 {
		return true, nil
	}
	if _, err := store.MarkGradesDue(ctx, tx, formats, 0); err != nil {
		return false, err
	}
	if s.o.Jobs != nil {
		if _, err := s.o.Jobs.Enqueue(ctx, tx, jobs.EnqueueSpec{Kind: vuln.KindGrade, DedupKey: vuln.DedupGrade}); err != nil {
			return false, err
		}
	}
	return true, nil
}

// dayText is a day as the statement takes it, "" for none.
func dayText(t time.Time) string {
	if t.IsZero() {
		return ""
	}
	return t.Format("2006-01-02")
}
