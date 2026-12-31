package formats

import (
	"context"
	"net/http"
	"time"

	"github.com/guided-traffic/quader/internal/qname"
	"github.com/guided-traffic/quader/internal/rowfilter"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/repository"
)

// Strategy is how a virtual repository combines its members for a path
// (R-REPO-019, R-REPO-020).
type Strategy uint8

const (
	// FirstMatch: tiered lookup, the first eligible member that has it wins.
	FirstMatch Strategy = iota + 1
	// Merge: every eligible member contributes.
	Merge
)

// Tier is where a part of a merge came from; resolution walks them in this order.
type Tier uint8

const (
	TierLocal Tier = iota + 1
	TierRemoteCached
	TierRemote
)

// Revision identifies the state a part was built from: rev_seq of a local member,
// the digest of the stored document of a remote member.
type Revision struct {
	RevSeq RevSeq
	Digest [32]byte
}

// MemberDocument is one member's document handed to Merge (C-10).
type MemberDocument struct {
	// Member is never shown on an endpoint with rules (R-EP-018).
	Member RepoRef
	Tier   Tier
	// Position is the stable order after R-REPO-019 step 5.
	Position int
	Revision Revision
	Doc      []byte
	// CachedVersions are the versions of a remote member whose artifact is cached:
	// the source rule of R-AUTHZ-008.
	CachedVersions map[string]bool
	// Restricted says that the caller may not populate this remote member's cache
	// (R-AUTHZ-008): the merge lists only CachedVersions of Doc, so that every version a
	// document lists can be downloaded. CachedVersions of a member that is not restricted only
	// move a version to the second tier of the source rule.
	Restricted bool
	Stale      bool
}

// VirtualAdapter is what a format contributes to virtual resolution.
type VirtualAdapter interface {
	Strategy(p Path) Strategy
	// Merge applies the per-version source rule: a version entry comes from the
	// lowest (Tier, Position) part that holds it. A remote member whose document, or a
	// document the format reads through it, cannot be read ([LeavesOut]) is left out of the
	// merge and named in [MergeResult.LeftOut]; the merge of the others goes on, and the
	// engine serves it as a partial merge (R-REPO-020, ADR-325). Any other error fails the
	// merge.
	Merge(ctx context.Context, rq *Request, p Path, parts []MemberDocument) (MergeResult, error)
	// LocalDocument renders a local member's document from its rows (R-ARCH-012)
	// for R-ARCH-015 step 3; the core's merged-metadata cache calls it, so no format
	// code orchestrates that cache (C-9).
	LocalDocument(ctx context.Context, rq *Request, member RepoRef, p Path, variant string) (doc []byte, rev RevSeq, found bool, err error)
	// ArtifactPrefix is the prefix, with a trailing slash, below which a remote member keeps the
	// cached artifacts of a package: the directory its versions live in, which the merge lists to
	// find the versions whose artifact is cached (R-AUTHZ-008). It is the format's to say because
	// only the format knows where its artifacts are: npm's tarballs are below the document of the
	// package, NuGet's below the directory of its version list. "" says that the format's cached
	// artifacts are not below one prefix per package, and a merge then lists no cached version.
	ArtifactPrefix(name string) string
}

// MergeResult is what a format's Merge returns: the merged document and the members it left out.
type MergeResult struct {
	Doc []byte
	// LeftOut are the remote members the merge left out because they could not be read, in the order the merge met them.
	LeftOut []LeftOutMember
}

// LeftOutMember is a member a merge left out, with the failure that left it out.
type LeftOutMember struct {
	Member RepoRef
	Cause  error
	// Held says that the merge still lists the versions the member holds, read from the remote's own rows (repositories-and-proxy.md
	// Q-REPO-494, Q-REPO-500): a remote keeps listing what it cached while its upstream's documents cannot be read. A merge whose every
	// member is left out is served when one of them is Held, and answers the first failure otherwise.
	Held bool
}

// LeavesOut reports whether a merge leaves the member of d out for err, met while it read d's document or a document
// through d: a remote member whose upstream failed or served a document the format cannot read (errs.IsMemberFailure),
// while the request goes on. A local member's error, an internal error and a cancelled request fail the merge, since the
// member was not what failed.
func LeavesOut(ctx context.Context, d MemberDocument, err error) bool {
	return err != nil && d.Tier != TierLocal && ctx.Err() == nil && errs.IsMemberFailure(err)
}

// Merged is the result of merging a virtual repository's members.
type Merged struct {
	Bytes []byte
	// MergeFingerprint is an input of the ETag, with the endpoint and the exposure
	// fingerprint.
	MergeFingerprint [32]byte
	// Partial results are never cached; Cache-Status carries detail=partial
	// (R-REPO-020).
	Partial     bool
	CacheStatus string
}

// ShadowOutcome is the result of the shadowing check of R-REPO-048.
type ShadowOutcome struct {
	Proceed bool
	// Code is shadows_remote_package or shadow_check_unavailable.
	Code         string
	RetryAfter   time.Duration
	Undetermined bool
	// Refusal is the error to answer when Proceed is false: 403 shadows_remote_package
	// naming the package and the virtual repositories the caller can read, or 503
	// shadow_check_unavailable with Retry-After. A format returns it as it is.
	Refusal error
	// Shadowed are the pairs (V, R) in which a remote member serves the name, for the
	// security audit event repository.remote_package_shadowed that the commit records
	// when the write proceeds on the strength of manage (R-REPO-048).
	Shadowed []ShadowPair
}

// ShadowPair names a virtual repository and the remote member of it that serves a package.
type ShadowPair struct {
	Virtual, Remote string
}

// PlannedMember is a member that takes part in a request to a virtual repository.
type PlannedMember struct {
	Member RepoRef
	// Tier is TierLocal for a local member and TierRemote for a remote one.
	Tier Tier
	// Position is the member's place in the resolution order (R-REPO-019 step 5).
	Position int
	// MayFill says that the caller may bring content into this member's cache (R-AUTHZ-008); it is
	// false for a member that is not remote. A fan-out to a remote member contacts its upstream
	// only when it is true.
	MayFill bool
}

// VirtualPlan is R-REPO-019 steps 1 to 5 for one caller: the members that take part, after the
// repository's patterns, the pin rules and claims, and the per-member read check
// (R-AUTHZ-009 rule 2).
type VirtualPlan struct {
	// Admitted is false when the virtual repository's own patterns refuse the request; Members is
	// then empty.
	Admitted bool
	// Members are the members the caller may read, in resolution order.
	Members []PlannedMember
	// NotFound is the message of a 404 of the plan (repositories-and-proxy.md R-REPO-072, Q-REPO-382):
	// the sentence that names a member of the project upstream that is not switched on and that would
	// have been asked for the request, for a caller who would read it; "" when there is none. A format
	// that walks the members itself puts it into its own not-found error with [VirtualPlan.Unknown].
	NotFound string
}

// Unknown is the answer of a walk over the plan in which every member answered "not found": err,
// the format's own not-found error, with the plan's NotFound as its message when there is one. The
// kind, the code and so the status stay the format's (R-REPO-072); an error of another kind is
// returned as it is. A caller of a Bastion reads the format's own not-found sentence: the plan's
// names a member it did not address (bastion.md R-BAS-114, Q-BAS-387).
func (p *VirtualPlan) Unknown(err error) error {
	if p == nil || p.NotFound == "" {
		return err
	}
	e, ok := errs.As(err)
	if !ok || e.Kind != errs.NotFound {
		return err
	}
	forward := e.ForwardDetail
	if forward == "" {
		forward = e.Detail
	}
	if forward == "" {
		forward = errs.DetailNotFound
	}
	return errs.E(e.Kind, e.Code, p.NotFound, errs.WithForwardDetail(forward))
}

// ReadShape is how a caller's read of the packages of one repository is decided.
type ReadShape uint8

const (
	// ReadNone: no package of the repository can be read by the caller; a virtual repository
	// holds none of its own.
	ReadNone ReadShape = iota
	// ReadAll: every package and version of the repository can be read; MayRead need not be asked.
	ReadAll
	// ReadRows: the decision depends on the package and the version; MayRead decides each.
	ReadRows
)

// ReadScope is the read scope of one caller on the request's index for a listing (search,
// autocomplete) that names packages of several repositories. It is the unaudited form of the read
// decision: a listing asks it about rows it found itself, so no client has requested a refused
// resource and no denial is recorded. A listing keeps only the rows the scope allows, before it
// counts anything.
type ReadScope interface {
	// Shape classifies a repository by key; a key that was not asked for is ReadNone.
	Shape(repo qname.Repo) ReadShape
	// MayRead decides the read of one version of one package of a repository; version may be empty
	// for a question about the package. A version is decided on the package document's path, as its
	// package is (R-AUTHZ-005); only an endpoint's exposure rules tell one version from another.
	MayRead(repo qname.Repo, pkg, version string) bool
	// CompileRows states MayRead for the rows of one repository as the filter a statement of the format's data port applies
	// (internal/rowfilter, api-and-ui.md Q-API-489), so the database returns only the versions the caller may read; ok is false
	// where the decision point decides the rows in Go (an exposure rule with a version range, a subject a fixed rule decides).
	CompileRows(repo qname.Repo) (rowfilter.Repo, bool)
	// ReadSet is what the caller reads of the packages of one repository as a value, for a document filtered by the package that is kept
	// for every caller who reads the same ([RenditionKey].ReadSet, architecture.md Q-ARCH-80570); ok is false where CompileRows is, and
	// such a caller's document is made at its request and kept for no one.
	ReadSet(repo qname.Repo) (ReadSet, bool)
	// Seal makes the text a format names a caller's reads by into what stands in a rendition key's ReadSet, with the key the read sets'
	// fingerprints are made with: for a document made from the caller's reads of several repositories (a virtual repository's index, one
	// mark per member), whose marks are not all fingerprints. The same text gives the same value on every replica of one key ring, and a
	// rotation of the active key changes it once. ok is false where the host has no key: such a document is kept for no one.
	Seal(text string) (sealed string, ok bool)
}

// ReadSet is what a caller reads of the packages of one repository, as a value.
type ReadSet interface {
	// Fingerprint is the same for two read sets only when they are of one repository and Reads answers alike for every name. It names no
	// package and no pattern. The host makes it with a key of the installation's key ring, so a validator may be a hash of it: every
	// replica makes the same one, and a rotation of the active key changes it once. It stands for the decision of every name, so asking
	// it is a decision that names no package (bastion.md R-BAS-081).
	Fingerprint() string
	// Reads is MayRead(repo, name, "") for every name. The empty string is none and is not read; MayRead takes it for a question about the
	// repository.
	Reads(name string) bool
}

// NoCompiledRows is the CompileRows, the ReadSet and the Seal of a ReadScope whose rows are always decided by MayRead: it has no key, so
// nothing filtered is kept.
type NoCompiledRows struct{}

// Seal implements [ReadScope]: nothing is sealed.
func (NoCompiledRows) Seal(string) (string, bool) { return "", false }

// ReadSet implements [ReadScope]: never stated.
func (NoCompiledRows) ReadSet(qname.Repo) (ReadSet, bool) { return nil, false }

// CompileRows implements [ReadScope]: never compiled.
func (NoCompiledRows) CompileRows(qname.Repo) (rowfilter.Repo, bool) { return rowfilter.Repo{}, false }

// Resolver is virtual resolution as a format meets it (C-5).
type Resolver interface {
	// Plan is R-REPO-019 steps 1 to 5 for the request's caller, for a format that fans a request
	// out to the members itself (the forwarded search of R-NUGET-018): the members that take part
	// for the name of info, in resolution order, each with its tier, position and whether the
	// caller may fill it. It makes no request to a member. For a remote repository addressed
	// directly the plan is the repository itself, and none where a global claim covers the name
	// (R-REPO-023); whether the caller may fill it is the request's own check.
	Plan(ctx context.Context, rq *Request, p Path, info PathInfo) (*VirtualPlan, error)
	// KeepsAway reports whether a claim, a pin rule or an exclude pattern in effect for the
	// request keeps a search term away from a member: the name term (a normalized package name)
	// is not served by the member, or term is the literal stem of a prefix pattern that would
	// keep names away from it (R-NUGET-016 withheld queries). The exclude patterns are those of
	// the addressed repository, of every virtual repository on the member's chain and of the
	// member; an include list keeps no term. The member is one of the Plan's, or the repository
	// of a request that is not virtual. It reads the replica's in-memory index and runs no
	// database query.
	KeepsAway(ctx context.Context, rq *Request, member RepoRef, term string) (bool, error)
	// ReadScope is the read scope of the request's caller for the repositories by key, for the
	// rows of a listing.
	ReadScope(ctx context.Context, rq *Request, repos []qname.Repo) (ReadScope, error)
	// Artifact plans (R-REPO-019 steps 1 to 5) and walks the tiers of step 6,
	// serving the first hit.
	Artifact(ctx context.Context, rq *Request, p Path, info PathInfo, w http.ResponseWriter) error
	// Check plans as Artifact does and walks the first two tiers of step 6 (the local members,
	// then the remote members' caches), fetching no artifact, and decides the checks of a
	// download (ItemStore.Check) for the first stored hit without serving it: nil when Artifact
	// would serve it or when no member stores it yet (signatures.md Q-SIG-241).
	Check(ctx context.Context, rq *Request, p Path, info PathInfo) error
	// Metadata plans and merges through the merged-metadata cache (R-REPO-020), with
	// the request's format's VirtualAdapter as the merger.
	Metadata(ctx context.Context, rq *Request, p Path, info PathInfo, variant string) (*Merged, error)
	// DeployTarget resolves the repository a deploy to a virtual repository goes to
	// (R-REPO-021): 405 no_deploy_target when there is none.
	DeployTarget(ctx context.Context, rq *Request) (*repository.Repository, error)
	// ShadowCheck runs after Authorize allowed the write and before the commit,
	// with no transaction open (R-REPO-048).
	ShadowCheck(ctx context.Context, rq *Request, name string) (ShadowOutcome, error)
	// Resolved counts one resolution through the request's virtual repository in quader_virtual_resolutions_total
	// (R-REPO-047), for a format that walks the members of a Plan itself: the tier that served it, or ResolvedNone.
	Resolved(rq *Request, source ResolutionSource)
}

// ResolutionSource is the tier that served a resolution through a virtual repository (R-REPO-047).
type ResolutionSource string

// The sources of quader_virtual_resolutions_total.
const (
	ResolvedLocal    ResolutionSource = "local"
	ResolvedCache    ResolutionSource = "cache"
	ResolvedUpstream ResolutionSource = "upstream"
	ResolvedNone     ResolutionSource = "none"
)
