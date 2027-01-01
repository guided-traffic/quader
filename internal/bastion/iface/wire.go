package iface

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"net/http"
	"slices"
	"strings"
	"time"
)

// DecodeStrict decodes one JSON value into v and refuses an unknown member and
// trailing data. Equality of the interface versions is the rule (R-BAS-009), so
// a body with a member the reader does not know is a version problem, never
// something to skip. Both sides decode every body of the interface with it.
func DecodeStrict(r io.Reader, v any) error {
	dec := json.NewDecoder(r)
	dec.DisallowUnknownFields()
	if err := dec.Decode(v); err != nil {
		return fmt.Errorf("bastion interface body: %w", err)
	}
	if _, err := dec.Token(); !errors.Is(err, io.EOF) {
		return errors.New("bastion interface body: trailing data after the JSON value")
	}
	return nil
}

// Marshal encodes a body of the interface.
func Marshal(v any) ([]byte, error) {
	var b bytes.Buffer
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(v); err != nil {
		return nil, err
	}
	return bytes.TrimSuffix(b.Bytes(), []byte("\n")), nil
}

// MediaType is the content type of every body of the interface.
const MediaType = "application/json"

// Handshake is the answer of GET /api/v1/bastion/handshake (R-BAS-010).
type Handshake struct {
	// InterfaceVersion is the main installation's interface version.
	InterfaceVersion int `json:"interfaceVersion"`
	// Bastion is the registration the token belongs to.
	Bastion HandshakeBastion `json:"bastion"`
	// Installation describes the main installation.
	Installation HandshakeInstallation `json:"installation"`
	// ResponseBaseURL is the response base URL the main installation derived for
	// this request (R-OPS-005, R-EP-003). The Bastion requires it to equal its own
	// server.base_url (R-BAS-010).
	ResponseBaseURL string `json:"responseBaseUrl"`
	// AnonymousReads says an anonymous request reads something through the default endpoint: some repository's artifacts are public (R-AUTH-037, R-BAS-019).
	AnonymousReads bool `json:"anonymousReads"`
	// RecordDownloads is audit.record_downloads (R-BAS-016, R-BAS-039).
	RecordDownloads bool `json:"recordDownloads"`
	// Feed is the feed position at the time of the answer.
	Feed HandshakeFeed `json:"feed"`
	// ServerTime is the main installation's clock.
	ServerTime time.Time `json:"serverTime"`
	// Formats are the facts of every registered format with routes that matter to
	// the Bastion before or without a response of the main installation (R-BAS-057,
	// Q-BAS-170). The Bastion keeps the table until the next handshake.
	Formats HandshakeFormats `json:"formats"`
	// BoundRepository is the qualified name "<projectKey>/<repoKey>" the default
	// endpoint's host_roots binds the host of [Handshake.ResponseBaseURL] to
	// (R-EP-006, R-BAS-057, Q-BAS-178), absent when it binds none or the
	// repository's format declares no bound prefix.
	BoundRepository string `json:"boundRepository,omitempty"`
	// BoundFormat is the format of [Handshake.BoundRepository], the ID of its
	// entry in [Handshake.Formats], present exactly when BoundRepository is
	// (Q-BAS-563): the Bastion serves that entry's bound prefixes as the bound
	// repository.
	BoundFormat string `json:"boundFormat,omitempty"`
	// Configuration is the registration's configuration (R-BAS-093): its switches, the handover per blob among them, and
	// its limits. Always present; the Bastion refuses a handshake whose configuration breaks [Configuration.Validate].
	Configuration Configuration `json:"configuration"`
}

// HandshakeFormat is one entry of the handshake's format table (R-BAS-057): the
// facts the format declares in catalog.Facts, which reach every Bastion as data,
// so that the Bastion's code holds no knowledge of a format (Q-BAS-179).
type HandshakeFormat struct {
	// ID is the format's name, the format segment of /api/<format>/.
	ID string `json:"id"`
	// RegistryRoot is true for the one format whose routes the registry root /v2/
	// serves (R-BAS-051); the Bastion knows the format of a request below /v2/ by it.
	RegistryRoot bool `json:"registryRoot"`
	// ReplayHeaders are the headers a cached answer of the format replays besides
	// the core's representation headers (Q-BAS-171), in canonical form.
	ReplayHeaders []string `json:"replayHeaders"`
	// RateLimitedStatus is the status of the Bastion's own rate-limit refusals on
	// the format's family: 429 or 503 (R-BAS-056, R-BAS-058).
	RateLimitedStatus int `json:"rateLimitedStatus"`
	// RetryAfterMaxSeconds is the longest wait in seconds the Bastion's own refusals
	// on the format's family tell a client, in Retry-After and in the RateLimit
	// field's t (R-BAS-058, Q-BAS-310): 0 tells the true wait, which the detail of
	// the answer names in either case. Always present.
	RetryAfterMaxSeconds int `json:"retryAfterMaxSeconds"`
	// BoundPrefixes are the literal bound-host patterns of the format (R-EP-006),
	// paths from the host root: "/v2/" for the registry root.
	BoundPrefixes []string `json:"boundPrefixes"`
	// ErrorShape is the shape of every answer of the Bastion's own on the format's family (R-BAS-095, Q-BAS-337): its
	// refusal of a write, its limits and the table of R-BAS-029. Always present.
	ErrorShape ErrorShape `json:"errorShape"`
	// ReadWithBody are the format's read routes that take a body (R-BAS-095): a request whose method and escaped path
	// match an entry ([HandshakeFormat.ReadsWithBody]) is forwarded with its body; every other request of a method that
	// is not GET or HEAD is a write. Always present, [] when there are none.
	ReadWithBody []BodyRoute `json:"readWithBody"`
	// MatrixParameters is true for a format that reads matrix parameters after the repository key of its address,
	// /api/<format>/<project>/<key>;k=v/… (storage.md R-STOR-009, formats/maven.md Q-MVN-51): the Bastion reads such a path as
	// the address without them, as the main installation's dispatcher does ([qname.CutAddressMatrix]). Always present.
	MatrixParameters bool `json:"matrixParameters"`
	// PairedDocuments are the documents of the format that are published together with a detached signature of their bytes
	// (R-BAS-023, Q-BAS-45060): the Bastion fills and revalidates the two together and serves neither from its cache beside a
	// half of another generation. Always present, [] when there are none.
	PairedDocuments []DocumentPair `json:"pairedDocuments"`
	// ConstantRoutes are the paths of the format that answer every caller of every repository name alike (R-BAS-019,
	// Q-BAS-151980): the Bastion answers them itself ([HandshakeFormat.ConstantRoute]). Always present, [] when there are none, and
	// when the main installation's endpoint admits no request without a credential.
	ConstantRoutes []ConstantRoute `json:"constantRoutes"`
}

// MaxConstantBody is the largest body of a [ConstantRoute], the main installation's own bound (formats.MaxConstantBody).
const MaxConstantBody = 4096

// ConstantRoute is a GET route with one answer (architecture.md Q-ARCH-1500): a path pattern from the host root as [BodyRoute] has
// it, and the body with its media type, or the page of the main installation's web interface the route leads to.
type ConstantRoute struct {
	Path        string `json:"path"`
	ContentType string `json:"contentType"`
	Body        string `json:"body"`
	Page        string `json:"page"`
}

// valid reports whether the route is one fixed path below a repository of the format, /api/<id>/{project}/{repo}/ and literals without a
// placeholder or an escape, as the main installation declares it, with a page, or with a media type and a body within
// [MaxConstantBody], and not with both.
func (c ConstantRoute) valid(id string) bool {
	literal, below := strings.CutPrefix(c.Path, "/api/"+id+"/{project}/{repo}/")
	if !below || strings.ContainsAny(literal, "{}%") || !validPattern(c.Path) {
		return false
	}
	if c.Page != "" {
		return c.ContentType == "" && c.Body == ""
	}
	_, _, err := mime.ParseMediaType(c.ContentType)
	return err == nil && len(c.Body) <= MaxConstantBody
}

// checkConstantRoutes returns the error of the first constant route that is not valid or named twice.
func (f HandshakeFormat) checkConstantRoutes() error {
	paths := map[string]bool{}
	for _, c := range f.ConstantRoutes {
		if !c.valid(f.ID) || paths[c.Path] {
			return fmt.Errorf("bastion handshake: format %q has the constant route %q", f.ID, c.Path)
		}
		paths[c.Path] = true
	}
	return nil
}

// ConstantRoute finds the constant route a request of the method on the escaped path reaches, by GET or HEAD.
func (f HandshakeFormat) ConstantRoute(method, escapedPath string) (ConstantRoute, bool) {
	if method != http.MethodGet && method != http.MethodHead {
		return ConstantRoute{}, false
	}
	for _, c := range f.ConstantRoutes {
		if matchesPattern(c.Path, escapedPath) {
			return c, true
		}
	}
	return ConstantRoute{}, false
}

// DocumentPair names a document and its detached signature by the ends of their paths below the repository, such as
// "repodata/repomd.xml" and "repodata/repomd.xml.asc": the two of one root have the same path before the name.
type DocumentPair struct {
	Document  string `json:"document"`
	Signature string `json:"signature"`
}

// valid reports whether both names are paths of literal segments and differ.
func (p DocumentPair) valid() bool {
	return pairedName(p.Document) && pairedName(p.Signature) && p.Document != p.Signature
}

func pairedName(name string) bool {
	for seg := range strings.SplitSeq(name, "/") {
		if seg == "" || seg == "." || seg == ".." || strings.ContainsAny(seg, "%?#;{}\\ \t\r\n") {
			return false
		}
	}
	return true
}

// Pair finds the pair an escaped path below a repository belongs to: other is the path of its other half, signature says whether
// rest itself names the signature. ok is false for a path of no pair.
func (f HandshakeFormat) Pair(rest string) (other string, signature, ok bool) {
	for _, p := range f.PairedDocuments {
		if root, found := pairedRoot(rest, p.Document); found {
			return root + p.Signature, false, true
		}
		if root, found := pairedRoot(rest, p.Signature); found {
			return root + p.Document, true, true
		}
	}
	return "", false, false
}

// pairedRoot is what stands before name in a path that ends in it at a segment boundary.
func pairedRoot(rest, name string) (root string, ok bool) {
	root, ok = strings.CutSuffix(rest, name)
	return root, ok && (root == "" || strings.HasSuffix(root, "/"))
}

// ErrorShape is one of the shapes a Bastion renders its own answers in on a format's family (R-BAS-095, Q-BAS-337). A
// shape is a member of the interface: adding one raises [InterfaceVersion].
type ErrorShape string

// The error shapes. The body of each carries the answer's code and its detail; the status line is the error's.
const (
	// ErrorShapeProblem is problem details (RFC 9457), application/problem+json, the type about:blank.
	ErrorShapeProblem ErrorShape = "problem"
	// ErrorShapeNPM is {"error": "<detail>"}, application/json: npm prints the member error.
	ErrorShapeNPM ErrorShape = "npm"
	// ErrorShapeText is one line "<code>: <detail>", text/plain; charset=utf-8.
	ErrorShapeText ErrorShape = "text"
	// ErrorShapeDistribution is the error list of the OCI distribution specification:
	// {"errors": [{"code": "<registry code>", "message": "<detail>", "detail": {"code": "<code>"}}]}.
	ErrorShapeDistribution ErrorShape = "distribution"
	// ErrorShapeGalaxy is the error list of a Galaxy's API:
	// {"errors": [{"status": "<status>", "code": "<code>", "title": "<status phrase>.", "detail": "<detail>"}]}, which
	// ansible-galaxy reads and problem details are not (measured 2026-11-26, Q-BAS-337).
	ErrorShapeGalaxy ErrorShape = "galaxy"
	// ErrorShapePub is the error of a pub repository's API: {"error": {"code": "<code>", "message": "<detail>"}},
	// application/vnd.pub.v2+json, and on a 401 and a 403 the challenge WWW-Authenticate: Bearer realm="pub",
	// message="<detail>", the only text dart pub prints of either (formats/pub.md R-PUB-023, Q-PUB-11).
	ErrorShapePub ErrorShape = "pub"
	// ErrorShapeErlangTerm is the error of a Hex repository (formats/hex.md R-HEX-026, Q-HEX-8120): below <repository>/api/ the
	// Erlang external term #{<<"message">> => <<"<detail>">>, <<"status">> => <status>}, application/vnd.hex+erlang, the one
	// form Mix reads an error in; on every other path of the repository the line of the shape text.
	ErrorShapeErlangTerm ErrorShape = "erlang-term"
)

// Valid reports whether s is one of the seven shapes.
func (s ErrorShape) Valid() bool {
	switch s {
	case ErrorShapeProblem, ErrorShapeNPM, ErrorShapeText, ErrorShapeDistribution, ErrorShapeGalaxy, ErrorShapePub, ErrorShapeErlangTerm:
		return true
	}
	return false
}

// BodyRoute is one read route that takes a body (R-BAS-095): a method other than GET and HEAD and a path pattern from the
// host root whose segments are literal or a placeholder "{name}" that stands for one non-empty segment, as the main
// installation's router matches a route: "/api/npm/{project}/{repo}/-/npm/v1/security/advisories/bulk", "/v2/_token".
type BodyRoute struct {
	Method string `json:"method"`
	Path   string `json:"path"`
}

// valid reports whether the route has a method of token characters other than GET and HEAD and a pattern from the root
// whose placeholders are whole segments.
func (b BodyRoute) valid() bool {
	if b.Method == "" || b.Method == http.MethodGet || b.Method == http.MethodHead || strings.ToUpper(b.Method) != b.Method ||
		strings.ContainsAny(b.Method, " \t\r\n/:;,") {
		return false
	}
	return validPattern(b.Path)
}

// validPattern reports whether a path pattern starts at the root and has whole literal segments and placeholders alone.
func validPattern(pattern string) bool {
	if !strings.HasPrefix(pattern, "/") {
		return false
	}
	for _, seg := range strings.Split(pattern[1:], "/") {
		inner, isParam := strings.CutPrefix(seg, "{")
		if isParam {
			inner, isParam = strings.CutSuffix(inner, "}")
			if !isParam || inner == "" || strings.ContainsAny(inner, "{}.") {
				return false
			}
			continue
		}
		if seg == "" || seg == "." || seg == ".." || strings.ContainsAny(seg, "{}") {
			return false
		}
	}
	return true
}

// matches reports whether an escaped path is matched by the route's pattern: the same number of segments, a literal
// segment byte for byte, a placeholder any non-empty segment. A path that spells a literal segment encoded does not match:
// the request is then a write and refused, so a spelling the table does not name fails closed.
func (b BodyRoute) matches(escapedPath string) bool { return matchesPattern(b.Path, escapedPath) }

// matchesPattern is that comparison for the pattern of any route.
func matchesPattern(pattern, escapedPath string) bool {
	if !strings.HasPrefix(escapedPath, "/") {
		return false
	}
	pat, got := strings.Split(pattern[1:], "/"), strings.Split(escapedPath[1:], "/")
	if len(pat) != len(got) {
		return false
	}
	for i, seg := range pat {
		if strings.HasPrefix(seg, "{") {
			if got[i] == "" {
				return false
			}
			continue
		}
		if got[i] != seg {
			return false
		}
	}
	return true
}

// ReadsWithBody reports whether a request of the method on the escaped path is one of the format's read routes that take a
// body (R-BAS-095).
func (f HandshakeFormat) ReadsWithBody(method, escapedPath string) bool {
	for _, b := range f.ReadWithBody {
		if b.Method == method && b.matches(escapedPath) {
			return true
		}
	}
	return false
}

// HandshakeFormats is the handshake's format table.
type HandshakeFormats []HandshakeFormat

// CapRetryAfter returns the wait a client of the format is told for a wait of d:
// d, or RetryAfterMaxSeconds when that is set and shorter (R-BAS-058).
func (f HandshakeFormat) CapRetryAfter(d time.Duration) time.Duration {
	if f.RetryAfterMaxSeconds > 0 {
		return min(d, time.Duration(f.RetryAfterMaxSeconds)*time.Second)
	}
	return d
}

// Lookup returns the entry of the format id, or the defaults of R-BAS-057 for a
// format the table does not name: no replay headers, the rate-limit status 429,
// the true wait, the shape problem and no read route with a body.
func (t HandshakeFormats) Lookup(id string) HandshakeFormat {
	for _, f := range t {
		if f.ID == id {
			return f
		}
	}
	return HandshakeFormat{ID: id, RateLimitedStatus: http.StatusTooManyRequests, ErrorShape: ErrorShapeProblem}
}

// RegistryRoot returns the entry of the format that declares the registry root;
// ok is false when the table names none, and the Bastion then serves nothing
// below /v2/.
func (t HandshakeFormats) RegistryRoot() (HandshakeFormat, bool) {
	for _, f := range t {
		if f.RegistryRoot {
			return f, true
		}
	}
	return HandshakeFormat{}, false
}

// Validate checks the table as the Bastion reads it: every entry has an ID, once;
// at most one declares the registry root; a rate-limit status is 429 or 503; the
// longest wait is not negative; a replay header is a canonical header name without the prefix "Quader-"; a bound
// prefix starts with "/"; the error shape is one of the seven; a read route with a body has a method other than GET and
// HEAD and a pattern of whole segments; a pair names two documents by literal paths, and no document belongs to two pairs; a constant
// route is a pattern below the format's addresses, named once, with a page or a typed body within its bound. The main installation's catalog holds the formats to
// stricter rules (catalog.BastionFacts); this is what the Bastion relies on.
func (t HandshakeFormats) Validate() error {
	seen := map[string]bool{}
	roots := 0
	for _, f := range t {
		switch {
		case f.ID == "" || seen[f.ID]:
			return fmt.Errorf("bastion handshake: the format table names %q twice or without an ID", f.ID)
		case f.RateLimitedStatus != http.StatusTooManyRequests && f.RateLimitedStatus != http.StatusServiceUnavailable:
			return fmt.Errorf("bastion handshake: format %q has the rate-limit status %d", f.ID, f.RateLimitedStatus)
		case f.RetryAfterMaxSeconds < 0:
			return fmt.Errorf("bastion handshake: format %q has the longest wait %d s", f.ID, f.RetryAfterMaxSeconds)
		case !f.ErrorShape.Valid():
			return fmt.Errorf("bastion handshake: format %q has the error shape %q", f.ID, f.ErrorShape)
		}
		for _, b := range f.ReadWithBody {
			if !b.valid() {
				return fmt.Errorf("bastion handshake: format %q has the read route with a body %s %q", f.ID, b.Method, b.Path)
			}
		}
		names := map[string]bool{}
		for _, p := range f.PairedDocuments {
			if !p.valid() || names[p.Document] || names[p.Signature] {
				return fmt.Errorf("bastion handshake: format %q pairs the document %q with the signature %q", f.ID, p.Document, p.Signature)
			}
			names[p.Document], names[p.Signature] = true, true
		}
		if err := f.checkConstantRoutes(); err != nil {
			return err
		}
		seen[f.ID] = true
		if f.RegistryRoot {
			roots++
		}
		for _, h := range f.ReplayHeaders {
			if h == "" || http.CanonicalHeaderKey(h) != h || strings.ContainsAny(h, " \t\r\n:") || strings.HasPrefix(h, "Quader-") {
				return fmt.Errorf("bastion handshake: format %q replays the header %q", f.ID, h)
			}
		}
		for _, p := range f.BoundPrefixes {
			if !strings.HasPrefix(p, "/") {
				return fmt.Errorf("bastion handshake: format %q has the bound prefix %q", f.ID, p)
			}
		}
	}
	if roots > 1 {
		return errors.New("bastion handshake: more than one format declares the registry root")
	}
	return nil
}

// ValidateBinding checks the binding as the Bastion reads it (R-BAS-057, Q-BAS-563): [Handshake.BoundRepository] and
// [Handshake.BoundFormat] come together, and the format is an entry of the table that declares a bound prefix. A binding the
// Bastion could not classify by is a broken answer, like a format table it cannot rely on.
func (h Handshake) ValidateBinding() error {
	switch {
	case h.BoundRepository == "" && h.BoundFormat == "":
		return nil
	case h.BoundRepository == "" || h.BoundFormat == "":
		return fmt.Errorf("bastion handshake: the binding names the repository %q and the format %q; both or neither", h.BoundRepository, h.BoundFormat)
	}
	for _, f := range h.Formats {
		if f.ID == h.BoundFormat && len(f.BoundPrefixes) > 0 {
			return nil
		}
	}
	return fmt.Errorf("bastion handshake: the bound format %q is no entry of the table with a bound prefix", h.BoundFormat)
}

// HandshakeBastion identifies the registration and the token in use.
type HandshakeBastion struct {
	Name           string    `json:"name"`
	TokenID        string    `json:"tokenId"`
	TokenExpiresAt time.Time `json:"tokenExpiresAt"`
}

// HandshakeInstallation describes the main installation.
type HandshakeInstallation struct {
	BaseURL string `json:"baseUrl"`
	Release string `json:"release"`
}

// HandshakeFeed carries the feed position of the handshake.
type HandshakeFeed struct {
	// Cursor is a [Cursor] in wire form.
	Cursor string `json:"cursor"`
}

// CheckRequest is the body of POST /api/v1/bastion/check (R-BAS-011).
type CheckRequest struct {
	// Credential is the token string the caller presented, or null for an
	// anonymous caller. The field is always present.
	Credential *string `json:"credential"`
	// ClientAddress is the caller's address as the Bastion determined it
	// (R-BAS-019); the failed-credential throttle and token.rejected count
	// against it.
	ClientAddress string `json:"clientAddress"`
	// Repository is the qualified repository name "<projectKey>/<repoKey>" to
	// answer for. A name without a project is refused with 422
	// validation_failed at /repository (R-BAS-011).
	Repository string `json:"repository"`
}

// CheckAnswer is the answer of the check (R-BAS-011).
type CheckAnswer struct {
	Subject Subject `json:"subject"`
	// Repository is the caller's shape on the repository the request names,
	// absent for a subject that cannot be used.
	Repository *RepositoryRead `json:"repository,omitempty"`
}

// RepositoryRead is the shape of a subject on one repository and, for none, the
// status the caller would receive for a read of it (R-BAS-011, R-BAS-012).
type RepositoryRead struct {
	Read Read `json:"read"`
	// Status is 401, 403 or 404, set with [ReadNone] only.
	Status int `json:"status,omitempty"`
}

// FeedKind is the kind of a feed entry (R-BAS-015).
type FeedKind string

// The feed entry kinds. A kind is a member of the interface: adding one raises
// [InterfaceVersion].
const (
	// FeedToken: the tokens listed in Tokens are revoked.
	FeedToken FeedKind = "token"
	// FeedPrincipal: the principals listed in Principals can no longer be used
	// as before (disabled, deleted, a member removed, a binding removed), or a
	// group they joined may carry another rule at a Bastion's place (Q-BAS-553).
	FeedPrincipal FeedKind = "principal"
	// FeedGrants: every permission answer of every caller is stale.
	FeedGrants FeedKind = "grants"
	// FeedSettings: a setting the handshake reports changed; the Bastion
	// handshakes again. When anonymous access was switched off, the same audit
	// event also yields a grants entry.
	FeedSettings FeedKind = "settings"
	// FeedContent: content was withdrawn from the repositories in Repositories,
	// the repository itself and every virtual repository that includes it,
	// recursively.
	FeedContent FeedKind = "content"
	// FeedCatalogue: the public catalogue of a registration changed (R-BAS-101). A Bastion whose web interface is on reads
	// its change list ([PathCatalogue]) at once instead of at its next poll; the entry names no registration, so every such
	// Bastion reads, and one whose catalogue did not change gets an empty list.
	FeedCatalogue FeedKind = "catalogue"
	// FeedRule: the rules of a Bastion's place listed in Rules may no longer be the ones their callers are charged against
	// (R-BAS-096, Q-BAS-553): a rule was deleted, or a rule was created that ranks above them. Every answer whose subject names
	// one of them ([SubjectLimits.Rule]) is stale, so the caller's next request asks again and learns its rule.
	FeedRule FeedKind = "rule"
)

// Valid reports whether k is one of the seven kinds.
func (k FeedKind) Valid() bool {
	switch k {
	case FeedToken, FeedPrincipal, FeedGrants, FeedSettings, FeedContent, FeedCatalogue, FeedRule:
		return true
	}
	return false
}

// FeedEntry is one entry of the feed. ID is the audit event's ID, so the Bastion
// skips the IDs it applied (the lookback re-reads entries, R-BAS-015). An event
// that yields a second entry (settings and grants) gives it the ID
// "<event ID>:1", a third "<event ID>:2", so every entry has an ID of its own
// and the same event always yields the same IDs. Entries
// carry IDs and qualified repository names, never names or secrets. Exactly one of the
// lists is set, by Kind: Tokens for token, Principals for principal,
// Repositories for content, Rules for rule, none for grants and settings.
type FeedEntry struct {
	ID           string    `json:"id"`
	At           time.Time `json:"at"`
	Kind         FeedKind  `json:"kind"`
	Tokens       []string  `json:"tokens,omitempty"`
	Principals   []string  `json:"principals,omitempty"`
	Repositories []string  `json:"repositories,omitempty"`
	Rules        []string  `json:"rules,omitempty"`
}

// FeedAnswer is the answer of GET /api/v1/bastion/feed (R-BAS-015).
type FeedAnswer struct {
	Entries []FeedEntry `json:"entries"`
	// Cursor is where the next read starts, a [Cursor] in wire form: the last entry returned after the request's
	// cursor; without one the request's cursor when it names an entry, and for a request that names a time the newest
	// entry behind it, else the main installation's time of this read (R-BAS-015). The Bastion takes it as it is.
	Cursor string `json:"cursor"`
	// More is true when the limit cut the answer.
	More bool `json:"more"`
	// Reset is true when the cursor is no longer valid: the Bastion drops every
	// answer and takes Cursor.
	Reset bool `json:"reset"`
}

// DownloadsRequest is the body of POST /api/v1/bastion/downloads (R-BAS-016): the
// reporting batch, which carries download events, usage and the replica's status
// (R-LIM-045). A batch without an event is valid: usage and status are reported
// whether or not downloads are recorded.
type DownloadsRequest struct {
	// Stream and Sequence are the batch's number (Q-BAS-30161): Stream is a UUID of the start of the replica's process, Sequence counts
	// its numbered batches from 1. They cover the events, the dropped count and the usage ([DownloadsRequest.Counts]): a replica sends
	// one such batch after the other and one it got no answer for again, unchanged, beside its new status; the main installation takes
	// each number of a stream once. A batch with none of the three, or only with spooled events, carries none.
	Stream   string `json:"stream,omitempty"`
	Sequence int64  `json:"sequence,omitempty"`
	// Events are at most bastions.downloads.max_batch events; empty while
	// recordDownloads is false.
	Events []DownloadEvent `json:"events"`
	// Dropped counts the events the Bastion lost since DroppedSince.
	Dropped int `json:"dropped"`
	// DroppedSince is the start of the period Dropped counts, set with a
	// non-zero Dropped.
	DroppedSince *time.Time `json:"droppedSince,omitempty"`
	// Usage is what the Bastion counted per subject since the last batch (R-LIM-045).
	Usage UsageReport `json:"usage"`
	// Status is the sending replica's state (R-UI-240).
	Status ReplicaStatus `json:"status"`
	// Served is one part of the downloads the replica served from its cache, counted per content (R-BAS-140), present about every
	// [ServedEvery] and absent from every other batch.
	Served *ServedReport `json:"served,omitempty"`
}

// Counts reports whether the batch holds what its number covers: an event without an ID of its own, a dropped count or usage.
func (r DownloadsRequest) Counts() bool {
	return r.Dropped != 0 || !r.Usage.Empty() || slices.ContainsFunc(r.Events, func(e DownloadEvent) bool { return e.ID == "" })
}

// ValidateNumber checks that a batch which counts something, and no other, has a lowercase UUID as its stream and a sequence from 1, and
// that a numbered batch holds no event with an ID: each event is taken once by one of the two.
func (r DownloadsRequest) ValidateNumber() error {
	counts := r.Counts()
	if named := servedUUID.MatchString(r.Stream) && r.Sequence > 0; named != counts || (!named && (r.Stream != "" || r.Sequence != 0)) {
		return fmt.Errorf("bastion downloads: a batch with an event without an id, a dropped count or usage, and no other, needs a lowercase UUID as its stream and a sequence from 1")
	}
	if counts && slices.ContainsFunc(r.Events, func(e DownloadEvent) bool { return e.ID != "" }) {
		return fmt.Errorf("bastion downloads: a numbered batch holds an event with an id")
	}
	return nil
}

// DownloadEvent is one artifact the Bastion served from its cache (R-BAS-016,
// R-BAS-039). The Bastion knows no item path; Path is the request path.
type DownloadEvent struct {
	// ID is the UUID a replica gives the event when it spools it (R-BAS-039), carried unchanged by every later delivery of the spool's
	// line; the main installation records an ID once (Q-BAS-546). Empty for an event of a numbered batch.
	ID string    `json:"id,omitempty"`
	At time.Time `json:"at"`
	// TokenID and PrincipalID are empty for an anonymous caller.
	TokenID       string `json:"tokenId,omitempty"`
	PrincipalID   string `json:"principalId,omitempty"`
	ClientAddress string `json:"clientAddress"`
	// Repository is the qualified name "<projectKey>/<repoKey>".
	Repository string `json:"repository"`
	Path       string `json:"path"`
	SHA256     string `json:"sha256"`
	UserAgent  string `json:"userAgent,omitempty"`
	Replica    string `json:"replica"`
	// LinkID is the link's ID of a file served through a link (R-BAS-139, storage.md R-STOR-113), empty for every other caller. Path
	// is then the link route without the link, /files/-/<name>: the link itself never leaves the Bastion.
	LinkID string `json:"linkId,omitempty"`
}
