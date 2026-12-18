package gomod

import (
	"context"
	"slices"
	"strings"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/go/modpath"
	"github.com/guided-traffic/quader/internal/formats/go/version"
	"github.com/guided-traffic/quader/internal/mirror/discover"
)

// The upstream catalogue of a remote (remote-curation.md R-CUR-007, formats/go.md R-GO-013): a module is looked up by its exact path, over
// its list; nothing else is read from the upstream.
//
//	Package(module)         ─▶ u.Document(<emodule>/@v/list) ─▶ its versions, newest first, no pseudo-version
//	VersionProbe(module, v) ─▶ the same ─▶ the version's .mod and .zip (a probe, R-CUR-011)

// The declaration's reasons (formats.CatalogueDeclaration).
const (
	noSearch = "no module proxy offers a search; a module is looked up by its path"
	noLevels = "a module path has no levels the protocol lists"
)

var (
	_ formats.Catalogue  = remoteAdapter{}
	_ discover.Catalogue = remoteAdapter{}
)

// CatalogueCaps implements [discover.Catalogue].
func (remoteAdapter) CatalogueCaps(_ context.Context, u discover.Upstream) (discover.CatalogueCaps, error) {
	caps := discover.CatalogueCaps{
		Search: discover.SearchNone, SearchHint: discover.SearchHintNoSearch, LevelsReason: noLevels, Sizes: "unknown",
		Guide: discover.NameGuideGoModule,
	}
	// The Go module mirror's modules are those pkg.go.dev lists and searches (R-CUR-029).
	if discover.SameUpstream(u.Base(), upstreamPresets()[0].URL) {
		caps.Sites = []discover.SiteSearch{{Kind: discover.SitePackages, URL: "https://pkg.go.dev/search", Query: "q"}}
	}
	return caps, nil
}

// Search implements [discover.Catalogue]: no module proxy offers one.
func (remoteAdapter) Search(context.Context, discover.Upstream, discover.SearchQuery) (discover.SearchPage, error) {
	return discover.SearchPage{}, discover.ErrNotOffered
}

// Children implements [discover.Catalogue]: a module path has no levels.
func (remoteAdapter) Children(context.Context, discover.Upstream, discover.LevelRequest) (discover.LevelPage, error) {
	return discover.LevelPage{}, discover.ErrNotOffered
}

// catalogueList reads a module's list through u, filling it when stale, and returns its canonical versions; found is false for a path
// that is no module path and for a module the upstream does not have.
func catalogueList(ctx context.Context, u discover.Upstream, module string) ([]string, bool, error) {
	module = strings.TrimSpace(module)
	p, ok := listPath(module)
	// A path that is no module path names nothing upstream: not found, not an error.
	if valid := modpath.Check(module) == nil; !valid || !ok {
		return nil, false, nil
	}
	doc, found, err := u.Document(ctx, p, "")
	if err != nil || !found {
		return nil, false, err
	}
	return listed(doc, module), true, nil
}

// Package implements [discover.Catalogue]: the versions the upstream's list names, newest first by R-GO-004's order, without
// pseudo-versions, which no list names (Q-GO-6). The list tells no time and no description.
func (remoteAdapter) Package(ctx context.Context, u discover.Upstream, name string, rq discover.VersionsRequest) (discover.PackageInfo, error) {
	if _, ok := listPath(strings.TrimSpace(name)); !ok || modpath.Check(strings.TrimSpace(name)) != nil {
		// A name of no module path's shape (R-CUR-029): pkg.go.dev shows the module path a lookup takes.
		return discover.PackageInfo{}, formats.NameShapeError("A Go lookup takes a module path, for example github.com/spf13/cobra or golang.org/x/text.")
	}
	module := strings.TrimSpace(name)
	vs, found, err := catalogueList(ctx, u, module)
	// A package's import path names the module that holds it: as go get does, the lookup asks for the paths it lies in, the longest first,
	// at most maxEnclosing of them (Q-CUR-291).
	for i := 0; err == nil && !found && i < maxEnclosing; i++ {
		cut := strings.LastIndex(module, "/")
		if cut < 0 || modpath.Check(module[:cut]) != nil {
			break
		}
		module = module[:cut]
		vs, found, err = catalogueList(ctx, u, module)
	}
	if err != nil || !found {
		return discover.PackageInfo{}, err
	}
	vs = slices.DeleteFunc(vs, version.IsPseudo)
	slices.SortFunc(vs, func(a, b string) int { return version.Compare(b, a) })
	facts := make([]discover.VersionFacts, len(vs))
	for i, v := range vs {
		facts[i] = discover.VersionFacts{Version: v}
	}
	info := discover.PackageInfo{Found: true, Name: module}
	info.Versions, info.Total, info.Cursor, info.Done = discover.PageVersions(facts, rq)
	return info, nil
}

// maxEnclosing bounds the module paths a lookup of a package's import path asks for beyond the path itself: a package lies at most a
// few folders below its module's root in the modules people look up, and each ask is a request of the person's budget.
const maxEnclosing = 3

// VersionProbe implements [formats.VersionProber] (remote-curation.md R-CUR-011): a version the module's list names, by its .mod and
// .zip. A version the list does not name is not there.
func (remoteAdapter) VersionProbe(ctx context.Context, u discover.Upstream, name, v string) (formats.Probe, bool, error) {
	module := strings.TrimSpace(name)
	vs, found, err := catalogueList(ctx, u, module)
	if err != nil || !found {
		return formats.Probe{}, false, err
	}
	v = strings.TrimSpace(v)
	if !slices.Contains(vs, v) {
		return formats.Probe{}, false, nil
	}
	return formats.Probe{Name: module, Version: v, Files: versionFiles(module, v)}, true, nil
}
