package vsx

import (
	"context"
	"slices"
	"strings"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/vsx/names"
	"github.com/guided-traffic/quader/internal/formats/vsx/version"
	"github.com/guided-traffic/quader/internal/mirror/discover"
)

// The upstream catalogue of a remote (remote-curation.md R-CUR-007): the lookup of an extension by its exact ID over its pages of
// versions, which every format with the class remote declares, with the guide vsx for the IDs. The search through the upstream's
// api/-/search and the mirror are VSX-8's.
//
//	Package(id)         ─▶ u.Document(api/v2/-/query/<ns>/<ext>/<offset>) ─▶ its versions, newest first by SemVer's precedence
//	VersionProbe(id, v) ─▶ the same pages ─▶ the .vsix of every platform of the version

// The declaration's reasons for no search and no levels.
const (
	noSearch = "the search through Open VSX's api/-/search comes with the catalogue of package VSX-8 (formats/vsx.md R-VSX-018)"
	noLevels = "an extension ID has no levels: a namespace is part of the ID"
)

var _ formats.Catalogue = remoteAdapter{}

// CatalogueCaps implements [discover.Catalogue]: no search yet, no levels, a size per version.
func (remoteAdapter) CatalogueCaps(context.Context, discover.Upstream) (discover.CatalogueCaps, error) {
	return discover.CatalogueCaps{
		Search: discover.SearchNone, SearchHint: discover.SearchHintNoSearch, Guide: discover.NameGuideVSX,
		LevelsReason: noLevels, Sizes: "unknown",
	}, nil
}

// Search implements [discover.Catalogue]: not offered yet.
func (remoteAdapter) Search(context.Context, discover.Upstream, discover.SearchQuery) (discover.SearchPage, error) {
	return discover.SearchPage{}, discover.ErrNotOffered
}

// Children implements [discover.Catalogue]: an ID has no levels.
func (remoteAdapter) Children(context.Context, discover.Upstream, discover.LevelRequest) (discover.LevelPage, error) {
	return discover.LevelPage{}, discover.ErrNotOffered
}

// Package implements [discover.Catalogue]: the versions the upstream's pages list for the ID, newest first; an extension the upstream
// does not have is not found.
func (remoteAdapter) Package(ctx context.Context, u discover.Upstream, name string, rq discover.VersionsRequest) (discover.PackageInfo, error) {
	id, err := names.ParseID(strings.TrimSpace(name))
	if err != nil {
		return discover.PackageInfo{}, formats.NameShapeError("An extension's ID is <namespace>.<name>, as redhat.vscode-yaml.")
	}
	e := extension{ns: names.Fold(id.Namespace), name: names.Fold(id.Name)}
	objects, found, err := catalogueObjects(ctx, u, e)
	if err != nil || !found {
		return discover.PackageInfo{}, err
	}
	var versions []string
	pre := map[string]bool{}
	for _, o := range objects {
		if !slices.Contains(versions, o.Version) {
			versions = append(versions, o.Version)
		}
		pre[o.Version] = pre[o.Version] || o.PreRelease
	}
	if len(versions) == 0 {
		return discover.PackageInfo{}, nil
	}
	slices.SortFunc(versions, func(a, b string) int { return version.CompareStrings(b, a) })
	facts := make([]discover.VersionFacts, len(versions))
	for i, v := range versions {
		facts[i].Version = v
		if pre[v] {
			facts[i].Flags = []string{"prerelease"}
		}
	}
	info := discover.PackageInfo{Found: true, Name: e.id()}
	info.Versions, info.Total, info.Cursor, info.Done = discover.PageVersions(facts, rq)
	return info, nil
}

// VersionProbe implements [formats.VersionProber] (remote-curation.md R-CUR-011): the .vsix of every platform the upstream lists for the
// version.
func (remoteAdapter) VersionProbe(ctx context.Context, u discover.Upstream, name, v string) (formats.Probe, bool, error) {
	id, err := names.ParseID(strings.TrimSpace(name))
	if err != nil {
		return formats.Probe{}, false, nil //nolint:nilerr // a text that is no ID names no version
	}
	e := extension{ns: names.Fold(id.Namespace), name: names.Fold(id.Name)}
	objects, found, err := catalogueObjects(ctx, u, e)
	if err != nil || !found {
		return formats.Probe{}, false, err
	}
	p := formats.Probe{Name: e.id(), Version: v}
	for _, o := range objects {
		if o.Version == v {
			p.Files = append(p.Files, formats.Path{Path: o.location(e).stored()})
		}
	}
	return p, len(p.Files) > 0, nil
}

// catalogueObjects reads every page of an extension's versions through the upstream's documents; found is false where the upstream has no
// document of the extension.
func catalogueObjects(ctx context.Context, u discover.Upstream, e extension) ([]upstreamObject, bool, error) {
	if _, found, err := u.Document(ctx, e.document(), ""); err != nil || !found {
		return nil, false, err
	}
	var out []upstreamObject
	err := eachPage(e, func(path string) ([]byte, bool, error) { return u.Document(ctx, path, "") }, func(o upstreamObject) bool {
		out = append(out, o)
		return false
	})
	if err != nil {
		return nil, false, err
	}
	return out, true, nil
}
