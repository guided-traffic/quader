package hex

import (
	"context"
	"slices"
	"strings"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/hex/hexver"
	"github.com/guided-traffic/quader/internal/formats/hex/registry"
	"github.com/guided-traffic/quader/internal/mirror/discover"
)

// The upstream catalogue of a remote (remote-curation.md R-CUR-007): the lookup of a package by its exact name over the upstream's
// Package, verified as a fill verifies it, which every format with the class remote declares. The search and the mirror over the
// upstream's names are package HEX-9's (R-HEX-018).

// The declaration's reasons for no search and no levels.
const (
	noSearch = "the search over the upstream's names comes with the catalogue of package HEX-9 (formats/hex.md R-HEX-018)"
	noLevels = "a package's name has no levels"
)

var (
	_ formats.Catalogue     = remoteAdapter{}
	_ formats.VersionProber = remoteAdapter{}
)

// CatalogueCaps implements [discover.Catalogue]: no search yet, no levels, no size: a Package lists none.
func (remoteAdapter) CatalogueCaps(context.Context, discover.Upstream) (discover.CatalogueCaps, error) {
	return discover.CatalogueCaps{
		Search: discover.SearchNone, SearchHint: discover.SearchHintNoSearch, Guide: discover.NameGuideHex, LevelsReason: noLevels,
		Sizes: "unknown",
	}, nil
}

// Search implements [discover.Catalogue]: not offered yet.
func (remoteAdapter) Search(context.Context, discover.Upstream, discover.SearchQuery) (discover.SearchPage, error) {
	return discover.SearchPage{}, discover.ErrNotOffered
}

// Children implements [discover.Catalogue]: a name has no levels.
func (remoteAdapter) Children(context.Context, discover.Upstream, discover.LevelRequest) (discover.LevelPage, error) {
	return discover.LevelPage{}, discover.ErrNotOffered
}

// Package implements [discover.Catalogue]: the releases the upstream's Package lists, the newest first; a package the upstream does not
// have is not found.
func (remoteAdapter) Package(ctx context.Context, u discover.Upstream, name string, rq discover.VersionsRequest) (discover.PackageInfo, error) {
	name = strings.TrimSpace(name)
	if !validName(name) {
		return discover.PackageInfo{}, formats.NameShapeError("A Hex package's name is letters, digits and underscores, as jason or phoenix_html.")
	}
	pkg, err := cataloguePackage(ctx, u, name)
	if err != nil || pkg == nil {
		return discover.PackageInfo{}, err
	}
	type listed struct {
		v     hexver.Version
		facts discover.VersionFacts
	}
	var ls []listed
	for i := range pkg.Releases {
		r := &pkg.Releases[i]
		v, err := hexver.Parse(r.Version)
		if err != nil {
			continue
		}
		l := listed{v: v, facts: discover.VersionFacts{Version: r.Version}}
		if t := publishedAt(r.PublishedAt); t.Unix() > 0 {
			l.facts.Published = t
		}
		if v.IsPreRelease() {
			l.facts.Flags = append(l.facts.Flags, "prerelease")
		}
		ls = append(ls, l)
	}
	if len(ls) == 0 {
		return discover.PackageInfo{}, nil
	}
	slices.SortStableFunc(ls, func(a, b listed) int { return hexver.Compare(b.v, a.v) })
	facts := make([]discover.VersionFacts, len(ls))
	for i, l := range ls {
		facts[i] = l.facts
	}
	info := discover.PackageInfo{Found: true, Name: name}
	info.Versions, info.Total, info.Cursor, info.Done = discover.PageVersions(facts, rq)
	return info, nil
}

// VersionProbe implements [formats.VersionProber] (remote-curation.md R-CUR-011): the tarball of a release the upstream lists.
func (remoteAdapter) VersionProbe(ctx context.Context, u discover.Upstream, name, v string) (formats.Probe, bool, error) {
	if !validName(name) {
		return formats.Probe{}, false, nil
	}
	pkg, err := cataloguePackage(ctx, u, name)
	if err != nil || pkg == nil {
		return formats.Probe{}, false, err
	}
	if !slices.ContainsFunc(pkg.Releases, func(r registry.Release) bool { return r.Version == v }) {
		return formats.Probe{}, false, nil
	}
	return formats.Probe{Name: name, Version: v, Files: []formats.Path{{Path: TarballPath(name, v)}}}, true, nil
}

// cataloguePackage reads the upstream's Package of a name through the lent upstream and verifies it as a fill does, but for the freshness:
// the catalogue may show a stored copy of any age. nil where the upstream does not have the package.
func cataloguePackage(ctx context.Context, u discover.Upstream, name string) (*registry.Package, error) {
	s := SettingsOf(u.Settings())
	doc, found, err := u.Document(ctx, PackagePath(name), "")
	if err != nil || !found {
		return nil, err
	}
	var lists registry.KeyListFiles
	if s.RootKeys != "" {
		if lists.Intermediate, _, err = u.Document(ctx, pathKeysIntermediate, ""); err != nil {
			return nil, err
		}
		if lists.Signing, _, err = u.Document(ctx, pathKeysSigning, ""); err != nil {
			return nil, err
		}
	}
	_, file := splitFreshness(doc)
	return decodeUpstreamPackage(s, lists, name, nil, file)
}
