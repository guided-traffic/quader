package maven

import (
	"context"
	"net/url"
	"path"
	"slices"
	"strings"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/maven/metadata"
	"github.com/guided-traffic/quader/internal/formats/maven2/layout"
	"github.com/guided-traffic/quader/internal/formats/maven2/version"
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
func (remoteAdapter) CatalogueCaps(_ context.Context, u discover.Upstream) (discover.CatalogueCaps, error) {
	caps := discover.CatalogueCaps{
		Search: discover.SearchNone, SearchHint: discover.SearchHintNoSearch, LevelsReason: noLevels, Sizes: "unknown",
		Guide: discover.NameGuideMaven,
	}
	switch presetOf(u.Base()) {
	case presetCentral:
		caps.Sites = []discover.SiteSearch{{Kind: discover.SitePackages, URL: "https://central.sonatype.com/search", Query: "q"}}
	case presetGoogle:
		// Google's index lists its groups and searches as one types, without a query in its address.
		caps.Sites = []discover.SiteSearch{{Kind: discover.SitePackages, URL: "https://maven.google.com/web/index.html"}}
	case presetGradlePlugins:
		caps.Guide = discover.NameGuideGradlePlugin
		caps.Sites = []discover.SiteSearch{{Kind: discover.SitePackages, URL: "https://plugins.gradle.org/search", Query: "term"}}
	}
	return caps, nil
}

// The presets the catalogue tells apart (R-CUR-029).
const (
	presetCentral       = "maven-central"
	presetGoogle        = "google"
	presetGradlePlugins = "gradle-plugins"
)

// presetOf is the ID of the preset whose URL the upstream's is; "" for a repository without a preset.
func presetOf(base *url.URL) string {
	for _, p := range upstreamPresets() {
		if discover.SameUpstream(base, p.URL) {
			return p.ID
		}
	}
	return ""
}

// pluginMarkerSuffix ends the artifactId of a Gradle plugin's marker, whose groupId is the plugin's ID: the artifact a build resolves a
// plugin ID through.
const pluginMarkerSuffix = ".gradle.plugin"

// lookupArtifact reads a name of the lookup in the shapes the upstream's site shows (R-CUR-029, Q-CUR-277): groupId:artifactId;
// groupId:artifactId:version, the Gradle notation Maven Central and the Gradle Plugin Portal show, with its version; and on the Gradle
// Plugin Portal a plugin's ID, read as its marker <id>:<id>.gradle.plugin. Any other shape answers 400 validation_failed on /name; an
// artifactId alone names no artifact, since its groupId is part of its address.
func lookupArtifact(base *url.URL, name string) (artifact, version string, err error) {
	name = strings.TrimSpace(name)
	parts := strings.Split(name, ":")
	gradle := presetOf(base) == presetGradlePlugins
	switch {
	case len(parts) == 3:
		name, version = parts[0]+":"+parts[1], parts[2]
	case len(parts) == 1 && gradle && name != "":
		name = name + ":" + name + pluginMarkerSuffix
	}
	if _, ok := documentPath(name); ok {
		return name, version, nil
	}
	if gradle {
		return "", "", formats.NameShapeError("A lookup of the Gradle Plugin Portal takes a plugin ID, for example com.gradleup.shadow, " +
			"the line of a plugins block that names it, or a groupId:artifactId, for example " +
			"com.gradleup.shadow:com.gradleup.shadow.gradle.plugin.")
	}
	return "", "", formats.NameShapeError("A Maven lookup takes a groupId:artifactId, for example org.apache.commons:commons-lang3, " +
		"with or without its version; a dependency of a build file and the artifact's page are read as the artifact they name. An " +
		"artifactId alone names no artifact: its groupId is part of its address.")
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
	name, _, err := lookupArtifact(u.Base(), name)
	if err != nil {
		return discover.PackageInfo{}, err
	}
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
