package view

import (
	"context"
	"slices"

	"github.com/guided-traffic/quader/internal/meta/postgres/q"
)

// A version is a pre-release by the stored flag of its version rows (api-and-ui.md Q-API-433, architecture.md Q-ARCH-1507): the lists of
// versions, their filter, the version's page and the latest version read it. The host writes that flag from the adapter's Prerelease and,
// for a format whose data marks a pre-release beside its number ([Flagger], Open VSX's flag), from the version's data; so for every other
// format it is the adapter's answer, asked without a read, and for a flagging format the versions whose rows carry the flag are read in
// one statement. A version two package rows hold is a pre-release when either row says so.

// flags reports whether the adapter's format flags pre-releases by its data, so that its stored flags are read.
func flags(a Adapter) bool {
	f, ok := a.(Flagger)
	return ok && f.FlagsPrereleases()
}

// flaggedVersions reads the versions of the package rows whose stored flag says they are pre-releases, by package row.
func (s *Service) flaggedVersions(ctx context.Context, pkgIDs []int64) (map[int64]map[string]bool, error) {
	out := map[int64]map[string]bool{}
	if len(pkgIDs) == 0 {
		return out, nil
	}
	var rows []q.PackageViewFlaggedVersionsRow
	if err := s.read(ctx, func(qs *q.Queries) (err error) {
		rows, err = qs.PackageViewFlaggedVersions(ctx, pkgIDs)
		return err
	}); err != nil {
		return nil, err
	}
	for _, r := range rows {
		if out[r.PackageID] == nil {
			out[r.PackageID] = map[string]bool{}
		}
		out[r.PackageID][r.Version] = true
	}
	return out, nil
}

// prereleaseOf is the answer for the versions of the given package rows, the package rows of one name.
func (s *Service) prereleaseOf(ctx context.Context, a Adapter, pkgIDs []int64) (func(version string) bool, error) {
	if !flags(a) {
		return a.Prerelease, nil
	}
	by, err := s.flaggedVersions(ctx, pkgIDs)
	if err != nil {
		return nil, err
	}
	return flaggedOf(a, by, pkgIDs), nil
}

// flaggedOf is the answer over the flags read of the given package rows.
func flaggedOf(a Adapter, by map[int64]map[string]bool, pkgIDs []int64) func(string) bool {
	return func(v string) bool {
		for _, id := range pkgIDs {
			if by[id][v] {
				return true
			}
		}
		return a.Prerelease(v)
	}
}

// prereleaseAdapter is an Adapter whose Prerelease is the stored answer: what the page walks of the versions' lists read for their filter.
// It is handed only to code that asks the adapter for its order and its pre-releases, never to code that looks for an optional part of it.
type prereleaseAdapter struct {
	Adapter
	pre func(string) bool
}

func (p prereleaseAdapter) Prerelease(v string) bool { return p.pre(v) }

// listFlags gathers, for a list of packages, the package rows of each package whose format flags pre-releases, and the flags read of
// them in one statement.
type listFlags struct {
	rowsOf  map[string][]int64 // by the package's key
	ids     []int64
	flagged map[int64]map[string]bool
}

// add notes the package row of a candidate version where its format flags pre-releases.
func (l *listFlags) add(as Adapters, format, key string, pkgID int64) {
	if a, ok := as.For(format); ok && flags(a) && !slices.Contains(l.rowsOf[key], pkgID) {
		l.rowsOf[key] = append(l.rowsOf[key], pkgID)
		l.ids = append(l.ids, pkgID)
	}
}

// adapter is a for the package of the key, answering by the stored flags where its format flags pre-releases.
func (l *listFlags) adapter(a Adapter, key string) Adapter {
	if ids := l.rowsOf[key]; len(ids) > 0 {
		return prereleaseAdapter{Adapter: a, pre: flaggedOf(a, l.flagged, ids)}
	}
	return a
}
