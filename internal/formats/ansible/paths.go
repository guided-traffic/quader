package ansible

import (
	"encoding/json"
	"net/http"
	"strings"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/ansible/collection"
	"github.com/guided-traffic/quader/internal/formats/ansible/version"
	"github.com/guided-traffic/quader/internal/formats/catalog"
	"github.com/guided-traffic/quader/internal/formats/membertag"
)

// Two kinds of path meet in this format and must not be mixed up.
//
// A protocol path is what a client requests below /api/ansible/<projectKey>/<repoKey>/: "v3/collections/acme/tools/versions/1.0.0/".
// Routes match protocol paths (match.go).
//
// A canonical path is where the item lives in the repository, the path of /files/<projectKey>/<repoKey>/ and of the remote cache:
// "collections/acme/tools/acme-tools-1.0.0.tar.gz" (R-ANS-002). Classify, PackageDocumentPath and the helpers below
// speak canonical paths.

// The directories and files of the canonical layout (R-ANS-002).
const (
	dirCollections = "collections"
	dirRoles       = "roles"
	// RootDocument is the stored discovery document of a remote's upstream (R-ANS-016).
	RootDocument = "api-root.json"
	// CollectionDocument, VersionsDocument and the "<version>.json" documents are the stored documents of a collection.
	CollectionDocument = "collection.json"
	VersionsDocument   = "versions.json"
	jsonSuffix         = ".json"
	// dirDocs is the directory below a collection that holds the stored docs-blob documents of its versions (R-ANS-035).
	dirDocs = "docs"
)

// The bounds of a role's id (R-ANS-020): the digits of the number, and the whole with the member tags before it, which leaves room for three.
const (
	maxRoleIDDigits = 12
	maxRoleID       = 64
)

// roleIDPattern is a role's id as a regular expression, for the places that find one in a text; roleIDOK decides whether a text is one.
const roleIDPattern = `(?:[0-9a-f]{16}-){0,3}[0-9]{1,12}`

// CollectionDir is the canonical directory of a collection, "collections/<ns>/<name>".
func CollectionDir(namespace, name string) string {
	return dirCollections + "/" + namespace + "/" + name
}

// ArtifactPath is the canonical path of the archive of a version, "collections/<ns>/<name>/<ns>-<name>-<version>.tar.gz".
func ArtifactPath(namespace, name, ver string) string {
	return CollectionDir(namespace, name) + "/" + collection.FileName(namespace, name, ver)
}

// CollectionDocumentPath is the canonical path of the collection document of a collection.
func CollectionDocumentPath(namespace, name string) string {
	return CollectionDir(namespace, name) + "/" + CollectionDocument
}

// VersionsDocumentPath is the canonical path of the stored version-list page of a collection (the variant is "offset=<n>").
func VersionsDocumentPath(namespace, name string) string {
	return CollectionDir(namespace, name) + "/" + VersionsDocument
}

// VersionDocumentPath is the canonical path of the document of one version.
func VersionDocumentPath(namespace, name, ver string) string {
	return CollectionDir(namespace, name) + "/" + ver + jsonSuffix
}

// DocsDocumentPath is the canonical path of the stored docs-blob document of one version of a remote's upstream (R-ANS-035),
// "collections/<ns>/<name>/docs/<version>.json".
func DocsDocumentPath(namespace, name, ver string) string {
	return CollectionDir(namespace, name) + "/" + dirDocs + "/" + ver + jsonSuffix
}

// PackageDocumentPath implements the contract: the canonical path of the document that stands for a normalized package name
// upstream, the collection document (R-REPO-029, R-REPO-048). ok is false for a string that is no collection name.
func (f *Format) PackageDocumentPath(name string) (formats.Path, bool) {
	if id, ok := strings.CutPrefix(name, RolePrefix); ok && roleIDOK(id) {
		return formats.Path{Path: RoleVersionsDocumentPath(id)}, true
	}
	ns, n, ok := collection.SplitName(name)
	if !ok {
		return formats.Path{}, false
	}
	return formats.Path{Path: CollectionDocumentPath(ns, n)}, true
}

// PackageDocumentRewrite implements formats.DocumentRewriter: PackageDocumentPath for the names a repository stores, a role's
// "role/<id>" and a collection's "<namespace>.<name>".
func (f *Format) PackageDocumentRewrite() []catalog.Rewrite {
	return []catalog.Rewrite{
		{Pattern: `(?s)^role/(` + roleIDPattern + `)$`, Replacement: dirRoles + `/\1/` + roleVersionsDocument},
		{Pattern: `(?s)^([a-z0-9_]+)\.([a-z0-9_]+)$`, Replacement: dirCollections + `/\1/\2/` + CollectionDocument},
	}
}

// Classify is the request descriptor of R-REPO-003 for a canonical path (R-ANS-002). A path it cannot classify is metadata, which
// costs a refetch and never freezes a package list: a name or a version that does not parse is metadata of no version. A remote's
// API root, its role lookup and its role search name no package and are served each caller filtered to the roles it may read, the root
// naming none (NameFiltered, Q-ANS-168): a caller whose grants name roles or collections uses them, as the client must to install one.
func (f *Format) Classify(p formats.Path) formats.PathInfo {
	switch p.Path {
	case "":
		return formats.PathInfo{Kind: formats.PathComputed}
	case RootDocument, RoleLookupDocument, roleSearchPath:
		return formats.PathInfo{Kind: formats.PathMetadata, NameFiltered: true}
	}
	segs := strings.Split(p.Path, "/")
	switch segs[0] {
	case dirCollections:
		return classifyCollection(segs[1:])
	case dirRoles:
		return classifyRole(segs[1:])
	}
	return formats.PathInfo{Kind: formats.PathMetadata}
}

// classifyCollection classifies a path below "collections/": [<ns> [<name> [<file>]]].
func classifyCollection(rest []string) formats.PathInfo {
	meta := formats.PathInfo{Kind: formats.PathMetadata}
	if len(rest) < 2 {
		return meta
	}
	ns, name := rest[0], rest[1]
	if !collection.ValidPart(ns) || !collection.ValidPart(name) {
		return meta
	}
	meta.Package = ns + "." + name
	if len(rest) == 4 && rest[2] == dirDocs {
		// The docs-blob document of a version: metadata of the package and the version, never an artifact (R-ANS-035).
		if v, ok := strings.CutSuffix(rest[3], jsonSuffix); ok && version.Valid(v) {
			meta.Version = v
		}
		return meta
	}
	if len(rest) != 3 {
		return meta
	}
	file := rest[2]
	if _, ok := strings.CutSuffix(file, collection.ArchiveSuffix); ok {
		fns, fname, ver, ok := collection.ParseFileName(file)
		if !ok || fns != ns || fname != name || !version.Valid(ver) {
			return meta
		}
		return formats.PathInfo{Kind: formats.Content, Package: meta.Package, Version: ver}
	}
	if v, ok := strings.CutSuffix(file, jsonSuffix); ok && file != CollectionDocument && file != VersionsDocument && version.Valid(v) {
		meta.Version = v
	}
	return meta
}

// RolePrefix is the first segment of the package name a role has: "role/<id>" (Q-ANS-36). No collection can have it, because a
// collection name has no slash.
const RolePrefix = "role/"

// RolePackage is the package name of the role with the upstream's id.
func RolePackage(id string) string { return RolePrefix + id }

// RoleLookupDocument is the canonical path of the stored role lookup (variant "owner=<o>&name=<n>"); the version pages of a role are
// roles/<id>/versions.json (variant "page=<n>") and its archives roles/<id>/<ref>.tar.gz (R-ANS-020).
const (
	RoleLookupDocument   = dirRoles + "/lookup" + jsonSuffix
	roleVersionsDocument = "versions" + jsonSuffix
	roleDocumentFile     = "role" + jsonSuffix
)

// RoleDocumentPath is the canonical path of the stored document of a role, roles/<id>/role.json (variant "doc"), which names its owner and
// name (Q-ANS-30180).
func RoleDocumentPath(id string) string { return dirRoles + "/" + id + "/" + roleDocumentFile }

// RoleVersionsDocumentPath is the canonical path of the stored version-list page of a role.
func RoleVersionsDocumentPath(id string) string {
	return dirRoles + "/" + id + "/" + roleVersionsDocument
}

// RoleArchivePath is the canonical path of the archive of a role version.
func RoleArchivePath(id, ref string) string {
	return dirRoles + "/" + id + "/" + ref + collection.ArchiveSuffix
}

// classifyRole classifies a path below "roles/" (R-ANS-020, Q-ANS-36). The lookup document names no role. The version documents and
// the archive of the role with the upstream's id belong to the package "role/<id>", which no collection can have: the core's name
// machinery takes it (names.go), so the URL map, the include and exclude patterns and the grants decide a role like any package. A
// role has no version a grant could name, so the paths carry none.
func classifyRole(rest []string) formats.PathInfo {
	meta := formats.PathInfo{Kind: formats.PathMetadata}
	if len(rest) != 2 || !roleIDOK(rest[0]) {
		return meta
	}
	meta.Package = RolePackage(rest[0])
	ref, isArchive := strings.CutSuffix(rest[1], collection.ArchiveSuffix)
	if isArchive && roleRefOK(ref) {
		return formats.PathInfo{Kind: formats.Content, Package: meta.Package}
	}
	return meta
}

// roleRefOK reports whether s is the name of a role version, the grammar [A-Za-z0-9._+-]{1,128} (R-ANS-020).
func roleRefOK(s string) bool {
	if s == "" || len(s) > 128 {
		return false
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch {
		case c >= 'a' && c <= 'z', c >= 'A' && c <= 'Z', c >= '0' && c <= '9', c == '.', c == '_', c == '+', c == '-':
		default:
			return false
		}
	}
	return true
}

// roleIDOK reports whether s is a role's id as the upstream writes it (Q-ANS-41580): a number, one to 12 decimal digits, the first not 0; or,
// where the upstream is a virtual repository of another Quader, that repository's text, the number behind the tag of its member
// ("<member tag>-<number>", virtual_roles.go), one tag for every virtual repository the role came through. Each has one spelling, so that a
// role has one name to the patterns, the rules and the grants.
func roleIDOK(s string) bool {
	if len(s) > maxRoleID {
		return false
	}
	for {
		tag, rest, tagged := strings.Cut(s, "-")
		if !tagged {
			break
		}
		if !membertag.Valid(tag) {
			return false
		}
		s = rest
	}
	if s == "" || len(s) > maxRoleIDDigits || s[0] == '0' {
		return false
	}
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return true
}

// upstreamRoleID is the id of a role in an upstream's document, which names it as a number or as a string; "" for anything that is no id
// (roleIDOK).
type upstreamRoleID string

// UnmarshalJSON implements json.Unmarshaler.
func (x *upstreamRoleID) UnmarshalJSON(b []byte) error {
	s := string(b)
	if strings.HasPrefix(s, `"`) {
		if err := json.Unmarshal(b, &s); err != nil {
			return err
		}
	}
	if !roleIDOK(s) {
		s = ""
	}
	*x = upstreamRoleID(s)
	return nil
}

// roleIDIn reads the id of a role from the member of its document, "" where the role cannot be addressed by it.
func roleIDIn(raw json.RawMessage) string {
	var id upstreamRoleID
	if json.Unmarshal(raw, &id) != nil {
		return ""
	}
	return string(id)
}

// StoredPath implements formats.StoredPather: the canonical path of the stored thing the read route of a protocol path addresses
// (CanonicalPath), through the route the format matches it to, with the namespace and the name folded to lower case as every class's
// handler folds them; ok is false for a path of no read route and for one that addresses no stored path of a single collection.
func (f *Format) StoredPath(escaped string) (string, bool) {
	r, params, err := f.Match(http.MethodGet, escaped)
	if err != nil {
		return "", false
	}
	for _, k := range []string{paramNamespace, paramName} {
		if v, ok := params[k]; ok {
			params[k] = strings.ToLower(v)
		}
	}
	return CanonicalPath(r.Name, params)
}

// CanonicalPath returns the canonical path of the stored thing a matched read route addresses: the collection document, the version
// list's stored page document, the version document, the docs-blob document of a version or the archive. ok is false for a route that addresses no stored path of a
// single collection (the root, an import task, the publish, the role routes). Params are the decoded and normalized parameters of
// the match.
func CanonicalPath(route string, p formats.Params) (string, bool) {
	switch route {
	case routeCollection, routeChangeTask:
		return CollectionDocumentPath(p[paramNamespace], p[paramName]), true
	case routeVersions:
		return VersionsDocumentPath(p[paramNamespace], p[paramName]), true
	case routeVersion:
		return VersionDocumentPath(p[paramNamespace], p[paramName], p[paramVersion]), true
	case routeDocs:
		return DocsDocumentPath(p[paramNamespace], p[paramName], p[paramVersion]), true
	case routeArtifact:
		ns, name, ver, ok := collection.ParseFileName(p[paramFile])
		if !ok {
			return "", false
		}
		return ArtifactPath(ns, name, ver), true
	case routeRoleVersions:
		return RoleVersionsDocumentPath(p[paramID]), true
	case routeRoleArchive:
		ref, ok := strings.CutSuffix(p[paramFile], collection.ArchiveSuffix)
		if !ok {
			return "", false
		}
		return RoleArchivePath(p[paramID], ref), true
	}
	return "", false
}
