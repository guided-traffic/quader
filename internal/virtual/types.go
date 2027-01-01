package virtual

import (
	"context"
	"net/http"
	"strconv"
	"time"

	"github.com/guided-traffic/quader/internal/qname"

	"github.com/guided-traffic/quader/internal/authz"
	"github.com/guided-traffic/quader/internal/formats/catalog"
	"github.com/guided-traffic/quader/internal/repository"
)

// Descriptor is the R-REPO-003 view of a request path as resolution needs it. The
// names are normalized by the format; the engine never normalizes.
type Descriptor struct {
	// Format is the format ID of the virtual repository.
	Format string
	// Path is the canonical repository path.
	Path string
	// Kind is the request kind: artifact or metadata decide what resolution does; any
	// other kind has no document and no tiers.
	Kind catalog.RequestKind
	// Package and Version are the normalized identity; empty when the path belongs to none.
	Package, Version string
	// RoutingName is the name of an artifact that belongs to no package, for patterns, claims
	// and pin rules.
	RoutingName string
	// Variant is the stored variant of a metadata request ("" for a format with one).
	Variant string
	// Members are the descriptors the members' formats give the path, by format ID, for a virtual repository that takes members of
	// every format (repository.AnyFormatMembers, Q-REPO-543): each member is routed, decided and served with its own format's
	// descriptor, and a member whose format gave none takes no part. Nil for a virtual repository whose members are of its own
	// format, each decided with this descriptor.
	Members map[string]Descriptor
	// StoredOnly marks a member's descriptor whose format's protocol is not /files/: the path means nothing to an upstream of that
	// format, so a remote member of it gives its stored files and its upstream is not asked (formats/generic.md Q-GENERIC-29).
	StoredOnly bool
	// NameFiltered decides each member's read and fill of a path in no package anywhere in the member (R-AUTHZ-005), not at the
	// path: the path is a document of many names that the format filters by name for the caller (formats.PathInfo.NameFiltered),
	// so a caller whose grants name packages uses the member as it would use the member directly (Q-AUTHZ-456).
	NameFiltered bool
}

// Name is the name routing works on: the package, else the routing name.
func (d Descriptor) Name() string {
	if d.Package != "" {
		return d.Package
	}
	return d.RoutingName
}

// member is the descriptor a member of the format is decided and served with: the format's own in Members, else d itself. ok is
// false for a format Members lacks.
func (d Descriptor) member(format string) (Descriptor, bool) {
	if d.Members == nil {
		return d, true
	}
	md, ok := d.Members[format]
	return md, ok
}

// routeRequest is what routing needs of d (repository.RouteRequest), with the members' own descriptions.
func (d Descriptor) routeRequest() repository.RouteRequest {
	req := repository.RouteRequest{Name: d.Name(), Path: d.Path}
	if d.Members != nil {
		req.Members = make(map[string]repository.RouteRequest, len(d.Members))
		for f, md := range d.Members {
			req.Members[f] = repository.RouteRequest{Name: md.Name(), Path: md.Path}
		}
	}
	return req
}

// ForMembers completes the descriptor of a request to a virtual repository that takes members of every format (Q-REPO-543) with
// the descriptor each member's format gives the path. classify describes the path as a format does, with StoredOnly set for a
// format whose protocol is not /files/; ok false for a format the replica does not know, whose members then take no part. The
// virtual repository's own format describes it as d does.
func ForMembers(d Descriptor, v repository.Repository, classify func(format string) (Descriptor, bool)) Descriptor {
	d.Members = map[string]Descriptor{v.Format: d}
	for _, m := range v.Members() {
		if _, done := d.Members[m.Format]; done {
			continue
		}
		if md, ok := classify(m.Format); ok {
			md.Members = nil
			d.Members[m.Format] = md
		}
	}
	return d
}

// Caller is who asks, as resolution needs it: the subject, which carries the endpoint, whether the
// endpoint fills caches (R-EP-019) and whether it has exposure rules, where the Quader-Resolved-From
// header is never sent (R-EP-018), and the index the request began on.
type Caller struct {
	Subject authz.Subject
	Index   *authz.Index
	// Publish is the path the caller's write stores: a publish's, the first file's of a restored unit, a copy's first target (Q-STOR-8240);
	// "" for a configuration change. The format names from it the index sets a first publish has to have read (NameIndexes), which may
	// stand in other directories (R-REPO-048, ADR-945).
	Publish string
	// AskedBy is who the shadowing check is made for, whom the event of an index it has a remote store names.
	AskedBy authz.AskedBy
	// CopiedFrom is the numeric ID of the remote repository a copy takes its version from (Q-REPO-233980); 0 for every other write, and for
	// a copy out of a local repository, whose version's upstream nobody recorded.
	CopiedFrom int64
}

// Strategy is how a format asks a path to be resolved (formats.Strategy).
type Strategy uint8

// The strategies. Newest is resolved as Merge here: revalidating remote members first
// (R-REPO-036) arrives with the first format that has a latest-version request.
const (
	FirstMatch Strategy = iota + 1
	Merge
	Newest
)

// Tier is where a part of a merge came from.
type Tier uint8

// The tiers of R-REPO-019 step 6. A part is Local or Remote; TierRemoteCached is the tier of one
// version of a remote part whose artifact is cached (Part.CachedVersions), which the per-version
// source rule of R-REPO-020 prefers to an uncached remote version.
const (
	TierLocal Tier = iota + 1
	TierRemoteCached
	TierRemote
)

// Member is a repository that takes part in a request, after the per-member read check
// (R-AUTHZ-009 rule 2).
type Member struct {
	Repo repository.Repository
	// ID is the numeric id of the repository.
	ID int64
	// Position is the member's place in the resolution order.
	Position int
	// MayFill is the populate check of R-AUTHZ-008 for this caller and this member: always
	// false for a member that is not remote.
	MayFill bool
}

// Local reports whether the member is a local repository.
func (m Member) Local() bool { return m.Repo.Class == repository.Local }

// Remote reports whether the member is a remote repository.
func (m Member) Remote() bool { return m.Repo.Class == repository.Remote }

// Plan is R-REPO-019 steps 1 to 5 for one caller.
type Plan struct {
	Virtual    repository.Repository
	Descriptor Descriptor
	// Admitted is false when the virtual repository's own patterns refuse the request, or the
	// repository is disabled: the answer is 404 and no member is consulted.
	Admitted bool
	Route    repository.Route
	// Members are the members that take part for this caller, in resolution order.
	Members []Member
	// Unreadable is the number of members the caller cannot read (R-REPO-019 step 4), a member of the
	// project upstream not counted: it is named to every caller. A plan for Explain counts every
	// member of the repository; the plan of a request only those the route kept.
	Unreadable int
	// Fingerprint is the SHA-256 over the endpoint and the ordered (member id, class, mayFill)
	// of Members (D-7, Q-REPO-110): two callers share a merged document only when it is equal.
	Fingerprint [32]byte
	usable      map[string]usable
	// waiting is the placeholder a 404 of the plan names, othersWaiting the number of the further ones (Plan.notFound).
	waiting       *repository.Repository
	othersWaiting int
}

type usable struct{ read, fill bool }

// descriptor is the descriptor a member of the plan is looked up and served with: its own format's (Descriptor.Members), else the
// request's. Every member of the plan has one: one without takes no part (Plan).
func (p *Plan) descriptor(m Member) Descriptor {
	d, _ := p.Descriptor.member(m.Repo.Format)
	return d
}

// Local lists the local members of the plan in order.
func (p *Plan) Local() []Member { return p.byClass(repository.Local) }

// Remote lists the remote members of the plan in order.
func (p *Plan) Remote() []Member { return p.byClass(repository.Remote) }

func (p *Plan) byClass(c repository.Class) []Member {
	var out []Member
	for _, m := range p.Members {
		if m.Repo.Class == c {
			out = append(out, m)
		}
	}
	return out
}

// repoID parses the numeric id of a repository; 0 for one that has none.
func repoID(r repository.Repository) int64 {
	n, err := strconv.ParseInt(r.ID, 10, 64)
	if err != nil {
		return 0
	}
	return n
}

// Revision identifies the state a part was built from: rev_seq of a local member, the digest of the
// stored document of a remote member.
type Revision struct {
	RevSeq int64
	Digest [32]byte
}

// Part is one member's document handed to Merge.
type Part struct {
	Member   Member
	Tier     Tier
	Revision Revision
	Doc      []byte
	// CachedVersions are the versions of a remote member whose artifact is cached.
	CachedVersions map[string]bool
	// Restricted says that the caller may not fill this member's cache (R-AUTHZ-008): the merge
	// lists only CachedVersions of the part, so that every listed version can be downloaded.
	Restricted bool
	Stale      bool
}

// Merged is the result of merging the members of a virtual repository.
type Merged struct {
	Bytes []byte
	// MergeFingerprint is an input of the ETag, with the endpoint and the exposure fingerprint:
	// it changes whenever the bytes could.
	MergeFingerprint [32]byte
	// Partial results are never cached.
	Partial bool
	// CacheStatus is the Cache-Status header value of the response (R-REPO-047).
	CacheStatus string
}

// MergeResult is the merged document and the members the format left out of it.
type MergeResult struct {
	Doc     []byte
	LeftOut []LeftOut
}

// LeftOut is a member the format left out of a merge, and why. Held says that the merge still lists the versions the member
// holds (Q-REPO-500): a merge whose every member is left out is served when one of them is Held.
type LeftOut struct {
	Member Member
	Cause  error
	Held   bool
}

// Merger is what a format contributes to the merge; formathost builds it from the format's
// VirtualAdapter for one request.
type Merger interface {
	Strategy(d Descriptor) Strategy
	// LocalDocument renders a local member's document from its rows (R-ARCH-012); rev is the
	// rev_seq it was rendered at.
	LocalDocument(ctx context.Context, m Member, d Descriptor) (doc []byte, rev int64, found bool, err error)
	// Merge applies the per-version source rule of R-REPO-020 to the parts, which come in
	// resolution order. A member the format could not read is left out of the document and
	// named in the result, which makes the merge partial.
	Merge(ctx context.Context, d Descriptor, parts []Part) (MergeResult, error)
	// ArtifactPrefix is the prefix below which the cached artifacts of the package are stored in
	// a remote repository; CachedVersion names the version a cached artifact path belongs to
	// ("" when it belongs to none).
	ArtifactPrefix(d Descriptor) string
	CachedVersion(path string) string
}

// Hit is a found artifact that writes itself to the response.
type Hit func(w http.ResponseWriter) error

// Tiers are the three tiers of R-REPO-019 step 6 for an artifact, bound to the request by
// formathost.
type Tiers interface {
	// Local looks the artifact up in a local member.
	Local(ctx context.Context, m Member, d Descriptor) (Hit, bool, error)
	// RemoteCached looks it up in the cache of a remote member; it never contacts the upstream.
	RemoteCached(ctx context.Context, m Member, d Descriptor) (Hit, bool, error)
	// RemoteFetch fetches it through the remote request path (R-REPO-025). It writes the response
	// when it found the artifact and writes nothing when it did not.
	RemoteFetch(ctx context.Context, m Member, d Descriptor, w http.ResponseWriter) (found bool, err error)
}

// The seams of the engine. Each is the part of a neighbour this package uses, declared here so
// that the engine and the fakes of the tests meet in one place.

// Router is the caller-independent part of resolution; *repository.Routing implements it.
type Router interface {
	Route(ctx context.Context, virtual repository.Repository, req repository.RouteRequest) (repository.Route, error)
	RemoteRefused(ctx context.Context, remote repository.Repository, name string, via *repository.Repository) (bool, error)
	CoveredByOwnClaim(ctx context.Context, local repository.Repository, name string) (bool, error)
	// ExposureSet is the exposure set of a first publish and the membership it was read from (repository.ShadowBasis).
	ExposureSet(ctx context.Context, local repository.Repository, name string) ([]repository.Exposure, repository.ShadowBasis, error)
	// ExposureWithoutClaim is the exposure set of the name once the local repository's own claim of exactly this name is removed.
	ExposureWithoutClaim(ctx context.Context, local repository.Repository, name string) ([]repository.Exposure, error)
	// KeepsAway reports whether the claims, pin rules and exclude patterns in effect keep a search
	// term away from a member; via is the virtual repository the request was addressed to, nil for
	// a repository addressed directly (R-NUGET-016 withheld queries).
	KeepsAway(ctx context.Context, via *repository.Repository, member repository.Repository, term string) (bool, error)
}

var _ Router = (*repository.Routing)(nil)

// Decider is the decision point; authz.Decider implements it.
type Decider interface {
	MemberUsableOn(ctx context.Context, idx *authz.Index, sub authz.Subject, member qname.Repo, c authz.Coordinate) (read, fill bool)
	ReadableOn(ctx context.Context, idx *authz.Index, sub authz.Subject, keys []qname.Repo) ([]qname.Repo, error)
	HoldsOn(idx *authz.Index, sub authz.Subject, permission string) bool
	CheckOn(idx *authz.Index, sub authz.Subject, items []authz.CheckItem) ([]bool, error)
}

var _ Decider = authz.Decider(nil)

// Locals reads local members. formathost implements it over the package rows and the item store;
// *packages.Store implements RevSeqs.
type Locals interface {
	// RevSeqs returns packages.rev_seq of the package per repository id, 0 for a repository
	// without it, in one query.
	RevSeqs(ctx context.Context, repoIDs []int64, name string) (map[int64]int64, error)
	// Holds reports whether the member holds the path of the descriptor: the package for a
	// metadata path, the stored item for an artifact.
	Holds(ctx context.Context, m repository.Repository, d Descriptor) (bool, error)
	// HoldsVersion reports whether the member holds a live version of the package, and whether one of them is its own, no version of an
	// upstream's a copy brought (packages.Version.Upstream).
	HoldsVersion(ctx context.Context, m repository.Repository, name string) (held, own bool, err error)
	// FirstFiles returns for each of the names the path of the first file the member holds of it, the file stored first among its live
	// versions, for the shadowing check of a configuration change (Q-REPO-8360). A name without one is not in the map.
	FirstFiles(ctx context.Context, m repository.Repository, names []string) (map[string]string, error)
}

// RemoteCall names one request to the remote engine.
type RemoteCall struct {
	Remote repository.Repository
	// Addressed is the virtual repository the request was addressed to.
	Addressed repository.Repository
	Path      string
	Variant   string
	Package   string
	Subject   authz.Subject
	Endpoint  string
	// MayFill is the populate check for this caller (R-AUTHZ-008). Without it the engine
	// serves what the cache holds, an expired document included, and never contacts the
	// upstream; a path the cache lacks answers NotFound or populate_not_permitted, which resolution
	// counts as a miss.
	MayFill bool
	// AskedBy is set for an index the system has the remote store or renew for the shadowing check: whose act the check is for.
	AskedBy authz.AskedBy
}

// RemoteDoc is a stored or fetched metadata document of a remote repository.
type RemoteDoc struct {
	Digest [32]byte
	// Bytes reads the document.
	Bytes     func(ctx context.Context) ([]byte, error)
	ExpiresAt time.Time
	Stale     bool
	// Gone is true where the upstream no longer has the document: what is stored is what the member serves (R-REPO-029).
	Gone bool
	// Fetched is true when this call contacted the upstream.
	Fetched bool
	// Why and RetryAfter say of a stale document that is not gone why it was not renewed, where the engine tells it.
	Why        Why
	RetryAfter time.Duration
}

// IndexState is how a stored index of a remote repository stands (R-REPO-048 "Not served goes by a current index").
type IndexState struct {
	Stored bool
	// Current: the remote serves the index without asking its upstream. One that is stored and not current is due.
	Current bool
	// Voided: an invalidation covers it (R-REPO-045), so it was read with settings the remote no longer has; of one the upstream deleted, the
	// answer that it did.
	Voided bool
	// Age is the time since the upstream confirmed it, on the database clock.
	Age time.Duration
	// VoidedAt is the newest invalidation the stored index records, zero for none: what was read of it before does not count.
	VoidedAt time.Time
}

// EntryState is what the cache of a remote repository says of a path without contacting the
// upstream. Stored answers step 1 of R-REPO-048 (negative entries play no part there); the other
// fields are what the resolution explanation reports.
type EntryState struct {
	// Stored: any variant of the path is stored, also one the upstream deleted (R-REPO-029).
	Stored bool
	// Negative: a negative entry for the path is current.
	Negative bool
	// Offline: the repository is offline (R-REPO-030, R-REPO-031).
	Offline bool
	// CircuitOpenFor is how long the circuit stays open (R-REPO-029); zero when it is closed.
	CircuitOpenFor time.Duration
}

// ProbeOutcome is the result of a shadowing probe.
type ProbeOutcome uint8

// The outcomes of R-REPO-048 steps 3 to 5.
const (
	NotServed ProbeOutcome = iota + 1
	Served
	Undetermined
)

// Why is why a remote member's answer to the shadowing check is undetermined (Q-REPO-153600).
type Why uint8

// The reasons. A failed one outranks a late one where a question has both: another try does not help then.
const (
	// WhyUnknown: a failure of Quader's own, or nothing says it.
	WhyUnknown Why = iota
	// WhyLate: the upstream gave no answer in time or asked for patience; a later try may be answered.
	WhyLate
	// WhyFailed: the upstream refused the request, or its answer could not be used.
	WhyFailed
)

// ProbeResult is the outcome of a probe with, for Undetermined, how long to wait and why it is, and whether the upstream refused the
// path: a 403 without a Retry-After.
type ProbeResult struct {
	Outcome    ProbeOutcome
	RetryAfter time.Duration
	Why        Why
	Refused    bool
}

// Remotes is what the virtual engine asks of the remote engine (plan section 3.4: Cached,
// Metadata, EntryState, Probe, StoredIndex, IndexStates, CachedArtifacts). Each call is made on behalf of a caller, and none of
// them stores a negative entry for a shadowing probe.
type Remotes interface {
	// Cached reports whether the path is stored in the cache of the remote member (an artifact
	// item, or a metadata entry of any variant) without contacting the upstream. A path the member's delivery rules refuse is
	// answered with their refusal (errs.IsRuleRefusal), whether it is stored or not.
	Cached(ctx context.Context, rc RemoteCall) (bool, error)
	// Metadata is the metadata path of the remote request path (R-REPO-025): fresh, refreshed or
	// stale. An error of kind NotFound says the member does not know the package; one of kind
	// UpstreamFailed, UpstreamTimeout or Unavailable says it could not be asked and has no copy.
	Metadata(ctx context.Context, rc RemoteCall) (*RemoteDoc, error)
	// EntryState reads the cache entries of a path; a package document its format declares a folder (formats.FolderDocument) is
	// stored when an entry below it is (ADR-581).
	EntryState(ctx context.Context, repoID int64, path string) (EntryState, error)
	// Probe is R-REPO-048 steps 3 to 5 for a path with nothing stored: offline is NotServed, an
	// open circuit is Undetermined, else one GET through the fetch client, storing nothing.
	Probe(ctx context.Context, rc RemoteCall) (ProbeResult, error)
	// StoredIndex is the path of a stored metadata document of a remote member whose last segment is one of names, the one the upstream
	// confirmed last and none it deleted: what a check asks the upstream for to see that the member reads it. ok is false for none.
	StoredIndex(ctx context.Context, repoID int64, names []string) (path string, ok bool, err error)
	// IndexStates reads how the stored indexes of a remote member at paths stand, in one read and without a request; a path without a
	// stored document is not in the answer.
	IndexStates(ctx context.Context, remote repository.Repository, paths []string) (map[string]IndexState, error)
	// IndexValid says that no invalidation in force covers what the remote member read of the document at path at the given time; an earlier
	// one the stored index records (IndexState.VoidedAt).
	IndexValid(repoID int64, path string, at time.Time) bool
	// CachedArtifacts lists the cached artifact paths below a prefix.
	CachedArtifacts(ctx context.Context, repoID int64, prefix string) ([]string, error)
}
