package cargo

import (
	"context"

	"github.com/guided-traffic/quader/internal/formatdata/marks"
	"github.com/guided-traffic/quader/internal/formats/cargo/index"
	"github.com/guided-traffic/quader/internal/formats/cargo/rows"
	"github.com/guided-traffic/quader/internal/formats/cargo/semver"
	"github.com/guided-traffic/quader/internal/journal"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
)

// A yank in the revocation journal and its replay (R-HA-054, Q-HA-63450; internal/formatdata/marks): the row with its reason, and the
// version's index line, built from the stored one.

const formatID = "cargo"

func init() { marks.Register(formatID, decodeMark) }

// yankEntry is the entry of a yank or of its undoing.
func yankEntry(c rows.YankChange) (marks.Entry, any) {
	change, mark := marks.YankEntry(c.Yanked, c.Reason)
	return marks.Entry{Format: formatID, Repository: c.RepoID, Package: c.Canonical, Version: c.Version, Change: change}, mark
}

func decodeMark(e marks.Entry) (marks.Apply, string) {
	yanked, y, why := marks.ReadYank(e)
	if why == "" && !e.OneFile() {
		why = marks.NoChange
	}
	return func(ctx context.Context, t marks.Target) (journal.Outcome, error) {
		return repeatYank(ctx, t, yanked, y.Reason)
	}, why
}

func repeatYank(ctx context.Context, t marks.Target, yanked bool, reason string) (journal.Outcome, error) {
	canon := semver.Canon(t.Entry.Version)
	rs, err := t.Q.CargoVersion(ctx, q.CargoVersionParams{RepoID: t.Entry.Repository, NameCanon: t.Entry.Package, VersionCanon: canon})
	switch {
	case err != nil || len(rs) == 0 || rs[0].State != rows.StateLive:
		return journal.SubjectUnknown, err
	case rs[0].Yanked == yanked && rs[0].YankReason == reason:
		return journal.AlreadyInEffect, nil
	}
	line, err := index.Yanked(rs[0].Line, yanked, index.MaxLineBytes)
	if err != nil {
		return journal.SubjectUnknown, nil //nolint:nilerr // a stored line that does not read, or takes no yank, is no crate the entry is about; an error would end the replay
	}
	n, err := t.Q.CargoSetYank(ctx, q.CargoSetYankParams{
		Yanked: yanked, YankReason: reason, Line: line, RepoID: t.Entry.Repository, NameCanon: t.Entry.Package, VersionCanon: canon,
	})
	return marks.Outcome(n > 0), err
}
