// Package discover is the contract between the mirror engine (internal/mirror) and a format whose remote adapter can
// discover the packages of its upstream: repositories-and-proxy.md R-REPO-050 to R-REPO-055, the format pages' sections
// "Mirror discovery", architecture.md Q-ARCH-284 and ADR-152.
//
// It is a leaf: it imports the standard library only, so that the format contract (internal/formats, an edge package),
// the formats themselves and the engine (a domain package) all speak its types. A format implements [Lister] on its
// remote adapter; formats.CapabilitiesOf finds it when the format registers (formats.RemoteCaps.Mirror), and the engine
// reaches it through the composition root. The engine lends the format an [Upstream] for one pass: every request a
// format sends for discovery goes through it, so the egress rules, the credential policy, the background share of the
// fetch budget and the throttling of R-REPO-054 apply to it as they apply to the engine's own fills.
//
// The rules a format follows:
//
//   - Names are normalized by the format's name rule and checked against [Scope.Admits] before they are returned: a name
//     the patterns or a claim refuse is never returned, and no request is sent for it.
//   - A rate-limit answer of the upstream reaches the format as an error for which [AsRateLimited] reports true. The
//     format returns it unchanged or wrapped with %w and sends nothing more in that call: the engine waits, halves its
//     window and calls again with the same request (R-REPO-054).
//   - A [Cursor] is the format's own JSON, at most [MaxCursorBytes]; the engine stores it and hands it back, never reads it.
//   - Calls are idempotent: after a drain or a crash the engine repeats the last call with the cursor it had stored.
//
// The upstream catalogue's browsing calls ([Catalogue], catalogue.go, remote-curation.md R-CUR-007) live here for the same reason: a
// person's view of an upstream and a mirror's discovery are one notion, which a format implements in the same remote adapter.
package discover

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// Method is a way of discovering the names of an upstream (R-REPO-051).
type Method string

// The methods. [Order] is the order in which `discovery: auto` tries them.
const (
	// MethodFeed reads an append-only change feed or catalog with a position: a full pass from its beginning, an
	// incremental pass after the cursor of the last complete pass (npm's replication service, NuGet's catalog).
	MethodFeed Method = "feed"
	// MethodListing reads a paged listing of every package; every pass is full (NuGet's search).
	MethodListing Method = "listing"
	// MethodNames takes the include patterns without a wildcard as exact names; every pass is full. The engine adds the
	// names of the packages the repository holds in every full pass, whatever the method.
	MethodNames Method = "names"
)

// Order returns the methods in the order `discovery: auto` tries them.
func Order() []Method { return []Method{MethodFeed, MethodListing, MethodNames} }

// Valid reports whether m is one of the methods.
func (m Method) Valid() bool { return m == MethodFeed || m == MethodListing || m == MethodNames }

// Reach is what the lines of a mirror's scope (`remote.mirror.include`) reach in a format's upstreams, so that a form says what to write
// into them (R-UI-021, api-and-ui.md Q-UI-2591).
type Reach string

const (
	// ReachList: the mirror reads the upstream's feed or listing. A line may hold a wildcard, and an empty scope is every package.
	ReachList Reach = "list"
	// ReachSearch: a line with a wildcard is looked up in the upstream's search; there is no list of every package to read.
	ReachSearch Reach = "search"
	// ReachNames: only whole names. A line with a wildcard is passed over, and an empty scope discovers nothing new.
	ReachNames Reach = "names"
	// ReachUpstream: ReachList or ReachNames, by what [Lister.MirrorMethods] finds at the repository's upstream or in its settings.
	ReachUpstream Reach = "upstream"
)

// PassKind is whether a pass reads everything or only what changed (R-REPO-051).
type PassKind string

// The kinds of a pass.
const (
	PassFull        PassKind = "full"
	PassIncremental PassKind = "incremental"
)

// Cursor is a position of the format: opaque JSON to the engine, stored in mirror_state (pass_cursor within a pass,
// feed_cursor between passes), at most [MaxCursorBytes].
type Cursor = json.RawMessage

// MaxCursorBytes bounds a [Cursor] (the CHECK of mirror_state); a longer one fails the pass.
const MaxCursorBytes = 4096

// Scope is what bounds discovery (R-REPO-005, R-REPO-023, R-REPO-051).
type Scope struct {
	// Include is the mirror's scope, remote.mirror.include as stored (remote-curation.md R-CUR-017), and Exclude is empty: a remote
	// has no include and exclude patterns (R-CUR-002). A format may narrow its requests by the literal prefix of an include pattern
	// ([LiteralPrefix]); it still checks every name with Admits.
	Include, Exclude []string
	// Admits reports whether a normalized name is admitted by the scope, the delivery rules, the claims and the format's name rule.
	// The engine always sets it.
	Admits func(name string) bool
}

// PageRequest asks a [Lister] for the next page of names of a pass.
type PageRequest struct {
	Method Method
	Kind   PassKind
	// Cursor is the position the previous page of this pass returned; nil for the first page.
	Cursor Cursor
	// Since is the cursor of the last complete pass ([Page.Cursor] of its last page): set for an incremental pass, nil for
	// a full one.
	Since Cursor
	Scope Scope
	// Limit is the most names the engine takes in this page; a format returns at most Limit names (and may return fewer,
	// none included, with Done false).
	Limit int
}

// Page is one page of discovered names.
type Page struct {
	// Names are normalized names that Scope.Admits accepted; a name may appear in several pages.
	Names []string
	// Removed are names the upstream reports as deleted (a feed's deletion record): the engine refreshes their documents
	// through the plan and stores nothing new (R-REPO-051, Q-REPO-144). Admitted names only.
	Removed []string
	// Cursor is the position after this page, passed back as PageRequest.Cursor. With Done it is the Since of the next
	// incremental pass; nil there means that the method has no incremental pass.
	Cursor Cursor
	// Done ends the discovery of the pass.
	Done bool
	// Truncated says that the upstream ended the method before its end (a listing whose window is capped); Note says how,
	// in words for the status (at most 256 characters, no URL, no credential).
	Truncated bool
	Note      string
}

// Item is one artifact of a [Plan].
type Item struct {
	// Version is the version, normalized by the format.
	Version string
	// Path is the canonical path of the artifact in the repository (R-REPO-003), the path a client's request has.
	Path string
	// Size is the size the upstream announced, in bytes; 0 when unknown (R-REPO-052).
	Size int64
	// Prerelease marks a pre-release (`includePrereleases`). A format sets it only where the upstream's data marks a pre-release its
	// number does not (catalog.Facts.PrereleaseFlag, Open VSX's preRelease); the engine adds the number's, the view adapter's answer, to
	// every item, and keeps a format's own flag only where the format declares one ([PrereleaseRule], architecture.md Q-ARCH-1509).
	Prerelease bool
	// Pinned makes the version count whatever the version bounds say (npm's latest dist-tag, Q-NPM-71).
	Pinned bool
}

// Plan is what a package needs in the mirror: the format has filled its documents through [Upstream.Document] when it
// returns the plan; the engine stores the artifacts.
type Plan struct {
	Name string
	// Items are the artifacts of the package's versions, newest first by the format's version order; the engine applies
	// maxVersionsPerPackage and includePrereleases to this order (R-REPO-051).
	Items []Item
	// Skipped are the versions the format leaves out because the upstream's artifact cannot be stored (an OCI tag whose
	// manifest the registry does not accept); the engine logs and counts each and keeps them for the mirror's status (Q-REPO-69110). A
	// format that never skips leaves it empty.
	Skipped []Skip
}

// Skip is a version of a plan that is left out, with the format's own sentence of the reason, a technical detail, and Why, the reason as a
// screen words it.
type Skip struct {
	Version string
	Reason  string
	Why     SkipReason
}

// SkipReason is why a format leaves a version out of its plan. Each has a sentence on the screens (api-and-ui.md R-UI-299).
type SkipReason string

// The reasons.
const (
	// SkipSchema1: the image is in Docker's manifest format of schema 1.
	SkipSchema1 SkipReason = "docker_schema1"
	// SkipForeignLayer: the image has a layer that lies outside the registry (R-OCI-056).
	SkipForeignLayer SkipReason = "foreign_layer"
	// SkipNotAccepted: the upstream's document is one the format does not accept for another reason, which the detail names.
	SkipNotAccepted SkipReason = "not_accepted"
)

// SkipReasons are the reasons a format may give.
func SkipReasons() []SkipReason { return []SkipReason{SkipSchema1, SkipForeignLayer, SkipNotAccepted} }

// Response is an answer of the upstream to [Upstream.Get] that is not a rate limit.
type Response struct {
	Status int
	Header http.Header
	// Body is the body, read up to the bound of the call.
	Body []byte
}

// Upstream is what the engine lends a format for one pass of one remote repository.
type Upstream interface {
	// Base is the normalized remote.url of the repository.
	Base() *url.URL
	// Settings is the format's member of the repository document (R-REPO-004), nil when the document has none.
	Settings() json.RawMessage
	// Get sends one GET without a body to u through the repository's upstream client, as a background request of the
	// pass: the egress rules, TLS verification and the redirect rules apply; the credential goes only where it goes for
	// clients (the upstream origin, extraHosts entries with sendCredentials) and never to a host of
	// [Lister.MirrorHosts]; the request takes a background slot (R-REPO-055) and counts in the pass's window
	// (R-REPO-054). The host of u must be the upstream's, an extraHosts entry or one of MirrorHosts(Base()); another
	// host fails with foreign_host_denied and nothing is sent. accept is the Accept header ("" for none); max bounds the
	// body (0: the engine's bound for discovery documents). A rate-limit answer is an error for which [AsRateLimited]
	// reports true; any other status is a Response for the format to judge; a transport failure is an error.
	Get(ctx context.Context, u *url.URL, accept string, max int64) (*Response, error)
	// Document returns a metadata document of the repository through the remote engine as a background request
	// (R-REPO-025 steps 4 to 10): the stored copy while it is fresh, else revalidated or fetched and stored. found is
	// false when the upstream does not have it (404, 410) or it is gone (R-REPO-029); the format then plans nothing for it.
	Document(ctx context.Context, path, variant string) (doc []byte, found bool, err error)
	// Artifact fills an artifact of the repository through the format's gate and the remote engine as the host's Fill does
	// for a plan item: a background request of the pass, counted as an item it stored (R-REPO-051, R-REPO-054). It returns
	// the stored bytes when they are at most max; found is false when the upstream does not have the artifact (R-OCI-026). An artifact above max
	// is filled and counted all the same and answers found true with a nil body: the plan tells "stored, too large to read" from "not there".
	// A format whose plan names a document that is itself an artifact - an image index's manifests - reads it with this call
	// before it plans what the index names.
	Artifact(ctx context.Context, path string, max int64) (body []byte, found bool, err error)
}

// Asked is implemented by the [Upstream] of the engine: [Upstream.Document] with when the upstream was asked for a document it does not
// have, which a negative entry may have answered since (repositories-and-proxy.md R-REPO-028). A format that records what the upstream
// lacks dates the record by it ([AskDocument]).
type Asked interface {
	AskedDocument(ctx context.Context, path, variant string) (doc []byte, found bool, asked time.Time, err error)
}

// AskDocument is u's document, with when the upstream was asked for it where it is not found: for an Upstream that is not [Asked], the
// time before the call.
func AskDocument(ctx context.Context, u Upstream, path, variant string) (doc []byte, found bool, asked time.Time, err error) {
	if a, ok := u.(Asked); ok {
		return a.AskedDocument(ctx, path, variant)
	}
	asked = time.Now()
	doc, found, err = u.Document(ctx, path, variant)
	return doc, found, asked, err
}

// StoredArtifact is an artifact [Opening.Open] stored or found stored.
type StoredArtifact struct {
	Size int64
	// Open starts a stream of the stored bytes; it sends no request to the upstream. nil for an artifact above the caller's bound.
	Open func(ctx context.Context) (io.ReadCloser, error)
}

// Opening is implemented by the [Upstream] of the engine: [Upstream.Artifact] for a caller that reads the artifact as a stream and so
// holds a block of it in memory, whatever its size (a Debian index of tens of megabytes). A format asks with [OpenArtifact].
type Opening interface {
	Open(ctx context.Context, path string) (a StoredArtifact, found bool, err error)
}

// OpenArtifact fills the artifact at path through u and gives its stored bytes as a stream, or a StoredArtifact without Open when it is
// larger than max. An Upstream that does not implement [Opening] reads it whole.
func OpenArtifact(ctx context.Context, u Upstream, path string, max int64) (StoredArtifact, bool, error) {
	if o, ok := u.(Opening); ok {
		a, found, err := o.Open(ctx, path)
		if a.Size > max {
			a.Open = nil
		}
		return a, found, err
	}
	body, found, err := u.Artifact(ctx, path, max)
	if err != nil || !found || body == nil {
		return StoredArtifact{}, found, err
	}
	return StoredArtifact{Size: int64(len(body)), Open: func(context.Context) (io.ReadCloser, error) {
		return io.NopCloser(bytes.NewReader(body)), nil
	}}, true, nil
}

// Header is implemented by the [Upstream] of the engine: a HEAD of u, with the rules of [Upstream.Get], whose answer has no body. A
// registry counts the GET of a manifest against its pull limit and not a HEAD (signatures.md R-SIG-026), so a format that only needs to
// know whether a resource is there asks with it. A format asks with [Head]; an Upstream that does not implement it answers with a GET.
type Header interface {
	Head(ctx context.Context, u *url.URL, accept string) (*Response, error)
}

// Head sends a HEAD of u through up when it implements [Header], else a GET bounded to the smallest body.
func Head(ctx context.Context, up Upstream, u *url.URL, accept string) (*Response, error) {
	if h, ok := up.(Header); ok {
		return h.Head(ctx, u, accept)
	}
	return up.Get(ctx, u, accept, 1<<16)
}

// Bounded is implemented by the [Upstream] of the engine and tells a plan which versions the engine keeps of it (R-REPO-051): the
// newest MaxVersions of the versions that are not pre-releases when IncludePrereleases is false, 0 for all, and a pinned version
// always besides them. A plan whose versions cost a request each (an image's tags: the manifest of every tag is read to name its
// blobs) uses it to leave out the versions the engine would drop, instead of reading them first. A format asks with [BoundsOf];
// an Upstream that does not implement it keeps everything, and the engine applies the bounds to the plan all the same.
type Bounded interface {
	VersionBounds() Bounds
}

// Bounds are the version bounds of a pass or a run ([Bounded]).
type Bounds struct {
	// MaxVersions is the most versions the engine keeps of a package, 0 for all; a pinned version counts beside them.
	MaxVersions int
	// IncludePrereleases keeps the pre-releases.
	IncludePrereleases bool
	// Prerelease is the format's one rule of a pre-release ([PrereleaseRule]), the one the engine marks every item of the plan with
	// (architecture.md Q-ARCH-1509).
	Prerelease PrereleaseRule
}

// LeavesOut reports whether the bounds leave a version out as a pre-release: pre-releases are not included, and the version is one by
// [Bounds.Prerelease], so a plan's flag counts only for a format that declares one (repositories-and-proxy.md Q-REPO-728). A plan that
// leaves versions out asks this and holds no pre-release rule of its own (Q-REPO-730).
func (b Bounds) LeavesOut(version string, flagged bool) bool {
	return !b.IncludePrereleases && b.Prerelease.Of(version, flagged)
}

// PrereleaseRule is a format's one rule of a pre-release (architecture.md Q-ARCH-1508): its number's answer, and the flag of the
// upstream's data where the format declares such a flag. The mirror's engine marks a plan's items by it, a pass's [Bounds] leave versions
// out by it, and the catalogue's engine and a download's planner flag a version by it; the zero rule calls nothing a pre-release.
type PrereleaseRule struct {
	// Declared is true for a format whose upstream's data marks a pre-release its number does not (catalog.Facts.PrereleaseFlag, Open
	// VSX's preRelease). Only then does a flag a catalogue or a plan sets count.
	Declared bool
	// Number is the format's answer whether a version's number makes it a pre-release, its view adapter's (api-and-ui.md Q-API-433);
	// nil answers none.
	Number func(version string) bool
}

// Of reports whether a version is a pre-release: by its number, or flagged by the upstream's data of a format that declares such a flag.
// The flag of a format that declares none is a rule of its own and decides nothing (Q-ARCH-1508, repositories-and-proxy.md Q-REPO-729).
func (r PrereleaseRule) Of(version string, flagged bool) bool {
	return r.Declared && flagged || r.Number != nil && r.Number(version)
}

// BoundsOf returns the version bounds of u: no bound and pre-releases included when u does not say.
func BoundsOf(u Upstream) Bounds {
	if b, ok := u.(Bounded); ok {
		return b.VersionBounds()
	}
	return Bounds{IncludePrereleases: true}
}

// Holding is implemented by the [Upstream] the catalogue lends (remote-curation.md R-CUR-008): the repository's stored copy of a
// document, whatever its age, and never a request. A document whose address only the document before it names (a later page of a NuGet
// v2 feed, formats/nuget.md Q-NUGET-255) has no address of its own to read through, so a format reads it here where the repository holds
// it and asks the upstream at the named address where it does not. A format asks with [Held]; an Upstream that does not implement it
// holds nothing.
type Holding interface {
	Held(ctx context.Context, path, variant string) (doc []byte, found bool, err error)
}

// Held returns the repository's stored copy of the document at path through u's [Holding]; found is false where u holds none.
func Held(ctx context.Context, u Upstream, path, variant string) ([]byte, bool, error) {
	if h, ok := u.(Holding); ok {
		return h.Held(ctx, path, variant)
	}
	return nil, false, nil
}

// Hosted is implemented by the [Upstream] of the engine and names the patterns of the repository's extraHosts (R-REPO-034): the hosts
// besides the upstream's a client's download may be sent to. A format whose versions name their archive's address (an Ansible role)
// lists only the versions a client can get. A format asks with [ExtraHostsOf]; an Upstream that does not implement it allows none.
type Hosted interface {
	ExtraHosts() []string
}

// ExtraHostsOf returns the extraHosts patterns of u, none when u does not say.
func ExtraHostsOf(u Upstream) []string {
	if h, ok := u.(Hosted); ok {
		return h.ExtraHosts()
	}
	return nil
}

// Delivering is implemented by the [Upstream] of the engine and tells a plan which versions the repository's delivery rules deliver
// (remote-curation.md R-CUR-026, Q-CUR-226): the engine keeps its newest MaxVersions among them, so a plan that leaves out versions by
// [Bounded] counts only the delivered ones, and reads nothing of a version outside the range of a package's allow. A format asks with
// [DeliveredBy]; an Upstream that does not implement it, a download ahead's, delivers every version.
type Delivering interface {
	Delivers(name, version string) bool
}

type versionKey struct{}

// ForVersion marks ctx as the work for one version of the package a plan is for: the files a format reads through
// [Upstream.Artifact] under it (an OCI index's child manifests of one tag) belong to that version's download, which the top bar's drawer
// shows as one (operations-and-observability.md R-OPS-049). An empty version leaves ctx as it is.
func ForVersion(ctx context.Context, version string) context.Context {
	if version == "" {
		return ctx
	}
	return context.WithValue(ctx, versionKey{}, version)
}

// VersionOf is the version ForVersion set, "" for none.
func VersionOf(ctx context.Context) string {
	v, _ := ctx.Value(versionKey{}).(string)
	return v
}

// DeliveredBy returns what u delivers: every version when u does not say.
func DeliveredBy(u Upstream) func(name, version string) bool {
	if d, ok := u.(Delivering); ok {
		return d.Delivers
	}
	return func(string, string) bool { return true }
}

// Lister is the optional interface of a format's remote adapter whose upstream packages can be discovered (ADR-152).
// The engine calls MirrorNames from one goroutine per pass, and MirrorPlan from up to the pass's window at once, for
// different names.
type Lister interface {
	// MirrorMethods reports the methods the repository's upstream offers, in the order of [Order]; it may read the
	// upstream's discovery document through u.Document. MethodNames is always offered and may be left out.
	MirrorMethods(ctx context.Context, u Upstream) ([]Method, error)
	// MirrorReach is what a scope's lines reach in the format's upstreams, the same for every repository of it.
	MirrorReach() Reach
	// MirrorNames returns the next page of names of a pass. A method the upstream does not offer answers
	// [ErrMethodUnavailable].
	MirrorNames(ctx context.Context, u Upstream, rq PageRequest) (Page, error)
	// MirrorPlan fills the package's documents through u.Document and returns its artifacts. A package the upstream does
	// not have, or one that is gone, is an empty plan and no error.
	MirrorPlan(ctx context.Context, u Upstream, name string) (Plan, error)
	// MirrorHosts names the hosts besides the upstream's and the extraHosts entries that MirrorNames may reach for this
	// upstream URL; requests to them carry no credential (npm's replication host of the public registry, Q-NPM-72).
	MirrorHosts(base *url.URL) []string
}

// Index is one document an [IndexLister] reads its names out of: an opaque name of the format.
type Index string

// Indexes are the documents one attempt of a pass reads before it takes names from them.
type Indexes struct {
	// List is every index of the pass's scope, in the order they are read. An index read already and unchanged is in it too: reading
	// it again costs a look.
	List []Index
	// Notes say what of the scope cannot be read (a suite the upstream does not have), each in words for the status, as [Page.Note].
	Notes []string
}

// IndexLister is a [Lister] whose upstream lists its packages in a few large documents (an APT archive's Packages indexes), which are
// read into rows of the format before [Lister.MirrorNames] returns the first page. The engine reads them one after the other through
// MirrorReadIndex before the first page, in every attempt of a pass that has not begun its pages, and stores the packages of the
// indexes it has read while the next one is read (R-REPO-053). The pages follow once every index is read, over all of them together,
// and stay what decides the pass: which names it has, which package failed and what is counted.
//
// Every call is idempotent; MirrorReadIndex ends soon after its context does and keeps what it read, so that the next call for the same
// index continues there. MirrorIndexNames and MirrorIndexPlan run beside MirrorReadIndex of another index.
type IndexLister interface {
	Lister
	// MirrorIndexes judges what the pass may read and lists the indexes of its scope.
	MirrorIndexes(ctx context.Context, u Upstream) (Indexes, error)
	// MirrorReadIndex reads one index into rows; a note says why it could not be read, and is no error.
	MirrorReadIndex(ctx context.Context, u Upstream, ix Index) (note string, err error)
	// MirrorIndexNames returns the names one read index lists, in order after a name, at most limit; none for an index without names.
	// The caller checks each with Scope.Admits.
	MirrorIndexNames(ctx context.Context, u Upstream, ix Index, after string, limit int) ([]string, error)
	// MirrorIndexPlan returns what one read index lists of a package: a part of [Lister.MirrorPlan].
	MirrorIndexPlan(ctx context.Context, u Upstream, ix Index, name string) (Plan, error)
}

// RateLimited is implemented by the error of an upstream's rate-limit answer (R-REPO-054, Q-REPO-137). The error of
// internal/proxy/upstream (*upstream.RateLimitError) implements it by its method set.
type RateLimited interface {
	error
	// RetryAfter is the wait the upstream asked for, and whether it named one (Retry-After or a reset header).
	RetryAfter() (time.Duration, bool)
	// RateLimitReason is one of too_many_requests, slow_down, retry_after and quota_header
	// (the reason label of quader_mirror_rate_limited_total).
	RateLimitReason() string
}

// AsRateLimited reports whether err, or an error it wraps, is a rate-limit answer.
func AsRateLimited(err error) (RateLimited, bool) {
	var rl RateLimited
	if errors.As(err, &rl) {
		return rl, true
	}
	return nil, false
}

// ErrMethodUnavailable answers a request for a method that the upstream does not offer; the pass ends with
// discovery_unavailable (R-REPO-051).
var ErrMethodUnavailable = errors.New("discover: the upstream does not offer the discovery method")

// LiteralPrefix returns the literal part of a name pattern before its first wildcard (`*`, `?`) with the escapes of
// R-AUTHZ-005 resolved, and whether the pattern has a wildcard at all. A pattern without a wildcard is an exact name.
// R-REPO-052 counts an include pattern as a bound when its literal prefix is not empty and contains a character other
// than `@` and `/`, so that `@*/*` is not one.
func LiteralPrefix(pattern string) (prefix string, wildcard bool) {
	var b strings.Builder
	for i := 0; i < len(pattern); i++ {
		c := pattern[i]
		switch c {
		case '\\':
			if i+1 < len(pattern) {
				i++
				b.WriteByte(pattern[i])
			}
		case '*', '?':
			return b.String(), true
		default:
			b.WriteByte(c)
		}
	}
	return b.String(), false
}

// Bounding reports whether an include pattern bounds a mirror of a well-known upstream (R-REPO-052, Q-REPO-132): an exact
// name, or a literal prefix before the first wildcard that holds more than the scope sigils `@` and `/`.
func Bounding(pattern string) bool {
	prefix, _ := LiteralPrefix(pattern)
	return strings.Trim(prefix, "@/") != ""
}

// SameUpstream reports whether base is the format's well-known upstream, the catalog's default upstream URL known
// (R-REPO-052, Q-REPO-194): the same scheme, host, effective port and path, and no user information, query or fragment.
// The bound rule of the repository model and a format's lister decide "is this the well-known upstream" with this one
// predicate, so that a URL that differs only in a part the format's requests ignore is not a way around the bound.
func SameUpstream(base *url.URL, known string) bool {
	k, err := url.Parse(known)
	if err != nil || base == nil {
		return false
	}
	if base.User != nil || base.RawQuery != "" || base.ForceQuery || base.Fragment != "" {
		return false
	}
	port := func(u *url.URL) string {
		if p := u.Port(); p != "" {
			return p
		}
		if strings.EqualFold(u.Scheme, "https") {
			return "443"
		}
		return "80"
	}
	return strings.EqualFold(base.Scheme, k.Scheme) && strings.EqualFold(base.Hostname(), k.Hostname()) &&
		port(base) == port(k) && strings.Trim(base.Path, "/") == strings.Trim(k.Path, "/")
}
