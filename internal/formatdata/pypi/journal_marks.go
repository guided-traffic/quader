package pypi

import (
	"context"

	"github.com/guided-traffic/quader/internal/formatdata/marks"
	"github.com/guided-traffic/quader/internal/formats/pypi/rows"
	"github.com/guided-traffic/quader/internal/journal"
)

// A yank in the revocation journal and its replay (R-HA-054, Q-HA-63450; internal/formatdata/marks): the version's row in pypi_yanks.

const formatID = "pypi"

func init() { marks.Register(formatID, decodeMark) }

// yankEntry is the entry of a yank or of its undoing.
func yankEntry(c rows.YankChange) (marks.Entry, any) {
	change, mark := marks.YankEntry(c.Yanked, c.Reason)
	return marks.Entry{Format: formatID, Repository: c.RepoID, Package: c.Project, Version: c.Version, Change: change}, mark
}

func decodeMark(e marks.Entry) (marks.Apply, string) {
	yanked, y, why := marks.ReadYank(e)
	if why == "" && !e.OneFile() {
		why = marks.NoChange
	}
	return func(ctx context.Context, t marks.Target) (journal.Outcome, error) {
		// A store without a recorder writes the row alone.
		changed, err := (&Store{}).SetYank(ctx, t.Tx, rows.YankChange{VersionID: t.VersionID, Yanked: yanked, Reason: y.Reason})
		return marks.Outcome(changed), err
	}, why
}
