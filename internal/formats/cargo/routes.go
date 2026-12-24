package cargo

import (
	"net/http"
	"net/url"
	"strings"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/cargo/names"
	"github.com/guided-traffic/quader/internal/formats/cargo/semver"
)

// The names of the routes: "cargo.<resource>.<operation>" (R-CARGO-002).
const (
	routeConfig       = "cargo.config.get"
	routeIndex        = "cargo.index.get"
	routeCrate        = "cargo.crate.get"
	routePublish      = "cargo.publish"
	routeYank         = "cargo.yank"
	routeUnyank       = "cargo.unyank"
	routeSearch       = "cargo.search"
	routeOwners       = "cargo.owners.get"
	routeOwnersAdd    = "cargo.owners.add"
	routeOwnersRemove = "cargo.owners.remove"
	routeMe           = "cargo.me"
)

// The params of a matched route: the crate's canonical name (the route's package), the name as the path spells it, and the version.
const (
	paramName    = "name"
	paramCrate   = "crate"
	paramVersion = "version"
)

// The fixed paths of a registry (R-CARGO-002).
const (
	// FileConfig is the registry's config.json (R-CARGO-003).
	FileConfig = "config.json"
	// pathPublish is the web API's publish, pathCrates its search and the prefix of its crate routes.
	pathPublish = "api/v1/crates/new"
	pathCrates  = "api/v1/crates"
	// pathMe is the page `cargo login` names (R-CARGO-014).
	pathMe = "me"
)

// decoded unescapes the segments of an escaped repository path; ok is false for a malformed escape, an empty segment and one that
// decodes to a slash, which no path of the layout holds.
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

// matchIndex matches `<dir>/<lname>`, the index file of a crate (R-CARGO-002, R-CARGO-004): the directory of the name and the name in
// lower case, anything else no match.
func matchIndex(escaped string) (formats.Params, bool) {
	p, ok := decoded(escaped)
	if !ok {
		return nil, false
	}
	lname, ok := names.ParseIndexPath(p)
	if !ok {
		return nil, false
	}
	return formats.Params{paramName: names.Canonical(lname), paramCrate: lname}, true
}

// matchCrateFile matches `crates/<name>/<name>-<version>.crate`, the storage path of a .crate (R-CARGO-002).
func matchCrateFile(escaped string) (formats.Params, bool) {
	p, ok := decoded(escaped)
	if !ok {
		return nil, false
	}
	name, v, ok := names.ParseCratePath(p)
	if !ok {
		return nil, false
	}
	return formats.Params{paramName: names.Canonical(name), paramCrate: name, paramVersion: v}, true
}

// matchCrateAPI matches `api/v1/crates/<name>/<rest...>` of the web API with a crate name by crates.io's rules and, for a rest of two
// segments, a version first: rest is "owners", or "<version>/yank" and "<version>/unyank".
func matchCrateAPI(rest string) func(string) (formats.Params, bool) {
	withVersion := strings.Contains(rest, "/")
	return func(escaped string) (formats.Params, bool) {
		p, ok := decoded(escaped)
		if !ok {
			return nil, false
		}
		tail, ok := strings.CutPrefix(p, pathCrates+"/")
		if !ok {
			return nil, false
		}
		parts := strings.Split(tail, "/")
		if names.Valid(parts[0]) != nil {
			return nil, false
		}
		ps := formats.Params{paramName: names.Canonical(parts[0]), paramCrate: parts[0]}
		switch {
		case !withVersion && len(parts) == 2 && parts[1] == rest:
			return ps, true
		case withVersion && len(parts) == 3 && parts[2] == strings.TrimPrefix(rest, "{version}/"):
			if _, err := semver.Parse(parts[1]); err != nil {
				return nil, false
			}
			ps[paramVersion] = parts[1]
			return ps, true
		}
		return nil, false
	}
}

// crateClientDigest declares that Cargo checks a .crate against the cksum of its index line, so that the route may hand a download to a
// signed link of the object store (R-CARGO-002, storage.md R-STOR-071, the format's row there).
var crateClientDigest = formats.ClientDigest{
	Checks:  true,
	Against: "the cksum of the version's line in the index file",
	Evidence: `Cargo compares the SHA-256 of every downloaded .crate with the line's cksum and refuses it ("failed to verify the checksum", ` +
		"src/cargo/sources/registry/download.rs of Cargo 0.101.0), and follows a redirect to another host without Authorization " +
		"(formats/cargo.md, the client facts)",
}

func (f *Format) buildRoutes() []formats.Route {
	const read, deploy = formats.ActionRead, formats.ActionDeploy
	// A publish, a yank and an unyank of a virtual repository go to its deploy target (writeTarget, R-CARGO-020).
	writable := []formats.Class{formats.Local, formats.Virtual}
	index := []string{"1/a", "2/ab", "3/a/abc", "se/rd/serde", "ac/me/acme_core", "ac/me/acme-core"}
	crates := []string{"crates/serde/serde-1.0.228.crate", "crates/Acme_Core/Acme_Core-0.1.0-rc.1+build.7.crate"}
	routes := []formats.Route{
		{
			Name: routeConfig, Method: http.MethodGet, Template: "/" + FileConfig, Action: read, Kind: formats.Computed,
			Examples: []string{FileConfig}, Handler: f.handleConfig,
		},
		{
			Name: routeIndex, Method: http.MethodGet, Template: "/{dir}/{lname}", Action: read, Kind: formats.Metadata,
			Examples: index, Match: matchIndex, PackageParam: paramName, Handler: f.handleIndex,
		},
		{
			Name: routeCrate, Method: http.MethodGet, Template: "/crates/{name}/{file}", Action: read, Kind: formats.Download,
			Examples: crates, Match: matchCrateFile, PackageParam: paramName, ClientDigest: crateClientDigest, Handler: f.handleCrate,
		},
		{
			Name: routePublish, Method: http.MethodPut, Template: "/" + pathPublish, Action: deploy, Kind: formats.Upload,
			Classes: writable, Examples: []string{pathPublish}, Handler: f.handlePublish,
		},
		{
			Name: routeYank, Method: http.MethodDelete, Template: "/" + pathCrates + "/{name}/{version}/yank", Action: deploy,
			Kind: formats.Admin, Classes: writable, Examples: []string{pathCrates + "/serde/1.0.228/yank", pathCrates + "/Acme_Core/0.1.0+build.7/yank"},
			Match: matchCrateAPI("{version}/yank"), PackageParam: paramName, Handler: f.handleYank,
		},
		{
			Name: routeUnyank, Method: http.MethodPut, Template: "/" + pathCrates + "/{name}/{version}/unyank", Action: deploy,
			Kind: formats.Admin, Classes: writable, Examples: []string{pathCrates + "/serde/1.0.228/unyank"},
			Match: matchCrateAPI("{version}/unyank"), PackageParam: paramName, Handler: f.handleYank,
		},
		{
			Name: routeSearch, Method: http.MethodGet, Template: "/" + pathCrates, Action: read, Kind: formats.Volatile,
			Examples: []string{pathCrates}, Handler: f.handleSearch,
		},
		{
			Name: routeOwners, Method: http.MethodGet, Template: "/" + pathCrates + "/{name}/owners", Action: read, Kind: formats.Computed,
			Examples: []string{pathCrates + "/serde/owners"}, Match: matchCrateAPI("owners"), PackageParam: paramName, Handler: f.handleOwners,
		},
		// A change of owners is answered for every reader of the repository, as their list is: Quader has no crate owners, and the
		// answer says who decides instead (R-CARGO-014, Q-CARGO-13). It changes nothing, so its action is read.
		{
			Name: routeOwnersAdd, Method: http.MethodPut, Template: "/" + pathCrates + "/{name}/owners", Action: read, Kind: formats.Admin,
			Examples: []string{pathCrates + "/serde/owners"}, Match: matchCrateAPI("owners"), PackageParam: paramName, Handler: f.handleOwners,
		},
		{
			Name: routeOwnersRemove, Method: http.MethodDelete, Template: "/" + pathCrates + "/{name}/owners", Action: read, Kind: formats.Admin,
			Examples: []string{pathCrates + "/serde/owners"}, Match: matchCrateAPI("owners"), PackageParam: paramName, Handler: f.handleOwners,
		},
		// The page `cargo login` names sends a person to the place a token is made (R-CARGO-014). A browser opens it without a credential,
		// so it is a constant answer: the same for every repository name (Q-ARCH-1602).
		{
			Name: routeMe, Method: http.MethodGet, Template: "/" + pathMe, Action: read, Kind: formats.Computed,
			Examples: []string{pathMe}, Constant: &formats.ConstantAnswer{Page: tokensPage},
		},
	}
	// Cargo sends its token verbatim, without a scheme, on every request (R-CARGO-009, Q-CARGO-5). A constant answer reads none.
	for i := range routes {
		if routes[i].Constant == nil {
			routes[i].AuthScheme = formats.AuthSchemeBare
		}
	}
	return routes
}

// Classify says how a path behaves (R-CARGO-002): a .crate is content of its crate version, which never changes (R-CARGO-011); an index
// file is the crate's document, rendered from the rows of a local and fetched by a remote; config.json is rendered for every class; the
// search is a remote's Volatile query (Q-CARGO-44). The web API's other paths, /me, a remote's stored config.json, a folder and any other
// path name no stored file.
func (f *Format) Classify(p formats.Path) formats.PathInfo {
	if p.Folder {
		return formats.PathInfo{Kind: formats.PathMetadata}
	}
	if p.Path == FileConfig {
		return formats.PathInfo{Kind: formats.PathComputed}
	}
	if name, v, ok := names.ParseCratePath(p.Path); ok {
		return formats.PathInfo{Kind: formats.Content, Package: names.Canonical(name), Version: v}
	}
	if lname, ok := names.ParseIndexPath(p.Path); ok {
		return formats.PathInfo{Kind: formats.PathMetadata, Package: names.Canonical(lname)}
	}
	if p.Path == pathCrates {
		// The search lists crates of many names, each caller's as far as it reads them (readable, Q-AUTHZ-456).
		return formats.PathInfo{Kind: formats.PathVolatile, NameFiltered: true}
	}
	return formats.PathInfo{Kind: formats.PathMetadata}
}

// PackageDocumentPath is the index file of a canonical name (R-CARGO-004): a crate's document, which a crate spelled with - lists at the
// path of that spelling; the canonical name's path is the one a decision on the crate as a whole is made on.
func (f *Format) PackageDocumentPath(name string) (formats.Path, bool) {
	if names.Valid(name) != nil || names.Canonical(name) != name {
		return formats.Path{}, false
	}
	return formats.Path{Path: names.IndexPath(name)}, true
}

// notFound is the 404 of a crate or a version the repository does not hold, or that the caller may not read (R-CARGO-006).
func notFound(what string) error { return errs.NotFoundBecause("the registry holds no " + what) }
