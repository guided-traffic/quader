package hex

import (
	"net/url"
	"strings"

	"github.com/guided-traffic/quader/internal/formats/hex/hexver"
)

// The fixed paths of a Hex repository below <repo>/ (R-HEX-002).
const (
	pathNames     = "names"
	pathVersions  = "versions"
	pathPublicKey = "public_key"
	pathInstalls  = "installs/hex-1.x.csv"
	pathUsersMe   = "api/users/me"

	dirPackages = "packages/"
	dirTarballs = "tarballs/"
	dirDocs     = "docs/"
	dirAPI      = "api/"

	extTarball = ".tar"
	extDocs    = ".tar.gz"

	// repoName is the name every resource gives the repository and the one the API's path of a package names (Q-HEX-6).
	repoName = "hexpm"
)

// pathKind is what a path below <repo>/ names.
type pathKind int

const (
	kindNone pathKind = iota
	kindNames
	kindVersions
	kindPackage
	kindTarball
	kindDocs
	kindPublicKey
	kindInstalls
	kindAPIReleases    // api/packages/<name>/releases
	kindAPIRelease     // api/packages/<name>/releases/<version>
	kindAPIRetire      // api/packages/<name>/releases/<version>/retire
	kindAPIReleaseDocs // api/packages/<name>/releases/<version>/docs
	kindAPIPackage     // api/packages/<name> and api/repos/hexpm/packages/<name>
	kindAPIMe          // api/users/me
)

// location is a parsed path: its kind and the package and version it names.
type location struct {
	kind          pathKind
	name, version string
}

// TarballPath is the path of a release's tarball (R-HEX-002).
func TarballPath(name, version string) string { return dirTarballs + name + "-" + version + extTarball }

// DocsPath is the path of a release's documentation (R-HEX-013).
func DocsPath(name, version string) string { return dirDocs + name + "-" + version + extDocs }

// PackagePath is the path of a package's Package resource (R-HEX-004).
func PackagePath(name string) string { return dirPackages + name }

// validName reads a name a route takes: hex.pm's older rule, which every published name meets (Q-HEX-53).
func validName(s string) bool { return hexver.ValidLegacyName(s) == nil }

// validVersion reads a version a route takes: a version Elixir reads. Build metadata passes the route; no release has it (Q-HEX-50).
func validVersion(s string) bool {
	_, err := hexver.Parse(s)
	return err == nil
}

// splitRelease reads <name>-<version>: a name holds no "-", so the first one ends it.
func splitRelease(s string) (name, version string, ok bool) {
	name, version, ok = strings.Cut(s, "-")
	if !ok || !validName(name) || !validVersion(version) {
		return "", "", false
	}
	return name, version, true
}

// parsePath reads a clean, unescaped path below <repo>/ (R-HEX-002). A path outside the grammar is kindNone.
func parsePath(p string) location {
	switch p {
	case pathNames:
		return location{kind: kindNames}
	case pathVersions:
		return location{kind: kindVersions}
	case pathPublicKey:
		return location{kind: kindPublicKey}
	case pathInstalls:
		return location{kind: kindInstalls}
	case pathUsersMe:
		return location{kind: kindAPIMe}
	}
	if rest, ok := strings.CutPrefix(p, dirPackages); ok {
		if validName(rest) {
			return location{kind: kindPackage, name: rest}
		}
		return location{}
	}
	if rest, ok := strings.CutPrefix(p, dirTarballs); ok {
		if base, ok := strings.CutSuffix(rest, extTarball); ok && !strings.Contains(base, "/") {
			if name, v, ok := splitRelease(base); ok {
				return location{kind: kindTarball, name: name, version: v}
			}
		}
		return location{}
	}
	if rest, ok := strings.CutPrefix(p, dirDocs); ok {
		if base, ok := strings.CutSuffix(rest, extDocs); ok && !strings.Contains(base, "/") {
			if name, v, ok := splitRelease(base); ok {
				return location{kind: kindDocs, name: name, version: v}
			}
		}
		return location{}
	}
	if rest, ok := strings.CutPrefix(p, dirAPI); ok {
		return parseAPI(rest)
	}
	return location{}
}

// parseAPI reads a path below <repo>/api/.
func parseAPI(rest string) location {
	if name, ok := strings.CutPrefix(rest, "repos/"+repoName+"/packages/"); ok {
		if validName(name) {
			return location{kind: kindAPIPackage, name: name}
		}
		return location{}
	}
	tail, ok := strings.CutPrefix(rest, "packages/")
	if !ok {
		return location{}
	}
	parts := strings.Split(tail, "/")
	// A publish takes any name, so that a name Hex refuses hears why (422, R-HEX-010); every other route reads a valid one.
	if len(parts) == 2 && parts[1] == "releases" && parts[0] != "" && len(parts[0]) <= 255 {
		return location{kind: kindAPIReleases, name: parts[0]}
	}
	if !validName(parts[0]) {
		return location{}
	}
	l := location{name: parts[0]}
	switch {
	case len(parts) == 1:
		l.kind = kindAPIPackage
	case parts[1] != "releases" || len(parts) < 3 || len(parts) > 4 || !validVersion(parts[2]):
		return location{}
	case len(parts) == 3:
		l.kind, l.version = kindAPIRelease, parts[2]
	case parts[3] == "retire":
		l.kind, l.version = kindAPIRetire, parts[2]
	case parts[3] == "docs":
		l.kind, l.version = kindAPIReleaseDocs, parts[2]
	default:
		return location{}
	}
	return l
}

// decoded unescapes the escaped repository-relative path the router hands a matcher, segment by segment. A segment that does not
// unescape, or that holds a "/" of its own, matches nothing: no Hex path escapes a separator.
func decoded(escaped string) (string, bool) {
	parts := strings.Split(strings.TrimPrefix(escaped, "/"), "/")
	for i, s := range parts {
		d, err := url.PathUnescape(s)
		if err != nil || strings.Contains(d, "/") {
			return "", false
		}
		parts[i] = d
	}
	return strings.Join(parts, "/"), true
}

// underAPI reports a path below <repo>/api/, whose answers are Erlang terms (R-HEX-008).
func underAPI(p string) bool { return strings.HasPrefix(p, dirAPI) }
