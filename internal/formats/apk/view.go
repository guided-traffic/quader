package apk

import (
	"context"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/apk/version"
)

// The package screens of the format (R-APK-022, package APK-8 adds the details): a version row is keyed by its version as written and
// ordered by apk's order (R-APK-005).

// View is the format's part of the package screens.
func (f *Format) View() formats.ViewAdapter { return viewAdapter{} }

type viewAdapter struct{}

var _ formats.ViewAdapter = viewAdapter{}

// Compare orders versions by apk's order (R-APK-005).
func (viewAdapter) Compare(a, b string) int { return version.Compare(a, b) }

// SortKey is the stored key of a version (version.SortKey).
func (viewAdapter) SortKey(v string) []byte { return version.SortKey(v) }

// Prerelease is false for every version (Q-APK-28): apk installs the highest version an index lists, `_rc1` and `_alpha` included, so no
// version is passed over.
func (viewAdapter) Prerelease(string) bool { return false }

// Stored lists the versions a local or a remote repository holds of a package: those with a live file, the newest upload or fill first.
func (viewAdapter) Stored(ctx context.Context, ports formats.DataPorts, q formats.StoredQuery) (formats.Stored, error) {
	if q.Repo.Class == formats.Virtual || q.Limit <= 0 {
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

// Find has nothing to search beyond the name until the details of package APK-8.
func (viewAdapter) Find(context.Context, formats.DataPorts, formats.ViewFind, int) ([]formats.VersionID, error) {
	return nil, nil
}

// Describe adds nothing to the generic rows until the details of package APK-8.
func (viewAdapter) Describe(_ context.Context, _ formats.DataPorts, vs []formats.ViewVersion, _ formats.ViewFields, _ func(string) bool) (map[formats.VersionID]formats.ViewData, error) {
	out := make(map[formats.VersionID]formats.ViewData, len(vs))
	for _, v := range vs {
		out[v.ID] = formats.ViewData{}
	}
	return out, nil
}
