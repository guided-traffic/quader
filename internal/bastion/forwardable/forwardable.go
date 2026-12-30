// Package forwardable is the one reading of a forward (R-BAS-003, R-BAS-014, R-BAS-018): which path, method and credential a quader
// Bastion sends to the main installation. The Bastion classifies a request with it before it answers or forwards anything, and the main
// installation refuses with it what a Bastion of its interface version does not send. Both sides call the same functions, so neither can
// read a path the other one reads differently.
//
// What the package refuses is part of the interface (R-BAS-009): testdata/refused.txt records the verdicts under the interface version,
// and a change of a verdict raises it.
package forwardable

import (
	"net/http"
	"slices"
	"strings"

	"github.com/guided-traffic/quader/internal/bastion/iface"
	"github.com/guided-traffic/quader/internal/qname"
)

// Family is the path family of a request (INV-6, R-BAS-018 step 3). The Bastion knows families, not formats: what is
// particular to a format reaches it as the main installation's marking or as the format's facts in the handshake
// (R-BAS-050, R-BAS-057).
type Family int

const (
	// FamilyAPI is /api/<format>/<projectKey>/<repoKey>/….
	FamilyAPI Family = iota
	// FamilyFiles is /files/<projectKey>/<repoKey>/….
	FamilyFiles
	// FamilyRegistry is the registry root /v2/… at the host root of server.base_url (R-BAS-051, Q-BAS-165): its core
	// routes, /v2/<projectKey>/<repoKey>/…, and on a host bound to a repository whose format has the bound prefix /v2/ every
	// other path below /v2/, as that repository of that format (R-BAS-057, Q-BAS-563).
	FamilyRegistry
	// FamilyLink is the link route /files/-/<link>/<name> (R-BAS-139, storage.md R-STOR-113): the link in the path is the
	// request's one credential and names neither project nor repository, which the main installation's marking names.
	FamilyLink
	// FamilyBound is a path the bound repository's format declares below /.well-known/ (endpoints.md R-EP-006): on a bound host
	// the path itself is a read of that repository (R-BAS-057, Q-BAS-563), answered in the format's shape.
	FamilyBound
)

// The core routes of the registry root (R-BAS-051): they name no repository.
const (
	CoreVersion = "version" // /v2 and /v2/, the version check
	CoreToken   = "token"   // /v2/_token, the main installation's token service
	CoreCatalog = "catalog" // /v2/_catalog
)

const (
	// RegistryPrefix is the registry root's family below the host root (R-OCI-001).
	RegistryPrefix = "/v2/"
	// BoundPathPrefix starts every path a format declares for a bound host besides /v2/ (endpoints.md R-EP-006).
	BoundPathPrefix = "/.well-known/"
)

// Class is what the classification read of a path.
type Class struct {
	Family Family
	// Core names the core route of the registry root, "" for every other path.
	Core string
	// Format and Repo are the format's ID and the qualified repository name; Repo is "" for a core route and a link.
	Format, Repo string
	// Facts is the format's entry of the handshake's table, or the defaults of R-BAS-057.
	Facts iface.HandshakeFormat
}

// Binding is the binding of the host a request reached (R-BAS-057, Q-BAS-563): the bound repository and the entry of its format, whose
// bound prefixes are served as that repository. Repo is empty when the host is not bound.
type Binding struct {
	Repo  string
	Facts iface.HandshakeFormat
}

// Bind is the binding to the repository repo of the format, "" for a host that is not bound.
func Bind(repo, format string, table iface.HandshakeFormats) Binding {
	if repo == "" {
		return Binding{}
	}
	return Binding{Repo: repo, Facts: table.Lookup(format)}
}

// Path reads the family, the format, the repository and the format's facts of an escaped path (R-BAS-018 step 3).
// ok is false for a path a Bastion does not serve: below /v2/ that is a path that names no repository, and the whole
// family while the table names no format with the registry root and the host is not bound to a format with /v2/.
// handshaken says that the table is known: always at the main installation, after the first handshake at the Bastion.
func Path(escaped string, handshaken bool, table iface.HandshakeFormats, b Binding) (Class, bool) {
	if BelowRegistryRoot(escaped) {
		return classifyRegistry(escaped, handshaken, table, b)
	}
	if c, ok := classifyBound(escaped, b); ok {
		return c, true
	}
	if strings.HasPrefix(escaped, iface.LinkPrefix) {
		// Every path below /files/-/ is the link route, a malformed one too: the main installation answers it with the route's one
		// refusal, and so does the Bastion (R-BAS-139).
		return Class{Family: FamilyLink, Format: string(qname.FamilyFiles), Facts: iface.HandshakeFormats(nil).Lookup(string(qname.FamilyFiles))}, true
	}
	return classifyAddress(escaped, table)
}

// ByBinding reports whether the binding of the host decides whether an escaped path is a forward's: a path below /v2/ that is no core
// route, and a path a format declares below /.well-known/. [Path] reads every other path the same on every host.
func ByBinding(escaped string, table iface.HandshakeFormats) bool {
	if BelowRegistryRoot(escaped) {
		return CoreRoute(escaped) == ""
	}
	return strings.HasPrefix(escaped, BoundPathPrefix) && slices.ContainsFunc(table, func(f iface.HandshakeFormat) bool { return hasBoundPrefix(f, escaped) })
}

// BelowRegistryRoot reports whether an escaped path lies below the registry root: /v2 or below /v2/.
func BelowRegistryRoot(p string) bool { return p == "/v2" || strings.HasPrefix(p, RegistryPrefix) }

// CoreRoute names the core route of a path below the registry root, "" for every other path.
func CoreRoute(p string) string {
	switch p {
	case "/v2", "/v2/":
		return CoreVersion
	case "/v2/_token":
		return CoreToken
	case "/v2/_catalog":
		return CoreCatalog
	}
	return ""
}

// classifyBound classifies a path the bound repository's format declares below /.well-known/ (R-EP-006) as a read of that
// repository (Q-BAS-563). The declaration is literal, of unreserved characters only, so the escaped path is compared byte for
// byte: a spelling with an escape is not the declared path and is not served.
func classifyBound(p string, b Binding) (Class, bool) {
	if b.Repo == "" || p == RegistryPrefix || !hasBoundPrefix(b.Facts, p) {
		return Class{}, false
	}
	return Class{Family: FamilyBound, Format: b.Facts.ID, Repo: b.Repo, Facts: b.Facts}, true
}

// classifyRegistry reads a path below the registry root (R-BAS-051, R-BAS-057). The core routes are the registry root's: the
// format whose entry of the handshake's table says registryRoot. On a host the main installation binds to a repository whose
// format has the bound prefix /v2/, the registry root's own or one that declares BoundRegistry (endpoints.md R-EP-022), every
// other path below /v2/ is that repository of that format, the whole path after /v2/ the format's to read, as the main
// installation's dispatcher reads it (formats/oci.md R-OCI-029, Q-BAS-195, Q-BAS-563). Otherwise the format is the registry
// root's; before the first handshake the table is not known, the path is classified by its form and served once the main
// installation answered, which a read needs anyway. /v2/<projectKey>/<repoKey>/<rest> is read with qname.ParseRegistryAddress
// (INV-5's grammar, a "%" in the project or the key is no name), and a dot segment is not classified (Q-BAS-121).
func classifyRegistry(p string, handshaken bool, table iface.HandshakeFormats, b Binding) (Class, bool) {
	core := CoreRoute(p)
	if core == "" && b.Repo != "" && hasBoundPrefix(b.Facts, RegistryPrefix) {
		c := Class{Family: FamilyRegistry, Format: b.Facts.ID, Facts: b.Facts}
		rest := strings.TrimPrefix(p, RegistryPrefix)
		if rest == "" || strings.HasPrefix(rest, "/") || dotSegments(rest) {
			return c, false
		}
		c.Repo = b.Repo
		return c, true
	}
	root, ok := table.RegistryRoot()
	if !ok && handshaken {
		return Class{Family: FamilyRegistry}, false
	}
	c := Class{Family: FamilyRegistry, Format: root.ID, Facts: root, Core: core}
	if !ok {
		c.Facts = table.Lookup("")
	}
	if c.Core != "" {
		return c, true
	}
	a, ok := qname.ParseRegistryAddress(p)
	if !ok || a.DotSegments() {
		return c, false
	}
	c.Repo = a.Repo.String()
	return c, true
}

// classifyAddress reads the family, the format and the qualified repository name "<projectKey>/<repoKey>" from the
// path as received, through qname.ParseAddress, whose key rules are INV-5's; the Bastion reads no other part of a
// path (R-BAS-018). The main installation's router decodes every segment before it compares it (net/http.ServeMux),
// so a segment that names the family, the format, the project or the key in an encoded spelling
// (/api/%761/users is /api/v1/users there) is not one the Bastion can classify by what it received: such a path is
// not served (R-BAS-003, Q-BAS-121). A path with one segment after the format (/api/npm/web) is no address, and a key with the
// cache suffix is no repository key: the cache view is not served. A path with a dot segment is not served either, but for one: "./"
// directly after the repository key below /api/<format>/, the directory of an APT source of a flat repository at its root, which the
// main installation's dispatcher drops (formats/debian.md R-DEB-003).
func classifyAddress(p string, table iface.HandshakeFormats) (Class, bool) {
	a, ok := qname.ParseAddress(p)
	if !ok || a.CacheView {
		return Class{}, false
	}
	rest := a.Rest
	if a.Family == qname.FamilyAPI {
		rest = strings.TrimPrefix(rest, "./")
	}
	if dotSegments(rest) {
		return Class{}, false
	}
	if a.Family == qname.FamilyFiles {
		// /files/ is a family of the core, no format: the defaults of R-BAS-057.
		id := string(a.Family)
		return Class{Family: FamilyFiles, Format: id, Repo: a.Repo.String(), Facts: iface.HandshakeFormats(nil).Lookup(id)}, true
	}
	return Class{Family: FamilyAPI, Format: a.Format, Repo: a.Repo.String(), Facts: table.Lookup(a.Format)}, true
}

// hasBoundPrefix reports whether a format's entry names the bound-host prefix p.
func hasBoundPrefix(f iface.HandshakeFormat, p string) bool {
	return slices.Contains(f.BoundPrefixes, p)
}

// dotSegments reports whether an escaped path has a "." or ".." segment.
func dotSegments(p string) bool {
	for seg := range strings.SplitSeq(p, "/") {
		if seg == "." || seg == ".." {
			return true
		}
	}
	return false
}

// Reason says what of a request no Bastion forwards, "" for a request a Bastion sends. It is a label of
// quader_bastion_refused_requests_total.
type Reason string

// The reasons.
const (
	// ReasonPath is a path [Path] refuses.
	ReasonPath Reason = "path"
	// ReasonMethod is a method other than GET and HEAD that is no read route with a body of the path's format (R-BAS-095).
	ReasonMethod Reason = "method"
	// ReasonCredential is a credential of the main installation's own web interface or of a push (R-BAS-003, R-BAS-019).
	ReasonCredential Reason = "credential"
)

// The two credentials a Bastion never forwards: the cookie of a session of the web interface and the header of a NuGet push.
// internal/auth holds the main installation's names; a test of internal/bastionmain holds these equal to them.
const (
	SessionCookie = "__Host-qdr_session"
	APIKeyHeader  = "X-NuGet-ApiKey" //nolint:gosec // G101: the name of a header, not a credential
)

// Refused judges the rest of a request whose path [Path] classified as c: its method and the credentials in its header. The two
// credentials are refused whatever their value, so the answer says nothing about one.
func Refused(method, escaped string, h http.Header, c Class) Reason {
	if method != http.MethodGet && method != http.MethodHead && !c.Facts.ReadsWithBody(method, escaped) {
		return ReasonMethod
	}
	if HoldsCredential(h) {
		return ReasonCredential
	}
	return ""
}

// HoldsCredential reports whether a header carries one of the two credentials a Bastion never forwards.
func HoldsCredential(h http.Header) bool {
	return len(h.Values(APIKeyHeader)) > 0 || len((&http.Request{Header: h}).CookiesNamed(SessionCookie)) > 0
}
