package formats

import (
	"context"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/guided-traffic/quader/internal/remotecuration/rules"

	"github.com/google/uuid"

	"github.com/guided-traffic/quader/internal/qname"
)

// Host is the core as a format reaches it (R-ARCH-009). One Host serves a replica
// and holds no request state (R-ARCH-032): what belongs to a request - the
// subject, the index, the endpoint - is in the [Request] that every call takes.
// internal/formathost implements it over the item store, the package rows, the
// remote and virtual engines and the decision point.
type Host interface {
	// Begin gives a request the state the host keeps for it - the write decisions the
	// transaction of a write records (R-AUTHZ-029) and the spool files - and returns the
	// function that releases it: the spool files, on every path. The dispatcher calls it
	// once, after it built rq and before the handler runs, and defers the result. The
	// state is bound to rq and to every request derived from it ([Request.Member],
	// [Request.WriteTarget]); the host itself holds none (R-ARCH-032, Q-ARCH-265).
	Begin(rq *Request) (finish func())
	// Authorize decides the target for rq.Subject on rq.Index (authz.Decider.DecideOn)
	// and returns the refusal of R-AUTHZ-016, or nil. The host completes the
	// coordinate - repository, class, format and the kind of the route - so a
	// format names neither another repository nor another endpoint (Q-ARCH-189).
	// It also applies the repository's include and exclude patterns to the
	// target's package or path (R-REPO-005): a read answers 404, a write 403
	// not_admitted.
	Authorize(ctx context.Context, rq *Request, t Target) error
	// WikiReadable reports whether rq.Subject may read the wiki of t's package (and version) in rq.Repo, on rq.Index
	// (authz.Decider.WikiReadableOn). It is a question: nothing is audited or counted. A handler asks it before it puts a wiki
	// member into a document whose artifacts it serves, and leaves the member out on false (R-AUTHZ-034).
	WikiReadable(ctx context.Context, rq *Request, t Target) bool
	// ReadableAnonymously reports whether a caller without a credential, on the request's endpoint and through its Bastion, may
	// read the repository the client addressed (rq.Addressed: the virtual repository of a member's request), on rq.Index: never
	// where the endpoint admits no request without a credential (R-EP-010), otherwise the read the coarse check decides
	// (authz.Decider.ReadableOn), so a virtual repository is readable only when it and every member are public (R-AUTHZ-009 rule 6).
	// It is a question: nothing is audited or counted. A document that tells a client whether to send its credential before any
	// challenge asks it (Cargo's auth-required, R-CARGO-003), and one that tells it whether the repository is private (Hugging Face's
	// model info, R-HF-020).
	ReadableAnonymously(ctx context.Context, rq *Request) bool
	// PathsAllowed decides one action for many canonical paths of the request's repository, for the request's subject, on the index the
	// request decides on, and reports per path whether it is held: the listing form of Authorize (R-AUTHZ-016: a listing contains only what
	// the subject may read; a subtree is deleted only if every item may be). It completes each path's coordinate with the package and the
	// version the format's Classify gives it, as Authorize would see it, and applies the repository's include and exclude patterns and, on a
	// remote repository, the refusal of a name a global claim covers, as Authorize does. It writes no audit event: a list that omits entries
	// is not a refusal. The request's own target stays an Authorize; only the filtering of lists and the checks of a cascade use this.
	PathsAllowed(ctx context.Context, rq *Request, a Action, paths []string) ([]bool, error)
	// PathsDecision is PathsAllowed in two steps: what it needs from the database is read before it returns, and the function it returns
	// decides in memory. A handler that decides while it reads rows uses it: the rows' transaction holds a connection, and a decision
	// that waits for a second one can wait for itself.
	PathsDecision(ctx context.Context, rq *Request, a Action) (func(paths []string) ([]bool, error), error)
	// CheckOwnership is the ownership rule of R-AUTHZ-018 asked before a body is read: the
	// early, read-only form of what [PackageWriter.Claim] decides in the commit transaction. It
	// locks and claims nothing and refuses a caller who is not allowed to write the package, so
	// that a request nobody could commit is not read, spooled and validated first. The commit
	// decides again and is the decision that counts.
	CheckOwnership(ctx context.Context, rq *Request, t Target, w OwnershipWrite) error
	// Write runs fn in one transaction (meta.Runner.InTx, R-ARCH-019) with the
	// package writer bound to rq. The audit event and the notifications commit
	// with it. fn may run again after a serialization failure.
	Write(ctx context.Context, rq *Request, fn func(tx Tx, w PackageWriter) error) error

	// Ingest is the upload pipeline of storage.md.
	Ingest() Ingestor
	// Items reads repository paths and serves them.
	Items() ItemStore
	// Packages reads the package and version rows.
	Packages() PackageStore
	// Remote is the remote engine (C-4). A Host built without it answers every
	// call with an internal error that says so, never as if nothing was found.
	Remote() RemoteFetcher
	// Resolver is virtual resolution (C-5). Same rule as Remote.
	Resolver() Resolver
	// Links builds every absolute URL a response hands out (C-11).
	Links(rq *Request) LinkBuilder
	// Renditions is the per-replica cache of rendered documents (C-12).
	Renditions() RenditionCache
	// Readings is the per-replica cache of what the formats keep parsed of stored documents (architecture.md R-ARCH-032, ADR-942).
	Readings() ReadingCache
	// FormatData returns the data port bound to a format (C-3), nil for a format
	// without Descriptor.DataPort. The format asserts its own port type.
	FormatData(id ID) any
	// RestoredAt returns system_state restored_at (C-16), the zero time until a
	// restore has run (M5).
	RestoredAt(ctx context.Context) (time.Time, error)
	// Uploads is the multi-request upload session port of R-STOR-011: a blob sent over several requests and replicas,
	// whose state is PostgreSQL and one S3 multipart upload and never a replica's memory or spool (INV-18).
	Uploads() UploadSessions
	// Vulnerabilities is the scanning's data as an audit route reads it (R-VULN-017, R-VULN-018, ADR-150): the state
	// of an ecosystem's advisory data, its advisories, the internal names and the matcher. A host that has not wired
	// the scanning answers [NoVulnerabilityData], so a format never meets nil.
	Vulnerabilities() VulnerabilityData
	// Markup renders Markdown and sanitizes HTML under the policy of the README renderer (R-UI-008), for the text of a format's
	// documentation (ADR-196, R-ANS-039). A host that has not wired the renderer answers [NoMarkup], so a format never meets nil.
	Markup() Markup
	// Signatures are the verdicts of signatures a format asks before it serves one to a client (signatures.md R-SIG-028). A host that
	// has not wired the trust step answers [NoSignatureVerdicts], so a format never meets nil.
	Signatures() SignatureVerdicts
	// RecordRefusal records a refusal of a remote repository's delivery rules that reaches the client (remote-curation.md R-CUR-004):
	// the event, the metric and the count in the request list. [ServeRoute] calls it once for the refusal a route answers, wherever it
	// was decided (before a fill, at the serve point, at a document); a format does not call it. A host that records nothing does
	// nothing.
	RecordRefusal(ctx context.Context, rq *Request, rf *rules.Refusal)
	// Logins is the login of the client's own login command, which a format's identity routes call (R-AUTH-034, R-AUTH-035,
	// ADR-334). A host that has not wired it answers [NoCommandLineLogins], so a format never meets nil.
	Logins() CommandLineLogins
	// DownloadGrants puts the download grant of the request's token on a URL of a route that declares Route.DownloadGrant
	// (endpoints.md R-EP-021, ADR-340). A host that has not wired it answers [NoDownloadGrants], so a format never meets nil.
	DownloadGrants() DownloadGrants
	// XetTokens issues the Xet access token of a Hugging Face client (formats/huggingface.md R-HF-029, ADR-486). A host that has not
	// wired it answers [NoXetTokens], so a format never meets nil.
	XetTokens() XetTokens
	// UploadGrants puts the upload grant of the request's token on a URL of a route that declares Route.UploadGrant (ADR-486). A host
	// that has not wired it answers [NoUploadGrants], so a format never meets nil.
	UploadGrants() UploadGrants
	// Files hands a request to another repository of the request's project whose format serves its reads at /files/, decided for the
	// request's caller (formats/npm.md R-NPM-034, ADR-525). A host that has not wired it answers [NoFileHandover], so a format never
	// meets nil.
	Files() FileHandover
	// TrustedPublishing is the CI exchange of a client's native trusted publishing, whose audience a format's answer may name
	// (formats/vsx.md R-VSX-027, Q-ARCH-1502). A host that has not wired it answers [NoTrustedPublishing], so a format never meets nil.
	TrustedPublishing() TrustedPublishing
}

// Ingestor is the upload pipeline of R-ARCH-014.
type Ingestor interface {
	// Spool reads the body into the replica-local spool and hashes it in one pass
	// (R-STOR-004): admission, single-pass digests, length and digest checks. The
	// coarse check ran before; the body is not read earlier.
	Spool(ctx context.Context, rq *Request, body io.Reader, o IngestOptions) (Spooled, error)
	// Bound is a body the format parses as it arrives instead of spooling it whole (a Hugging Face commit, formats/huggingface.md
	// R-HF-025), held to the bound Spool holds a request's body to: the repository's upload limit and the system's (R-STOR-117). A
	// declared length above it (length, 0 or less unknown) is refused before a byte is read, and the read that crosses it fails, both with
	// Spool's 413. The format spools what it keeps of the body with Spool, each part once, so nothing of it is staged twice (ADR-629).
	Bound(ctx context.Context, rq *Request, body io.Reader, length int64) (io.Reader, error)
	// Stored is the spool of the content of a live file of rq.Repo that Items().Stat read, without its body: the digests of the
	// file's blob stand for the content, so that Commit links that blob as the lead or a companion and reads and writes no byte
	// (R-STOR-005's deduplication; a Hugging Face commit keeps its parent's files so, formats/huggingface.md Q-HF-78). The caller
	// decided what the file may be taken for. The host admits the size against the repository's quota as Link does (R-STOR-029). An
	// item of another repository, a folder, and a file whose content is not intact are errs.NotFound (ADR-532).
	Stored(ctx context.Context, rq *Request, it Item) (Spooled, error)
	// Commit stores the spooled body: the blob, the item row, the hooks and the
	// audit row in one transaction (items.Store.Commit with Origin Upload). It
	// marks the request committing (R-ARCH-024 step 5). The format decided deploy
	// and overwrite on the inspected identity before. The [Commit.Companions] go in
	// the same transaction: everything one client request writes commits as a unit
	// (R-ARCH-009), so a failure of any file leaves none of them.
	Commit(ctx context.Context, rq *Request, sp Spooled, c Commit) (Committed, error)
	// DeclareChecksum takes the upload of a checksum file at p, `<file>.sha256`, `.sha512`, `.sha1` or `.md5`, on a route of a format
	// that declares catalog.Facts.ChecksumSidecars, by the rule /files/ applies to one (storage.md R-STOR-010, formats/maven.md
	// Q-MVN-29): deploy is decided on the file's path, with the package and version the format's Classify gives it; at most 4096
	// bytes of body are read and the digest parsed (400 checksum_invalid); the write is decided again after the body (R-AUTHZ-015); and
	// the declaration is recorded with the request's write decisions in one transaction: checked against the live file (409
	// checksum_mismatch) and kept as its declared digest, or, while no file lives at the path, kept for the same uploader's commit of
	// the file, which [Ingestor.Commit] then refuses with 409 checksum_mismatch for other content. pending says that it waits for its
	// file. A path that names no checksum file, and a format that does not declare the fact, are internal errors.
	DeclareChecksum(ctx context.Context, rq *Request, p Path, body io.Reader) (pending bool, err error)
	// Close removes the spool file. The dispatcher closes every spool of a request
	// on every path.
	Close(sp Spooled)
	// Link commits an item at c.Path with the content of the item named by from, with no body (R-STOR-008, deploy by checksum):
	// the mount of an OCI blob from another repository, the link step of a push through a virtual repository, the tag item of a
	// push by tag whose manifest is stored. The source is named by the qualified name of its repository and a path, never by a
	// digest and never by a repository reference the caller supplies: the host resolves the repository by name (its id, class and
	// format), and refuses a repository of another format than rq.Repo's. The read of the source is decided as a read of it is: the
	// decision point on a fresh index, the repository's include and exclude patterns and, for a remote repository, the refusal of a name
	// a global claim covers (Host.Authorize on a request derived for the source); for a virtual repository the routing of the name
	// (claims, pin rules, member patterns) and the per-member read check, in member order, as the virtual engine makes them. It then
	// checks that the item is a live untrashed file that holds a blob the store serves and that no finding blocks its version. It does
	// not run the format's serve check (ServeCheck) nor the remote gate of the serving path. Every refusal answers errs.NotFound (a failure of the host's own, a store error, passes through), the
	// same for an item or a repository that does not exist and one the caller may not read. The size and the digests are those of the blob row. It does not depend on storage.deploy_by_checksum, which is
	// the switch of a client's deploy by checksum header. It is the commit of [Ingestor.Commit] without the body: the item
	// row, the storage hook, the audit row and the recorded write decisions in one transaction. c.Companions must be empty.
	// The write decisions (deploy, overwrite) on the target are the caller's, as for Commit.
	Link(ctx context.Context, rq *Request, from SourceRef, c Commit) (Committed, error)
}

// SourceRef names the item a link takes its content from: the qualified name of its repository and the canonical path of the item in
// it. For a virtual repository the item is the first member's that holds the path.
type SourceRef struct {
	Repo qname.Repo
	Path string
	// Mount says that the client named the source itself (an OCI mount): a link that stores a file from another repository is recorded at
	// the source as a download with the delivery `mount`, counted in no statistics (R-OCI-012). A link the format makes of its own, inside
	// one repository or in a push through a virtual one, leaves it false.
	Mount bool
}

// SessionRef names a session in a call: its id and the binding the format started it with. Every call repeats both, so a session
// of another binding (another OCI image name) is not found, whatever its id.
type SessionRef struct {
	ID      uuid.UUID
	Binding string
}

// UploadSessions is the multi-request upload port of R-STOR-011 as a format reaches it. The host decides on every call, as the
// request's subject and on the request's index, that the principal is the session's, that the session was started for the
// binding of the call, and that `deploy` is still allowed on the session's Target (a permission revoked during an upload
// ends it); the format decides nothing about a session. Whatever is wrong, a session of another principal or binding, an
// unknown, expired or finished one, a permission that is gone, answers errs.NotFound (OCI BLOB_UPLOAD_UNKNOWN).
type UploadSessions interface {
	// Start opens a session for binding (a string of the format: the OCI image name) that writes to target. The host validates
	// target against the request: it is rq.Repo for a local repository and the deployment target of rq.Repo for a virtual one
	// (R-OCI-028), and any other repository is refused with an internal error. The decision of `deploy` on it is the host's.
	// declared is the blob's length the client announced at the start (Ollama's X-Content-Length), 0 when its protocol announces
	// none: a length above the session's bound or the quota is refused before the session exists, and the session receives no byte
	// beyond it (storage.md R-STOR-117).
	Start(ctx context.Context, rq *Request, target RepoRef, binding string, declared int64) (UploadSession, error)
	// Get reads a session.
	Get(ctx context.Context, rq *Request, ref SessionRef) (UploadSession, error)
	// Append writes body at offset; an offset below zero appends at the received count. An offset other than the received
	// count, and a claim another request holds, is an *errs.Error of kind RangeNotSatisfiable (416), and the bytes the request
	// had read are not recorded. Whatever the outcome, received is the byte count the session has recorded after the call, so
	// that the format renders the Range header of a 416 from a typed value and not from the error text.
	Append(ctx context.Context, rq *Request, ref SessionRef, offset int64, body io.Reader) (received int64, err error)
	// Finalize completes the session with the SHA-256 the client names, after the bytes of last, and commits the blob as
	// the item c names. offset is Append's: the received count the bytes of last must start at (an offset below zero
	// appends at the end), decided under the session's claim; any other count is a 416 as for Append, with the received count in Committed.Received. A digest that is not the computed one is an error of kind Invalid and keeps the session open; a
	// finalize cut by a drain is repeated by the client's retry and continues at the recorded state.
	Finalize(ctx context.Context, rq *Request, ref SessionRef, offset int64, sha256 [32]byte, last io.Reader, c Commit) (Committed, error)
	// Abort ends the session and removes what it staged.
	Abort(ctx context.Context, rq *Request, ref SessionRef) error
	// PartSize is the part size a session started now cuts a blob into, and the refusal (413, naming the key that raises the bound)
	// of a declared length above a session's bound on target or above its quota, before any session exists (storage.md R-STOR-117):
	// an answer that names the parts of an upload ahead of it asks it. target is validated as for Start.
	PartSize(ctx context.Context, rq *Request, target RepoRef, declared int64) (int64, error)
	// Hold opens the session of a blob its client names by its SHA-256 sum and its length declared before it sends a byte, or returns
	// the live session of the same principal, addressed repository, binding and sum: one at a time per blob, found again by Find
	// (Hugging Face's LFS object, formats/huggingface.md R-HF-028; ADR-537). The rest is Start's.
	Hold(ctx context.Context, rq *Request, target RepoRef, binding string, sum [32]byte, declared int64) (UploadSession, error)
	// Find reads the live session Hold opened for the request's principal, the binding and sum, decided as Get decides; false when there
	// is none or the caller may not continue it.
	Find(ctx context.Context, rq *Request, binding string, sum [32]byte) (UploadSession, bool, error)
	// FindMany is Find for many sums of one binding, found in one statement whatever their number (an LFS batch, formats/huggingface.md
	// R-HF-027): the session of each sum that has one the caller may continue; a sum without one is absent.
	FindMany(ctx context.Context, rq *Request, binding string, sums [][32]byte) (map[[32]byte]UploadSession, error)
	// Assemble is Finalize without its commit (R-STOR-011 finalize steps 1 and 2): after the bytes of last the computed SHA-256 must be
	// sum, else an error of kind Invalid that keeps the session open, and the staging object is assembled. The session then waits,
	// UploadSession.Assembled, for the commit of another request that takes it by Held, or for its expiry.
	Assemble(ctx context.Context, rq *Request, ref SessionRef, offset int64, sum [32]byte, last io.Reader) (UploadSession, error)
	// Held is the spool of an assembled session for [Ingestor.Commit], as the lead or a companion: its digests are the session's, its
	// object write the server-side copy of the staging object, and the commit's transaction ends the session, whose staging objects are
	// removed after it. An open, finished or unknown session answers errs.NotFound.
	Held(ctx context.Context, rq *Request, ref SessionRef) (Spooled, error)
	// FindBound is Find for a binding that names one blob of its own, [GroupedBinding]'s (ADR-541): the live session Hold opened for the
	// request's principal and the binding, whatever SHA-256 it declared.
	FindBound(ctx context.Context, rq *Request, binding string) (UploadSession, bool, error)
	// Read opens the bytes of an assembled session that no commit takes but a later request reads back (a Hugging Face xorb, read by
	// the shard that names it, formats/huggingface.md R-HF-031; ADR-541), decided as Get decides. An open, finished or unknown session
	// answers errs.NotFound. The caller closes the reader; the session stays until Abort or its expiry.
	Read(ctx context.Context, rq *Request, ref SessionRef) (io.ReadCloser, error)
}

// bindingUnit separates the parts of a grouped binding (ADR-541).
const bindingUnit = "\x1f"

// GroupedBinding is the binding of one blob of a group of upload sessions (ADR-541): the host decides it on pkg, as a binding of pkg
// alone, and the sessions of one group of one principal count as one toward storage.uploads.max_open_sessions (R-STOR-117), so that an
// upload of many pieces (a Hugging Face Xet upload's xorbs, formats/huggingface.md R-HF-030) holds one place. Neither group nor member
// may contain the separator.
func GroupedBinding(pkg, group, member string) string {
	return pkg + bindingUnit + group + bindingUnit + member
}

// BindingPackage is the package a binding is decided on: a grouped binding's first part, any other binding whole.
func BindingPackage(binding string) string {
	if i := strings.Index(binding, bindingUnit); i >= 0 {
		return binding[:i]
	}
	return binding
}

// UploadSession is a session as a format sees it.
type UploadSession struct {
	ID uuid.UUID
	// Target is the repository the session writes to.
	Target RepoRef
	// Binding is the string the session was started with.
	Binding string
	// Received is the byte count recorded so far.
	Received int64
	// PartSize is the size of the parts the session cuts the blob into (storage.uploads.part_size, fixed when it started);
	// a client is told it as the minimum chunk length.
	PartSize int64
	// Assembled says that every byte is there and checked against the session's SHA-256 (Assemble ran or runs): the session takes no
	// more bytes and waits for its commit.
	Assembled bool
}

// Commit is one upload to commit.
type Commit struct {
	Path       Path
	MediaType  string
	CreateOnly bool
	// MayOverwrite says that Authorize(Overwrite) passed before the commit
	// (R-ARCH-014 step 5, Q-STOR-144).
	MayOverwrite bool
	// MayReplace is the SHA-256 of the one content at the path that the commit
	// may replace without MayOverwrite: the format decided the move of that
	// content alone (an OCI attachment tag that only grows, formats/oci.md
	// R-OCI-055). Other content found at the path is refused as without
	// MayOverwrite. Companions do not take it.
	MayReplace []byte
	Inspection *Inspection
	// Payload reaches OnCommit as CommitEvent.Payload.
	Payload any
	// Companions are the other files of the same request: they commit in the
	// transaction of this one, after it, each with its own OnCommit
	// (CommitEvent.Lead is this item). They take the lead's CreateOnly and
	// MayOverwrite, since the format decided the write as a whole. A companion
	// goes with a lead that changed: when the lead is identical to what is stored
	// nothing is written, and [Committed.Companions] is empty.
	Companions []Companion
}

// Companion is a file committed with the lead of a [Commit]: the attachment of a
// publish (an npm provenance bundle) or a file derived from the lead (a NuGet
// package's generated manifest), spooled with [Ingestor.Spool] like the lead.
type Companion struct {
	Spooled   Spooled
	Path      Path
	MediaType string
	// Generated marks a file the format derived from the lead, not one a client
	// sent; the item row records it, so that a raw write to it can be refused.
	Generated bool
	// Payload reaches OnCommit as CommitEvent.Payload of this file.
	Payload any
}

// Committed is the outcome of a commit.
type Committed struct {
	Item ItemRef
	// Created is true for a new path and for a replacement, Identical for the same
	// content at the path.
	Created, Overwritten, Identical bool
	// Companions are the items of [Commit.Companions], in order; empty when the lead
	// was Identical.
	Companions []ItemRef
	// Received is set by [UploadSessions.Finalize] alongside a refusal of the kind RangeNotSatisfiable: the byte count the session has
	// recorded, for the Range header of the 416. It is zero otherwise.
	Received int64
}

// Item is a file or folder as the item store reads it.
type Item struct {
	Ref       ItemRef
	Folder    bool
	Size      int64
	Digests   Digests
	MediaType string
	Modified  time.Time
	// Version is the version the item belongs to; 0 for none.
	Version VersionID
	// Handle belongs to the Host implementation: what Stat read, so that Serve
	// does not read the row again. A format never reads or sets it.
	Handle any
}

// ItemStore reads and serves the items of repositories.
type ItemStore interface {
	// Stat reads the item at a path from PostgreSQL alone.
	Stat(ctx context.Context, repo RepoRef, p Path) (Item, bool, error)
	// Serve runs ServeCheck(mode), then the ETag, the conditionals, Range,
	// Repr-Digest, the streaming and the download statistics (edge.ServeItem).
	Serve(ctx context.Context, rq *Request, w http.ResponseWriter, it Item, mode ServeMode) error
	// Check decides the checks of a download of the item (the malware gate, the vulnerability
	// block and the signature gate, signatures.md R-SIG-069) without serving it, waiting as a
	// download waits: nil when Serve would pass them, else the refusal or the pending answer. It
	// counts no download and records the refusal as a download's. A format whose client reads a
	// document before the artifact, and shows that document's error text but not the artifact's,
	// asks it where it serves the document (Ansible Galaxy's version document, Q-SIG-241).
	// An item whose Ref.Path is set to another name of the same content, stored or not, is decided under that name: the malware
	// gate reads a verdict by the file's name (malware-scanning.md R-MAL-002). A format that serves content for several names asks
	// for those whose reading differs, two at the most (formats/huggingface.md R-HF-034). It reads no further item.
	Check(ctx context.Context, rq *Request, it Item) error
	// Open reads the content of an item through the verifying reader, whole.
	Open(ctx context.Context, it Item) (io.ReadCloser, error)
	// OpenRange reads length bytes of an item's content from offset, as stored: a range cannot be verified (H-11). The caller has run
	// Check first; a range beyond the content is an error. A format that serves a body it builds from parts of a stored file reads
	// them by it (a Hugging Face xorb, formats/huggingface.md R-HF-034).
	OpenRange(ctx context.Context, it Item, offset, length int64) (io.ReadCloser, error)
	// RecordDownload counts a download of an item that the format answered with the same bytes from a stored document of its
	// own, not through Serve: a remote OCI tag's manifest, answered from its metadata entry, is a download of the item that holds
	// the manifest under its digest (R-STOR-015, R-API-079). The caller has written the whole body with 200; a HEAD, a 304 and a
	// range are not counted, nor is the read of a caller who may not download the item (authorization.md Q-AUTHZ-42960). It never blocks
	// and never fails the request.
	RecordDownload(ctx context.Context, rq *Request, it Item)
}

// PackageStore reads the package and version rows (FMT-007). Writes go through
// the [PackageWriter] of a storage hook or of [Host.Write].
type PackageStore interface {
	// Package returns the row of a normalized name.
	Package(ctx context.Context, repo RepoRef, name string) (PackageRow, bool, error)
	// Versions lists the live versions with the package's revision, read together in one
	// statement, so the revision is the one the versions belong to.
	Versions(ctx context.Context, repo RepoRef, name string) ([]VersionRow, RevSeq, error)
	// RevSeqs returns packages.rev_seq per repository id; a repository without the
	// package maps to 0 (R-ARCH-015).
	RevSeqs(ctx context.Context, repos []RepoRef, name string) (map[int64]RevSeq, error)
}

// LinkBuilder builds every absolute URL a response hands out on the response base
// URL of the request's endpoint and host (R-EP-003, R-ARCH-006, R-ARCH-007).
// Nothing else reads the host (C-11).
type LinkBuilder interface {
	// Base is the response base URL: "https://quader.example.com".
	Base() string
	// Registry is the base URL followed by the protocol base path of the format with the project and the key filled in:
	// "<base>/api/<format>/<project>/<key>/", or "<base>/v2/<project>/<key>/" for the format that declares the registry
	// root; the key may be "<remote>~cache".
	Registry(serving qname.Repo) string
	// ClientName is the name of a package as the client of the request's host spells it: "<project>/<key>/<name>" on the shared host,
	// where the repository is part of the image name, and the bare name on a host whose root is bound to the repository
	// ([EndpointFacts.Bound]). It must be called on the addressed request, the one the dispatcher built, and not on one derived
	// through [Request.Member] for a member of a virtual repository: the derived request names the member, and the client spelled
	// the name for the repository it addressed. Registry on such a host renders the base path without the project and the key: "<base>/v2/".
	ClientName(name string) string
	// Repository is Registry(rq.Repo.Key).
	Repository() string
	// RepositoryAt is the repository of the request's format whose registry a URL names, on any endpoint of the installation and on the
	// host of the request: Registry(<that repository>) on one of their base URLs, with or without its last slash. ok is false for every
	// other URL; the repository need not exist (endpoints.md Q-EP-3280).
	RepositoryAt(registry string) (repo qname.Repo, ok bool)
	// Path is Repository() + p with every segment escaped once.
	Path(p string) string
	// File is the /files/ URL of a stored item (downloadUrl).
	File(repoKey qname.Repo, p string) string
	// Page is the address of a screen of the web interface, "<ui base>/ui/<route>", for a link a protocol answer hands a person:
	// route is the screen's address below a locale ("projects/<project>/packages/<format>/<name>@<version>"), its segments escaped by
	// the caller. The web interface is the default endpoint's alone (Q-EP-13), so on a further endpoint its base is server.base_url;
	// everywhere else, a Bastion's own pages included, it is Base. A further endpoint may name another origin or none
	// (ui_base_url, endpoints.md Q-EP-112): Page is then "", and the caller leaves the link out.
	Page(route string) string
}

// RenditionKey identifies a rendered document. The cache is keyed by every field of
// the key, so a rendition is found only under all of its inputs (R-ARCH-012,
// R-NPM-013; C-12). The ETag of a rendition is the format's own: it hashes the
// inputs it keeps (npm: document.Inputs; NuGet: the weak ETag of its document leaf,
// Q-NUGET-9) and keeps them in step with this key by hand. One ETag derived from the
// key by the core is not part of the frozen contract; it would be a helper added
// later (Q-ARCH-261).
type RenditionKey struct {
	Repo     RepoRef
	Package  string
	RevSeq   RevSeq
	Variant  string
	Encoding string
	BaseURL  string
	// Endpoint and Exposure make a rendition per endpoint (R-EP-018); Exposure is
	// "" in mode all.
	Endpoint string
	Exposure string
	// ReadSet names the reads of the callers a document filtered by the package was rendered for: their [ReadSet].Fingerprint, or, for a
	// document made from the reads of several repositories, the format's marks of them sealed by [ReadScope].Seal, never a hash of the
	// format's own. "" is a rendition that every caller of the endpoint shares, so a filtered document without either is not kept
	// (Q-ARCH-80570, Q-ARCH-88660).
	ReadSet string
	// Settings is serving_version of the serving repository plus the format's
	// byte-changing quader.yaml keys.
	Settings      string
	RenderVersion int
}

// RenditionCache is the per-replica, size-weighted cache of rendered documents
// (cache.rendition_bytes). A document above an eighth of the budget is not stored.
type RenditionCache interface {
	Get(k RenditionKey) ([]byte, bool)
	Put(k RenditionKey, doc []byte)
	// Load is the document under k, rendered by render where the cache does not hold
	// it: one render per key in flight on the replica, whose result every concurrent
	// Load of the key waits for and shares, a document above the bound included, which
	// is then not stored (architecture.md Q-ARCH-1360). An error is shared and not
	// stored; a caller whose wait ended with the first caller's cancelled context, or
	// with an error that is that caller's own (errs.Own), renders itself. The document
	// is shared: no caller changes it.
	Load(ctx context.Context, k RenditionKey, render func(context.Context) ([]byte, error)) ([]byte, error)
}
