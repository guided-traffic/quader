package hex

import (
	"context"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/hex/hexver"
	"github.com/guided-traffic/quader/internal/formats/hex/rows"
	"github.com/guided-traffic/quader/internal/formats/versionkey"
)

// The package screens of the format (R-HEX-023): a version row is keyed by the release's version and ordered by Elixir's order
// (R-HEX-003). The facts of metadata.config, the dependencies and the advisories are package HEX-11's.

// View is the format's part of the package screens.
func (f *Format) View() formats.ViewAdapter { return viewAdapter{} }

type viewAdapter struct{}

var _ formats.ViewAdapter = viewAdapter{}

// Compare orders versions as Elixir's Version.compare (R-HEX-003); a string that is no version sorts before every version, and two that
// compare equal (build metadata alone) by their text.
func (viewAdapter) Compare(a, b string) int {
	va, ea := hexver.Parse(a)
	vb, eb := hexver.Parse(b)
	switch {
	case ea != nil && eb != nil:
		return compareText(a, b)
	case ea != nil:
		return -1
	case eb != nil:
		return 1
	}
	if c := hexver.Compare(va, vb); c != 0 {
		return c
	}
	return compareText(a, b)
}

func compareText(a, b string) int {
	switch {
	case a < b:
		return -1
	case a > b:
		return 1
	}
	return 0
}

// SortKey is the stored key of a version: Elixir's order (hexver.Precedence); a string that is no version sorts by its text before
// every version.
func (viewAdapter) SortKey(v string) []byte {
	pv, err := hexver.Parse(v)
	if err != nil {
		return versionkey.Of(nil, false, v)
	}
	return versionkey.Of(hexver.Precedence(pv), true, v)
}

// Prerelease reports a version with a pre-release (R-HEX-003).
func (viewAdapter) Prerelease(v string) bool {
	pv, err := hexver.Parse(v)
	return err == nil && pv.IsPreRelease()
}

// Stored lists the versions a local repository serves of a package: those with a live tarball, the newest publish first.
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

// Withheld names none: a release the format does not serve has no live tarball.
func (viewAdapter) Withheld(context.Context, formats.DataPorts, []string) ([]formats.VersionID, error) {
	return nil, nil
}

// Find has nothing to search beyond the name until the view data of package HEX-11.
func (viewAdapter) Find(context.Context, formats.DataPorts, formats.ViewFind, int) ([]formats.VersionID, error) {
	return nil, nil
}

// Describe adds a version's retirement to the generic rows, as the platform's yank (R-API-085, R-HEX-014); the rest is the view data of
// package HEX-11.
func (viewAdapter) Describe(ctx context.Context, ports formats.DataPorts, vs []formats.ViewVersion, _ formats.ViewFields, _ func(string) bool) (map[formats.VersionID]formats.ViewData, error) {
	out := make(map[formats.VersionID]formats.ViewData, len(vs))
	keys := make([]rows.VersionKey, 0, len(vs))
	for _, v := range vs {
		out[v.ID] = formats.ViewData{}
		if v.Repo.Class != formats.Virtual {
			keys = append(keys, rows.VersionKey{ID: int64(v.ID), RepoID: v.Repo.ID, Name: v.Package, Version: v.Version})
		}
	}
	if len(keys) == 0 {
		return out, nil
	}
	st, err := hostPort(ports)
	if err != nil {
		return nil, err
	}
	retired, err := st.Retirements(ctx, keys)
	if err != nil {
		return nil, err
	}
	for id, r := range retired {
		out[formats.VersionID(id)] = formats.ViewData{Yanked: &formats.Yank{Reason: yankText(r)}}
	}
	return out, nil
}
