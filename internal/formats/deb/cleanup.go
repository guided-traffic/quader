package deb

import (
	"context"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/deb/version"
)

// Debian has no version line (storage.md R-STOR-038, ADR-331, the owner's answer "a" to O3 of W-82): the upstream part of a version is
// free text (`2.10-3`, `1:9.18.19-1~deb12u1`, `2024a-0+deb12u1`, a date `20230311`), so its leading numbers are no reliable major and
// minor; the format implements no formats.VersionLiner and a rule refuses the two conditions over the line with formats.NoVersionLine.
var _ formats.CleanupProtector = (*Format)(nil)

// CleanupProtected keeps the newest version of the package that each suite lists for each component and architecture (R-DEB-009): APT
// installs the newest version an index lists, and removing it would leave a suite without the package for that architecture or fall
// back to an older one. A file of the architecture `all` is a group of its own, so the newest `all` file stays beside the newest file
// of an architecture. A remote repository builds no index (R-DEB-022), so it protects nothing there.
func (*Format) CleanupProtected(ctx context.Context, ports formats.DataPorts, repo formats.RepoRef, pkg string) (map[string][]formats.Protection, error) {
	if repo.Class != formats.Local {
		return nil, nil
	}
	st, err := viewStoreOf(ports)
	if err != nil {
		return nil, err
	}
	listed, err := st.Listed(ctx, repo.ID, pkg)
	if err != nil {
		return nil, err
	}
	newest := map[string]string{} // "<suite>/<component>/<architecture>" -> the newest version listed there
	var order []string
	for _, l := range listed {
		where := l.Suite + "/" + l.Component + "/" + l.Architecture
		cur, seen := newest[where]
		if !seen {
			order = append(order, where)
		}
		if !seen || version.Compare(l.Version, cur) > 0 {
			newest[where] = l.Version
		}
	}
	out := map[string][]formats.Protection{}
	for _, where := range order {
		v := newest[where]
		out[v] = append(out[v], formats.Protection{Kind: formats.ProtectedSuiteNewest, Detail: where})
	}
	return out, nil
}
