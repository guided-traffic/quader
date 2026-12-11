package terraform

import (
	"context"
	"slices"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/terraform/version"
	"github.com/guided-traffic/quader/internal/mirror/discover"
)

// The upstream catalogue of a remote (remote-curation.md R-CUR-007, R-TF-016): a package is looked up by its address and its versions
// read from the upstream's version list, a provider by its origin address; the registry protocols have no search and no levels.

// CatalogueCaps implements [discover.Catalogue].
func (remoteAdapter) CatalogueCaps(context.Context, discover.Upstream) (discover.CatalogueCaps, error) {
	return discover.CatalogueCaps{
		Search: discover.SearchNone, SearchHint: discover.SearchHintNoSearch,
		LevelsReason: "An address names its host, namespace and type at once.",
		Sizes:        "unknown",
	}, nil
}

// Search implements [discover.Catalogue]: the protocol has none.
func (remoteAdapter) Search(context.Context, discover.Upstream, discover.SearchQuery) (discover.SearchPage, error) {
	return discover.SearchPage{}, discover.ErrNotOffered
}

// Children implements [discover.Catalogue]: the protocol has no levels.
func (remoteAdapter) Children(context.Context, discover.Upstream, discover.LevelRequest) (discover.LevelPage, error) {
	return discover.LevelPage{}, discover.ErrNotOffered
}

// upstreamProvider is the provider a name addresses at the upstream u: ok is false for a name of no provider or of another host.
func upstreamProvider(u discover.Upstream, name string) (MirrorProvider, bool) {
	n, ok := names{}.Normalize(name)
	if !ok {
		return MirrorProvider{}, false
	}
	mp, ok := SplitMirrorProvider(n)
	host, hostOK := UpstreamHostname(u.Base())
	return mp, ok && hostOK && mp.Hostname == host
}

// Package implements [discover.Catalogue]: the upstream's version list of the provider, newest first, each version with its platforms.
func (remoteAdapter) Package(ctx context.Context, u discover.Upstream, name string, rq discover.VersionsRequest) (discover.PackageInfo, error) {
	mp, ok := upstreamProvider(u, name)
	if !ok {
		return discover.PackageInfo{}, nil
	}
	doc, found, err := u.Document(ctx, MirrorVersionsPath(mp.Package()), "")
	if err != nil || !found {
		return discover.PackageInfo{}, err
	}
	vs, err := parseUpstreamVersions(doc)
	if err != nil || len(vs) == 0 {
		return discover.PackageInfo{}, err
	}
	slices.SortFunc(vs, func(a, b upstreamVersion) int { return version.Compare(b.Version, a.Version) })
	all := make([]discover.VersionFacts, 0, len(vs))
	for _, v := range vs {
		f := discover.VersionFacts{Version: v.Version}
		for _, p := range v.Platforms {
			f.Platforms = append(f.Platforms, p.OS+"_"+p.Arch)
		}
		slices.Sort(f.Platforms)
		all = append(all, f)
	}
	info := discover.PackageInfo{Found: true, Name: mp.Package()}
	info.Versions, info.Total, info.Cursor, info.Done = discover.PageVersions(all, rq)
	return info, nil
}

// VersionProbe implements [formats.VersionProber] (remote-curation.md R-CUR-011): the zips of every platform the upstream lists for the
// version. A version the upstream does not list is not there.
func (remoteAdapter) VersionProbe(ctx context.Context, u discover.Upstream, name, ver string) (formats.Probe, bool, error) {
	mp, ok := upstreamProvider(u, name)
	if !ok || !version.Valid(ver) {
		return formats.Probe{}, false, nil
	}
	pkg := mp.Package()
	doc, found, err := u.Document(ctx, MirrorVersionsPath(pkg), "")
	if err != nil || !found {
		return formats.Probe{}, false, err
	}
	vs, err := parseUpstreamVersions(doc)
	if err != nil {
		return formats.Probe{}, false, err
	}
	uv, listed := findVersion(vs, ver)
	if !listed || len(uv.Platforms) == 0 {
		return formats.Probe{}, false, nil
	}
	rel := mp.Release(ver)
	p := formats.Probe{Name: pkg, Version: ver}
	for _, pl := range uv.Platforms {
		if len(p.Files) < formats.MaxProbeFiles {
			p.Files = append(p.Files, formats.Path{Path: MirrorFilePath(pkg, ver, rel.ZipName(pl.OS, pl.Arch))})
		}
	}
	return p, true, nil
}
