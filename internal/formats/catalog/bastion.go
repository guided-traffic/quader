package catalog

import (
	"fmt"
	"net/http"
	"net/textproto"
	"slices"
	"strings"
	"time"
)

// BastionFacts are what a Bastion needs to know of a format before, or without, a response of the main installation
// (bastion.md R-BAS-057, R-BAS-058, ADR-238, ADR-299): the headers a cached answer of the format replays besides the core's,
// the status the format answers a rate limit with, and the longest wait its clients are told. They reach every Bastion in the
// handshake's format table, so the Bastion's code holds no knowledge of a format. The zero value is a format with no protocol
// header of its own that answers a rate limit 429, tells its clients the true wait, has no read route that takes a body and
// whose Bastion refusals are problem details; kit check 19 holds every format to a declared ErrorShape.
type BastionFacts struct {
	// ReplayHeaders are the response headers of the format's content routes that a cached answer replays besides the core's
	// [RepresentationHeaders]: the protocol headers every reader of the answer may receive (OCI's Docker-Content-Digest and the
	// Link of a page). Each is a valid header name in net/http's canonical form (http.CanonicalHeaderKey), at most once, and
	// none is a representation or per-request header of the core ([RepresentationHeaders], [PerRequestHeaders]), a hop-by-hop
	// header, Set-Cookie, or a header with the prefix "Quader-". Kit check 19 fails a content route that answers with a header
	// none of the three lists names: a Bastion's cached answer would drop it (R-BAS-058).
	ReplayHeaders []string
	// RateLimitedStatus is the status the format's WriteError answers a rate limit (an error of the kind RateLimited) with, and so
	// the status of a Bastion's own rate-limit refusals on the format's family: 0 stands for 429; otherwise 429 or 503. The ClamAV
	// definitions declare 503, because freshclam puts a 429 on a cool-down of hours (formats/clamav.md R-CLAMAV-005). Kit check 19
	// holds WriteError to it.
	RateLimitedStatus int
	// RetryAfterMax is the longest wait a client of the format is told, in Retry-After and in the RateLimit field's t, whatever
	// the wait is (bastion.md R-BAS-058, Q-BAS-310): 0 tells the true wait; otherwise whole seconds, at least one. It is the cap
	// the format's WriteError applies at the main installation, declared so that a Bastion's own refusals (its limits, its
	// block, its failed-authentication timeout) apply the same one: NuGet and Ansible Galaxy declare 30 s, because their
	// clients count a wait against the timeout of the whole command (formats/nuget.md R-NUGET-002), and Conan declares 30 s,
	// because its client reports nothing while it waits (formats/conan.md R-CONAN-010). The true wait stays in the detail of
	// the answer. Kit check 19 holds WriteError to it.
	RetryAfterMax time.Duration
	// ErrorShape is the shape a Bastion renders its own answers in on the format's family (bastion.md R-BAS-095, Q-BAS-337):
	// its refusal of a write, its limits and the table of R-BAS-029. It is the shape of the body the format's clients print a
	// reason from. "" stands for problem; kit check 19 requires a format to declare it.
	ErrorShape ErrorShape
	// ReadWithBody are the format's routes of a method other than GET and HEAD that read (bastion.md R-BAS-095): a Bastion
	// forwards a request that matches one with its body and refuses every other such request as a write. Each is the
	// method and a pattern below the repository whose segments are literal or "{name}", one segment; a route with an
	// optional part is listed once per spelling. Kit check 19 holds the list equal to the format's routes of a writing
	// method whose kind is a read.
	ReadWithBody []BodyRoute
	// PairedDocuments are the documents the format publishes together with a detached signature of their bytes (bastion.md
	// R-BAS-023, Q-BAS-45060): a Bastion fills and revalidates the two together, so that it never serves one with the other of
	// another generation. Each name is the end of the document's path below the repository, whole literal segments, and the two
	// of one root have the same path before it. The main installation replaces both in one step; a pair whose halves it replaces
	// apart is none. Kit check 19 holds each name to the example of a Metadata route.
	PairedDocuments []DocumentPair
}

// DocumentPair is a document and its detached signature: "repodata/repomd.xml" and "repodata/repomd.xml.asc".
type DocumentPair struct {
	Document  string
	Signature string
}

// validPairs reports whether every pair names two documents by literal segments and no name stands twice.
func validPairs(pairs []DocumentPair) bool {
	seen := map[string]bool{}
	for _, p := range pairs {
		for _, name := range []string{p.Document, p.Signature} {
			if seen[name] {
				return false
			}
			seen[name] = true
			for seg := range strings.SplitSeq(name, "/") {
				if seg == "" || seg == "." || seg == ".." || strings.ContainsAny(seg, "%?#;{}\\ \t\r\n") {
					return false
				}
			}
		}
	}
	return true
}

// ErrorShape is one of the shapes of a Bastion's own answers (bastion.md R-BAS-095, Q-BAS-337); the values are the
// interface's (iface.ErrorShape).
type ErrorShape string

// The error shapes.
const (
	// ShapeProblem is problem details (RFC 9457).
	ShapeProblem ErrorShape = "problem"
	// ShapeNPM is {"error": "<detail>"}, which npm prints.
	ShapeNPM ErrorShape = "npm"
	// ShapeText is one line "<code>: <detail>" of text/plain.
	ShapeText ErrorShape = "text"
	// ShapeDistribution is the error list of the OCI distribution specification.
	ShapeDistribution ErrorShape = "distribution"
	// ShapeGalaxy is the error list of a Galaxy's API, which ansible-galaxy reads.
	ShapeGalaxy ErrorShape = "galaxy"
	// ShapePub is a pub repository's error, {"error": {"code", "message"}}, with the challenge Bearer realm="pub" that carries the
	// detail on a 401 and a 403, which dart pub prints (formats/pub.md R-PUB-023).
	ShapePub ErrorShape = "pub"
	// ShapeErlangTerm is a Hex repository's error (formats/hex.md R-HEX-026): below <repository>/api/ the Erlang external term
	// with "message" and "status", which Mix prints, and the line of ShapeText on every other path.
	ShapeErlangTerm ErrorShape = "erlang-term"
)

// Shape returns the declared error shape, or problem when none is declared.
func (b BastionFacts) Shape() ErrorShape {
	if b.ErrorShape == "" {
		return ShapeProblem
	}
	return b.ErrorShape
}

// ErrorShapes are the seven shapes.
func ErrorShapes() []ErrorShape {
	return []ErrorShape{ShapeProblem, ShapeNPM, ShapeText, ShapeDistribution, ShapeGalaxy, ShapePub, ShapeErlangTerm}
}

// BodyRoute is a read route that takes a body: the method and the path pattern below the repository,
// "/-/npm/v1/security/advisories/bulk".
type BodyRoute struct {
	Method   string
	Template string
}

// Matches reports whether a repository-relative escaped path is matched by the pattern: as many segments, a literal one
// byte for byte, "{name}" any non-empty one.
func (b BodyRoute) Matches(escapedPath string) bool {
	if !strings.HasPrefix(escapedPath, "/") || !strings.HasPrefix(b.Template, "/") {
		return false
	}
	pat, got := strings.Split(b.Template[1:], "/"), strings.Split(escapedPath[1:], "/")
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
		if seg != got[i] {
			return false
		}
	}
	return true
}

// validBodyRoute reports whether a read route with a body has a writing method and a pattern of whole segments.
func validBodyRoute(b BodyRoute) bool {
	switch b.Method {
	case http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete:
	default:
		return false
	}
	if !strings.HasPrefix(b.Template, "/") {
		return false
	}
	for _, seg := range strings.Split(b.Template[1:], "/") {
		if inner, ok := strings.CutPrefix(seg, "{"); ok {
			name, closed := strings.CutSuffix(inner, "}")
			if !closed || name == "" || strings.ContainsAny(name, "{}.[]") {
				return false
			}
			continue
		}
		if seg == "" || seg == "." || seg == ".." || strings.ContainsAny(seg, "{}[]") {
			return false
		}
	}
	return true
}

// CapRetryAfter returns the wait a client of the format is told for a wait of d: d, or RetryAfterMax when that is set and
// shorter.
func (b BastionFacts) CapRetryAfter(d time.Duration) time.Duration {
	if b.RetryAfterMax > 0 {
		return min(d, b.RetryAfterMax)
	}
	return d
}

// RateLimited returns the status of a rate limit of the format: RateLimitedStatus, or 429 when it is 0.
func (b BastionFacts) RateLimited() int {
	if b.RateLimitedStatus == 0 {
		return http.StatusTooManyRequests
	}
	return b.RateLimitedStatus
}

// RepresentationHeaders are the response headers of the core that describe the representation of a content route's answer
// (bastion.md R-BAS-022, R-BAS-058, Q-BAS-181): the representation metadata and validators of RFC 9110 that the core or a
// format sets for every reader alike, and the content headers of R-ARCH-007 that formats.ServeRoute puts on every Download,
// Metadata, Computed and Volatile answer. A Bastion's cached answer replays them for every format, with the format's
// [BastionFacts.ReplayHeaders]; a format declares none of them. The names are canonical (http.CanonicalHeaderKey: "Etag").
func RepresentationHeaders() []string {
	return []string{
		"Content-Type", "Content-Encoding", "Content-Language", "Content-Disposition", "Etag", "Last-Modified", "Cache-Control",
		"Expires", "Vary", "Repr-Digest",
		"X-Content-Type-Options", "Content-Security-Policy", "Cross-Origin-Resource-Policy",
	}
}

// PerRequestHeaders are the response headers of the core that belong to one answer and are never replayed from a cache
// (bastion.md R-BAS-021, R-BAS-058, Q-BAS-181): the framing a server computes for each answer it writes (Content-Length,
// Content-Range, Accept-Ranges, Date, Age), the request ID and the replica that answered (R-OPS-002), the cache state of
// the remote engine (Cache-Status), the rate-limit field Retry-After, and the member of a virtual repository that answered
// (Quader-Resolved-From, R-REPO-019). A Bastion computes the framing of its own answers and drops the others from a hit; a
// format declares none of them. The names are canonical.
func PerRequestHeaders() []string {
	return []string{
		"Content-Length", "Content-Range", "Accept-Ranges", "Date", "Age",
		"X-Request-Id", "X-Quader-Replica", "Cache-Status", "Retry-After", "Quader-Resolved-From",
	}
}

// neverReplayed are the response headers no cache replays and no format may declare: the hop-by-hop headers of RFC 9110
// section 7.6.1 and cookies.
func neverReplayed() []string {
	return []string{
		"Connection", "Keep-Alive", "Proxy-Authenticate", "Proxy-Authorization", "Proxy-Connection", "Te", "Trailer",
		"Transfer-Encoding", "Upgrade", "Set-Cookie",
	}
}

// reservedHeaderPrefix starts every header Quader names itself: the Bastion interface's (Quader-Bastion-) and the core's own
// (Quader-Resolved-From). No format declares one.
const reservedHeaderPrefix = "Quader-"

// checkBastion applies the rules of [BastionFacts] to a format's facts.
func checkBastion(f Facts) error {
	if f.Bastion.ErrorShape != "" && !slices.Contains(ErrorShapes(), f.Bastion.ErrorShape) {
		return fmt.Errorf("%q declares the error shape %q; declare one of problem, npm, text, distribution, galaxy, pub and erlang-term, the shape its clients print a reason from (R-BAS-095)", f.ID, f.Bastion.ErrorShape)
	}
	seenRoutes := map[BodyRoute]bool{}
	for _, b := range f.Bastion.ReadWithBody {
		if !validBodyRoute(b) || seenRoutes[b] {
			return fmt.Errorf("%q declares the read route with a body %s %q; a writing method and a pattern of literal and {name} segments, once (R-BAS-095)", f.ID, b.Method, b.Template)
		}
		seenRoutes[b] = true
	}
	if !validPairs(f.Bastion.PairedDocuments) {
		return fmt.Errorf("%q declares the paired documents %v; a pair names a document and its signature by literal segments below the repository, each once (R-BAS-023)", f.ID, f.Bastion.PairedDocuments)
	}
	switch f.Bastion.RateLimitedStatus {
	case 0, http.StatusTooManyRequests, http.StatusServiceUnavailable:
	default:
		return fmt.Errorf("%q declares the rate-limit status %d; a rate limit answers 429 or 503 (R-BAS-058)", f.ID, f.Bastion.RateLimitedStatus)
	}
	if m := f.Bastion.RetryAfterMax; m < 0 || m%time.Second != 0 {
		return fmt.Errorf("%q declares the longest wait %s; it is 0 (the true wait) or whole seconds (R-BAS-058)", f.ID, m)
	}
	core := slices.Concat(RepresentationHeaders(), PerRequestHeaders(), neverReplayed())
	seen := map[string]bool{}
	for _, h := range f.Bastion.ReplayHeaders {
		switch {
		case !validHeaderName(h):
			return fmt.Errorf("%q declares the replay header %q, which is no header name (R-BAS-058)", f.ID, h)
		case textproto.CanonicalMIMEHeaderKey(h) != h:
			return fmt.Errorf("%q declares the replay header %q; write it in canonical form, %q (R-BAS-058)", f.ID, h, textproto.CanonicalMIMEHeaderKey(h))
		case seen[h]:
			return fmt.Errorf("%q declares the replay header %q twice", f.ID, h)
		case strings.HasPrefix(h, reservedHeaderPrefix):
			return fmt.Errorf("%q declares the replay header %q; a header with the prefix %q is Quader's own, never a format's (R-BAS-058)", f.ID, h, reservedHeaderPrefix)
		case slices.Contains(core, h):
			return fmt.Errorf("%q declares the replay header %q, which is the core's: a cache replays or drops it whatever the format says (R-BAS-058)", f.ID, h)
		}
		seen[h] = true
	}
	return nil
}

// validHeaderName reports whether s is a field name of RFC 9110 section 5.1: one or more token characters.
func validHeaderName(s string) bool {
	if s == "" {
		return false
	}
	for i := range len(s) {
		c := s[i]
		switch {
		case c >= 'a' && c <= 'z', c >= 'A' && c <= 'Z', c >= '0' && c <= '9':
		case strings.IndexByte("!#$%&'*+-.^_`|~", c) >= 0:
		default:
			return false
		}
	}
	return true
}
