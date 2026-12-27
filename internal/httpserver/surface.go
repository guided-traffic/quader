package httpserver

import (
	"fmt"
	"slices"
	"strings"

	"github.com/guided-traffic/quader/internal/config"
)

// FamilyOther is the family of a route that belongs to no surface family: the
// test fixtures. Only the default endpoint registers it.
const FamilyOther = "other"

// ScanPrefix is the path of the routes the scan listener of packages serves beside the
// registry's (malware-scanning.md R-MAL-006, R-ARCH-037). They belong to the family
// packages, the listener's surface; no other endpoint registers them, so a client
// listener answers them like any unknown path.
const ScanPrefix = "/scan"

// scimPrefix is the path of the SCIM routes (R-AUTH-039), a family of its own: an endpoint can serve the identity provider's user sync
// and nothing else of the management API (Q-EP-18010).
const scimPrefix = "/api/v1/scim"

// FamilyOf classifies a ServeMux pattern into the route families of R-EP-005:
//
//	ui           /ui/…, /docs/…, GET /{$}, /auth/…
//	ci_exchange  POST /api/v1/auth/oidc/token, the npm trusted-publishing
//	             exchange (R-NPM-022) at the host root or below a registry URL and
//	             ovsx's below a VS Code extension repository (R-VSX-027)
//	scim         /api/v1/scim/…, the identity provider's user sync (R-AUTH-039)
//	api          /api/v1/… except those two
//	packages     /api/<format>/<projectKey>/<repoKey>/…, /v2/…, /.well-known/…,
//	             /scan/… (the malware scanning's routes, which only the scan listener registers)
//	files        /files/…
//
// Anything else is FamilyOther. An exchange below a registry URL is the one route of two families: the endpoint's configured
// surface admits it by ci_exchange, and the role that serves packages, whose prefix it lies in, answers it ([Endpoint.servesPath],
// Q-HA-72 (b)).
func FamilyOf(pattern string) string {
	if pattern == RootPattern {
		return config.SurfaceUI
	}
	return familyOfPath(PatternPath(pattern))
}

// familyOfPath is FamilyOf for a path without method and host. A request path
// goes through it as it is: unlike a pattern it may contain spaces.
func familyOfPath(path string) string {
	switch {
	case path == "/ui" || strings.HasPrefix(path, "/ui/"),
		path == "/docs" || strings.HasPrefix(path, "/docs/"),
		path == "/auth" || strings.HasPrefix(path, "/auth/"):
		return config.SurfaceUI
	case path == "/api/v1/auth/oidc/token", npmExchange(path), vsxExchange(path):
		return config.SurfaceCIExchange
	case path == scimPrefix || strings.HasPrefix(path, scimPrefix+"/"):
		return config.SurfaceSCIM
	case path == "/api/v1" || strings.HasPrefix(path, "/api/v1/"):
		return config.SurfaceAPI
	case strings.HasPrefix(path, "/api/"):
		return config.SurfacePackages
	case path == "/files" || strings.HasPrefix(path, "/files/"):
		return config.SurfaceFiles
	case path == ReservedOCIPrefix || strings.HasPrefix(path, ReservedOCIPrefix+"/"),
		path == ReservedWellKnownPrefix || strings.HasPrefix(path, ReservedWellKnownPrefix+"/"),
		path == ScanPrefix || strings.HasPrefix(path, ScanPrefix+"/"):
		return config.SurfacePackages
	}
	return FamilyOther
}

// servesPattern reports whether the endpoint registers the pattern.
func (e *Endpoint) servesPattern(pattern string) bool {
	if pattern == CatchAllPattern {
		return true
	}
	if exchangeBelowRegistry(PatternPath(pattern)) {
		return e.servesExchangeBelowRegistry()
	}
	f := FamilyOf(pattern)
	if f == FamilyOther {
		return e.IsDefault()
	}
	return e.Serves(f)
}

// exchangeBelowRegistry reports whether a path is a trusted-publishing exchange below a registry URL: npm's,
// /api/npm/<projectKey>/<repoKey>/-/npm/v1/oidc/… (R-NPM-022), or ovsx's,
// /api/vsx/<projectKey>/<repoKey>/api/-/trusted-publishing/token (R-VSX-027).
func exchangeBelowRegistry(path string) bool {
	return strings.HasPrefix(path, "/api/") && npmExchange(path) || vsxExchange(path)
}

// npmExchange reports whether a path, or a pattern's path, is npm's trusted-publishing exchange at one of its two places: the host
// root and right below a repository of /api/npm/. A path that only holds the text, a file's say, is none: it belongs to its own
// route's family (Q-ARCH-1570). It counts segments and does not ask qname.ParseAddress, which refuses a pattern's placeholders.
func npmExchange(path string) bool {
	const marker = "-/npm/v1/oidc/"
	rest, ok := strings.CutPrefix(path, "/api/npm/")
	if !ok {
		return strings.HasPrefix(path, "/"+marker)
	}
	project, rest, _ := strings.Cut(rest, "/")
	repo, rest, _ := strings.Cut(rest, "/")
	return project != "" && repo != "" && strings.HasPrefix(rest, marker)
}

// vsxExchange reports whether a path, or a pattern's path, is ovsx's trusted-publishing exchange: the path
// api/-/trusted-publishing/token right below a repository of /api/vsx/ (formats/vsx.md Q-VSX-105).
func vsxExchange(path string) bool {
	rest, ok := strings.CutPrefix(path, "/api/vsx/")
	if !ok {
		return false
	}
	repo, ok := strings.CutSuffix(rest, "/api/-/trusted-publishing/token")
	return ok && strings.Count(repo, "/") == 1 && !strings.HasPrefix(repo, "/") && !strings.HasSuffix(repo, "/")
}

// servesExchangeBelowRegistry is the rule of the exchange below a registry URL (Q-HA-72 (b)): the endpoint's configured surface
// holds ci_exchange, so an operator still switches the exchange off per endpoint, and the process serves packages, the role whose
// /api prefix the edge sends the path to. The role packages answers it, api does not, web and all do.
func (e *Endpoint) servesExchangeBelowRegistry() bool {
	return e != nil && slices.Contains(e.configured, config.SurfaceCIExchange) && e.Serves(config.SurfacePackages)
}

// servesPath reports whether the endpoint serves the family a request path
// belongs to. A path of a family outside the surface is answered like any
// unknown path (R-EP-005).
func (e *Endpoint) servesPath(path string) bool {
	if exchangeBelowRegistry(path) {
		return e.servesExchangeBelowRegistry()
	}
	switch f := familyOfPath(path); f {
	case FamilyOther:
		return true // the router has nothing for it unless the default endpoint registered it
	default:
		return e.Serves(f)
	}
}

// ServesRequest reports whether the endpoint, as the process's role narrowed it, serves the route family of a request path
// (R-EP-005, Q-ARCH-298). A path that belongs to no family is served in this sense: the router decides it. Besides the
// families of [FamilyOf], the bare host root belongs to ui (GET /{$}) and npm's web login start at the host root
// (/-/v1/login) to packages. Every stage with a path rule asks it (Q-ARCH-302, Q-ARCH-306), and so does the endpoint's router
// before it runs a handler, so a stage and a handler never disagree about a path (Q-ARCH-1570).
func (e *Endpoint) ServesRequest(path string) bool {
	switch path {
	case "/":
		return e.Serves(config.SurfaceUI)
	case "/-/v1/login":
		return e.Serves(config.SurfacePackages)
	}
	return e.servesPath(path)
}

// CheckSurface returns the patterns among the registered ones that the
// endpoint's surface does not allow (R-EP-005). The router drops such patterns
// itself; the check is the independent proof the route-table test runs over
// every endpoint, and it fails on a route registered around the router.
func CheckSurface(patterns []string, e *Endpoint) []string {
	var out []string
	for _, p := range patterns {
		if p == RootPattern {
			if !e.Serves(config.SurfaceUI) {
				out = append(out, fmt.Sprintf("endpoint %s: %q belongs to ui, which its surface does not hold", e.Name(), p))
			}
			continue
		}
		if !e.servesPattern(p) {
			out = append(out, fmt.Sprintf("endpoint %s: %q belongs to %s, which its surface does not hold", e.Name(), p, FamilyOf(p)))
		}
	}
	return out
}
