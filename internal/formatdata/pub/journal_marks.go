package pub

import (
	"context"

	"github.com/guided-traffic/quader/internal/audit"
	"github.com/guided-traffic/quader/internal/formatdata/marks"
	"github.com/guided-traffic/quader/internal/formats/pub/names"
	"github.com/guided-traffic/quader/internal/formats/pub/pubver"
	"github.com/guided-traffic/quader/internal/formats/pub/rows"
	"github.com/guided-traffic/quader/internal/journal"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
)

// A retraction of a version and a discontinuation of a package in the revocation journal and their replay (R-HA-054, Q-HA-63450;
// internal/formatdata/marks). An entry with a version is the one, an entry without the other.

const formatID = "pub"

func init() { marks.Register(formatID, decodeMark) }

// retractionEntry is the entry of a retraction or of its undoing.
func retractionEntry(c rows.Retraction) (marks.Entry, any) {
	change, mark := marks.YankEntry(c.Retracted, c.Reason)
	return marks.Entry{Format: formatID, Repository: c.RepoID, Package: c.Name, Version: c.Version, Change: change}, mark
}

// discontinuedMark is the mark of a discontinuation: the package that replaces it, "" for none.
type discontinuedMark struct {
	ReplacedBy string `json:"replacedBy,omitempty"`
}

// discontinuationEntry is the entry of a discontinuation or of its clearing.
func discontinuationEntry(c rows.Discontinuation) (marks.Entry, any) {
	e := marks.Entry{Format: formatID, Repository: c.RepoID, Package: c.Name, Change: audit.ChangeUndeprecate}
	if !c.Discontinued {
		return e, nil
	}
	e.Change = audit.ChangeDeprecate
	return e, discontinuedMark{ReplacedBy: c.ReplacedBy}
}

func decodeMark(e marks.Entry) (marks.Apply, string) {
	if e.Version == "" {
		return decodeDiscontinuation(e)
	}
	retracted, y, why := marks.ReadYank(e)
	v, err := pubver.Parse(e.Version)
	if why == "" && (err != nil || !e.OneFile()) {
		why = marks.NoChange
	}
	arg := q.PubSetRetractedParams{Retracted: retracted, RetractReason: y.Reason, RepoID: e.Repository, NameFold: names.Fold(e.Package)}
	return func(ctx context.Context, t marks.Target) (journal.Outcome, error) {
		arg.VersionCanon = v.Canonical()
		n, err := t.Q.PubSetRetracted(ctx, arg)
		return marks.Outcome(n > 0), err
	}, why
}

func decodeDiscontinuation(e marks.Entry) (marks.Apply, string) {
	var m discontinuedMark
	ended, why := e.Act(false, audit.ChangeDeprecate, audit.ChangeUndeprecate, &m)
	if why == "" && m.ReplacedBy != "" && (names.Valid(m.ReplacedBy) != nil || names.Fold(m.ReplacedBy) == names.Fold(e.Package)) {
		why = marks.NoMark
	}
	arg := q.PubSetDiscontinuedParams{Discontinued: ended, ReplacedBy: m.ReplacedBy, RepoID: e.Repository, NameFold: names.Fold(e.Package)}
	return func(ctx context.Context, t marks.Target) (journal.Outcome, error) {
		n, err := t.Q.PubSetDiscontinued(ctx, arg)
		return marks.Outcome(n > 0), err
	}, why
}
