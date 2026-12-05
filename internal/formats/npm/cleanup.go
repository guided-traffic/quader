package npm

import (
	"context"
	"sort"
	"strconv"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/npm/semver"
)

var (
	_ formats.VersionLiner     = (*Format)(nil)
	_ formats.CleanupProtector = (*Format)(nil)
)

// VersionLine reads an npm version as SemVer does (storage.md R-STOR-038, ADR-331): one line, the three numbers of the version, a
// pre-release in the numbers of its release. A string that is no SemVer version has no line.
func (*Format) VersionLine(version string) (major, minor, patch, line string, ok bool) {
	v, err := semver.Parse(version)
	if err != nil {
		return "", "", "", "", false
	}
	return strconv.FormatUint(v.Major, 10), strconv.FormatUint(v.Minor, 10), strconv.FormatUint(v.Patch, 10), "", true
}

// CleanupProtected keeps every version a dist-tag of the package names (R-NPM-016): a client that installs `next` or `beta` resolves
// the tag to it, and removing it would move the tag. A remote repository's tags are the upstream's and hold no version of its cache
// (R-NPM-024), so it protects nothing there.
func (*Format) CleanupProtected(ctx context.Context, ports formats.DataPorts, repo formats.RepoRef, pkg string) (map[string][]formats.Protection, error) {
	if repo.Class != formats.Local {
		return nil, nil
	}
	st, err := storeOf(ports.FormatData(ID))
	if err != nil {
		return nil, err
	}
	tags, found, err := st.DistTags(ctx, repo.ID, pkg)
	if err != nil || !found {
		return nil, err
	}
	names := make([]string, 0, len(tags.Tags))
	for tag := range tags.Tags {
		names = append(names, tag)
	}
	sort.Strings(names)
	out := map[string][]formats.Protection{}
	for _, tag := range names {
		v := tags.Tags[tag]
		out[v] = append(out[v], formats.Protection{Kind: formats.ProtectedDistTag, Detail: tag})
	}
	return out, nil
}
