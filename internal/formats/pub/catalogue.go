package pub

import (
	"context"
	"encoding/json"
	"slices"
	"strings"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/pub/names"
	"github.com/guided-traffic/quader/internal/formats/pub/pubver"
	"github.com/guided-traffic/quader/internal/mirror/discover"
)

// The upstream catalogue of a remote (remote-curation.md R-CUR-007, formats/pub.md R-PUB-017): a package is looked up by its exact name
// over its listing, the one document the repository specification serves of it; the guide under the lookup says where pub.dev shows a
// package's name. The search of the upstream's api/search is R-PUB-017's (Q-PUB-23).
//
//	Package(name)         ─▶ u.Document(api/packages/<name>) ─▶ its versions, newest first
//	VersionProbe(name, v) ─▶ the same ─▶ the version's archive (a probe, R-CUR-011)

// The declaration's reasons (formats.CatalogueDeclaration).
const (
	noSearch = "a package is looked up by its exact name over its listing; the upstream's search is not read"
	noLevels = "a package name has no levels"
)

var (
	_ formats.Catalogue  = remoteAdapter{}
	_ discover.Catalogue = remoteAdapter{}
)

// CatalogueCaps implements [discover.Catalogue]: no search, no levels, no size the listing tells; the guide of a package's name.
func (remoteAdapter) CatalogueCaps(context.Context, discover.Upstream) (discover.CatalogueCaps, error) {
	return discover.CatalogueCaps{
		Search: discover.SearchNone, SearchHint: discover.SearchHintNoSearch, LevelsReason: noLevels, Sizes: "unknown",
		Guide: discover.NameGuidePub,
	}, nil
}

// Search implements [discover.Catalogue]: the lookup is the catalogue's only call.
func (remoteAdapter) Search(context.Context, discover.Upstream, discover.SearchQuery) (discover.SearchPage, error) {
	return discover.SearchPage{}, discover.ErrNotOffered
}

// Children implements [discover.Catalogue]: a package name has no levels.
func (remoteAdapter) Children(context.Context, discover.Upstream, discover.LevelRequest) (discover.LevelPage, error) {
	return discover.LevelPage{}, discover.ErrNotOffered
}

// catalogueListing reads a package's listing through u, filling it when stale; found is false for a name that is no package name and for
// a package the upstream does not have.
func catalogueListing(ctx context.Context, u discover.Upstream, name string) (*upstreamListing, bool, error) {
	name = strings.TrimSpace(name)
	if names.Valid(name) != nil {
		return nil, false, nil //nolint:nilerr // a text that is no package name names no package; the lookup refused its shape before
	}
	doc, found, err := u.Document(ctx, listingPath(name), "")
	if err != nil || !found {
		return nil, false, err
	}
	up, err := readUpstreamListing(doc, name)
	if err != nil {
		return nil, false, err
	}
	return up, len(up.entries) > 0, nil
}

// Package implements [discover.Catalogue]: the versions the package's listing names, newest first by pub's order, each with its
// publish's time and the flags yanked (retracted) and prerelease; the description is the newest version's pubspec's.
func (remoteAdapter) Package(ctx context.Context, u discover.Upstream, name string, rq discover.VersionsRequest) (discover.PackageInfo, error) {
	if names.Valid(strings.TrimSpace(name)) != nil {
		return discover.PackageInfo{}, formats.NameShapeError("A pub lookup takes a package's name, for example http or flutter_bloc.")
	}
	up, found, err := catalogueListing(ctx, u, name)
	if err != nil || !found {
		return discover.PackageInfo{}, err
	}
	entries := slices.Clone(up.entries)
	slices.SortStableFunc(entries, func(a, b upstreamEntry) int { return pubver.CompareStrings(b.version, a.version) })
	facts := make([]discover.VersionFacts, 0, len(entries))
	for _, e := range entries {
		f := discover.VersionFacts{Version: e.version, Published: e.published}
		if e.retracted {
			f.Flags = append(f.Flags, "yanked")
		}
		if v, err := pubver.Parse(e.version); err == nil && v.IsPreRelease() {
			f.Flags = append(f.Flags, "prerelease")
		}
		facts = append(facts, f)
	}
	info := discover.PackageInfo{Found: true, Name: up.name, Description: description(entries[0].pubspec)}
	info.Versions, info.Total, info.Cursor, info.Done = discover.PageVersions(facts, rq)
	return info, nil
}

// description is a pubspec's description, "" for none.
func description(pubspec json.RawMessage) string {
	var p struct {
		Description string `json:"description"`
	}
	if json.Unmarshal(pubspec, &p) != nil {
		return ""
	}
	return strings.TrimSpace(p.Description)
}

// VersionProbe implements [formats.VersionProber] (remote-curation.md R-CUR-011): a version the package's listing names, by its archive.
// A version the listing does not name is not there.
func (remoteAdapter) VersionProbe(ctx context.Context, u discover.Upstream, name, v string) (formats.Probe, bool, error) {
	up, found, err := catalogueListing(ctx, u, name)
	if err != nil || !found {
		return formats.Probe{}, false, err
	}
	e, ok := up.entry(strings.TrimSpace(v))
	if !ok {
		return formats.Probe{}, false, nil
	}
	return formats.Probe{Name: up.name, Version: e.version, Files: []formats.Path{{Path: archivePath(up.name, e.version)}}}, true, nil
}
