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

// CleanupProtected keeps every version a dist-tag of a package names (R-NPM-016): a client that installs `next` or `beta` resolves the
// tag to it, and removing it would move the tag. The tags of all the packages are one read. A remote repository's tags are the upstream's
// and hold no version of its cache (R-NPM-024), so it protects nothing there.
func (*Format) CleanupProtected(ctx context.Context, ports formats.DataPorts, repo formats.RepoRef, pkgs []string) (map[string]map[string][]formats.Protection, error) {
	if repo.Class != formats.Local || len(pkgs) == 0 {
		return nil, nil
	}
	st, err := storeOf(ports.FormatData(ID))
	if err != nil {
		return nil, err
	}
	tagsOf, err := st.DistTagsOf(ctx, repo.ID, pkgs)
	if err != nil {
		return nil, err
	}
	out := map[string]map[string][]formats.Protection{}
	for pkg, tags := range tagsOf {
		names := make([]string, 0, len(tags))
		for tag := range tags {
			names = append(names, tag)
		}
		sort.Strings(names)
		prot := map[string][]formats.Protection{}
		for _, tag := range names {
			v := tags[tag]
			prot[v] = append(prot[v], formats.Protection{Kind: formats.ProtectedDistTag, Detail: tag})
		}
		if len(prot) > 0 {
			out[pkg] = prot
		}
	}
	return out, nil
}
