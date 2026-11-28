package principal

import (
	"context"
	"errors"
	"time"

	"github.com/guided-traffic/quader/internal/audit"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
)

// TaskUserDormancy is the kind and task name of the dormancy task (R-AUTH-021, R-AUTH-043).
const TaskUserDormancy = "user-dormancy"

// DefaultDormancySchedule is the cron schedule (UTC) of the task when maintenance.tasks does not name it.
const DefaultDormancySchedule = "30 4 * * *"

// dormancyBatch is the number of users the task reads per query.
const dormancyBatch = 1000

// DormancyResult is the result of one run of the task.
type DormancyResult struct {
	// Disabled counts the users disabled with reason dormant.
	Disabled int `json:"disabled"`
	// Warned counts the users who got user.dormancy_warning.
	Warned int `json:"warned"`
	// Kept counts the dormant users the task left active: the last active administrator (R-AUTHZ-022) and a user who signed in
	// between the list and the disable.
	Kept int `json:"kept"`
}

// RunDormancy is the task user-dormancy (R-AUTH-021): it warns the users whose deadline falls within warning, once per dormancy
// period, and disables with reason dormant every active user of origin jit or admin, the break-glass account excluded, whose last
// interactive sign-in (or creation) is older than period. The tokens stay: they fail with principal_disabled until one OIDC sign-in
// re-enables the user. period 0 does nothing. Each user is one transaction, so a repeated or resumed run does the same once.
func (m *Manager) RunDormancy(ctx context.Context, period, warning time.Duration) (DormancyResult, error) {
	var res DormancyResult
	if period <= 0 {
		return res, nil
	}
	if err := m.warnDormant(ctx, period, warning, &res); err != nil {
		return res, err
	}
	c := Caller{Actor: audit.Actor{Kind: "system", Name: TaskUserDormancy}}
	seen := map[string]bool{}
	for ctx.Err() == nil {
		var rows []q.IdentityDormantUsersRow
		err := m.db.Read(ctx, func(db q.DBTX) error {
			var err error
			rows, err = q.New(db).IdentityDormantUsers(ctx, q.IdentityDormantUsersParams{PeriodSecs: period.Seconds(), MaxRows: dormancyBatch})
			return err
		})
		if err != nil {
			return res, DBErr("principal.dormancy", err)
		}
		fresh := 0
		for _, r := range rows {
			if seen[r.ID] {
				continue // kept in this run; the list returns it again
			}
			seen[r.ID] = true
			fresh++
			err := m.DisableUser(ctx, c, r.Name, DisableOptions{Reason: "dormant", DormantFor: period})
			switch {
			case err == nil:
				res.Disabled++
			case errors.Is(err, ErrNotDormant) || isLastAdmin(err):
				res.Kept++
			default:
				return res, err
			}
		}
		if len(rows) < dormancyBatch || fresh == 0 {
			break
		}
	}
	return res, ctx.Err()
}

// warnDormant writes user.dormancy_warning for the users entering the warning: the conditional mark and the event in one
// transaction, the event only when the mark changed the row.
func (m *Manager) warnDormant(ctx context.Context, period, warning time.Duration, res *DormancyResult) error {
	if warning <= 0 {
		return nil
	}
	for ctx.Err() == nil {
		var rows []q.IdentityUsersEnteringDormancyWarningRow
		err := m.db.Read(ctx, func(db q.DBTX) error {
			var err error
			rows, err = q.New(db).IdentityUsersEnteringDormancyWarning(ctx, q.IdentityUsersEnteringDormancyWarningParams{
				PeriodSecs: period.Seconds(), WarningSecs: warning.Seconds(), MaxRows: dormancyBatch,
			})
			return err
		})
		if err != nil {
			return DBErr("principal.dormancy_warning", err)
		}
		changed := 0
		for _, r := range rows {
			ok, err := m.warnOne(ctx, r)
			if err != nil {
				return DBErr("principal.dormancy_warning", err)
			}
			if ok {
				changed++
			}
		}
		res.Warned += changed
		if len(rows) < dormancyBatch || changed == 0 {
			break
		}
	}
	return ctx.Err()
}

func (m *Manager) warnOne(ctx context.Context, r q.IdentityUsersEnteringDormancyWarningRow) (bool, error) {
	changed := false
	err := m.db.InTx(ctx, func(tx meta.Tx) error {
		changed = false
		rows, err := Queries(tx).IdentityMarkDormancyWarned(ctx, r.ID)
		if err != nil || len(rows) == 0 {
			return err
		}
		changed = true
		return m.record(ctx, tx, audit.Event{
			Type: audit.EventUserDormancyWarning, Outcome: audit.Success, Actor: audit.Actor{Kind: "system", Name: TaskUserDormancy},
			Subject: audit.Subject{Kind: "user", ID: r.ID, Name: r.Name},
			Details: details(map[string]string{"deadline": r.Deadline.Time.UTC().Format(time.RFC3339)}),
		})
	})
	return changed, err
}

// isLastAdmin reports whether err is the refusal of R-AUTHZ-022: the user is the last active administrator.
func isLastAdmin(err error) bool {
	e, ok := errs.As(err)
	return ok && e.Code == errs.CodeLastAdmin
}
