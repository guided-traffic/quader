package agent

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
)

// Off is the 409 agent_off of a turn while the assistant is off (R-AGENT-001).
func Off() error {
	return errs.E(errs.Conflict, errs.CodeAgentOff,
		"The assistant is off: no model endpoint and model are set. An instance administrator sets them under Settings, Assistant.")
}

// Day is the UTC day of t as the counters key it.
func Day(t time.Time) string { return t.UTC().Format(time.DateOnly) }

// nextMidnight is the start of the UTC day after t's.
func nextMidnight(t time.Time) time.Time {
	y, m, d := t.UTC().Date()
	return time.Date(y, m, d+1, 0, 0, 0, 0, time.UTC)
}

// limitReached is the 429 agent_limit_reached with Retry-After at the next UTC midnight (R-AGENT-009); for an anonymous caller the
// day's budget all of them share is spent (R-AGENT-002).
func limitReached(now time.Time, anonymous bool) error {
	retry := nextMidnight(now).Sub(now)
	detail := "Your assistant's turns or tokens of today are spent; they return at midnight UTC."
	if anonymous {
		detail = "The assistant's tokens of today for visitors who are not signed in are spent; they return at midnight UTC. Signed in, you have a budget of your own."
	}
	return errs.E(errs.RateLimited, errs.CodeAgentLimitReached, detail, errs.WithRetryAfter(retry))
}

// addressLimited is the 429 agent_limit_reached of an anonymous turn whose client address spent its turns of the hour (R-AGENT-002).
func addressLimited(retry time.Duration) error {
	return errs.E(errs.RateLimited, errs.CodeAgentLimitReached,
		"Too many questions to the assistant from your address; ask again after the time Retry-After names, or sign in.",
		errs.WithRetryAfter(retry))
}

// turnRunning is the 409 agent_turn_running of a turn while the same user's previous turn runs (R-AGENT-009, Q-AGENT-33), or while
// as many anonymous turns run as the setting allows at once (R-AGENT-002).
func turnRunning(anonymous bool) error {
	if anonymous {
		return errs.E(errs.Conflict, errs.CodeAgentTurnRunning,
			"The assistant answers as many visitors who are not signed in as it may at once; ask again in a moment.")
	}
	return errs.E(errs.Conflict, errs.CodeAgentTurnRunning,
		"Your previous turn of the assistant still runs, in this window or another; ask again once it has ended.")
}

// claimFor is how long a turn's claim holds when its replica never ends it: the turn's bound and a grace for its last events.
const claimFor = TurnTimeout + 30*time.Second

// errClaimed rolls back an admission whose claim another running turn holds, so the refused turn counts nothing.
var errClaimed = errors.New("agent: the user's turn runs")

// Usage counts each caller's turns, prompt and completion tokens and tool calls of a UTC day in PostgreSQL, so every replica of the role
// api sees the same figure (R-AGENT-009, Q-AGENT-17), and keeps the days for the setting's retention (Q-AGENT-53). Anonymous callers
// count in the row of the built-in principal anonymous.
type Usage struct{ db meta.Runner }

// NewUsage creates the counters on db.
func NewUsage(db meta.Runner) *Usage { return &Usage{db: db} }

// unboundedTurns is the turns of a day the anonymous callers are not bounded by: their bound is the bucket of each address.
const unboundedTurns = 1<<31 - 1

// Admit counts a turn of the caller on day when the day's turns and tokens are below the budgets and claims one of the caller's
// running turns: a user's one, or one of the turns anonymous callers may run at once (R-AGENT-002). A turn over a budget is the 429
// agent_limit_reached, a turn while every slot runs, on any replica, the 409 agent_turn_running, both before the model is called and
// neither counted (Q-AGENT-33). Every turn counts, a turn that carries the browser's action results too. The claim is what
// [Usage.Release] ends. Admit deletes nothing: the days are kept for the retention, which the task agent-usage-cleanup sweeps.
func (u *Usage) Admit(ctx context.Context, who Caller, now time.Time, c Connection) (claim string, err error) {
	day := Day(now)
	claim = uuid.NewString()
	admitted := false
	turns, tokens, slots := c.TurnsPerDay, c.TokensPerDay, 1
	if who.Anonymous {
		turns, tokens, slots = unboundedTurns, c.AnonLimit.TokensPerDay, max(1, c.AnonLimit.TurnsAtOnce)
	}
	err = u.db.InTx(ctx, func(tx meta.Tx) error {
		qs, err := queries(tx)
		if err != nil {
			return err
		}
		rows, err := qs.AgentAdmitTurn(ctx, q.AgentAdmitTurnParams{
			PrincipalID: who.ID, Day: day, TurnsPerDay: int32(turns), TokensPerDay: tokens, //nolint:gosec // G115: at most unboundedTurns
		})
		if admitted = len(rows) > 0; err != nil || !admitted {
			return err
		}
		claimed, err := qs.AgentClaimTurn(ctx, q.AgentClaimTurnParams{
			PrincipalID: who.ID, TurnID: claim, Seconds: int32(claimFor / time.Second), Slots: int32(slots), //nolint:gosec // G115: at most MaxAnonymousTurnsAtOnce
		})
		if err == nil && len(claimed) == 0 {
			err = errClaimed
		}
		return err
	})
	switch {
	case errors.Is(err, errClaimed):
		return "", turnRunning(who.Anonymous)
	case err != nil:
		return "", err
	case !admitted:
		return "", limitReached(now, who.Anonymous)
	}
	return claim, nil
}

// Release ends the claim of a turn Admit returned, so the caller's next turn may run. A claim that is not ended lapses after claimFor.
func (u *Usage) Release(ctx context.Context, principal, claim string) error {
	return u.db.InTx(ctx, func(tx meta.Tx) error {
		qs, err := queries(tx)
		if err != nil {
			return err
		}
		return qs.AgentReleaseTurn(ctx, q.AgentReleaseTurnParams{PrincipalID: principal, TurnID: claim})
	})
}

// Charge adds one call of the model to principal's day: its prompt and completion tokens and the tool calls it asked for. over reports
// whether the day's tokens reached the budget, which ends the turn after this call.
func (u *Usage) Charge(ctx context.Context, principal, day string, prompt, completion int64, toolCalls int, budget int64) (over bool, err error) {
	var total int64
	err = u.db.InTx(ctx, func(tx meta.Tx) error {
		qs, err := queries(tx)
		if err != nil {
			return err
		}
		total, err = qs.AgentChargeCall(ctx, q.AgentChargeCallParams{
			PrincipalID: principal, Day: day, PromptTokens: prompt, CompletionTokens: completion, ToolCalls: int32(toolCalls), //nolint:gosec // G115: at most a turn's calls
		})
		return err
	})
	return err == nil && total >= budget, err
}

// RetentionStart is the first day the retention keeps at now: the day of now and the days-1 before it (R-AGENT-009).
func RetentionStart(now time.Time, days int) string {
	y, m, d := now.UTC().Date()
	return Day(time.Date(y, m, d-max(1, days)+1, 0, 0, 0, 0, time.UTC))
}

// TaskUsageCleanup is the daily task that deletes the days before the retention (R-AGENT-009, R-OPS-019).
const TaskUsageCleanup = "agent-usage-cleanup"

// SweepResult is the result of a run of agent-usage-cleanup: the first day kept and how many rows went.
type SweepResult struct {
	Kept    string `json:"kept"`
	Deleted int64  `json:"deleted"`
}

// Sweep deletes the days before the setting's retention at now (the task agent-usage-cleanup); it reads the retention in the same
// transaction, so a change of the setting holds from the next run.
func (u *Usage) Sweep(ctx context.Context, now time.Time) (SweepResult, error) {
	var res SweepResult
	err := u.db.InTx(ctx, func(tx meta.Tx) error {
		qs, err := queries(tx)
		if err != nil {
			return err
		}
		row, err := qs.AgentSettings(ctx)
		if err != nil {
			return err
		}
		res.Kept = RetentionStart(now, int(row.UsageRetentionDays))
		res.Deleted, err = qs.AgentUsageSweep(ctx, res.Kept)
		return err
	})
	return res, err
}

// UsageRow is one caller's sums of a period: a user, or the anonymous callers together.
type UsageRow struct {
	PrincipalID      string
	Kind             string // user, or anonymous
	Name             string
	DisplayName      string
	Turns            int64
	PromptTokens     int64
	CompletionTokens int64
	ToolCalls        int64
	LastUsedAt       time.Time
}

// Sums reads each caller's sums of the UTC days from and to, both included.
func (u *Usage) Sums(ctx context.Context, from, to string) ([]UsageRow, error) {
	var rows []q.AgentUsageSumsRow
	err := u.db.InTx(ctx, func(tx meta.Tx) error {
		qs, err := queries(tx)
		if err != nil {
			return err
		}
		rows, err = qs.AgentUsageSums(ctx, q.AgentUsageSumsParams{FromDay: from, ToDay: to})
		return err
	})
	out := make([]UsageRow, 0, len(rows))
	for _, r := range rows {
		out = append(out, UsageRow{
			PrincipalID: r.PrincipalID, Kind: r.Kind, Name: r.Name, DisplayName: r.DisplayName, Turns: r.Turns, PromptTokens: r.PromptTokens,
			CompletionTokens: r.CompletionTokens, ToolCalls: r.ToolCalls, LastUsedAt: r.LastUsedAt.Time.UTC(),
		})
	}
	return out, err
}
