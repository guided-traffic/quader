package formats

import (
	"context"
	"io"
	"time"

	"github.com/guided-traffic/quader/internal/mirror/discover"
)

// SignatureAdapter is what a format says about the signatures of its ecosystem (signatures.md R-SIG-002, R-SIG-022): a static
// declaration of the kinds it knows, or none with the reason, and a detector over what a commit or a remote's fill stores. Every format
// returns one from [Format.Signatures]; [Base] returns nil and [Register] refuses nil, so a format that does not declare does not start
// (Q-SIG-43).
type SignatureAdapter interface {
	// Declaration is static: the kinds the format knows, or none with the reason.
	Declaration() SignatureDeclaration
	// Detect names the signatures a committed item or a stored document carries or points at. It reads only the bytes it is handed
	// (ev.Content, bounded) and runs no SQL; the core resolves what a candidate names by path, stores it and checks it later. An error
	// never fails the commit: the core records it and stores the content without candidates (Q-SIG-47).
	Detect(ctx context.Context, ev SignatureEvent) ([]SignatureCandidate, error)
	// Gate names, for each stored item about to be served or previewed, what the signature gate of a repository judges (signatures.md
	// R-SIG-063): an artifact with the artifacts whose passing signature passes it too, a carrier of signatures, a signature file, or
	// nothing of its own. It may read the format's own data port through h.FormatData; it never reads the signature tables. The answer
	// holds one subject per item, in the order of items. [NoSignatures] answers GateNone for every item.
	Gate(ctx context.Context, h Host, repo RepoRef, items []GateItem) ([]GateSubject, error)
	// AttestationSubjects names, for stored items of a repository, those Quader's receipt attestation is about (signatures.md
	// R-SIG-044): the artifacts a client fetches, never an item that carries a signature or an attestation, a layer, a platform manifest
	// an index lists or a document the format derives. It may read the format's own data port through h.FormatData; it never reads the
	// signature tables. The answer holds one subject per item, in the order of items. A format whose declaration sets AttestsNone
	// answers the zero subject for every item ([AttestNoneFor]).
	AttestationSubjects(ctx context.Context, h Host, repo RepoRef, items []AttestationItem) ([]AttestationSubject, error)
}

// AttestationItem is a stored item the job signing asks about: its canonical path, its blob's SHA-256 and its size (signatures.md
// R-SIG-044); Size is 0 where the caller does not know it.
type AttestationItem struct {
	Path string
	Blob [32]byte
	Size int64
}

// AttestationSubject is what a format says of one [AttestationItem] (signatures.md R-SIG-044, R-SIG-051).
type AttestationSubject struct {
	// Attested is true for an artifact Quader attests; the zero subject is an item it does not attest.
	Attested bool
	// Name is the artifact's name in the format's words: an image, a package, a path. Version is its version, "" where the format has
	// none or the item has none of its own (an image's manifest by digest).
	Name    string
	Version string
	// MediaType is the artifact's own media type where the statement names it (an image's manifest or index), "" otherwise.
	MediaType string
	// Scanned are the blobs whose malware verdicts the attestation names (an image's layers); nil names the item's own blob.
	Scanned [][32]byte
}

// AttestationReferrer is the optional interface of a format whose clients find Quader's receipt attestation among an artifact's referrers
// on the format's own wire (OCI, signatures.md R-SIG-054, Q-SIG-66): the job signing asks it where an attestation may stand, has it build
// the files of a referrer that carries the bundle, and commits them through the item store as Quader's own system write (the actor
// system:signing), whose commit the format's OnCommit admits by the payload it built. A format without it serves its attestations through
// the API alone.
type AttestationReferrer interface {
	// ReferrerPlacement reports whether a referrer of the attested item may stand in the repository now: only where the repository's
	// referrers answer for the item is the API's own and nothing of a publisher's would be hidden by it. reason names why not:
	// ReferrerHidesSignature or ReferrerNoAPI. It may read the format's data port and the host's items.
	ReferrerPlacement(ctx context.Context, h Host, repo RepoRef, item AttestationItem) (refer bool, reason string, err error)
	// AttestationReferrer builds the files of a referrer of the attested item that carries the bundle, in commit order (the blobs, then the
	// manifest), and the digest of the manifest; created is the attestation's issue time, so the same bundle always makes the same
	// referrer.
	AttestationReferrer(subject AttestationSubject, item AttestationItem, bundle []byte, predicateType string, created time.Time) (files []ReferrerFile, manifest [32]byte, err error)
	// ReferrerPaths are the paths of the attested item's referrer of a manifest digest that carries the bundle of a digest, which a
	// removal takes.
	ReferrerPaths(item AttestationItem, manifest, bundle [32]byte) []string
}

// The reasons an attestation is served through the API and not as a referrer (signatures.md R-SIG-054, Q-SIG-66, Q-SIG-183).
const (
	// ReferrerHidesSignature: an older cosign signature tag stands for the digest, which the current cosign would stop reading.
	ReferrerHidesSignature = "hides_signature"
	// ReferrerNoAPI: the repository's referrers answer is no answer of a referrers API of its own (a remote or a virtual repository).
	ReferrerNoAPI = "no_referrers_api"
)

// ReferrerFile is one file of an attestation's referrer: its canonical path, its bytes and media type, and the payload of its commit.
type ReferrerFile struct {
	Path      string
	Body      []byte
	MediaType string
	// Payload is what the format's OnCommit admits the file by; nil for a file the format stores like any other (a blob).
	Payload any
}

// AttestNoneFor answers the zero subject for every item: the answer of a format that attests nothing (the ClamAV definitions,
// signatures.md R-SIG-044).
func AttestNoneFor(items []AttestationItem) []AttestationSubject {
	return make([]AttestationSubject, len(items))
}

// GateKind is what the signature gate judges a stored item as (signatures.md R-SIG-063).
type GateKind uint8

const (
	// GateNone is no artifact of its own (a layer or a config blob of an image, every item of a format without publisher signatures):
	// the gate passes it.
	GateNone GateKind = iota
	// GateArtifact is an artifact a client fetches: the gate judges its blob and each digest of Covering, and it passes when one passes.
	GateArtifact
	// GateAttachment is a carrier of signatures, attestations or SBOMs the format recognised by its content: the gate passes it, so that
	// a client reaches the signatures of an artifact to check them.
	GateAttachment
	// GateSignatureFile is a file named like a signature of the file beside it: the gate passes it while the verifier read it as a
	// signature of a file its repository holds, and judges it as an artifact otherwise (its name never decides).
	GateSignatureFile
)

// String names the kind as the specification does.
func (k GateKind) String() string {
	switch k {
	case GateArtifact:
		return "GateArtifact"
	case GateAttachment:
		return "GateAttachment"
	case GateSignatureFile:
		return "GateSignatureFile"
	}
	return "GateNone"
}

// GateItem is a stored item the gate is about to judge: its canonical path and its blob's SHA-256.
type GateItem struct {
	Path string
	Blob [32]byte
}

// GateSubject is what a format says of one [GateItem].
type GateSubject struct {
	Kind GateKind
	// Covering are, for GateArtifact, the digests of artifacts whose passing signature (or release) passes this item too: the image
	// indexes of the name that list a platform manifest, the .nupkg of a .snupkg.
	Covering [][32]byte
}

// GateNoneFor answers GateNone for every item: the classification of a format whose items carry no publisher signature (Debian, the
// ClamAV definitions, R-SIG-063).
func GateNoneFor(items []GateItem) []GateSubject { return make([]GateSubject, len(items)) }

// SignatureDeclaration is the row of a format in the table of R-SIG-002, with what Quader's receipt attestation is about (R-SIG-044).
type SignatureDeclaration struct {
	None  string // non-empty: the format has no signatures, and why
	Kinds []SignatureKind
	// ReadToSign says the format's signing tools read the artifact from the repository before they push its signature (OCI: cosign GETs
	// and notation HEADs the manifest). A principal that may write to the repository then reads the artifact through the repository's
	// signature gate, so that an image pushed while the gate is on can be signed (signatures.md R-SIG-064, Q-SIG-211).
	ReadToSign bool
	// ArtifactName names a stored artifact in its client's words for the signature gate's answers (`unsigned:1.0`, `left-pad@1.3.0`,
	// signatures.md R-SIG-068, Q-SIG-213), from its path and what Classify said of it; nil, or an empty answer, names it by its path.
	ArtifactName func(path string, info PathInfo) string
	// Attests is what Quader attests in the format's words ("every tarball"); AttestsNone, when Attests is empty, why the format gets
	// no receipt attestation. Exactly one of them is set (R-SIG-044).
	Attests     string
	AttestsNone string
}

// SignatureKind is one kind of signature a format knows.
type SignatureKind struct {
	Name     string   // "Notation", "Sigstore bundle", "registry signature", …
	Schemes  []string // R-SIG-001's scheme names (the SignatureScheme constants)
	Role     string   // publisher, provenance, registry, attestation (the SignatureRole constants)
	Location string   // where it lives, in the format's words
	Covers   string   // what it covers
	Client   string   // how a client gets it
}

// SignatureCandidate is one signature a detector names: the original, the subject it covers, and where it reaches the subject in the
// event's repository (the attachment of R-SIG-004). The core resolves the paths a candidate names in the event's repository only, never
// in another, and drops a candidate whose object or subject is named by a path that holds nothing: that path names it again when it is
// stored (Q-SIG-47).
type SignatureCandidate struct {
	Object SignatureLocator // the original: a stored file's blob with a locator, or bytes of at most MaxSignatureRaw
	// Part is the signature within the object: an OpenPGP packet, a layer of an older cosign signature, a countersignature (R-SIG-003).
	Part        int
	Subject     [32]byte // the SHA-256 of the covered blob; zero when SubjectPath names it
	SubjectPath string   // a stored file or document of the event's repository whose blob is the subject (a generic file beside its signature)
	SubjectName string   // npm: <name>@<version>
	Role        string
	SchemeHint  string
	Source      string // referrer, referrers_tag, cosign_tag, index_entry, document, embedded, sibling, release (upload is no detector's)
	Location    string // the attachment's location (R-SIG-004): an item path, or path#pointer in a document
	// SignedContent is what a keyless scheme or NuGet hashes: the subject, an entry of it, its unsigned view, or the message itself
	// (npm's registry signature: Raw). The zero locator is the subject's own bytes.
	SignedContent SignatureLocator
	// Publisher is the publisher statement (signatures.md R-SIG-080): what the format keeps, apart from the signature, about who publishes
	// the subject (PyPI's provenance `publisher`, npm's version `repository`), a JSON object with its "kind" of at most
	// MaxSignaturePublisher bytes compact; the check holds the signature's certificate to it. nil for none; the core drops a candidate
	// whose statement is no JSON object or is larger.
	Publisher []byte
}

// SignatureLocator names bytes for the signature store: by a path of the event's repository, by a blob's digest, or as the bytes
// themselves. Exactly one of Path, Blob and Raw is set; a zero locator names nothing (for SignedContent: the subject's own bytes).
type SignatureLocator struct {
	// Path names a stored file or document of the event's repository whose blob holds the bytes; the event's own path names the
	// committed content.
	Path string
	// Blob is the SHA-256 of a blob that holds the bytes, when the detector knows it by digest (an OCI layer a stored manifest names).
	Blob [32]byte
	// Locator is where inside the blob: "" for the whole blob, a zip entry, a JSON pointer "#/…", or one of the SignatureLocator
	// constants.
	Locator string
	// SHA256 is the digest of the object's own bytes when they are a part of the blob (an entry of an archive); zero for the whole blob.
	SHA256 [32]byte
	// Size is the size of the object's bytes; 0 when it is the whole blob, which the core then knows.
	Size      int64
	MediaType string
	// Raw are the bytes themselves when no stored file keeps them (an entry of a document): at most MaxSignatureRaw.
	Raw []byte
}

// SignatureEvent is what a detector is handed: a committed item, or a document a remote's fill stored (Item.ID is 0 then).
type SignatureEvent struct {
	Origin Origin
	Repo   RepoRef
	// Item is the committed item; the zero ItemRef for a stored document of a remote, which is no item.
	Item ItemRef
	// Lead is the lead item when Item is the file of a [Companion]; the zero ItemRef otherwise.
	Lead      ItemRef
	Path      Path
	Variant   string // the variant of a stored document; "" for an item
	MediaType string
	Digests   Digests
	// Content reads the stored bytes, bounded; a detector reads only what it needs and only through it.
	Content SignatureContent
}

// SignatureContent is the stored bytes of a [SignatureEvent] as a detector reads them: from the replica's spool where the commit had
// one, otherwise from the object store.
type SignatureContent interface {
	// Size is the length of the content.
	Size() int64
	// Bytes returns the whole content when it is at most max bytes long, and an error otherwise; it reads nothing then.
	Bytes(max int64) ([]byte, error)
	// ReaderAt reads parts of the content (the central directory of a package archive).
	ReaderAt() (io.ReaderAt, error)
}

// The roles of a signature (R-SIG-001).
const (
	SignatureRolePublisher   = "publisher"
	SignatureRoleProvenance  = "provenance"
	SignatureRoleRegistry    = "registry"
	SignatureRoleAttestation = "attestation"
)

// The schemes of a signature (R-SIG-001).
const (
	SignatureSchemeSigstoreBundle = "sigstore-bundle"
	SignatureSchemeCosignLegacy   = "cosign-legacy"
	SignatureSchemeNotationJWS    = "notation-jws"
	SignatureSchemeNotationCOSE   = "notation-cose"
	SignatureSchemeNuGetCMS       = "nuget-cms"
	SignatureSchemeOpenPGP        = "openpgp"
	SignatureSchemeNPMRegistry    = "npm-registry"
	SignatureSchemePublicKey      = "public-key"
	SignatureSchemePEP740         = "pep740"
	SignatureSchemeAPKRSA         = "apk-rsa"
	SignatureSchemeGemX509        = "gem-x509"
	SignatureSchemeOpenVSXEd25519 = "openvsx-ed25519"
	SignatureSchemeUnknown        = "unknown"
)

// The sources of an attachment: how a signature reaches its subject in a repository (R-SIG-004). A detector names every one but
// SignatureSourceUpload, which is a signature a client posts through the management API for a stored version (Ansible's) and which no
// detector records: a detector's batch replaces the attachments of the detectors' sources only (Q-SIG-217).
const (
	SignatureSourceReferrer     = "referrer"
	SignatureSourceReferrersTag = "referrers_tag"
	SignatureSourceCosignTag    = "cosign_tag"
	SignatureSourceIndexEntry   = "index_entry"
	SignatureSourceDocument     = "document"
	SignatureSourceEmbedded     = "embedded"
	SignatureSourceSibling      = "sibling"
	SignatureSourceRelease      = "release"
	SignatureSourceUpload       = "upload"
)

// The locators of signed content that is not the subject's bytes as stored (Q-SIG-48): a zip or tar entry is named "entry:<name>".
const (
	// SignatureLocatorUnsigned is a NuGet package without its signature entry (R-SIG-006).
	SignatureLocatorUnsigned = "unsigned"
	// SignatureLocatorCleartext is the text an inline OpenPGP signature carries (Debian's InRelease).
	SignatureLocatorCleartext = "cleartext"
	// SignatureLocatorEntryPrefix starts the locator of an entry of an archive: "entry:MANIFEST.json".
	SignatureLocatorEntryPrefix = "entry:"
	// SignatureLocatorProvenancePrefix starts the locator of a Helm provenance's cleartext held to a chart archive by its digest:
	// "provenance:sha256:<hex>", the chart layer of an OCI chart's manifest (signatures.md Q-SIG-470). The check reads the cleartext and
	// refuses it, digest_mismatch, unless the archive's line of its files names that digest.
	SignatureLocatorProvenancePrefix = "provenance:"
	// SignatureLocatorRPMHeader is the header of an RPM package, the bytes its signature header's OpenPGP signatures sign (signatures.md
	// Q-SIG-510): the check reads it from the package and holds the rest of the file to the payload digests the header names.
	SignatureLocatorRPMHeader = "rpm-header"
	// SignatureLocatorAPKControl is the control member of a v2 apk package, the compressed bytes its signature members sign (signatures.md
	// Q-SIG-512): the check reads them from the package and holds the data member to the SHA-256 the control member's datahash names.
	SignatureLocatorAPKControl = "apk-control"
	// SignatureLocatorRSHA256 is the SHA256 file of an R package, the bytes its SHA256.sig signs (formats/cran.md R-CRAN-027, Q-CRAN-61):
	// the check reads the package and holds every other file of it to the SHA-256 and the size its SHA256 names.
	SignatureLocatorRSHA256 = "r-sha256"
)

// MaxSignatureRaw is the most bytes of a signature object kept as bytes in the store (R-SIG-003, Q-SIG-22).
const MaxSignatureRaw = 256 << 10

// MaxSignaturePublisher is the most bytes of a candidate's publisher statement, compact (R-SIG-080).
const MaxSignaturePublisher = 4 << 10

// SignatureRoleValid reports whether role is one of R-SIG-001's roles.
func SignatureRoleValid(role string) bool {
	switch role {
	case SignatureRolePublisher, SignatureRoleProvenance, SignatureRoleRegistry, SignatureRoleAttestation:
		return true
	}
	return false
}

// SignatureSchemeValid reports whether scheme is one of R-SIG-001's schemes.
func SignatureSchemeValid(scheme string) bool {
	switch scheme {
	case SignatureSchemeSigstoreBundle, SignatureSchemeCosignLegacy, SignatureSchemeNotationJWS, SignatureSchemeNotationCOSE,
		SignatureSchemeNuGetCMS, SignatureSchemeOpenPGP, SignatureSchemeNPMRegistry, SignatureSchemePublicKey, SignatureSchemePEP740,
		SignatureSchemeAPKRSA, SignatureSchemeGemX509, SignatureSchemeOpenVSXEd25519, SignatureSchemeUnknown:
		return true
	}
	return false
}

// SignatureSourceValid reports whether source is one of R-SIG-004's sources a detector names: every one but SignatureSourceUpload
// (Q-SIG-217). The core drops a candidate of another source.
func SignatureSourceValid(source string) bool {
	switch source {
	case SignatureSourceReferrer, SignatureSourceReferrersTag, SignatureSourceCosignTag, SignatureSourceIndexEntry,
		SignatureSourceDocument, SignatureSourceEmbedded, SignatureSourceSibling, SignatureSourceRelease:
		return true
	}
	return false
}

// SignatureFetcher is the optional interface of a format's remote adapter whose signatures do not come with what a client fetches
// anyway (signatures.md R-SIG-026, Q-SIG-33): OCI's referrers and attachment tags, npm's attestations and keys. The job
// signature-fetch (internal/signatures/fetch) hands it the upstream of one remote repository for one run (the background requests of a
// mirror's pass, without the pass) and a target the format named when its data port queued the fetch; the format asks the upstream for what its protocol defines as the
// target's signatures and stores what it finds through the upstream's Document and Artifact, so that the commit hook detects it as it
// detects a client's fill (R-SIG-011). A mirror's plan calls the same code with the pass's upstream (R-SIG-025). A target that names
// nothing the format knows is no error: there is nothing to fetch.
type SignatureFetcher interface {
	FetchSignatures(ctx context.Context, u discover.Upstream, target string) error
}

// SignatureTargeter is the optional interface of a format's remote adapter whose fetches a signature gate asks for (signatures.md
// R-SIG-067): the format queues none itself, since only a gate needs them (the generic format's files). SignatureTarget names what
// [SignatureFetcher] is asked for a stored file, by its canonical path and SHA-256; ok is false for a file without signatures of its own.
// A target names the digest, so that a file replaced by another is another target.
type SignatureTargeter interface {
	SignatureTarget(path string, sha256 [32]byte) (target string, ok bool)
}

// SignatureFetchLimits are the bounds of one background fetch (signatures.md R-SIG-026, R-SIG-040): signatures.remote.max_manifests_per_subject
// and signatures.max_object_size. The job hands them to the format in the context of a run ([WithSignatureFetchLimits]); a fetch reads
// them with [SignatureFetchLimitsFrom], which answers the defaults for a context without them.
type SignatureFetchLimits struct {
	// MaxManifests is the most signature or attestation manifests a fetch asks for per subject; 0 fetches none.
	MaxManifests int
	// MaxObjectSize is the largest layer a fetch asks for.
	MaxObjectSize int64
}

// DefaultSignatureFetchLimits are the defaults of R-SIG-040: four manifests per subject, objects of at most 256 KiB.
func DefaultSignatureFetchLimits() SignatureFetchLimits {
	return SignatureFetchLimits{MaxManifests: 4, MaxObjectSize: MaxSignatureRaw}
}

type signatureFetchLimitsKey struct{}

// WithSignatureFetchLimits returns ctx carrying the bounds of a fetch; a negative or zero object size keeps the default.
func WithSignatureFetchLimits(ctx context.Context, l SignatureFetchLimits) context.Context {
	if l.MaxObjectSize <= 0 {
		l.MaxObjectSize = DefaultSignatureFetchLimits().MaxObjectSize
	}
	if l.MaxManifests < 0 {
		l.MaxManifests = 0
	}
	return context.WithValue(ctx, signatureFetchLimitsKey{}, l)
}

// SignatureFetchLimitsFrom answers the bounds a fetch runs under: those of the context, else the defaults.
func SignatureFetchLimitsFrom(ctx context.Context) SignatureFetchLimits {
	if l, ok := ctx.Value(signatureFetchLimitsKey{}).(SignatureFetchLimits); ok {
		return l
	}
	return DefaultSignatureFetchLimits()
}

// SignatureVerdicts is what a format asks of the verdicts of signatures it serves (signatures.md R-SIG-028, Q-SIG-35): an npm local
// repository serves a version's provenance bundle to npm only when it verified against the public Sigstore, because npm checks
// provenance against that root alone. The trust step (internal/signatures, package 2 of stage 1) implements it; a host without it
// answers [NoSignatureVerdicts], so a format never meets nil and serves nothing it cannot vouch for.
type SignatureVerdicts interface {
	// PublicProvenance reports, for stored files of a repository (provenance bundles by their canonical paths), the predicate type of
	// each whose signature is valid and trusted by a shipped public anchor in the installation's scope; a path absent from the answer
	// is not served.
	PublicProvenance(ctx context.Context, repo RepoRef, paths []string) (map[string]string, error)
	// Refuse applies the signature gate of the repositories a request involves to a stored document a format serves without the item
	// store (a remote OCI repository's tag, R-SIG-064): path is the document's canonical path, digest its blob. nil serves it; the error
	// is the refusal (403 signature_not_verified) or the pending answer (503 signature_check_pending, after the bounded wait of
	// R-SIG-067).
	Refuse(ctx context.Context, rq *Request, repo RepoRef, path string, digest [32]byte) error
	// CheckAttestations checks the attestations of an upload before the format stores it (signatures.md R-SIG-081, PEP 740): offline,
	// against the trust roots of repo's scope, each held to the publisher statement the host writes from the CI job whose token made
	// rq (R-SIG-082). The answer names per attestation valid or the first failing step's reason, and the statement the format keeps with
	// them; a refusal records signature.attestation_refused (R-SIG-083). An error is a check that could not run. A host whose signatures
	// are off answers Checked false (Q-SIG-459).
	CheckAttestations(ctx context.Context, rq *Request, repo RepoRef, c AttestationCheck) (AttestationAnswer, error)
}

// AttestationCheck is an upload's attestations as a format hands them to [SignatureVerdicts.CheckAttestations] (R-SIG-081).
type AttestationCheck struct {
	// Path is the canonical path the upload stores its file at, which the refusal's audit event names.
	Path string
	// SubjectName is the uploaded file's name, which each attestation's statement must name (compared as the format parses its file
	// names), and Subject its SHA-256.
	SubjectName string
	Subject     [32]byte
	// Attestations are the attestation objects as uploaded, each a JSON object: at most 8, of together at most 256 KiB (Q-PYPI-46);
	// beyond the bounds every one is refused with limits_exceeded.
	Attestations [][]byte
}

// AttestationAnswer is the host's answer to [SignatureVerdicts.CheckAttestations].
type AttestationAnswer struct {
	// Checked is false on a host whose signatures are off: nothing was checked, and the format reads the attestations past and keeps
	// none (Q-SIG-459). Publisher and Verdicts are then empty.
	Checked bool
	// Publisher is the publisher statement the host wrote from the uploading CI job (R-SIG-082), compact JSON, the format keeps it
	// with the attestations; nil when the upload's credential names none (every attestation is then refused with publisher_unknown).
	Publisher []byte
	// Verdicts are one per attestation, in order.
	Verdicts []AttestationVerdict
}

// Refused answers the index of the first attestation that failed; ok is false when every one passed.
func (a AttestationAnswer) Refused() (index int, ok bool) {
	for i, v := range a.Verdicts {
		if v.Reason != "" {
			return i, true
		}
	}
	return 0, false
}

// AttestationVerdict is one attestation's: Reason "" when it passed, else the first failing step's closed reason (signatures.md R-SIG-006,
// R-SIG-080) and Detail a sentence in plain words a format's refusal may carry.
type AttestationVerdict struct {
	Reason string
	Detail string
}

// NoSignatureVerdicts is the [SignatureVerdicts] of a host without the trust step: nothing is vouched for and no attestation is checked.
var NoSignatureVerdicts SignatureVerdicts = noVerdicts{}

type noVerdicts struct{}

func (noVerdicts) PublicProvenance(context.Context, RepoRef, []string) (map[string]string, error) {
	return map[string]string{}, nil
}

func (noVerdicts) Refuse(context.Context, *Request, RepoRef, string, [32]byte) error { return nil }

func (noVerdicts) CheckAttestations(context.Context, *Request, RepoRef, AttestationCheck) (AttestationAnswer, error) {
	return AttestationAnswer{}, nil
}

// SignatureCoverage is the optional interface of a format whose ecosystem signs an index that names a package and not the package
// itself (Debian, signatures.md R-SIG-030): it answers which signed documents of a repository name a stored file by its SHA-256, so that
// the details of the file list each covering document with its signatures. A format without it covers nothing.
type SignatureCoverage interface {
	// Covering answers for the stored file at a canonical path of the repository with its SHA-256; data is the format's data port.
	Covering(ctx context.Context, data any, repo RepoRef, path string, sha256 [32]byte) ([]CoveringDocument, error)
}

// CoveringDocument is a signed document that names a stored file (R-SIG-030): a Debian release whose index lists the package.
type CoveringDocument struct {
	// Path is the canonical path of the signed document ("dists/bookworm/InRelease"); SHA256 its digest, the subject of its signatures.
	Path   string
	SHA256 [32]byte
	// Name is what the document is named by in the format's words: a release's suite ("bookworm").
	Name string
	// Date is the document's own date (a release's Date), zero when it states none.
	Date time.Time
	// Verifier is the fingerprint of the key that verified the document when it was stored (deb.upstreamKeys), "" for none.
	Verifier string
}

// NoSignatures is the adapter of a format whose ecosystem has no signatures and whose items Quader does not attest: its declaration says
// why for both (R-SIG-002, R-SIG-044), it detects nothing and attests nothing. "This format has no signatures of the publisher" then
// stands in its details.
// A future format without signatures whose clients fetch artifacts of a user's repository writes an adapter of its own that attests them.
func NoSignatures(reason, attestsNone string) SignatureAdapter {
	return noSignatures{reason: reason, attestsNone: attestsNone}
}

type noSignatures struct{ reason, attestsNone string }

func (n noSignatures) Declaration() SignatureDeclaration {
	return SignatureDeclaration{None: n.reason, AttestsNone: n.attestsNone}
}

func (noSignatures) Detect(context.Context, SignatureEvent) ([]SignatureCandidate, error) {
	return nil, nil
}

// Gate implements [SignatureAdapter]: a format without signatures holds nothing the gate judges (R-SIG-063).
func (noSignatures) Gate(_ context.Context, _ Host, _ RepoRef, items []GateItem) ([]GateSubject, error) {
	return GateNoneFor(items), nil
}

// AttestationSubjects implements [SignatureAdapter]: such a format attests nothing (R-SIG-044).
func (noSignatures) AttestationSubjects(_ context.Context, _ Host, _ RepoRef, items []AttestationItem) ([]AttestationSubject, error) {
	return AttestNoneFor(items), nil
}
