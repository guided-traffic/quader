package nuget

import (
	"context"
	"encoding/json"
	"slices"

	"github.com/guided-traffic/quader/internal/audit"
	"github.com/guided-traffic/quader/internal/formatdata/marks"
	"github.com/guided-traffic/quader/internal/formats/nuget/id"
	"github.com/guided-traffic/quader/internal/formats/nuget/rows"
	"github.com/guided-traffic/quader/internal/formats/nuget/version"
	"github.com/guided-traffic/quader/internal/journal"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
)

// The listing and the deprecation of a version in the revocation journal and their replay (R-NUGET-033, Q-NUGET-20170, R-HA-054;
// internal/formatdata/marks): an unlist, a relist, a deprecation and its clearing. They decide no number: a version the database does not
// hold stays unknown, and the entries of replayPackage, whose end state no order may change, are not read here.

const formatID = "nuget"

func init() { marks.Register(formatID, decodeMark) }

func markEntry(repoID int64, lowerID, lowerVersion, change string) marks.Entry {
	return marks.Entry{Format: formatID, Repository: repoID, Package: lowerID, Version: lowerVersion, Change: change}
}

// decodeMark reads the part of an entry; the mark of a deprecation is the deprecation as the row holds it.
func decodeMark(e marks.Entry) (marks.Apply, string) {
	if !e.OneFile() {
		return nil, marks.NoChange
	}
	switch e.Change {
	case audit.ChangeUnlist, audit.ChangeRelist:
		_, why := e.Act(true, e.Change, e.Change, nil)
		return func(ctx context.Context, t marks.Target) (journal.Outcome, error) {
			n, err := t.Q.NuGetSetListed(ctx, q.NuGetSetListedParams{Listed: e.Change == audit.ChangeRelist, VersionID: t.VersionID})
			return marks.Outcome(n > 0), err
		}, why
	}
	var d rows.Deprecation
	deprecated, why := e.Act(true, audit.ChangeDeprecate, audit.ChangeUndeprecate, &d)
	if why == "" && deprecated && !deprecates(d) {
		why = marks.NoMark
	}
	return func(ctx context.Context, t marks.Target) (journal.Outcome, error) {
		arg := q.NuGetSetDeprecationParams{VersionID: t.VersionID}
		if deprecated {
			raw, err := json.Marshal(d)
			if err != nil {
				return journal.SubjectUnknown, err
			}
			arg.Deprecation = string(raw)
		}
		n, err := t.Q.NuGetSetDeprecation(ctx, arg)
		return marks.Outcome(n > 0), err
	}, why
}

// deprecates reports whether d is a deprecation the management operation could have stored (R-NUGET-036).
func deprecates(d rows.Deprecation) bool {
	if len(d.Reasons) == 0 || len(d.Reasons) > len(rows.DeprecationReasons()) || !marks.Text(d.Message, marks.MaxMessage) {
		return false
	}
	for _, r := range d.Reasons {
		if !slices.Contains(rows.DeprecationReasons(), r) {
			return false
		}
	}
	a := d.AlternatePackage
	if a == nil {
		return true
	}
	if id.ValidateUpstream(a.ID) != nil {
		return false
	}
	if a.Range == "*" {
		return true
	}
	_, err := version.ParseRange(a.Range)
	return err == nil
}
