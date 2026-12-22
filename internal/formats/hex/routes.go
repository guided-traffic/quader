package hex

import (
	"net/http"

	"github.com/guided-traffic/quader/internal/formats"
)

// The names of the routes: "hex.<resource>.<operation>" (R-HEX-002).
const (
	routeNames        = "hex.names.get"
	routeVersions     = "hex.versions.get"
	routePackage      = "hex.package.get"
	routeTarball      = "hex.tarball.get"
	routeDocs         = "hex.docs.get"
	routePublicKey    = "hex.public_key.get"
	routeInstalls     = "hex.installs.get"
	routePublish      = "hex.release.publish"
	routeRevert       = "hex.release.revert"
	routeRetire       = "hex.release.retire"
	routeUnretire     = "hex.release.unretire"
	routeDocsPublish  = "hex.docs.publish"
	routeDocsDelete   = "hex.docs.delete"
	routePackageInfo  = "hex.package.info"
	routeReleaseInfo  = "hex.release.info"
	routeUsersMe      = "hex.users.me"
	paramName         = "name"
	paramVersion      = "version"
	examplePackage    = "acme_tiny"
	exampleOldPackage = "addressBook"
	// installsContentType is the type of the installs file, whose body is empty (R-HEX-009).
	installsContentType = "text/csv; charset=utf-8"
)

// matchKind matches the paths of a kind; a path that names a package names it as the route's package, and a release's version beside it.
func matchKind(kind pathKind) func(string) (formats.Params, bool) {
	return func(escaped string) (formats.Params, bool) {
		p, ok := decoded(escaped)
		if !ok {
			return nil, false
		}
		l := parsePath(p)
		if l.kind != kind {
			return nil, false
		}
		ps := formats.Params{}
		if l.name != "" {
			ps[paramName] = l.name
		}
		if l.version != "" {
			ps[paramVersion] = l.version
		}
		return ps, true
	}
}

// tarballClientDigest declares that Mix and rebar3 check a tarball against the outer checksum of the signed packages/<name>, so that the
// route may hand a download to a signed link of the object store (R-HEX-005, R-HEX-026, storage.md R-STOR-071, the format's row there).
// Documentation has no checksum in the registry and declares nothing.
var tarballClientDigest = formats.ClientDigest{
	Checks:  true,
	Against: "the outer checksum of the release in the signed packages/<name>",
	Evidence: "Mix with the Hex client 2.8.0 and rebar3 3.28.1 follow a 307 to another origin without Authorization and refuse a " +
		"tarball whose outer checksum is not the registry's (Mix: \"Checksum mismatch against registry (outer)\", rebar3: " +
		"bad_registry_checksum); TestR_HEX_021_R_STOR_071_MixAndRebar3CheckALink of the set hex, run on 2026-12-22 (formats/hex.md Q-HEX-57)",
}

func (f *Format) buildRoutes() []formats.Route {
	const read, deploy, del = formats.ActionRead, formats.ActionDeploy, formats.ActionDelete
	// A write to a virtual repository goes to its deploy target (R-HEX-020, writeTarget).
	writable := []formats.Class{formats.Local, formats.Virtual}
	tarballs := []string{TarballPath(examplePackage, "0.1.1"), TarballPath("jason", "1.4.4"), TarballPath(exampleOldPackage, "0.2.0-rc.1")}
	release := "api/packages/" + examplePackage + "/releases/0.1.1"
	routes := []formats.Route{
		{
			Name: routeNames, Method: http.MethodGet, Template: "/" + pathNames, Action: read, Kind: formats.Metadata,
			Examples: []string{pathNames}, Handler: f.handleNames,
		},
		{
			Name: routeVersions, Method: http.MethodGet, Template: "/" + pathVersions, Action: read, Kind: formats.Metadata,
			Examples: []string{pathVersions}, Handler: f.handleVersions,
		},
		{
			Name: routePackage, Method: http.MethodGet, Template: "/packages/{name}", Action: read, Kind: formats.Metadata,
			Examples: []string{PackagePath(examplePackage), PackagePath(exampleOldPackage)}, Match: matchKind(kindPackage),
			PackageParam: paramName, Handler: byClass(f.handlePackage, f.handleRemotePackage, f.handleVirtualPackage),
		},
		{
			Name: routeTarball, Method: http.MethodGet, Template: "/tarballs/{file}", Action: read, Kind: formats.Download,
			Examples: tarballs, Match: matchKind(kindTarball), PackageParam: paramName, ClientDigest: tarballClientDigest,
			Handler: byClass(f.handleTarball, f.handleRemoteFile, f.handleVirtualFile),
		},
		{
			Name: routeDocs, Method: http.MethodGet, Template: "/docs/{file}", Action: read, Kind: formats.Download,
			Examples: []string{DocsPath(examplePackage, "0.1.1")}, Match: matchKind(kindDocs), PackageParam: paramName,
			Handler: byClass(f.handleDocs, f.handleRemoteFile, f.handleVirtualFile),
		},
		{
			Name: routePublicKey, Method: http.MethodGet, Template: "/" + pathPublicKey, Action: read, Kind: formats.Computed,
			Examples: []string{pathPublicKey}, Handler: f.handlePublicKey,
		},
		{
			// Mix reads the installs file without a credential once a day; the empty list, "no newer Hex", is the same answer for every
			// caller of every repository name, given before the repository is looked up (R-HEX-009, Q-HEX-113).
			Name: routeInstalls, Method: http.MethodGet, Template: "/" + pathInstalls, Action: read, Kind: formats.Computed,
			Examples: []string{pathInstalls}, Constant: &formats.ConstantAnswer{ContentType: installsContentType},
		},
		{
			Name: routePublish, Method: http.MethodPost, Template: "/api/packages/{name}/releases", Action: deploy, Kind: formats.Upload,
			Classes: writable, Examples: []string{"api/packages/" + examplePackage + "/releases"}, Match: matchKind(kindAPIReleases),
			PackageParam: paramName, Handler: f.handlePublish,
		},
		{
			Name: routeRevert, Method: http.MethodDelete, Template: "/api/packages/{name}/releases/{version}", Action: del,
			Kind: formats.Delete, Classes: writable, Examples: []string{release}, Match: matchKind(kindAPIRelease), PackageParam: paramName,
			Handler: f.handleRevert,
		},
		{
			Name: routeRetire, Method: http.MethodPost, Template: "/api/packages/{name}/releases/{version}/retire", Action: deploy,
			Kind: formats.Admin, Classes: writable, Examples: []string{release + "/retire"}, Match: matchKind(kindAPIRetire),
			PackageParam: paramName, Handler: f.handleRetire,
		},
		{
			Name: routeUnretire, Method: http.MethodDelete, Template: "/api/packages/{name}/releases/{version}/retire", Action: deploy,
			Kind: formats.Admin, Classes: writable, Examples: []string{release + "/retire"}, Match: matchKind(kindAPIRetire),
			PackageParam: paramName, Handler: f.handleRetire,
		},
		{
			Name: routeDocsPublish, Method: http.MethodPost, Template: "/api/packages/{name}/releases/{version}/docs", Action: deploy,
			Kind: formats.Upload, Classes: writable, Examples: []string{release + "/docs"}, Match: matchKind(kindAPIReleaseDocs),
			PackageParam: paramName, Handler: f.handleDocsPublish,
		},
		{
			Name: routeDocsDelete, Method: http.MethodDelete, Template: "/api/packages/{name}/releases/{version}/docs", Action: del,
			Kind: formats.Delete, Classes: writable, Examples: []string{release + "/docs"}, Match: matchKind(kindAPIReleaseDocs),
			PackageParam: paramName, Handler: f.handleDocsDelete,
		},
		{
			// The package's information is the caller's view of the package, never a document to keep (R-HEX-015, R-HEX-026).
			Name: routePackageInfo, Method: http.MethodGet, Template: "/api/packages/{name}", Action: read, Kind: formats.Volatile,
			Examples: []string{"api/packages/" + examplePackage, "api/repos/" + repoName + "/packages/" + examplePackage},
			Match:    matchKind(kindAPIPackage), PackageParam: paramName, Handler: f.handlePackageInfo,
		},
		{
			Name: routeReleaseInfo, Method: http.MethodGet, Template: "/api/packages/{name}/releases/{version}", Action: read,
			Kind: formats.Volatile, Examples: []string{release}, Match: matchKind(kindAPIRelease), PackageParam: paramName,
			Handler: f.handleReleaseInfo,
		},
		{
			Name: routeUsersMe, Method: http.MethodGet, Template: "/" + pathUsersMe, Action: read, Kind: formats.Volatile,
			Examples: []string{pathUsersMe}, Handler: f.handleUsersMe,
		},
	}
	// Mix and rebar3 send the token verbatim, without a scheme, on every request (R-HEX-007, Q-HEX-8); the constant answer reads none.
	for i := range routes {
		if routes[i].Constant == nil {
			routes[i].AuthScheme = formats.AuthSchemeBare
		}
	}
	return routes
}
