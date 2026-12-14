package engine

import (
	"strings"

	"github.com/guided-traffic/quader/internal/bastion/iface"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/qname"
)

// family is the path family of a request (INV-6, R-BAS-018 step 3). The Bastion knows families, not formats: what is
// particular to a format reaches it as the main installation's marking or as the format's facts in the handshake
// (R-BAS-050, R-BAS-057).
type family int

const (
	// familyAPI is /api/<format>/<projectKey>/<repoKey>/….
	familyAPI family = iota
	// familyFiles is /files/<projectKey>/<repoKey>/….
	familyFiles
	// familyRegistry is the registry root /v2/… at the host root of server.base_url (R-BAS-051, Q-BAS-165): its core
	// routes, /v2/<projectKey>/<repoKey>/…, and on a host bound to a repository whose format has the bound prefix /v2/ every
	// other path below /v2/, as that repository of that format (R-BAS-057, Q-BAS-563).
	familyRegistry
	// familyLink is the link route /files/-/<link>/<name> (R-BAS-139, storage.md R-STOR-113): the link in the path is the
	// request's one credential and names neither project nor repository, which the main installation's marking names.
	familyLink
	// familyBound is a path the bound repository's format declares below /.well-known/ (endpoints.md R-EP-006): on a bound host
	// the path itself is a read of that repository (R-BAS-057, Q-BAS-563), answered in the format's shape.
	familyBound
)

// The core routes of the registry root (R-BAS-051): they name no repository.
const (
	coreVersion = "version" // /v2 and /v2/, the version check
	coreToken   = "token"   // /v2/_token, the main installation's token service
	coreCatalog = "catalog" // /v2/_catalog
)

// registryPrefix is the registry root's family below the host root (R-OCI-001).
const registryPrefix = "/v2/"

// belowRegistryRoot reports whether an escaped path lies below the registry root: /v2 or below /v2/.
func belowRegistryRoot(p string) bool { return p == "/v2" || strings.HasPrefix(p, registryPrefix) }

// coreRoute names the core route of a path below the registry root, "" for every other path.
func coreRoute(p string) string {
	switch p {
	case "/v2", "/v2/":
		return coreVersion
	case "/v2/_token":
		return coreToken
	case "/v2/_catalog":
		return coreCatalog
	}
	return ""
}

// pathClass is what the classification read of a path.
type pathClass struct {
	fam          family
	core         string
	format, repo string
	facts        iface.HandshakeFormat
}

// classify reads the family, the format, the repository and the format's facts of an escaped path (R-BAS-018 step 3).
// ok is false for a path the Bastion does not serve: below /v2/ that is a path that names no repository, and the whole
// family while the handshake's table names no format with the registry root and the host is not bound to a format with /v2/.
func (e *engine) classify(p string) (pathClass, bool) {
	st := e.d.Link.State()
	b := binding{repo: st.BoundRepository}
	if b.repo != "" {
		b.facts = st.Formats.Lookup(st.BoundFormat)
	}
	if belowRegistryRoot(p) {
		return classifyRegistry(p, st.Handshaken, st.Formats, b)
	}
	if c, ok := classifyBound(p, b); ok {
		return c, true
	}
	if strings.HasPrefix(p, iface.LinkPrefix) {
		// Every path below /files/-/ is the link route, a malformed one too: the main installation answers it with the route's one
		// refusal, and so does the Bastion (R-BAS-139).
		return pathClass{fam: familyLink, format: string(qname.FamilyFiles), facts: iface.HandshakeFormats(nil).Lookup(string(qname.FamilyFiles))}, true
	}
	format, repo, ok := classifyPath(p)
	if !ok {
		return pathClass{}, false
	}
	c := pathClass{fam: familyAPI, format: format, repo: repo, facts: st.Formats.Lookup(format)}
	if strings.HasPrefix(p, iface.FilesPrefix) {
		// /files/ is a family of the core, no format: the defaults of R-BAS-057.
		c.fam, c.facts = familyFiles, iface.HandshakeFormats(nil).Lookup(format)
	}
	return c, true
}

// binding is the handshake's binding of the Bastion's host (R-BAS-057, Q-BAS-563): the bound repository and the entry of its
// format, whose bound prefixes are served as that repository. repo is empty when the host is not bound.
type binding struct {
	repo  string
	facts iface.HandshakeFormat
}

// classifyBound classifies a path the bound repository's format declares below /.well-known/ (R-EP-006) as a read of that
// repository (Q-BAS-563). The declaration is literal, of unreserved characters only, so the escaped path is compared byte for
// byte: a spelling with an escape is not the declared path and is not served, as the main installation's route table does not
// route it either.
func classifyBound(p string, b binding) (pathClass, bool) {
	if b.repo == "" || p == registryPrefix || !hasBoundPrefix(b.facts, p) {
		return pathClass{}, false
	}
	return pathClass{fam: familyBound, format: b.facts.ID, repo: b.repo, facts: b.facts}, true
}

// classifyRegistry reads a path below the registry root (R-BAS-051, R-BAS-057). The core routes are the registry root's: the
// format whose entry of the handshake's table says registryRoot. On a host the main installation binds to a repository whose
// format has the bound prefix /v2/, the registry root's own or one that declares BoundRegistry (endpoints.md R-EP-022), every
// other path below /v2/ is that repository of that format, the whole path after /v2/ the format's to read, as the main
// installation's dispatcher reads it (formats/oci.md R-OCI-029, Q-BAS-195, Q-BAS-563). Otherwise the format is the registry
// root's; before the first handshake the table is not known, the path is classified by its form and served once the main
// installation answered, which a read needs anyway. /v2/<projectKey>/<repoKey>/<rest> is read with qname.ParseRegistryAddress
// (INV-5's grammar, a "%" in the project or the key is no name), and a dot segment is not classified (Q-BAS-121).
func classifyRegistry(p string, handshaken bool, table iface.HandshakeFormats, b binding) (pathClass, bool) {
	core := coreRoute(p)
	if core == "" && b.repo != "" && hasBoundPrefix(b.facts, registryPrefix) {
		c := pathClass{fam: familyRegistry, format: b.facts.ID, facts: b.facts}
		rest := strings.TrimPrefix(p, registryPrefix)
		if rest == "" || strings.HasPrefix(rest, "/") || dotSegments(rest) {
			return c, false
		}
		c.repo = b.repo
		return c, true
	}
	root, ok := table.RegistryRoot()
	if !ok && handshaken {
		return pathClass{fam: familyRegistry}, false
	}
	c := pathClass{fam: familyRegistry, format: root.ID, facts: root, core: core}
	if !ok {
		c.facts = table.Lookup("")
	}
	if c.core != "" {
		return c, true
	}
	a, ok := qname.ParseRegistryAddress(p)
	if !ok || a.DotSegments() {
		return c, false
	}
	c.repo = a.Repo.String()
	return c, true
}

// hasBoundPrefix reports whether a format's entry names the bound-host prefix p.
func hasBoundPrefix(f iface.HandshakeFormat, p string) bool {
	for _, b := range f.BoundPrefixes {
		if b == p {
			return true
		}
	}
	return false
}

// dotSegments reports whether an escaped path has a "." or ".." segment.
func dotSegments(p string) bool {
	for _, seg := range strings.Split(p, "/") {
		if seg == "." || seg == ".." {
			return true
		}
	}
	return false
}

// registryChallenge is the WWW-Authenticate value of a 401 below the registry root (R-OCI-004 step 1, R-BAS-051): the
// realm of the token service and the service on the Bastion's own base URL, as the main installation renders them for
// the host it answers for (R-BAS-017), the scope of a read of the path's name when it has one ([registryScope]), and
// error="invalid_token" for a credential the Bastion refused, in the main installation's order (Q-BAS-564).
func (e *engine) registryChallenge(scope string, rejected bool) string {
	var b strings.Builder
	b.WriteString(`Bearer realm="`)
	b.WriteString(e.realm)
	b.WriteString(`",service="`)
	b.WriteString(e.service)
	b.WriteString(`"`)
	if scope != "" {
		b.WriteString(`,scope="`)
		b.WriteString(scope)
		b.WriteString(`"`)
	}
	if rejected {
		b.WriteString(`,error="invalid_token"`)
	}
	return b.String()
}

// The read routes of the distribution specification below /v2/<name>/ (formats/oci.md R-OCI-001): the name is what stands
// before the last of them.
const (
	registryManifests = "/manifests/"
	registryBlobs     = "/blobs/"
	registryReferrers = "/referrers/"
)

// registryTagsList is the tag list's route, which ends the path.
const registryTagsList = "/tags/list"

// registryScope is the scope a read of an escaped path below /v2/ needs, "repository:<name>:pull", as the main installation's
// challenge names it (Q-BAS-564): the name is the path after /v2/ up to its read route, which is the image name on a bound host
// and "<projectKey>/<repoKey>/<image>" by path, the scope's name in both cases (formats/oci.md R-OCI-004). A client that takes the
// scope from the challenge alone (Ollama, formats/ollama.md R-OLL-006) asks the token service for it. A core route, a path
// without a read route and a name outside the distribution's characters name no scope; the client then asks for the scope of the
// operation it runs, and the main installation's challenge names it.
func registryScope(p string) string {
	rest, ok := strings.CutPrefix(p, registryPrefix)
	if !ok || coreRoute(p) != "" {
		return ""
	}
	end := -1
	if strings.HasSuffix(rest, registryTagsList) {
		end = len(rest) - len(registryTagsList)
	}
	for _, r := range [...]string{registryManifests, registryBlobs, registryReferrers} {
		end = max(end, strings.LastIndex(rest, r))
	}
	if end <= 0 || !scopeName(rest[:end]) {
		return ""
	}
	return "repository:" + rest[:end] + ":pull"
}

// scopeName reports whether a name has only the characters of the distribution's names, slashes and the "~" of a cache view's
// key (qname.CacheSuffix), and neither starts nor ends with a slash: the characters the main installation's scope spells
// unescaped.
func scopeName(n string) bool {
	if strings.HasPrefix(n, "/") || strings.HasSuffix(n, "/") {
		return false
	}
	for i := range len(n) {
		c := n[i]
		switch {
		case c >= 'a' && c <= 'z', c >= '0' && c <= '9', c == '.', c == '_', c == '-', c == '/', c == '~':
		default:
			return false
		}
	}
	return true
}

// The answers of the distribution specification (formats/oci.md R-OCI-003, R-OCI-008) that a Bastion gives itself below
// the registry root (Q-BAS-169).
const (
	distributionVersionHeader = "Docker-Distribution-Api-Version"
	distributionVersion       = "registry/2.0"
)

// registryCode maps a refusal onto the code of the distribution specification, as the format of the main installation
// maps its own (the table of R-OCI-008).
func registryCode(e *errs.Error) string {
	switch e.Kind {
	case errs.Unauthenticated:
		return "UNAUTHORIZED"
	case errs.Forbidden:
		return "DENIED"
	case errs.NotFound:
		return "NAME_UNKNOWN"
	case errs.MethodNotAllowed, errs.Misdirected:
		return "UNSUPPORTED"
	case errs.TooLarge:
		return "SIZE_INVALID"
	case errs.RangeNotSatisfiable:
		return "BLOB_UPLOAD_INVALID"
	case errs.RateLimited:
		return "TOOMANYREQUESTS"
	case errs.Unavailable:
		switch e.Code {
		case iface.CodeRateLimited, iface.CodeAddressBlocked, iface.CodeAuthTimeout:
			return "TOOMANYREQUESTS"
		}
		return "UNAVAILABLE"
	case errs.UpstreamFailed, errs.UpstreamTimeout:
		return "UNAVAILABLE"
	}
	return "UNKNOWN"
}

// registryErrorBody is one entry of the distribution's error list; detail carries the Bastion's own code (R-BAS-029,
// Q-BAS-169).
type registryErrorBody struct {
	Code    string        `json:"code"`
	Message string        `json:"message"`
	Detail  quaderProblem `json:"detail"`
}

// quaderProblem is the detail of an entry: the code of R-BAS-029.
type quaderProblem struct {
	Code string `json:"code"`
}
