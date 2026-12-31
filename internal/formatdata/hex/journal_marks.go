package hex

import (
	"context"

	"github.com/guided-traffic/quader/internal/audit"
	"github.com/guided-traffic/quader/internal/formatdata/marks"
	"github.com/guided-traffic/quader/internal/formats/hex/rows"
	"github.com/guided-traffic/quader/internal/journal"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
)

// A retirement in the revocation journal and its replay (R-HA-054, Q-HA-63450; internal/formatdata/marks): the reason and the message of
// the release's row.

const formatID = "hex"

func init() { marks.Register(formatID, decodeMark) }

// lastReason is the highest of Hex's reasons, 0 to 4.
const lastReason = 4

// retiredMark is the mark of a retirement; Reason is always there.
type retiredMark struct {
	Reason  *int32 `json:"reason"`
	Message string `json:"message,omitempty"`
}

// retirementEntry is the entry of a retirement or of its undoing.
func retirementEntry(c rows.RetireChange) (marks.Entry, any) {
	e := marks.Entry{Format: formatID, Repository: c.RepoID, Package: c.Name, Version: c.Version, Change: audit.ChangeUnyank}
	if c.Retired == nil {
		return e, nil
	}
	e.Change = audit.ChangeYank
	return e, retiredMark{Reason: &c.Retired.Reason, Message: c.Retired.Message}
}

func decodeMark(e marks.Entry) (marks.Apply, string) {
	var m retiredMark
	retired, why := e.Act(true, audit.ChangeYank, audit.ChangeUnyank, &m)
	switch {
	case why != "":
	case !e.OneFile():
		why = marks.NoChange
	case retired && (m.Reason == nil || *m.Reason < 0 || *m.Reason > lastReason || !marks.Text(m.Message, marks.MaxReason)):
		why = marks.NoMark
	}
	arg := q.HexSetRetirementParams{RepoID: e.Repository, Name: e.Package, Version: e.Version, RetiredMsg: m.Message}
	if retired && why == "" {
		arg.RetiredReason.Int16, arg.RetiredReason.Valid = int16(*m.Reason), true //nolint:gosec // G115: 0 to 4, checked above
	}
	return func(ctx context.Context, t marks.Target) (journal.Outcome, error) {
		return repeatRetirement(ctx, t, arg)
	}, why
}

// repeatRetirement compares first: the statement of a retirement writes the row whatever it holds.
func repeatRetirement(ctx context.Context, t marks.Target, arg q.HexSetRetirementParams) (journal.Outcome, error) {
	rs, err := t.Q.HexRelease(ctx, q.HexReleaseParams{RepoID: arg.RepoID, Name: arg.Name, Version: arg.Version})
	switch {
	case err != nil || len(rs) == 0 || !rs[0].Held || rs[0].Trashed:
		return journal.SubjectUnknown, err
	case rs[0].RetiredReason == arg.RetiredReason && rs[0].RetiredMsg == arg.RetiredMsg:
		return journal.AlreadyInEffect, nil
	}
	n, err := t.Q.HexSetRetirement(ctx, arg)
	return marks.Outcome(n > 0), err
}
