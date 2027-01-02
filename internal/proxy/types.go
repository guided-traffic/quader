package proxy

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"time"

	"github.com/guided-traffic/quader/internal/audit"
	"github.com/guided-traffic/quader/internal/cluster/kv"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/items"
	"github.com/guided-traffic/quader/internal/limits"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/proxy/upstream"
	"github.com/guided-traffic/quader/internal/repository"
	"github.com/guided-traffic/quader/internal/servefacts"
	"github.com/guided-traffic/quader/internal/upstreamurl"
)

// Kind says what a request fetches: an immutable artifact or a metadata document
// that expires (R-REPO-003).
type Kind uint8

// The kinds of a request.
const (
	Artifact Kind = iota + 1
	Metadata
)

// Mode is how a request treats the upstream.
type Mode uint8

const (
	// Normal follows the steps of R-REPO-025.
	Normal Mode = iota
	// CacheView serves stored entries only, ignores expiry and negative entries and
	// never contacts the upstream (R-REPO-032, `<key>~cache`).
	CacheView
	// OnlyIfCached is a request with Cache-Control: only-if-cached on the remote
	// address: answered from storage or with 504 (R-REPO-032).
	OnlyIfCached
)

// Priority says whose fetch a request is (repositories-and-proxy.md R-REPO-055).
type Priority uint8

const (
	// PriorityClient is a client's request, the zero value: the fetch slots of R-REPO-040, the circuit of R-REPO-029.
	PriorityClient Priority = iota
	// PriorityBackground is a request of a mirror's pass (R-REPO-053): it takes a background slot of the replica, at
	// most [BackgroundShare] of the repository at a time, never waits in the clients' queue, and a client fetch
	// pre-empts it (R-REPO-055). Its outcomes neither move nor reset the circuit (R-REPO-054, Q-REPO-139).
	PriorityBackground
)

// BackgroundShare is the background share B of R-REPO-055 for a repository: min(concurrency, max(1, budget / 4)), with
// budget limits.maxConcurrentFetches and concurrency remote.mirror.concurrency (Q-REPO-140).
func BackgroundShare(budget, concurrency int) int {
	return max(1, min(concurrency, max(1, budget/4)))
}

// Remote is a remote repository as the engine works with it: the snapshot entry and
// its parsed settings.
type Remote struct {
	Repo     repository.Repository
	Settings repository.RemoteSettings
	id       int64
}

// NewRemote reads the settings of a remote repository. A repository that is not
// remote, or whose id is not a number, is an error: the dispatcher routes only
// remote repositories here.
func NewRemote(repo repository.Repository) (Remote, error) {
	id, err := strconv.ParseInt(repo.ID, 10, 64)
	if err != nil {
		return Remote{}, fmt.Errorf("proxy: repository id %q: %w", repo.ID, err)
	}
	s, ok := repo.Remote()
	if !ok {
		return Remote{}, fmt.Errorf("proxy: repository %q is not a remote repository", repo.Name)
	}
	return Remote{Repo: repo, Settings: s, id: id}, nil
}

// ID is the numeric repository id: the id of the cache entries, the invalidations
// and the negative keys.
func (r Remote) ID() int64 { return r.id }

// flightKey names the flight of one path at the upstream address of these
// settings: its lock, its outcome and the "not found" remembered of it
// (R-REPO-026, R-REPO-028). A request with another address has another key.
func (r Remote) flightKey(path, variant string) kv.FlightKey {
	return kv.NewFlightKey(r.id, r.Settings.URL, path, variant)
}

// Digests are the digests the upstream announced for an artifact (R-REPO-041). An
// absent digest is nil. MD5 is the one an upstream announces that knows no other (a CRAN
// index's MD5sum, formats/cran.md R-CRAN-017): it finds a damaged transfer, never satisfies
// checksumPolicy require (Strong) and is compared as every other.
type Digests struct{ SHA256, SHA512, SHA1, MD5 []byte }

// Empty reports whether no digest is announced.
func (d Digests) Empty() bool {
	return len(d.SHA256) == 0 && len(d.SHA512) == 0 && len(d.SHA1) == 0 && len(d.MD5) == 0
}

// Strong reports whether a digest of SHA-256 or stronger is announced
// (checksumPolicy: require).
func (d Digests) Strong() bool { return len(d.SHA256) > 0 || len(d.SHA512) > 0 }

// CallerFacts are what the engine records of the principal behind a request: the
// upstream log, the populate audit event and the item's creator.
type CallerFacts struct {
	// Principal is the principal id, "" for the system; it is the on_behalf_of of the
	// upstream log record.
	Principal string
	Actor     audit.Actor
	Source    audit.Source
	// Endpoint is the name of the endpoint the request arrived on.
	Endpoint string
	// SpoolKey is whose share of the replica's spool the files the request fetches and reads while they arrive count on, with that
	// caller's uploads (storage.md R-STOR-004, H-14), and whose part of the fetch slots they hold (R-REPO-040); "" for the product's own
	// work, which counts on nobody's.
	SpoolKey string
}

// Populate is the populate check of R-AUTHZ-008 as the engine asks it. The format
// host implements it over the decision point, the request's index, subject and
// endpoint, so the engine knows neither (Q-ARCH-200). A nil Populate refuses.
type Populate interface {
	// May answers the check as a question: nothing is audited. The engine asks it
	// where a refusal is answered from the cache (an expired document served stale).
	May(ctx context.Context) bool
	// Deny is the refusal of a request that has nothing to serve: it audits the
	// refusal and returns the answer (403 populate_not_permitted, or the read
	// refusal itself).
	Deny(ctx context.Context) error
	// Record writes the allowed populate event in the cache-fill transaction.
	Record(ctx context.Context, tx meta.Tx) error
	// Endpoint names the endpoint and says whether it fills caches; the engine counts a
	// refusal on an endpoint that does not (R-EP-019).
	Endpoint() (name string, fills bool)
}

// ServeFunc serves a stored item to the client with the storage streaming rules:
// Range, conditional requests, the strong ETag (internal/api/edge). The host
// supplies it, because the engine does not import the edge.
type ServeFunc func(ctx context.Context, w http.ResponseWriter, it items.Item) error

// Delivered is a body a client received whole from the transfer (Request.Streamed).
type Delivered struct {
	// Item is the item the body was stored as. For a body the engine did not store it names the remote's repository, the path, and
	// the body's size and SHA-256, and no ID: there is no item to count.
	Item items.Item
	// Stored says that the body was stored as Item: a download of the item, counted as a stored answer is (Q-REPO-331).
	Stored bool
}

// Request is one request of a client for a path of a remote repository. The
// dispatcher has already resolved the repository, matched the route and decided
// R-REPO-025 steps 1 to 3 for the coordinate (the patterns, the claims and `read`):
// the engine does not decide them again.
type Request struct {
	Remote Remote
	// Path is the canonical path; Variant is the stored variant of the document, ""
	// for none (npm passes "full" for both of its request variants, R-NPM-024).
	Path    string
	Variant string
	Kind    Kind
	// Package is the normalized package name the path belongs to, "" for none. It
	// drives the gone-package rule and the ownership of URL-map rows.
	Package string
	// Version is the normalized version the path belongs to, "" for none (a package document, a path the format does
	// not map to a version). The vulnerability scanning evaluates an artifact request with it before the fetch
	// (R-VULN-015 "Remote miss").
	Version string
	Mode    Mode
	// Addressed is the key of the repository the client addressed (formats.Request.Addressed): the one the text of a
	// refusal may name (R-VULN-016); "" names the remote itself.
	Addressed string
	// Populate is the populate check; see [Populate].
	Populate Populate
	// Expected are the digests the upstream announced for an artifact.
	Expected Digests
	// AlwaysVerify makes Expected binding whatever integrity.checksumPolicy says (a
	// format whose protocol addresses by digest, npm: R-REPO-041).
	AlwaysVerify bool
	// DigestFixed says that the request's address fixes Expected (formats.DigestAddressed: a digest in the path, a by-hash path, a
	// commit's listing): two flights of the address verify one digest, so the withheld tail of a body verified against a SHA-256 or
	// stronger leaves before the commit (R-REPO-078 rule 2).
	DigestFixed bool
	// FormatChecked says that the format's own fill check binds the artifact, to digests the format records (catalog
	// Facts.ChecksumFormatChecked, Go's h1: hashes from its checksum database) or to one the metadata announce for another file
	// (formats.FillBinder, a chart's provenance file): require is the format's to enforce, so the artifact is not refused for want of an
	// announced SHA-256.
	FormatChecked bool
	// MaxBytes is the format's bound of a metadata document (its MaxDocumentBytes), which
	// the smallest of it, the repository's and the system's limit applies with; 0 is none. An
	// artifact is bounded by the repository's or the system's limit alone (R-REPO-040).
	MaxBytes int64
	Adapter  Adapter
	Caller   CallerFacts
	// Facts names the rows the format's serve-time check decides on for the artifact; the lookup of the stored artifact reads
	// them with the item, in the same statement (R-ARCH-027), and the item carries them to Serve.
	Facts servefacts.Key
	// Hit is the stored artifact of a lookup the caller made already ([Engine.Cached]) and has not changed since: the
	// request then reads neither the cache entry nor the item again. The caller may replace Hit.Facts by facts it read again.
	Hit *items.Item
	// Serve serves a stored artifact; required for [Engine.Artifact].
	Serve ServeFunc
	// Priority is PriorityClient for a client's request (the zero value) and PriorityBackground for a mirror's pass
	// (R-REPO-055). The populate check of a background request is the mirror's, which the pass supplies.
	Priority Priority
	// Ceiling is the background share B of the repository ([BackgroundShare]) that the pass's request keeps within; it
	// counts for PriorityBackground only, and 0 takes the share the repository's settings give.
	Ceiling int
	// JobID is the id of the job that runs the pass a background request belongs to: the upstream log record names it
	// (R-REPO-057).
	JobID string
	// IgnoresYield is set for a background request a client's download waits for (the fetch of a remote's signatures, Q-SIG-501):
	// the signal mirror_yield neither holds it back nor pre-empts it (R-REPO-055). It counts for PriorityBackground only.
	IgnoresYield bool
	// Charge is what a background request is charged to: the charge a download a person started carries (limits.Engine.Resume,
	// R-LIM-037), whose exchanges and uncached bytes count for the person's budget key. Nil, and every client request, which carries
	// its charge in its context: a background request's exchanges are the system's (Q-LIM-19), a probe's background download's too.
	Charge *limits.Charge
	// Cause is what caused the request's download from the upstream, if it makes one (operations-and-observability.md R-OPS-049): a
	// mirror's pass, a queue row's run or the image database task. Nil is a client's: origin client, Caller.Principal.
	Cause *DownloadCause
	// Unit is how the format's files group into the unit a person asked for (R-OPS-049): the format's declaration
	// (formats.Descriptor.DownloadUnit), which the host sets.
	Unit DownloadUnit
	// slot is the background slot the request holds before it enters the flights (holdBackground): a background request
	// never holds a flight while it may not run.
	slot *bgSlot
	// Headers sets, on the answer the engine streams to the leader's own client while the
	// artifact is staged or passed through, the headers of a stored answer that do not depend on the body
	// (Accept-Ranges, Cache-Control), so that the first answer and the later ones differ only
	// in the validators the whole body decides (Last-Modified, Repr-Digest, and the ETag unless an
	// announced SHA-256 binds the fill, which the engine sets itself: streamedETag). The host
	// supplies it, as it supplies Serve; nil sets none.
	Headers func(h http.Header)
	// Streamed runs once the client received the whole body the engine gave it from the transfer or the arriving file: a download, like a
	// stored answer through Serve (R-STOR-015, Q-REPO-331), also of a body the engine did not store (a pass-through, a commit the object
	// store refused), which the audit trail records and no item counts (Q-REPO-605). It is not run for an answer that Serve wrote, which
	// counts itself. nil records nothing.
	Streamed func(ctx context.Context, d Delivered)
	// Uncounted is told, before the status line, that the answer the engine starts is a body it does not store: a pass-through
	// (R-REPO-044) or a held fill the object store could not take (R-STOR-036). Such an answer counts no download, and the host takes
	// the counted note of a Bastion's marking back with it (bastion.md R-BAS-059, Q-BAS-576). nil tells nothing.
	Uncounted func(ctx context.Context)
	// HoldFill holds the fill of an artifact: no client gets a byte while the body arrives, and each is served from the
	// stored item. The host sets it where the malware gate is strict for the addressed or the
	// storing repository, so that no byte of content without a verdict reaches a client (malware-scanning.md R-MAL-015, Q-MAL-30).
	// The engine sets it itself for a miss whose vulnerability verdict the stored file may change (R-VULN-015, formats/alpine.md Q-APK-11880).
	HoldFill bool
	// Arriving answers the request from the file while a client's fetch on this replica receives it (R-REPO-026); nil waits for the stored
	// file. The host sets it for a GET whose headers can be answered before the file is stored.
	Arriving *ArrivingAnswer
	// BodyGate decides, on the row of its digest, a verified body the engine gives its client itself rather than through Serve: the
	// first answer of a miss before its withheld tail leaves (Q-REPO-726), and a body it passes on unstored, because the object store
	// cannot take it (R-STOR-036) or the remote passes artifacts through (R-REPO-044). nil passes it; an error is the answer instead of
	// the body, and cuts one that streamed (the malware gate's, R-MAL-013). nil decides nothing.
	BodyGate func(ctx context.Context, digest [32]byte) error
	// Undelivered is the refusal of the remote's delivery rules for the request's descriptor (remote-curation.md R-CUR-003 point 1,
	// R-REPO-025 step 5a): nil when the rules deliver it or do not apply (a repository without rules, a background request, a system
	// read). The host decides it from the replica's snapshot. A document is answered with it whether or not it is stored; an artifact
	// that is not stored is answered with it before the offline, circuit, negative-cache and populate steps, so no upstream is asked.
	// A stored artifact is decided at the serve point instead (the fourth check of the one serve decision, R-SIG-069).
	Undelivered error
}

// Document is a metadata document as the engine hands it to the format.
type Document struct {
	Digest [32]byte
	Size   int64
	// MediaType is the media type of the upstream's answer that the document was stored from, without parameters; "" when the
	// upstream sent none.
	MediaType string
	// Bytes reads the document, from the replica's cache by digest or the object
	// store.
	Bytes func(ctx context.Context) ([]byte, error)
	// Open reads the same document as a stream, never whole in memory: a document too large to hold (formats/conda.md
	// R-CONDA-013). Its errors are those of Bytes.
	Open func(ctx context.Context) (io.ReadCloser, error)
	// OpenRange reads length bytes of the document from offset, unverified (a range cannot be, R-STOR-013): the tail a client of an
	// append-only document asks (formats/rubygems.md R-GEMS-016, Q-GEMS-44, ADR-763). Its errors are those of Bytes.
	OpenRange                         func(ctx context.Context, offset, length int64) (io.ReadCloser, error)
	FetchedAt, ValidatedAt, ExpiresAt time.Time
	// GoneAt is when the document was marked gone; zero when it is not.
	GoneAt time.Time
	// AskedAt is when the upstream was asked for a document it does not have (a negative document, and the stored copy its 404 or 410 was
	// met with), on the clock of the replica that asked, which may be another one; zero for every other document.
	AskedAt time.Time
	// ETag and LastModified are the upstream's of the stored copy, for a conditional request; "" and zero for none.
	ETag         string
	LastModified time.Time
	// Outdated says that the document was answered from storage alone although a read that may ask the upstream would renew it: it is past
	// its period, or an invalidation covers it (R-REPO-045).
	Outdated bool
	// Stale says the document is served beyond its period.
	Stale  bool
	Status CacheStatus
	// OfAnotherAddress says that the document was asked at another address than the repository has (Q-REPO-206370).
	OfAnotherAddress bool
	// NotStored is set where the object store did not take the newest document of this address (Q-REPO-15560): on that document, which is
	// served all the same, and on the stored copy that answers in its place. It is the refusal of what only the rows of that document could
	// answer ([unnamedUnstored]); nil for every other document.
	NotStored error
}

// unasked says that the document answers because the address the repository has now could not be asked: it is of another one, and names
// nothing of this one's files. One this address answered 404 or 410 for was asked for.
func (d *Document) unasked() bool {
	return d.OfAnotherAddress && d.AskedAt.IsZero() && d.GoneAt.IsZero()
}

// errUnasked is the cause of a refusal that holds because the address the repository has now was not asked. A repository that may not
// contact its upstream answers as such in its place ([Engine.Query]).
var errUnasked = errors.New("proxy: the address the repository has now was not asked")

// DiscoveryRefused is why the document names no address of the upstream of the repository repo, nil where a format may read its discovery
// document from it: the upstream has none, or the one that answers was asked at another address (Q-REPO-206370). Every reader that builds
// an upstream request from a discovery document asks it first (R-REPO-043).
func DiscoveryRefused(repo string, d *Document) error {
	switch {
	case d != nil && d.unasked():
		return errs.E(errs.UpstreamFailed, errs.CodeUpstreamError, "The discovery document, which names where the upstream of "+repo+
			" serves its resources, could not be read from the address the repository has now; a later attempt may succeed.", errs.WithCause(errUnasked))
	case d == nil || d.Status.Negative || d.Bytes == nil || d.OfAnotherAddress:
		return errs.E(errs.UpstreamFailed, errs.CodeUpstreamError, "The upstream of "+repo+" has no discovery document, so the addresses of its resources are unknown.")
	}
	return nil
}

// GoneUpstream says that the document is served because the upstream no longer has it (R-REPO-029): nothing newer is to be had.
func (d *Document) GoneUpstream() bool {
	return !d.GoneAt.IsZero() || d.Status.Detail == detailUpstreamGone
}

// Currency says how current a document is after [Engine.EnsureCurrent] (Q-NPM-13).
type Currency uint8

// The currencies.
const (
	// Current: the stored document is fresh.
	Current Currency = iota + 1
	// Revalidated: the document was revalidated against the upstream.
	Revalidated
	// Unknown: the upstream could not be asked.
	Unknown
)

// EntryState is what the cache entries of a path say (R-REPO-048 steps 1 and 2).
type EntryState struct {
	// Stored is true when any variant is stored.
	Stored bool
	// GoneAt is when the entries were marked gone; zero unless every stored entry
	// is.
	GoneAt time.Time
}

// ProbeOutcome is the result of a shadowing-check probe (R-REPO-048).
type ProbeOutcome uint8

// The probe outcomes.
const (
	// Served: the upstream answered 2xx.
	Served ProbeOutcome = iota + 1
	// NotServed: 404 or 410, or the repository is offline with nothing stored.
	NotServed
	// Undetermined: a failure, 401, 403, 429 or an open circuit.
	Undetermined
)

// ProbeWhy is why a probe is undetermined; zero where a failure of Quader's own is the reason, or nothing says it.
type ProbeWhy uint8

// The reasons (Q-REPO-153600).
const (
	// WhyLate: the upstream gave no answer in time or asked for patience: a timeout, 429, a Retry-After, an open circuit, no fetch slot or
	// turn within the queue timeout. A later try may be answered.
	WhyLate ProbeWhy = iota + 1
	// WhyFailed: the upstream refused the request, its answer decides nothing, or the request cannot be sent as the repository is configured.
	WhyFailed
)

// ProbeResult is the outcome and, for Undetermined, how long a caller should wait before it asks again, why the probe decided nothing, and
// whether the upstream refused the path (Refused, [errs.ForbidsPath]).
type ProbeResult struct {
	Outcome    ProbeOutcome
	RetryAfter time.Duration
	Why        ProbeWhy
	Refused    bool
}

// UpstreamBase is what an adapter builds an upstream URL from: the normalized url
// of the repository's settings.
type UpstreamBase struct{ URL *url.URL }

// SourceAccess is what an adapter's request of a source on another host needs beside itself (formats/terraform.md R-TF-017): the
// adapter puts it on the request's context ([WithSourceAccess]); the engine checks the address against it and sends the request with
// the source's credential, and the answer's request carries it back ([SourceAccessOf]).
type SourceAccess = upstream.SourceAccess

// AWSKey is an AWS access key of a [SourceAccess].
type AWSKey = upstream.AWSKey

// WithSourceAccess returns ctx carrying a.
func WithSourceAccess(ctx context.Context, a SourceAccess) context.Context {
	return upstream.WithSourceAccess(ctx, a)
}

// SourceAccessOf is the access of WithSourceAccess; false when ctx carries none.
func SourceAccessOf(ctx context.Context) (SourceAccess, bool) { return upstream.SourceAccessOf(ctx) }

// Path returns the upstream URL for a canonical path (R-REPO-025): the base path plus every segment percent-encoded again
// (upstreamurl.Path, the one builder the formats use too). A canonical path is never concatenated into a URL as it is.
func (b UpstreamBase) Path(canonical string) (*url.URL, error) {
	return upstreamurl.Path(b.URL, canonical)
}

// Segments returns the upstream URL below the base for decoded segments, each encoded as one path segment (upstreamurl.Join).
func (b UpstreamBase) Segments(segs ...string) (*url.URL, error) {
	return upstreamurl.Join(b.URL, segs...)
}

// Prepared is what [Adapter.PrepareFill] derived from a fetched document outside any
// transaction (C-6).
type Prepared struct {
	// Mappings are the URL-map rows of R-REPO-043, for the document's own package.
	Mappings []URLMapping
	// Aliases are further repository paths the fetched document is entered under, as artifacts of the repository: in the fill
	// transaction each becomes an item for the same blob and an artifact cache entry of the path, so that a document fetched under
	// one name (a tag) is served under the other (its digest) without a request to the upstream (R-OCI-022). The format names
	// only paths it derived from the document's own bytes. A path that is stored already is left as it is.
	Aliases []string
	// Data is format data handed to OnFill.
	Data any
}

// URLMapping maps a repository path to the upstream URL it came from. Without one, the path is requested as the format builds its request,
// and the address an earlier document gave it is dropped.
type URLMapping struct {
	Path     string
	Upstream string
}

// FillDecision is the answer of OnFill to the engine.
type FillDecision uint8

const (
	// FillByFetchTime stores the document unless the entry that is stored was fetched
	// later (R-REPO-026).
	FillByFetchTime FillDecision = iota
	// FillKeepStored keeps the stored document and renews only its freshness.
	FillKeepStored
	// FillReplaceStored stores the document whatever fetch time the stored entry has: the
	// format recorded it as newer by an order of its own.
	FillReplaceStored
)

// FillEvent is what OnFill learns of a metadata fill. It runs in the fill
// transaction, under the entry's row lock when the entry exists.
type FillEvent struct {
	Path     string
	Variant  string
	Digest   [32]byte
	Replaces bool
	Prepared Prepared
	// Upstream is the url of the repository's settings the request was built from ([UpstreamBase]), as they hold it.
	Upstream string
	// StoredAt is when the stored copy was fetched; zero when there is none.
	StoredAt time.Time
	// FetchedAt is when this document was fetched, the fetched_at the upsert writes: the
	// upsert keeps a stored entry with a later one (R-REPO-026), and a format that records
	// facts of the document applies the same comparison.
	FetchedAt    time.Time
	StoredDigest [32]byte
	ETag         string
	LastModified time.Time
}

// SettingsChecked is an optional interface of an [Adapter] whose fills check a document with settings of the repository that an update
// may change (catalog.Facts.UpstreamEvidence, repositories-and-proxy.md R-REPO-011, Q-REPO-720). Where ChecksWithSettings is true, the
// fill's transaction shares the lock of the repository's settings (cluster.LockSettings) before it locks the cache entry: the update of such
// a setting takes it exclusively and then drops the remote's entries, so a fill and the update wait for each other in one order and never each for the other,
// and a fill that read the settings before the update committed has either stored before the drop or reads the new ones in OnFill.
type SettingsChecked interface {
	ChecksWithSettings() bool
}

// AddressBound is an optional interface of an [Adapter] whose stored documents are what the upstream at the repository's address serves:
// the shadowing check reads names from them (repositories-and-proxy.md R-REPO-048, Q-REPO-85600), and an update of the address drops them.
// Where BoundToAddress is true, a fill and a renewal share the lock of the settings and take the repository's row as the fills of
// [SettingsChecked] do, and one that was fetched from an address the repository has left since stores nothing and answers 503 for a new try.
// So does one, and a 404 of such an address, that was fetched before a change that invalidated what the repository stores, such as another
// credential (Q-REPO-192540); there a stored copy may answer as stale.
type AddressBound interface {
	BoundToAddress() bool
}

// Adapter is what the engine needs from a format. internal/formathost adapts a
// formats.RemoteAdapter to it for one request (Q-ARCH-200).
type Adapter interface {
	// UpstreamRequest maps a repository path to the upstream request. The URL it
	// builds comes from [UpstreamBase]; the engine refuses a URL on a host that is
	// neither the upstream's nor an extraHosts entry. The request carries no
	// Authorization header: the client adds the credential where it may go.
	UpstreamRequest(ctx context.Context, b UpstreamBase, path, variant string) (*http.Request, error)
	// AcceptResponse checks status, headers and declared type before a byte is
	// stored or sent.
	AcceptResponse(path string, resp *http.Response) error
	// PrepareFill validates a fetched metadata document before anything is stored
	// and outside every transaction (R-ARCH-019); an error keeps the previous entry.
	PrepareFill(ctx context.Context, path, variant string, body io.ReaderAt, size int64) (Prepared, error)
	// OnFill runs inside the metadata fill transaction. The decision says whether the
	// stored document stays and only its freshness is renewed, or the entry takes this one.
	OnFill(ctx context.Context, tx meta.Tx, f FillEvent) (FillDecision, error)
	// PackageDocumentPath is the canonical path of the document that stands for a
	// package upstream.
	PackageDocumentPath(name string) (path string, ok bool)
	// OwnPath reports whether a path belongs to the package: the URL map records
	// only such paths (R-REPO-043).
	OwnPath(pkg, path string) bool
	// DiscoveryDocument names the metadata document the format's upstream addressing
	// follows (the service index of NuGet); ok is false for a format that derives every
	// upstream URL from the repository's URL and the path alone. The engine resolves the
	// document like any other metadata document before it builds the upstream request of
	// every other path (R-REPO-025, WP3.0b).
	DiscoveryDocument() (path, variant string, ok bool)
	// Discover parses the stored discovery document and returns the adapter that builds
	// the upstream requests, and takes part in every later step of the fetch, with the
	// parsed data. An error answers the fetch with 502.
	Discover(ctx context.Context, doc []byte) (Adapter, error)
	// InspectsFill says that the format has a hook for the artifact at path: the engine
	// then holds back every byte of it until [Adapter.InspectFill] has run, unless the
	// adapter streams the path ([StreamedFill]).
	InspectsFill(path string) bool
	// InspectFill is the hook: it receives the spooled artifact after the digest check and
	// before the item commit, outside any transaction. The payload it returns reaches the
	// storage hook of the commit; its error is the fetch's answer (502 unless it is an
	// *errs.Error of another class) and nothing is stored.
	InspectFill(ctx context.Context, path string, sp *items.Spooled) (payload any, err error)
}

// RedirectNamer is an optional interface of an [Adapter]: the metadata document at path and variant is the name the upstream gives the
// path by a redirect within its origin (formats/generic.md R-GENERIC-021, Q-GENERIC-42). Its request follows redirects within the
// upstream's origin alone; the redirect to another origin is followed once more without a credential ([fetcher.pastOrigin], Q-GENERIC-51),
// and its 2xx, else the 3xx, reaches [Adapter.AcceptResponse] as a success of the document's fetch: the adapter turns it into the
// document. An upstream that takes no HEAD is asked with a GET, whose head reaches the adapter as the HEAD's would ([fetcher.ask]).
type RedirectNamer interface {
	NamesByRedirect(path, variant string) bool
}

// DocumentNamedArtifacts is an optional interface of an [Adapter]: the artifact at path has no upstream address but the URL map's row
// that one document records (repositories-and-proxy.md R-REPO-043, Q-REPO-552, Q-REPO-570). NamingDocument returns that document's path
// and the package it belongs to ("" for the repository's one document, such as a Helm chart repository's index.yaml), ok false for a path
// whose address the format derives. With no row the engine fills that document first ([Engine.documentFirst]) and never asks the address
// [Adapter.UpstreamRequest] derives for the path; only that document records the row, also where it equals the derived address
// ([fetcher.recordMappings]).
type DocumentNamedArtifacts interface {
	NamingDocument(path string) (doc, pkg string, ok bool)
}

// ExpectedTypes is an optional interface of an [Adapter]: it declares a media type
// expected for a path, which is then not blocked by
// integrity.blockUnexpectedContentTypes (R-REPO-042: the HTML index pages of the
// PyPI simple API).
type ExpectedTypes interface {
	ExpectsType(path, mediaType string) bool
}

// StreamedFill is an optional interface of an [Adapter] whose fill hook reads an artifact
// that may be large (a Debian package file): the artifact at path is read by its
// clients while it arrives, as one without a hook is, and [Adapter.InspectFill] runs
// before the withheld tail is released. A refusal of the hook then aborts the
// responses that have begun, as a digest mismatch does, and answers every request that waited.
type StreamedFill interface {
	StreamsFill(path string) bool
}

// StagedFill is an optional interface of an [Adapter] whose fill hook reads the size and the digests of the artifact at path alone, so a
// fill above one part is staged in the object store (storage.md R-STOR-118) and [Adapter.InspectFill] is handed a body that cannot be
// read. Every other hooked artifact is spooled whole, since its hook reads it from the spool.
type StagedFill interface {
	InspectsStagedFill(path string) bool
}

// UnlistedFill is an optional interface of an [Adapter] whose fill hook refuses nothing of the artifact at path and only learns what the
// upstream's metadata do not say of it: the hook runs where no announced digest holds the artifact ([Request.Held]) and the remote stores it
// ([inspects]).
type UnlistedFill interface {
	InspectsUnlistedFill(path string) bool
}

// inspects says that the format's fill hook runs for the request's artifact.
func inspects(rq Request) bool {
	if !rq.Adapter.InspectsFill(rq.Path) {
		return false
	}
	u, ok := rq.Adapter.(UnlistedFill)
	return !ok || !u.InspectsUnlistedFill(rq.Path) || !rq.Held() && !passesThrough(rq)
}

// SharedContent is an optional interface of an [Adapter] whose repository can hold the content of a missing artifact under another of
// its paths, where the format's rows say the requested path is entitled to it (an OCI blob two image names share, Q-OCI-280). A fetch asks
// it before anything is sent: the item at the source is linked to the requested path when its content is usable and its digests are the
// ones the request expects ([Engine.linkShared]). ok is false when there is no such path.
type SharedContent interface {
	SharedSource(ctx context.Context, path string) (source string, ok bool, err error)
}

// DocumentHook is the optional interface of an [Adapter] that learns of each metadata document a fill stored, in the fill's
// transaction after the entry took it (signatures.md R-SIG-011): the signatures a document carries (npm's dist.signatures, Ansible's
// signatures[], a Debian release, an OCI tag) are recorded with it, and a fill that replaces the document replaces them (R-SIG-004).
// An error rolls the fill back.
type DocumentHook interface {
	DocumentStored(ctx context.Context, tx meta.Tx, d StoredDocument) error
}

// StoredDocument is a metadata document a fill stored.
type StoredDocument struct {
	Path, Variant string
	Digest        [32]byte
	MediaType     string
	// Content reads the stored bytes from the fill's spool.
	Content items.Content
	// Data is what [Adapter.PrepareFill] derived from the document (Prepared.Data): the versions it names, for the mark of the versions
	// the upstream no longer offers (repositories-and-proxy.md R-REPO-079).
	Data any
}

// DeletionHook is the optional interface of an [Adapter] that learns of the upstream's 404 or 410 for a document, whether or not the
// cache holds it (repositories-and-proxy.md R-REPO-079): the versions such a document took with it are marked as no longer offered.
// stored says that the cache held the document, not yet gone: the upstream answered for this very path before (Q-REPO-661).
// DeletesVersions answers without I/O, so that a 404 of a document that names no version costs no transaction; DocumentDeleted runs in
// a transaction of the engine's own after the negative entry and the gone mark are recorded. An error is logged and changes no answer.
type DeletionHook interface {
	DeletesVersions(path, variant string, stored bool) bool
	DocumentDeleted(ctx context.Context, tx meta.Tx, path, variant string, stored bool) error
}
