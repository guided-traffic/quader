package formats

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"time"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/mirror/discover"
	"github.com/guided-traffic/quader/internal/repository"
)

// RemoteContext is what a remote adapter learns of the repository it works for.
type RemoteContext struct {
	Repo *repository.Repository
	// Upstream is remote.url.
	Upstream *url.URL
	// Settings is the format's member of the repository document.
	Settings json.RawMessage
	// Discovery is what [Discoverer.ParseDiscovery] returned for the stored discovery document: nil for a
	// format without one, and for the request of the discovery document itself.
	Discovery any
	// Data is the format's bound data port of the replica the call runs on (C-3), as the storage hooks get it, so that a
	// hook reaches what the replica configured for the format: NuGet's InspectFill reads a cached package within the
	// replica's nuget.archive limits, as a push does (ADR-326), and an Ollama remote's handshake reads the remote's own key
	// (R-OLL-011) in every request the engine makes, a mirror pass's and the catalogue's among them. nil without
	// Descriptor.DataPort, and in the credential exchange of a request the engine makes without the format's adapter.
	Data any
	// Reread is true when InspectFill reads a file the remote stores already ([CommitEvent.Reread]). The file was held to its upstream's
	// index when it was fetched; the index may have dropped it since, which is no reason to refuse it now.
	Reread bool
	// PassesThrough is true when InspectFill reads a file the remote passes through (repositories-and-proxy.md R-REPO-044): nothing is
	// committed, so the method reads no stored document for a hook and leaves every [DocumentRead] zero.
	PassesThrough bool
}

// Prepared is what PrepareFill derived from a fetched document outside any
// transaction (C-6).
type Prepared struct {
	// Mappings are the URL map rows of R-REPO-043. The format builds them from the
	// package identity; the core checks each against the document's package.
	Mappings []URLMapping
	// Aliases are further paths of the repository the fetched document is entered under as artifacts: in the fill transaction
	// each becomes an item for the same blob and an artifact cache entry, so that a document fetched by one name (an OCI tag) is
	// served by the other (its digest) without a request to the upstream (R-OCI-022). Only paths derived from the document's
	// own bytes; a path that holds an entry already keeps it. The storage hook runs for each alias item with [OriginFill].
	Aliases []Path
	// Data is format data handed to OnFill: npm's document time, version list and
	// removal marks. It lives until the fill's commit ended, so what it holds
	// beyond a few names is charged with workmem.Hold (Q-ARCH-192340).
	Data any
}

// URLMapping maps a repository path to the upstream URL it came from. Without one, the path is requested as UpstreamRequest builds it, and
// the address an earlier document gave it is dropped.
type URLMapping struct {
	Path     Path
	Upstream string
}

// FillDecision is the answer of OnFill to the core.
type FillDecision uint8

const (
	// FillByFetchTime stores the document unless the entry that is stored was fetched
	// later (R-REPO-026): the rule of a format that has no order of its own.
	FillByFetchTime FillDecision = iota
	// FillKeepStored keeps the stored document and renews only its freshness.
	FillKeepStored
	// FillReplaceStored stores the document whatever fetch time the stored entry has: the
	// format recorded it as newer by an order of its own, such as time.modified.
	FillReplaceStored
)

// FillEvent is what OnFill learns of a metadata fill. It runs in the fill
// transaction, under the cache entry's row lock.
type FillEvent struct {
	Repo     RepoRef
	Path     Path
	Variant  string
	Digest   [32]byte
	Replaces bool
	Prepared Prepared
	// Upstream is remote.url as the request of this document was built from it. The repository's may be another by now: a format that
	// records facts of its upstream compares the two in tx.
	Upstream string
	// StoredAt is when the stored copy was fetched; zero when there is none.
	StoredAt time.Time
	// FetchedAt is when this document was fetched, on PostgreSQL's clock: the time the
	// core stores it with. The core keeps a stored entry that was fetched later
	// (R-REPO-026), so a format that records facts of the document decides on the same
	// comparison and records them only when StoredAt is not after FetchedAt.
	FetchedAt    time.Time
	StoredDigest [32]byte
	ETag         string
	LastModified time.Time
	// Packages: a remote fill is a rev_seq trigger (R-ARCH-012).
	Packages PackageWriter
	Data     any
	// DropFiles removes the remote's stored files at the canonical paths for good, in the fill's transaction, as the system: what the
	// verified document says the upstream replaced (formats/hex.md Q-HEX-108). The format's storage hook runs for them and artifact.deleted
	// is written per file, as for every removal of a remote's file. Nil where the host binds no item store; a format that needs it refuses
	// the fill then.
	DropFiles func(ctx context.Context, paths ...string) error
	// Held reads, in the fill's transaction, the stored artifacts the remote holds at the canonical paths, with what the upstream stated
	// of the bytes when they were fetched: a document that says what the upstream has at a path now is compared with them. A path the
	// remote holds nothing at has no element. Nil where the host has no entries to read.
	Held func(ctx context.Context, paths ...string) ([]HeldFile, error)
	// RecordReplaced writes the event proxy.upstream_replaced in the fill's transaction, as the system: the fill found that the upstream
	// put another file at the path and removed the held one with DropFiles. Nil where the host binds no audit recorder.
	RecordReplaced func(ctx context.Context, r ReplacedFile) error
}

// HeldFile is a stored artifact of a remote as [FillEvent].Held reads it.
type HeldFile struct {
	Path   string
	SHA256 [32]byte
	Size   int64
	// ETag and LastModified are the upstream's in the answer whose body was stored, as the core keeps them; "" and zero for none.
	ETag         string
	LastModified time.Time
	// StoredAt is when the bytes were stored, on PostgreSQL's clock.
	StoredAt time.Time
}

// ReplacedFile is what [FillEvent].RecordReplaced records: the file the remote held, and what the upstream states of the file it has at
// the path now.
type ReplacedFile struct {
	Held HeldFile
	// Target is the path the upstream answers the path with now, where that is another one; "" for the path itself.
	Target string
	// SHA256 is the digest the upstream states, nil for none; Size the length, below 0 for none; ETag and LastModified "" and zero for
	// none.
	SHA256       []byte
	Size         int64
	ETag         string
	LastModified time.Time
}

// RemoteAdapter is what a format contributes to the remote engine (R-ARCH-008).
type RemoteAdapter interface {
	// UpstreamRequest maps a repository path to the upstream request.
	UpstreamRequest(ctx context.Context, rc RemoteContext, p Path, variant string) (*http.Request, error)
	// AcceptResponse checks status, headers and declared type before a byte is stored or sent. It may also put a reader around
	// resp.Body to check or annotate the bytes as they pass (OCI: the digest a tag announces, the cut of a tags list); a reader that
	// changes the length of the body must drop the announced one (resp.ContentLength -1 and the Content-Length header deleted), because
	// the spool refuses a body that differs from its declared length with 400, and a reader that fails must fail with an *errs.Error
	// (an upstream error, 502), which the engine returns as it is (Q-OCI-126).
	AcceptResponse(p Path, resp *http.Response) error
	// PrepareFill validates a fetched metadata document before anything is stored
	// and outside every transaction (R-ARCH-019); an error keeps the previous entry
	// and answers 502 in the format's shape (R-NPM-024). What Data holds beyond a
	// few names is charged with workmem.Hold: the fetch ends the charge.
	PrepareFill(ctx context.Context, rc RemoteContext, p Path, variant string, body io.ReaderAt, size int64) (Prepared, error)
	// OnFill runs inside the metadata fill transaction, under the entry's row lock
	// (R-ARCH-008 "Remote fill"). The decision says whether the stored document
	// stays and only its freshness is renewed, or the entry takes this one.
	OnFill(ctx context.Context, tx Tx, f FillEvent) (FillDecision, error)
	// Rewrite renders a stored upstream document for one response.
	Rewrite(ctx context.Context, rc RemoteContext, p Path, doc []byte, links LinkBuilder) ([]byte, error)
	// ExpectsType declares the media types the format expects for a path, which the engine
	// then does not block even when integrity.blockUnexpectedContentTypes lists them
	// (R-REPO-042). A format that declares nothing embeds [RemoteBase] and expects nothing.
	ExpectsType(p Path, mediaType string) bool
	// BeforeArtifact runs before the engine looks at or fetches an artifact for a request: the
	// format decides which digests its metadata announces for it, and whether a switch of its own
	// refuses it. The host calls it on every road to a remote artifact: the format's own route and
	// a remote member of a virtual repository (R-NPM-025). It runs on the request addressed to the
	// remote repository (for a member of a virtual repository, the request derived through
	// [Request.Member]) and may revalidate the format's document through h.Remote(), unless
	// rq.CacheView is set. By default a cached artifact is never refused for what the upstream
	// deleted since (R-REPO-029, Q-REPO-494); npm's serveRemovedVersions false does (R-NPM-026,
	// Q-NPM-13). An errs.NotFound refuses the artifact. The digests
	// are those the engine verifies a download against; none known is the zero value, which is
	// what [RemoteBase] answers. ctx ends with the request, and for a fill without a client with the
	// fill of the artifact. They were optional interfaces found by type assertion; they are
	// methods of the contract so that a format cannot forget them unnoticed (Q-ARCH-254).
	BeforeArtifact(ctx context.Context, h Host, rq *Request, p Path) (Digests, error)
	// UpstreamQuery maps a pass-through [Query] to the upstream request (R-ARCH-013 step 6): a GET
	// or HEAD without a body, whose method and URL are the key of the cached answer. A format
	// whose routes are not Volatile embeds [RemoteBase], whose default refuses.
	UpstreamQuery(ctx context.Context, rc RemoteContext, q Query) (*http.Request, error)
	// ProbeContent returns the files the background download of a probed version stores (repositories-and-proxy.md R-REPO-065):
	// the files of p and, for a format whose files name further content, that content (an OCI index the manifests of the platforms
	// the repository's list selects, an image manifest its config and layers). It reads the documents and manifests it needs through
	// u, as a mirror's plan does (u.Artifact stores what it reads), and returns at most ProbeFilesListed files, each once. The decision
	// on a probe calls it too, with a u that reads the cache alone (Q-REPO-501): Artifact finds only a stored file, Get and Document
	// fail. A format whose version is one file returns p.Files. It is a method of the contract, not an optional interface, so that a
	// format with the class remote cannot leave it out unnoticed (contract version 7).
	ProbeContent(ctx context.Context, u discover.Upstream, p Probe) ([]discover.Item, error)
}

// ProbeFiles is the content of a probe whose files are all of it, as [RemoteAdapter.ProbeContent] returns it: one item per file, in
// order, each once, at most ProbeFilesListed. The formats whose version is one file (npm's tarball, NuGet's package, an Ansible
// collection's archive, a Debian package file) return it.
func ProbeFiles(p Probe) []discover.Item {
	out := make([]discover.Item, 0, min(len(p.Files), ProbeFilesListed))
	seen := map[string]bool{}
	for _, f := range p.Files {
		if f.Path == "" || seen[f.Path] || len(out) == ProbeFilesListed {
			continue
		}
		seen[f.Path] = true
		out = append(out, discover.Item{Version: p.Version, Path: f.Path})
	}
	return out
}

const (
	// MaxProbeFiles bounds the files one background download stores (R-REPO-065): as many as an OCI image or an Ollama model may name
	// (oci/manifest.MaxDescriptors, ollama.MaxDescriptors), so that a version a repository takes is downloaded whole (Q-REPO-363).
	MaxProbeFiles = 10_000
	// ProbeFilesListed is what a probe and its content list at most: one file more than a download stores, so that the run that meets
	// it ends bounded instead of reporting a cut content as whole.
	ProbeFilesListed = MaxProbeFiles + 1
)

// Probe is a request that named exactly one version or one file of a remote repository without fetching its content
// (repositories-and-proxy.md R-REPO-065): the manifest of an OCI tag, the version document of npm, a HEAD of a file. The format's
// handler hands it to [RemoteFetcher.Probed] once it answered the request. A read that is refused until its image is scanned is handed
// over the same way, marked Held.
type Probe struct {
	// Name is the normalized package name the request named.
	Name string
	// Version is the version, as the format stores it; for a HEAD of a file, the version the file belongs to ("" when the
	// format cannot tell, an OCI blob).
	Version string
	// Files are the repository paths of the content the answer names: the version's file, or the manifests and blobs an OCI
	// manifest names. At least one; the host reads whether each is stored, and a probe whose files are all stored starts nothing.
	Files []Path
	// Document is the metadata entry the request was answered from and Digest the digest of what it held then: an OCI tag's
	// document. A background download that stored the content marks the entry, so that a remote lists the tag (R-API-081).
	// The zero Path for a probe answered from an artifact (a HEAD).
	Document Path
	Digest   [32]byte
	// Download says the request downloads the file and is no probe (a Hugging Face Xet reconstruction and its links,
	// formats/huggingface.md Q-HF-123): the repository's switch downloadOnProbe does not hold its background download back, every
	// other part of the decision does.
	Download bool
	// Held says the request is no probe but a read the repository refused until the image is scanned (repositories-and-proxy.md
	// Q-REPO-8570): the switch downloadOnProbe does not hold its background download back either, and its start counts one upstream request
	// of the caller, since the refused read sent none for the content.
	Held bool
}

// FactsGate is an optional interface of a [RemoteAdapter]: [RemoteAdapter.BeforeArtifact] for a caller that already holds the
// rows the item lookup read for the artifact ([ItemRef.Facts]). The adapter decides on them when they were read for its own key
// and reads them itself otherwise; it returns the facts the serve check is to use, which are the ones it read again after a
// revalidation, so that a refusal the revalidation brought is not served from the facts read before it (R-ARCH-027, R-NPM-026). For a file
// that is not stored and whose path does not say its version ([PathInfo.VersionInRow]) it returns the version in ServeFacts.RowVersion,
// so that the rules decide the file by it before its fetch (R-COMPOSER-027).
type FactsGate interface {
	BeforeArtifactWith(ctx context.Context, h Host, rq *Request, p Path, have ServeFacts) (Digests, ServeFacts, error)
}

// DigestAddressed is an optional interface of a [RemoteAdapter]: a path whose address fixes the digest of its content, because its name
// is the digest (Debian's by-hash files, R-DEB-021; an OCI blob) or it names an immutable revision whose listing gives the digest (a
// Hugging Face commit). The digests [RemoteAdapter.BeforeArtifact] announces for such a path bind the fill whatever
// integrity.checksumPolicy says, as [Descriptor.VerifyAnnouncedDigests] makes them bind for every path of a format, and the withheld
// tail of a body verified against a SHA-256 or stronger leaves before the commit (repositories-and-proxy.md R-REPO-078 rule 2). A path
// whose announced digest can change while its address stays (a document refreshed between two flights) is not one.
type DigestAddressed interface {
	AddressedByDigest(p Path) bool
}

// SharedContent is an optional interface of a [RemoteAdapter] whose repository can hold the content of a missing artifact under another
// of its paths, where the format's own rows say that the requested path is entitled to it (OCI: a blob that two image names of one remote
// share, R-OCI-023, Q-OCI-280). Before the engine sends the request of a missing artifact to the upstream, it asks for such a path; the
// item there is linked to the requested path when its digests are the ones the request expects, and nothing is fetched or copied. data is
// the format's data port. ok is false when there is none; an error costs the request its link, never its answer.
type SharedContent interface {
	SharedSource(ctx context.Context, data any, repo RepoRef, p Path) (source Path, ok bool, err error)
}

// Discoverer is an optional interface of a [RemoteAdapter]: the format's upstream addressing follows a
// discovery document, such as the service index of NuGet (R-NUGET-014). Register reads it off the adapter
// once ([RemoteCapabilities]).
//
// The engine resolves the document before it asks [RemoteAdapter.UpstreamRequest] for any other path: as a
// metadata document of the repository, stored, revalidated and collapsed like every other, ahead of the
// fetch's slot. It parses it with ParseDiscovery and hands the result to every call of that fetch as
// [RemoteContext.Discovery]. The request for the document itself carries none. The host resolves it the
// same way for a pass-through query and hands it to [RemoteAdapter.UpstreamQuery] (Q-ARCH-282).
type Discoverer interface {
	// DiscoveryDocument names the document: its canonical path and stored variant.
	DiscoveryDocument() (p Path, variant string, ok bool)
	// ParseDiscovery turns the stored document into the data the adapter's other calls read. It runs
	// outside every transaction. An error answers the fetch with 502. The result is shared by requests
	// that run at once and must not be changed.
	ParseDiscovery(ctx context.Context, rc RemoteContext, doc []byte) (any, error)
}

// FillInspector is an optional interface of a [RemoteAdapter]: the format inspects an artifact it fetched
// before it is stored (R-NUGET-015). Register reads it off the adapter once ([RemoteCapabilities]).
//
// The hook runs after the digest check and before the item commit, outside any transaction. No byte of an
// artifact with a hook reaches a client before the hook accepted it: the request that leads the fetch is
// served from the stored entry like every request that waited, so a refusal answers all of them.
//
// A hook of the commit that needs a document the repository stores reads it here, where no transaction is open, and compares the document's
// digest in the transaction ([DocumentRead]): a commit given up because the document was replaced runs InspectFill again on the same
// artifact, so the method may run more than once for one fetch.
type FillInspector interface {
	// InspectsFill declares the hook for the artifact at p; false stores and serves it as any artifact.
	InspectsFill(p Path) bool
	// InspectFill reads the spooled artifact (limits as for [Format.Inspect]). Its result reaches OnCommit
	// as [CommitEvent.Inspection]. An error is the answer to every request of the flight, 502 unless it is
	// an *errs.Error of another class, and nothing is stored: no blob, no item, no entry, no negative entry.
	InspectFill(ctx context.Context, rc RemoteContext, p Path, sp Spooled) (*Inspection, error)
}

// FillStreamer is an optional interface of a [FillInspector] whose artifacts may be large (a Debian package file): the artifact at p
// streams to the client that leads the fetch while it arrives, as one without the hook does, and the hook runs before the last bytes
// go out. A refusal of the hook then aborts that client's response, as a digest mismatch does, and answers 502 to every request that
// waited; nothing is stored.
type FillStreamer interface {
	StreamsFill(p Path) bool
}

// StagedFillInspector is an optional interface of a [FillInspector] whose hook reads no byte of a large artifact: for the artifact at p it
// reads the size and the digests alone, so a fill above one part may be staged in the object store and the hook is handed a [Spooled]
// that cannot be opened (storage.md R-STOR-118). Every hooked artifact of a format without it is spooled whole.
type StagedFillInspector interface {
	InspectsStagedFill(p Path) bool
}

// UnlistedFillInspector is an optional interface of a [FillInspector] whose hook refuses nothing of an artifact and only learns from it what
// the upstream's metadata do not say yet (the name and version of an RPM package): for the artifact at p the hook runs only where
// no digest [RemoteAdapter.BeforeArtifact] announced holds the artifact (none was announced, or the remote's checksum policy compares none)
// and the remote stores it. An artifact held to its digest, and one a remote passes through, is fetched as one without a hook, staged above
// one part included.
type UnlistedFillInspector interface {
	InspectsUnlistedFill(p Path) bool
}

// LeadFillInspector is an optional interface of a [FillInspector] whose hook reads more than its versions' lead files (Maven's main JAR,
// read for its Java beside the POM): LeadsFill reports whether the hooked artifact at p is its version's lead file, the one file that is
// the version. A virtual repository counts a remote member's version as cached only by a cached lead file, so a caller who may not fill
// the member is shown no version whose lead file it cannot download (R-AUTHZ-008). Every hooked artifact of a format without it is a lead
// file.
type LeadFillInspector interface {
	LeadsFill(p Path) bool
}

// FillBinder is an optional interface of a [FillInspector]: BindsFill reports whether the format's own check holds the artifact at p, a
// hooked one, to a digest the upstream's metadata announce for another file of the version (a chart's provenance file, which names the
// archive's SHA-256). Under integrity.checksumPolicy require the engine fetches such an artifact without a digest of its own, and
// InspectFill refuses one that does not name the announced digest (repositories-and-proxy.md R-REPO-041). An artifact that is staged
// ([StagedFillInspector]) or unlisted ([UnlistedFillInspector]) is never bound: its hook does not read the bytes on every road.
type FillBinder interface {
	BindsFill(p Path) bool
}

// MirrorLister is an optional interface of a [RemoteAdapter]: the packages of the format's upstream can be discovered,
// so a remote repository of the format can run in mode mirror (repositories-and-proxy.md R-REPO-050 to R-REPO-055,
// ADR-152). Register reads it off the adapter once ([RemoteCapabilities]) and records the catalog fact Mirror.
//
// The interface and the types its methods speak are the leaf internal/mirror/discover, which the contract and the
// formats import and the mirror engine, below the contract, imports too: the engine takes a format's lister without
// importing this package. The contract of each method is on discover.Lister; the format's half of discovery is on the
// format page's section "Mirror discovery".
type MirrorLister = discover.Lister

// Authenticator is an optional interface of a [RemoteAdapter]: the upstream authenticates with a token handshake, the
// 401 challenge and the realm of a container registry (R-OCI-021, Q-OCI-13). Register reads it off the adapter once
// ([RemoteCapabilities]).
//
// The format reads the protocol; the engine does the I/O. The engine asks TokenRequest for the realm request and retries the
// original request once with the Authorization value ReadToken returns; it sends the request through the repository's upstream
// client, so the credential goes to the realm by the host rule of R-REPO-033 and the token to the upstream origin only. The token
// is kept in the replica's cache under key.
//
// The engine asks on a 401 and before a request: it remembers the last challenge of the repository (per configuration version) and
// calls TokenRequest with it for a request that has not been answered 401 yet, to find a token it holds or to fetch one first
// (Q-OCI-82). The binding rule: the format takes the scope (and so the key) from orig and p, and only the realm and the service
// from the challenge. A format that reads the scope from the challenge is wrong, because the remembered challenge belongs to an
// earlier request.
type Authenticator interface {
	// TokenRequest reads an upstream challenge. orig is the upstream request that was answered 401, or is about to be sent (its
	// method, URL and query: the scope of a registry token for the catalog or a tags list is read from it, not from a repository
	// path), p the repository path the request is made for. A fetch of a document or an artifact of the repository has its path;
	// the engine's Get (a mirror pass) and Query have none, so p is the zero Path and orig is all there is. challenge is the
	// answer of the upstream, or the last one the engine saw for the repository; the realm and the service come from it, the scope
	// and so key from orig and p. ok false: the format knows no handshake for this request, and the 401 stands. key names the
	// token in the replica's cache (the engine adds the repository id, its configuration version, the token service and the
	// credential in effect) and is at most 1 KiB. The engine adds the credential by the host rule of R-REPO-033, sends req through
	// the repository's upstream client, and retries the original request once.
	TokenRequest(ctx context.Context, rc RemoteContext, orig *http.Request, p Path, status int, challenge http.Header) (req *http.Request, key string, ok bool, err error)
	// ReadToken reads the realm's 2xx answer (the engine bounds it at 64 KiB and answers every other status itself): the
	// Authorization value to retry with, a valid header field value, and its lifetime (0: 60 s).
	ReadToken(ctx context.Context, rc RemoteContext, status int, body []byte) (authorization string, ttl time.Duration, err error)
}

// CredentialExchanger is an optional interface of a [RemoteAdapter]: the upstream is called with a short-lived token that a
// single-sign-on realm issues for the repository's stored credential, a refresh token (R-ANS-019, Q-ANS-51). It is the one place a
// format is handed the credential: ExchangeRequest receives it for the request to the realm, whose body needs it, and for nothing
// else. The engine sends the request through the repository's client and only to a host that may receive the credential (the upstream
// or an extraHosts entry with sendCredentials), keeps the token in the replica's cache and sends the upstream request with it in place
// of the credential, which therefore never goes to the upstream. A format returns ok false for a repository that does no exchange (its
// credential is a static token). The credential is not logged, audited or returned by any API. Register reads it off the adapter once
// ([RemoteCapabilities]).
type CredentialExchanger interface {
	// ExchangeRequest builds the realm request for credential; key names the token in the replica's cache (at most 1 KiB).
	ExchangeRequest(ctx context.Context, rc RemoteContext, credential string) (req *http.Request, key string, ok bool, err error)
	// ReadExchange reads the realm's 2xx answer (bounded by the engine at 64 KiB): the Authorization value and the time it is to be
	// used for (0: 60 s); the format shortens the realm's lifetime by the margin it wants.
	ReadExchange(ctx context.Context, rc RemoteContext, status int, body []byte) (authorization string, ttl time.Duration, err error)
}

// StoodChallengeReader is an optional interface of an [Authenticator]: the format reads a 401 that stood after the handshake. A
// registry answers 401 with error="insufficient_scope" to a valid token that is not allowed the resource (Docker Hub: a repository
// that does not exist or is private). When StoodMissing says so the engine answers the request as a 404 of the upstream, with a
// negative entry, and keeps the remembered challenge (Q-OCI-127). Register reads it off the remote adapter into RemoteCaps.Stood and refuses an adapter that has it without an Authenticator.
type StoodChallengeReader interface {
	// StoodMissing reports whether the stood 401 with these headers means the upstream does not have the resource. p is the
	// repository path the request was made for, the zero Path when it had none.
	StoodMissing(p Path, header http.Header) bool
}

// TokenSigner is an optional interface of an [Authenticator]: the format signs the token request with a key of the repository's own
// (an Ollama remote's key, formats/ollama.md R-OLL-011) and puts the signature in the request's Authorization. The engine then sends
// that Authorization in place of the repository's credential, to the upstream's origin on the first hop and to no other host; the
// format answers TokenRequest only for a realm on the upstream's own host. Register reads it off the remote adapter into RemoteCaps.Signs and refuses an adapter that
// has it without an Authenticator.
type TokenSigner interface {
	// SignsTokenRequest marks the adapter; it is never called.
	SignsTokenRequest()
}

// RefusalReader is an optional interface of a [RemoteAdapter]: the format reads an upstream's 401 or 403 as an answer of its own
// (repositories-and-proxy.md R-REPO-078 rule 3, Q-REPO-512), where its upstream tells a resource the remote's account may not read
// (Hugging Face: a gated model) or one that does not exist apart from a refused credential. Unlike [StoodChallengeReader] it needs no
// [Authenticator] and reads a 403 as well. Without it, or when it reads nothing, the 401 or 403 is 502 upstream_auth_failed
// (R-REPO-029). Neither answer counts against the upstream's circuit, and a refusal is not cached. Register reads it off the remote
// adapter into RemoteCaps.Refusal.
type RefusalReader interface {
	// ReadRefusal reads the upstream's answer status (401 or 403) with its headers, for the request made for p (the zero Path for a
	// request without one: a mirror pass's discovery request). The format reads its upstream's own words from the headers and bounds
	// what of them it puts in a message. The zero UpstreamRefusal leaves the answer to the engine.
	ReadRefusal(p Path, status int, header http.Header) UpstreamRefusal
}

// UpstreamRefusal is what [RefusalReader.ReadRefusal] makes of an upstream's 401 or 403: at most one of its fields is set.
type UpstreamRefusal struct {
	// Missing: the upstream does not have the resource. The engine answers 404 with a negative entry, as [StoodChallengeReader] does;
	// a stored document keeps being served (no gone mark is set from a 401 or 403).
	Missing bool
	// Err is the format's own refusal: its kind gives the status, its code and message what the format's WriteError renders (Hugging
	// Face: GatedRepo). Every request of the flight receives it.
	Err *errs.Error
}

// Revalidator is an optional interface of a [RemoteAdapter]: an expired stored document is revalidated by a request of the
// format's own kind instead of the engine's conditional GET (OCI: a HEAD whose digest header says whether a tag still
// points at the stored manifest, R-OCI-022). Register reads it off the adapter once ([RemoteCapabilities]).
type Revalidator interface {
	// RevalidationRequest returns the request (OCI: a HEAD) for an expired stored document; ok false: the engine's
	// conditional GET. get is the GET the engine would send for the document, built by UpstreamRequest with the URL map
	// applied and without validators: the request derives from it (the same URL and Accept), so that the answer describes the
	// representation the GET would fetch.
	RevalidationRequest(ctx context.Context, rc RemoteContext, p Path, variant string, stored RemoteDocument, get *http.Request) (req *http.Request, ok bool, err error)
	// Unchanged reads the 2xx answer: true says that the answer names the stored bytes by their digest, and nothing weaker. The engine
	// then renews the stored document without a body, also one that was asked at another address of the repository (Q-REPO-206370);
	// false makes it fetch the document with an unconditional GET. The engine reads a status that is not 2xx itself and never asks: a 401 runs the handshake, a 404 or 410 is
	// the upstream's "gone" of R-REPO-029, a 429 or a 5xx follows the stale rules and the circuit.
	Unchanged(p Path, stored RemoteDocument, resp *http.Response) bool
}

// AppendOnlyDocuments is an optional interface of a [RemoteAdapter]: its upstream only appends to the documents it names, between rewrites
// of its own (RubyGems' compact index `versions`, formats/rubygems.md R-GEMS-016). The engine refreshes such a stored document by its
// tail (repositories-and-proxy.md R-REPO-027, ADR-741): `Range: bytes=<size-1>-` with the stored validators; a 304 renews it, a 206 whose
// first byte is the stored last byte is appended and the result held to the answer's SHA-256 in Repr-Digest or Digest, and a 200 is the
// whole document. A 416, a mismatch, a missing digest or a tail that does not start with the stored last byte fetch it whole.
// AcceptResponse is asked with the 206 before its first byte; the result is stored as a new version of the document through PrepareFill
// and OnFill, which read the whole document, as after any fill. Register reads it off the adapter into RemoteCaps.AppendOnly.
type AppendOnlyDocuments interface {
	AppendsOnly(p Path, variant string) bool
}

// RedirectNamer is an optional interface of a [RemoteAdapter]: the document at p and variant is the name the upstream gives a path by a
// redirect within its origin (formats/generic.md R-GENERIC-021, Q-GENERIC-42), such as GitHub's releases/latest/download/<file>, which
// redirects to the file of one release. The engine sends its request following redirects within the upstream's origin alone; a redirect
// to another origin it follows once more, without a credential, under the rules of a redirect (Q-GENERIC-51). That answer's 2xx reaches
// AcceptResponse, else the 3xx, which the format turns into the document; the chain of its request (resp.Request) leads back through the
// last hop within the origin. Where the upstream takes no HEAD, the engine asks with a GET, closes its body unread and hands its head on
// as the HEAD's; the redirect to another origin it follows with a HEAD all the same. The document ages and is refreshed as any (R-REPO-027).
// Register reads it off the adapter into RemoteCaps.Redirects.
type RedirectNamer interface {
	NamesByRedirect(p Path, variant string) bool
}

// DocumentNamedArtifacts is an optional interface of a [RemoteAdapter]: the upstream keeps the artifact at p at an address that no rule
// derives from the package's name and version and that only a document names (repositories-and-proxy.md R-REPO-043, Q-REPO-552,
// Q-REPO-570). NamingDocument returns that document, false for a path whose address the format derives: its package's document (PyPI's
// project page names files.pythonhosted.org/packages/<hash>/<file>) or the repository's one document (a Helm chart repository's
// index.yaml names every chart's archive, at any URL). The URL map's row that document records is then the only address of p: with none,
// the engine fills the document (the variant "") first, under its own period, negative cache and flight, and reads the map again; still
// none answers 404 before UpstreamRequest is called, so no derived address is ever asked, and a row is kept where it equals that address.
// Only that document records the row of p. With a row, UpstreamRequest builds the request (its method and headers) and the engine puts
// the row's URL in its place. Only an artifact's path is named, by a document that is another path. Register reads it off the adapter
// into RemoteCaps.DocumentNamed.
type DocumentNamedArtifacts interface {
	NamingDocument(p Path) (Path, bool)
}

// NameServer is the optional interface of a [RemoteAdapter] whose upstream has no document per package: the shadowing check of
// repositories-and-proxy.md R-REPO-048 asks it instead of probing a package document (ADR-172, Q-REPO-270, Q-DEB-37). It reads the
// rows of the indexes the remote repository holds through h, in the scope of the virtual repository whose exposure the check decides.
// The answer is not known when an index of that scope is not parsed yet; the format then enqueues its parse, and the engine asks again while
// the parse runs, at most 10 seconds (R-REPO-048). A remote that may not contact its upstream (NameQuery.Offline) serves only what it
// stores: a format whose unread scope means that nothing of it is stored answers it known and not served, and queues no fill (R-REPO-048
// step 3, Q-ARCH-1470).
//
// The format says nothing of the age of what it read, which it cannot see: it names the documents (NameAnswer.Rests), and the engine has
// those past their period, or covered by an invalidation, renewed before it answers that the name is not served.
type NameServer interface {
	ServesName(ctx context.Context, h Host, q NameQuery) (NameAnswer, error)
}

// NameAnswer is what a [NameServer] answers. Served is a name a stored index lists, whatever its age. Known, of one that is not served, says
// that every index of the scope was read.
type NameAnswer struct {
	Served, Known bool
	// Rests names, of an answer that is not served, the stored documents it goes by, whose age decides whether it holds: only documents the
	// remote stores, one at least where an index was read, and none for an offline question.
	Rests []Path
	// Former names, of an answer that is not known, the lists that keep it open although an earlier parse of each is stored: a renewed
	// document names a new file for each, and its parse has not ended. None where a list of the scope was never parsed, or its time is not
	// known. The names parsed before answer until the parse ends (R-REPO-048).
	Former []FormerList
}

// FormerList is a list whose rows are of the file before the one its document names now: its path, and the time the rows count for, on the
// database clock, before the list was read and no later than when the upstream confirmed the document that named it.
type FormerList struct {
	Path     Path
	ParsedAt time.Time
}

// NameIndexer is the optional interface of a [NameServer] whose indexes stand beside the packages, one set per directory (apk's
// APKINDEX.tar.gz, formats/alpine.md R-APK-019; Conda's subdirs, formats/conda.md R-CONDA-016). NameIndexes answers every index set the
// remote has to have read before a publish at q.Path is decided; none for a query without a Path. ServesName answers unknown while one of
// them has no stored index. The shadowing check then asks the upstream for the indexes of each such set in turn, has the remote store the
// first that is there, as a client's fetch does, and reads the rows once more; a set of which the upstream has no index adds nothing to
// compare (repositories-and-proxy.md R-REPO-048, ADR-945). A stored index that is due is renewed the same way. The format queues no fill,
// and the check waits for none.
type NameIndexer interface {
	NameIndexes(ctx context.Context, h Host, q NameQuery) ([]IndexSet, error)
}

// IndexSet is the indexes of one directory in the order they are asked, and the path of the stored one that is read of it: "" for a set of
// which the remote stores none it can read.
type IndexSet struct {
	Paths  []Path
	Stored string
}

// AnswerOfSets is the answer of a [NameIndexer] for a name no stored index lists: known where the remote stores an index of every set, and
// resting on those it stores.
func AnswerOfSets(sets []IndexSet) NameAnswer {
	a := NameAnswer{Known: true}
	for _, s := range sets {
		if s.Stored == "" {
			a.Known = false
			continue
		}
		a.Rests = append(a.Rests, Path{Path: s.Stored})
	}
	return a
}

// NameRenewer is the optional interface of a [NameServer] whose names lie in lists that a stored document names (Debian's Release, RPM's
// repomd.xml): RenewNames queues the renewal of docs, documents of NameAnswer.Rests that are due, and the parse of what they name then. The
// shadowing check waits for it at a configuration change; a publish goes by the names there are, and a later one meets the result
// (R-REPO-048). The document of a format without it is renewed by the check itself, with one conditional request.
type NameRenewer interface {
	RenewNames(ctx context.Context, h Host, q NameQuery, docs []Path) error
}

// NameQuery names the remote member, with its format settings and its upstream's address (remote.url), from which a format reads the
// directories the remote names (apk, formats/alpine.md R-APK-019), the virtual repository through which it would serve the name (its
// reference and its format settings, from which the format reads the suites, components and architectures it serves) and the normalized
// name. Offline says that the remote may not contact its upstream now: its offline mode or the global switch (R-REPO-030, R-REPO-031).
// Path is the path the write stores, a publish's, a copy's or a restore's, and for a configuration change that of the first file a local
// member holds of the name; "" for a question that names no file. StoredOnly says that the rows there are answer alone: the format queues no
// fill, no parse and no renewal for the question, whatever it finds unread or due. The check asks so what the remote served in the scope a
// virtual repository had before a change, and takes only a name that is served from the answer (R-REPO-048, ADR-954).
type NameQuery struct {
	Remote         RepoRef
	RemoteSettings json.RawMessage
	Upstream       string
	Via            RepoRef
	ViaSettings    json.RawMessage
	Name           string
	Offline        bool
	Path           string
	StoredOnly     bool
}

// FolderDocument is the optional interface of a [RemoteAdapter] whose package document is the folder of the version entries below it
// (Ollama's "<name>/_tags", R-OLL-005): no upstream answers the folder and a remote stores no entry at its path, only one per tag it
// fetched below it. Where the shadowing check of repositories-and-proxy.md R-REPO-048 reads the stored state of a remote's package
// document (steps 1 and 2), an entry stored below such a document counts as the document stored: the remote serves the name from its
// cache, whatever its upstream answers (ADR-581, formats/ollama.md Q-OLL-63). DocumentEntries returns the prefix of those entries,
// with its trailing slash; ok is false for a path that is no such document.
type FolderDocument interface {
	DocumentEntries(doc Path) (prefix string, ok bool)
}

// DocumentSpeller is the optional interface of a [RemoteAdapter] whose upstream holds a package's document at the path of one spelling of
// its name, which a client finds by asking the spellings in turn: Cargo's index file of `acme-core`, whose canonical name `acme_core` names
// another path (formats/cargo.md R-CARGO-004). The shadowing check of repositories-and-proxy.md R-REPO-048 reads the stored state of every
// path DocumentSpellings names besides the canonical document, and probes each until one is served (ADR-701, Q-REPO-660). It returns
// nothing for a document whose name has one spelling.
type DocumentSpeller interface {
	DocumentSpellings(doc Path) []Path
}

// ShadowProber is an optional interface of a [RemoteAdapter] whose upstream answers the request of a package document with a status
// that does not say whether it serves the name (a NuGet v2 feed answers 200 for any ID, an empty feed for one it does not have,
// formats/nuget.md R-NUGET-045): the probe of the shadowing check (repositories-and-proxy.md R-REPO-048 step 5) asks the document
// ShadowProbe names in place of the package document, through the remote's client like any probe, and the format decides by the
// answer's status and at most maxBody bytes of its body (ADR-731). ok is false for a document whose own answer's status decides.
// ReadShadowProbe answers ShadowUndetermined for every doubt (an answer it cannot read, a body past the bound that decides nothing, a
// status that says nothing), never ShadowNotServed: an undetermined probe refuses the publish with 503, a wrong "not served" lets it
// shadow the upstream's name.
type ShadowProber interface {
	ShadowProbe(rc RemoteContext, doc Path) (probe Path, maxBody int64, ok bool)
	ReadShadowProbe(rc RemoteContext, probe Path, status int, body []byte, cut bool) ShadowVerdict
}

// ShadowVerdict is a [ShadowProber]'s reading of the probe's answer; the zero value is undetermined.
type ShadowVerdict int

const (
	ShadowUndetermined ShadowVerdict = iota
	ShadowServed
	ShadowNotServed
)

// RemoteCaps are the optional interfaces a format's remote adapter implements, as Register found them.
// A field is nil for a capability the adapter does not have.
type RemoteCaps struct {
	Discovery Discoverer
	Fill      FillInspector
	// FillStreams names the hooked artifacts that stream to the leader's client while they arrive; nil holds every one back.
	FillStreams FillStreamer
	// FillStaged names the hooked artifacts whose hook reads their size and digests alone, so a fill above one part is staged; nil
	// spools every hooked artifact whole.
	FillStaged StagedFillInspector
	// FillUnlisted names the hooked artifacts whose hook runs only where the metadata announce nothing of them; nil runs every hook always.
	FillUnlisted UnlistedFillInspector
	// FillLead names the hooked artifacts that are their versions' lead files; nil counts every hooked artifact as one.
	FillLead LeadFillInspector
	// FillBinds names the hooked artifacts that the format's own check holds to a digest announced for another file, which the policy
	// require therefore admits without one of their own; nil binds none.
	FillBinds FillBinder
	// Mirror is the adapter's discovery of upstream packages; nil for a format whose remote repositories cannot be
	// mirrors (R-REPO-050).
	Mirror MirrorLister
	// Gate decides on the rows the item lookup read for a cached artifact (R-ARCH-027, Q-ARCH-291).
	Gate FactsGate
	// Digests names the paths whose announced digests bind whatever the checksum policy says (R-DEB-021); nil for an adapter whose
	// paths name no digest.
	Digests DigestAddressed
	// Shared names a stored path whose content a missing artifact is linked to instead of fetched (Q-OCI-280); nil for an adapter whose
	// artifacts share no content.
	Shared SharedContent
	// Auth is the adapter's token handshake with the upstream; nil for a format whose upstreams authenticate by the
	// credential alone (R-OCI-021).
	Auth Authenticator
	// Stood is the adapter's reading of a 401 that stood after the handshake (Q-OCI-127); nil for an adapter that has none.
	Stood StoodChallengeReader
	// Signs reports whether the adapter's handshake signs the token request itself ([TokenSigner], R-OLL-011).
	Signs bool
	// Refusal is the adapter's reading of an upstream's 401 or 403 (R-REPO-078 rule 3); nil for an adapter that leaves them 502.
	Refusal RefusalReader
	// Exchange is the adapter's exchange of the stored credential at a realm (R-ANS-019); nil for an adapter that has none.
	Exchange CredentialExchanger
	// Revalidate is the adapter's own revalidation request; nil for the engine's conditional GET (R-OCI-022).
	Revalidate Revalidator
	// AppendOnly names the documents the upstream only appends to, which the engine refreshes by their tail (ADR-741); nil for an
	// adapter whose documents are fetched whole.
	AppendOnly AppendOnlyDocuments
	// Redirects names the documents that are the name a redirect of the upstream gives a path (Q-GENERIC-42); nil for an adapter that
	// has none.
	Redirects RedirectNamer
	// DocumentNamed names the document that alone gives an artifact's upstream address (Q-REPO-552, Q-REPO-570); nil for an adapter
	// whose artifacts have an address the format derives.
	DocumentNamed DocumentNamedArtifacts
	// Names answers the shadowing check of a format without a package document from the rows of the remote's indexes (Q-DEB-37);
	// nil for a format whose upstream has a document per package.
	Names NameServer
	// NameIndexes names the index sets a publish has to have read, which the shadowing check has the remote fetch or renew (ADR-945); nil
	// for a format whose Names queues its own fill, or needs none.
	NameIndexes NameIndexer
	// NameRenewals queues the renewal of the stored documents the names of a format's lists hang on; nil for a format whose stored
	// documents the shadowing check renews itself.
	NameRenewals NameRenewer
	// Folder names the package documents that are folders, whose stored entries below them count as the document in the shadowing
	// check (ADR-581); nil for an adapter whose documents are stored at their own paths.
	Folder FolderDocument
	// Spellings names the further paths of a package document the upstream may hold under another spelling of the name, which the
	// shadowing check reads and probes as well (ADR-701); nil for an adapter whose names have one spelling.
	Spellings DocumentSpeller
	// ShadowProbe asks and reads the shadowing probe of a package document whose status says nothing (ADR-731); nil for an adapter
	// whose package document's status decides.
	ShadowProbe ShadowProber
	// Signatures fetches a remote's signatures in the background (signatures.md R-SIG-026); nil for a format whose signatures come with
	// what a client fetches anyway.
	Signatures SignatureFetcher
	// SignatureTargets names the fetches a signature gate asks for (signatures.md R-SIG-067); nil for a format that queues its own.
	SignatureTargets SignatureTargeter
	// Catalogue is the adapter's view of its upstream for a person (remote-curation.md R-CUR-007); nil until the format's catalogue is
	// built, which its Descriptor.Catalogue declares.
	Catalogue Catalogue
	// VersionProbe names what a download of one version starts from (remote-curation.md R-CUR-011); nil for an adapter that cannot
	// name it, whose downloads of a version without a probe fail at the step plan. A [Catalogue] implements it.
	VersionProbe VersionProber
	// Index reads the index of a level of the upstream that the catalogue searches (formats/debian.md R-DEB-036, Q-CUR-270); nil for a
	// format whose catalogue holds no index of its upstream.
	Index IndexReader
	// Hint reads the answer of the upstream test's probe (R-REPO-024, ADR-329); nil for an adapter that adds nothing to the test.
	Hint ProbeHinter
	// ProbeNames names what an answer the hint passed says of the upstream, facts of the stage Format; nil for an adapter that names none.
	ProbeNames ProbeNamer
	// ProbeSettings names the probe's file from the remote's settings (Q-DEB-76160); nil for an adapter whose settings name none.
	ProbeSettings ProbePather
	// ProbeCandidates names the files the probe asks one after the other (formats/alpine.md Q-APK-108080); nil for an adapter whose probe
	// has one place.
	ProbeCandidates ProbeCandidates
	// Verify judges the probe's answer with the remote's settings (Q-ARCH-1335); nil for an adapter whose test has no stage Signature.
	Verify ProbeVerifier
	// SignatureFile names the detached signature beside the probe's file that the stage Signature hands Verify (Q-ARCH-1339); nil for
	// an adapter whose probe's file carries its signature, or that has no Verify.
	SignatureFile ProbeSignatureFile
	// KeyFile names the key file beside the probe's file that the stage Signature asks after the signature and hands Verify
	// (Q-REPO-678); nil for an adapter that offers no key, or that has no SignatureFile.
	KeyFile ProbeKeyFile
	// Stages are the format's own stages of the upstream test after Format and Signature (Q-ARCH-1462); nil for an adapter whose test
	// ends with them.
	Stages ProbeStager
	// Rows drops the rows the format parsed from metadata documents the cache cleanup removes (storage.md R-STOR-045, Q-STOR-787); nil for
	// an adapter whose fill writes none (Descriptor.DocumentRows false).
	Rows DocumentRowsDropper
	// Versions reads which versions the upstream offers from the documents the remote fetches anyway, and which ones a document the
	// upstream deleted took with it (repositories-and-proxy.md R-REPO-079); nil for a format whose upstream says neither.
	Versions VersionLister
	// StoredDeletion names what the 404 or 410 of a document the remote had stored took with it, where the 404 of a document it never
	// stored says nothing (ADR-701); nil for an adapter whose VersionLister speaks for both.
	StoredDeletion StoredDeletion
	// Revisions marks the single revisions the 404 or 410 of a document took with it (Q-REPO-727); nil for a format whose versions have no
	// revisions its upstream drops one by one.
	Revisions RevisionDeletion
	// Refresh names the documents a remote's screens show its upstream's state of a package from, which a screen's read renews past
	// their period (repositories-and-proxy.md Q-REPO-625); nil for a format whose screens show no state its upstream changes.
	Refresh ViewRefresher
}

// DocumentRowsDropper is an optional interface of a [RemoteAdapter] whose OnFill writes rows it parsed from a metadata document
// ([Descriptor.DocumentRows]): npm's package and version records, a Helm index's entries, a Debian index's rows. The task
// remote-cache-cleanup calls DropDocumentRows in the transaction that deletes the documents' cache entries, once per batch of at most 500
// entries of one repository, so the entries and the rows they produced go together or not at all (storage.md R-STOR-045, Q-STOR-787). The
// entries are gone when it runs and every other row of the repository is as it was: the format drops exactly the rows that came from the
// removed documents and that no document or file the repository still stores needs, and leaves a path that produced none alone. The next
// fill of a document writes its rows again. Register reads it off the adapter into RemoteCaps.Rows.
type DocumentRowsDropper interface {
	DropDocumentRows(ctx context.Context, tx Tx, e RemovedDocuments) error
}

// RemovedDocuments is what [DocumentRowsDropper.DropDocumentRows] learns: the metadata entries of one remote repository the cleanup removed
// in the transaction of the call, each by its canonical path and variant, with the package writer of the transaction, through which the
// format announces what changed to the merges of virtual repositories (R-REPO-020), and the format's data port.
type RemovedDocuments struct {
	Repo      RepoRef
	Documents []RemovedDocument
	Packages  PackageWriter
	Data      any
	// Evidence is true when the documents went because a setting of [catalog.Facts.UpstreamEvidence] changed (R-REPO-011, Q-REPO-720) or,
	// for a format with a [NameServer], the upstream address (Q-REPO-85600): every metadata document of the remote went, and the format
	// drops as well what it keeps of the upstream beside them that is of the old value (Hex's key lists, the roots an RPM upstream does
	// not serve). False for the cleanup, which keeps such rows.
	Evidence bool
}

// RemovedDocument is one removed metadata entry.
type RemovedDocument struct {
	Path    Path
	Variant string
}

// ProbeHinter is an optional interface of a [RemoteAdapter]: the format reads the answer the upstream test received for its probe and
// says what it means for the address, where its clients' documented root is often mistyped (R-REPO-024, ADR-329): a Galaxy's site
// instead of its API root, a website where a registry's API should answer. A hint fails the test's stage Format with its code and
// sentence (R-UI-288). ProbeHint runs for every answer, whatever its status; ok false adds nothing. It reads the answer and nothing
// else, and its sentence names the address and never repeats the body. Register derives the catalog's Hint from it.
type ProbeHinter interface {
	ProbeHint(a ProbeAnswer) (h ProbeHint, ok bool)
}

// ProbeNamer is an optional interface of a [ProbeHinter]: the format names what an answer no hint failed says of the upstream, facts of
// the stage Format (R-UI-288): where Composer's packages.json puts the packages' documents and the search (formats/composer.md
// R-COMPOSER-018). ProbeFacts runs after ProbeHint passed an answer of 2xx and reads the answer and nothing else; a value is data.
// Register derives the catalog's ProbeFacts from it.
type ProbeNamer interface {
	ProbeFacts(a ProbeAnswer) []ProbeFact
}

// ProbePather is an optional interface of a [RemoteAdapter] whose settings name what the remote fetches, so that the upstream test asks it
// (R-REPO-024, formats/debian.md Q-DEB-76160): the release of the first suite of deb.mirror.suites. SettingsProbePath answers a file
// relative to the upstream URL, "" where the settings name none; it goes before the probe path of a preset and of the format, and after a
// file the person names. Register derives the catalog's SettingsProbePath from it.
type ProbePather interface {
	SettingsProbePath(settings json.RawMessage) string
}

// ProbeCandidates is an optional interface of a [RemoteAdapter] whose upstream names no one place every remote of it has, so that the
// upstream test asks several in order until one answers (R-REPO-024, formats/alpine.md Q-APK-108080): the indexes of the directories an apk
// remote's settings name. ProbePaths answers files relative to the upstream URL, which is normalized; they stand in place of every other
// probe path, after a file the person names, and an empty list leaves the probe its own. An answer of 404 or 410 and a refusal of the
// path go on to the next file, the first other answer is the probe's, and where there is none the first file's is. A [ProbeStager] is told
// what was asked ([ProbeRun].Tried). Register derives the catalog's ProbePaths from it.
type ProbeCandidates interface {
	ProbePaths(upstreamURL string, settings json.RawMessage) []string
}

// ProbeVerifier is an optional interface of a [RemoteAdapter]: the format judges the whole answer of the upstream test's probe with
// its member of the remote's settings, where its remote verifies what it fetches with keys of its settings (formats/alpine.md
// R-APK-017, Q-ARCH-1335). The test gives it a stage Signature after the stage Format, which it runs on an answer of 2xx only; a
// verdict with a code fails the stage. ProbeBodyBytes bounds the body the test reads for it; ProbeVerify reads the answer and the
// settings and nothing else, and charges what it builds beyond a small structure with the answer's Charge (ADR-939). Register derives the catalog's Verify from it.
type ProbeVerifier interface {
	ProbeBodyBytes() int64
	ProbeVerify(a ProbeAnswer, settings json.RawMessage) ProbeVerdict
}

// ProbeSignatureFile is an optional interface of a [ProbeVerifier] whose upstream signs the probe's file in a detached signature beside
// it (formats/rpm.md R-RPM-018, Q-ARCH-1339): RPM's repomd.xml.asc beside repomd.xml. The stage Signature then also asks the probe's
// address with the suffix ProbeSignatureSuffix names, through the same client, and hands the answer, whatever its status, to
// ProbeVerify as ProbeAnswer.Signature; a failure of the stage shows that request and its answer. A test that asked the upstream's
// address itself, for want of a probe path, asked no signed file: ProbeVerify is handed neither a Body nor a Signature and judges the
// settings alone, and the test skips the stage it passes (formats/debian.md Q-DEB-1321). Register derives the catalog's
// VerifySignatureSuffix from it.
type ProbeSignatureFile interface {
	ProbeSignatureSuffix() string
}

// ProbeKeyFile is an optional interface of a [ProbeSignatureFile] whose upstream publishes the key of its signature beside the probe's
// file (repositories-and-proxy.md Q-REPO-678): RPM's repomd.xml.key beside repomd.xml. After the signature the stage Signature asks
// ProbeWantsKey with the answer, its Signature set, and the settings; on true it asks the probe's address with ProbeKeySuffix through the
// same client, bounded as the signature, and hands the answer, whatever its status, to ProbeVerify as ProbeAnswer.Key. The verifier may
// then offer the key for its setting (ProbeVerdict.Offer). Register derives the catalog's VerifyKeySuffix and VerifyWantsKey from it.
type ProbeKeyFile interface {
	ProbeKeySuffix() string
	ProbeWantsKey(a ProbeAnswer, settings json.RawMessage) bool
}

// ProbeStager is an optional interface of a [RemoteAdapter]: the format's own stages of the upstream test after the stage Format (and
// Signature), where the probe's answer alone does not show that a remote of the address works (api-and-ui.md R-UI-288, "then the
// protocol's own stages"; architecture.md Q-ARCH-1462): CRAN's index read whole and counted, then one package file fetched and held to its
// entry's sum. ProbeStages names them in order, none of them a stage of the test's own; ProbeStageBytes bounds the probe's body they are
// handed, 0 for its first 64 KiB. ProbeStage runs one of them: it reads the run and asks the upstream through the run's Fetch and Ask alone, and its verdict passes the
// stage with its facts or fails it with the format's code and sentence; the verdict's Carry goes to the next stage. Register derives the
// catalog's Stages, StageBodyBytes and Stage from it.
type ProbeStager interface {
	ProbeStages() []string
	ProbeStageBytes() int64
	ProbeStage(ctx context.Context, name string, r ProbeRun) ProbeVerdict
}

// RemoteCapabilities returns the capabilities Register recorded for a format; the zero value for an ID that
// is not registered.
func RemoteCapabilities(id ID) RemoteCaps {
	return CapabilitiesFor(id).Remote
}

// RemoteBase gives a RemoteAdapter the defaults of the methods most formats leave alone:
// no expected media types, no artifact gate and no pass-through query. Embed it.
type RemoteBase struct{}

// UpstreamQuery refuses: the format has no Volatile route that is passed through.
func (RemoteBase) UpstreamQuery(context.Context, RemoteContext, Query) (*http.Request, error) {
	return nil, errs.E(errs.Internal, errs.CodeInternal, "The format passes no query through to an upstream.")
}

// ExpectsType expects no media type.
func (RemoteBase) ExpectsType(Path, string) bool { return false }

// BeforeArtifact allows every artifact and announces no digest.
func (RemoteBase) BeforeArtifact(context.Context, Host, *Request, Path) (Digests, error) {
	return Digests{}, nil
}

// CacheStatus is what the remote engine reports for the Cache-Status header.
type CacheStatus struct {
	Hit, Stale, Stored, Negative bool
	// Collapsed: the response came from another request's fetch.
	Collapsed bool
	TTL       time.Duration
	Detail    string
	// Header is the value of the Cache-Status header (RFC 9211) the engine rendered
	// for the response; a handler sets it as it is (R-REPO-047). A Negative status is
	// the 404 of a negative entry: the document has no content.
	Header string
}

// RemoteDocument is a stored or fetched metadata document of a remote repository.
type RemoteDocument struct {
	Digest [32]byte
	Size   int64
	// MediaType is the media type the document was stored with ("" when the upstream sent none); a [Revalidator] reads
	// it with Digest to judge the upstream's answer.
	MediaType string
	// Bytes reads the document, bounded by MaxDocumentBytes and
	// proxy.max_metadata_bytes.
	Bytes func(ctx context.Context) ([]byte, error)
	// Open reads the same document as a stream, bounded only by proxy.max_metadata_bytes, which its fill held it to: a document a
	// format serves or reads on the fly without holding it, such as a remote Conda channel's classic index (formats/conda.md
	// R-CONDA-013). A lost object is the 503 content_unavailable of Bytes, before the first byte.
	Open func(ctx context.Context) (io.ReadCloser, error)
	// OpenRange reads length bytes of the same document from offset, unverified (a range cannot be, R-STOR-013): the tail a client of an
	// append-only document asks of it, served without reading the document from its start (formats/rubygems.md R-GEMS-016, Q-GEMS-44, ADR-763).
	// The range lies within Size. Nil where the engine has no ranged read, as for a document held in memory: the format then reads it
	// through Open.
	OpenRange                         func(ctx context.Context, offset, length int64) (io.ReadCloser, error)
	FetchedAt, ValidatedAt, ExpiresAt time.Time
	// GoneAt is when the upstream deleted the document (it answered 404 or 410 for it); zero when it did not. The stored copy is
	// served all the same (R-REPO-029, Q-REPO-494).
	GoneAt time.Time
	// AskedAt is when the upstream was asked for a document it does not have (Status.Negative, GoneAt), also where a negative entry
	// answers: on the clock of the replica that asked. Zero for every other document. What a format records from the answer carries this
	// time and not that of its write, so that an invalidation in between covers it (R-REPO-045).
	AskedAt time.Time
	// OfAnotherAddress says that the stored copy was asked at another remote.url than the repository has now (Q-REPO-206370): it is
	// served as an expired copy is, and as a discovery document it names no address (R-REPO-043).
	OfAnotherAddress bool
	Stale            bool
	Status           CacheStatus
	// NotStored is set where the object store did not take the newest document of this address: on that document, which is served all the
	// same, and on the stored copy that answers in its place. It is the refusal of whatever only the document's rows could answer
	// ([RemoteDocument.RowsMissing], repositories-and-proxy.md Q-REPO-15560); nil for every other document.
	NotStored error
}

// RowsMissing is the answer of a lookup that found nothing in the rows the document's fill writes: the refusal of a document the object
// store did not take, whose rows nobody wrote, and nil for a stored one, whose missing row says that there is none. A row that was found
// keeps its answer, so a format asks after its lookup.
func (d *RemoteDocument) RowsMissing() error {
	if d == nil {
		return nil
	}
	return d.NotStored
}

// Currency says how current a document is after EnsureCurrent (Q-NPM-13).
type Currency uint8

const (
	// Current: the stored document is fresh.
	Current Currency = iota + 1
	// Revalidated: the document was revalidated against the upstream.
	Revalidated
	// Unknown: the upstream could not be asked.
	Unknown
)

// EntryState is what the cache entries of a path say (R-REPO-048 step 1).
type EntryState struct {
	// Stored is true when any variant is stored, also one the upstream deleted (R-REPO-029).
	Stored bool
	// GoneAt is when the upstream deleted the stored document; zero when it did not.
	GoneAt time.Time
}

// What [RemoteFetcher.FetchOwn] says of a file it fetched and cannot hand to the format; the cause of its error, so that the format names
// the file in its own words.
var (
	// ErrOwnFetchTooLong: the file is longer than the format keeps.
	ErrOwnFetchTooLong = errors.New("formats: the fetched file is longer than the format reads")
	// ErrOwnFetchCut: the file did not arrive whole, or the engine answered no file.
	ErrOwnFetchCut = errors.New("formats: the fetched file did not arrive whole")
)

// RemoteFetcher is the format-facing view of the remote engine. The host computes
// whether a fill may happen from rq.Subject, rq.Index and rq.Endpoint (R-AUTHZ-008,
// R-EP-019), so a format cannot set it (C-4).
type RemoteFetcher interface {
	// Metadata is R-REPO-025 steps 4 to 10.
	Metadata(ctx context.Context, rq *Request, p Path, variant string) (*RemoteDocument, error)
	// MetadataSince is Metadata for a caller whose stored document no longer does, as one a changed setting refuses (apk's index after a
	// change of its keys, formats/alpine.md Q-APK-22661): a stored document counts as current only if the upstream was asked for it after
	// since, and an older one is asked for again as if its period had run out. A document the upstream sent or confirmed is newer, so that a
	// since that stays asks once. Where the upstream may not or cannot be asked, or its answer is refused, the stored document is the answer.
	MetadataSince(ctx context.Context, rq *Request, p Path, variant string, since time.Time) (*RemoteDocument, error)
	// Artifact serves an artifact with Range, HEAD and the withheld tail.
	// It is for the client's response alone: a format that reads a file itself calls FetchOwn.
	Artifact(ctx context.Context, rq *Request, p Path, expected Digests, w http.ResponseWriter) error
	// FetchOwn fetches an artifact for the format itself: a part it reads to answer another request. It is decided, checked, limited
	// and stored as Artifact's is, asks the upstream with a GET of the whole file whatever the client's request was, and is nobody's
	// download: no audit event and no count (storage.md R-STOR-015). It returns the bytes, at most keep; a longer file is an
	// [ErrOwnFetchTooLong], and one that did not arrive whole an [ErrOwnFetchCut]. It takes no
	// writer, so that nothing of it reaches the client's response.
	//
	// With keep 0 nothing of the file is read: a stored file passes its checks and the limits and its object is not opened. A nil says the
	// fetch ended, not that the file is stored; the caller reads it from the store.
	FetchOwn(ctx context.Context, rq *Request, p Path, expected Digests, keep int64) ([]byte, error)
	// Cached reads the cache tier and never contacts the upstream. An item whose object is lost is a 503
	// content_unavailable error, not a miss: the cache holds it and cannot serve it (Q-REPO-205).
	Cached(ctx context.Context, rq *Request, p Path) (Item, bool, error)
	// EnsureCurrent revalidates a stale document first (Q-NPM-13).
	EnsureCurrent(ctx context.Context, rq *Request, p Path, variant string) (*RemoteDocument, Currency, error)
	// EntryState reads the cache entries of a path without contacting the upstream.
	EntryState(ctx context.Context, rq *Request, p Path) (EntryState, error)
	// Exchange sends one request through the upstream client of the remote repository rq
	// addresses, outside the cache: its egress rules, trust store, redirect rules and
	// credential policy apply (R-REPO-033, R-REPO-038, R-REPO-039). It reads and writes no
	// cache entry, takes no fetch slot, neither reads nor moves the circuit and holds no
	// transaction; ctx bounds it. A repository that may not contact its upstream answers
	// [ErrOffline] and sends nothing. The caller closes the response body.
	Exchange(ctx context.Context, rq *Request, x Exchange) (*http.Response, error)
	// Query passes a Volatile request through to the upstream of the remote repository rq
	// addresses (R-ARCH-013 step 6): the engine sends it through the repository's client under
	// its egress rules, credential policy, fetch slots and circuit, and keeps the answer, as
	// received, in a registered per-replica cache for q.TTL. The answer is stored as neither a
	// cache entry nor an item. A repository that may not contact its upstream, and a caller who
	// may not fill it, are served from the cache only; a miss answers [ErrOffline] and sends
	// nothing. A missing resource at the upstream is errs.NotFound.
	Query(ctx context.Context, rq *Request, q Query) (*QueryResult, error)
	// Gate runs [RemoteAdapter.BeforeArtifact] for a request addressed to a remote repository
	// without fetching: the check a remote member of a virtual repository meets before its
	// cached artifact is served (the second tier never asks the upstream for the artifact, but a
	// stale document may have to be revalidated first, Q-NPM-13, R-NPM-026). It is a method of
	// the fetcher, so that a wrapper around a fetcher cannot drop the gate unnoticed.
	Gate(ctx context.Context, rq *Request, p Path) error
	// GateWith is Gate for a cached artifact whose item the caller read with the rows of [ServeFactsKeyer] (have): the
	// adapter that implements [FactsGate] decides on them without a query. The facts returned are those the serve check of
	// the artifact is to use ([ItemRef.Facts]); an adapter without the interface returns have.
	GateWith(ctx context.Context, rq *Request, p Path, have ServeFacts) (ServeFacts, error)
	// Probed tells the host of a probe the format answered (repositories-and-proxy.md R-REPO-065): one of the requests its
	// [Descriptor.Probes] declares, which succeeded. The host decides, on the request, whether the background download of the
	// version starts: the repository's switch, its patterns, the caller's populate permission, what is stored, the limits of
	// the caller (usage-and-limits.md R-LIM-037). It never fails, delays or changes the answer: the decision runs after the
	// call returns. A format calls it once per probe, after the answer was decided, on a remote repository and on a virtual one
	// alike: for a request addressed to a virtual repository the host finds the member that serves the probe's content and
	// decides on that member, with step 9a of the probe's caller (Q-REPO-367). A handler that answered from one member's own handler (a
	// request derived through [Request.Member]) calls it with that request, which is the same.
	Probed(ctx context.Context, rq *Request, p Probe)
	// IntegrityMismatch records that the stored artifact at p is not what the format knows of it (a Go version's stored file that its
	// checksum database contradicts, Q-GO-45): the security event proxy.integrity_mismatch with the path and the stored bytes' SHA-256
	// (sha256), and the mismatch of the integrity metric, as a fill the format refuses for that reason records them (R-REPO-041). The
	// format refuses the request itself; the call never fails and changes no answer.
	IntegrityMismatch(ctx context.Context, rq *Request, p Path, sha256 []byte)
	// DownloadRefused records a client's download of p that the format refuses itself after the upstream answered (a path the upstream redirects
	// through more of its paths than Quader follows, formats/generic.md R-GENERIC-021): a failed download with err as its failure, which
	// the engine records as it records a fetch that failed, with the same exceptions and at most one per file, replica and minute
	// (remote-curation.md R-CUR-011, api-and-ui.md R-UI-299). The format answers its client with err; the call never fails and changes no
	// answer.
	DownloadRefused(ctx context.Context, rq *Request, p Path, err error)
	// MayAsk reports whether the request may make the remote contact its upstream for p: it is no cache view and no only-if-cached
	// request, and its caller may fill the cache (R-AUTHZ-008, R-EP-019). It asks nothing of the upstream and audits nothing, so that a
	// format that would only refresh what it can serve as it is leaves the question to a caller who may ask it.
	MayAsk(ctx context.Context, rq *Request, p Path) bool
}

// Query is one Volatile request a format passes through to an upstream: a package search.
type Query struct {
	// Path is the repository path of the request: "v3/search".
	Path Path
	// Params are the parameters to forward, already limited, clamped and normalised by the
	// format. The cached answer is found under the upstream request the adapter builds from
	// them, so equal parameters share one answer.
	Params url.Values
	// TTL is how long the answer is kept; 0 keeps nothing. The engine cuts it to one hour.
	TTL time.Duration
	// Package is the package the query is about, where the format's Classify of Path names none (OCI: the image name of a tags
	// window or of the referrers), so that a fill permission scoped by package decides it (R-OCI-022), and so that a query about a
	// package the remote's rules do not deliver or a global claim covers is not sent: it answers [ErrOffline] (R-CUR-002).
	Package string
}

// QueryResult is the upstream's answer to a [Query].
type QueryResult struct {
	// ContentType is the Content-Type of the answer.
	ContentType string
	// Body is the answer as received, shared with the cache: a format must not change it, and
	// filters and rewrites a copy on every use.
	Body []byte
	// FetchedAt is when the upstream answered.
	FetchedAt time.Time
	// Cached says the answer came from the replica's cache; Collapsed that it is the result of
	// another request's contact of the upstream.
	Cached, Collapsed bool
}

// Exchange is one request a format sends to an upstream service on a client's behalf:
// npm's bulk advisory request (R-NPM-038).
type Exchange struct {
	Method string
	// Base is the URL Path is joined to; nil is the repository's upstream URL. Its host
	// may be another than the upstream's: the credential policy decides what it is sent.
	Base *url.URL
	// Path is relative to Base: "-/npm/v1/security/advisories/bulk".
	Path   string
	Header http.Header
	Body   []byte
}

// ErrOffline is the answer of [RemoteFetcher.Exchange] and of [RemoteFetcher.Query] for a remote
// repository in offline mode, and for every one while proxy.global_offline is on (R-REPO-030,
// R-REPO-031); Query answers it as well for a caller who may not fill the repository, for the
// cache view and for a package the remote keeps from its upstream (R-CUR-002).
var ErrOffline = errors.New("formats: the remote repository may not contact its upstream")
