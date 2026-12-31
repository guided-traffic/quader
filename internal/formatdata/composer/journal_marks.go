package composer

import (
	"context"

	"github.com/guided-traffic/quader/internal/audit"
	"github.com/guided-traffic/quader/internal/formatdata/marks"
	"github.com/guided-traffic/quader/internal/formats/composer/names"
	"github.com/guided-traffic/quader/internal/formats/composer/rows"
	"github.com/guided-traffic/quader/internal/journal"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
)

// The abandoned mark of a package in the revocation journal and its replay (R-HA-054, Q-HA-63450; internal/formatdata/marks). The replay
// names no principal who set it.

const formatID = "composer"

func init() { marks.Register(formatID, decodeMark) }

// abandonedMark is the mark of an abandoned package: the package to use instead, "" for none.
type abandonedMark struct {
	Replacement string `json:"replacement,omitempty"`
}

// abandonmentEntry is the entry of an abandoned mark, or of its clearing for nil.
func abandonmentEntry(repoID int64, name string, a *rows.Abandoned) (marks.Entry, any) {
	e := marks.Entry{Format: formatID, Repository: repoID, Package: name, Change: audit.ChangeUndeprecate}
	if a == nil {
		return e, nil
	}
	e.Change = audit.ChangeDeprecate
	return e, abandonedMark{Replacement: a.Replacement}
}

func decodeMark(e marks.Entry) (marks.Apply, string) {
	var m abandonedMark
	abandoned, why := e.Act(false, audit.ChangeDeprecate, audit.ChangeUndeprecate, &m)
	if why == "" && m.Replacement != "" && (names.Valid(m.Replacement) != nil || m.Replacement == e.Package) {
		why = marks.NoMark
	}
	return func(ctx context.Context, t marks.Target) (journal.Outcome, error) {
		if !abandoned {
			n, err := t.Q.ComposerClearAbandoned(ctx, q.ComposerClearAbandonedParams{RepoID: e.Repository, Name: e.Package})
			return marks.Outcome(n > 0), err
		}
		n, err := t.Q.ComposerSetAbandoned(ctx, q.ComposerSetAbandonedParams{RepoID: e.Repository, Name: e.Package, Replacement: m.Replacement})
		return marks.Outcome(n > 0), err
	}, why
}
