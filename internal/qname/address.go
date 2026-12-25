package qname

import (
	"net/url"
	"strings"
)

// Family is the path family of an address.
type Family string

// The families that address a repository: the protocol routes /api/<format>/<project>/<key>,
// the raw-file routes /files/<project>/<key> and the UI's content route of the management API.
const (
	FamilyAPI   Family = "api"
	FamilyFiles Family = "files"
	// FamilyContent is the content route of the management API,
	// /api/v1/projects/<project>/repositories/<key>/content/<rest>, which serves the raw files of a repository to the UI.
	FamilyContent Family = "content"
	// FamilyRegistry is the registry root, /v2/<project>/<key>/<rest> (R-OCI-003), read by [ParseRegistryAddress].
	FamilyRegistry Family = "registry"
)

// ParseRegistryAddress reads the repository of a path below the registry root, /v2/<project>/<key>/<rest>, with the rules of
// [ParseAddress]: a "%" in the project or the key is no name. The core routes /v2/, /v2/_catalog and /v2/_token name no
// repository. It is a parser of its own and not a family of ParseAddress, because the parser's other readers (the Bastion's
// classification, the authentication stage's open routes) do not serve the registry root (Q-LIM-41).
func ParseRegistryAddress(escapedPath string) (Address, bool) {
	tail, ok := strings.CutPrefix(escapedPath, "/v2/")
	if !ok {
		return Address{}, false
	}
	project, tail, ok := strings.Cut(tail, "/")
	if !ok || !ValidProjectKey(project) {
		return Address{}, false
	}
	key, rest, ok := strings.Cut(tail, "/")
	if !ok || !ValidKey(key) {
		return Address{}, false
	}
	return Address{Family: FamilyRegistry, Repo: Repo{Project: project, Key: key}, Rest: rest}, true
}

// ParseProtocolAddress reads the repository of any protocol path (R-LIM-005): /api/<format>/…, /files/… and below /v2/.
func ParseProtocolAddress(escapedPath string) (Address, bool) {
	if a, ok := ParseAddress(escapedPath); ok {
		return a, true
	}
	return ParseRegistryAddress(escapedPath)
}

// Address is a repository address read from a request path.
type Address struct {
	Family Family
	// Format is the format ID of an /api/<format>/… address, empty for /files.
	Format string
	Repo   Repo
	// CacheView is true when the repository segment carried the cache suffix.
	CacheView bool
	// Rest is what follows the repository segment and its slash, still escaped: the
	// path is decoded once, after it was split (R-ARCH-005). Empty when there is none.
	Rest string
}

// DotSegments reports whether Rest has a "." or ".." segment as received. The router
// answers such a path with a redirect, and the Bastion does not serve it (R-BAS-003).
func (a Address) DotSegments() bool {
	for _, seg := range strings.Split(a.Rest, "/") {
		if seg == "." || seg == ".." {
			return true
		}
	}
	return false
}

// ParseAddress is the one parser of protocol and raw-file paths:
//
//	/api/<format>/<project>/<key>[~cache][/<rest>]
//	/files/<project>/<key>[~cache][/<rest>]
//
// The path is the escaped path as received. A segment that names the family, the format,
// the project or the key is refused when it holds a "%", whatever it decodes to: the
// router decodes before it compares, so such a spelling is not one every component
// classifies the same (R-BAS-018). One segment after the format (/api/npm/web) is no
// address, and a "~cache" suffix is read on the repository key only. The format shape
// excludes /api/v1. Whether the project or the repository exists is not asked here.
func ParseAddress(escapedPath string) (Address, bool) {
	tail, ok := strings.CutPrefix(escapedPath, "/")
	if !ok {
		return Address{}, false
	}
	family, tail, _ := strings.Cut(tail, "/")
	var a Address
	switch Family(family) {
	case FamilyAPI:
		var format string
		format, tail, ok = strings.Cut(tail, "/")
		if !ok || !ValidFormat(format) {
			return Address{}, false
		}
		a.Family, a.Format = FamilyAPI, format
	case FamilyFiles:
		a.Family = FamilyFiles
	default:
		return Address{}, false
	}
	project, tail, ok := strings.Cut(tail, "/")
	if !ok || !ValidProjectKey(project) {
		return Address{}, false
	}
	seg, rest, _ := strings.Cut(tail, "/")
	key, cache := strings.CutSuffix(seg, CacheSuffix)
	if !ValidKey(key) {
		return Address{}, false
	}
	a.Repo = Repo{Project: project, Key: key}
	a.CacheView = cache
	a.Rest = rest
	return a, true
}

// The frame of the content route's address.
const (
	contentPrefix       = "/api/v1/projects/"
	repositoriesSegment = "/repositories/"
	contentSegment      = "/content/"
)

// ParseContentAddress is the parser of the content route of the management API:
//
//	/api/v1/projects/<project>/repositories/<key>/content/<rest>
//
// The path is the escaped path as received, and the rules are those of [ParseAddress]: a project or key that holds a "%"
// is no name, and the key carries no cache suffix (the content route has no cache view). Rest stays escaped and is empty
// for the repository root. The result has [FamilyContent].
func ParseContentAddress(escapedPath string) (Address, bool) {
	tail, ok := strings.CutPrefix(escapedPath, contentPrefix)
	if !ok {
		return Address{}, false
	}
	project, tail, ok := strings.Cut(tail, repositoriesSegment)
	if !ok {
		return Address{}, false
	}
	key, rest, ok := strings.Cut(tail, contentSegment)
	if !ok {
		return Address{}, false
	}
	name := Repo{Project: project, Key: key}
	if !name.Valid() {
		return Address{}, false
	}
	return Address{Family: FamilyContent, Repo: name, Rest: rest}, true
}

// ProtocolBase renders a protocol base path template of a format ("/api/npm/{project}/{key}/",
// "/files/{project}/{key}/") for a repository. The values are escaped as one path
// segment each, so a slash never joins them.
func ProtocolBase(tmpl string, r Repo) string {
	return strings.NewReplacer("{project}", url.PathEscape(r.Project), "{key}", url.PathEscape(r.Key)).Replace(tmpl)
}

// ProtocolRepo reads the repository out of the escaped path of a URL that is [ProtocolBase] of the template, with or without its last
// slash.
func ProtocolRepo(tmpl, escapedPath string) (Repo, bool) {
	prefix, _, ok := strings.Cut(tmpl, "{project}")
	if !ok {
		return Repo{}, false
	}
	tail, ok := strings.CutPrefix(escapedPath, prefix)
	if !ok {
		return Repo{}, false
	}
	r, err := ParseRepo(strings.TrimSuffix(tail, "/"))
	return r, err == nil
}

// FilesProtocol is the protocol base path template of the raw files ("/files/{project}/{key}/"): the protocol of a format whose
// clients read and write a repository's files by their paths (generic). A virtual repository of such a format takes members of
// every format (repositories-and-proxy.md Q-REPO-543).
const FilesProtocol = "/files/{project}/{key}/"

// FilesBase is the base path of the raw files of a repository, "/files/<project>/<key>/".
func FilesBase(r Repo) string { return ProtocolBase(FilesProtocol, r) }

// UIMount is the path the web interface is served below (webui.MountPath).
const UIMount = "/ui/"

// Page is the address of a screen of the web interface, "<ui>/ui/<route>" (endpoints.md R-EP-005, Q-EP-111): every link Quader hands a
// client or a person to a screen is built here, on the origin ui of the web interface the request resolved
// (httpserver.RequestInfo.UIBaseURL), a format's through its link builder's Page. route is the screen's address below a locale, its
// segments escaped by the caller; /ui/<route> redirects to the reader's locale. An empty ui gives the path alone.
func Page(ui, route string) string {
	return strings.TrimSuffix(ui, "/") + UIMount + route
}
