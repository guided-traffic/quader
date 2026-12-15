package sync

import (
	"bytes"
	"context"
	"io"
	"time"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/meta/postgres"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
	"github.com/guided-traffic/quader/internal/vuln/osv"
	"github.com/guided-traffic/quader/internal/vuln/store"
)

// epssPath is the file of the mirror repository (R-VULN-005, R-VULN-030).
const epssPath = "epss/epss_scores-current.csv.gz"

// epssChunk is the number of scores one statement of an import inserts.
const epssChunk = 50_000

// EPSSResult is what a run of vuln-sync-epss did.
type EPSSResult struct {
	Outcome string `json:"outcome"`
	// Scores is the number of CVEs the stored file scores.
	Scores int `json:"scores"`
	// ModelVersion and ScoreDate are the model and the day of the stored file.
	ModelVersion string `json:"modelVersion,omitempty"`
	ScoreDate    string `json:"scoreDate,omitempty"`
	Note         string `json:"note,omitempty"`
}

// RunEPSS is the body of the job vuln-sync-epss (R-VULN-030): while the source epss is on it fetches FIRST's daily EPSS file with
// If-None-Match (or reads it from the mirror repository in mode repository), validates it, and replaces vuln_epss and vuln_epss_file in
// one transaction; a failed run keeps the last good file and is recorded as every source's is. Nothing is copied into the advisories or
// the findings: a finding's score is read from the stored file when it is listed (Q-VULN-372). With the source off the run requests
// nothing and removes stored scores, so that nothing shows them.
func (s *Service) RunEPSS(ctx context.Context, run Run, p Params) error {
	cfg := s.o.Config
	if !cfg.Enabled || cfg.Sources.EPSS.Mode == "off" {
		removed, err := s.clearEPSS(ctx)
		if err != nil {
			return err
		}
		res := map[string]any{"skipped": "the source is off"}
		if removed {
			res["removed"] = true
		}
		return run.SetResult(res)
	}
	var at attempt
	res, err := guarded(ctx, s, store.SourceEPSS, "", kindFull, &at, func() (EPSSResult, error) { return s.syncEPSS(ctx, p, &at) })
	if err != nil {
		if released(ctx) {
			return context.Cause(ctx)
		}
		if ctx.Err() != nil {
			s.recordEnd(ctx, store.SourceEPSS, "", kindFull, at.at, context.Cause(ctx))
			return context.Cause(ctx)
		}
		s.recordFailure(ctx, store.SourceEPSS, "", kindFull, at.at, err)
		return err
	}
	return run.SetResult(res)
}

func (s *Service) syncEPSS(ctx context.Context, p Params, at *attempt) (EPSSResult, error) {
	cfg := s.o.Config.Sources.EPSS
	if err := s.o.DB.InTx(ctx, func(tx metaTx) error {
		db, err := store.DBOf(tx)
		if err != nil {
			return err
		}
		if err := s.st.Ensure(ctx, db, store.SourceEPSS, ""); err != nil {
			return err
		}
		at.at, err = s.st.Attempt(ctx, db, store.SourceEPSS, "")
		return err
	}); err != nil {
		return EPSSResult{}, err
	}
	var st store.SyncState
	if err := s.o.DB.Read(ctx, func(db q.DBTX) (err error) {
		st, _, err = s.st.Get(ctx, db, store.SourceEPSS, "")
		return err
	}); err != nil {
		return EPSSResult{}, err
	}
	var body []byte
	var etag string
	var mirror *mirrorFacts
	switch cfg.Mode {
	case "repository":
		item, err := s.stat(ctx, cfg.Repository, epssPath)
		if err != nil {
			return EPSSResult{}, err
		}
		if item == nil {
			s.countRun(store.SourceEPSS, "", kindFull, outcomeUnchanged)
			return EPSSResult{Outcome: outcomeUnchanged, Scores: st.Records, Note: epssPath + " is not in the mirror repository"}, nil
		}
		if st.Complete() && bytes.Equal(st.ArchiveSHA256, item.SHA256[:]) {
			return s.epssUnchanged(ctx)
		}
		if item.Size > osv.MaxEPSSBytes {
			return EPSSResult{}, problemf(errs.CodeArchiveTooLarge, "the EPSS file is larger than 32 MiB", nil)
		}
		rc, err := item.Open(ctx)
		if err != nil {
			return EPSSResult{}, err
		}
		defer rc.Close()
		if body, err = io.ReadAll(io.LimitReader(rc, osv.MaxEPSSBytes+1)); err != nil {
			return EPSSResult{}, err
		}
		mirror = &mirrorFacts{sha256: item.SHA256, deployedBy: item.DeployedBy}
	default:
		ifNone := ""
		if st.Complete() {
			ifNone = st.ETag
		}
		dctx, cancel := context.WithTimeout(ctx, s.o.Config.Sources.OSV.Timeout)
		b, tag, notModified, err := s.fetchDocument(dctx, cfg.URL, "application/gzip, text/csv", ifNone, osv.MaxEPSSBytes)
		cancel()
		if err != nil {
			return EPSSResult{}, err
		}
		if notModified {
			return s.epssUnchanged(ctx)
		}
		body, etag = b, tag
	}
	file, err := osv.DecodeEPSS(body)
	if err != nil {
		return EPSSResult{}, problemf(errs.CodeUpstreamError, "the EPSS file is not valid: "+err.Error(), err)
	}
	return s.applyEPSS(ctx, p, st, file, etag, mirror)
}

// epssUnchanged ends a run that found the file as it was.
func (s *Service) epssUnchanged(ctx context.Context) (EPSSResult, error) {
	now := s.now()
	var res EPSSResult
	err := s.o.DB.InTx(ctx, func(tx metaTx) error {
		db, err := store.DBOf(tx)
		if err != nil {
			return err
		}
		cur, err := s.st.Lock(ctx, db, store.SourceEPSS, "")
		if err != nil {
			return err
		}
		next := cur
		next.SyncedAt = now
		res = EPSSResult{Outcome: outcomeUnchanged, Scores: cur.Records}
		if f, err := q.New(db).VulnEPSSFile(ctx); err == nil {
			res.ModelVersion, res.ScoreDate = f.ModelVersion, f.ScoreDate
		} else if !postgres.IsNoRows(err) {
			return err
		}
		return s.st.Save(ctx, db, next)
	})
	if err == nil {
		s.countRun(store.SourceEPSS, "", kindFull, outcomeUnchanged)
	}
	return res, err
}

// applyEPSS replaces the stored scores and their file, and completes the state, in one transaction (R-VULN-030).
func (s *Service) applyEPSS(ctx context.Context, p Params, st store.SyncState, file osv.EPSSFile, etag string, mirror *mirrorFacts) (EPSSResult, error) {
	now := s.now()
	day := file.ScoreDate.Format(time.DateOnly)
	res := EPSSResult{Scores: len(file.Scores), ModelVersion: file.ModelVersion, ScoreDate: day}
	var prev q.VulnEPSSFileRow
	err := s.o.DB.InTx(ctx, func(tx metaTx) error {
		db, err := store.DBOf(tx)
		if err != nil {
			return err
		}
		cur, err := s.st.Lock(ctx, db, store.SourceEPSS, "")
		if err != nil {
			return err
		}
		qs := q.New(db)
		if prev, err = qs.VulnEPSSFile(ctx); err != nil && !postgres.IsNoRows(err) {
			return err
		}
		if err := qs.VulnEPSSClear(ctx); err != nil {
			return err
		}
		for rest := file.Scores; len(rest) > 0; {
			chunk := rest[:min(epssChunk, len(rest))]
			rest = rest[len(chunk):]
			put := q.VulnEPSSPutParams{Cves: make([]string, len(chunk)), Scores: make([]int32, len(chunk)), Percentiles: make([]int32, len(chunk))}
			for i, e := range chunk {
				put.Cves[i], put.Scores[i], put.Percentiles[i] = e.CVE, e.Score, e.Percentile
			}
			if err := qs.VulnEPSSPut(ctx, put); err != nil {
				return err
			}
		}
		if err := qs.VulnEPSSFileSet(ctx, q.VulnEPSSFileSetParams{ModelVersion: file.ModelVersion, ScoreDate: day}); err != nil {
			return err
		}
		next := cur
		next.State, next.ETag, next.SyncedAt, next.Records = store.StateComplete, etag, now, len(file.Scores)
		next.ArchiveSHA256 = nil
		if mirror != nil {
			next.ArchiveSHA256 = mirror.sha256[:]
		}
		if err := s.st.Save(ctx, db, next); err != nil {
			return err
		}
		if mirror != nil {
			return s.recordImported(ctx, tx, p, store.SourceEPSS, "", mirror.sha256[:], mirror, false)
		}
		return nil
	})
	if err != nil {
		return EPSSResult{}, err
	}
	res.Outcome = outcomeUnchanged
	if prev.ScoreDate != day || prev.ModelVersion != file.ModelVersion || st.Records != len(file.Scores) || !st.Complete() {
		res.Outcome = outcomeChanged
	}
	s.countRun(store.SourceEPSS, "", kindFull, res.Outcome)
	s.count(store.SourceEPSS, "", "written", len(file.Scores))
	return res, nil
}

// clearEPSS removes the stored scores and empties the source's state while the source is off (Q-VULN-372): the operator who switched it
// off decided that the installation does not show them, and the next switch on fetches the whole file. It reports whether there was a file.
func (s *Service) clearEPSS(ctx context.Context) (bool, error) {
	removed := false
	err := s.o.DB.InTx(ctx, func(tx metaTx) error {
		db, err := store.DBOf(tx)
		if err != nil {
			return err
		}
		qs := q.New(db)
		if _, err := qs.VulnEPSSFile(ctx); err == nil {
			removed = true
		} else if !postgres.IsNoRows(err) {
			return err
		}
		if !removed {
			return nil
		}
		if err := qs.VulnEPSSClear(ctx); err != nil {
			return err
		}
		if err := qs.VulnEPSSFileClear(ctx); err != nil {
			return err
		}
		cur, found, err := s.st.Get(ctx, db, store.SourceEPSS, "")
		if err != nil || !found {
			return err
		}
		cur.State, cur.ETag, cur.ArchiveSHA256, cur.Records = store.StateEmpty, "", nil, 0
		return s.st.Save(ctx, db, cur)
	})
	return removed, err
}
