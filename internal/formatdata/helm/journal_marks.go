package helm

import (
	"context"

	"github.com/guided-traffic/quader/internal/audit"
	"github.com/guided-traffic/quader/internal/formatdata/marks"
	"github.com/guided-traffic/quader/internal/formats/helm/rows"
	"github.com/guided-traffic/quader/internal/journal"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
)

// The deprecation of a chart version in the revocation journal and its replay (R-HA-054, Q-HA-63450; internal/formatdata/marks): what the
// index writes of the version, and the repository's index revision, which every change of the index raises. The mark has no member.

const formatID = "helm"

func init() { marks.Register(formatID, decodeMark) }

// deprecationEntry is the entry of a deprecation or of its clearing.
func deprecationEntry(c rows.DeprecationChange) marks.Entry {
	e := marks.Entry{Format: formatID, Repository: c.RepoID, Package: c.Name, Version: c.Version, Change: audit.ChangeUndeprecate}
	if c.Deprecated {
		e.Change = audit.ChangeDeprecate
	}
	return e
}

func decodeMark(e marks.Entry) (marks.Apply, string) {
	deprecated, why := e.Act(true, audit.ChangeDeprecate, audit.ChangeUndeprecate, &struct{}{})
	if why == "" && !e.OneFile() {
		why = marks.NoChange
	}
	return func(ctx context.Context, t marks.Target) (journal.Outcome, error) {
		if !deprecated && rows.ChartDeprecated(t.Attributes) {
			return journal.SubjectUnknown, nil // its Chart.yaml deprecates it, which no act clears
		}
		n, err := t.Q.HelmSetDeprecation(ctx, q.HelmSetDeprecationParams{Deprecated: deprecated, RepoID: e.Repository, Name: e.Package, Version: e.Version})
		if err != nil || n == 0 {
			return marks.Outcome(false), err
		}
		_, err = t.Q.HelmRaiseRevision(ctx, e.Repository)
		return journal.Applied, err
	}, why
}
