package agent

import (
	"context"
	"time"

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

// limitReached is the 429 agent_limit_reached with Retry-After at the next UTC midnight (R-AGENT-009).
func limitReached(now time.Time) error {
	retry := nextMidnight(now).Sub(now)
	return errs.E(errs.RateLimited, errs.CodeAgentLimitReached,
		"Your assistant's turns or tokens of today are spent; they return at midnight UTC.", errs.WithRetryAfter(retry))
}

// Usage counts each user's turns, tokens and tool calls of a UTC day in PostgreSQL, so every replica of the role api sees the same
// figure (R-AGENT-009, Q-AGENT-17).
type Usage struct{ db meta.Runner }

// NewUsage creates the counters on db.
func NewUsage(db meta.Runner) *Usage { return &Usage{db: db} }

// Admit counts a turn of principal on day when the day's turns and tokens are below the budgets, and forgets the user's earlier days;
// a turn over either budget is the 429 agent_limit_reached, before the model is called. Every turn counts, a turn that carries the
// browser's action results too.
func (u *Usage) Admit(ctx context.Context, principal string, now time.Time, c Connection) error {
	day := Day(now)
	admitted := false
	err := u.db.InTx(ctx, func(tx meta.Tx) error {
		qs, err := queries(tx)
		if err != nil {
			return err
		}
		if err := qs.AgentForgetEarlierDays(ctx, qForget(principal, day)); err != nil {
			return err
		}
		rows, err := qs.AgentAdmitTurn(ctx, qAdmit(principal, day, c))
		admitted = len(rows) > 0
		return err
	})
	if err != nil {
		return err
	}
	if !admitted {
		return limitReached(now)
	}
	return nil
}

// Charge adds one call of the model to principal's day: its tokens and the tool calls it asked for. over reports whether the day's
// tokens reached the budget, which ends the turn after this call.
func (u *Usage) Charge(ctx context.Context, principal, day string, tokens int64, toolCalls int, budget int64) (over bool, err error) {
	var total int64
	err = u.db.InTx(ctx, func(tx meta.Tx) error {
		qs, err := queries(tx)
		if err != nil {
			return err
		}
		total, err = qs.AgentChargeCall(ctx, qCharge(principal, day, tokens, toolCalls))
		return err
	})
	return err == nil && total >= budget, err
}

func qForget(principal, day string) q.AgentForgetEarlierDaysParams {
	return q.AgentForgetEarlierDaysParams{PrincipalID: principal, Day: day}
}

func qAdmit(principal, day string, c Connection) q.AgentAdmitTurnParams {
	return q.AgentAdmitTurnParams{
		PrincipalID: principal, Day: day, TurnsPerDay: int32(c.TurnsPerDay), TokensPerDay: c.TokensPerDay, //nolint:gosec // G115: at most MaxTurnsPerDay
	}
}

func qCharge(principal, day string, tokens int64, toolCalls int) q.AgentChargeCallParams {
	return q.AgentChargeCallParams{PrincipalID: principal, Day: day, Tokens: tokens, ToolCalls: int32(toolCalls)} //nolint:gosec // G115: at most a turn's calls
}
