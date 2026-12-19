package rubygems

import (
	"net/http"
	"net/url"
	"strings"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/rubygems/names"
)

// The names of the routes: "rubygems.<resource>.<operation>" (R-GEMS-002).
const (
	routeVersions = "rubygems.versions.get"
	routeInfo     = "rubygems.info.get"
	routeNames    = "rubygems.names.get"
	routeGem      = "rubygems.gem.get"
	routeSpec     = "rubygems.spec.get"
	routeSpecs    = "rubygems.specs.get"
	routePush     = "rubygems.push"
	routeYank     = "rubygems.yank"
	routeSignin   = "rubygems.signin"
	routeOwners   = "rubygems.owners.get"
	// The changes of owners answer as the list does (R-GEMS-014).
	routeOwnersAdd    = "rubygems.owners.add"
	routeOwnersRemove = "rubygems.owners.remove"
)

// The params of a matched route: the gem's name as the path spells it, a file's full name and a specs file's name.
const (
	paramName  = "name"
	paramFull  = "full"
	paramSpecs = "specs"
)

// The fixed paths of a gem source (R-GEMS-002).
const (
	pathVersions = "versions"
	pathNames    = "names"
	pathPush     = "api/v1/gems"
	pathYank     = "api/v1/gems/yank"
	pathSignin   = "api/v1/api_key"
	// The specs files of the classic index (R-GEMS-006).
	fileSpecs           = "specs.4.8.gz"
	fileLatestSpecs     = "latest_specs.4.8.gz"
	filePrereleaseSpecs = "prerelease_specs.4.8.gz"
)

// attestationsSuffix ends the path of the Sigstore bundles a push kept beside its .gem: gems/<full>.gem.attestations.json (R-GEMS-009,
// Q-GEMS-37).
const attestationsSuffix = ".attestations.json"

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

// matchInfo matches `info/<name>` of a valid name (R-GEMS-002).
func matchInfo(escaped string) (formats.Params, bool) {
	p, ok := decoded(escaped)
	if !ok {
		return nil, false
	}
	name, ok := names.ParseInfoPath(p)
	if !ok {
		return nil, false
	}
	return formats.Params{paramName: name}, true
}

// matchFull matches a path whose full name parse reads at least once (names.ParseGemPath, names.ParseSpecPath): the route's package is
// the first reading's name, the longest; the handler keeps the reading its repository holds.
func matchFull(parse func(string) []names.Full) func(string) (formats.Params, bool) {
	return func(escaped string) (formats.Params, bool) {
		p, ok := decoded(escaped)
		if !ok {
			return nil, false
		}
		fs := parse(p)
		if len(fs) == 0 {
			return nil, false
		}
		return formats.Params{paramName: fs[0].Name, paramFull: fs[0].String()}, true
	}
}

// matchSpecs matches the three specs files (R-GEMS-006).
func matchSpecs(escaped string) (formats.Params, bool) {
	p := strings.TrimPrefix(escaped, "/")
	switch p {
	case fileSpecs, fileLatestSpecs, filePrereleaseSpecs:
		return formats.Params{paramSpecs: p}, true
	}
	return nil, false
}

// matchOwners matches `api/v1/gems/<name>/owners`, `owners.json` and `owners.yaml` of a valid name (R-GEMS-014).
func matchOwners(escaped string) (formats.Params, bool) {
	p, ok := decoded(escaped)
	if !ok {
		return nil, false
	}
	tail, ok := strings.CutPrefix(p, pathPush+"/")
	if !ok {
		return nil, false
	}
	name, rest, ok := strings.Cut(tail, "/")
	if !ok || names.Valid(name) != nil {
		return nil, false
	}
	switch rest {
	case "owners", "owners.json", "owners.yaml":
		return formats.Params{paramName: name}, true
	}
	return nil, false
}

func (f *Format) buildRoutes() []formats.Route {
	const read, deploy = formats.ActionRead, formats.ActionDeploy
	// A push and a yank write to a local repository, through a virtual repository to its deploy target (R-GEMS-021, writeTarget).
	writable := []formats.Class{formats.Local, formats.Virtual}
	gems := []string{"gems/rack-3.2.9.gem", "gems/nokogiri-1.19.7-x86_64-linux-gnu.gem", "gems/Acme_Tools-1.0.0.rc1.gem"}
	specs := []string{"quick/Marshal.4.8/rack-3.2.9.gemspec.rz", "quick/Marshal.4.8/nokogiri-1.19.7-java.gemspec.rz"}
	owners := []string{pathPush + "/rack/owners", pathPush + "/rack/owners.json", pathPush + "/Acme_Tools/owners.yaml"}
	routes := []formats.Route{
		{
			Name: routeVersions, Method: http.MethodGet, Template: "/" + pathVersions, Action: read, Kind: formats.Computed,
			Examples: []string{pathVersions}, Handler: f.handleVersions,
		},
		{
			Name: routeInfo, Method: http.MethodGet, Template: "/info/{name}", Action: read, Kind: formats.Computed,
			Examples: []string{"info/rack", "info/Acme_Tools", "info/acme-tools"}, Match: matchInfo, PackageParam: paramName,
			Handler: f.handleInfo,
		},
		{
			Name: routeNames, Method: http.MethodGet, Template: "/" + pathNames, Action: read, Kind: formats.Computed,
			Examples: []string{pathNames}, Handler: f.handleNames,
		},
		{
			Name: routeGem, Method: http.MethodGet, Template: "/gems/{full}.gem", Action: read, Kind: formats.Download,
			Examples: gems, Match: matchFull(names.ParseGemPath), PackageParam: paramName, Handler: f.handleGem,
		},
		{
			Name: routeSpec, Method: http.MethodGet, Template: "/quick/Marshal.4.8/{full}.gemspec.rz", Action: read, Kind: formats.Computed,
			Examples: specs, Match: matchFull(names.ParseSpecPath), PackageParam: paramName, Handler: f.handleSpec,
		},
		{
			Name: routeSpecs, Method: http.MethodGet, Template: "/{specs}.4.8.gz", Action: read, Kind: formats.Computed,
			Examples: []string{fileSpecs, fileLatestSpecs, filePrereleaseSpecs}, Match: matchSpecs, Handler: f.handleSpecs,
		},
		{
			Name: routePush, Method: http.MethodPost, Template: "/" + pathPush, Action: deploy, Kind: formats.Upload,
			Classes: writable, Examples: []string{pathPush}, Handler: f.handlePush,
		},
		{
			Name: routeYank, Method: http.MethodDelete, Template: "/" + pathYank, Action: deploy, Kind: formats.Admin,
			Classes: writable, Examples: []string{pathYank}, Handler: f.handleYank,
		},
		// Signin and the owners change nothing and answer every reader where to go instead (R-GEMS-014, Q-GEMS-13), so their action is
		// read; a POST and a DELETE are of the kind Admin, which a Bastion refuses as a write without reading the body.
		{
			Name: routeSignin, Method: http.MethodPost, Template: "/" + pathSignin, Action: read, Kind: formats.Admin,
			Examples: []string{pathSignin}, Handler: f.handleSignin,
		},
		{
			Name: routeOwners, Method: http.MethodGet, Template: "/" + pathPush + "/{name}/owners", Action: read, Kind: formats.Computed,
			Examples: owners, Match: matchOwners, PackageParam: paramName, Handler: f.handleOwners,
		},
		{
			Name: routeOwnersAdd, Method: http.MethodPost, Template: "/" + pathPush + "/{name}/owners", Action: read, Kind: formats.Admin,
			Examples: owners, Match: matchOwners, PackageParam: paramName, Handler: f.handleOwners,
		},
		{
			Name: routeOwnersRemove, Method: http.MethodDelete, Template: "/" + pathPush + "/{name}/owners", Action: read, Kind: formats.Admin,
			Examples: owners, Match: matchOwners, PackageParam: paramName, Handler: f.handleOwners,
		},
	}
	// gem sends GEM_HOST_API_KEY verbatim, without a scheme, on the push, the yank, the signin and the owners (R-GEMS-008).
	for i := range routes {
		switch routes[i].Name {
		case routePush, routeYank, routeSignin, routeOwners, routeOwnersAdd, routeOwnersRemove:
			routes[i].AuthScheme = formats.AuthSchemeBare
		}
	}
	return routes
}

// Classify says how a path behaves (R-GEMS-002): a .gem and the attestations kept beside it are content of their version, which never
// changes (R-GEMS-010); a version's .rz is rendered from the kept specification on a local and kept once fetched on a remote, a file of
// no version either way; info/<name> is the gem's document; versions, names and the specs files are documents of many names, each
// caller's as far as it reads them. Any other path names no stored file.
func (f *Format) Classify(p formats.Path) formats.PathInfo {
	if p.Folder {
		return formats.PathInfo{Kind: formats.PathMetadata}
	}
	if fs := names.ParseGemPath(p.Path); len(fs) > 0 {
		return formats.PathInfo{Kind: formats.Content, Package: fs[0].Name, Version: fs[0].Version.String()}
	}
	if gem, ok := strings.CutSuffix(p.Path, attestationsSuffix); ok {
		if fs := names.ParseGemPath(gem); len(fs) > 0 {
			return formats.PathInfo{Kind: formats.Content, Package: fs[0].Name, Version: fs[0].Version.String()}
		}
	}
	if fs := names.ParseSpecPath(p.Path); len(fs) > 0 {
		return formats.PathInfo{Kind: formats.PathComputed, Package: fs[0].Name, Version: fs[0].Version.String()}
	}
	if name, ok := names.ParseInfoPath(p.Path); ok {
		return formats.PathInfo{Kind: formats.PathMetadata, Package: name}
	}
	switch p.Path {
	case pathVersions, pathNames, fileSpecs, fileLatestSpecs, filePrereleaseSpecs:
		return formats.PathInfo{Kind: formats.PathMetadata, NameFiltered: true}
	}
	return formats.PathInfo{Kind: formats.PathMetadata}
}

// PackageDocumentPath is the info file of a name (R-GEMS-005): the gem's document, the path a decision on the gem as a whole is made on.
func (f *Format) PackageDocumentPath(name string) (formats.Path, bool) {
	if names.Valid(name) != nil {
		return formats.Path{}, false
	}
	return formats.Path{Path: names.InfoPath(name)}, true
}

// notFound is the 404 of a gem or a file the repository does not hold, or that the caller may not read.
func notFound(what string) error { return errs.NotFoundBecause("the repository holds no " + what) }
