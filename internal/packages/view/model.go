package view

import (
	"context"
	"net/url"
	"path"
	"strings"
	"time"

	"github.com/guided-traffic/quader/internal/qname"
	"github.com/guided-traffic/quader/internal/repository"
)

// Adapter is the format's part of the view (formats.ViewAdapter), in the terms of
// this package: a version is named by its row id and its repository key.
type Adapter interface {
	// Compare orders two normalized versions by the format's precedence.
	Compare(a, b string) int
	// SortKey is the format's stored sort key of a version (formats.ViewAdapter.SortKey, Q-API-429): the cursor of the order of the
	// versions is a version, and its key is where the next page starts.
	SortKey(version string) []byte
	// Prerelease reports whether a normalized version is a pre-release.
	Prerelease(version string) bool
	// Describe reads what the screens show of versions the caller may read. visible
	// says which versions of the package the caller may read.
	Describe(ctx context.Context, vs []Version, want Fields, visible func(version string) bool) (map[int64]Data, error)
	// Find returns the ids of at most limit+1 versions whose description or keywords
	// match; the view intersects them with what the caller may read.
	Find(ctx context.Context, f Find, limit int) ([]int64, error)
	// Withheld returns the ids of stored versions the format does not serve.
	Withheld(ctx context.Context, repos []string) ([]int64, error)
	// Deprecated returns the ids of at most limit+1 stored versions in the repositories that are deprecated (R-API-085); none for a
	// format whose versions never are. The view intersects them with what the caller may read.
	Deprecated(ctx context.Context, repos []string, limit int) ([]int64, error)
	// Fetch is the format's rule of which downloads are fetches of a version (R-API-079, formats.VersionFetch).
	Fetch() FetchRule
}

// FetchRule says which downloads are fetches of a version: of its lead file, of any of its files, of any under the lead file's name, or
// of its document by its name or its digest (formats.VersionFetch).
type FetchRule string

// The rules, as the statements of the view read them.
const (
	FetchLeadFile FetchRule = "lead-file"
	FetchAnyFile  FetchRule = "any-file"
	FetchDocument FetchRule = "document"
	FetchLeadName FetchRule = "lead-name"
)

// Embedder is the optional part of an Adapter that reads a file a version's package embeds for the screens (formats/nuget.md
// R-NUGET-038: an icon, a licence file): found false for none.
type Embedder interface {
	Embedded(ctx context.Context, v Version, file string) ([]byte, bool, error)
}

// Sizer is the optional part of an Adapter whose format has versions of a size that is not the sum of their files (an OCI tag):
// Sizes returns the size the screens show for the versions, by id; a version absent keeps the sum of its files. The core asks an
// adapter only when it has this method.
type Sizer interface {
	Sizes(ctx context.Context, vs []Version) (map[int64]Size, error)
}

// LatestNamer is the optional part of an Adapter whose format names which stored version of a package is its latest
// (formats.ViewLatestNamer, R-API-029, formats/huggingface.md R-HF-014): LatestOf is given the version the order chose for each package
// row and answers by its id the versions the format names the latest, the first preferred; an id absent, or a format that answers nil,
// keeps the order's choice. The core asks it once per page and format.
type LatestNamer interface {
	LatestOf(ctx context.Context, vs []Version) (map[int64][]string, error)
}

// HolderMarker is the optional part of an Adapter whose format marks the copy of a version one repository holds
// (formats.ViewHolderMarker, formats/terraform.md Q-TF-109): HolderMarks is given every row of the version the caller may read and
// answers by a row's id the names of the marks its copy carries; a row absent, or a format that answers nil, carries none. The core asks
// it once per version page.
type HolderMarker interface {
	HolderMarks(ctx context.Context, vs []Version) (map[int64][]string, error)
}

// Currenter is the optional part of an Adapter whose format's client installs one version of a package unless told another
// (formats.ViewCurrenter, formats/cran.md Q-CRAN-120): CurrentOf answers by the id of each given remote repository the version its
// stored upstream index lists as current, absent where it stores none or does not list the name; ok is false for a format without such a
// state, whose versions keep the state of their metadata. The core asks it once per page of versions with their state.
type Currenter interface {
	CurrentOf(ctx context.Context, pkg string, remotes []Repo) (current map[int64]string, ok bool, err error)
}

// Flagger is the optional part of an Adapter whose format's data marks a version a pre-release beside its number (catalog.Facts.
// PrereleaseFlag, architecture.md Q-ARCH-1507): FlagsPrereleases true makes the view read the stored flag of the version rows, which the
// host wrote from the adapter's Prerelease and the flag of the version's data. For every other format the stored flag is the adapter's
// answer, which the view asks without a read.
type Flagger interface {
	FlagsPrereleases() bool
}

// UnreadMarker is the optional part of an Adapter whose format's remotes mark a file Quader could not read (formats.PropertyUnread,
// storage.md Q-STOR-2210): UnreadKey is the key of the mark, whose value is the code why, "" for a format without properties.
type UnreadMarker interface {
	UnreadKey() string
}

// Repo names a repository for the adapter.
type Repo struct {
	ID    int64
	Name  qname.Repo
	Class repository.Class
}

// The states of a version of a format whose adapter is a [Currenter].
const (
	// StateCurrent: the client installs it unless told another version.
	StateCurrent = "current"
	// StateArchived: a local repository holds it below its highest version.
	StateArchived = "archived"
)

// RangeReader is the optional part of an Adapter whose format's versions name dependencies (formats.DependencyRanges, R-API-086,
// Q-API-490): RangeHolds reads a dependency's range as the format's client does and says whether it holds the version v (v "" a name
// provided without a version).
type RangeReader interface {
	RangeHolds(rng, v string) Holds
}

// Holds is the answer of a [RangeReader]: the words of the API's `holds`.
type Holds string

// The answers; HoldsUnknown for a text the format's grammar does not read.
const (
	HoldsYes     Holds = "yes"
	HoldsNo      Holds = "no"
	HoldsUnknown Holds = "unknown"
)

// Reference is what a text names that another format's document writes for an artifact of the adapter's format (formats.Reference): the
// registry, the package's name in it, and the version or the digest its clients would fetch.
type Reference struct {
	Host, Name, Version string
	// Digest is the SHA-256 the text pins the content by, nil for a text without one.
	Digest []byte
}

// ReferenceReader is the optional part of an Adapter whose format's artifacts other formats' documents name by a text
// (formats.ReferenceReader, formats/helm.md R-HELM-022).
type ReferenceReader interface {
	// ReadReference reads the text as the format's clients do; ok is false for a text they refuse and for a format without references.
	ReadReference(text string) (r Reference, ok bool)
	// ReferencedAt is the referenced package's name in a remote repository of the upstream; ok is false for another registry.
	ReferencedAt(upstreamURL string, r Reference) (name string, ok bool)
	// StoredName is the spelling a remote repository of the upstream stores the package name under (formats.NameSpeller).
	StoredName(upstreamURL, name string) string
}

// Size is a version's size as a Sizer reports it (R-API-080): Bytes, which counts only part of the version when Partial, or no
// number when Unknown.
type Size struct {
	Bytes   int64
	Partial bool
	Unknown bool
}

// Adapters finds the adapter of a format; ok is false for a format without
// package screens.
type Adapters interface {
	For(format string) (Adapter, bool)
	// Formats lists the formats that have an adapter, sorted.
	Formats() []string
}

// Version names a stored version for the adapter: RepoID and Class are its repository's, which a format reads by them (a local Hugging
// Face model's latest commit is the one its branch main names, R-HF-014; a Cargo crate's yank, R-CARGO-012). Topology.Version alone
// builds one, so none goes without them (TestR_API_029_EveryVersionGivenToAnAdapterIsBuiltByTheTopology).
type Version struct {
	ID      int64
	Format  string
	Repo    string
	RepoID  int64
	Class   repository.Class
	Package string
	Version string
}

// Fields says how much of a version the adapter reads.
type Fields uint8

// The fields, as in formats.ViewFields.
const (
	FieldSummary Fields = 1 << iota
	FieldDetails
	FieldReadme
	FieldFacts
)

// Data is what the adapter knows of a version.
type Data struct {
	Description string
	Keywords    []string
	// Deprecation, Unlisted and Yanked are read with the summary (formats.ViewData): a version's deprecation, its own or its package's,
	// whether the format hides it from its search, and its yank (R-API-085).
	Deprecation *Deprecation
	Unlisted    bool
	Yanked      *Yank
	Licenses    []string
	HasReadme   bool
	Metadata    map[string]any
	// WikiMetadata names the members of Metadata that are wiki content (R-AUTHZ-034): the service drops them, and HasReadme,
	// for a caller who may not read the wiki of the repository the version was read from (R-API-058).
	WikiMetadata []string
	// ContentMetadata names the members of Metadata read from the content of the files at ContentPaths: the service drops them for a
	// caller who may not read every one of those paths (formats.ViewData.ContentMetadata). The name MemberRuns stands for Runs.
	ContentMetadata []string
	ContentPaths    []string
	// OutsideMetadata replaces members of Metadata for a caller who is not told who uploaded (formats.ViewData.OutsideMetadata).
	OutsideMetadata map[string]any
	// Runs is what code of the package runs when the version is installed or built (formats.ViewData.Runs): nil for not known or a format
	// that says nothing of it, empty for none.
	Runs       []Run
	Readme     string
	ReadmeFile string
	// ReadmeHTML: Readme is an upstream's HTML, sanitized and not rendered (R-ANS-039).
	ReadmeHTML bool
	// ReadmeText: Readme is text shown as it is, never rendered as Markdown (formats.ViewData.ReadmeText).
	ReadmeText bool
	// ReadmeBase: the canonical path the README's relative images resolve against (formats.ViewData.ReadmeBase).
	ReadmeBase string
	// ContentKey names the content of the copy: copies with equal keys hold the same files (formats.ViewData.ContentKey); "" for none.
	ContentKey string
	// Incomplete: the copy lacks what its kind of copy shows, which another copy of the same ContentKey may hold
	// (formats.ViewData.Incomplete).
	Incomplete bool
	// UnreadFile: why Quader could not read the version's lead file (formats.ViewData.UnreadFile), "" for one it read.
	UnreadFile string
}

// Run is one kind of code of a package that runs when a version is installed or built (formats.Run), with the files, scripts or tools it
// is about.
type Run struct {
	Kind  string
	Names []string
}

// Deprecation is a version's or a package's deprecation (R-API-085, formats.Deprecation): Package says that the whole package is
// deprecated; Message is plain text; Reasons and Alternate are the format's, empty where it has none.
type Deprecation struct {
	Package   bool
	Message   string
	Reasons   []string
	Alternate *Alternate
}

// Yank is a version's yank (R-API-085, Q-UI-2016): found and served, installed only for an exact pin; Reason is "" for none.
type Yank struct {
	Reason string
}

// Alternate is the package a deprecation names in its place, and the range of its versions ("" for any).
type Alternate struct {
	Package string
	Range   string
}

// Ranker is the optional part of an [Adapter] that ranks what it finds (R-ANS-057): FindRanked answers what Find answers, each version
// with its rank from 0 to 999. The list's relevance adds it to the rank of the package's name (Q-ANS-121).
type Ranker interface {
	FindRanked(ctx context.Context, f Find, limit int) ([]Match, error)
}

// WikiFinder is the optional part of an [Adapter] that finds versions by their wiki text (formats.ViewWikiFinder, R-API-029,
// R-AUTHZ-034): FindWiki returns the ids of at most limit+1 versions whose wiki content matches f.Text, the ones stored last, none for
// a format without the hook. The view keeps an id only while the caller may read the wiki of that version (Scope.MayReadWiki) and ranks it [WikiRank].
type WikiFinder interface {
	FindWiki(ctx context.Context, f Find, limit int) ([]int64, error)
}

// WikiRank is the rank of a version found by its wiki text alone (api-and-ui.md Q-API-568): below every rank a format gives a match of
// its name, description or keywords (0 to 999), so a package found only by its wiki text sorts after every package found otherwise,
// and it adds nothing to a package its name matched.
const WikiRank = -1

// Match is a version a [Ranker] found, with its rank.
type Match struct {
	ID   int64
	Rank int
}

// Find is a search the adapter answers: one of Text and Keyword is set.
type Find struct {
	Repos   []string
	Text    string
	Keyword string
}

// Package is a package as the caller sees it: every member is computed from the
// versions the caller may read.
type Package struct {
	ID     string
	Format string
	// Name is the display name; Key the normalized name the list statement sorts on and the
	// cursor carries (R-API-029).
	Name string
	Key  string
	// Description is the latest version's; a list carries at most 500 characters of it (listed), Service.Package all of it.
	Description   *string
	LatestVersion string
	// Kind is what the latest version is in the format's words, from the summary's metadata (an OCI artifact's kind: image,
	// helm-chart, …, formats/oci.md R-OCI-041); "" for a format without kinds.
	Kind string
	// ModelPackaging is the packaging of a model's latest version from the same metadata (docker, modelpack, kitops, formats/oci.md
	// R-OCI-047): the clients a list offers read it (R-OCI-050); "" for anything that is no model.
	ModelPackaging string
	// LatestRefs are a Hugging Face model's branches and tags that resolve to LatestVersion, or the ref it was stored through
	// (formats/huggingface.md R-HF-014): the lists name the commit by them, never by its hash (R-UI-283); nil for every other format.
	// LatestCommittedAt is the upstream's date of that commit, nil where none is recorded (Q-HF-42).
	LatestRefs        []Ref
	LatestCommittedAt *time.Time
	Keywords          []string
	Repositories      []qname.Repo
	CreatedAt         time.Time
	UpdatedAt         time.Time
	VersionCount      int64
	DownloadCount     int64
	// Deprecation is the deprecation of the package's latest version, which the row names (R-API-085); nil when it is not deprecated.
	Deprecation *Deprecation
	// Relevance is how well the package matches the list's text (R-ANS-057, Q-ANS-121): 3000 for its name, 2000 for a name that
	// starts with the text, 1000 for one that holds it, plus the best rank its format gave a matched version; -1 for a package found by
	// a version's wiki text alone ([WikiRank]); 0 without a text. The sort relevance orders by it and the cursor carries it.
	Relevance int64
	// Similar says that the list's text found the package only because a word of its name is like it: no name holds the text and no
	// version matched it (R-API-029).
	Similar bool
	// GradeKey orders the sort grade (Q-UI-373) and the cursor carries it: the worst stored rank of R-VULN-038 of a holder whose graded
	// version is LatestVersion, or, without one, the key that sorts the package last in the order's direction; 0 for every other sort.
	GradeKey int64
	// LatestVersionID is the id of the version row LatestVersion was read from, the one whose signature the list's badge shows;
	// LatestRepo is the repository of that row, the one whose gate decides whether its malware state is refused (R-MAL-039).
	LatestVersionID int64
	LatestRepo      qname.Repo
}

// Ref is a branch or a tag that resolves to a version (formats/huggingface.md R-HF-014): its name and its kind, branch, tag or
// revision.
type Ref struct {
	Name, Kind string
}

// VersionSummary is one entry of the version list.
type VersionSummary struct {
	Version     string
	Prerelease  bool
	PublishedAt time.Time
	// ArrivedBy is how the version came to be in the repository whose row PublishedAt is (Q-STOR-797).
	ArrivedBy Arrival
	// UpstreamGoneAt is when Quader learned that the upstream no longer offers the version, the latest of its remote rows' marks, while
	// every remote repository among those the entry reads holds it so marked (repositories-and-proxy.md R-REPO-079, Q-REPO-622); nil
	// while one of them is offered, and for a version no remote holds.
	UpstreamGoneAt *time.Time
	// SizeBytes is the version's size; nil when it is not known (R-API-080). SizePartial says that it counts only the parts the
	// repository holds.
	SizeBytes   *int64
	SizePartial bool
	// Digest is the version's content digest (an OCI tag: `sha256:…` of its manifest), read from the format's metadata when the caller
	// asks (VersionFilter.WithDigest); "" for none.
	Digest string
	// State is the version's state: of its copies for a format with a current version (Currenter: StateCurrent, StateArchived,
	// formats/cran.md Q-CRAN-120), else from the format's metadata (the ClamAV definitions: in_use, previous, superseded, files_removed,
	// R-UI-194), read when the caller asks (VersionFilter.WithState); "" for none.
	State string
	// CurrentIn are the repositories, of those the list reads, in which the version is current (StateCurrent of a Currenter, formats/cran.md
	// Q-CRAN-120), in the order of its copies; nil for any other state. A page whose current versions differ names each
	// one's repositories (api-and-ui.md Q-UI-2576, formats/cran.md H-4660).
	CurrentIn []qname.Repo
	// Kind is what the version is in the format's words (an OCI artifact's kind, R-OCI-041), read when the caller asks
	// (VersionFilter.WithKind); "" for none.
	Kind string
	// ModelPackaging is a model's packaging, read with Kind (formats/oci.md R-OCI-047, R-OCI-050); "" for anything that is no model.
	ModelPackaging string
	// Refs are the branches and tags that resolve to the version now (a Hugging Face commit's, formats/huggingface.md R-HF-014), read
	// from the format's metadata when the caller asks (VersionFilter.WithRefs); nil for none.
	Refs []Ref
	// CommittedAt is when the upstream says the version was committed (a Hugging Face commit's lastModified, R-HF-014), read with
	// Refs; nil when it is not known.
	CommittedAt *time.Time
	// CommitSummary is the summary of the commit the version is (a local Hugging Face commit's, R-HF-037), read with Refs; "" for none.
	CommitSummary string
	// DeclaredSizeBytes is the size the version's upstream declares of all its files (a Hugging Face commit's listing), read when the
	// caller asks (VersionFilter.WithDeclaredSize); nil when it is not known.
	DeclaredSizeBytes *int64
	// Platforms are the platforms of the version's files (a gem's, formats/rubygems.md R-GEMS-024), read when the caller asks
	// (VersionFilter.WithPlatforms); nil for none.
	Platforms     []string
	Repositories  []qname.Repo
	DownloadCount int64
	// LastDownloadedAt is the latest fetch of the version by a client, by its format's rule, in any repository that holds it (R-API-065,
	// R-API-079); nil when no client fetched it.
	LastDownloadedAt *time.Time
	// Unranked says that the format does not rank the version (an image tag such as latest): in the order of the versions it comes after
	// the ranked ones by its time, and a cursor after it carries the time (Q-API-431).
	Unranked bool
	// Aliases are, in the list by content (Q-API-432), the other versions that name the entry's content, in the order of the versions, at
	// most 100; AliasesMore says that it has more. Nil outside that list.
	Aliases     []string
	AliasesMore bool
	// Deprecation, Unlisted and Yanked are the version's, read from the format's summary of the repository its row was read from
	// (R-API-085).
	Deprecation *Deprecation
	Unlisted    bool
	Yanked      *Yank
	// VersionID and Repo are the row the version is described by, the oldest visible one (the one whose files its page shows): its
	// id in package_version_listing (a remote's image tag has the negative id of its cache entry) and its repository. The member malware
	// of the entry is that row's (R-MAL-039).
	VersionID int64
	Repo      qname.Repo
	// ShownID is the id of the row whose date and arrival the entry shows: in a list narrowed to repositories, the oldest row of those;
	// else VersionID. Its cleanup mark is the entry's (storage.md R-STOR-041).
	ShownID int64
}

// RepositoryEntry is a repository that holds a version.
type RepositoryEntry struct {
	Repo        qname.Repo
	Class       string
	PublishedAt time.Time
	// ArrivedBy is how the version came to be in the repository; for a virtual repository, in the member whose date PublishedAt is.
	ArrivedBy Arrival
	// UpstreamGoneAt is when a remote repository learned that its upstream no longer offers the version (R-REPO-079); nil while it is
	// offered, and for a repository that is no remote.
	UpstreamGoneAt *time.Time
	// UpstreamCopy says that the version a local repository holds is a copy of an upstream's (formats.VersionRow.Upstream); false for a
	// remote and a virtual repository.
	UpstreamCopy bool
	// VersionIDs are the ids of the version's rows the repository holds, whose cleanup marks are its own (storage.md Q-STOR-798); nil
	// for a virtual repository, which holds no row.
	VersionIDs []int64
	// Marks are the names of the marks the format sets on the copy the repository holds (HolderMarker, formats/terraform.md Q-TF-109),
	// sorted; a virtual repository carries those of its members' copies, which it serves. Nil for none.
	Marks []string
}

// Arrival is how a version came to be in a repository, stored on its row (storage.md Q-STOR-797, Q-STOR-810): an upload to a local
// repository (a push, a publish), a copy, a promotion or a move into a local repository, or a remote's fetch from its upstream.
type Arrival string

// The arrivals of a version.
const (
	ArrivalUpload Arrival = "upload"
	ArrivalCopy   Arrival = "copy"
	ArrivalFetch  Arrival = "fetch"
)

// File is a file of a version.
type File struct {
	Path      string
	SizeBytes int64
	SHA256    string
	// SHA1 is the blob's SHA-1 in hex, computed at ingest (storage.md R-STOR-002), a detail of the file on the version page.
	SHA1 string
	// Repo is the repository whose copy the file is.
	Repo qname.Repo
	// Lead marks the version's lead item, whose properties are the version's (storage.md R-STOR-020, Q-STOR-621).
	Lead bool
	// StoredAt is when the file was stored: an upload's time, or a remote's fill (api-and-ui.md Q-UI-2017).
	StoredAt time.Time
	// Unread is the code of a file a remote stored and could not read (storage.md Q-STOR-2210), "" for every other.
	Unread string
}

// VersionDetail is a version with everything the details page shows.
type VersionDetail struct {
	PackageID   string
	Format      string
	Name        string
	Version     string
	Prerelease  bool
	PublishedAt time.Time
	// ArrivedBy is how the version came to be in the repository whose row PublishedAt is, the oldest (Q-STOR-797).
	ArrivedBy Arrival
	// UpstreamGoneAt is as in VersionSummary, over every row the caller may read (R-REPO-079).
	UpstreamGoneAt *time.Time
	Licenses       []string
	// Keywords are the keywords or tags the version declares (npm's keywords, NuGet's tags, an Ansible collection's tags; R-UI-221),
	// empty for a format without them.
	Keywords []string
	// SizeBytes and SizePartial are as in VersionSummary (R-API-080).
	SizeBytes     *int64
	SizePartial   bool
	DownloadCount int64
	// LastDownloadedAt is as in VersionSummary (R-API-065).
	LastDownloadedAt *time.Time
	HasReadme        bool
	Metadata         map[string]any
	// Runs is as in Data, of the copy the details describe or, while that is incomplete, of the copy it is filled from.
	Runs []Run
	// Aliases are the other versions that name the version's content (an image's other tags), in the order of the versions, at most
	// 100, for a format whose version is fetched as its document; AliasesMore says the content has more. Nil for any other format.
	Aliases     []string
	AliasesMore bool
	// Deprecation, Unlisted and Yanked are the version's in the repository the metadata was read from (R-API-085).
	Deprecation  *Deprecation
	Unlisted     bool
	Yanked       *Yank
	Repositories []RepositoryEntry
	Files        []File
	// Repo is the repository the files and the metadata were read from: the one
	// that stored the version first; VersionID that row's id in package_version_listing.
	Repo      qname.Repo
	VersionID int64
}

// Readme is the README source of a version.
type Readme struct {
	Source   string
	FileName string
	// HTML says that Source is an upstream's HTML: the answer sanitizes it and renders no Markdown (R-ANS-039).
	HTML bool
	// Text says that Source is shown as it is, escaped: a PyPI description of reStructuredText or plain text (formats/pypi.md R-PYPI-021).
	Text bool
	// Linked are the version's stored files below the README's base (formats.ViewData.ReadmeBase) that the reader may read, by their
	// path relative to it: what the README's relative images name (a model card's, formats/huggingface.md R-HF-018).
	// nil for a README without a base.
	Linked map[string]File
}

// Link is the stored file a relative reference of the README names, ok false for one that names none of Linked: an absolute address,
// a path from the root, a path out of the base with "..", a file not stored. A query and a fragment are no part of the file's name.
func (r Readme) Link(ref string) (File, bool) {
	u, err := url.Parse(ref)
	if err != nil || r.Linked == nil || u.Scheme != "" || u.Host != "" || u.Path == "" || strings.HasPrefix(u.Path, "/") {
		return File{}, false
	}
	p := path.Clean(u.Path)
	if p == ".." || strings.HasPrefix(p, "../") {
		return File{}, false
	}
	f, ok := r.Linked[p]
	return f, ok
}
