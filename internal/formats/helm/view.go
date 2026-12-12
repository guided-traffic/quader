package helm

import (
	"context"
	"strings"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/helm/version"
)

// View is the format's part of the package screens (R-HELM-004): a version row is keyed by its canonical form and ordered by SemVer
// precedence as Helm's library orders it. What the screens show of a version beyond the generic rows is R-HELM-021's, not built yet.
func (f *Format) View() formats.ViewAdapter { return viewAdapter{} }

type viewAdapter struct{}

var _ formats.ViewAdapter = viewAdapter{}

// Compare orders versions by SemVer precedence (R-HELM-004); a string that is no version sorts first, and two builds of one version
// (equal precedence) by their strings, as their sort keys do.
func (viewAdapter) Compare(a, b string) int {
	va, ea := version.Parse(a)
	vb, eb := version.Parse(b)
	switch {
	case ea != nil && eb != nil:
		return strings.Compare(a, b)
	case ea != nil:
		return -1
	case eb != nil:
		return 1
	}
	if c := version.Compare(va, vb); c != 0 {
		return c
	}
	return strings.Compare(a, b)
}

// SortKey is the stored key of a version, built from the canonical form the row is keyed by, so that key and row cannot disagree.
func (viewAdapter) SortKey(v string) []byte { return version.SortKey(v) }

// Prerelease is true for a version with a pre-release part, which Helm passes over unless asked for it (R-HELM-004).
func (viewAdapter) Prerelease(v string) bool {
	pv, err := version.Parse(v)
	return err == nil && pv.Prerelease()
}

// Stored lists the versions a local repository serves of a chart, the newest upload first.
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

// Withheld names none: a deleted archive takes its version with it.
func (viewAdapter) Withheld(context.Context, formats.DataPorts, []string) ([]formats.VersionID, error) {
	return nil, nil
}

// Find has nothing to search beyond the name until the facts of a version are read for the screens (R-HELM-021).
func (viewAdapter) Find(context.Context, formats.DataPorts, formats.ViewFind, int) ([]formats.VersionID, error) {
	return nil, nil
}

// Describe has nothing beyond the generic rows until R-HELM-021 is built.
func (viewAdapter) Describe(context.Context, formats.DataPorts, []formats.ViewVersion, formats.ViewFields, func(string) bool) (map[formats.VersionID]formats.ViewData, error) {
	return map[formats.VersionID]formats.ViewData{}, nil
}
