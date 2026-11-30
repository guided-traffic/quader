package usage

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/guided-traffic/quader/internal/audit"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
)

// TaskCleanup is the daily task of the download limits (R-LIM-028, R-OPS-019).
const TaskCleanup = "limits-cleanup"

// The retention of R-LIM-027 and R-LIM-028.
const (
	FiveMinuteRetention = 25 * time.Hour
	HourlyRetention     = 30 * 24 * time.Hour
	BlockRetention      = 30 * 24 * time.Hour
)

// CleanupResult counts what one run did.
type CleanupResult struct {
	Folded, FiveMinute, Hourly, Events, Summaries, Blocks, Erased, Rules int64
	// SetAside are the groups of the fold that the store refused for their data and that were deleted without being folded.
	SetAside int64
}

// Cleanup runs limits-cleanup once (R-LIM-028): the hourly rows older than 30 days are folded into the daily sums without a
// person and deleted; five-minute rows older than 25 hours, daily sums older than the summary retention and blocks older
// than 30 days are deleted; the usage rows, blocks and rules of users and groups that no longer exist are deleted and the
// rules audited (Q-LIM-25). Each step is a transaction of its own, and a step that fails holds none of the later ones: the run
// returns the errors of all its failed steps. A group of the fold whose sums the store refuses (a count past the range of bigint,
// which a Bastion's report can bring about) is set aside: its hourly rows are deleted with the others, unfolded, and
// limits.usage.set_aside names it.
func Cleanup(ctx context.Context, run meta.Runner, rec audit.Recorder, now time.Time, summaryRetention time.Duration) (CleanupResult, error) {
	if rec == nil {
		rec = audit.Nop{}
	}
	var res CleanupResult
	step := func(fn func(ptx pgx.Tx, tx meta.Tx) error) error {
		return run.InTx(ctx, func(tx meta.Tx) error {
			ptx, ok := postgres.Unwrap(tx)
			if !ok {
				return nil
			}
			return fn(ptx, tx)
		})
	}
	hourCut := ts(now.Add(-HourlyRetention))
	foldErr := step(func(ptx pgx.Tx, _ meta.Tx) error {
		n, aside, err := fold(ctx, ptx, rec, hourCut)
		if err != nil {
			return err
		}
		res.Folded, res.SetAside = n, aside
		qs := q.New(ptx)
		if res.Hourly, err = qs.DeleteUsageBuckets(ctx, q.DeleteUsageBucketsParams{Granularity: "1h", Cutoff: hourCut}); err != nil {
			return err
		}
		res.Events, err = qs.DeleteUsageEvents(ctx, q.DeleteUsageEventsParams{Granularity: "1h", Cutoff: hourCut})
		return err
	})
	fiveCut := ts(now.Add(-FiveMinuteRetention))
	fiveErr := step(func(ptx pgx.Tx, _ meta.Tx) (err error) {
		qs := q.New(ptx)
		if res.FiveMinute, err = qs.DeleteUsageBuckets(ctx, q.DeleteUsageBucketsParams{Granularity: "5m", Cutoff: fiveCut}); err != nil {
			return err
		}
		n, err := qs.DeleteUsageEvents(ctx, q.DeleteUsageEventsParams{Granularity: "5m", Cutoff: fiveCut})
		res.Events += n
		return err
	})
	retentionErr := step(func(ptx pgx.Tx, _ meta.Tx) (err error) {
		qs := q.New(ptx)
		if summaryRetention <= 0 {
			summaryRetention = 400 * 24 * time.Hour
		}
		if res.Summaries, err = qs.DeleteUsageSummaries(ctx, now.Add(-summaryRetention).UTC().Format("2006-01-02")); err != nil {
			return err
		}
		res.Blocks, err = qs.DeleteLimitBlocksBefore(ctx, ts(now.Add(-BlockRetention)))
		return err
	})
	eraseErr := step(func(ptx pgx.Tx, tx meta.Tx) error {
		qs := q.New(ptx)
		n, err := qs.EraseUsageOfDeletedSubjects(ctx)
		if err != nil {
			return err
		}
		m, err := qs.EraseEventsOfDeletedSubjects(ctx)
		if err != nil {
			return err
		}
		k, err := qs.EraseBlocksOfDeletedSubjects(ctx)
		if err != nil {
			return err
		}
		res.Erased = n + m + k
		rules, err := qs.DeleteRulesOfDeletedSubjects(ctx)
		if err != nil {
			return err
		}
		res.Rules = int64(len(rules))
		for _, r := range rules {
			d, _ := json.Marshal(map[string]any{
				"id": r.ID, "place": r.PlaceKind, "who": map[string]string{"kind": r.WhoKind, "ref": r.WhoRef},
				"reason": "the caller the rule names was deleted",
			})
			if err := rec.RecordTx(ctx, tx, audit.Event{
				Type: audit.EventLimitsAssignmentDeleted, Actor: audit.Actor{Kind: "system"},
				Outcome: audit.Success, Details: d,
			}); err != nil {
				return err
			}
		}
		return nil
	})
	return res, errors.Join(foldErr, fiveErr, retentionErr, eraseErr)
}

// fold folds the hourly rows older than cutoff into the daily sums in one statement, under a savepoint of ptx. When the store
// refuses that for its data, it folds group by group (day, repository, kind of caller), each under a savepoint of its own, and sets
// a group it refuses aside: the group is not folded, and limits.usage.set_aside names it. It returns the groups folded and set aside.
func fold(ctx context.Context, ptx pgx.Tx, rec audit.Recorder, cutoff string) (folded, aside int64, err error) {
	whole := func(p q.FoldUsageDaysParams) (int64, error) {
		sp, err := ptx.Begin(ctx)
		if err != nil {
			return 0, err
		}
		n, err := q.New(sp).FoldUsageDays(ctx, p)
		if err != nil {
			_ = sp.Rollback(ctx)
			return 0, err
		}
		return n, sp.Commit(ctx)
	}
	folded, err = whole(q.FoldUsageDaysParams{Cutoff: cutoff})
	if !postgres.IsDataError(err) {
		return folded, 0, err
	}
	groups, err := q.New(ptx).UsageFoldGroups(ctx, cutoff)
	if err != nil {
		return 0, 0, err
	}
	for _, g := range groups {
		n, err := whole(q.FoldUsageDaysParams{Cutoff: cutoff, OneGroup: true, Day: g.Day, RepositoryID: g.RepositoryID, SubjectKind: g.SubjectKind})
		switch {
		case err == nil:
			folded += n
		case postgres.IsDataError(err):
			aside++
			var repo any
			if g.RepositoryID.Valid {
				repo = g.RepositoryID.Int64
			}
			d, _ := json.Marshal(map[string]any{
				"table": "usage_daily_summary", "day": g.Day, "repository": repo, "subjectKind": g.SubjectKind, "error": err.Error(),
			})
			rec.Record(ctx, audit.Event{Type: audit.EventLimitsUsageSetAside, Actor: audit.Actor{Kind: "system"}, Outcome: audit.Failure, Details: d})
		default:
			return 0, 0, err
		}
	}
	return folded, aside, nil
}
