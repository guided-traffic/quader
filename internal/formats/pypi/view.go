package pypi

import (
	"context"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/pypi/pep440"
)

// View is the format's part of the package screens (R-PYPI-004): a version row is keyed by its canonical form and ordered by PEP 440.
// A version's yank is read with the summary (R-PYPI-012); what else the screens show of a version is R-PYPI-021's, not built yet.
func (f *Format) View() formats.ViewAdapter { return viewAdapter{} }

type viewAdapter struct{}

var _ formats.ViewAdapter = viewAdapter{}

// Compare orders versions by PEP 440's precedence (R-PYPI-004).
func (viewAdapter) Compare(a, b string) int { return pep440.CompareStrings(a, b) }

// SortKey is the stored key of a version, built from the canonical form the row is keyed by, so that key and row cannot disagree.
func (viewAdapter) SortKey(version string) []byte { return pep440.SortKey(version) }

// Prerelease is true for a version with a pre-release or a development segment (R-PYPI-004).
func (viewAdapter) Prerelease(version string) bool {
	v, err := pep440.Parse(version)
	return err == nil && v.IsPrerelease()
}

// Stored lists the versions a local repository serves of a project: those with a live file, the newest upload first.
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

// Withheld names none: a deleted file leaves its version with its last file.
func (viewAdapter) Withheld(context.Context, formats.DataPorts, []string) ([]formats.VersionID, error) {
	return nil, nil
}

// Find has nothing to search beyond the name until the facts of a version are read for the screens (R-PYPI-021).
func (viewAdapter) Find(context.Context, formats.DataPorts, formats.ViewFind, int) ([]formats.VersionID, error) {
	return nil, nil
}

// Describe gives a version its yank, whatever fields are asked, so every list and the details mark it (R-PYPI-012, R-API-085); the facts R-PYPI-021 reads of a version are not read yet.
func (viewAdapter) Describe(ctx context.Context, ports formats.DataPorts, vs []formats.ViewVersion, _ formats.ViewFields, _ func(string) bool) (map[formats.VersionID]formats.ViewData, error) {
	out := map[formats.VersionID]formats.ViewData{}
	if len(vs) == 0 {
		return out, nil
	}
	st, err := hostPort(ports)
	if err != nil {
		return nil, err
	}
	ids := make([]int64, len(vs))
	for i, v := range vs {
		ids[i] = int64(v.ID)
	}
	yanks, err := st.Yanks(ctx, ids)
	if err != nil {
		return nil, err
	}
	for _, v := range vs {
		if reason, ok := yanks[int64(v.ID)]; ok {
			out[v.ID] = formats.ViewData{Yanked: &formats.Yank{Reason: reason}}
		}
	}
	return out, nil
}
