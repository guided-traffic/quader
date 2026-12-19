package pub

import (
	"context"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/pub/names"
	"github.com/guided-traffic/quader/internal/formats/pub/pubver"
)

// The package screens of the format (R-PUB-026): a version row is keyed by its version as written and ordered by pub's order
// (R-PUB-003). The pubspec's facts, the texts kept of the archive, the dependencies and the retraction's mark are package PUB-8's and
// PUB-5's.

// View is the format's part of the package screens.
func (f *Format) View() formats.ViewAdapter { return viewAdapter{} }

type viewAdapter struct{}

var _ formats.ViewAdapter = viewAdapter{}

// Compare orders versions by pub's order (pubver.Compare); a string that is no version sorts before every version.
func (viewAdapter) Compare(a, b string) int { return pubver.CompareStrings(a, b) }

// SortKey is the stored key of a version (pubver.Key).
func (viewAdapter) SortKey(v string) []byte { return pubver.Key(v) }

// Prerelease reports a version with a pre-release, which a resolution passes over while a release fits (R-PUB-003).
func (viewAdapter) Prerelease(v string) bool {
	p, err := pubver.Parse(v)
	return err == nil && p.IsPreRelease()
}

// Stored lists the versions a local repository serves of a package: the live ones, the newest publish first.
func (viewAdapter) Stored(ctx context.Context, ports formats.DataPorts, q formats.StoredQuery) (formats.Stored, error) {
	if q.Repo.Class != formats.Local || q.Limit <= 0 {
		return formats.Stored{}, nil
	}
	st, err := hostPort(ports)
	if err != nil {
		return formats.Stored{}, err
	}
	vs, err := st.StoredVersions(ctx, q.Repo.ID, names.Fold(q.Package), q.Limit)
	return formats.Stored{Versions: vs}, err
}

// Withheld names none: a version the format does not serve has no live archive.
func (viewAdapter) Withheld(context.Context, formats.DataPorts, []string) ([]formats.VersionID, error) {
	return nil, nil
}

// Find has nothing to search beyond the name until the view data of package PUB-8.
func (viewAdapter) Find(context.Context, formats.DataPorts, formats.ViewFind, int) ([]formats.VersionID, error) {
	return nil, nil
}

// Describe has nothing to add to a version's row until the view data of package PUB-8 and the retraction of package PUB-5.
func (viewAdapter) Describe(_ context.Context, _ formats.DataPorts, vs []formats.ViewVersion, _ formats.ViewFields, _ func(string) bool) (map[formats.VersionID]formats.ViewData, error) {
	out := make(map[formats.VersionID]formats.ViewData, len(vs))
	for _, v := range vs {
		out[v.ID] = formats.ViewData{}
	}
	return out, nil
}
