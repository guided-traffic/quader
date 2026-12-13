package maven

import (
	"context"
	"strings"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/maven/version"
)

// View is the format's part of the package screens (R-MVN-001): a version row is keyed by its version folder and ordered by Maven's
// order (R-MVN-004), so that the version rows a deploy writes carry their sort key and their pre-release answer from the first one on.
// What the screens show of a version beyond the generic rows, the POM's facts and the files grouped, is R-MVN-023's.
func (f *Format) View() formats.ViewAdapter { return viewAdapter{} }

type viewAdapter struct{}

var _ formats.ViewAdapter = viewAdapter{}

// Compare orders versions by Maven's order, two versions it makes equal by their text (R-MVN-004, Q-MVN-4).
func (viewAdapter) Compare(a, b string) int { return version.Compare(a, b) }

// SortKey is the stored key of a version (version.SortKey).
func (viewAdapter) SortKey(v string) []byte { return version.SortKey(v) }

// Prerelease is true for a version with a qualifier below the release and for every snapshot version (R-MVN-004).
func (viewAdapter) Prerelease(v string) bool { return version.IsPrerelease(v) }

// Stored lists the versions a local repository serves of a package: those that hold a file, the newest deploy first.
func (viewAdapter) Stored(ctx context.Context, ports formats.DataPorts, q formats.StoredQuery) (formats.Stored, error) {
	g, a, ok := strings.Cut(q.Package, ":")
	if q.Repo.Class != formats.Local || q.Limit <= 0 || !ok {
		return formats.Stored{}, nil
	}
	st, err := hostPort(ports)
	if err != nil {
		return formats.Stored{}, err
	}
	vs, err := st.StoredVersions(ctx, q.Repo.ID, g, a, q.Limit)
	return formats.Stored{Versions: vs}, err
}

// Withheld names none: a version the format does not serve holds no file.
func (viewAdapter) Withheld(context.Context, formats.DataPorts, []string) ([]formats.VersionID, error) {
	return nil, nil
}

// Find has nothing to search beyond the package name until a version is described (R-MVN-023).
func (viewAdapter) Find(context.Context, formats.DataPorts, formats.ViewFind, int) ([]formats.VersionID, error) {
	return nil, nil
}

// Describe describes nothing yet: the generic rows are what the screens show of a version (R-MVN-023).
func (viewAdapter) Describe(context.Context, formats.DataPorts, []formats.ViewVersion, formats.ViewFields, func(string) bool) (map[formats.VersionID]formats.ViewData, error) {
	return map[formats.VersionID]formats.ViewData{}, nil
}
