// Package maven is the format of Maven repositories (formats/maven.md R-MVN-001 to R-MVN-026): the Maven 2 layout that Maven, the Maven
// Wrapper and Gradle read with GET and deploy to with one PUT per file, releases and timestamped snapshot builds, and the checksum files
// beside every file.
//
//	mvn deploy ─▶ PUT <repo><g>/<a>/<v>/<file>            ─▶ the file stored once, its version and build rows (R-MVN-006, R-MVN-008)
//	           ─▶ PUT <repo><g>/<a>/<v>/<file>.sha1, .md5  ─▶ checked against Quader's digests, or kept for the file (R-MVN-012)
//	           ─▶ PUT <repo>…/maven-metadata.xml(.sha1)    ─▶ 201, nothing stored: Quader's document is computed (Q-MVN-9)
//	mvn, gradle ─▶ GET <repo><g>/<a>/<v>/<file>[.sha1]      ─▶ the stored file, its checksum from Quader's digests
//
// The leaves version, layout, pom, metadata and jar read a version, a path, a POM and a JAR, and write the documents, as Maven does.
// This package holds the routes, the deploy and the storage hooks over the data port (store.go) that internal/formatdata/maven
// implements. The class local is built; the documents, removal, the remote and the virtual class come with their packages.
package maven

import (
	"context"
	"net/http"
	"reflect"
	"strings"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/catalog"
	"github.com/guided-traffic/quader/internal/formats/maven/layout"
)

// ID is the format name.
const ID formats.ID = "maven"

// Layout is the name of the format's one layout, Maven 2's (R-MVN-001, Q-MVN-1).
const Layout = "maven"

// Format implements formats.Format for Maven repositories.
type Format struct {
	formats.Base
	routes []formats.Route
}

var _ formats.Format = (*Format)(nil)

// New creates the format.
func New() *Format {
	f := &Format{}
	f.routes = f.buildRoutes()
	return f
}

// Descriptor returns the catalog entry of R-MVN-001, with the class local.
func (f *Format) Descriptor() formats.Descriptor {
	return formats.Descriptor{
		Facts: catalog.Facts{
			ID:               ID,
			DisplayName:      "Maven",
			Classes:          []formats.Class{formats.Local},
			Layout:           Layout,
			ProtocolBasePath: "/api/maven/{project}/{key}/",
			// Patterns, claims and rules act on groupId:artifactId (Q-MVN-2).
			PatternSubject: formats.SubjectName,
			PackageNames:   true,
			PinsAndClaims:  true,
			// A local's group keeps remotes away from it: a write passes the ownership check with the artifact as the package.
			OwnershipDefault: catalog.OwnershipEnforce,
			// Maven and Gradle fetch and deploy `.sha1` and `.md5` beside every file (R-MVN-012).
			ChecksumSidecars: true,
			SettingsSchema:   settingsSchema,
			Bastion:          bastionFacts(),
		},
		ContractVersion: formats.ContractVersion,
		Names:           names{},
		PropertyPrefix:  "maven.",
		// Every resolve reads the POM, and a version of packaging pom has nothing else (Q-MVN-24).
		VersionFetch: formats.FetchLeadFile,
		DataPort:     reflect.TypeFor[Store](),
	}
}

// Routes returns the endpoint map of R-MVN-002 that the class local serves so far.
func (f *Format) Routes() []formats.Route { return f.routes }

// Match resolves a method and the escaped repository-relative path to one route. A read of a path the routes do not serve is 404, not
// the 405 the deploy's route over every path would make of it: a client reads files, never asks what it may write.
func (f *Format) Match(method, escapedPath string) (*formats.Route, formats.Params, error) {
	r, p, err := formats.MatchRoutes(f.routes, method, escapedPath)
	if err != nil && (method == http.MethodGet || method == http.MethodHead) && errs.KindOf(err) == errs.MethodNotAllowed {
		return nil, nil, errs.E(errs.NotFound, errs.CodeNotFound, "No route matches the request path.")
	}
	return r, p, err
}

// WriteError renders every error of the format's routes as one line of text (Q-MVN-22), with the Basic challenge on a 401 (R-MVN-018).
func (f *Format) WriteError(w http.ResponseWriter, r *http.Request, err error) { writeText(w, r, err) }

// Signatures declares none yet: the `.asc` beside a file is stored and served as a file of its version, and its declaration and
// detector come with the documents of the class local (R-MVN-022).
func (f *Format) Signatures() formats.SignatureAdapter {
	return formats.NoSignatures(
		"A Maven file's .asc is stored and served as a file of its version; its declaration as the publisher's signature is not built yet (formats/maven.md R-MVN-022).",
		"Quader attests no Maven file yet: the receipt attestation of a stored file is not built (formats/maven.md R-MVN-022).",
	)
}

// Inspect reads the identity of a file that reached the repository by a path of its layout (R-MVN-003): the path names the coordinates,
// and a POM must name the same (R-MVN-007). A refusal is 422 content_refused; the deploy answers the same refusals with 400 and 409.
func (f *Format) Inspect(ctx context.Context, in formats.InspectInput) (*formats.Inspection, error) {
	lp, err := layout.Parse(in.Path.Path)
	if err != nil || lp.Kind != layout.KindFile || lp.Checksum != "" {
		return nil, errs.E(errs.Unprocessable, errs.CodeContentRefused, "The path "+in.Path.Path+" is no file of the Maven 2 layout.")
	}
	if isPOM(lp) {
		rc, err := in.Body.Open()
		if err != nil {
			return nil, err
		}
		defer rc.Close()
		if _, err := checkPOM(ctx, rc, lp.File, in.Limits); err != nil {
			if e, ok := errs.As(err); ok && (e.Kind == errs.Invalid || e.Kind == errs.Conflict) {
				return nil, errs.E(errs.Unprocessable, errs.CodeContentRefused, e.Detail, errs.WithCause(err))
			}
			return nil, err
		}
	}
	return &formats.Inspection{Package: lp.File.Package(), Version: lp.File.Version, Properties: properties(lp.File)}, nil
}

// names is the format's name rule (Q-MVN-2): `groupId:artifactId` as written, case and all, a group of the layout's group segments joined
// by dots and an artifact ID of its artifact segment (R-MVN-003). A string that is no such name is refused unless it holds a pattern
// character, which passes through as it stands.
type names struct{}

func (names) Normalize(name string) (string, bool) {
	if _, ok := documentPath(name); ok || hasPattern(name) {
		return name, true
	}
	return "", false
}

// documentPath is the artifact's maven-metadata.xml of a package name, `<g>/<a>/maven-metadata.xml` (R-MVN-010); ok is false for a
// string that is no groupId:artifactId of the layout.
func documentPath(name string) (string, bool) {
	g, a, ok := strings.Cut(name, ":")
	if !ok || g == "" || a == "" {
		return "", false
	}
	p := strings.ReplaceAll(g, ".", "/") + "/" + a + "/" + layout.MetadataName
	lp, err := layout.Parse(p)
	if err != nil || lp.Kind != layout.KindDocument || lp.Document.Artifact.GroupID != g || lp.Document.Artifact.ArtifactID != a {
		return "", false
	}
	return p, true
}

// hasPattern reports whether s holds one of the pattern characters of R-AUTHZ-005.
func hasPattern(s string) bool { return strings.ContainsAny(s, "*?[]{},!\\") }

// properties are the read-only properties of a stored file (R-MVN-003, R-STOR-020): its coordinates, its classifier and its build.
func properties(f layout.File) map[string]string {
	p := map[string]string{"maven.groupId": f.GroupID, "maven.artifactId": f.ArtifactID, "maven.version": f.Version}
	if f.Classifier != "" {
		p["maven.classifier"] = f.Classifier
	}
	if !f.Build.IsZero() {
		p["maven.build"] = f.Build.String()
	}
	return p
}
