package sync

import (
	"context"
	"encoding/json"
	"slices"
	"time"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/jobs"
	"github.com/guided-traffic/quader/internal/vuln"
	"github.com/guided-traffic/quader/internal/vuln/advisory"
	"github.com/guided-traffic/quader/internal/vuln/store"
)

// syncRow is the row of vuln_source_state a run of a sync kind records its failure on, and the kind of that run.
type syncRow struct{ source, ecosystem, kind string }

// WorkerLost records the failure of a sync whose worker died: j is its job, which the reaper has ended failed because its lease ran
// out ([jobs.KindSpec.Reaped]). The run cannot say which ecosystem it was syncing, so the first one its checkpoint does not list as done
// carries the failure (R-VULN-004 "Failure", Q-VULN-16510); one whose failure the run recorded itself is passed over, because a run goes
// on after it and its checkpoint does not list it. A source with one row carries it there. Nothing is recorded over a newer run, for a
// source that is off, or when every ecosystem is done.
func (s *Service) WorkerLost(ctx context.Context, j jobs.Job) {
	cause := &failure{kind: errs.Unavailable, code: errs.CodeSyncWorkerLost, detail: "the worker of the run died before the run ended"}
	for _, row := range s.lostRows(j) {
		v, err := s.writeFailure(ctx, row.source, row.ecosystem, cause, func(prev store.SyncState) verdict { return lostVerdict(prev, j.StartedAt, j.FinishedAt) })
		switch {
		case err != nil:
			return // logged
		case v == recorded:
			continue
		case v == attemptedSince:
			s.log.Warn("the lost worker of an advisory sync is not recorded: a newer run has attempted the ecosystem since", "source", row.source,
				"ecosystem", row.ecosystem, "job", j.ID)
			return
		}
		s.log.Error("advisory sync failed", "source", row.source, "ecosystem", row.ecosystem, "kind", row.kind, "job", j.ID, "error", cause)
		s.countRun(row.source, row.ecosystem, row.kind, outcomeFailed)
		return
	}
}

// lostRows lists the rows the failure of a lost run may belong to, in the order the run would have reached them.
func (s *Service) lostRows(j jobs.Job) []syncRow {
	cfg := s.o.Config
	src := cfg.Sources
	one := func(on bool, source, ecosystem string) []syncRow {
		if !cfg.Enabled || !on {
			return nil
		}
		return []syncRow{{source, ecosystem, kindFull}}
	}
	switch j.Kind {
	case vuln.KindSyncOSV, vuln.KindSyncOSVFull:
		if cfg.Enabled && src.OSV.Mode != "off" {
			return s.lostEcosystems(j)
		}
	case vuln.KindSyncKEV:
		return one(src.KEV.Mode != "off", store.SourceKEV, "")
	case vuln.KindSyncEOL:
		return one(src.EOL.Mode != "off", store.SourceEOL, "")
	case vuln.KindSyncEPSS:
		return one(src.EPSS.Mode != "off", store.SourceEPSS, "")
	case vuln.KindSyncTrivyDB:
		return one(cfg.Images.Enabled && cfg.Images.Scanner.Tool == store.SourceTrivy, store.SourceTrivy, advisory.EcosystemOCI)
	case vuln.KindSyncGrypeDB:
		return one(cfg.Images.Enabled && cfg.Images.Scanner.Tool == store.SourceGrype, store.SourceGrype, advisory.EcosystemOCI)
	}
	return nil
}

// lostEcosystems lists the ecosystems the checkpoint of an OSV run does not list as done, in the order of the run. The one the checkpoint
// has batches of was in a full sync, whatever the job asked for.
func (s *Service) lostEcosystems(j jobs.Job) []syncRow {
	var cp checkpoint
	if len(j.Checkpoint) > 0 && json.Unmarshal(j.Checkpoint, &cp) != nil {
		cp = checkpoint{} // the run would have started over
	}
	ecosystems, _ := s.ecosystems()
	var rows []syncRow
	for _, eco := range ecosystems {
		if !slices.Contains(cp.Done, eco) {
			rows = append(rows, syncRow{store.SourceOSV, eco, kindOf(Result{}, j.Kind == vuln.KindSyncOSVFull || cp.Ecosystem == eco)})
		}
	}
	return rows
}

// lostVerdict judges the row of an ecosystem for the failure of a run that began at started and was ended by the reaper at ended, all
// times of the database's clock. A row attempted after the end belongs to a newer run. A row whose last write is a recorded failure of
// this run (the problem carries that write's attempted_at) needs none.
func lostVerdict(prev store.SyncState, started, ended time.Time) verdict {
	switch {
	case prev.AttemptedAt.After(ended):
		return attemptedSince
	case !prev.AttemptedAt.Before(started) && lastErrorTime(prev.LastError, "attemptedAt").Equal(prev.AttemptedAt):
		return recorded
	}
	return notRecorded
}
