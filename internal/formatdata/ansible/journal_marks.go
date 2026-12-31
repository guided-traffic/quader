package ansible

import (
	"context"

	"github.com/guided-traffic/quader/internal/audit"
	"github.com/guided-traffic/quader/internal/formatdata/marks"
	"github.com/guided-traffic/quader/internal/formats/ansible/rows"
	"github.com/guided-traffic/quader/internal/journal"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
)

// The deprecation of a collection in the revocation journal and its replay (R-HA-054, Q-HA-63450; internal/formatdata/marks). The replay
// names no principal who set it.

const formatID = "ansible"

func init() { marks.Register(formatID, decodeMark) }

// deprecatedMark is the mark of a deprecated collection: its message, "" for none.
type deprecatedMark struct {
	Message string `json:"message,omitempty"`
}

// deprecationEntry is the entry of a deprecation, or of its clearing for nil.
func deprecationEntry(repoID int64, name string, d *rows.CollectionDeprecation) (marks.Entry, any) {
	e := marks.Entry{Format: formatID, Repository: repoID, Package: name, Change: audit.ChangeUndeprecate}
	if d == nil {
		return e, nil
	}
	e.Change = audit.ChangeDeprecate
	return e, deprecatedMark{Message: d.Message}
}

func decodeMark(e marks.Entry) (marks.Apply, string) {
	var m deprecatedMark
	deprecated, why := e.Act(false, audit.ChangeDeprecate, audit.ChangeUndeprecate, &m)
	if why == "" && !marks.Text(m.Message, marks.MaxMessage) {
		why = marks.NoMark
	}
	return func(ctx context.Context, t marks.Target) (journal.Outcome, error) {
		if !deprecated {
			n, err := t.Q.AnsibleClearCollectionDeprecation(ctx, q.AnsibleClearCollectionDeprecationParams{RepoID: e.Repository, Name: e.Package})
			return marks.Outcome(n > 0), err
		}
		n, err := t.Q.AnsibleSetCollectionDeprecation(ctx, q.AnsibleSetCollectionDeprecationParams{RepoID: e.Repository, Name: e.Package, Message: m.Message})
		return marks.Outcome(n > 0), err
	}, why
}
