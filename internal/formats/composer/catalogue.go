package composer

import (
	"context"
	"slices"
	"strings"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/composer/names"
	"github.com/guided-traffic/quader/internal/formats/composer/semver"
	"github.com/guided-traffic/quader/internal/mirror/discover"
)

// The upstream catalogue of a remote (remote-curation.md R-CUR-007, formats/composer.md R-COMPOSER-018): a package is looked up by its
// exact name over its two documents, as Composer reads them, so that a first lookup finds what `composer require` would install; the
// guide under the lookup says where Packagist shows a package's name. The search through the upstream's search template is package
// COMPOSER-5's.
//
//	CatalogueCaps         ─▶ no search, no levels, the guide composer
//	Package(name)         ─▶ u.Document(p2/<name>.json), u.Document(p2/<name>~dev.json) ─▶ their versions, newest first
//	VersionProbe(name, v) ─▶ the same ─▶ the version's archive (a probe, R-CUR-011)

// noSearch is the declaration's reason for no search (formats.CatalogueDeclaration).
const noSearch = "the upstream's search template is not read yet (package COMPOSER-5, formats/composer.md R-COMPOSER-018); a package is " +
	"looked up by its name"

// noLevels is the declaration's reason for no levels.
const noLevels = "a package's name has no levels Composer lists"

var (
	_ formats.Catalogue     = remoteAdapter{}
	_ discover.Catalogue    = remoteAdapter{}
	_ formats.VersionProber = remoteAdapter{}
)

// CatalogueCaps implements [discover.Catalogue]: no search and no levels; a document tells no size; the guide of a package's name.
func (remoteAdapter) CatalogueCaps(context.Context, discover.Upstream) (discover.CatalogueCaps, error) {
	return discover.CatalogueCaps{
		Search: discover.SearchNone, SearchHint: discover.SearchHintNoSearch, LevelsReason: noLevels, Sizes: "unknown",
		Guide: discover.NameGuideComposer,
	}, nil
}

// Search implements [discover.Catalogue]: none yet.
func (remoteAdapter) Search(context.Context, discover.Upstream, discover.SearchQuery) (discover.SearchPage, error) {
	return discover.SearchPage{}, discover.ErrNotOffered
}

// Children implements [discover.Catalogue]: a package's name has no levels.
func (remoteAdapter) Children(context.Context, discover.Upstream, discover.LevelRequest) (discover.LevelPage, error) {
	return discover.LevelPage{}, discover.ErrNotOffered
}

// lookupName folds a looked-up name to lower case, the only spelling Composer asks (R-COMPOSER-003); ok is false for no package's name.
func lookupName(name string) (lname string, ok bool) {
	lname = lowerASCII(strings.TrimSpace(name))
	return lname, names.Valid(lname) == nil
}

// catalogueEntries reads the entries of the package with the name lookupName gave through u, both documents, filling each when stale;
// found is false for a package the upstream does not have.
func (a remoteAdapter) catalogueEntries(ctx context.Context, u discover.Upstream, name string) ([]remoteEntry, bool, error) {
	var out []remoteEntry
	found := false
	for _, dev := range []bool{false, true} {
		doc, ok, err := u.Document(ctx, documentPath(name, dev), "")
		if err != nil {
			return nil, false, err
		}
		if !ok {
			continue
		}
		up, err := readDocument(doc, name, dev, a.f.limits())
		if err != nil {
			return nil, false, err
		}
		found = true
		out = append(out, up.entries...)
	}
	return out, found, nil
}

// Package implements [discover.Catalogue]: the versions both documents list, newest first by Composer's order (R-COMPOSER-004), each
// once by its normalized version. A document tells the time a version was published and no size.
func (a remoteAdapter) Package(ctx context.Context, u discover.Upstream, name string, rq discover.VersionsRequest) (discover.PackageInfo, error) {
	lname, ok := lookupName(name)
	if !ok {
		return discover.PackageInfo{}, formats.NameShapeError("A Composer lookup takes a package's name, for example monolog/monolog.")
	}
	entries, found, err := a.catalogueEntries(ctx, u, lname)
	if err != nil || !found {
		return discover.PackageInfo{}, err
	}
	seen := map[string]bool{}
	var facts []discover.VersionFacts
	for _, e := range entries {
		if seen[e.normalized] {
			continue
		}
		seen[e.normalized] = true
		facts = append(facts, discover.VersionFacts{Version: e.normalized, Published: publishedOf(e)})
	}
	slices.SortStableFunc(facts, func(x, y discover.VersionFacts) int { return semver.Compare(y.Version, x.Version) })
	info := discover.PackageInfo{Found: true, Name: lname}
	info.Versions, info.Total, info.Cursor, info.Done = discover.PageVersions(facts, rq)
	return info, nil
}

// VersionProbe implements [formats.VersionProber] (remote-curation.md R-CUR-011): a version one of the documents lists, by its archive.
// A version neither lists is not there, and neither is one of a name that names no package.
func (a remoteAdapter) VersionProbe(ctx context.Context, u discover.Upstream, name, v string) (formats.Probe, bool, error) {
	lname, ok := lookupName(name)
	if !ok {
		return formats.Probe{}, false, nil
	}
	entries, found, err := a.catalogueEntries(ctx, u, lname)
	if err != nil || !found {
		return formats.Probe{}, false, err
	}
	want, ok := versionCanon{}.Canonical(v)
	if !ok {
		return formats.Probe{}, false, nil
	}
	for _, e := range entries {
		if e.normalized == want {
			return formats.Probe{
				Name: lname, Version: e.normalized, Files: []formats.Path{{Path: distPath(lname, e.dev, e.token, e.typ)}},
			}, true, nil
		}
	}
	return formats.Probe{}, false, nil
}
