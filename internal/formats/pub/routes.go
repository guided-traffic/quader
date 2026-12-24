package pub

import (
	"net/http"
	"net/url"
	"strings"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/pub/names"
	"github.com/guided-traffic/quader/internal/formats/pub/pubspec"
	"github.com/guided-traffic/quader/internal/formats/pub/pubver"
)

// The names of the routes: "pub.<resource>.<operation>" (R-PUB-002).
const (
	routeListing    = "pub.listing.get"
	routeAdvisories = "pub.advisories.get"
	routeVersion    = "pub.version.get"
	routeArchive    = "pub.archive.get"
	routeNew        = "pub.publish.new"
	routeUpload     = "pub.publish.upload"
	routeFinalize   = "pub.publish.finalize"
)

// The params of a matched route: the package's name and the version as the path spells them.
const (
	paramName    = "name"
	paramVersion = "version"
)

// The paths of the repository specification below the hosted URL (R-PUB-002).
const (
	pathAPIPackages = "api/packages"
	pathNew         = pathAPIPackages + "/versions/new"
	pathUpload      = pathAPIPackages + "/versions/upload"
	pathFinalize    = pathAPIPackages + "/versions/finalize"
	// segAdvisories and segVersions are the segments after a package's name in its advisories and its version documents.
	segAdvisories = "advisories"
	segVersions   = "versions"
	// archiveSuffix ends the path of an archive.
	archiveSuffix = ".tar.gz"
)

// segments unescapes the segments of an escaped repository path; ok is false for a malformed escape, an empty segment and one that
// decodes to a slash, which no path of the layout holds.
func segments(escaped string) ([]string, bool) {
	parts := strings.Split(strings.TrimPrefix(escaped, "/"), "/")
	for i, s := range parts {
		d, err := url.PathUnescape(s)
		if err != nil || d == "" || strings.Contains(d, "/") {
			return nil, false
		}
		parts[i] = d
	}
	return parts, true
}

// validVersion reports a version pub reads within Quader's bound (R-PUB-003).
func validVersion(v string) bool {
	_, err := pubver.Parse(v)
	return err == nil
}

// archivePath is the path of a version's archive: packages/<name>/versions/<version>.tar.gz (R-PUB-007, Q-PUB-4).
func archivePath(name, version string) string {
	return "packages/" + name + "/" + segVersions + "/" + version + archiveSuffix
}

// listingPath is the path of a package's listing: api/packages/<name> (R-PUB-007).
func listingPath(name string) string { return pathAPIPackages + "/" + name }

// finalizePath is the path the upload's Location names: api/packages/versions/finalize/<name>/<version> (R-PUB-009).
func finalizePath(name, version string) string { return pathFinalize + "/" + name + "/" + version }

// parseArchivePath reads packages/<name>/versions/<version>.tar.gz of a valid name and version.
func parseArchivePath(p string) (name, version string, ok bool) {
	parts := strings.Split(p, "/")
	if len(parts) != 4 || parts[0] != "packages" || parts[2] != segVersions {
		return "", "", false
	}
	v, ok := strings.CutSuffix(parts[3], archiveSuffix)
	if !ok || names.Valid(parts[1]) != nil || !validVersion(v) {
		return "", "", false
	}
	return parts[1], v, true
}

// apiPath reads a path below api/packages/: the name, and the tail after it.
func apiPath(parts []string) (name string, tail []string, ok bool) {
	if len(parts) < 3 || parts[0] != "api" || parts[1] != "packages" || names.Valid(parts[2]) != nil {
		return "", nil, false
	}
	return parts[2], parts[3:], true
}

// matchListing matches api/packages/<name> of a valid name.
func matchListing(escaped string) (formats.Params, bool) {
	parts, ok := segments(escaped)
	if !ok {
		return nil, false
	}
	name, tail, ok := apiPath(parts)
	if !ok || len(tail) != 0 {
		return nil, false
	}
	return formats.Params{paramName: name}, true
}

// matchAdvisories matches api/packages/<name>/advisories of a valid name: a package named versions has its advisories at
// api/packages/versions/advisories, beside versions/new and versions/upload.
func matchAdvisories(escaped string) (formats.Params, bool) {
	parts, ok := segments(escaped)
	if !ok {
		return nil, false
	}
	name, tail, ok := apiPath(parts)
	if !ok || len(tail) != 1 || tail[0] != segAdvisories {
		return nil, false
	}
	return formats.Params{paramName: name}, true
}

// matchVersion matches api/packages/<name>/versions/<version> of a valid name and version.
func matchVersion(escaped string) (formats.Params, bool) {
	parts, ok := segments(escaped)
	if !ok {
		return nil, false
	}
	name, tail, ok := apiPath(parts)
	if !ok || len(tail) != 2 || tail[0] != segVersions || !validVersion(tail[1]) {
		return nil, false
	}
	return formats.Params{paramName: name, paramVersion: tail[1]}, true
}

// matchArchive matches packages/<name>/versions/<version>.tar.gz of a valid name and version.
func matchArchive(escaped string) (formats.Params, bool) {
	parts, ok := segments(escaped)
	if !ok {
		return nil, false
	}
	name, v, ok := parseArchivePath(strings.Join(parts, "/"))
	if !ok {
		return nil, false
	}
	return formats.Params{paramName: name, paramVersion: v}, true
}

// matchFinalize matches api/packages/versions/finalize/<name>/<version> of a valid name and version.
func matchFinalize(escaped string) (formats.Params, bool) {
	parts, ok := segments(escaped)
	if !ok || len(parts) != 6 || strings.Join(parts[:4], "/") != pathFinalize || names.Valid(parts[4]) != nil || !validVersion(parts[5]) {
		return nil, false
	}
	return formats.Params{paramName: parts[4], paramVersion: parts[5]}, true
}

// archiveClientDigest is what every client of the format checks of an archive (R-PUB-002, R-PUB-008, storage.md R-STOR-071).
var archiveClientDigest = formats.ClientDigest{
	Checks:  true,
	Against: "the archive_sha256 of the version's object in the package's listing",
	Evidence: `dart pub compares the SHA-256 of every downloaded archive with the listing's archive_sha256 and refuses it ("Downloaded ` +
		`archive for <name>-<version> had wrong content-hash.", lib/src/source/hosted.dart of the pub the Dart SDK 3.14.4 pins), and ` +
		"follows a redirect to another origin without Authorization (lib/src/authentication/credential.dart canAuthenticate; dart pub " +
		"3.14.4 run on 2026-12-19, formats/pub.md R-PUB-002)",
}

// buildRoutes declares the routes of R-PUB-002. The read routes serve every class: servedListing and handleArchive choose by it.
func (f *Format) buildRoutes() []formats.Route {
	const read, deploy = formats.ActionRead, formats.ActionDeploy
	// The three requests of a publish write to a local repository, a virtual one's to its deploy target (R-PUB-019).
	writable := []formats.Class{formats.Local, formats.Virtual}
	return []formats.Route{
		{
			Name: routeListing, Method: http.MethodGet, Template: "/" + pathAPIPackages + "/{name}", Action: read, Kind: formats.Metadata,
			Examples: []string{pathAPIPackages + "/http", pathAPIPackages + "/Acme_Core", pathAPIPackages + "/versions"},
			Match:    matchListing, PackageParam: paramName, Handler: f.handleListing,
		},
		{
			Name: routeAdvisories, Method: http.MethodGet, Template: "/" + pathAPIPackages + "/{name}/" + segAdvisories, Action: read,
			Kind: formats.Computed, Examples: []string{pathAPIPackages + "/http/" + segAdvisories, pathAPIPackages + "/versions/" + segAdvisories},
			Match: matchAdvisories, PackageParam: paramName, Handler: f.handleAdvisories,
		},
		{
			Name: routeVersion, Method: http.MethodGet, Template: "/" + pathAPIPackages + "/{name}/versions/{version}", Action: read,
			Kind: formats.Computed,
			Examples: []string{
				pathAPIPackages + "/http/versions/1.7.0", pathAPIPackages + "/acme_core/versions/1.2.3%2B4",
				pathAPIPackages + "/versions/versions/2.0.0-dev.3",
			},
			Match: matchVersion, PackageParam: paramName, Handler: f.handleVersion,
		},
		{
			Name: routeArchive, Method: http.MethodGet, Template: "/packages/{name}/versions/{version}.tar.gz", Action: read,
			Kind: formats.Download,
			Examples: []string{
				"packages/http/versions/1.7.0.tar.gz", "packages/acme_core/versions/1.2.3+4.tar.gz",
				"packages/acme_plugin/versions/0.3.0-dev.1.tar.gz",
			},
			Match: matchArchive, PackageParam: paramName, Handler: f.handleArchive,
			ClientDigest: archiveClientDigest,
		},
		// The three requests of dart pub publish each need deploy on the repository (R-PUB-006); the upload decides deploy on the
		// package's name again after its archive is read. The two GETs are of the kind of a write, as the upload is, so that the decision
		// point decides all three on the deploy target of a virtual repository (R-AUTHZ-009 rule 5, Q-PUB-52).
		{
			Name: routeNew, Method: http.MethodGet, Template: "/" + pathNew, Action: deploy, Kind: formats.Upload, Classes: writable,
			Examples: []string{pathNew}, Handler: f.handleNew,
		},
		{
			Name: routeUpload, Method: http.MethodPost, Template: "/" + pathUpload, Action: deploy, Kind: formats.Upload, Classes: writable,
			Examples: []string{pathUpload}, Handler: f.handleUpload,
		},
		{
			Name: routeFinalize, Method: http.MethodGet, Template: "/" + pathFinalize + "/{name}/{version}", Action: deploy,
			Kind: formats.Upload, Classes: writable,
			Examples: []string{pathFinalize + "/acme_core/1.2.3+4", pathFinalize + "/http/1.7.0"},
			Match:    matchFinalize, PackageParam: paramName, Handler: f.handleFinalize,
		},
	}
}

// Classify says how a path behaves (R-PUB-002, R-PUB-007): an archive is the content of its version, which never changes (R-PUB-010); a
// package's listing is its document; its advisories and a version's document are rendered from the rows. Any other path names no
// stored file.
func (f *Format) Classify(p formats.Path) formats.PathInfo {
	if p.Folder {
		return formats.PathInfo{Kind: formats.PathMetadata}
	}
	if name, v, ok := parseArchivePath(p.Path); ok {
		return formats.PathInfo{Kind: formats.Content, Package: name, Version: v}
	}
	parts := strings.Split(p.Path, "/")
	if name, tail, ok := apiPath(parts); ok {
		switch {
		case len(tail) == 0:
			return formats.PathInfo{Kind: formats.PathMetadata, Package: name}
		case len(tail) == 1 && tail[0] == segAdvisories:
			return formats.PathInfo{Kind: formats.PathComputed, Package: name}
		case len(tail) == 2 && tail[0] == segVersions && validVersion(tail[1]):
			return formats.PathInfo{Kind: formats.PathComputed, Package: name, Version: tail[1]}
		}
	}
	return formats.PathInfo{Kind: formats.PathMetadata}
}

// PackageDocumentPath is the listing of a name (R-PUB-007): the package's document, the path a decision on the package as a whole is
// made on.
func (f *Format) PackageDocumentPath(name string) (formats.Path, bool) {
	if names.Valid(name) != nil {
		return formats.Path{}, false
	}
	return formats.Path{Path: listingPath(name)}, true
}

// identity checks the name and the version a pubspec names by pub's rules (R-PUB-003, R-PUB-004): a name or a version the grammar
// refuses is 400 with its code, wherever the pubspec came from.
func identity(p pubspec.Pubspec) (pubver.Version, error) {
	if err := names.Valid(p.Name); err != nil {
		return pubver.Version{}, err
	}
	return pubver.Parse(p.Version)
}

// recorded checks the identity a pubspec names and gives the pubspec's version the form a local repository records it in: its canonical
// one, 0.0.1 for a pubspec of 0.0.01 (R-PUB-003, Q-PUB-61). The pubspec's JSON stays as published, and the version returned keeps the
// pubspec's spelling (its String).
func recorded(p *pubspec.Pubspec) (pubver.Version, error) {
	v, err := identity(*p)
	if err == nil {
		p.Version = v.Canonical()
	}
	return v, err
}

// notFound is the 404 of a package or a version the repository does not hold, or that the caller may not read.
func notFound(what string) error { return errs.NotFoundBecause("the repository holds no " + what) }
