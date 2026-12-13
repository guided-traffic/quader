package gomod

import (
	"context"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/go/version"
)

// View is the format's part of the package screens (R-GO-001): a version row is keyed by its canonical version and ordered by semantic
// version precedence (R-GO-004). What the screens show of a version beyond the generic rows, the README and the facts of its go.mod,
// is not described yet.
func (f *Format) View() formats.ViewAdapter { return viewAdapter{} }

type viewAdapter struct{}

var _ formats.ViewAdapter = viewAdapter{}

// Compare orders versions by semantic version precedence (R-GO-004).
func (viewAdapter) Compare(a, b string) int { return version.Compare(a, b) }

// SortKey is the stored key of a version (version.SortKey).
func (viewAdapter) SortKey(v string) []byte { return version.SortKey(v) }

// Prerelease is true for a pre-release and for a pseudo-version, which the go command passes over for a release (R-GO-004, Q-GO-6).
func (viewAdapter) Prerelease(v string) bool {
	return version.Canonical(v) && (version.IsPrerelease(v) || version.IsPseudo(v))
}

// Stored lists the versions a local repository serves of a module: those with a live row, the newest publish first.
func (viewAdapter) Stored(ctx context.Context, ports formats.DataPorts, q formats.StoredQuery) (formats.Stored, error) {
	if q.Repo.Class != formats.Local || q.Limit <= 0 {
		return formats.Stored{}, nil
	}
	st, err := hostPort(ports)
	if err != nil {
		return formats.Stored{}, err
	}
	vs, err := st.StoredVersions(ctx, q.Repo.ID, q.Package, q.Limit)
	return formats.Stored{Versions: vs}, err
}

// Withheld names none: a version the format does not serve has no live row.
func (viewAdapter) Withheld(context.Context, formats.DataPorts, []string) ([]formats.VersionID, error) {
	return nil, nil
}

// Find has nothing to search beyond the module path until a version is described.
func (viewAdapter) Find(context.Context, formats.DataPorts, formats.ViewFind, int) ([]formats.VersionID, error) {
	return nil, nil
}

// Describe describes nothing yet: the generic rows are what the screens show of a version.
func (viewAdapter) Describe(context.Context, formats.DataPorts, []formats.ViewVersion, formats.ViewFields, func(string) bool) (map[formats.VersionID]formats.ViewData, error) {
	return map[formats.VersionID]formats.ViewData{}, nil
}
