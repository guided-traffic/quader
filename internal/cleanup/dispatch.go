package cleanup

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/guided-traffic/quader/internal/audit"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/jobs"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
)

// DispatchResult is what one run of the task cleanup-dispatch did, the result its job records.
type DispatchResult struct {
	// Lost are the runs failed because their worker was lost.
	Lost int `json:"lost"`
	// Scheduled are the runs started for rules whose time came; Postponed the rules put off because the queue was full.
	Scheduled int `json:"scheduled"`
	Postponed int `json:"postponed"`
	// Executions are the executions started for marks whose time came.
	Executions int `json:"executions"`
	// Pruned are the runs and run items removed after their retention.
	PrunedRuns  int64 `json:"prunedRuns"`
	PrunedItems int64 `json:"prunedItems"`
	// Marks is the number of marks of the installation.
	Marks int64 `json:"marks"`
}

// pruneBatch and pruneRounds bound one dispatch's removal of history.
const (
	pruneBatch  = 1000
	pruneRounds = 10
)

// Dispatch is one run of the task cleanup-dispatch (R-STOR-040): it fails the runs whose worker was lost, queues a run of every enabled
// rule whose time came (a one-time rule's next run goes, a permanent rule's moves to its next fire time) and an execution of every rule
// with marks whose time came, starts the runs that wait for a slot, removes the history after its retention and sets the gauge of
// the marks.
func (s *Service) Dispatch(ctx context.Context) (DispatchResult, error) {
	var res DispatchResult
	now := s.o.Now()
	if err := s.lost(ctx, now, &res); err != nil {
		return res, err
	}
	var due, marks []string
	if err := s.inTx(ctx, func(_ meta.Tx, qs *q.Queries) error {
		var err error
		limit := int32(s.o.DispatchRules) //nolint:gosec // 100, or a test's few
		if due, err = qs.CleanupRulesDue(ctx, q.CleanupRulesDueParams{NowUs: now.UnixMicro(), MaxRows: limit}); err != nil {
			return err
		}
		marks, err = qs.CleanupRulesWithDueMarks(ctx, q.CleanupRulesWithDueMarksParams{NowUs: now.UnixMicro(), MaxRows: limit})
		return err
	}); err != nil {
		return res, err
	}
	// A rule that fails does not keep the others from their time; the dispatch fails at its end.
	var failed jobs.Failures
	for _, id := range due {
		if err := s.dispatchRule(ctx, id, now, &res); err != nil && !failed.Add(ctx, fmt.Errorf("rule %s: %w", id, err)) {
			return res, err
		}
	}
	for _, id := range marks {
		if err := s.dispatchMarks(ctx, id, &res); err != nil && !failed.Add(ctx, fmt.Errorf("the marks of rule %s: %w", id, err)) {
			return res, err
		}
	}
	if err := s.inTx(ctx, func(tx meta.Tx, qs *q.Queries) error { return s.startQueued(ctx, tx, qs) }); err != nil {
		return res, err
	}
	if err := s.prune(ctx, now, &res); err != nil {
		return res, err
	}
	err := s.inTx(ctx, func(_ meta.Tx, qs *q.Queries) error {
		var err error
		res.Marks, err = qs.CleanupMarksCountAll(ctx)
		return err
	})
	if err == nil && s.o.Metrics.Marked != nil {
		s.o.Metrics.Marked(res.Marks)
	}
	return res, errors.Join(failed.Err(), err)
}

// lost fails the runs whose job ended without them, with cleanup.run.finished, and gives their slots away as a run's own end does. The
// gate is locked before the runs' rows: a trigger holds it while it waits for the row of its rule's open run.
func (s *Service) lost(ctx context.Context, now time.Time, res *DispatchResult) error {
	var ended []string
	err := s.inTx(ctx, func(tx meta.Tx, qs *q.Queries) error {
		ended = nil
		if _, err := qs.CleanupGateLock(ctx); err != nil {
			return err
		}
		docs, err := qs.CleanupRunsLost(ctx, now.UnixMicro())
		if err != nil {
			return err
		}
		for _, d := range docs {
			run, err := parseRun(d)
			if err != nil {
				return err
			}
			if err := s.runEvent(ctx, tx, Caller{Actor: SystemActor}, audit.EventCleanupRunFinished, run); err != nil {
				return err
			}
			ended = append(ended, run.ID)
		}
		if len(ended) == 0 {
			return nil
		}
		return s.startQueued(ctx, tx, qs, ended...)
	})
	if err != nil {
		return err
	}
	res.Lost = len(ended)
	for range ended {
		if s.o.Metrics.RunFinished != nil {
			s.o.Metrics.RunFinished(StatusFailed)
		}
	}
	return nil
}

// dispatchRule queues the run of a rule whose time came and moves its next run.
func (s *Service) dispatchRule(ctx context.Context, id string, now time.Time, res *DispatchResult) error {
	err := s.inTx(ctx, func(tx meta.Tx, qs *q.Queries) error {
		r, err := s.lockRule(ctx, qs, id, errs.AnyRevision, false)
		if errs.KindOf(err) == errs.NotFound {
			return nil
		}
		if err != nil {
			return err
		}
		if !r.Enabled || r.NextRunAt == nil || r.NextRunAt.After(now) {
			return nil
		}
		_, err = s.enqueueRun(ctx, tx, qs, r, KindApply, "schedule", Caller{Actor: SystemActor})
		switch {
		case isQueueFull(err):
			res.Postponed++
			return err
		case errs.KindOf(err) == errs.Conflict:
			// a run of the rule is open: this slot is skipped, the next one comes on the schedule
		case err != nil:
			return err
		default:
			res.Scheduled++
		}
		var next int64
		if r.Lifetime == Permanent {
			if sc, err := jobs.ParseScheduleAt(r.Schedule, now); err == nil {
				if t, ok := sc.Next(now); ok {
					next = t.UnixMicro()
				}
			}
		}
		return qs.CleanupRuleSetNext(ctx, q.CleanupRuleSetNextParams{ID: r.ID, NextRunUs: next})
	})
	if isQueueFull(err) {
		s.o.Log.Warn("cleanup: the queue of runs is full; the rule's run is put off to the next dispatch", "rule", id)
		return nil
	}
	return err
}

// dispatchMarks queues the execution of a rule's marks whose time came.
func (s *Service) dispatchMarks(ctx context.Context, id string, res *DispatchResult) error {
	err := s.inTx(ctx, func(tx meta.Tx, qs *q.Queries) error {
		r, err := s.lockRule(ctx, qs, id, errs.AnyRevision, false)
		if errs.KindOf(err) == errs.NotFound {
			return nil
		}
		if err != nil || !r.Enabled {
			return err
		}
		_, err = s.enqueueRun(ctx, tx, qs, r, KindExecute, "schedule", Caller{Actor: SystemActor})
		switch {
		case errs.KindOf(err) == errs.Conflict:
			return nil
		case err == nil:
			res.Executions++
		}
		return err
	})
	if isQueueFull(err) {
		res.Postponed++
		return nil
	}
	return err
}

// prune removes the run items after cleanup.item_detail_retention and the runs after cleanup.history_retention, in bounded batches.
func (s *Service) prune(ctx context.Context, now time.Time, res *DispatchResult) error {
	st := s.o.Settings()
	for range pruneRounds {
		var n int64
		if err := s.inTx(ctx, func(_ meta.Tx, qs *q.Queries) (err error) {
			n, err = qs.CleanupRunItemsPrune(ctx, q.CleanupRunItemsPruneParams{BeforeUs: now.Add(-st.ItemDetailRetention).UnixMicro(), MaxRows: pruneBatch})
			return err
		}); err != nil {
			return err
		}
		res.PrunedItems += n
		if n < pruneBatch {
			break
		}
	}
	for range pruneRounds {
		var n int64
		if err := s.inTx(ctx, func(_ meta.Tx, qs *q.Queries) (err error) {
			n, err = qs.CleanupRunsPrune(ctx, q.CleanupRunsPruneParams{BeforeUs: now.Add(-st.HistoryRetention).UnixMicro(), MaxRows: pruneBatch})
			return err
		}); err != nil {
			return err
		}
		res.PrunedRuns += n
		if n < pruneBatch {
			break
		}
	}
	return nil
}
