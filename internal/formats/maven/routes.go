package maven

import (
	"net/http"
	"net/url"
	"strings"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/maven/archetypes"
	"github.com/guided-traffic/quader/internal/formats/maven2/layout"
	"github.com/guided-traffic/quader/internal/sidecar"
)

// The names of the routes: "maven.<resource>.<operation>" (R-MVN-002).
const (
	routeFileGet     = "maven.file.get"
	routeDocumentGet = "maven.metadata.get"
	routeArchetypes  = "maven.archetypes.get"
	routePut         = "maven.put"
	routeStepPut     = "maven.step.put"

	paramPath    = "path"
	paramPackage = "package"
)

// fileExamples are paths of files of the layout: a release's, a snapshot build's, a classified one, a signature and checksum files, and
// an sbt plugin's file by its legacy name.
func fileExamples() []string {
	return []string{
		"org/acme/lib/1.0/lib-1.0.jar", "org/acme/lib/1.0/lib-1.0.pom", "org/acme/lib/1.0/lib-1.0-sources.jar",
		"org/acme/lib/4.3-SNAPSHOT/lib-4.3-20261213.101500-7.jar", "org/acme/lib/1.0/lib-1.0.jar.sha1", "org/acme/lib/1.0/lib-1.0.pom.asc",
		"org/acme/lib/1.0/lib-1.0.jar.asc.md5", "com/example/tools/http-client/2.1.0/http-client-2.1.0.tar.gz",
		"com/eed3si9n/sbt-assembly_2.12_1.0/2.3.1/sbt-assembly-2.3.1.pom",
	}
}

// documentExamples are paths of the documents: an artifact's, a snapshot version's, a group's, a checksum file of one and a snapshot's
// base-version name.
func documentExamples() []string {
	return []string{
		"org/acme/lib/maven-metadata.xml", "org/acme/lib/4.3-SNAPSHOT/maven-metadata.xml", "org/acme/maven-metadata.xml",
		"org/acme/lib/maven-metadata.xml.sha1", "org/acme/lib/4.3-SNAPSHOT/lib-4.3-SNAPSHOT.jar",
	}
}

// decoded unescapes the segments of an escaped repository path; ok is false for a malformed escape and a segment that decodes to a
// slash, which no path of the layout holds.
func decoded(escaped string) (string, bool) {
	parts := strings.Split(strings.TrimPrefix(escaped, "/"), "/")
	for i, s := range parts {
		d, err := url.PathUnescape(s)
		if err != nil || d == "" || strings.Contains(d, "/") {
			return "", false
		}
		parts[i] = d
	}
	return strings.Join(parts, "/"), true
}

// matchFile matches a file of the layout, its signature and their checksum files (R-MVN-002): what a GET of a local repository serves,
// and an sbt plugin's legacy names, which a remote and a virtual repository serve and a local answers 404 (R-MVN-029).
func matchFile(escaped string) (formats.Params, bool) {
	p, ok := decoded(escaped)
	if !ok {
		return nil, false
	}
	lp, err := layout.Parse(p)
	if err != nil || !versionFile(lp) {
		return nil, false
	}
	return formats.Params{paramPath: p, paramPackage: lp.File.Package()}, true
}

// matchDocument matches a maven-metadata.xml at any level, a snapshot's base-version name and their checksum files (R-MVN-002): what a
// GET computes from the rows.
func matchDocument(escaped string) (formats.Params, bool) {
	p, ok := decoded(escaped)
	if !ok {
		return nil, false
	}
	lp, err := layout.Parse(p)
	if err != nil || versionFile(lp) {
		return nil, false
	}
	ps := formats.Params{paramPath: p}
	if pkg := packageOf(p); pkg != "" {
		ps[paramPackage] = pkg
	}
	return ps, true
}

// matchArchetypes matches the root's archetype-catalog.xml and its checksum files (R-MVN-4900).
func matchArchetypes(escaped string) (formats.Params, bool) {
	p, ok := decoded(escaped)
	if ok {
		_, ok = archetypesPath(p)
	}
	return formats.Params{paramPath: p}, ok
}

// matchPut matches every clean path a deploy sends but the steps of [matchStep]: a path outside the layout is answered by the deploy
// itself, with 400 invalid_path (Q-MVN-3, Q-MVN-5720).
func matchPut(escaped string) (formats.Params, bool) { return matchDeploy(escaped, false) }

// matchStep matches what a deploy sends beside its files (usage-and-limits.md R-LIM-005): a checksum file, which is declared on its file
// (R-MVN-012), and a maven-metadata.xml with its checksum files, which is discarded (Q-MVN-9). Neither publishes anything.
func matchStep(escaped string) (formats.Params, bool) { return matchDeploy(escaped, true) }

// matchDeploy matches a clean path on the one of the two PUT routes it belongs to.
func matchDeploy(escaped string, step bool) (formats.Params, bool) {
	p, ok := decoded(escaped)
	if !ok || isStep(p) != step {
		return nil, false
	}
	ps := formats.Params{paramPath: p}
	if pkg := packageOf(p); pkg != "" {
		ps[paramPackage] = pkg
	}
	return ps, true
}

// isStep reports whether a path of the layout names a checksum file or a maven-metadata.xml.
func isStep(p string) bool {
	lp, err := layout.Parse(p)
	return err == nil && (lp.Kind == layout.KindDocument || lp.Checksum != "")
}

// packageOf is the package a path of the layout acts on, "" for none.
func packageOf(p string) string {
	lp, err := layout.Parse(p)
	if err != nil {
		return ""
	}
	if lp.Kind == layout.KindDocument {
		return documentPackage(lp.Document)
	}
	return lp.File.Package()
}

// documentPackage is the package of a document's folder: the snapshot version's artifact, else the artifact's; a group's document has
// none.
func documentPackage(d layout.Document) string {
	switch {
	case d.Snapshot.ArtifactID != "":
		return d.Snapshot.GroupID + ":" + d.Snapshot.ArtifactID
	case d.Artifact.ArtifactID != "":
		return d.Artifact.GroupID + ":" + d.Artifact.ArtifactID
	}
	return ""
}

func (f *Format) buildRoutes() []formats.Route {
	files, steps := []string{archetypes.Name}, []string{"org/acme/lib/4.3-SNAPSHOT/maven-metadata.xml.sha1"}
	for _, p := range append(documentExamples(), fileExamples()...) {
		if isStep(p) {
			steps = append(steps, p)
		} else {
			files = append(files, p)
		}
	}
	return []formats.Route{
		{
			Name: routeFileGet, Method: http.MethodGet, Template: "/{path...}", Examples: fileExamples(), Action: formats.ActionRead,
			Kind: formats.Download, Match: matchFile, PackageParam: paramPackage, Handler: f.handleFile,
		},
		{
			Name: routeDocumentGet, Method: http.MethodGet, Template: "/{path...}", Examples: documentExamples(), Action: formats.ActionRead,
			Kind: formats.Metadata, Match: matchDocument, PackageParam: paramPackage, Handler: f.handleDocument,
		},
		{
			Name: routeArchetypes, Method: http.MethodGet, Template: "/{path...}", Examples: []string{archetypes.Name, archetypes.Name + ".sha1"},
			Action: formats.ActionRead, Kind: formats.Metadata, Match: matchArchetypes, Handler: f.handleArchetypes,
		},
		{
			Name: routePut, Method: http.MethodPut, Template: "/{path...}", Examples: files, Action: formats.ActionDeploy,
			Kind: formats.Upload, Classes: []formats.Class{formats.Local}, Match: matchPut, PackageParam: paramPackage, Handler: f.handlePut,
		},
		{
			Name: routeStepPut, Method: http.MethodPut, Template: "/{path...}", Examples: steps, Action: formats.ActionDeploy,
			Kind: formats.Upload, Classes: []formats.Class{formats.Local}, Match: matchStep, PackageParam: paramPackage, Handler: f.handlePut,
			UploadStep: true,
		},
	}
}

// Classify says how a path behaves (R-MVN-003): a file of a version, its signature and their checksum files are content of the
// version, which never changes (R-MVN-006, R-MVN-012), by an sbt plugin's legacy name too (R-MVN-029); a snapshot's base-version name
// and a maven-metadata.xml are documents of their package, a snapshot version's document of its version too (R-MVN-008, R-MVN-010).
// A folder names no package: `org/acme/lib` is the group org.acme.lib and the artifact org.acme:lib alike, and only the rows say which
// holds anything. The root's archetype-catalog.xml and its checksum files are a document of many names, cut to those the caller may read
// (R-MVN-4900). Any other path names nothing.
func (f *Format) Classify(p formats.Path) formats.PathInfo {
	if p.Folder {
		return formats.PathInfo{Kind: formats.PathMetadata}
	}
	if _, ok := archetypesPath(p.Path); ok {
		return formats.PathInfo{Kind: formats.PathMetadata, NameFiltered: true}
	}
	lp, err := layout.Parse(p.Path)
	if err != nil {
		if _, _, ok := sidecar.Split(p.Path); ok {
			// The checksum file of a path outside the layout is content, as every file's is (R-STOR-010): no file is stored there,
			// so it names nothing either way.
			return formats.PathInfo{Kind: formats.Content}
		}
		return formats.PathInfo{Kind: formats.PathMetadata}
	}
	switch lp.Kind {
	case layout.KindFile, layout.KindLegacyPluginName:
		return formats.PathInfo{Kind: formats.Content, Package: lp.File.Package(), Version: lp.File.Version}
	case layout.KindSnapshotName:
		return formats.PathInfo{Kind: formats.PathMetadata, Package: lp.File.Package(), Version: lp.File.Version}
	}
	d := lp.Document
	info := formats.PathInfo{Kind: formats.PathMetadata, Package: documentPackage(d)}
	if d.Snapshot.ArtifactID != "" {
		info.Version = d.Snapshot.Version
	}
	return info
}

// PackageDocumentPath is the artifact's maven-metadata.xml `<g>/<a>/maven-metadata.xml`, the document that stands for the package
// upstream (R-MVN-001, R-MVN-010).
func (f *Format) PackageDocumentPath(name string) (formats.Path, bool) {
	p, ok := documentPath(name)
	if !ok {
		return formats.Path{}, false
	}
	return formats.Path{Path: p}, true
}

// versionFile reports whether a path names a version's file, its signature or their checksum files: a file of the layout, or an sbt
// plugin's file by its legacy name, which only a remote fetches and stores (R-MVN-029).
func versionFile(lp layout.Path) bool {
	return lp.Kind == layout.KindFile || lp.Kind == layout.KindLegacyPluginName
}

// isPOM reports whether a path is a version's POM, not its signature or a checksum file.
func isPOM(lp layout.Path) bool {
	return versionFile(lp) && !lp.Signature && lp.Checksum == "" && lp.File.Classifier == "" && lp.File.Extension == "pom"
}

// isMainJAR reports whether a path is a version's main JAR, the file without a classifier whose plugin descriptor names a goal prefix
// (Q-MVN-12) and whose classes declare the version's Java (Q-MVN-20).
func isMainJAR(lp layout.Path) bool {
	return versionFile(lp) && !lp.Signature && lp.Checksum == "" && lp.File.Classifier == "" && lp.File.Extension == "jar"
}
