package formats

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/guided-traffic/quader/internal/qname"

	"github.com/guided-traffic/quader/internal/authz"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats/catalog"
	"github.com/guided-traffic/quader/internal/repository"
)

// RouteKind says what a route does, which fixes the content headers its response
// carries (R-ARCH-007) and the request kind of its coarse check (R-REPO-003). The
// kind of a decision on a target is [DecisionKind]'s.
type RouteKind uint8

const (
	// Download serves stored content; the response carries the content headers
	// with Content-Disposition.
	Download RouteKind = iota + 1
	// Metadata serves a package document: rendered from rows (local) or fetched
	// (remote). The response carries the content headers without
	// Content-Disposition.
	Metadata
	// Computed is rendered by quader from rows and never fetched. Same headers as
	// Metadata.
	Computed
	// Upload stores content or documents.
	Upload
	// Delete removes content or a package.
	Delete
	// Admin changes package rows without content: tags, deprecation, a relist.
	Admin
	// Volatile is passed through and never cached: search.
	Volatile
)

func (k RouteKind) String() string {
	switch k {
	case Download:
		return "download"
	case Metadata:
		return "metadata"
	case Computed:
		return "computed"
	case Upload:
		return "upload"
	case Delete:
		return "delete"
	case Admin:
		return "admin"
	case Volatile:
		return "volatile"
	}
	return "unknown"
}

// Valid reports whether k is one of the kinds above.
func (k RouteKind) Valid() bool { return k >= Download && k <= Volatile }

// AuthScheme is a form of the Authorization header that a route reads as a Quader token besides Bearer and Basic
// ([Route.AuthScheme], ADR-693): a form only one client family sends, so it is a credential only on that family's routes.
type AuthScheme string

const (
	// AuthSchemeNone is a route that reads Bearer and Basic only.
	AuthSchemeNone AuthScheme = ""
	// AuthSchemeToken is "Authorization: Token <quader token>", the scheme the Galaxy clients send a configured token with
	// (formats/ansible.md R-ANS-006, Q-ANS-4); the method is galaxy_token.
	AuthSchemeToken AuthScheme = "token"
	// AuthSchemeBare is "Authorization: <quader token>" without a scheme, the stored key Cargo and RubyGems send verbatim
	// (formats/cargo.md R-CARGO-009, formats/rubygems.md R-GEMS-008); the method is bare_token (ADR-740).
	AuthSchemeBare AuthScheme = "bare"
)

// Valid reports whether s is one of the schemes above.
func (s AuthScheme) Valid() bool {
	return s == AuthSchemeNone || s == AuthSchemeToken || s == AuthSchemeBare
}

// ServesContent reports whether the response of a route of this kind carries
// package content or package metadata of a stored package, with the content
// headers of R-ARCH-007 including Content-Disposition. [RouteKind.WrapsContent]
// adds Volatile, which is wrapped without it. A route of any other kind that
// returns package-derived bytes is a contract violation (R-ARCH-010 check 7).
func (k RouteKind) ServesContent() bool { return k == Download || k == Metadata || k == Computed }

// RequestKind maps a route kind to the request kind of the coarse check
// (R-REPO-003): what a request behaves as in authorization and in caches.
func (k RouteKind) RequestKind() RequestKind {
	switch k {
	case Download:
		return KindArtifact
	case Metadata, Computed:
		return KindMetadata
	case Volatile:
		return KindSearch
	case Upload, Delete, Admin:
		return KindWrite
	}
	return KindOther
}

// HandlerFunc serves one route. It returns an error for a failure before the
// status line; the dispatcher renders it with [Format.WriteError]. Once the
// handler has written the status line it cannot report an error any more: the
// connection is aborted instead ([ServeRoute]).
type HandlerFunc func(ctx context.Context, rq *Request, w http.ResponseWriter) error

// Route is one protocol operation below /api/<id>/<projectKey>/<repoKey>/ (R-ARCH-008).
type Route struct {
	// Name is the stable metric, log and audit label: "npm.tarball.get". The
	// request log and the metrics name the handler of a request by it.
	Name   string
	Method string
	// Template is the documentation form and the default matcher: "/{package}/-/{file}".
	// A placeholder is one path segment ({name}), or the whole tail ({rest...}).
	Template string
	// Examples are escaped paths this route must match and no other route of its
	// method may (kit check 1; Register runs the same check). At least one.
	Examples []string
	// Action is the coarse check before the body is read (R-ARCH-008).
	Action authz.Action
	Kind   RouteKind
	// Classes are the classes that serve the route; empty is every class of the
	// format.
	Classes []Class
	// Match overrides the template matcher for a grammar a template cannot state
	// (npm's scoped names). It receives the escaped repository-relative path.
	Match func(escapedPath string) (Params, bool)
	// PackageParam names the placeholder of Params that holds the package name the route acts on ("name" for an OCI route: the
	// image name), "" for a route that names none (a catalog, a version check). The core reads it, so that it knows the package
	// of a request format-neutrally: the grant ceiling of a registry token and the scope of a challenge name the image, and no
	// code of the core knows how an OCI path is cut.
	PackageParam string
	Handler      HandlerFunc
	// APIKey marks a route that accepts a credential in the API-key header
	// (NuGet's X-NuGet-ApiKey, R-NUGET-012) besides Authorization. The authentication
	// stage examines the header only on a route that declares it, and first, and
	// never accepts the session cookie there (Q-ARCH-266, Q-AUTH-186, Q-AUTH-187);
	// it learns the route from the dispatcher's match. The field does not name the
	// header; auth.clients.nuget_api_key_header switches its examination off.
	APIKey bool
	// AuthScheme names the one form of the Authorization header besides Bearer and Basic that the route reads as a Quader token:
	// [AuthSchemeToken] for the Galaxy clients, [AuthSchemeBare] for Cargo; empty for none (identity-and-authentication.md R-AUTH-001,
	// ADR-693). The authentication stage reads that form only on such a route, from the dispatcher's own match like APIKey, and
	// treats it as "not a quader token" everywhere else.
	AuthScheme AuthScheme
	// HubTokenSpelling marks a route that reads a Quader token in the Hugging Face Hub's spelling, hf_qdr<type><rest>, as the token
	// it spells (identity-and-authentication.md R-AUTH-022, ADR-368): the one form llama.cpp sends (formats/huggingface.md R-HF-009).
	// The authentication stage maps it back only on such a route, from the dispatcher's own match like APIKey; everywhere else it is no
	// Quader token.
	HubTokenSpelling bool
	// DownloadGrant marks a route whose URLs a client fetches without its credential, so that the URLs the format hands out for it
	// carry a download grant of the request's token ([Host.DownloadGrants], endpoints.md R-EP-021): Terraform's module archive, provider
	// zip, SHA256SUMS and its signature. The authentication stage accepts a grant only on such a route, from the dispatcher's own match
	// like APIKey, and refuses it with 401 invalid_grant everywhere else. Register refuses it on a route that is no GET of the kind
	// Download or Computed, and in a format of the registry root.
	DownloadGrant bool
	// RegistryTokenGrant extends DownloadGrant to a request a registry token authenticated (endpoints.md R-EP-023): the grant names
	// the Quader credential the token narrows, a token or an Ollama key, and is minted for the request's own path only, which the
	// token's grant admitted. Ollama reads a blob's parts from its answer's Location without a credential. Register refuses it
	// without DownloadGrant, in a format of the registry root and on a route the dispatcher does not serve below /v2/, unless the route
	// declares XetToken (ADR-486).
	RegistryTokenGrant bool
	// DownloadGrantTTL is the life of the grants the route's answers mint, at most [MaxDownloadGrantTTL] and never later than the
	// credential's expiry (R-EP-023); zero is server.download_grant_ttl. Register refuses it without DownloadGrant, except on a route
	// that declares XetToken and RegistryTokenGrant, whose answers mint the grants of other routes' links.
	DownloadGrantTTL time.Duration
	// XetToken marks a route that takes a Xet token, the registry token of the kind Xet that a Hugging Face client's hf_xet sends
	// (formats/huggingface.md R-HF-029, R-HF-034, ADR-486): the authentication stage accepts it there and nowhere else outside /v2/,
	// accepts no other registry token there, and answers an expired download grant there with 403; the dispatcher holds the request to
	// the token's one grant entry. With RegistryTokenGrant (and DownloadGrantTTL) the route's answers put a download grant of the Quader
	// token the Xet token narrows on the links of other routes below the same repository, which those routes take by DownloadGrant.
	// Register refuses it on a route that is no GET or POST, in a format of the registry root and in one whose protocol is /files/.
	XetToken bool
	// UploadGrant marks a route a client writes to without its credential, at a URL another route's answer handed out with an upload
	// grant of the request's token ([Host.UploadGrants], ADR-486): a Hugging Face LFS object, its parts and its completion. The
	// authentication stage accepts an upload grant only on such a route, from the dispatcher's own match like APIKey, and decides the
	// request as the token's own. Register refuses it on a route that is no PUT or POST of the kind Upload, beside DownloadGrant and in a
	// format of the registry root.
	UploadGrant bool
	// UploadStep marks a route whose request is a step of an upload and publishes nothing by itself: the class of publishes does not
	// count it (usage-and-limits.md R-LIM-005), the caller's request figures do. A blob's upload before the manifest that names it, the
	// files of a model before its commit, a Maven file's checksums. The class learns the route from the dispatcher's own match like
	// APIKey. Register takes it on a PUT, POST, PATCH or DELETE of the kind Upload with the action deploy alone.
	UploadStep bool
	// Wiki marks a route that serves only wiki content (R-AUTHZ-034): the dispatcher's coarse check decides it with the part
	// wiki, so a caller who may read nothing of the wiki is refused as for a missing resource. That check names no package and, on a
	// virtual repository, decides the artifacts gate alone, so the handler asks [Host.WikiReadable] for the package it serves, on a
	// virtual repository for each member (Q-AUTHZ-473). The kit (check 15) holds it to that and requires the Kind Metadata or Computed
	// and the action read.
	Wiki bool
	// Identity marks a route of the client's own login command (npm login and logout, R-AUTH-034, R-AUTH-035, ADR-334): the credential
	// is the one the login presents, and the repository is decided with it (Q-ARCH-14990). A caller without a credential is answered from
	// the address alone: the dispatcher looks no repository up, and Request.Repo holds the name and the format of the path and nothing
	// else, so the handler answers every name alike (kit check 37). A caller with one passes where it may know that the repository
	// exists, without a right on it, and hears of any other repository what it hears of a missing one. Register refuses it on a route
	// whose action is not read or whose kind is not Volatile, so an identity route never serves content and is never a write of the
	// repository.
	Identity bool
	// AnswersAnonymous marks a document route whose handler answers an anonymous caller who may not read the repository with what the
	// caller needs to log in and with nothing of the repository (terraform's service discovery with login.v1 alone, formats/terraform.md
	// R-TF-002, ADR-550). On a host bound to the repository the dispatcher's coarse check passes an anonymous caller it refuses on to the
	// handler, whose own Authorize decides the document; every other refusal stands, and so does this one below /api/<id>/, where the
	// caller chose the repository's name (Q-ARCH-1602). Register refuses it on a route that is no GET of the kind Computed with the
	// action read or whose template is none of the format's BoundPaths.
	AnswersAnonymous bool
	// ClientDigest says whether every client of the format checks the whole body of the route's answer against a digest it knew
	// before the request (storage.md R-STOR-071, Q-STOR-286); only a route that declares it hands a download to a signed link of the
	// object store (R-STOR-070). Register refuses a declaration on a route that is no GET of the kind Download, or without Against
	// and Evidence; kit check 20 holds a declaring route to answers through Items().Serve that are the stored blob under its content
	// address. The zero value is "does not check": the route streams.
	ClientDigest ClientDigest
	// ContentAsDocument says that the route reads stored content as a document of its package (Q-ARCH-140600): a read decision whose
	// target is a path the format classifies as Content is asked as the route's kind instead of as an artifact, and what the route serves
	// is no download. It names what is read and the requirement or decision of the spec that allows it. Register refuses it on a route
	// that is no GET of the kind Metadata, Computed or Volatile, or without both texts.
	ContentAsDocument ContentAsDocument
	// Constant is the one answer the route gives every caller of every repository name (architecture.md Q-ARCH-1500, ADR-907): a
	// fixed path a client reads without its credential while its other requests carry one (Mix's daily installs/hex-1.x.csv,
	// formats/hex.md R-HEX-009), or an address a client prints for a person to open in a browser (cargo login's me, formats/cargo.md
	// R-CARGO-014). The dispatcher answers it after the match, before the decision and before any repository is looked
	// up, and the authentication stage reads no credential of it; the answer is the same whether the name exists, is private, hidden or
	// missing. The route has no Handler: the core writes the answer. Register requires a GET of the kind Computed with the action read
	// below /api/<id>/, a literal Template that is its one example, every class, and no other declaration; archtest holds the fields to
	// constant expressions.
	Constant *ConstantAnswer
}

// MaxConstantBody is the largest body a [ConstantAnswer] may hold: an answer that names nothing is small.
const MaxConstantBody = 4096

// ConstantAnswer is the answer of a route that declares [Route.Constant]: 200 with the body, the content type, the strong ETag of the
// body's SHA-256 and Cache-Control no-cache; a request whose If-None-Match names the ETag answers 304 and a HEAD the headers alone. With
// Page it is 303 to that screen instead, and the 404 of an endpoint that names no page (endpoints.md Q-EP-112). It holds nothing a
// caller or a repository could change, and its fields are constant expressions (archtest). Register takes a page or a body, not both.
type ConstantAnswer struct {
	ContentType string // the media type of the body, e.g. "text/csv; charset=utf-8"
	Body        string // at most MaxConstantBody bytes; "" is an empty body
	Page        string // a screen of the web interface below its locale, as LinkBuilder.Page takes it, e.g. "user-settings/tokens"; "" is none
}

// ClientDigest says whether every client of the format compares the whole body of the route's answer with a
// digest it knew before the request and refuses the bytes when they differ (R-STOR-071). Only such a route
// hands a download to a signed link of the object store (R-STOR-070); the zero value is "does not check".
type ClientDigest struct {
	Checks   bool   // shown by the clients' source or by a test with the real client
	Against  string // where the clients' expected digest comes from, e.g. "the digest in the path"
	Evidence string // the source read or the test that shows it
}

// matcher returns the route's matcher: Match, or the compiled Template.
func (r *Route) matcher() func(string) (Params, bool) {
	if r.Match != nil {
		return r.Match
	}
	return Template(r.Template)
}

// ServesClass reports whether the route serves repositories of a class.
func (r *Route) ServesClass(c Class) bool {
	return len(r.Classes) == 0 || slices.Contains(r.Classes, c)
}

// Params are the decoded placeholder values of a match. A %2F inside one segment
// stays inside its value.
type Params map[string]string

// Get returns the value of a placeholder, "" when the route has none by that name.
func (p Params) Get(name string) string { return p[name] }

var templates sync.Map // template text -> matcher

// Template compiles a route template into a matcher over the escaped
// repository-relative path. A segment of the template is a literal, compared with
// the decoded segment, a placeholder {name} that takes one non-empty decoded
// segment, or - as the last segment - {name...}, which takes the rest of the
// path, decoded segment by segment and joined with "/". A leading slash on the
// template or the path is ignored. A template that is not of this form panics:
// it is a programming error found by the first test.
func Template(t string) func(escapedPath string) (Params, bool) {
	if m, ok := templates.Load(t); ok {
		return m.(func(string) (Params, bool))
	}
	m := compileTemplate(t)
	templates.Store(t, m)
	return m
}

func compileTemplate(t string) func(string) (Params, bool) {
	type seg struct {
		lit  string
		name string
		rest bool
	}
	var segs []seg
	for i, s := range strings.Split(strings.TrimPrefix(t, "/"), "/") {
		switch {
		case strings.HasPrefix(s, "{") && strings.HasSuffix(s, "...}"):
			if i != strings.Count(strings.TrimPrefix(t, "/"), "/") {
				panic("formats: the tail placeholder of template " + t + " is not its last segment")
			}
			segs = append(segs, seg{name: s[1 : len(s)-4], rest: true})
		case strings.HasPrefix(s, "{") && strings.HasSuffix(s, "}"):
			segs = append(segs, seg{name: s[1 : len(s)-1]})
		case strings.ContainsAny(s, "{}"):
			panic("formats: template " + t + " mixes a placeholder with literal text in one segment; use Route.Match")
		default:
			segs = append(segs, seg{lit: s})
		}
	}
	return func(escaped string) (Params, bool) {
		parts := strings.Split(strings.TrimPrefix(escaped, "/"), "/")
		var p Params
		for i, s := range segs {
			if i >= len(parts) {
				return nil, false
			}
			if s.rest {
				var decoded []string
				for _, part := range parts[i:] {
					d, err := url.PathUnescape(part)
					if err != nil || d == "" {
						return nil, false
					}
					decoded = append(decoded, d)
				}
				p = ensure(p)
				p[s.name] = strings.Join(decoded, "/")
				return p, true
			}
			d, err := url.PathUnescape(parts[i])
			if err != nil || d == "" {
				return nil, false
			}
			if s.name == "" {
				if d != s.lit {
					return nil, false
				}
				continue
			}
			p = ensure(p)
			p[s.name] = d
		}
		if len(parts) != len(segs) {
			return nil, false
		}
		return ensure(p), true
	}
}

func ensure(p Params) Params {
	if p == nil {
		return Params{}
	}
	return p
}

// MatchRoutes is the Match of [Base]: exactly one route accepts the method and
// the path, else errs.NotFound, or errs.MethodNotAllowed with Allow when routes
// accept the path for other methods. A path that is no canonical repository path
// (an empty, "." or ".." segment, NUL, a backslash or a control character, more
// than repository.MaxPathBytes) never reaches a matcher: it is errs.Invalid with code invalid_path,
// so the kit's traversal inputs fail in the format, not only in the dispatcher
// that cleans the path first (R-ARCH-005, R-ARCH-010 check 2). HEAD is served by
// the GET route.
func MatchRoutes(routes []Route, method, escapedPath string) (*Route, Params, error) {
	if _, err := repository.CleanPath(escapedPath); err != nil {
		return nil, nil, err
	}
	want := method
	if want == http.MethodHead {
		want = http.MethodGet
	}
	var (
		hit    *Route
		params Params
		allow  []string
	)
	for i := range routes {
		r := &routes[i]
		p, ok := r.matcher()(escapedPath)
		if !ok {
			continue
		}
		if !slices.Contains(allow, r.Method) {
			allow = append(allow, r.Method)
		}
		if r.Method != want {
			continue
		}
		if hit != nil {
			return nil, nil, errs.E(errs.Internal, errs.CodeInternal, "Two routes accept the same request.")
		}
		hit, params = r, p
	}
	switch {
	case hit != nil:
		return hit, params, nil
	case len(allow) > 0:
		if slices.Contains(allow, http.MethodGet) && !slices.Contains(allow, http.MethodHead) {
			allow = append(allow, http.MethodHead)
		}
		slices.Sort(allow)
		return nil, nil, errs.E(errs.MethodNotAllowed, errs.CodeMethodNotAllowed,
			"The resource does not support this method.", errs.WithAllow(allow...))
	}
	return nil, nil, errs.E(errs.NotFound, errs.CodeNotFound, "No route matches the request path.")
}

// Request is one protocol request after routing, authentication and the coarse
// check. It is built by the dispatcher and is immutable for the handler.
type Request struct {
	*http.Request
	// Repo is the repository this request acts on, an immutable snapshot entry: the
	// repository the client addressed or, on a request derived through [Request.Member]
	// or [Request.WriteTarget], the member or deployment target the call is made for.
	// [Request.Addressed] names the repository the client addressed.
	Repo *repository.Repository
	// via is the virtual repository the client addressed when Repo is a member that
	// resolution consults on its behalf, "" otherwise. Only Member sets it and only
	// Addressed reads it, so no format can name another repository as the addressed one
	// (R-AUTHZ-015, Q-EP-11, Q-AUTHZ-163, Q-ARCH-252).
	via qname.Repo
	// repositoryFill says that the populate check of a fetch of a path in no package is decided anywhere in the repository; only
	// WithRepositoryFill sets it and only RepositoryFill reads it.
	repositoryFill bool
	Route          *Route
	Params         Params
	// Path is the canonical repository path (repository.CleanPath); Escaped is the
	// repository-relative path exactly as received, which is what a format
	// matches and what keeps an encoded slash apart from a separator.
	Path    Path
	Escaped string
	// Subject is who acts, and on which endpoint (Subject.Endpoint, Q-EP-20 (b)).
	Subject authz.Subject
	// Uploaders says that the answer may name the account that uploaded or published to a repository of this installation: the caller is
	// internal and at the main installation's own door (signatures.md Q-SIG-2240). The zero value names nobody. What an upstream says of
	// its own publishers is no such name. The dispatcher sets it.
	Uploaders bool
	// Index is the index the request began on; every decision of the request runs
	// on it (R-AUTHZ-015).
	Index *authz.Index
	// Endpoint holds the facts of the request's endpoint (C-17).
	Endpoint EndpointFacts
	// CacheView says that the request addressed the cache view of a remote repository,
	// `<key>~cache` (R-REPO-032): the remote engine then serves stored entries only
	// and never contacts the upstream. The dispatcher sets it from the address.
	CacheView bool
	// SourceMaxBytes is set on a Bastion's forward that asks for the stored file a route's answer is computed from instead of
	// the answer (bastion.md R-BAS-021, Q-BAS-570, ADR-554): a route that synthesizes its answer from one stored file of at most
	// this many bytes may serve that file through ItemStore.Serve instead, which the Bastion keeps and synthesizes from; 0 on every
	// other request. The dispatcher sets it.
	SourceMaxBytes int64
	// Matrix are the properties a deploy's address carries as matrix parameters after the repository key (storage.md R-STOR-009):
	// of /files/, and of the format's own address where it declares catalog.Facts.MatrixParameters. The dispatcher sets them; the
	// host writes them with the header Quader-Properties to what the request stores, and a format reads them nowhere. A plain map,
	// since a format does not import the properties package (R-ARCH-008).
	Matrix map[string][]string
	// Host is the core as the format reaches it. It shadows the http.Request's
	// Host string on purpose: no handler reads the Host header (R-ARCH-006).
	Host Host
	// Log is the request-scoped logger; nil logs to slog's default.
	Log *slog.Logger
}

// Refusal is what the dispatcher knows of a request when it refuses it, handed to
// [Format.WriteError] through the request it receives ([RefusalFrom]): the format, the
// key of the repository the client addressed and the response base URL. A refusal that
// links to something - NuGet's 404 of a v2 request names the absolute URL of the
// service index - builds the link from it; the format needs neither a Host nor a
// [Request] for that, and a refusal has neither (Q-ARCH-263).
type Refusal struct {
	// Format is the ID of the format that owns the prefix.
	Format ID
	// Name is the repository segment as addressed: the key, or "<remote>~cache" for the
	// cache view of a remote repository (R-REPO-032): the name of the repository, CacheView set.
	Name qname.Repo
	// CacheView is true when the path addressed the cache view of the remote repository, Name
	// without the "~cache" suffix.
	CacheView bool
	// BaseURL is the response base URL, "https://quader.example.com", without a
	// trailing slash.
	BaseURL string
	// A refusal on a host whose root is bound to one repository (R-EP-006, R-OCI-029) is still addressed by the repository's
	// project and key; the link a format builds from it is the one of the shared host. A format that links on a bound host
	// builds the link through the [LinkBuilder] of a request, which knows the endpoint.
}

// Registry is BaseURL followed by the protocol base path of the addressed repository, "<base>/api/<format>/<project>/<key>/"
// or, for the format that declares the registry root, "<base>/v2/<project>/<key>/" ("<key>~cache" for the cache view). The
// base path is the catalog's fact for Format ([catalog.Facts.ProtocolBasePath]), so the contract does not grow a field for it.
func (f Refusal) Registry() string {
	r := f.Name
	if f.CacheView {
		r.Key += qname.CacheSuffix
	}
	base := "/api/" + string(f.Format) + "/{project}/{key}/"
	if e, ok := catalog.Default().Lookup(string(f.Format)); ok && e.ProtocolBasePath != "" {
		base = e.ProtocolBasePath
	}
	return f.BaseURL + qname.ProtocolBase(base, r)
}

type refusalKey struct{}

// WithRefusal returns r carrying f for [RefusalFrom]. The dispatcher calls it as soon as
// the repository key is known; the request it returns is what every later refusal of
// the request is rendered with.
func WithRefusal(r *http.Request, f Refusal) *http.Request {
	return r.WithContext(context.WithValue(r.Context(), refusalKey{}, f))
}

// RefusalFrom returns what the dispatcher handed with the request. ok is false for a
// refusal that happened before the repository key was known (a path that is no
// repository path, a stage of the chain): such a refusal cannot link to the
// repository.
func RefusalFrom(r *http.Request) (Refusal, bool) {
	f, ok := r.Context().Value(refusalKey{}).(Refusal)
	return f, ok
}

// EndpointFacts are what a format needs of the request's endpoint (R-EP-018,
// R-EP-019). Name equals Subject.Endpoint; the rest comes from the endpoint's
// configuration and rq.Index, so each fact has one source. The dispatcher fills
// it; nothing is read from request data.
type EndpointFacts struct {
	Name string
	// Rules is true for an endpoint with exposure: rules. Its responses carry no
	// Quader-Resolved-From, no Cache-Status and no member names (R-EP-018).
	Rules bool
	// CacheFill says whether the endpoint may make quader contact an upstream
	// (R-EP-019). The core folds it into every populate decision; a format only
	// reads it.
	CacheFill bool
	// ExposureFingerprint is "" where the listener's endpoint does not restrict
	// (mode all, the scan listener); rendition keys and ETags include it (R-EP-018).
	ExposureFingerprint string
	// Exposure is what the endpoint exposes of the addressed repository, the view a
	// format's own document filter reads; nil exactly when the endpoint does not restrict (mode
	// all, or no endpoint). It is read from rq.Index, like ExposureFingerprint, so a
	// document is filtered by the rules its validator names (R-EP-018).
	Exposure ExposureView
	// Bound is true when the request arrived on a host whose root is bound to the addressed repository (R-EP-006, R-OCI-029): a
	// client of such a host names the image without the project and the repository key, and the links of the format omit them.
	// The dispatcher sets it; the zero value is the shared host.
	Bound bool
	// BoundRepo is the repository the host root is bound to as the match read it, the zero value when Bound is false. It is the repository the
	// client of a bound host means by an image name, which for a virtual repository is the virtual one and not the deployment target a write is
	// redirected to (Request.Repo): a name the client sends that is relative to the binding (the `from` of a mount) is read against it.
	BoundRepo qname.Repo
	// HostRoot is the repository the request's endpoint binds a host to (host_roots, R-EP-006), the zero value for a host it does not
	// bind, and nil where no endpoint accepted the request. The host is a name without its port. It reads configuration, never the
	// request: Terraform's network mirror of a virtual repository serves a local member's providers only for a host bound to that
	// member or to the virtual repository (formats/terraform.md R-TF-020).
	HostRoot func(host string) qname.Repo
}

// Target is what a format asks the decision point inside the addressed
// repository. The host completes the coordinate - repository, class, format, the
// request kind ([DecisionKind]) - so a format can name neither another repository nor
// another endpoint (Q-ARCH-189). The values are normalized.
type Target struct {
	Package, Version, Path string
	// Actions are the actions the operation needs.
	Actions []Action
	// Part is the part of the repository the target reads (R-AUTHZ-034). PartWiki asks the read of the wiki: Authorize refuses
	// it as a read of the wiki, and any action but read with it is refused.
	Part authz.Part
}

// PathKind says how a path behaves in caches (R-REPO-003).
type PathKind uint8

const (
	// Content is immutable once stored.
	Content PathKind = iota + 1
	// PathMetadata is a document that expires on a remote repository and is
	// rendered from rows on a local one (R-ARCH-012).
	PathMetadata
	// PathComputed is rendered by quader and never fetched.
	PathComputed
	// PathVolatile is passed through and never cached.
	PathVolatile
)

// RequestKind maps a path kind to the request kind of R-REPO-003.
func (k PathKind) RequestKind() RequestKind {
	switch k {
	case Content:
		return KindArtifact
	case PathMetadata, PathComputed:
		return KindMetadata
	case PathVolatile:
		return KindSearch
	}
	return KindOther
}

func (k PathKind) String() string {
	switch k {
	case Content:
		return "content"
	case PathMetadata:
		return "metadata"
	case PathComputed:
		return "computed"
	case PathVolatile:
		return "volatile"
	}
	return "unknown"
}

// PathInfo is the format's R-REPO-003 descriptor of a canonical path: how the
// path behaves and which package, if any, it belongs to. The generic layer asks
// for it to give a /files/ request its coordinate (R-EP-014).
type PathInfo struct {
	Kind PathKind
	// Package and Version are the normalized identity; "" when the path belongs
	// to no package or version.
	Package string
	Version string
	// VersionInRow marks the file of one version whose path does not say which, Version being "": the core reads it from the file's stored
	// row wherever it decides the stored file by its version (Composer's archive under a hash, R-COMPOSER-027, ADR-956).
	VersionInRow bool
	// RoutingName is the name a format derives for an artifact that belongs to no
	// package, so that patterns, claims and pin rules can protect it.
	RoutingName string
	// Unnamed marks a package's file whose path does not say whose: Package is "", and the delivery rules decide it by the package its
	// facts name (servefacts.FileSubject, R-DEB-036). A path of no package at all is not one.
	Unnamed bool
	// NameFiltered marks a path in no package that is a document of many names the format
	// serves each caller filtered to the names it may read (a Conda subdir's index or shard,
	// a Cargo search): a virtual repository's plan of it, and the resolution explanation of
	// it, decide each member's read and fill anywhere in the member (R-AUTHZ-009 rule 2,
	// R-AUTHZ-005), which a grant by name covers and the path does not
	// (authorization.md Q-AUTHZ-456). No decision of the path itself reads it.
	NameFiltered bool
}

// Addressed is the key of the repository the client addressed: the outermost virtual
// repository on a request derived for one of its members, the request's own repository
// otherwise. It is the Addressed of every decision about the request (R-AUTHZ-015), so
// the populate check, the exposure and the lift of a scope that names the virtual
// repository follow what the client named (Q-EP-11, Q-AUTHZ-163).
func (rq *Request) Addressed() qname.Repo {
	if !rq.via.IsZero() {
		return rq.via
	}
	return rq.Repo.Name
}

// Member returns a copy of the request made for a member of the repository the request
// acts on: Repo is the member, and the addressed repository stays the outermost one the
// client named. A repository that is not a member of rq.Repo is refused, so a request can
// never be given the standing of a virtual repository it does not belong to. The endpoint's
// exposure is that of the same rules in the member's names (R-EP-018), where the view is the
// decision point's; any other view is passed on as it is.
func (rq *Request) Member(m *repository.Repository) (*Request, error) {
	if m == nil || !slices.ContainsFunc(rq.Repo.Members(), func(x repository.Repository) bool { return x.Name == m.Name }) {
		var key qname.Repo
		if m != nil {
			key = m.Name
		}
		return nil, errs.E(errs.Internal, errs.CodeInternal, "A repository that is not a member was asked for as a member.",
			errs.WithCause(fmt.Errorf("%q is not a member of %q", key, rq.Repo.Name)))
	}
	c := *rq
	c.Repo = m
	c.via = rq.Addressed()
	if v, ok := rq.Endpoint.Exposure.(*authz.ExposureView); ok {
		c.Endpoint.Exposure = v.ForMember(m.Name)
	}
	return &c, nil
}

// WriteTarget returns a copy of the request made for the deployment target of the
// virtual repository, for a read that stands for the write (R-NPM-029). It carries no
// addressed repository: such a read is decided on the target itself, so a scope must
// name the target and the lift of a scope on the virtual repository does not apply
// (Q-AUTHZ-163 lifts reads only).
func (rq *Request) WriteTarget(target *repository.Repository) *Request {
	c := *rq
	c.Repo = target
	c.via = qname.Repo{}
	return &c
}

// WithRepositoryFill returns a copy of the request whose fetches from a remote repository decide the populate check (R-AUTHZ-008) for a
// path the format's Classify places in no package anywhere in the repository, the repository-level coordinate of R-AUTHZ-005, rather
// than at the path. It is for a document that lists the packages of many names (a Conda subdir's index and its shards), asked by a caller
// whose read depends on the name: such a caller's grants name packages and no such path, and what it is served of the document is the
// format's to filter by name (formats/conda.md R-CONDA-015). A fetch of a path in a package is decided on that package as before, as is
// what the populate event records. A request derived from the copy (Member) keeps it, so the member requests of a virtual repository's
// view fetch so (R-CONDA-017); the plan itself reads PathInfo.NameFiltered.
func (rq *Request) WithRepositoryFill() *Request {
	c := *rq
	c.repositoryFill = true
	return &c
}

// RepositoryFill reports whether the request was made by WithRepositoryFill.
func (rq *Request) RepositoryFill() bool { return rq.repositoryFill }

// RepoRef is the addressed repository as the Host's calls name it: the numeric id
// of its row (an id that is not a number yields 0 and matches nothing), its key,
// class and format.
func (rq *Request) RepoRef() RepoRef {
	var n int64
	for i := range len(rq.Repo.ID) {
		if rq.Repo.ID[i] < '0' || rq.Repo.ID[i] > '9' {
			n = 0
			break
		}
		n = n*10 + int64(rq.Repo.ID[i]-'0')
	}
	return RepoRef{ID: n, Name: rq.Repo.Name, Class: rq.Repo.Class, Format: ID(rq.Repo.Format)}
}
