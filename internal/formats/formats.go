package formats

import (
	"context"
	"fmt"
	"maps"
	"mime"
	"net/http"
	"reflect"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/guided-traffic/quader/internal/authz"
	"github.com/guided-traffic/quader/internal/formats/catalog"
	"github.com/guided-traffic/quader/internal/formats/untrusted"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/qname"
	"github.com/guided-traffic/quader/internal/remotecuration/rules"
	"github.com/guided-traffic/quader/internal/repository"
)

// ContractVersion changes whenever a method of the contract changes meaning or
// leaves it (R-ARCH-025). The contract is frozen since the end of M3 (E3.3, ADR-141): an
// addition keeps the version, and a breaking change raises it and moves every format in the
// same change. Version 2 is the project model's (ADR-156): the repository is named by its
// qualified name, the read scope, the link builder and the refusals changed. Version 3 is the upload sessions' (ADR-178):
// UploadSessions.Finalize takes the offset of its last bytes and returns the received count with a refusal of it. Version 4 is the
// upstream presets' (ADR-198): catalog.Facts.UpstreamPresets replaces DefaultUpstreamURL, DefaultExtraHosts and
// DefaultCredentialHosts. Version 5 is the fetch of a version's (ADR-205): Descriptor.VersionFetch is required of a format with a
// package view, ViewSizer reports a ViewSize that may be partial or not known, and ItemStore records the download of a document a
// format answers itself. Version 6 is the download limits' (usage-and-limits.md R-LIM-036, Q-LIM-24): Host.Serve may refuse a
// download with the 429 of the limits before its status line, and a route's kind declares what the limits count (Download: admitted,
// paced, a parallel lease; Metadata, Computed, Volatile: documents; Upload, Delete, Admin: writes). Version 7 is the probes'
// (repositories-and-proxy.md R-REPO-065, ADR-207): a format with the class remote declares its probes in [Descriptor.Probes] (or why its
// protocol has none), its RemoteAdapter names a probed version's content (ProbeContent), and a handler tells the host of a probe it
// answered (RemoteFetcher.Probed). Version 8 is the signatures' (signatures.md R-SIG-022, ADR-228): every format declares its
// signatures and detects them ([Format.Signatures]); Base returns nil and Register refuses nil. Version 9 is the gate per repository's
// (signatures.md R-SIG-063, Q-SIG-81, ADR-231): a format's [SignatureAdapter] names what the signature gate judges of each stored item
// it serves (Gate), and [SignatureVerdicts] judges a stored document a format serves without the item store (Refuse). Version 10 is the
// receipt attestations' (signatures.md R-SIG-044, Q-SIG-67, Q-SIG-180): a format's [SignatureAdapter] names the stored items Quader
// attests (AttestationSubjects), its declaration says what it attests or why nothing (Attests, AttestsNone), and NoSignatures takes both
// reasons. Version 11 is the upstream catalogue's (remote-curation.md R-CUR-006, R-CUR-007, Q-CUR-12, ADR-277): a format with the class
// remote declares its catalogue ([Descriptor.Catalogue], the lookup by exact name at least) and its version canon
// ([Descriptor.VersionCanon]). Version 12 is the stored sort key's (api-and-ui.md R-API-029, Q-API-429, ADR-278): a format's
// [ViewAdapter] gives the key of its order of versions (SortKey), which the host stores with every version row. Version 13 is the
// pre-release's (api-and-ui.md R-API-029, Q-API-433): a format's [ViewAdapter] says which of its versions is a pre-release (Prerelease),
// beside its order, and the [ExposureAdapter] no longer does; the catalog's Versioning takes the answer from the view adapter. Version 14
// is the range of a package's allow (remote-curation.md R-CUR-026, Q-CUR-221, Q-CUR-226, ADR-283): ModeReason leaves (an emptied
// document's reason is the rule set's EmptyReason, outsideRange under a range), the catalog's entry carries the view adapter's order
// (catalog.Entry.VersionOrder) and the mirror's upstream says what the rules deliver (discover.Delivering); no format's code changes.
// Version 15 is the download unit's (operations-and-observability.md R-OPS-049, R-OPS-053, ADR-295): a format with the class remote
// declares what one download from an upstream is for it ([Descriptor.DownloadUnit]), and Register refuses one that does not. Version 16
// is the package-level path patterns' (authorization.md Q-AUTHZ-255, ADR-174): VersionPather, the read scope's VersionsByPath and the
// caller's version view go, since no grant decides one version apart from its package, and the catalog's entry carries the test of a
// path pattern inside a package (catalog.Entry.InPackage). Version 17 is the audit's reach (vulnerability-scanning.md R-VULN-010,
// Q-VULN-301, ADR-150): VulnerabilityData.InternalNames and PageKey take the audited repository, since a claim withholds a name only
// from the audits that reach the claiming repository. Version 18 is the withheld image's blobs' (formats/oci.md R-OCI-033, Q-OCI-278,
// ADR-150): [ServeFactsKeyer.ServeFactsKey] takes the data ports, so a key may depend on what a format's port keeps in memory.
// Version 19 is the cache that keeps what the upstream deleted (repositories-and-proxy.md R-REPO-029, Q-REPO-494, ADR-324):
// RemoteAdapter.TracksVersionRemoval goes, since no format replaces the gone rule and a document the upstream deleted is stored and
// served like any other. Version 20 is the partial merge's (repositories-and-proxy.md R-REPO-020, ADR-325): [VirtualAdapter.Merge]
// returns a [MergeResult] that names the remote members it left out because it could not read them ([LeavesOut]), and the engine
// serves the others as a partial merge; [LeftOutMember.Held], an addition (Q-REPO-500), says that the merge still lists what such a
// member holds. Version 21 trades catalog.Facts.Caps for ChecksumSidecars (storage.md R-STOR-010, Q-STOR-643, ADR-336): the
// repository caps are gone, and a format states whether its protocol answers checksum files beside a file. Version 22 is the declared
// length of an upload session (storage.md R-STOR-117, ADR-407): UploadSessions.Start takes the length the client announced at the start.
// Version 23 is the protocol /files/ (architecture.md Q-ARCH-1172, ADR-410): a format whose protocol is /files/ may declare routes, of
// a file's GET for its classes remote and virtual alone, which the raw handler hands over; and a format without package names that has
// the class remote declares no catalogue and no version canon, which Register refuses for it.
// Version 24 is the document that names an artifact (repositories-and-proxy.md Q-REPO-570, ADR-447):
// DocumentNamedArtifacts.NamedByDocument(p) bool becomes NamingDocument(p) (Path, bool), so the format names the document, its package's
// or the repository's one (Helm's index.yaml).
// Version 25 is the catalogue's notes as codes (remote-curation.md Q-CUR-281, ADR-585): discover.SearchPage.Note goes, since a search
// page says it was cut by Truncated and the screen writes the sentence; npm and NuGet set it no more.
// Version 26 is the cleanup's protections of a page (storage.md Q-STOR-829, ADR-681): [CleanupProtector.CleanupProtected] takes the
// packages of a page of a run and answers by package, so npm, Debian and Hugging Face read them in one statement instead of one per
// package.
// Version 27 is the route's authorization scheme (identity-and-authentication.md R-AUTH-001, ADR-693): [Route.AuthScheme] replaces
// the flag TokenScheme and names the form a route reads besides Bearer and Basic, the Galaxy clients' Token or Cargo's bare token.
// Version 28 is the next index a miss names (remote-curation.md Q-CUR-301, ADR-760): discover.PackageInfo.NextIndex replaces
// FirstIndex and is named after a read too, the next level of the remote whose index Quader has not read.
// Version 29 is the tags page read at a person's lookup alone (formats/ollama.md Q-OLL-75, ADR-816): the optional ShadowLister and its
// ListPage go, and discover.VersionsRequest.Lookup says which call of a catalogue is a person's lookup.
// Version 30 is the query credential (formats/vsx.md Q-VSX-112, ADR-912): TrustedPublishing.Audience goes, since api/version of the VS Code
// extension format is a constant answer and no format names the audience any more, and Descriptor.QueryCredential, an addition, names the
// query parameter the authentication stage refuses below a format's prefix.
// Version 31 is the mirror's one answer of a pre-release (architecture.md Q-ARCH-1509, ADR-916): discover.Bounded.VersionBounds returns
// discover.Bounds, which carries the view adapter's answer a plan leaves a pre-release out by, and discover.Item.Prerelease is the
// upstream data's flag alone, which the mirror engine keeps beside the view adapter's answer only for a format that declares it.
// Version 32 is one rule of a pre-release for both engines (architecture.md Q-ARCH-1508, ADR-913): discover.Bounds.Prerelease is a
// discover.PrereleaseRule ([PrereleaseRuleOf]), so a plan's flag counts only for a format that declares one.
// Version 33 is the image whose files follow the platform's journal (architecture.md Q-ARCH-1533, ADR-917): [ServeFactsKeyer.ServeFactsKey]
// takes the repository and the path alone, since no format's key depends on what its port keeps in memory any more, and ServeOCILocalBlob
// goes. [ItemLinker], [CommitEvent.Replay] and [ItemsEvent.Replay] are additions.
// Version 34 is the model whose files follow the journal (architecture.md Q-ARCH-1539): [ItemLinker.PointsAt] answers a [PointedFile], which
// can name a second path that holds the target's bytes. [WalkNamed] is an addition.
// Version 35 is one journal of removals (architecture.md Q-ARCH-1546): Descriptor.RemovalJournal goes, since every format's files follow
// the platform's journal. [OwnVersions] and the mark of an upstream's version ([VersionRow].Upstream) are additions.
// Version 36 is the copy's failed fetch (storage.md Q-STOR-21860, ADR-927): [CopyFetcher.CopyFetchFailed] takes the path alone and says
// what the copy lacks, and the host says why the fetch failed.
// Version 37 is the block of an image on /files/ (vulnerability-scanning.md Q-VULN-16590, ADR-930): [ImageScanned] gains ImageManifest, which
// a format whose images are scanned must answer.
// Version 38 is the unread indexes a miss names (remote-curation.md Q-CUR-9860, ADR-931): discover.PackageInfo.UnreadIndexes replaces
// NextIndex and names every level of the remote whose index Quader has not read, so that a lookup passes over one whose read failed.
// Version 39 is the copy that asks the upstream which files a version has (storage.md Q-STOR-36070, ADR-933): [CopyFetcher.CopyFetches]
// takes the data ports and the repository, answers a [CopyFetch] for each file, which may be optional or a listing to read first, and is
// asked again once the listings are read. [ClosureItem].Document is an addition.
// Version 40 is the index sets of a name server (repositories-and-proxy.md Q-REPO-8170, ADR-945): [NameIndexer.NameIndexes] takes the
// question and the host and answers every set the remote has not stored, several for one publish.
// Version 41 is the kind of a read decision (architecture.md Q-ARCH-140600): [Host.Authorize] asks a read as an artifact when its target is
// a path the format's Classify gives as Content, whatever the kind of the route, unless the route declares [Route.ContentAsDocument].
// Version 42 is what a removal asks of the package writer (formats/rpm.md Q-RPM-70720): [PackageWriter.KeepVersion] says whether a version
// one of whose files was removed still holds a file, and gives it a lead where it lost its own. The same version marks the steps of an
// upload (usage-and-limits.md Q-LIM-34980): [Route.UploadStep] says that a route's request publishes nothing by itself.
// Version 43 is a save that takes one lock for every format (Q-ARCH-180850): catalog.Facts.WritesHoldSettings goes; a write that goes by a
// setting shares the settings' lock in its commit step.
// Version 44 is the age of a stored index (repositories-and-proxy.md Q-REPO-192010, ADR-953): [NameServer.ServesName] answers a [NameAnswer],
// which names the stored documents a "not served" goes by and the lists parsed before; [NameIndexer.NameIndexes] answers every
// [IndexSet] of a publish with its stored index. [NameRenewer] is an addition.
// Version 45 is the upstream test at a place a person names (formats/debian.md Q-DEB-76160): catalog.Facts.ProbeBelow, a template with one
// place holder, replaces ProbeInFolders, and catalog.Facts.ProbeSignedFile names the file with its signature within that the test asks where
// the probe's file is missing.
// Version 46 is the ecosystem a repository's settings name (formats/rpm.md Q-RPM-85340): RepositoryEcosystems.RepositoryEcosystem reads the
// repository's stored document and says whether its settings name the ecosystem.
// Version 47 is the time of a package's advisories without a record of their changes (formats/pub.md Q-PUB-43620):
// VulnerabilityData.LastWithdrawn goes.
// Version 48 is the caller's decision of a file's name (api-and-ui.md Q-UI-158560): [FileNamer.FileNames] takes a [Shown], which says of each
// file the words come from whether the caller is listed it.
// A format declares the literal it was written against in [Descriptor.ContractVersion], and Register panics on a mismatch.
const ContractVersion = 48

// The types of other packages under the names a format spells them: one type
// each, no mirrors (Q-ARCH-188, Q-ARCH-189). A format imports this package and
// nothing else of the core; it reads rq.Subject, rq.Index and rq.Repo without
// naming their packages.
type (
	// ID is the name of a format: "generic", "npm", "nuget" (R-ARCH-005).
	ID = catalog.ID
	// Class is a repository class a format supports (R-REPO-001).
	Class = catalog.Class
	// PatternSubject says what include and exclude patterns of a format match
	// (R-REPO-005).
	PatternSubject = catalog.PatternSubject
	// RequestKind is how a request behaves in caches (R-REPO-003).
	RequestKind = catalog.RequestKind
	// Action is a repository action (R-AUTHZ-006).
	Action = authz.Action
	// Path is the canonical repository path (R-ARCH-005): Path, "" for the root,
	// and Folder.
	Path = repository.Cleaned
	// Limits are the resource limits of untrusted content (R-ARCH-028).
	Limits = untrusted.Limits
	// ProbeAnswer is the answer of the upstream test's probe that a [ProbeHinter] reads (R-REPO-024).
	ProbeAnswer = catalog.ProbeAnswer
	// ProbeHint is what a [ProbeHinter] says of it.
	ProbeHint = catalog.ProbeHint
	// ProbeVerdict is what a [ProbeVerifier] or a [ProbeStager] says of the answer, with its facts.
	ProbeVerdict = catalog.ProbeVerdict
	// ProbeRun is what a [ProbeStager]'s stage is handed: the probe's answer, what the stage before it carried, and a fetch.
	ProbeRun  = catalog.ProbeRun
	ProbeFact = catalog.ProbeFact
	// ProbeOffer is a value a [ProbeVerifier] offers for a setting of its member (Q-REPO-678).
	ProbeOffer = catalog.ProbeOffer
	// ProbeTry is a file a probe of [ProbeCandidates] asked.
	ProbeTry = catalog.ProbeTry
	// Tx is the storage transaction as a format holds it: opaque, with no way to
	// run SQL (meta.Tx's own rule). A format passes it to its data port and never
	// unwraps it.
	Tx = meta.Tx
)

// The classes (R-REPO-001).
const (
	Local   = catalog.Local
	Remote  = catalog.Remote
	Virtual = catalog.Virtual
)

// The pattern subjects.
const (
	// SubjectName: patterns match the normalized package name.
	SubjectName = catalog.SubjectName
	// SubjectPath: patterns match the canonical path.
	SubjectPath = catalog.SubjectPath
)

// The request kinds.
const (
	// KindArtifact is immutable binary content.
	KindArtifact = catalog.KindArtifact
	// KindMetadata is an upstream document that expires.
	KindMetadata = catalog.KindMetadata
	// KindSearch is a query, passed through and never cached.
	KindSearch = catalog.KindSearch
	// KindWrite changes state: a deploy or a delete.
	KindWrite = catalog.KindWrite
	// KindOther is everything else, such as a directory index that quader renders.
	KindOther = catalog.KindOther
)

// The repository actions. They carry a prefix because Delete is also a route
// kind.
const (
	ActionRead      = authz.Read
	ActionAnnotate  = authz.Annotate
	ActionDeploy    = authz.Deploy
	ActionOverwrite = authz.Overwrite
	ActionDelete    = authz.Delete
	ActionManage    = authz.Manage
)

// Format is a package format: protocol, classification, storage hooks, adapters.
// Its methods never touch storage; a format reaches the core only through Host
// (R-ARCH-009). Embed [Base] for the defaults of what a format lacks.
type Format interface {
	Descriptor() Descriptor

	// Routes lists every protocol operation below /api/<id>/<projectKey>/<repoKey>/ (below /v2/<projectKey>/<repoKey>/ for
	// the format that declares [catalog.Facts.RegistryRoot]). It is empty
	// for a format whose protocol is /files/ alone: generic (Q-GENERIC-7).
	Routes() []Route
	// Match resolves method and the repository-relative path, still
	// percent-encoded, to one route. It returns errs.NotFound or
	// errs.MethodNotAllowed (with Allow), and never touches storage. Most formats
	// return MatchRoutes(f.Routes(), method, escapedPath).
	Match(method, escapedPath string) (*Route, Params, error)
	// Classify says how a canonical path behaves in caches and which package it
	// belongs to. It gives a /files/ request its coordinate (R-EP-014) and every
	// request its R-REPO-003 descriptor.
	Classify(p Path) PathInfo
	// PackageDocumentPath returns the canonical path of the document that stands
	// for a normalized package name upstream (R-REPO-029, R-REPO-048); ok is false
	// for a format without package names.
	PackageDocumentPath(name string) (p Path, ok bool)

	// IngestOptions says what the upload pipeline expects of one request.
	IngestOptions(rq *Request) IngestOptions
	// Inspect reads identity and namespaced properties from an upload (FMT-008).
	Inspect(ctx context.Context, in InspectInput) (*Inspection, error)
	// OnCommit runs in the transaction of a commit (storage.md): package and
	// version rows, the lead item.
	OnCommit(ctx context.Context, tx Tx, c CommitEvent) error
	// OnItemsRemoved runs in the transaction that removed items.
	OnItemsRemoved(ctx context.Context, tx Tx, e ItemsEvent) error

	// ServeCheck runs before the core serves a stored item on any route, /files/
	// included; errs.NotFound refuses it because of format state the generic item
	// row does not carry. It reads through h and runs no SQL.
	ServeCheck(ctx context.Context, h Host, repo RepoRef, it ItemRef, mode ServeMode) error

	// Remote is nil exactly when Classes lacks Remote; Register checks.
	Remote() RemoteAdapter
	// Virtual is nil exactly when Classes lacks Virtual.
	Virtual() VirtualAdapter
	// Exposure is nil for a format that is not exposable (R-EP-018).
	Exposure() ExposureAdapter
	// View is nil for a format without package screens (R-API-029): the adapter
	// reads what the generic rows do not hold and orders the versions.
	View() ViewAdapter
	// Signatures declares where a format's signatures live and finds them in what a commit stores
	// (signatures.md R-SIG-022). Every format implements it; Base returns nil, and Register refuses nil.
	Signatures() SignatureAdapter

	// SetupTemplates are the client setup snippets (R-API-030).
	SetupTemplates() []SetupTemplate
	// Guide is the format's guide: what a repository of each class is and how each
	// client uses it (R-UI-049). A format with clients covers every class and client
	// with the required topics (kit check 8).
	Guide() []GuideSection
	// WriteError renders a core error in the protocol's native shape (R-ARCH-023).
	// The dispatcher also uses it for the refusals of the chain's stages on this
	// format's paths (Q-ARCH-214).
	WriteError(w http.ResponseWriter, r *http.Request, err error)
}

// Descriptor is what a format registers: the catalog facts every layer reads
// (Register puts them into the catalog) and what only the contract needs.
type Descriptor struct {
	catalog.Facts
	// ContractVersion is the literal the format was written against; Register
	// panics on a mismatch (R-ARCH-010).
	ContractVersion int
	// Names is the format's one package-name normaliser (R-AUTHZ-005); nil exactly
	// when PackageNames is false.
	Names catalog.Names
	// Fold is the key under which a local repository holds one spelling of a name, where Names tells more spellings apart (R-AUTHZ-018
	// rule 1); nil: a local repository holds each name Names tells apart. Register refuses one without a key, names or the class local.
	Fold *catalog.NameFold
	// Clients are the native clients and their tested versions (FMT-002, FMT-003).
	Clients []Client
	// PropertyPrefix is the reserved property namespace, "npm."; Inspect and
	// SetProperties write only below it (FMT-008).
	PropertyPrefix string
	// FileProperties are the keys below PropertyPrefix that describe one file of a
	// version and not the version (a provider zip's platform and h1: hash): the
	// version's properties, which are its lead file's, leave them out in the UI
	// (storage.md R-STOR-020, api-and-ui.md Q-UI-2065).
	FileProperties []string
	// MaxDocumentBytes bounds a document of a remote's upstream, which the replica holds in memory; the smallest of it, the
	// repository's limits.maxMetadataBytes and proxy.max_metadata_bytes applies (R-ARCH-028, R-REPO-040). Required of a format with
	// the class remote; Register refuses one without it.
	MaxDocumentBytes int64
	// VerifyAnnouncedDigests says that the format's protocol addresses artifacts by
	// the digests its metadata announces, so a remote fill compares them whatever
	// integrity.checksumPolicy says (R-REPO-041: npm always verifies, R-NPM-025). It
	// is held equal to Facts.ChecksumAlwaysVerified, which the repository validation reads.
	VerifyAnnouncedDigests bool
	// Limits tighten untrusted.DefaultLimits; a zero field keeps the default.
	Limits Limits
	// NotifyAreas are the notification areas the format may name in
	// [PackageWriter.Notify]: signal areas of [catalog.FormatAreas] only. The package
	// writer raises the signal of a changed package itself (Q-ARCH-259); a format
	// declares an area for the change that raised no package row, such as the
	// replacement of a stored remote document. Register refuses any other area, and
	// the host refuses a Notify for an area the format did not declare.
	NotifyAreas []string
	// DataPort is the interface type of the format's side-table port (Q-ARCH-193),
	// for example reflect.TypeFor[npm.Store](); nil for a format without side
	// tables. The composition root binds one value per format and refuses to
	// start when a binding is missing or does not implement the port.
	DataPort reflect.Type
	// VersionFetch says what a fetch of one of the format's versions is: the downloads the package screens count as its
	// downloads and its last download (R-API-079). Required of a format with a package view; Register refuses one without it.
	VersionFetch VersionFetch
	// Probes are the requests of the format's remote and virtual classes that name exactly one version or one file without fetching
	// its content (repositories-and-proxy.md R-REPO-065): their handlers call RemoteFetcher.Probed, which may start the background
	// download of the version, through a virtual repository at the member that serves it (Q-REPO-367). A format with the class
	// remote declares at least one, or says in NoProbe why its protocol has none; Register refuses one that does neither, so that a
	// format cannot land without the rule (W-25).
	Probes []ProbeRoute
	// NoProbe is the reason a format with the class remote has no probe; empty for a format that declares Probes.
	NoProbe string
	// NoCopy is the reason a format with package names and the class local takes no copy into its repositories: it has no
	// [ItemsCopier] and answers a copy with 422 copy_not_supported (storage.md R-STOR-019, Q-STOR-741, ADR-480). Empty for a format with
	// the hook, and for one without package names, which takes a copy as plain files. Register refuses a format with package names and
	// the class local that declares neither, and one that declares both.
	NoCopy string
	// CopyRenames states that a version's copy may name another package or version in the target: the format's [VersionCopier] names
	// the renamed closure (an OCI tag under another image name and tag). False, the default, has the platform refuse such a copy with
	// 422 rename_not_supported before the closure is asked, and the format list say so (storage.md R-STOR-119, Q-STOR-771); Register
	// refuses it of a format without a VersionCopier.
	CopyRenames bool
	// Catalogue declares what the format's remote adapter answers of the upstream catalogue and why it answers no more
	// (remote-curation.md R-CUR-007); required of a format with the class remote, whose floor is the lookup by exact name.
	Catalogue CatalogueDeclaration
	// VersionCanon is the format's canonical form of a version (R-CUR-006): a delivery rule stores it and the decision folds what it is
	// asked with it. Required of a format with the class remote.
	VersionCanon catalog.VersionCanon
	// DownloadUnit is what one download from an upstream is for the format: how the files a client fetches from a remote's upstream
	// group into the unit a person asked for, which the top bar's drawer and the last 100 show (operations-and-observability.md
	// R-OPS-049, R-OPS-053). Required of a format with the class remote; Register refuses one without it.
	DownloadUnit DownloadUnit
	// DocumentRows states that the format's remote fill writes rows it parsed from a metadata document (npm's package and version
	// records, a Helm index's entries, a Debian index's rows): rows that the task remote-cache-cleanup must take with the document's cache
	// entry (storage.md R-STOR-045, Q-STOR-787). Kit check 34 holds a format that states it to a [DocumentRowsDropper] on its remote
	// adapter, and a format with the hook to the statement.
	DocumentRows bool
	// MarksUnread states that the format's commit hook marks a file a remote fetched and an upload would refuse with [PropertyUnread].
	// The job remote-reread reads such a file again from the store, once per release and once after the reader's limits changed: it hands
	// the file to the [FillInspector] with [RemoteContext.Reread] and to OnCommit with [CommitEvent.Reread] (storage.md Q-STOR-8750).
	// Validate refuses it of a format without a FillInspector; kit check 39 holds the hook to it.
	MarksUnread bool
	// StoredJournal states that the platform journals each file a person stores in a local repository of the format, by a publish, a copy or
	// a move (architecture.md Q-ARCH-1523): one object of the revocation journal per file. A backup's replay then brings bytes back from
	// the trash that were stored again after their deletion. It is for a format whose files are few, or whose files name each other, so
	// that one names the rest ([ItemLinker]). A removal and a restore from the trash are journaled for every format (Q-STOR-792).
	StoredJournal bool
	// SigningKeys declares that the format's local and virtual repositories sign an index they build with keys of the platform's
	// custody (repositories-and-proxy.md R-REPO-080, ADR-692): the kind of the keys and the rotation model. nil for a format that
	// signs no index. Every local and virtual repository of a declaring format gets its primary key in the transaction that creates it,
	// and a remote too where SigningKeys.Remotes says so.
	SigningKeys *SigningKeys
	// QueryCredential is the query parameter in which a client of the format has carried its credential where it could not tell the
	// registry takes a header (ovsx's token, formats/vsx.md Q-VSX-112, ADR-912); "" for none. The authentication stage refuses a request
	// below /api/<id>/ whose query names it with 401, before it reads any credential and before the route or the repository is known, so a
	// credential in a URL never authenticates and the client fails where its user sees it. A request a Bastion forwards and one on an
	// endpoint without anonymous requests are not refused (H-4685). Register refuses it of a format that is not served below /api/<id>/.
	QueryCredential string
}

// SigningKeys is what a format declares of its repositories' signing keys (R-REPO-080).
type SigningKeys struct {
	// Kind is the kind of the keys: how they are generated, imported, named and served (KeyKindOpenPGP, KeyKindRSA).
	Kind KeyKind
	// Rotation is how the format uses a next key (RotationCoSign, RotationAnnounce).
	Rotation KeyRotation
	// Remotes declares that the format's remote repositories have keys as its local ones do, because a remote signs what it renders
	// itself (formats/hex.md R-HEX-006, Q-HEX-4, ADR-835). false, the default: a remote passes its upstream's signatures through and
	// has no keys, and the custody answers not_applicable for it.
	Remotes bool
}

// KeyKind names a kind of signing key of the platform's custody (R-REPO-080).
type KeyKind string

// KeyKindOpenPGP is an OpenPGP key of internal/openpgp: generated as Ed25519 (algorithm 22), imported as Ed25519 or RSA of at least
// 3072 bits, served as an armoured certificate block.
const KeyKindOpenPGP KeyKind = "openpgp"

// KeyKindRSA is a raw RSA key as abuild makes it and apk reads it (formats/alpine.md R-APK-010): generated with 4096 bits, imported as a
// PEM PKCS#1 or PKCS#8 key of 2048 to 8192 bits, served as a PEM SubjectPublicKeyInfo under a key file name of its own.
const KeyKindRSA KeyKind = "rsa"

// KeyRotation names how a format uses the next key of a repository (R-REPO-080).
type KeyRotation string

const (
	// RotationCoSign: every index is signed by the primary and the next key (Debian, R-DEB-017).
	RotationCoSign KeyRotation = "co-sign"
	// RotationAnnounce: the next key is served beside the primary, the index is signed by the primary alone (RPM, R-RPM-008).
	RotationAnnounce KeyRotation = "announce"
)

// validateSigningKeys refuses a declaration of an unknown kind or rotation, one of a format none of whose repositories would hold a key
// (neither a local nor a virtual class, nor a remote one it declares Remotes for), and Remotes of a format without the class remote.
func validateSigningKeys(id ID, d Descriptor) error {
	sk := d.SigningKeys
	if sk == nil {
		return nil
	}
	switch {
	case sk.Kind != KeyKindOpenPGP && sk.Kind != KeyKindRSA:
		return fmt.Errorf("%q declares the signing key kind %q, which the custody does not know", id, sk.Kind)
	case sk.Rotation != RotationCoSign && sk.Rotation != RotationAnnounce:
		return fmt.Errorf("%q declares the key rotation %q, which is neither %q nor %q", id, sk.Rotation, RotationCoSign, RotationAnnounce)
	case sk.Remotes && !d.Supports(Remote):
		return fmt.Errorf("%q declares signing keys for its remote repositories but has no remote class", id)
	case !d.Supports(Local) && !d.Supports(Virtual) && !sk.Remotes:
		return fmt.Errorf("%q declares signing keys but has neither a local nor a virtual class", id)
	}
	return nil
}

// DownloadUnit is what a format declares one download from an upstream to be (R-OPS-049, R-OPS-053). A queue row's run, a mirror pass's
// version and the database task's run are one unit whatever the format; the declaration says what a client's fetches are.
type DownloadUnit uint8

const (
	// DownloadUnitUndeclared is the zero value: no declaration.
	DownloadUnitUndeclared DownloadUnit = iota
	// DownloadUnitFile: every file a client fetches is one download (a format whose files are not versions of a package).
	DownloadUnitFile
	// DownloadUnitVersion: the files of one version that one caller fetches at once are one download (npm's tarball, NuGet's package
	// with its symbols package, an Ansible archive, a Debian package's file, a Debian source package's .dsc with its tarballs).
	DownloadUnitVersion
	// DownloadUnitImage: the manifests, configs, layers and attestations of an image that one caller fetches by its name are one
	// download (OCI); its blobs name no tag, so the version is resolved after the begin.
	DownloadUnitImage
)

// ProbeRoute names one probe of a format (R-REPO-065): a route of [Format.Routes] that serves the class remote and the method of
// the request, GET or HEAD (a HEAD reaches the GET route of its path), with what the request names in words.
type ProbeRoute struct {
	Route  string
	Method string
	// What is the request in words: "the manifest of a tag", "a HEAD of the tarball".
	What string
	// File says that the request names one file of a version and not the version (ADR-552): its download is that file and the content
	// the file names (an OCI manifest's config and layers), named first among the probe's files, and leaves the version's other files
	// alone (a Hugging Face commit's other files, a provider's other platforms). False, a probe of the version: its download is the
	// version's whole content, what a download ahead of the version plans (VersionProbe, then ProbeContent). Kit check 28 holds both.
	File bool
}

// ItemsRestorer is the optional hook of a format that keeps state of its own for
// restored items: it runs in the transaction that restored them, with the writer
// and the port of the event (R-STOR-022). It is not part of [Format]: the restore
// from the trash does not exist yet, so the method could not be implemented as
// frozen (Q-ARCH-256). A format that has it implements the method; [CapabilitiesOf]
// finds it.
type ItemsRestorer interface {
	OnItemsRestored(ctx context.Context, tx Tx, e ItemsEvent) error
}

// SourceSpeller is the optional hook of a format whose items have more than one canonical spelling in a repository (OCI on a Docker Hub remote:
// `nginx` and `library/nginx` are one cached copy). SourceSpellings returns the other paths under which the item at p of a remote repository whose upstream is upstreamURL ("" for another class) is decided; a link
// whose source is that item (a cross-repository mount) must be allowed to read each of them as well as p, so that an exclusion written for either
// spelling holds for a link as it does for a read (Q-OCI-129). [CapabilitiesOf] finds it.
type SourceSpeller interface {
	SourceSpellings(upstreamURL string, p Path) []Path
}

// NameSpeller is the optional hook of a format whose package names have two spellings in a remote repository of some upstream (OCI on
// Docker Hub without a namespace prefix: `nginx` and `library/nginx` are one image, Q-OCI-279). NameSpellings returns the canonical spelling
// of a name and its other one, "" when it has none. Register derives the catalog's Spellings from it, which the repository model, the
// decision point and the registry's token service read: the package is decided and stored under its canonical spelling, and a pattern or a
// claim written for either spelling applies to it. [CapabilitiesOf] finds it.
type NameSpeller interface {
	NameSpellings(upstreamURL, name string) (canonical, other string)
}

// NameSpellingRewriter is the optional hook of a NameSpeller that states the other spelling as the rules a statement of the database
// applies (catalog.Rewrite, api-and-ui.md Q-API-489): the first rule whose pattern matches a name gives its other spelling in a remote
// repository whose upstream is upstreamURL, no rule matching is none; an empty list for an upstream that gives every name one
// spelling. Register derives the catalog's SpellingRewrite from it. A NameSpeller without it has the rows of a reader whose patterns
// meet a second spelling decided in Go. [CapabilitiesOf] finds it.
type NameSpellingRewriter interface {
	NameSpellingRewrite(upstreamURL string) []catalog.Rewrite
}

// DocumentRewriter is the optional hook of a format with package names that states PackageDocumentPath as the rules a statement of the
// database applies (catalog.Rewrite, api-and-ui.md Q-API-489): the first rule whose pattern matches a normalized name gives the path of
// its document, no rule matching is none (an empty list for a format whose packages have no document). Register derives the catalog's
// DocumentRewrite from it and the conformance kit holds it to PackageDocumentPath on the sample names (check 10). A format without it
// has the rows of a reader with path patterns decided in Go. [CapabilitiesOf] finds it.
type DocumentRewriter interface {
	PackageDocumentRewrite() []catalog.Rewrite
}

// StoredPather is the optional hook of a format whose clients ask a path that is not the path it stores (NuGet's
// "v3/flatcontainer/{id}/…" for "{id}/…", an OCI tag's "<name>/manifests/<tag>" for "<name>/_tags/<tag>"): StoredPath returns the
// stored path that a route of the format addresses at escaped, the repository-relative path as the client sends it, which is what
// Classify is asked about (R-REPO-003); the stored path is escaped as a request path is, since it is cleaned once before Classify reads
// it (a stored name that holds "%2F" comes back as "%252F"). ok is false for a path that addresses nothing stored (a service index, a
// listing, a search, a path of no route). The explanation of a virtual repository's resolution reads a client's path through it (repositories-and-proxy.md
// R-REPO-019), and the conformance kit classifies every route example through it (check 3). A format without it stores what its
// clients ask. The inverse is [DownloadPather]. [CapabilitiesOf] finds it.
type StoredPather interface {
	StoredPath(escaped string) (stored string, ok bool)
}

// RemovalLocker is the optional hook of a format whose writers take a lock of their own first (a package row): LockRemoval runs in the
// transaction of a removal, of a restore from the trash can and of a permanent removal from it, before the item store writes the rows of
// the files at paths, with the writer of the transaction, so that the act waits in the order a commit does (OCI: a manifest push takes the
// package row and then holds the rows of the layers it names). It decides nothing and removes nothing; [CapabilitiesOf] finds it (ADR-168).
type RemovalLocker interface {
	LockRemoval(ctx context.Context, tx Tx, w PackageWriter, repo RepoRef, paths []string) error
}

// PackagesLocker is the optional hook of a format whose writers take a row every publish into the repository or a part of it writes (a
// revision, a directory) after a package row: LockPackages takes the package rows the format's own hooks will take for the files at
// paths, in name order. The item store calls it once in the transaction of a copy, a move, a restore or a permanent removal from the
// trash can, per repository and before the first unit, so that an act of several packages holds all their rows before it writes the
// shared one (storage.md R-STOR-019). It decides nothing, takes nothing where the paths name one package, and leaves out a repository
// whose fill asks for the package row while it holds an item's. A package row it makes that no version uses is removed before the commit.
// [CapabilitiesOf] finds it.
type PackagesLocker interface {
	LockPackages(ctx context.Context, tx Tx, w PackageWriter, repo RepoRef, paths []string) error
}

// Capabilities are the optional behaviours of a format, found once, when the format
// registers (R-ARCH-025). A new behaviour is added to the contract as an optional
// interface and a field here; no existing format changes, and ContractVersion stays
// (Q-ARCH-256). The core asks the registry ([CapabilitiesFor]), never the format
// value, so a capability cannot be missed by a call site that forgot to look.
type Capabilities struct {
	// ItemsRestorer is the restore hook; nil for a format without one.
	ItemsRestorer ItemsRestorer
	// ItemsCopier writes the target's rows of a copied unit (R-STOR-019, ADR-480); nil for a format that takes no copy (Descriptor.NoCopy)
	// or keeps no rows.
	ItemsCopier ItemsCopier
	// VersionCopier names a version's closure for a copy (R-STOR-119, ADR-480); nil for a format whose version is the items of its row.
	VersionCopier VersionCopier
	// MoveKeeper names what a move leaves in the source because something there still names it (Q-STOR-778); nil for a format whose
	// versions share no item.
	MoveKeeper MoveKeeper
	// ItemLinker says how a format's files name each other to a backup's replay (Q-ARCH-1533); nil for a format whose files stand alone.
	ItemLinker ItemLinker
	// CopyFetcher names the files a copy out of a remote repository fetches through it first (Q-STOR-808); nil for a format whose
	// remotes' versions are whole once their row exists.
	CopyFetcher CopyFetcher
	// RemovalLocker takes the locks a format's writers take first, before a removal deletes item rows; nil for a format without one.
	RemovalLocker RemovalLocker
	// PackagesLocker takes the package rows of an act of several packages before its first unit; nil for a format whose writers take no
	// row of the whole repository after a package row.
	PackagesLocker PackagesLocker
	// Remote are the optional interfaces of the format's remote adapter (the fill
	// hook and the discovery document); the zero value for a format without them.
	Remote RemoteCaps
	// Vulnerability is the adapter that lets the core match the format's stored versions against advisories
	// (R-VULN-009, ADR-150); nil for a format without one, whose repositories are not_covered.
	Vulnerability VulnerabilityAdapter
	// RepositoryEcosystems names the several ecosystems of a format whose repositories are matched each in the ecosystem of its upstream
	// (R-VULN-009, ADR-714); nil for a format that matches every repository in its adapter's one ecosystem.
	RepositoryEcosystems RepositoryEcosystems
	// ImageScanned is the optional interface of a format whose content the image scanning reads (R-VULN-033).
	ImageScanned ImageScanned
	// ServeFacts names the rows the format's serve check decides on for a path, so that the item lookup of a download reads
	// them in its own statement (R-ARCH-027, Q-ARCH-291); nil for a format whose check reads nothing besides the item.
	ServeFacts ServeFactsKeyer
	// SourceSpeller names the other spellings of an item that a link's source is decided on (Q-OCI-129); nil for a format whose items have one.
	SourceSpeller SourceSpeller
	// NameSpeller names the canonical and the other spelling of a package name in a remote repository (Q-OCI-279); nil for a format
	// whose names have one.
	NameSpeller NameSpeller
	// NameSpellingRewriter states the other spelling of a name as rewrite rules (Q-API-489); nil for a format that states none.
	NameSpellingRewriter NameSpellingRewriter
	// DocumentRewriter states the path of a package's document as rewrite rules (Q-API-489); nil for a format that states none.
	DocumentRewriter DocumentRewriter
	// StoredPather reads a client's path as the path the format stores (R-REPO-019); nil for a format that stores what its clients ask.
	StoredPather StoredPather
	// ViewSizer reports the size of a version that is not the sum of its files (ADR-177); nil for a format whose versions are.
	ViewSizer ViewSizer
	// ViewEmbedder reads a file a version's package embeds for the screens (formats/nuget.md R-NUGET-038: an icon, a licence file); nil
	// for a format whose packages embed none.
	ViewEmbedder ViewEmbedder
	// ScreenPublisher names the client's publish routes an upload on the screen sends a package to (R-ANS-061, R-NUGET-006); nil for
	// a format whose packages are not uploaded on the screen.
	ScreenPublisher ScreenPublisher
	// DownloadPather names the path a client downloads a stored file at (formats/huggingface.md R-HF-005, ADR-543); nil for a format whose
	// clients download a file at its stored path.
	DownloadPather DownloadPather
	// RawDeployer turns a deploy through /files/ into the format's own publish (formats/npm.md R-NPM-036); nil for a format whose
	// repositories take nothing through /files/ (Q-ARCH-223).
	RawDeployer RawDeployer
	// ViewRanker ranks what the format's package search finds (R-ANS-057, ADR-287); nil for a format whose matches all rank 0.
	ViewRanker ViewRanker
	// ViewWikiFinder finds versions by their wiki text for the package search (R-API-029, R-AUTHZ-034); nil for a format whose search
	// reads no wiki.
	ViewWikiFinder ViewWikiFinder
	// ViewLatest names which stored version of a package is its latest (formats/huggingface.md R-HF-014, ADR-370); nil for a format whose
	// latest version is the last by the order of its versions.
	ViewLatest ViewLatestNamer
	// ViewHolderMarks marks the copy of a version one repository holds (formats/terraform.md Q-TF-109); nil for a format whose copies
	// carry no mark.
	ViewHolderMarks ViewHolderMarker
	// FileNames names a file its upstream names by a content address (formats/rubygems.md R-GEMS-024, R-UI-283), or a folder the format's
	// layout names by one (formats/conan.md R-CONAN-027); nil for a format that has neither.
	FileNames FileNamer
	// Scripts names the package files of a version whose scripts the host keeps (R-UI-221); nil for a format whose package files carry
	// none, or that does not read them.
	Scripts ScriptCarrier
	// ViewCurrent names the version of a package a remote's stored upstream index lists as current (formats/cran.md Q-CRAN-120); nil for a
	// format whose version list says no version is current.
	ViewCurrent ViewCurrenter
	// SignatureCoverage answers which signed documents name a stored file (signatures.md R-SIG-030); nil for a format whose signatures
	// cover the artifact itself.
	SignatureCoverage SignatureCoverage
	// SignaturePublishers reads the publisher statement of a detector's candidates from the format's own rows (signatures.md R-SIG-084,
	// ADR-445); nil for a format whose detector hands it, or that keeps none.
	SignaturePublishers SignaturePublishers
	// SignatureCarriers names the signature objects a committed blob is read with (an OCI signature manifest's layer, signatures.md
	// R-SIG-011); nil for a format that reads every signature from its object alone.
	SignatureCarriers SignatureCarriers
	// AttestationReferrer stores Quader's receipt attestation among an artifact's referrers on the format's own wire (signatures.md
	// R-SIG-054); nil for a format whose attestations the API alone serves.
	AttestationReferrer AttestationReferrer
	// Deprecations finds the stored versions that are deprecated (R-API-085); nil for a format whose versions never are.
	Deprecations DeprecationFinder
	// Deprecator sets and clears a deprecation in a local repository (R-API-085); nil for a format whose protocol carries none
	// that Quader sets.
	Deprecator Deprecator
	// Yanker yanks and unyanks a version in a local repository (R-API-085, Q-ARCH-1178); nil for a format whose versions are never
	// yanked.
	Yanker Yanker
	// VersionLine reads a version's major, minor and line for the cleanup rules (R-STOR-038, ADR-331); nil for a format whose versions
	// have no reliable major and minor order, which refuses the two conditions over it with [NoVersionLine].
	VersionLine VersionLiner
	// CleanupProtector names the versions a cleanup rule never removes beyond the core's protections (ADR-331); nil for a format that
	// protects none of its own.
	CleanupProtector CleanupProtector
	// VersionNamer names a version that is a hash by what a person knows it by, for a list without version rows (R-UI-283); nil for a
	// format whose versions name themselves.
	VersionNamer VersionNamer
	// ModuleLayout reads the layout a repository's setting names, by which the cleanup rules and the latest-version lookup identify
	// modules in a format without package names (formats/generic.md R-GENERIC-012, ADR-523); nil for a format whose repositories name
	// none.
	ModuleLayout ModuleLayouter
	// DependencyRanges reads a dependency's range as the format's client does (R-API-086, Q-API-490); nil for a format whose versions
	// name no dependencies on its own packages, which has no "Used by".
	DependencyRanges DependencyRanges
	// ReferenceReader reads the text by which another format's document names an artifact of the format (ADR-938); nil for a format no
	// document names.
	ReferenceReader ReferenceReader
	// PackagePrefixer cuts the prefixes of a repository's packages that the format's setup names ([SetupData.LocalPrefixes],
	// api-and-ui.md R-API-030); nil for a format whose setup names none.
	PackagePrefixer PackagePrefixer
	// SetupFacter reads what a repository's setup snippets depend on beyond its address ([SetupData.Facts], formats/rpm.md R-RPM-025,
	// ADR-707); nil for a format whose snippets depend on the address alone.
	SetupFacter SetupFacter
	// PathExposer says which stored paths an endpoint with rules does not expose (R-EP-014, Q-EP-119); nil for a format whose paths name
	// the whole version the rules decide.
	PathExposer PathExposer
}

// CapabilitiesOf reads the capabilities off a format. It is the one function of the
// module that asserts a value to an interface of this package (the architecture
// test allows no other), and [Register] and the conformance kit are its callers.
func CapabilitiesOf(f Format) Capabilities {
	var c Capabilities
	if r, ok := f.(ItemsRestorer); ok {
		c.ItemsRestorer = r
	}
	if l, ok := f.(RemovalLocker); ok {
		c.RemovalLocker = l
	}
	c.PackagesLocker, _ = f.(PackagesLocker)
	if cp, ok := f.(ItemsCopier); ok {
		c.ItemsCopier = cp
	}
	if vc, ok := f.(VersionCopier); ok {
		c.VersionCopier = vc
	}
	if mk, ok := f.(MoveKeeper); ok {
		c.MoveKeeper = mk
	}
	c.ItemLinker, _ = f.(ItemLinker)
	c.CopyFetcher, _ = f.(CopyFetcher)
	if v, ok := f.(VulnerabilityAdapter); ok {
		c.Vulnerability = v
	}
	c.RepositoryEcosystems, _ = f.(RepositoryEcosystems)
	if i, ok := f.(ImageScanned); ok {
		c.ImageScanned = i
	}
	if s, ok := f.(SourceSpeller); ok {
		c.SourceSpeller = s
	}
	if s, ok := f.(NameSpeller); ok {
		c.NameSpeller = s
	}
	if w, ok := f.(NameSpellingRewriter); ok {
		c.NameSpellingRewriter = w
	}
	if d, ok := f.(DocumentRewriter); ok {
		c.DocumentRewriter = d
	}
	c.StoredPather, _ = f.(StoredPather)
	if k, ok := f.(ServeFactsKeyer); ok {
		c.ServeFacts = k
	}
	if z, ok := f.(ViewSizer); ok {
		c.ViewSizer = z
	}
	if em, ok := f.(ViewEmbedder); ok {
		c.ViewEmbedder = em
	}
	if sp, ok := f.(ScreenPublisher); ok {
		c.ScreenPublisher = sp
	}
	c.DownloadPather, _ = f.(DownloadPather)
	if rd, ok := f.(RawDeployer); ok {
		c.RawDeployer = rd
	}
	if rk, ok := f.(ViewRanker); ok {
		c.ViewRanker = rk
	}
	c.ViewWikiFinder, _ = f.(ViewWikiFinder)
	if ln, ok := f.(ViewLatestNamer); ok {
		c.ViewLatest = ln
	}
	c.ViewHolderMarks, _ = f.(ViewHolderMarker)
	c.FileNames, _ = f.(FileNamer)
	c.Scripts, _ = f.(ScriptCarrier)
	c.ViewCurrent, _ = f.(ViewCurrenter)
	if sc, ok := f.(SignatureCoverage); ok {
		c.SignatureCoverage = sc
	}
	if sp, ok := f.(SignaturePublishers); ok {
		c.SignaturePublishers = sp
	}
	if sc, ok := f.(SignatureCarriers); ok {
		c.SignatureCarriers = sc
	}
	if ar, ok := f.(AttestationReferrer); ok {
		c.AttestationReferrer = ar
	}
	if df, ok := f.(DeprecationFinder); ok {
		c.Deprecations = df
	}
	if dp, ok := f.(Deprecator); ok {
		c.Deprecator = dp
	}
	if yk, ok := f.(Yanker); ok {
		c.Yanker = yk
	}
	if vl, ok := f.(VersionLiner); ok {
		c.VersionLine = vl
	}
	if cp, ok := f.(CleanupProtector); ok {
		c.CleanupProtector = cp
	}
	c.VersionNamer, _ = f.(VersionNamer)
	if ml, ok := f.(ModuleLayouter); ok {
		c.ModuleLayout = ml
	}
	if dr, ok := f.(DependencyRanges); ok {
		c.DependencyRanges = dr
	}
	if pp, ok := f.(PackagePrefixer); ok {
		c.PackagePrefixer = pp
	}
	c.ReferenceReader, _ = f.(ReferenceReader)
	c.SetupFacter, _ = f.(SetupFacter)
	c.PathExposer, _ = f.(PathExposer)
	if ra := f.Remote(); ra != nil {
		c.Remote.Discovery, _ = ra.(Discoverer)
		c.Remote.Fill, _ = ra.(FillInspector)
		if c.Remote.Fill != nil {
			c.Remote.FillStreams, _ = ra.(FillStreamer)
			c.Remote.FillStaged, _ = ra.(StagedFillInspector)
			c.Remote.FillUnlisted, _ = ra.(UnlistedFillInspector)
			c.Remote.FillLead, _ = ra.(LeadFillInspector)
			c.Remote.FillBinds, _ = ra.(FillBinder)
		}
		c.Remote.Mirror, _ = ra.(MirrorLister)
		c.Remote.Gate, _ = ra.(FactsGate)
		c.Remote.Digests, _ = ra.(DigestAddressed)
		c.Remote.Shared, _ = ra.(SharedContent)
		c.Remote.Auth, _ = ra.(Authenticator)
		c.Remote.Stood, _ = ra.(StoodChallengeReader)
		_, c.Remote.Signs = ra.(TokenSigner)
		c.Remote.Refusal, _ = ra.(RefusalReader)
		c.Remote.Exchange, _ = ra.(CredentialExchanger)
		c.Remote.Revalidate, _ = ra.(Revalidator)
		c.Remote.AppendOnly, _ = ra.(AppendOnlyDocuments)
		c.Remote.Redirects, _ = ra.(RedirectNamer)
		c.Remote.DocumentNamed, _ = ra.(DocumentNamedArtifacts)
		c.Remote.Names, _ = ra.(NameServer)
		c.Remote.NameIndexes, _ = ra.(NameIndexer)
		c.Remote.NameRenewals, _ = ra.(NameRenewer)
		c.Remote.Folder, _ = ra.(FolderDocument)
		c.Remote.Spellings, _ = ra.(DocumentSpeller)
		c.Remote.ShadowProbe, _ = ra.(ShadowProber)
		c.Remote.Signatures, _ = ra.(SignatureFetcher)
		c.Remote.SignatureTargets, _ = ra.(SignatureTargeter)
		c.Remote.Catalogue, _ = ra.(Catalogue)
		c.Remote.VersionProbe, _ = ra.(VersionProber)
		c.Remote.Index, _ = ra.(IndexReader)
		c.Remote.Hint, _ = ra.(ProbeHinter)
		c.Remote.ProbeNames, _ = ra.(ProbeNamer)
		c.Remote.ProbeSettings, _ = ra.(ProbePather)
		c.Remote.ProbeCandidates, _ = ra.(ProbeCandidates)
		c.Remote.Verify, _ = ra.(ProbeVerifier)
		c.Remote.SignatureFile, _ = ra.(ProbeSignatureFile)
		c.Remote.KeyFile, _ = ra.(ProbeKeyFile)
		c.Remote.Stages, _ = ra.(ProbeStager)
		c.Remote.Rows, _ = ra.(DocumentRowsDropper)
		c.Remote.Versions, _ = ra.(VersionLister)
		c.Remote.StoredDeletion, _ = ra.(StoredDeletion)
		c.Remote.Revisions, _ = ra.(RevisionDeletion)
		c.Remote.Refresh, _ = ra.(ViewRefresher)
	}
	return c
}

// formatRegistry holds the registered formats; the facts live in the catalog.
var formatRegistry = struct {
	mu   sync.RWMutex
	by   map[ID]Format
	caps map[ID]Capabilities
}{by: map[ID]Format{}, caps: map[ID]Capabilities{}}

// Register adds a format to the process catalog ([catalog.Default]) and to the
// registry of formats, and records its [Capabilities]. It panics, and the process exits, on a programming error
// (R-ARCH-010): a duplicate or reserved ID, a ContractVersion mismatch, a route
// set the ambiguity check refuses, a class without its adapter (or an adapter
// without its class), and every rule of [catalog.Registry.Register]. Formats are
// registered at compile time by internal/formats/all.
//
// The exposure facts of the catalog come from the format's [ExposureAdapter]: no
// adapter means the format is not exposable, and the adapter is the one source of
// its dimensions and its version syntax (C-13).
func Register(f Format) {
	d := f.Descriptor()
	if err := Validate(f); err != nil {
		panic(fmt.Sprintf("formats: %v", err))
	}
	formatRegistry.mu.Lock()
	defer formatRegistry.mu.Unlock()
	if _, dup := formatRegistry.by[d.ID]; dup {
		panic(fmt.Sprintf("formats: %q is registered twice", d.ID))
	}
	catalog.Default().Register(CatalogEntry(f))
	formatRegistry.by[d.ID] = f
	formatRegistry.caps[d.ID] = CapabilitiesOf(f)
}

// CapabilitiesFor returns the capabilities recorded when the format registered; the
// zero value for a format that is not registered.
func CapabilitiesFor(id ID) Capabilities {
	formatRegistry.mu.RLock()
	defer formatRegistry.mu.RUnlock()
	return formatRegistry.caps[id]
}

// CatalogEntry derives the catalog entry of a format: its facts, its name rule,
// the paths of its package documents, the test of a path pattern that names a
// path inside a package, and the exposure facts of its adapter.
func CatalogEntry(f Format) catalog.Entry {
	d := f.Descriptor()
	e := catalog.Entry{Facts: d.Facts, Names: d.Names, Fold: d.Fold, VersionCanon: d.VersionCanon, PropertyPrefix: d.PropertyPrefix, FileProperties: d.FileProperties}
	if v := f.View(); v != nil {
		e.VersionOrder = v
	}
	if d.PackageNames {
		e.DocumentPath = func(name string) (string, bool) {
			p, ok := f.PackageDocumentPath(name)
			return p.Path, ok && p.Path != ""
		}
		e.InPackage = func(pattern string) (string, bool) { return inPackage(f, d.LowerCasePaths, pattern) }
	}
	caps := CapabilitiesOf(f)
	if v := caps.Vulnerability; v != nil {
		e.Ecosystem, e.Ecosystems = v.Ecosystem(), []string{v.Ecosystem()}
		if r := caps.RepositoryEcosystems; r != nil {
			e.Ecosystems, e.RepositoryEcosystem = slices.Clone(r.Ecosystems()), r.RepositoryEcosystem
		}
	}
	if i := caps.ImageScanned; i != nil {
		e.ImageEcosystem = i.ImageEcosystem()
	}
	if sp := caps.NameSpeller; sp != nil {
		e.Spellings = sp.NameSpellings
		if w := caps.NameSpellingRewriter; w != nil {
			e.SpellingRewrite = w.NameSpellingRewrite
		}
	}
	if d := caps.DocumentRewriter; d != nil && d.PackageDocumentRewrite() != nil {
		e.DocumentRewrite = d.PackageDocumentRewrite()
	}
	e.Mirror = caps.Remote.Mirror != nil
	if h := caps.Remote.Hint; h != nil {
		e.Hint = h.ProbeHint
		if n := caps.Remote.ProbeNames; n != nil {
			e.ProbeFacts = n.ProbeFacts
		}
	}
	if s := caps.Remote.ProbeSettings; s != nil {
		e.SettingsProbePath = s.SettingsProbePath
	}
	if p := caps.Remote.ProbeCandidates; p != nil {
		e.ProbePaths = p.ProbePaths
	}
	if v := caps.Remote.Verify; v != nil {
		e.Verify, e.VerifyBodyBytes = v.ProbeVerify, v.ProbeBodyBytes()
		if sf := caps.Remote.SignatureFile; sf != nil {
			e.VerifySignatureSuffix = sf.ProbeSignatureSuffix()
		}
		if kf := caps.Remote.KeyFile; kf != nil {
			e.VerifyKeySuffix, e.VerifyWantsKey = kf.ProbeKeySuffix(), kf.ProbeWantsKey
		}
	}
	if st := caps.Remote.Stages; st != nil {
		e.Stages, e.StageBodyBytes, e.Stage = st.ProbeStages(), st.ProbeStageBytes(), st.ProbeStage
	}
	e.ClientDigest = slices.ContainsFunc(f.Routes(), func(r Route) bool { return r.ClientDigest.Checks })
	if x := f.Exposure(); x != nil {
		dim := x.Dimensions()
		e.Exposure = catalog.Exposure{
			Exposable: true, Packages: dim.Packages, Versions: dim.Versions, Tags: dim.Tags,
			Whole: maps.Clone(dim.Whole), Documents: dim.Documents, RepositoryPaths: dim.RepositoryPaths,
			VersionCanon: dim.VersionCanon,
		}
		if v := f.View(); dim.Versions && v != nil {
			e.Exposure.Versioning = versioning{x: x, v: v, canon: d.VersionCanon}
		}
	}
	return e
}

// validateEcosystems holds a format's several ecosystems to what the scanning keys them by (ADR-714): they belong to a vulnerability
// adapter, its Ecosystem is the first, and none is empty or named twice.
func validateEcosystems(id ID, c Capabilities) error {
	r := c.RepositoryEcosystems
	if r == nil {
		return nil
	}
	list := r.Ecosystems()
	switch {
	case c.Vulnerability == nil:
		return fmt.Errorf("%q names ecosystems per repository and has no vulnerability adapter", id)
	case len(list) == 0 || list[0] != c.Vulnerability.Ecosystem():
		return fmt.Errorf("%q: its ecosystems %q do not start with its adapter's ecosystem %q", id, list, c.Vulnerability.Ecosystem())
	}
	for i, e := range list {
		if e == "" || slices.Contains(list[:i], e) {
			return fmt.Errorf("%q: its ecosystems %q name one twice or an empty one", id, list)
		}
	}
	return nil
}

// validateProperties refuses a property prefix that does not end in a dot and a file property that is no key below it.
func validateProperties(id ID, d Descriptor) error {
	if d.PropertyPrefix != "" && !strings.HasSuffix(d.PropertyPrefix, ".") {
		return fmt.Errorf("%q: property prefix %q does not end in a dot", id, d.PropertyPrefix)
	}
	for _, k := range d.FileProperties {
		if d.PropertyPrefix == "" || !strings.HasPrefix(k, d.PropertyPrefix) || len(k) == len(d.PropertyPrefix) {
			return fmt.Errorf("%q: file property %q is no key below the format's property prefix %q", id, k, d.PropertyPrefix)
		}
	}
	return nil
}

// validateStored holds what a format states of its stored files to the hooks that answer for it.
func validateStored(id ID, d Descriptor, c Capabilities) error {
	if !d.StoredJournal && c.ItemLinker != nil {
		return fmt.Errorf("%q has an ItemLinker and no StoredJournal whose entries it would answer for (Q-ARCH-1533)", id)
	}
	if d.MarksUnread && (c.Remote.Fill == nil || d.PropertyPrefix == "") {
		return fmt.Errorf("%q declares MarksUnread and needs a FillInspector and a property prefix (Q-STOR-8750)", id)
	}
	return nil
}

// Validate runs the contract checks of Register on a format without registering
// it: the checks that need no registry. The conformance kit runs it too, so a
// format's own tests fail with the message the process would exit with.
func Validate(f Format) error {
	d := f.Descriptor()
	id := d.ID
	switch {
	case !qname.ValidFormat(string(id)):
		return fmt.Errorf("invalid or reserved format ID %q", id)
	case d.ContractVersion != ContractVersion:
		return fmt.Errorf("%q was written against contract version %d, this is %d", id, d.ContractVersion, ContractVersion)
	}
	if err := validateProperties(id, d); err != nil {
		return err
	}
	if err := validateSigningKeys(id, d); err != nil {
		return err
	}
	if err := validateEcosystems(id, CapabilitiesOf(f)); err != nil {
		return err
	}
	if d.QueryCredential != "" && (d.RegistryRoot || d.ServedAtFiles()) {
		return fmt.Errorf("%q declares the query credential %q but is not served below /api/%s/, where the authentication stage refuses it", id, d.QueryCredential, id)
	}
	if d.VerifyAnnouncedDigests != d.ChecksumAlwaysVerified {
		return fmt.Errorf("%q: VerifyAnnouncedDigests (%t) and Facts.ChecksumAlwaysVerified (%t) must agree", id, d.VerifyAnnouncedDigests, d.ChecksumAlwaysVerified)
	}
	if err := validateStored(id, d, CapabilitiesOf(f)); err != nil {
		return err
	}
	if d.DataPort != nil && d.DataPort.Kind() != reflect.Interface {
		return fmt.Errorf("%q: the data port %v is no interface type", id, d.DataPort)
	}
	for _, a := range d.NotifyAreas {
		if !slices.Contains(catalog.FormatAreas, a) {
			return fmt.Errorf("%q declares notification area %q, which a format may not raise (%s)", id, a, strings.Join(catalog.FormatAreas, ", "))
		}
	}
	if err := checkAdapter(id, "Remote", d.Supports(Remote), f.Remote() != nil); err != nil {
		return err
	}
	if d.Supports(Remote) && d.MaxDocumentBytes <= 0 {
		return fmt.Errorf("%q has the class remote and no MaxDocumentBytes, the most of an upstream's document it reads into memory (R-ARCH-028)", id)
	}
	if err := checkAdapter(id, "Virtual", d.Supports(Virtual), f.Virtual() != nil); err != nil {
		return err
	}
	if err := checkHandshakeParts(id, CapabilitiesOf(f).Remote); err != nil {
		return err
	}
	for _, p := range d.UpstreamPresets {
		// A preset's URL is compared with the stored, normalized URL of a repository (R-REPO-062): written any other way it would
		// never match one.
		if norm, why := repository.NormalizeUpstreamURL(p.URL); why != "" || norm != p.URL {
			return fmt.Errorf("%q: the URL %q of the upstream preset %q is not in the form R-REPO-024 stores (%s)", id, p.URL, p.ID, norm+why)
		}
		if err := checkDeliverOnly(d, p); err != nil {
			return err
		}
	}
	if d.ProbeChallengeReachable {
		// The upstream test reads a Bearer challenge of the probe resource as reachable: that is true only for a format whose upstream
		// is probed and answers the challenge by a token handshake the format implements (R-REPO-024, Q-REPO-280).
		if !d.Supports(Remote) || d.ProbePath == "" || CapabilitiesOf(f).Remote.Auth == nil {
			return fmt.Errorf("%q declares ProbeChallengeReachable and needs the class remote, a ProbePath and a remote adapter that implements Authenticator", id)
		}
	}
	for _, check := range []func(Format, Descriptor) error{checkExposure, checkNoPackageDocument, checkNameServer, checkSystemOnly, checkView, checkProbes, checkCopy, checkCatalogue, checkSignatures, checkDownloadUnit, checkBoundPaths, checkBoundRegistry} {
		if err := check(f, d); err != nil {
			return err
		}
	}
	switch {
	case repository.IsReservedMember(string(id)):
		return fmt.Errorf("%q is named like a member of the repository document, whose member for the format's settings it must be", id)
	case len(d.SettingsSchema) > 0 && !repository.HasFormatMember(string(id)):
		return fmt.Errorf("%q declares a settings schema and the repository document has no %q member for it", id, id)
	}
	return checkRoutes(f, d)
}

// checkDeliverOnly holds the sections a preset delivers to what a repository of the format stores as its rules (R-REPO-062): each compiles
// with the matcher of the delivery rules, starts with a literal segment, stands once and in the format's canonical form, all fit the most
// sections a repository holds, and a format whose rules decide a path delivers the file the preset's connection test asks.
func checkDeliverOnly(d Descriptor, p catalog.UpstreamPreset) error {
	if len(p.DeliverOnly) == 0 {
		return nil
	}
	if len(p.DeliverOnly) > rules.MaxSections {
		return fmt.Errorf("%q: the upstream preset %q delivers %d sections, more than the %d a repository holds", d.ID, p.ID, len(p.DeliverOnly), rules.MaxSections)
	}
	probe, seen := d.PackageNames, map[string]bool{}
	for _, pattern := range p.DeliverOnly {
		folded, ok := pattern, true
		if d.Names != nil {
			folded, ok = d.Names.Normalize(pattern)
		}
		match, err := repository.CompileSection(pattern, !d.PackageNames)
		first, _, _ := strings.Cut(pattern, "/")
		switch {
		case err != nil:
			return fmt.Errorf("%q: the upstream preset %q delivers the section %q: %w", d.ID, p.ID, pattern, err)
		case !ok || folded != pattern || seen[pattern]:
			return fmt.Errorf("%q: the upstream preset %q delivers the section %q twice or not in the format's canonical form", d.ID, p.ID, pattern)
		case strings.ContainsAny(first, `*?[\`):
			return fmt.Errorf("%q: the upstream preset %q delivers the section %q, whose first segment holds a wildcard", d.ID, p.ID, pattern)
		}
		seen[pattern] = true
		probe = probe || match(d.ProbePathFor(p.URL))
	}
	if !probe {
		return fmt.Errorf("%q: the connection test of the upstream preset %q asks %q, which none of its sections delivers", d.ID, p.ID, d.ProbePathFor(p.URL))
	}
	return nil
}

// checkExposure holds an exposure adapter's dimensions to the format: package names for a rule that narrows by package, version or
// tag, a view adapter for one that narrows versions, and the classes it exposes whole (checkWhole).
func checkExposure(f Format, d Descriptor) error {
	x := f.Exposure()
	if x == nil {
		return nil
	}
	dim := x.Dimensions()
	switch {
	case (dim.Packages || dim.Versions || dim.Tags) && !d.PackageNames:
		return fmt.Errorf("%q narrows exposure by package, version or tag and has no package names", d.ID)
	case dim.Versions && f.View() == nil:
		// Which version is a pre-release is the view adapter's answer (Q-API-433): rules that narrow versions need it.
		return fmt.Errorf("%q narrows exposure by version and has no view adapter that says which version is a pre-release", d.ID)
	}
	return checkWhole(d.ID, d, dim.Whole)
}

// checkWhole holds the classes an endpoint exposes whole to what the rule refusal names (Q-EP-115): a class the format supports, with
// the reason a manager reads.
func checkWhole(id ID, d Descriptor, whole map[Class]string) error {
	for _, c := range slices.Sorted(maps.Keys(whole)) {
		switch {
		case !d.Supports(c):
			return fmt.Errorf("%q exposes the class %q whole and does not support it", id, c)
		case strings.TrimSpace(whole[c]) == "":
			return fmt.Errorf("%q exposes the class %q whole and gives no reason", id, c)
		}
	}
	return nil
}

// checkSystemOnly refuses an upload route of a system-only format (R-CLAMAV-001, ADR-225): only the product writes its repository.
func checkSystemOnly(f Format, d Descriptor) error {
	if !d.SystemOnly {
		return nil
	}
	for _, r := range f.Routes() {
		if r.Kind == Upload {
			return fmt.Errorf("%q is system only and has the upload route %q: only the product writes its repository", d.ID, r.Name)
		}
	}
	return nil
}

// checkView holds a format with a package view to what the view rests on: package names, the identity of a package, and the rule of
// what a fetch of a version is, by which the screens count its downloads (R-API-079). A format without a view has no version line and
// no dependencies.
func checkView(f Format, d Descriptor) error {
	if f.View() == nil {
		// The cleanup rules order a version line by the view adapter's Compare (ADR-331): a format whose versions nothing orders has none.
		if CapabilitiesOf(f).VersionLine != nil {
			return fmt.Errorf("%q reads a version line and has no package view that orders its versions", d.ID)
		}
		// "Used by" stands on a version's page (R-API-086): a format without one has no version a range could hold.
		if CapabilitiesOf(f).DependencyRanges != nil {
			return fmt.Errorf("%q reads dependency ranges and has no package view whose versions they could hold", d.ID)
		}
		// A flag of a version's data is stored with its version row and read by the lists (Q-ARCH-1507): a format without a view has none.
		if d.PrereleaseFlag != "" {
			return fmt.Errorf("%q flags pre-releases by its data and has no package view that lists its versions", d.ID)
		}
		return nil
	}
	if !d.PackageNames {
		return fmt.Errorf("%q has a package view and no package names", d.ID)
	}
	// A module layout gives modules to a format without package names (R-GENERIC-012, ADR-523): a format with a view has its versions.
	if CapabilitiesOf(f).ModuleLayout != nil {
		return fmt.Errorf("%q has a package view and reads modules by a layout", d.ID)
	}
	if d.VersionFetch == FetchUndeclared || d.VersionFetch > FetchLeadName {
		return fmt.Errorf("%q has a package view and declares no VersionFetch", d.ID)
	}
	return nil
}

// checkBoundPaths holds each bound path a format declares (catalog.Facts.BoundPaths, endpoints.md R-EP-006, Q-EP-102) to a GET
// route of the format whose template is the path: the dispatcher serves the path on a bound host through that route, with the
// path as its rest, so a declared path no route serves, or one a route with wildcards would take, is refused.
func checkBoundPaths(f Format, d Descriptor) error {
	for _, p := range d.BoundPaths {
		r, _, err := f.Match(http.MethodGet, strings.TrimPrefix(p, "/"))
		if err != nil || r == nil || r.Template != p {
			return fmt.Errorf("%q declares the bound path %q and has no GET route whose template is that path (Q-EP-102)", d.ID, p)
		}
	}
	return nil
}

// checkBoundRegistry holds a format that declares catalog.Facts.BoundRegistry (endpoints.md R-EP-022, Q-EP-108) to a GET route below
// "v2/" of its protocol base path: on a host bound to one of its repositories the dispatcher serves "/v2/<rest>" through the format's
// route of "v2/<rest>", so a format without one would have declared a /v2/ it does not serve.
func checkBoundRegistry(f Format, d Descriptor) error {
	if !d.BoundRegistry {
		return nil
	}
	for _, r := range f.Routes() {
		if r.Method == http.MethodGet && IsBoundRegistryRoute(&r) {
			return nil
		}
	}
	return fmt.Errorf("%q declares BoundRegistry and has no GET route below v2/ (R-EP-022)", d.ID)
}

// IsBoundRegistryRoute reports whether a route lies below "v2/" of its format's protocol base path: one the dispatcher serves below
// "/v2/" on a host bound to a repository of a format that declares catalog.Facts.BoundRegistry (R-EP-022).
func IsBoundRegistryRoute(r *Route) bool {
	return strings.HasPrefix("/"+strings.TrimPrefix(r.Template, "/"), "/v2/")
}

// checkDownloadUnit holds a format with the class remote to a declaration of its download unit (R-OPS-053), and a format without the
// class to none.
func checkDownloadUnit(_ Format, d Descriptor) error {
	switch {
	case d.DownloadUnit > DownloadUnitImage:
		return fmt.Errorf("%q declares an unknown DownloadUnit %d", d.ID, d.DownloadUnit)
	case d.Supports(Remote) && d.DownloadUnit == DownloadUnitUndeclared:
		return fmt.Errorf("%q has the class remote and declares no DownloadUnit", d.ID)
	case !d.Supports(Remote) && d.DownloadUnit != DownloadUnitUndeclared:
		return fmt.Errorf("%q declares a DownloadUnit and has no class remote", d.ID)
	}
	return nil
}

// checkCopy holds a format with package names and the class local to its copier or its reason for having none (R-STOR-019, Q-STOR-741,
// ADR-480), as checkProbes holds a remote to its probes, and refuses a copier beside a reason. A rename is the closure's to name
// (Q-STOR-771), and so is what a move keeps of it (Q-STOR-778).
func checkCopy(f Format, d Descriptor) error {
	caps := CapabilitiesOf(f)
	switch {
	case d.CopyRenames && caps.VersionCopier == nil:
		return fmt.Errorf("%q states CopyRenames and has no VersionCopier to name a renamed version's closure (Q-STOR-771)", d.ID)
	case d.PackageNames && d.Supports(Local) && caps.ItemsCopier == nil && d.NoCopy == "":
		return fmt.Errorf("%q has package names and the class local and declares neither an ItemsCopier nor why it has none (NoCopy)", d.ID)
	case caps.ItemsCopier != nil && d.NoCopy != "":
		return fmt.Errorf("%q has an ItemsCopier and a reason it takes no copy", d.ID)
	case caps.MoveKeeper != nil && caps.VersionCopier == nil:
		return fmt.Errorf("%q has a MoveKeeper and no VersionCopier whose closure it would keep part of (Q-STOR-778)", d.ID)
	}
	return nil
}

// checkProbes holds a format with the class remote to a declaration of its probes (R-REPO-065): each names a route that serves the
// class remote with GET or HEAD, once; a format without any says why. A format without the class declares no probe.
func checkProbes(f Format, d Descriptor) error {
	if !d.Supports(Remote) {
		if len(d.Probes) > 0 {
			return fmt.Errorf("%q declares probes and has no class remote", d.ID)
		}
		return nil
	}
	switch {
	case len(d.Probes) == 0 && d.NoProbe == "":
		return fmt.Errorf("%q has the class remote and declares neither its probes nor why it has none (NoProbe)", d.ID)
	case len(d.Probes) > 0 && d.NoProbe != "":
		return fmt.Errorf("%q declares probes and a reason it has none", d.ID)
	}
	routes := map[string]Route{}
	for _, r := range f.Routes() {
		routes[r.Name] = r
	}
	seen := map[string]bool{}
	for _, p := range d.Probes {
		r, ok := routes[p.Route]
		switch {
		case !ok:
			return fmt.Errorf("%q declares a probe on route %q, which it does not have", d.ID, p.Route)
		case p.Method != http.MethodGet && p.Method != http.MethodHead:
			return fmt.Errorf("%q declares a probe on route %q with method %q, not GET or HEAD", d.ID, p.Route, p.Method)
		case r.Method != http.MethodGet:
			return fmt.Errorf("%q declares a probe on route %q, whose method is %s", d.ID, p.Route, r.Method)
		case r.Constant != nil:
			return fmt.Errorf("%q declares a probe on route %q, whose constant answer never reaches an upstream (Q-ARCH-1500)", d.ID, p.Route)
		case len(r.Classes) > 0 && !slices.Contains(r.Classes, Remote) && !slices.Contains(r.Classes, Virtual):
			return fmt.Errorf("%q declares a probe on route %q, which serves neither the class remote nor the class virtual", d.ID, p.Route)
		case p.What == "":
			return fmt.Errorf("%q declares a probe on route %q without saying what it names", d.ID, p.Route)
		case seen[p.Route+" "+p.Method]:
			return fmt.Errorf("%q declares the probe %s %s twice", d.ID, p.Method, p.Route)
		}
		seen[p.Route+" "+p.Method] = true
	}
	return nil
}

// checkSignatures holds every format to a declaration of its signatures (signatures.md R-SIG-022, Q-SIG-43): an adapter, and a
// declaration that says either why the format has none or every field of each kind it knows, with roles and schemes of R-SIG-001.
func checkSignatures(f Format, d Descriptor) error {
	sa := f.Signatures()
	if sa == nil {
		return fmt.Errorf("%q declares no signatures: Signatures() returns nil (R-SIG-022)", d.ID)
	}
	decl := sa.Declaration()
	switch {
	case decl.None == "" && len(decl.Kinds) == 0:
		return fmt.Errorf("%q declares neither the kinds of its signatures nor why it has none", d.ID)
	case decl.None != "" && len(decl.Kinds) > 0:
		return fmt.Errorf("%q declares kinds of signatures and a reason it has none", d.ID)
	case (decl.Attests == "") == (decl.AttestsNone == ""):
		return fmt.Errorf("%q declares neither or both of what Quader attests and why it attests nothing (R-SIG-044)", d.ID)
	}
	seen := map[string]bool{}
	for _, k := range decl.Kinds {
		switch {
		case k.Name == "" || k.Location == "" || k.Covers == "" || k.Client == "" || len(k.Schemes) == 0:
			return fmt.Errorf("%q declares the signature kind %q without its name, schemes, location, coverage or client", d.ID, k.Name)
		case !SignatureRoleValid(k.Role):
			return fmt.Errorf("%q declares the signature kind %q with the role %q", d.ID, k.Name, k.Role)
		case seen[k.Name]:
			return fmt.Errorf("%q declares the signature kind %q twice", d.ID, k.Name)
		}
		seen[k.Name] = true
		for _, s := range k.Schemes {
			if !SignatureSchemeValid(s) {
				return fmt.Errorf("%q declares the signature kind %q with the scheme %q", d.ID, k.Name, s)
			}
		}
	}
	return nil
}

// checkHandshakeParts refuses an optional interface of a handshake on a remote adapter without the handshake: the engine never asks it.
func checkHandshakeParts(id ID, caps RemoteCaps) error {
	if caps.Auth != nil {
		return nil
	}
	if caps.Signs {
		return fmt.Errorf("%q implements TokenSigner on its remote adapter without an Authenticator", id)
	}
	if caps.Stood != nil {
		// The reading of a stood 401 belongs to a handshake: without an Authenticator the engine never asks it (Q-OCI-127).
		return fmt.Errorf("%q implements StoodChallengeReader on its remote adapter without an Authenticator", id)
	}
	return nil
}

func checkAdapter(id ID, class string, listed, present bool) error {
	switch {
	case listed && !present:
		return fmt.Errorf("%q lists class %s and %s() returns nil", id, strings.ToLower(class), class)
	case !listed && present:
		return fmt.Errorf("%q returns a %s adapter and does not list class %s", id, strings.ToLower(class), strings.ToLower(class))
	}
	return nil
}

// checkRoutes is the ambiguity check of R-ARCH-010 (kit check 1) and the rules
// that make a route table servable.
// routeChecks are the checks of one route that checkRoutes runs in order, each on its own declaration.
var routeChecks = []func(Descriptor, *Route) error{checkDownloadGrant, checkUploadGrant, checkUploadStep, checkFilesRoute, checkConstant, checkCoarseCheckExceptions, checkContentAsDocument}

func checkRoutes(f Format, d Descriptor) error {
	routes := f.Routes()
	if len(routes) == 0 {
		return nil
	}
	if want := routesBasePath(d); d.ProtocolBasePath != want {
		return fmt.Errorf("%q has routes and protocol base path %q, not %q", d.ID, d.ProtocolBasePath, want)
	}
	names := map[string]bool{}
	for i := range routes {
		r := &routes[i]
		switch {
		case r.Name == "":
			return fmt.Errorf("%q: route %d has no name", d.ID, i)
		case names[r.Name]:
			return fmt.Errorf("%q: route name %q is used twice", d.ID, r.Name)
		case !slices.Contains([]string{http.MethodGet, http.MethodPut, http.MethodPost, http.MethodDelete, http.MethodPatch}, r.Method):
			return fmt.Errorf("%q: route %q has method %q", d.ID, r.Name, r.Method)
		case r.Template == "":
			return fmt.Errorf("%q: route %q has no template", d.ID, r.Name)
		case r.Handler == nil && r.Constant == nil:
			return fmt.Errorf("%q: route %q has no handler", d.ID, r.Name)
		case !r.Kind.Valid():
			return fmt.Errorf("%q: route %q has no kind", d.ID, r.Name)
		case r.Action == "":
			return fmt.Errorf("%q: route %q has no action", d.ID, r.Name)
		case len(r.Examples) == 0:
			return fmt.Errorf("%q: route %q has no example", d.ID, r.Name)
		case !r.AuthScheme.Valid():
			return fmt.Errorf("%q: route %q declares the unknown authorization scheme %q", d.ID, r.Name, r.AuthScheme)
		}
		if err := checkClientDigest(d.ID, r); err != nil {
			return err
		}
		for _, check := range routeChecks {
			if err := check(d, r); err != nil {
				return err
			}
		}
		names[r.Name] = true
		for _, c := range r.Classes {
			if !d.Supports(c) {
				return fmt.Errorf("%q: route %q serves class %q, which the format does not support", d.ID, r.Name, c)
			}
		}
	}
	for i := range routes {
		r := &routes[i]
		for _, ex := range r.Examples {
			if _, err := repository.CleanPath(ex); err != nil {
				return fmt.Errorf("%q: example %q of route %q is no clean path", d.ID, ex, r.Name)
			}
			// Clients never upload derived metadata (R-ARCH-012): what quader renders is
			// changed by a write to the rows it renders from, which is an Admin route.
			if r.Kind == Upload && f.Classify(Path{Path: ex}).Kind == PathComputed {
				return fmt.Errorf("%q: upload route %q accepts a write to %q, which Classify marks computed", d.ID, r.Name, ex)
			}
			for j := range routes {
				o := &routes[j]
				if o.Method != r.Method || !classesOverlap(r, o) {
					continue
				}
				_, ok := o.matcher()(ex)
				switch {
				case i == j && !ok:
					return fmt.Errorf("%q: route %q does not match its own example %q", d.ID, r.Name, ex)
				case i != j && ok:
					return fmt.Errorf("%q: example %q of route %q is also matched by route %q (ambiguous routes)", d.ID, ex, r.Name, o.Name)
				}
			}
		}
	}
	return nil
}

// checkCoarseCheckExceptions holds the two kinds of route the dispatcher's coarse check lets through to what they may serve: an identity
// route skips the check, so it serves no content and writes nothing of the repository (ADR-334); a route that answers an anonymous caller
// sees only a refusal for want of a credential, so it is a computed read whose handler decides the document itself (ADR-550), and it is a
// bound path of the format, the only place the dispatcher lets that caller through (Q-ARCH-1602).
func checkCoarseCheckExceptions(d Descriptor, r *Route) error {
	if r.Identity && (r.Action != ActionRead || r.Kind != Volatile) {
		return fmt.Errorf("%q: identity route %q must have the action read and the kind volatile: it skips the coarse check, so it serves no content and writes nothing of the repository (ADR-334)", d.ID, r.Name)
	}
	if r.AnswersAnonymous && (r.Method != http.MethodGet || r.Action != ActionRead || r.Kind != Computed) {
		return fmt.Errorf("%q: route %q answers an anonymous caller past the coarse check and must be a GET of the kind computed with the action read: its handler decides the document itself (ADR-550)", d.ID, r.Name)
	}
	if r.AnswersAnonymous && !slices.Contains(d.BoundPaths, r.Template) {
		return fmt.Errorf("%q: route %q answers an anonymous caller and its template %q is none of the format's bound paths: below /api/<id>/ the answer would tell which repositories exist (Q-ARCH-1602)", d.ID, r.Name, r.Template)
	}
	return nil
}

// checkConstant holds a route that declares a constant answer (Route.Constant, Q-ARCH-1500, ADR-907) to one fixed path whose answer
// names nothing: the dispatcher answers it before the decision and before the repository is looked up, and the authentication stage
// reads no credential of it, so nothing of the route may depend on the request or on a repository. A GET of the kind Computed with the
// action read, below /api/<id>/ (the prefix where the stage and the dispatcher share the match); a literal Template that is its one
// example, matched by the template alone; every class; no handler and no other declaration; a content type and a body of at most
// MaxConstantBody bytes, or a page of the web interface. That the fields are constant expressions is archtest's check
// (CheckConstantAnswers).
func checkConstant(d Descriptor, r *Route) error {
	if r.Constant == nil {
		return nil
	}
	fail := func(why string) error {
		return fmt.Errorf("%q: route %q declares a constant answer and %s (Q-ARCH-1500)", d.ID, r.Name, why)
	}
	literal := strings.TrimPrefix(r.Template, "/")
	switch {
	case r.Method != http.MethodGet || r.Kind != Computed || r.Action != ActionRead:
		return fail("is no GET of the kind computed with the action read")
	case d.RegistryRoot || d.ServedAtFiles() || IsBoundRegistryRoute(r):
		return fail("is not below /api/<id>/, where the authentication stage and the dispatcher share the match")
	case strings.ContainsAny(literal, "{}%") || literal == "":
		return fail("has a template that is no literal path: a placeholder or an escape would let a caller widen it")
	case len(r.Examples) != 1 || r.Examples[0] != literal:
		return fail("must have its literal path as its one example")
	case r.Match != nil || r.PackageParam != "":
		return fail("has a matcher or a package parameter: its path is the literal template and names no package")
	case len(r.Classes) != 0:
		return fail("names classes: it is answered before the repository, and so its class, is known")
	case r.Handler != nil:
		return fail("has a handler: the core writes the answer")
	case r.APIKey || r.AuthScheme != AuthSchemeNone || r.HubTokenSpelling || r.DownloadGrant || r.RegistryTokenGrant ||
		r.DownloadGrantTTL != 0 || r.XetToken || r.UploadGrant || r.UploadStep:
		return fail("declares a credential or a grant, which the authentication stage never reads on it")
	case r.Identity || r.AnswersAnonymous || r.Wiki || r.ClientDigest.Checks || r.ContentAsDocument.Declared():
		return fail("declares a decision of its own, which it never reaches")
	}
	if why := constantFault(r.Constant); why != "" {
		return fail(why)
	}
	return nil
}

// constantPage is the address of a screen below the web interface's locale: segments of lower-case letters, digits and hyphens, so a
// constant names a screen and neither another host nor a query.
var constantPage = regexp.MustCompile(`^[a-z0-9-]+(/[a-z0-9-]+)*$`)

// constantFault says what is wrong with the answer itself, "" for nothing: it is a page of the web interface or a body with its type.
func constantFault(c *ConstantAnswer) string {
	if c.Page != "" {
		switch {
		case c.Body != "" || c.ContentType != "":
			return "names a page and a body: it is one of the two"
		case !constantPage.MatchString(c.Page):
			return "names the page " + strconv.Quote(c.Page) + ", which is no address of a screen (segments of a-z, 0-9 and -)"
		}
		return ""
	}
	switch {
	case strings.TrimSpace(c.ContentType) == "":
		return "has no content type"
	case len(c.Body) > MaxConstantBody:
		return fmt.Sprintf("has a body of %d bytes, more than %d", len(c.Body), MaxConstantBody)
	}
	if _, _, err := mime.ParseMediaType(c.ContentType); err != nil {
		return "has the content type " + strconv.Quote(c.ContentType) + ", which is no media type"
	}
	return ""
}

// routesBasePath is the protocol base path a format with routes has: /api/<id>/{project}/{key}/, the registry root's for the format
// that declares it, and /files/ itself for a format served there.
func routesBasePath(d Descriptor) string {
	switch {
	case d.RegistryRoot:
		return catalog.RegistryRootBasePath
	case d.ServedAtFiles():
		return catalog.FilesBasePath
	}
	return "/api/" + string(d.ID) + "/{project}/{key}/"
}

// checkFilesRoute holds a route of a format whose protocol is /files/ (catalog.Facts.ServedAtFiles) to what the raw handler hands
// over (architecture.md Q-ARCH-1172, ADR-410): a file's GET or HEAD of a remote or virtual repository. A route of another method or of
// the class local would never be reached, since /files/ serves those itself; a credential or a grant the route declares would never be
// read, since the authentication stage reads them from the dispatcher's match below /api/<id>/, which such a format has none of.
func checkFilesRoute(d Descriptor, r *Route) error {
	if !d.ServedAtFiles() {
		return nil
	}
	switch {
	case r.Method != http.MethodGet:
		return fmt.Errorf("%q: route %q has the method %s; a format whose protocol is /files/ is handed only a file's GET and HEAD (Q-ARCH-1172)", d.ID, r.Name, r.Method)
	case len(r.Classes) == 0 || slices.Contains(r.Classes, Local):
		return fmt.Errorf("%q: route %q serves the class local; a format whose protocol is /files/ is handed only the reads of its remote and virtual repositories (Q-ARCH-1172)", d.ID, r.Name)
	case r.APIKey || r.AuthScheme != AuthSchemeNone || r.HubTokenSpelling || r.DownloadGrant || r.UploadGrant || r.XetToken || r.Identity:
		return fmt.Errorf("%q: route %q declares a credential, a grant or an identity, which the authentication stage reads only below /api/<id>/, a prefix a format whose protocol is /files/ has none of (Q-ARCH-1172)", d.ID, r.Name)
	}
	return nil
}

// checkClientDigest refuses a declaration that the clients of a route check a digest (R-STOR-071, ADR-243) where the serve point could
// never hand the download to a link, a route that is no GET of the kind Download, and a declaration that does not say what the clients
// compare against and what shows it: a declaration is a reviewed act with its evidence, never a default.
func checkClientDigest(id ID, r *Route) error {
	cd := r.ClientDigest
	switch {
	case !cd.Checks:
		return nil
	case r.Kind != Download || r.Method != http.MethodGet:
		return fmt.Errorf("%q: route %q (%s %s) declares that its clients check a digest, which only a GET of the kind download can (R-STOR-071)", id, r.Name, r.Method, r.Kind)
	case strings.TrimSpace(cd.Against) == "" || strings.TrimSpace(cd.Evidence) == "":
		return fmt.Errorf("%q: route %q declares that its clients check a digest without saying what they compare against and the evidence that shows it (R-STOR-071)", id, r.Name)
	}
	return nil
}

// MaxDownloadGrantTTL is the longest life a route may give its grants (Route.DownloadGrantTTL, endpoints.md R-EP-023, Q-EP-110).
const MaxDownloadGrantTTL = 24 * time.Hour

// checkDownloadGrant refuses a declaration of the download grant (R-EP-021, ADR-340) on a route that is no GET of the kind Download or
// Computed - a grant reads, and only what a client fetches without its credential - and in a format of the registry root, whose
// clients send their registry token with every request. The grant of a registry token's request and a route's own life (R-EP-023)
// need the grant; the first only where a registry token arrives, a route of a format that declares BoundRegistry below v2/, and the
// life at most [MaxDownloadGrantTTL].
func checkDownloadGrant(d Descriptor, r *Route) error {
	if r.XetToken {
		return checkXetToken(d, r)
	}
	switch {
	case !r.DownloadGrant && (r.RegistryTokenGrant || r.DownloadGrantTTL != 0):
		return fmt.Errorf("%q: route %q gives a registry token's request a grant or its grants a life without declaring the download grant (R-EP-023)", d.ID, r.Name)
	case !r.DownloadGrant:
		return nil
	case r.Method != http.MethodGet || (r.Kind != Download && r.Kind != Computed):
		return fmt.Errorf("%q: route %q (%s %s) declares the download grant, which only a GET of the kind download or computed can (R-EP-021)", d.ID, r.Name, r.Method, r.Kind)
	case d.RegistryRoot:
		return fmt.Errorf("%q: route %q declares the download grant in a format of the registry root (R-EP-021, R-EP-023)", d.ID, r.Name)
	case r.DownloadGrantTTL < 0 || r.DownloadGrantTTL > MaxDownloadGrantTTL:
		return fmt.Errorf("%q: route %q gives its grants a life of %s, which is not between 0 and %s (R-EP-023)", d.ID, r.Name, r.DownloadGrantTTL, MaxDownloadGrantTTL)
	case r.RegistryTokenGrant && (!d.BoundRegistry || !IsBoundRegistryRoute(r)):
		return fmt.Errorf("%q: route %q gives a registry token's request a grant, but no registry token reaches it: only a route below v2/ of a format that declares BoundRegistry is served below /v2/ (R-EP-023)", d.ID, r.Name)
	}
	return nil
}

// checkXetToken refuses a declaration of the Xet token (formats/huggingface.md R-HF-029, ADR-486) on a route that is no GET or POST and
// in a format of the registry root, whose routes below /v2/ take every other registry token. Such a route may declare
// RegistryTokenGrant and a grant's life without the download grant, since its answers mint the grants of other routes' links; a
// download grant it takes itself is held to the rules of every other route.
func checkXetToken(d Descriptor, r *Route) error {
	switch {
	case r.Method != http.MethodGet && r.Method != http.MethodPost:
		return fmt.Errorf("%q: route %q (%s) declares the Xet token, which only a GET or a POST takes (ADR-486)", d.ID, r.Name, r.Method)
	case d.RegistryRoot:
		return fmt.Errorf("%q: route %q declares the Xet token in a format of the registry root (ADR-486)", d.ID, r.Name)
	case r.DownloadGrantTTL < 0 || r.DownloadGrantTTL > MaxDownloadGrantTTL:
		return fmt.Errorf("%q: route %q gives its grants a life of %s, which is not between 0 and %s (R-EP-023)", d.ID, r.Name, r.DownloadGrantTTL, MaxDownloadGrantTTL)
	case r.DownloadGrantTTL != 0 && !r.RegistryTokenGrant && !r.DownloadGrant:
		return fmt.Errorf("%q: route %q gives grants a life without minting or taking any (R-EP-023)", d.ID, r.Name)
	case r.DownloadGrant && (r.Method != http.MethodGet || (r.Kind != Download && r.Kind != Computed && r.Kind != Volatile)):
		return fmt.Errorf("%q: route %q (%s %s) declares the download grant, which only a GET of the kind download, computed or volatile can (R-EP-021, ADR-486)", d.ID, r.Name, r.Method, r.Kind)
	}
	return nil
}

// checkUploadGrant refuses a declaration of the upload grant (ADR-486) on a route that is no PUT or POST of the kind Upload - the grant
// writes, and only what a client sends without its credential - beside the download grant, and in a format of the registry root, whose
// clients send their registry token with every request.
func checkUploadGrant(d Descriptor, r *Route) error {
	switch {
	case !r.UploadGrant:
		return nil
	case (r.Method != http.MethodPut && r.Method != http.MethodPost) || r.Kind != Upload:
		return fmt.Errorf("%q: route %q (%s %s) declares the upload grant, which only a PUT or POST of the kind upload can (ADR-486)", d.ID, r.Name, r.Method, r.Kind)
	case r.DownloadGrant:
		return fmt.Errorf("%q: route %q declares the upload grant and the download grant (ADR-486)", d.ID, r.Name)
	case d.RegistryRoot:
		return fmt.Errorf("%q: route %q declares the upload grant in a format of the registry root (ADR-486)", d.ID, r.Name)
	}
	return nil
}

// checkUploadStep holds the mark of an upload's step (Route.UploadStep, usage-and-limits.md Q-LIM-34980) to a route that can be one: a
// PUT, POST, PATCH or DELETE of the kind Upload with the action deploy. A delete or a change of rows is an act of its own, and a safe method
// is in no class. Kit check 9 refuses the mark on a route that changes package rows.
func checkUploadStep(d Descriptor, r *Route) error {
	writes := slices.Contains([]string{http.MethodPut, http.MethodPost, http.MethodPatch, http.MethodDelete}, r.Method)
	if !r.UploadStep || (writes && r.Kind == Upload && r.Action == ActionDeploy) {
		return nil
	}
	return fmt.Errorf("%q: route %q (%s %s, action %s) is marked as a step of an upload, which only a PUT, POST, PATCH or DELETE of the kind upload with the action deploy can be (Q-LIM-34980)",
		d.ID, r.Name, r.Method, r.Kind, r.Action)
}

func classesOverlap(a, b *Route) bool {
	if len(a.Classes) == 0 || len(b.Classes) == 0 {
		return true
	}
	for _, c := range a.Classes {
		if slices.Contains(b.Classes, c) {
			return true
		}
	}
	return false
}

// Lookup returns the format with the given name.
func Lookup(name string) (Format, bool) {
	formatRegistry.mu.RLock()
	defer formatRegistry.mu.RUnlock()
	f, ok := formatRegistry.by[ID(strings.TrimSpace(name))]
	return f, ok
}

// List returns the registered formats sorted by ID.
func List() []Format {
	formatRegistry.mu.RLock()
	defer formatRegistry.mu.RUnlock()
	out := make([]Format, 0, len(formatRegistry.by))
	for _, f := range formatRegistry.by {
		out = append(out, f)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Descriptor().ID < out[j].Descriptor().ID })
	return out
}

// Descriptors returns the descriptors of the registered formats sorted by ID,
// which is the body of GET /api/v1/formats (R-REPO-003).
func Descriptors() []Descriptor {
	fs := List()
	out := make([]Descriptor, len(fs))
	for i, f := range fs {
		out[i] = f.Descriptor()
	}
	return out
}

// checkNoPackageDocument refuses the reason why a format's packages have no document on a format without package names
// (catalog.Facts.NoPackageDocument, Q-AUTHZ-343): the writers of grants would refuse path patterns on a format that has no packages. It
// refuses catalog.Facts.WholeIndex there too: the policy API's warning of a package pattern (R-AUTHZ-045) needs packages to name.
func checkNoPackageDocument(_ Format, d Descriptor) error {
	if d.NoPackageDocument != "" && !d.PackageNames {
		return fmt.Errorf("%q says why its packages have no document and has no package names", d.ID)
	}
	if d.WholeIndex && !d.PackageNames {
		return fmt.Errorf("%q says its clients need an index of the whole repository and has no package names", d.ID)
	}
	return nil
}

// checkNameServer holds a format whose remote and virtual repositories meet in a virtual repository to an answer of the shadowing check
// (repositories-and-proxy.md R-REPO-048, architecture.md Q-ARCH-1342): the check of a first publish asks each remote member whether it
// serves the name, by its package document or, for a format whose packages have none, by its remote adapter's NameServer. Without
// either the check records nothing it asked, and the commit refuses every first publish into a local member of such a virtual repository
// with 503 shadow_check_unavailable.
func checkNameServer(f Format, d Descriptor) error {
	if !d.PackageNames || d.NoPackageDocument == "" || !d.Supports(Remote) || !d.Supports(Virtual) || CapabilitiesOf(f).Remote.Names != nil {
		return nil
	}
	return fmt.Errorf("%q has package names, the classes remote and virtual and no document per package, and its remote adapter does not "+
		"implement NameServer: the shadowing check of a first publish cannot ask a remote member whether it serves a name (R-REPO-048)", d.ID)
}
