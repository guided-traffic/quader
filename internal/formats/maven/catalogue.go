package maven

import (
	"context"
	"path"
	"slices"
	"strings"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/maven/layout"
	"github.com/guided-traffic/quader/internal/formats/maven/metadata"
	"github.com/guided-traffic/quader/internal/formats/maven/version"
	"github.com/guided-traffic/quader/internal/mirror/discover"
)

// The upstream catalogue of a remote (remote-curation.md R-CUR-007, formats/maven.md R-MVN-015): an artifact is looked up by its
// groupId:artifactId, over its document; nothing else is read from the upstream.
//
//	Package(g:a)         ─▶ u.Document(<g>/<a>/maven-metadata.xml) ─▶ its versions, newest first by R-MVN-004's order
//	VersionProbe(g:a, v) ─▶ the same ─▶ the version's POM; a snapshot version's newest build's, by its own document (a probe, R-CUR-011)

// The declaration's reasons (formats.CatalogueDeclaration).
const (
	noSearch = "the Maven 2 layout offers no search; an artifact is looked up by its groupId:artifactId"
	noLevels = "the Maven 2 layout lists no folders, so a group's artifacts cannot be listed"
)

var (
	_ formats.Catalogue  = remoteAdapter{}
	_ discover.Catalogue = remoteAdapter{}
)

// CatalogueCaps implements [discover.Catalogue].
func (remoteAdapter) CatalogueCaps(context.Context, discover.Upstream) (discover.CatalogueCaps, error) {
	return discover.CatalogueCaps{Search: discover.SearchNone, SearchHint: discover.SearchHintNoSearch, LevelsReason: noLevels, Sizes: "unknown"}, nil
}

// Search implements [discover.Catalogue]: the layout offers none.
func (remoteAdapter) Search(context.Context, discover.Upstream, discover.SearchQuery) (discover.SearchPage, error) {
	return discover.SearchPage{}, discover.ErrNotOffered
}

// Children implements [discover.Catalogue]: the layout lists no folders.
func (remoteAdapter) Children(context.Context, discover.Upstream, discover.LevelRequest) (discover.LevelPage, error) {
	return discover.LevelPage{}, discover.ErrNotOffered
}

// upstreamDocument reads an upstream's document through u, filling it when stale; found is false for a document the upstream does not
// have.
func (a remoteAdapter) upstreamDocument(ctx context.Context, u discover.Upstream, p string) (*metadata.Upstream, bool, error) {
	doc, found, err := u.Document(ctx, p, "")
	if err != nil || !found {
		return nil, false, err
	}
	up, err := metadata.Read(doc, a.f.documentLimits())
	if err != nil {
		return nil, false, nil //nolint:nilerr // PrepareFill refuses such a document; one read here names nothing
	}
	return up, true, nil
}

// catalogueVersions reads an artifact's document through u and returns the versions it lists; found is false for a name that is no
// groupId:artifactId and for an artifact the upstream does not have.
func (a remoteAdapter) catalogueVersions(ctx context.Context, u discover.Upstream, name string) ([]string, bool, error) {
	p, ok := documentPath(strings.TrimSpace(name))
	if !ok {
		return nil, false, nil
	}
	up, found, err := a.upstreamDocument(ctx, u, p)
	if err != nil || !found {
		return nil, false, err
	}
	return up.Versions, true, nil
}

// Package implements [discover.Catalogue]: the versions the artifact's document lists, newest first by R-MVN-004's order. The document
// tells no time per version and no description.
func (a remoteAdapter) Package(ctx context.Context, u discover.Upstream, name string, rq discover.VersionsRequest) (discover.PackageInfo, error) {
	vs, found, err := a.catalogueVersions(ctx, u, name)
	if err != nil || !found {
		return discover.PackageInfo{}, err
	}
	vs = slices.Clone(vs)
	slices.SortFunc(vs, func(x, y string) int { return version.Compare(y, x) })
	facts := make([]discover.VersionFacts, len(vs))
	for i, v := range vs {
		facts[i] = discover.VersionFacts{Version: v}
	}
	info := discover.PackageInfo{Found: true, Name: strings.TrimSpace(name)}
	info.Versions, info.Total, info.Cursor, info.Done = discover.PageVersions(facts, rq)
	return info, nil
}

// VersionProbe implements [formats.VersionProber] (remote-curation.md R-CUR-011): a version the artifact's document lists, by its POM,
// the file that is the version (Q-MVN-24); a snapshot version by its newest build's POM, which the snapshot version's document names. A
// version the document does not list is not there. ProbeContent adds the files the POM names (Q-MVN-34).
func (a remoteAdapter) VersionProbe(ctx context.Context, u discover.Upstream, name, v string) (formats.Probe, bool, error) {
	name, v = strings.TrimSpace(name), strings.TrimSpace(v)
	vs, found, err := a.catalogueVersions(ctx, u, name)
	if err != nil || !found || !slices.Contains(vs, v) {
		return formats.Probe{}, false, err
	}
	p, ok, err := a.pomPath(ctx, u, name, v)
	if err != nil || !ok {
		return formats.Probe{}, false, err
	}
	return formats.Probe{Name: name, Version: v, Files: []formats.Path{{Path: p}}}, true, nil
}

// pomPath is the path of a listed version's POM: the version's, or a snapshot version's newest build's, which the snapshot version's
// document names; ok is false for a snapshot version whose document names no POM.
func (a remoteAdapter) pomPath(ctx context.Context, u discover.Upstream, name, v string) (string, bool, error) {
	g, art, _ := strings.Cut(name, ":")
	f := layout.File{Coordinates: layout.Coordinates{GroupID: g, ArtifactID: art, Version: v}, Extension: "pom"}
	if version.IsSnapshot(v) {
		up, found, err := a.upstreamDocument(ctx, u, path.Join(f.Folder(), layout.MetadataName))
		if err != nil || !found {
			return "", false, err
		}
		b, ok := up.SnapshotBuild("", "pom")
		if !ok {
			return "", false, nil
		}
		f.Build = b
	}
	return f.Path(), true, nil
}
