package conda

import (
	"context"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/conda/version"
)

// The package screens of the format (R-CONDA-022): a version row is keyed by its version as written and ordered by conda's order
// (R-CONDA-003). The facts of about.json, a version's files and its dependencies are package CONDA-11's.

// View is the format's part of the package screens.
func (f *Format) View() formats.ViewAdapter { return viewAdapter{} }

type viewAdapter struct{}

var _ formats.ViewAdapter = viewAdapter{}

// Compare orders versions by conda's VersionOrder (R-CONDA-003); a string that is no version sorts before every version.
func (viewAdapter) Compare(a, b string) int {
	va, ea := version.Parse(a)
	vb, eb := version.Parse(b)
	switch {
	case ea != nil && eb != nil:
		if a < b {
			return -1
		} else if a > b {
			return 1
		}
		return 0
	case ea != nil:
		return -1
	case eb != nil:
		return 1
	}
	return version.Compare(va, vb)
}

// SortKey is the stored key of a version (version.SortKeyOf).
func (viewAdapter) SortKey(v string) []byte { return version.SortKeyOf(v) }

// Prerelease is false for every version: conda has no channel of pre-releases a solver passes over by the version alone; a `rc` or
// `dev` version is installed when it is the highest one a spec allows.
func (viewAdapter) Prerelease(string) bool { return false }

// Stored lists the versions a local repository serves of a package: those with a live file, the newest publish first.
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

// Withheld names none: a version the format does not serve has no live file.
func (viewAdapter) Withheld(context.Context, formats.DataPorts, []string) ([]formats.VersionID, error) {
	return nil, nil
}

// Find has nothing to search beyond the name until the view data of package CONDA-11.
func (viewAdapter) Find(context.Context, formats.DataPorts, formats.ViewFind, int) ([]formats.VersionID, error) {
	return nil, nil
}

// Describe adds nothing to the generic rows until the view data of package CONDA-11.
func (viewAdapter) Describe(_ context.Context, _ formats.DataPorts, vs []formats.ViewVersion, _ formats.ViewFields, _ func(string) bool) (map[formats.VersionID]formats.ViewData, error) {
	out := make(map[formats.VersionID]formats.ViewData, len(vs))
	for _, v := range vs {
		out[v.ID] = formats.ViewData{}
	}
	return out, nil
}
