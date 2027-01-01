// Package pub is the format of Dart and Flutter package repositories (formats/pub.md R-PUB-001 to R-PUB-027): a repository is one hosted
// URL of pub's repository specification v2, for reads and publishing, the listing of each package rendered from rows, the archives below
// the format's own path, and the three requests of dart pub publish.
//
//	dart pub get     ─▶ GET  <repo>api/packages/<name>                          ─▶ the listing, rendered from the rows (R-PUB-007)
//	                    GET  <repo>packages/<name>/versions/<version>.tar.gz    ─▶ the stored archive (R-PUB-008)
//	older clients    ─▶ GET  <repo>api/packages/<name>/versions/<version>       ─▶ the version's object of the listing (R-PUB-008)
//	dart pub publish ─▶ GET  <repo>api/packages/versions/new                    ─▶ {"url": "<repo>api/packages/versions/upload", "fields": {}}
//	                    POST <repo>api/packages/versions/upload                 ─▶ the archive read, checked and committed; 204 Location
//	                    GET  <repo>api/packages/versions/finalize/<name>/<v>    ─▶ {"success": {"message": …}} (R-PUB-009)
//
// The leaves names, pubver, pubspec and archive hold the rules of a name, a version and a constraint and the reader of an archive and
// its pubspec. This package holds the routes (routes.go), the errors in the forms the client prints (errors.go), the listing's renderer
// (listing.go, version.go), the handlers of a local repository (handlers_local.go, archive_route.go), the publish (publish.go), the commit
// hook (hooks.go), the deploy by path (deploy.go), the retraction (yank.go), the discontinuation (discontinue.go), the removal and the
// restore (delete.go), the copy (copy.go), the signatures (signatures.go), every list's filter (filter.go) and the data port (store.go)
// that internal/formatdata/pub implements. A remote's adapter
// is remote.go, its listing rewrite.go, its handlers held.go, the record of its fills fill.go and its upstream catalogue catalogue.go
// (R-PUB-014 to R-PUB-016). A virtual's merge, its handlers and its deploy target are virtual.go (R-PUB-018, R-PUB-019). The advisories are advisories.go with the scanning's adapter vulnerability.go (R-PUB-020, R-PUB-021); the
// package screens view.go, the dependencies' ranges dependencies.go, the cleanup's lines cleanup.go and the endpoint's exposure exposure.go
// (R-PUB-021, R-PUB-022); the client setup setup.go and its guide guide.go (R-PUB-025).
package pub

import (
	"context"
	"reflect"
	"strings"
	"time"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/catalog"
	"github.com/guided-traffic/quader/internal/formats/pub/archive"
	"github.com/guided-traffic/quader/internal/formats/pub/names"
	"github.com/guided-traffic/quader/internal/formats/pub/pubspec"
	"github.com/guided-traffic/quader/internal/formats/untrusted"
)

// ID is the format name (Q-PUB-1).
const ID formats.ID = "pub"

// Layout is the name of the format's one layout: `packages/<name>/versions/<version>.tar.gz` (R-PUB-007).
const Layout = "pub"

// mediaArchive is the media type of a stored archive (R-PUB-008).
const mediaArchive = "application/octet-stream"

// Format implements formats.Format for pub repositories.
type Format struct {
	formats.Base
	routes []formats.Route
	// now is the clock the time of a package's advisories is taken from (advisoriesOf).
	now func() time.Time
}

var _ formats.Format = (*Format)(nil)

// New creates the format.
func New() *Format {
	f := &Format{now: time.Now}
	f.routes = f.buildRoutes()
	return f
}

// Descriptor returns the catalog entry of R-PUB-001: the facts of the class local here, those of remote and virtual in remoteFacts and
// virtualFacts. The read routes name no class, so they serve every class the descriptor lists.
func (f *Format) Descriptor() formats.Descriptor {
	d := formats.Descriptor{
		Facts: catalog.Facts{
			Bastion:          bastionFacts(),
			ID:               ID,
			DisplayName:      "Dart and Flutter (pub)",
			Classes:          []formats.Class{formats.Local},
			Layout:           Layout,
			ProtocolBasePath: "/api/pub/{project}/{key}/",
			// Patterns, claims and rules act on the package's name as written (R-PUB-003).
			PatternSubject:  formats.SubjectName,
			PackageNames:    true,
			PriorityMembers: true,
			PinsAndClaims:   true,
			// A published version is never replaced, and a listing is merged version by version (R-REPO-048).
			VersionsFixed: true,
			// A local package keeps remotes away from its name: a publish passes the ownership check with the name as the package
			// (R-PUB-018).
			OwnershipDefault: catalog.OwnershipEnforce,
			// The README kept of a version's archive is wiki content (R-PUB-026, R-AUTHZ-034); the listing carries the pubspec alone.
			Wiki: true,
		},
		ContractVersion: formats.ContractVersion,
		Clients:         clients(),
		Names:           pubNames{},
		Fold:            &catalog.NameFold{Key: names.Fold}, // one spelling ignoring case (Q-PUB-5)
		PropertyPrefix:  "pub.",
		MarksUnread:     true,
		// The archive is the version; a resolution reads listings and no archive, which is no fetch (R-PUB-001).
		VersionFetch: formats.FetchLeadFile,
		DataPort:     reflect.TypeFor[Store](),
	}
	remoteFacts(&d)
	virtualFacts(&d)
	return d
}

// Routes returns the endpoint map of R-PUB-002.
func (f *Format) Routes() []formats.Route { return f.routes }

// Match resolves a method and the escaped repository-relative path to one route (R-PUB-002): a path outside the layout is 404, a method
// a route does not take 405 with Allow.
func (f *Format) Match(method, escapedPath string) (*formats.Route, formats.Params, error) {
	return formats.MatchRoutes(f.routes, method, escapedPath)
}

// IngestOptions gives a stored archive its media type.
func (f *Format) IngestOptions(*formats.Request) formats.IngestOptions {
	return formats.IngestOptions{MediaType: mediaArchive}
}

// limits are the bounds of an archive that is published or that a remote fetched (R-PUB-004).
func (f *Format) limits() untrusted.Limits { return archiveLimits(f.Descriptor().Limits) }

func archiveLimits(by untrusted.Limits) untrusted.Limits {
	l := untrusted.DefaultLimits()
	l.Entries = archive.MaxEntries
	return l.Tighten(by)
}

// Inspect reads the identity of an archive that reached the repository by its path (R-PUB-004): the archive must read, its pubspec must
// name a valid name and version (R-PUB-003), and its path must be packages/<name>/versions/<version>.tar.gz of the name and the version's
// recorded form, as at a publish. No route of the format reaches it: the publish reads the archive itself (publish.go). A refusal is 422
// content_refused.
func (f *Format) Inspect(ctx context.Context, in formats.InspectInput) (*formats.Inspection, error) {
	if _, _, ok := parseArchivePath(in.Path.Path); !ok {
		return nil, errs.E(errs.Unprocessable, errs.CodeContentRefused,
			"The path "+in.Path.Path+" is no archive of the layout packages/<name>/versions/<version>.tar.gz.")
	}
	body, err := in.Body.Open()
	if err != nil {
		return nil, err
	}
	defer func() { _ = body.Close() }()
	a, err := archive.Read(ctx, body, in.Limits)
	if err == nil {
		_, err = recorded(&a.Pubspec)
	}
	if err != nil {
		if e, ok := errs.As(err); ok && (e.Kind == errs.Unprocessable || e.Kind == errs.Invalid) {
			return nil, errs.E(errs.Unprocessable, errs.CodeContentRefused, e.Detail, errs.WithCause(err))
		}
		return nil, err
	}
	if want := archivePath(a.Pubspec.Name, a.Pubspec.Version); want != in.Path.Path {
		return nil, errs.E(errs.Unprocessable, errs.CodeContentRefused,
			"The archive of "+a.Pubspec.Name+" "+a.Pubspec.Version+" belongs at "+want+".")
	}
	return &formats.Inspection{Package: a.Pubspec.Name, Version: a.Pubspec.Version, Properties: properties(a.Pubspec)}, nil
}

// properties are an archive's properties (R-PUB-001) as its pubspec names them: the name, the version in its recorded form, the Dart SDK's
// constraint and the Flutter constraint where the pubspec names them.
func properties(p pubspec.Pubspec) map[string]string {
	out := map[string]string{"pub.name": p.Name, "pub.version": p.Version}
	if p.SDK != "" {
		out["pub.sdk"] = p.SDK
	}
	if p.Flutter != "" {
		out["pub.flutter"] = p.Flutter
	}
	return out
}

// pubNames is the format's name rule (R-PUB-003, Q-PUB-5): a name is its own identity as written; a string that is no package name is
// refused unless it holds a pattern character, which passes through.
type pubNames struct{}

func (pubNames) Normalize(name string) (string, bool) {
	if names.Valid(name) == nil || strings.ContainsAny(name, `*?[]{},!\`) {
		return name, true
	}
	return "", false
}
