package composer

import (
	"net/http"
	"net/url"
	"strings"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/composer/names"
)

// The names of the routes: "composer.<resource>.<operation>" (R-COMPOSER-002).
const (
	routeRoot           = "composer.root.get"
	routeMetadata       = "composer.metadata.get"
	routeArchive        = "composer.archive.get"
	routeUpload         = "composer.archive.put"
	routeDist           = "composer.dist.get"
	routeAdvisoriesPost = "composer.advisories.post"
	routeAdvisoriesGet  = "composer.advisories.get"
)

// The params of a matched route: the package's name (the route's package), the version as the path writes it (of a remote archive its
// segment), whether a document is the dev versions', and a remote archive's token and type.
const (
	paramName    = "name"
	paramVersion = "version"
	paramDev     = "dev"
	paramToken   = "token"
	paramType    = "type"
)

// The fixed paths of a repository (R-COMPOSER-002).
const (
	// FileRoot is the root document Composer reads first.
	FileRoot = "packages.json"
	// pathAdvisories is the advisories' api-url below the repository (R-COMPOSER-021). Composer posts to the api-url as the root
	// document names it; no slash ends it, because a Bastion matches a read route with a body by whole segments (R-BAS-095).
	pathAdvisories = "api/security-advisories"
	// The first segments of a package's documents and of a remote's archives.
	segDocuments = "p2"
	segDist      = "dist"
	// devSuffix ends the name of the document of the dev versions (R-COMPOSER-005).
	devSuffix = "~dev"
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

// nameOf joins a vendor and a package to a name that is one in lower case: an upload of a name with upper-case letters reaches its
// handler, which refuses it naming the name Composer suggests (R-COMPOSER-003).
func nameOf(vendor, pkg string) (string, bool) {
	name := vendor + "/" + pkg
	return name, names.Valid(lowerASCII(name)) == nil
}

// matchRoot matches packages.json.
func matchRoot(escaped string) (formats.Params, bool) {
	return formats.Params{}, strings.TrimPrefix(escaped, "/") == FileRoot
}

// matchMetadata matches `p2/<name>.json` and `p2/<name>~dev.json`, a package's documents (R-COMPOSER-005): the name in lower case only,
// which is the only spelling Composer asks (R-COMPOSER-003).
func matchMetadata(escaped string) (formats.Params, bool) {
	p, ok := segments(escaped)
	if !ok {
		return nil, false
	}
	return metadataParts(p)
}

// metadataParts reads the name and the stability of a document's decoded segments.
func metadataParts(p []string) (formats.Params, bool) {
	if len(p) != 3 || p[0] != segDocuments {
		return nil, false
	}
	base, ok := strings.CutSuffix(p[2], ".json")
	if !ok {
		return nil, false
	}
	dev := "0"
	if b, cut := strings.CutSuffix(base, devSuffix); cut {
		base, dev = b, "1"
	}
	name := p[1] + "/" + base
	if names.Valid(name) != nil {
		return nil, false
	}
	return formats.Params{paramName: name, paramDev: dev}, true
}

// matchArchive matches `<vendor>/<package>/<version>.zip`, a local version's archive and its upload (R-COMPOSER-006, R-COMPOSER-009):
// three segments, the last ending in .zip. The name is one in lower case; the version is any text, which the upload refuses when it does
// not normalize.
func matchArchive(escaped string) (formats.Params, bool) {
	p, ok := segments(escaped)
	if !ok || len(p) != 3 {
		return nil, false
	}
	name, v, ok := archiveParts(p)
	if !ok {
		return nil, false
	}
	return formats.Params{paramName: name, paramVersion: v}, true
}

// archiveParts reads the name and the version of an archive's three segments.
func archiveParts(p []string) (name, v string, ok bool) {
	v, ok = strings.CutSuffix(p[2], ".zip")
	if !ok || v == "" {
		return "", "", false
	}
	name, ok = nameOf(p[0], p[1])
	return name, v, ok
}

// parseArchivePath reads the name and the version of a repository path of an archive, `<name>/<version>.zip`.
func parseArchivePath(p string) (name, v string, ok bool) {
	parts := strings.Split(p, "/")
	if len(parts) != 3 {
		return "", "", false
	}
	return archiveParts(parts)
}

// archivePath is the repository path of a version's archive (R-COMPOSER-006).
func archivePath(name, v string) string { return name + "/" + v + ".zip" }

// documentPath is the repository path of a package's document of its tagged or its dev versions (R-COMPOSER-005).
func documentPath(name string, dev bool) string {
	if dev {
		return segDocuments + "/" + name + devSuffix + ".json"
	}
	return segDocuments + "/" + name + ".json"
}

// matchDist matches `dist/<name>/<version>/<token>.<type>` and `dist/<name>~dev/<version>/<token>.<type>`, a remote version's archive
// (R-COMPOSER-006, Q-COMPOSER-36, Q-COMPOSER-55): the name in lower case, ~dev after it for the archive of a dev version, the version's
// segment (versionSegment) and a token, each of 1 to 128 characters of [A-Za-z0-9._-] starting with a letter or a digit, and the type zip
// or tar.
func matchDist(escaped string) (formats.Params, bool) {
	p, ok := segments(escaped)
	if !ok {
		return nil, false
	}
	return distParts(p)
}

// distParts reads the name, the stability, the version's segment, the token and the type of a remote archive's decoded segments.
func distParts(p []string) (formats.Params, bool) {
	if len(p) != 5 || p[0] != segDist {
		return nil, false
	}
	pkg, dev := p[2], "0"
	if b, cut := strings.CutSuffix(pkg, devSuffix); cut {
		pkg, dev = b, "1"
	}
	name := p[1] + "/" + pkg
	i := strings.LastIndexByte(p[4], '.')
	if i < 0 || names.Valid(name) != nil || !validToken(p[3]) {
		return nil, false
	}
	token, typ := p[4][:i], p[4][i+1:]
	if (typ != distZip && typ != distTar) || !validToken(token) {
		return nil, false
	}
	return formats.Params{paramName: name, paramDev: dev, paramVersion: p[3], paramToken: token, paramType: typ}, true
}

// distAddr is what a remote archive's address names (R-COMPOSER-006, Q-COMPOSER-55): the package, the stability, the version's segment
// (versionSegment), the archive's token and its type. An upstream archive two versions name (two tags on one commit) has an address per
// version, so a request names the one version whose rules it is decided by and whose row its fill records.
type distAddr struct {
	name                string
	dev                 bool
	version, token, typ string
}

// distAddrOf is the address a matched dist route's params name.
func distAddrOf(ps formats.Params) distAddr {
	return distAddr{
		name: ps.Get(paramName), dev: ps.Get(paramDev) == "1", version: ps.Get(paramVersion), token: ps.Get(paramToken), typ: ps.Get(paramType),
	}
}

// distPath is the repository path of a remote version's archive (R-COMPOSER-006, Q-COMPOSER-36, Q-COMPOSER-55): below dist/, the name, ~dev
// for a dev version, whose archive the document of the dev versions names, the segment of the version as written, and the token with
// the type.
func distPath(name string, dev bool, version, token, typ string) string {
	if dev {
		name += devSuffix
	}
	return segDist + "/" + name + "/" + versionSegment(version) + "/" + token + "." + typ
}

// parseDistPath reads the address of a remote archive's repository path.
func parseDistPath(p string) (distAddr, bool) {
	ps, ok := distParts(strings.Split(p, "/"))
	if !ok {
		return distAddr{}, false
	}
	return distAddrOf(ps), true
}

// matchAdvisories matches the advisories' api-url (R-COMPOSER-021).
func matchAdvisories(escaped string) (formats.Params, bool) {
	return formats.Params{}, strings.TrimPrefix(escaped, "/") == pathAdvisories
}

// archiveClientDigest declares that Composer checks a local version's archive against the shasum of its dist entry, so that the route may
// hand a download to a signed link of the object store (R-COMPOSER-006, storage.md R-STOR-071, the format's row there). A remote's
// archive (routeDist) declares nothing: a version-control host's dist names no shasum until Quader stores the archive (Q-COMPOSER-21).
var archiveClientDigest = formats.ClientDigest{
	Checks:  true,
	Against: "the shasum of the version's dist entry, the archive's SHA-1, which a local's dist always names",
	Evidence: `Composer compares the SHA-1 of every downloaded archive with a non-empty dist shasum and refuses it ("The checksum ` +
		`verification of the file failed", src/Composer/Downloader/FileDownloader.php of Composer 2.11.4), follows a redirect itself ` +
		"and drops Authorization and Cookie when it leaves the origin (AuthHelper::stripCredentialHeadersOnRedirect, in CurlDownloader " +
		"and RemoteFilesystem), sending only the new origin's own credentials (formats/composer.md R-COMPOSER-006)",
}

func (f *Format) buildRoutes() []formats.Route {
	const read, deploy = formats.ActionRead, formats.ActionDeploy
	archives := []string{"acme/hello/1.0.0.zip", "acme/hello/v2.1.0-beta.1.zip", "p2/x/1.0.0.zip", "dist/acme/1.0.0.zip"}
	return []formats.Route{
		{
			Name: routeRoot, Method: http.MethodGet, Template: "/" + FileRoot, Action: read, Kind: formats.Computed,
			Examples: []string{FileRoot}, Match: matchRoot, Handler: f.handleRoot,
		},
		{
			Name: routeMetadata, Method: http.MethodGet, Template: "/" + segDocuments + "/{vendor}/{package}.json", Action: read,
			Kind:     formats.Computed,
			Examples: []string{"p2/acme/hello.json", "p2/acme/hello~dev.json", "p2/acme/dist.json", "p2/p2/api.json"},
			Match:    matchMetadata, PackageParam: paramName, Handler: f.handleMetadata,
		},
		{
			Name: routeArchive, Method: http.MethodGet, Template: "/{vendor}/{package}/{version}.zip", Action: read, Kind: formats.Download,
			Examples: archives, Match: matchArchive, PackageParam: paramName, ClientDigest: archiveClientDigest, Handler: f.handleArchive,
		},
		{
			// An upload to a virtual repository goes to its deploy target (writeTarget, R-COMPOSER-020).
			Name: routeUpload, Method: http.MethodPut, Template: "/{vendor}/{package}/{version}.zip", Action: deploy, Kind: formats.Upload,
			Classes: []formats.Class{formats.Local, formats.Virtual}, Examples: archives, Match: matchArchive, PackageParam: paramName,
			Handler: f.handlePut,
		},
		{
			Name: routeDist, Method: http.MethodGet, Template: "/" + segDist + "/{vendor}/{package}/{version}/{token}.{type}", Action: read,
			Kind: formats.Download,
			Examples: []string{
				"dist/acme/dist/1.0.0/1.0.0.zip", "dist/drupal/token/1.18.0/8.x-1.18.zip",
				"dist/acme/hello/v2.0.0/h-" + strings.Repeat("0a", 20) + ".tar",
				"dist/acme/hello~dev/dev-main/" + strings.Repeat("0a", 20) + ".zip",
				"dist/acme/hello~dev/h-" + strings.Repeat("0b", 20) + "/" + strings.Repeat("0a", 20) + ".zip",
			},
			Match: matchDist, PackageParam: paramName, Handler: f.handleDist,
		},
		{
			Name: routeAdvisoriesPost, Method: http.MethodPost, Template: "/" + pathAdvisories, Action: read, Kind: formats.Volatile,
			Examples: []string{pathAdvisories}, Match: matchAdvisories, Handler: f.handleAdvisories,
		},
		{
			Name: routeAdvisoriesGet, Method: http.MethodGet, Template: "/" + pathAdvisories, Action: read, Kind: formats.Volatile,
			Examples: []string{pathAdvisories}, Match: matchAdvisories, Handler: f.handleAdvisories,
		},
	}
}

// Classify says how a path behaves (R-COMPOSER-002): an archive is content of its package version, which never changes
// (R-COMPOSER-011); a remote's archive is content of the version its address names, in the form a rule names it (versionCanon), and where
// the address holds a hash in the version's place (versionSegment) of the version its row names; a package's documents are the package's;
// packages.json is rendered for every class; the advisories' path is passed through. A folder and any other path name no stored file.
func (f *Format) Classify(p formats.Path) formats.PathInfo {
	switch {
	case p.Folder:
		return formats.PathInfo{Kind: formats.PathMetadata}
	case p.Path == pathAdvisories:
		return formats.PathInfo{Kind: formats.PathVolatile}
	case p.Path == FileRoot:
		return formats.PathInfo{Kind: formats.PathComputed}
	}
	parts := strings.Split(p.Path, "/")
	if ps, ok := metadataParts(parts); ok {
		return formats.PathInfo{Kind: formats.PathMetadata, Package: ps.Get(paramName)}
	}
	if ps, ok := distParts(parts); ok {
		v, _ := versionCanon{}.Canonical(ps.Get(paramVersion))
		return formats.PathInfo{Kind: formats.Content, Package: ps.Get(paramName), Version: v, VersionInRow: v == ""}
	}
	if name, v, ok := parseArchivePath(p.Path); ok {
		return formats.PathInfo{Kind: formats.Content, Package: lowerASCII(name), Version: v}
	}
	return formats.PathInfo{Kind: formats.PathMetadata}
}

// PackageDocumentPath is the document of a package's tagged versions (R-COMPOSER-005), the one a decision on the package as a whole is
// made on.
func (f *Format) PackageDocumentPath(name string) (formats.Path, bool) {
	if names.Valid(name) != nil {
		return formats.Path{}, false
	}
	return formats.Path{Path: documentPath(name, false)}, true
}

// notFound is the 404 of an archive or a route the repository does not hold, or that the caller may not read (R-COMPOSER-008).
func notFound(what string) error { return errs.NotFoundBecause("the repository holds no " + what) }
