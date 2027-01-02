package formats

import (
	"context"

	"github.com/guided-traffic/quader/internal/mirror/discover"

	"github.com/guided-traffic/quader/internal/qname"
)

// DataPorts is the part of the [Host] that hands out the data port of a format
// (C-3). The package view reads format data through it and needs nothing else of
// the host.
type DataPorts interface {
	// FormatData returns the data port bound to a format, nil for a format
	// without Descriptor.DataPort.
	FormatData(id ID) any
}

// ViewAdapter is a format's part of the package screens (R-API-029): what the
// generic package and version rows do not hold - the description, the keywords,
// the licenses, the format-specific metadata and the README - and the format's
// notion of version order, which includes which of its versions is a pre-release
// (api-and-ui.md Q-API-433): the one place a format says it. The screens, the stored
// rows and the decision point of the exposure rules ([catalog.Versioning], composed by
// [CatalogEntry]) all ask it here. The core answers everything the generic rows carry
// (names, versions, repositories, times, sizes, downloads, files) and asks the
// adapter for the rest; the adapter reads its own side tables through its data
// port and runs no SQL (R-ARCH-008).
//
// A format without a view adapter (View returns nil) has no package screens: its
// packages are not listed.
type ViewAdapter interface {
	// Compare orders two normalized versions by the format's precedence: negative
	// when a is older than b. It is a total order over the versions the format
	// stores; a string that is no version of the format sorts before every version
	// and equal strings compare equal.
	Compare(a, b string) int
	// SortKey is the stored sort key of a version (R-API-029, Q-API-429): bytes.Compare of the keys of two strings has the sign of
	// Compare wherever Compare is not zero, and two different strings have two different keys. The host stores it with every
	// version row, so that the version list in the order of the versions and the latest version of a package are read by an index.
	// It is built with internal/formats/versionkey: a string that is no version is [versionkey.NotVersion] and its bytes. A stored
	// key is never recomputed and every row carries one (Q-API-430): a change of the encoding is a migration step that writes the
	// format's stored keys anew.
	SortKey(version string) []byte
	// Prerelease reports whether a version is a pre-release of the format (R-API-029, Q-API-433): a version the format ranks (SortKey of
	// the class [versionkey.Version]) that its ecosystem's clients pass over for a release unless asked for it. It is false for a string
	// that is no version and for every version of a format whose ecosystem has no such notion (Debian, the ClamAV definitions). The host
	// stores it with every version row beside the sort key, the latest version of a package is its highest release before its highest
	// pre-release, and an exposure rule without pre-releases hides a version it answers true for. A change of the answer for a stored
	// version is a migration step that writes the format's stored answers anew, as for SortKey.
	Prerelease(version string) bool
	// Describe reads, for versions the caller may read, what the screens show of
	// each. A version the format has no data for is absent from the answer. visible
	// says which versions of the same package the caller may read, so that data
	// that names other versions (npm's dist-tags) leaks none that is hidden.
	Describe(ctx context.Context, ports DataPorts, vs []ViewVersion, want ViewFields, visible func(version string) bool) (map[VersionID]ViewData, error)
	// Find returns the ids of at most limit+1 versions in the repositories (by key)
	// whose description contains Text (case-insensitively) or whose keywords
	// contain Keyword exactly. It does not know what a caller may read: the core
	// intersects the ids with the versions the caller may read before it counts
	// anything, so an id of a hidden version changes no answer.
	Find(ctx context.Context, ports DataPorts, f ViewFind, limit int) ([]VersionID, error)
	// Withheld returns the ids of the stored versions in the repositories (by key)
	// that the format does not serve, for example a version a restore's replay
	// tombstoned (R-NPM-047). The screens list none of them.
	Withheld(ctx context.Context, ports DataPorts, repos []string) ([]VersionID, error)
	// Stored returns at most q.Limit of the versions the repository serves of the
	// package, newest first, and, when q.Tags is set, its tags (R-EP-016, Q-EP-61).
	//
	// "Serves" means answerable by a request for the exact version: an unlisted version
	// the repository still serves counts, so does a deprecated one; a version the format
	// withholds (see Withheld) does not. "Newest first" is arrival time for a hosted
	// repository, publish time for a remote one (unknown times last), and for a format
	// with neither Compare descending.
	//
	// The host calls it for local and remote repositories only. A package the
	// repository does not hold is the empty answer, not an error.
	Stored(ctx context.Context, ports DataPorts, q StoredQuery) (Stored, error)
}

// ViewSizer is the optional interface of a [Format] whose version has a size that is not the sum of the version's files: an OCI
// tag's file is the manifest document, its size the image's. ViewSizes returns, for the given versions, the size the screens show
// as the version's `sizeBytes` (R-API-080): a [ViewSize] whose bytes are not below zero, which may count only part of the version
// or say that its size is not known; a version the format has no size for is absent from the answer and keeps the sum of its files.
// It answers only for the ids it was asked for, in one call however many versions the page holds, and it is not asked for a version
// the caller may not read. [CapabilitiesOf] finds it; a format without it is never asked.
type ViewSizer interface {
	ViewSizes(ctx context.Context, ports DataPorts, vs []ViewVersion) (map[VersionID]ViewSize, error)
}

// ViewEmbedder is the optional part of a format whose packages embed files the screens show beside a version (formats/nuget.md
// R-NUGET-038: NuGet's icon and licence file). ViewEmbedded reads one of them by its name, [EmbeddedIcon] or [EmbeddedLicense], out of
// the version's stored package, within the format's bound; found is false for a version that embeds none, a stored package that does
// not hold it and a name the format has no file of. The bytes are untrusted content of a package: the management API serves an icon
// only as an image whose type it decides from the bytes, and a licence only as text (R-API-029).
type ViewEmbedder interface {
	ViewEmbedded(ctx context.Context, ports DataPorts, v ViewVersion, file string) ([]byte, bool, error)
}

// ScreenPublisher is the optional interface of a Format whose packages a person may upload on the screen through the client's own
// publish route (formats/ansible.md R-ANS-061, formats/nuget.md R-NUGET-006, formats/debian.md R-DEB-006): ScreenPublish names that
// route and, where the format takes a symbol package beside the package, the symbols' route, each relative to the repository's protocol
// base path ("" for none). A format that is also a [RawDeployer] names its routes relative to the repository's /files/ address instead:
// its package goes there at its canonical path, which the screen appends (formats/npm.md R-NPM-036).
// The management API issues the browser a short-lived token for them; the role that serves the packages runs every check of the
// client's publish. A format without it offers no upload on the screen.
type ScreenPublisher interface {
	ScreenPublish() (pkg, symbols string)
}

// DownloadPather is the optional interface of a Format whose clients download a stored file at a path other than the one it is stored
// at (formats/huggingface.md R-HF-005: a model's file is stored at models/{id}/{commit}/{file} and downloaded at
// {id}/resolve/{commit}/{file}): DownloadPath answers that path below the repository's protocol base path, unescaped, and false for a
// stored path the format serves at no route. The management API names it as a version's file's downloadUrl, which a Bastion's catalogue
// takes as the file's contentUrl (bastion.md Q-BAS-398, ADR-543). A format without it is downloaded at the stored path.
type DownloadPather interface {
	DownloadPath(stored string) (string, bool)
}

// The names of the files a [ViewEmbedder] reads.
const (
	EmbeddedIcon    = "icon"
	EmbeddedLicense = "license"
)

// ViewSize is the size of a version as a [ViewSizer] reports it (R-API-080, ADR-205).
type ViewSize struct {
	// Bytes is the size in bytes, not below zero; 0 when Unknown.
	Bytes int64
	// Partial says that Bytes counts only the parts of the version the repository holds: an OCI image index whose platforms are
	// not all fetched counts the ones that are (Q-OCI-221).
	Partial bool
	// Unknown says that no part of the version's size is known: an image index none of whose platforms is fetched. The screens
	// show no number for it.
	Unknown bool
}

// VersionFetch is what a format declares a fetch of one of its versions to be (R-API-079, ADR-205): the downloads whose count is
// a version's downloads and whose latest time is its last download, in every class. A download is what R-STOR-015 counts (a whole
// body or a range from byte 0, never a HEAD, a 304 or a metadata document); the rule says which of them belong to a version.
// [Register] refuses a format with a package view ([Format.View]) that declares none.
type VersionFetch uint8

const (
	// FetchUndeclared is the zero value: no declaration.
	FetchUndeclared VersionFetch = iota
	// FetchLeadFile: a download of the version's lead file, the one file that is the version (npm's tarball, NuGet's .nupkg, an
	// Ansible collection archive). A file linked beside it (a provenance bundle, a .nuspec, a symbol package) is no fetch.
	FetchLeadFile
	// FetchAnyFile: a download of any file linked to the version, each of which is the whole version for its platform (a Debian
	// package file per architecture).
	FetchAnyFile
	// FetchDocument: a download of the version's document by the version's name or by its digest. The document is the lead
	// file's content (a local OCI tag item) or, for a version without a lead file, the content its listing names (a remote OCI
	// tag's manifest); its fetch by digest is the download of a file of the package that holds the same bytes and is linked to no
	// other version. The documents below it (an index's platform manifests) and the blobs they name are no fetch of the version.
	FetchDocument
	// FetchLeadName: a download of any file linked to the version under the lead file's name, each of which is the version's lead in
	// one of its revisions (Conan's conanfile.py of each recipe revision, formats/conan.md Q-CONAN-42; architecture.md Q-ARCH-1407). The
	// other files of a revision are no fetch.
	FetchLeadName
)

// String is the name of the rule as the package view passes it to its statements.
func (v VersionFetch) String() string {
	switch v {
	case FetchLeadFile:
		return "lead-file"
	case FetchAnyFile:
		return "any-file"
	case FetchDocument:
		return "document"
	case FetchLeadName:
		return "lead-name"
	}
	return "undeclared"
}

// StoredQuery asks what one repository stores under one package name.
type StoredQuery struct {
	// Repo is a local or a remote repository; the host never asks for a virtual one,
	// which stores nothing of its own.
	Repo RepoRef
	// Package is the normalized package name.
	Package string
	// Limit bounds the versions returned; the host asks for one more than it judges
	// so that it can tell a cut list from a complete one.
	Limit int
	// Tags says whether the answer needs the tags. It is true only for a format whose
	// catalog entry has tags (catalog.Exposure.Tags); an adapter reads nothing for
	// them otherwise.
	Tags bool
}

// Stored is the answer of [ViewAdapter.Stored].
type Stored struct {
	// Versions are the normalized versions the repository serves, newest first.
	Versions []string
	// Tags maps a tag to the version it points to; empty unless the query asked.
	Tags map[string]string
}

// ViewVersion names a stored version for the adapter.
type ViewVersion struct {
	ID      VersionID
	Repo    RepoRef
	Package string
	Version string
}

// ViewFields says how much of a version the adapter has to read; a README is up to
// 64 KiB and the list of packages never needs one.
type ViewFields uint8

const (
	// ViewSummary is the description, the keywords, the deprecation, whether the version is unlisted and its yank.
	ViewSummary ViewFields = 1 << iota
	// ViewDetails adds the licenses, whether a README exists and the metadata. A format whose README is a file of the version's content
	// rather than a field of its document (a Hugging Face card, formats/huggingface.md R-HF-018) reads the file, and says whether a
	// README exists, only with ViewFacts or ViewReadme: a list would read it for every row.
	ViewDetails
	// ViewReadme adds the README text and its file name.
	ViewReadme
	// ViewFacts adds, with ViewDetails, what only the version's own page shows and a list never reads: an OCI image's configuration,
	// layers and history (formats/oci.md R-OCI-040), which are larger than a list could carry for every row.
	ViewFacts
)

// Has reports whether f includes every field of o.
func (f ViewFields) Has(o ViewFields) bool { return f&o == o }

// ContentRuns is the name in [ViewData.ContentMetadata] that says that [ViewData.Runs] is read from the content of the version's files.
const ContentRuns = "runs"

// ViewData is what the adapter knows of one version.
type ViewData struct {
	Description string
	Keywords    []string
	// Deprecation is the version's deprecation, its own or its package's (R-API-085); nil when it is not deprecated. It is read with
	// ViewSummary, so that every list marks it.
	Deprecation *Deprecation
	// Unlisted says that the format hides the version from its search while it still serves it by its exact number (NuGet's unlist,
	// R-NUGET-006); read with ViewSummary.
	Unlisted bool
	// Yanked is the version's yank (R-API-085, [Yanker]); nil when it is not yanked. Read with ViewSummary, so that every list marks it.
	Yanked *Yank
	// Licenses are the declared SPDX identifiers or the expression; nil for none.
	Licenses []string
	// HasReadme says that the version has a README to show, read with ViewDetails, or where the README is a file of the content with what
	// reads that file (ViewDetails).
	HasReadme bool
	// Metadata is the format-specific object of the version details; a member that
	// does not apply is absent. The format page owns its schema.
	Metadata map[string]any
	// WikiMetadata names the members of Metadata that are wiki content (R-AUTHZ-034); the core drops them, and the README, for a
	// caller who may not read the wiki (R-API-058). HasReadme is wiki content as well.
	WikiMetadata []string
	// ContentMetadata names the members of Metadata that are read from the content of the version's files beyond its document, and
	// ContentPaths the canonical paths of those files: an OCI image's configuration, whose environment and labels can hold what a
	// builder baked into the image, is read from its config blob (formats/oci.md R-OCI-040). The core drops the members for a caller who
	// may not read every one of the paths, the decision the format's serving of the files makes (R-API-058). The name [ContentRuns] stands
	// for Runs.
	ContentMetadata []string
	ContentPaths    []string
	// OutsideMetadata holds the members of Metadata that name who uploaded a file, as a caller reads them who is not told it (signatures.md
	// Q-SIG-2240): each replaces the member of the same name for a caller who is not internal at the main installation's own door, and a
	// nil value leaves the member out.
	OutsideMetadata map[string]any
	// UnreadFile says why Quader could not read the version's lead file, for a format that keeps the reason with its own row and not in the
	// property [PropertyUnread] (Helm, formats/helm.md Q-HELM-901): files[].unread of the API. "" for a file it read. Read with ViewFacts.
	UnreadFile string
	// Runs says what code of the package runs on the machine that installs the version or builds a project with it (R-UI-221), read with
	// ViewDetails from what this copy's repository holds. nil says that it is not known, or that the format says nothing of it; an empty
	// list that nothing runs.
	Runs []Run
	// Readme and ReadmeFile are the README source and the name of its file; set
	// only with ViewReadme.
	Readme     string
	ReadmeFile string
	// ReadmeHTML says that Readme is HTML an upstream rendered, untrusted, which the
	// host sanitizes as it is instead of rendering it as Markdown (an Ansible role's
	// readme_html, R-ANS-039, R-ANS-056).
	ReadmeHTML bool
	// ReadmeText says that Readme is text in a markup Quader does not render (a PyPI description of reStructuredText or plain text,
	// formats/pypi.md R-PYPI-021): the host shows it as it is, escaped, never as Markdown.
	ReadmeText bool
	// ReadmeBase is the canonical path, ending in "/", that the README's relative images resolve against: a Hugging Face card's commit
	// (formats/huggingface.md R-HF-018). The host shows such an image from the version's stored file below it that the reader may read,
	// and one it does not find as its alternative text; "" drops every relative image, as for any README.
	ReadmeBase string
	// ContentKey names the content of this copy of the version, read with ViewDetails: two repositories' copies whose keys are equal
	// hold the same files (api-and-ui.md Q-UI-2411). The key is a digest of the bytes, never the name and version: a Hugging Face
	// commit, a crate's checksum, an npm tarball's or an Ollama manifest's SHA-256. "" where one key cannot name a copy's content (a
	// PyPI release, whose copies hold different files): the page is the described copy's alone.
	ContentKey string
	// Incomplete says that this copy lacks what its kind of copy shows on the version's page and another copy of the same ContentKey
	// may hold (ADR-805): a remote's crate, described by its index line alone; an npm version a remote cached whose row is not written;
	// an Ollama tag whose config or text layers are not stored; a Hugging Face remote's commit whose card is not stored. Read with
	// ViewDetails, the card's with what reads the card. A page whose described copy is incomplete takes the README, the licences, the
	// keywords and the members of the metadata it lacks from the oldest complete copy of the same content.
	Incomplete bool
}

// ViewFind is a search the adapter answers (ViewAdapter.Find): one of Text and
// Keyword is set.
type ViewFind struct {
	Repos   []string
	Text    string
	Keyword string
}

// ViewRanker is the optional hook of a format whose package search ranks what it finds (formats/ansible.md R-ANS-057, Q-ANS-121,
// ADR-287): FindRanked answers what its view adapter's Find answers, each version with its rank from 0 to 999, higher for a better
// match, so that the package list's sort relevance puts it first. A format without it ranks every match it finds 0; the core ranks a
// package by its name in either case. [CapabilitiesOf] finds it.
type ViewRanker interface {
	FindRanked(ctx context.Context, ports DataPorts, f ViewFind, limit int) ([]RankedVersion, error)
}

// ViewWikiFinder is the optional hook of a format whose package search finds a version by its wiki text (api-and-ui.md R-API-029,
// authorization.md R-AUTHZ-034): FindWiki returns the ids of at most limit+1 versions in the repositories (by key) whose wiki content
// matches f.Text, the ones it stored last (the highest id first: the suggestions offer the newest, Q-API-569), as the format decides
// what of it a text matches (a Terraform provider version: a resource's or a data source's name of its documentation, formats/terraform.md
// Q-TF-82). Like Find it does not know what a caller may read: the core keeps an id only while
// the caller may read the wiki of that version in the repository whose row it is, so a version whose wiki the caller may not read is
// never found by its wiki text. [CapabilitiesOf] finds it; a format without it is never asked.
type ViewWikiFinder interface {
	FindWiki(ctx context.Context, ports DataPorts, f ViewFind, limit int) ([]VersionID, error)
}

// ViewLatestNamer is the optional hook of a format whose package's latest version is not the one the order of its versions puts last
// (api-and-ui.md R-API-029, formats/huggingface.md R-HF-014, ADR-370): a model's commits have no order a person reads as "newer", and its
// latest commit is the one its default branch names. ViewLatest is given, for each package row of a page, the version the order of the
// versions chose (its id names the repository and the package), and answers by that id the stored versions the format names the
// package's latest, the one it prefers first; the core takes the first of them the caller may read in that repository, and keeps the
// order's choice where the format names none or the caller may read none of them. One call per page however many packages it holds,
// reading what the format's summary reads ([ViewSummary]) and nothing per version: no file listing. [CapabilitiesOf] finds it; a format
// without it keeps the order of its versions.
type ViewLatestNamer interface {
	ViewLatest(ctx context.Context, ports DataPorts, vs []ViewVersion) (map[VersionID][]string, error)
}

// ViewHolderMarker is the optional hook of a format that marks the copy of a version one repository holds (formats/terraform.md
// Q-TF-109: a module a remote fetched from its source over HTTP without TLS). ViewHolderMarks is given every row of the version the
// caller may read, one per repository that holds it, and answers by a row's id the names of the marks its copy carries, which the
// version's details give that repository's entry; a row absent carries none. The marks are a copy's own, never the version's: two
// repositories that hold the version may hold copies fetched in different ways, and the row the details describe is only one of them.
// One call per version page, reading the rows' own facts and nothing per file. [CapabilitiesOf] finds it; a format without it marks
// no copy.
type ViewHolderMarker interface {
	ViewHolderMarks(ctx context.Context, ports DataPorts, vs []ViewVersion) (map[VersionID][]string, error)
}

// ViewCurrenter is the optional hook of a format whose client installs one version of a package unless told another, the current entry
// of an upstream's index (formats/cran.md R-CRAN-024, Q-CRAN-120): ViewCurrent answers, by the id of each given remote repository, the
// version of the package its stored upstream index lists as current, as the index writes it. A remote that stores no index, or whose
// index does not list the name, is absent; nothing is asked of an upstream. With the hook the version list says `current` or `archived`
// of a version (`include=state`), a local repository's highest version being its current one. One call per page. [CapabilitiesOf] finds
// it; a format without it has no such state.
type ViewCurrenter interface {
	ViewCurrent(ctx context.Context, ports DataPorts, pkg string, remotes []RepoRef) (map[int64]string, error)
}

// FileNamer is the optional hook of a format whose upstream names some files by a content address (formats/rubygems.md R-GEMS-024), or
// whose layout names some folders by one (formats/conan.md R-CONAN-027): a hash never names a thing on a screen (api-and-ui.md R-UI-283),
// so FileNames answers for such a file what a person knows it by, its platform and the runtime it is built for, "arm64-darwin, Ruby 4.0",
// and for the folder of a Conan package its settings. A file absent from the answer keeps its own name. Two files of one version, and two
// packages of one recipe revision, never get the same words. A file it is not sure of is absent; the paths alone decide whether anything is read, so a page of files
// without such a name costs nothing. The words are the same in every language. [CapabilitiesOf] finds it.
//
// shown is the caller's own decision: which of the given files it is listed, in the repository and on the road the named files were read.
// A format that takes its words from another file, an image's manifest from its tags (formats/oci.md R-OCI-007), asks it once per call for
// all of them and uses none the caller is not listed; one whose words are of the named file itself asks nothing. nil is every file, for a
// call that is no caller's.
type FileNamer interface {
	FileNames(ctx context.Context, ports DataPorts, files []FileRef, shown Shown) (map[FileRef]string, error)
}

// Shown says of each given file, by its place, whether the caller is listed it ([FileNamer]).
type Shown func(ctx context.Context, files []FileRef) ([]bool, error)

// Of asks s for the files and answers those it shows; a nil s shows every one.
func (s Shown) Of(ctx context.Context, files []FileRef) (map[FileRef]bool, error) {
	out := make(map[FileRef]bool, len(files))
	if len(files) == 0 {
		return out, nil
	}
	if s == nil {
		for _, f := range files {
			out[f] = true
		}
		return out, nil
	}
	ok, err := s(ctx, files)
	if err != nil {
		return nil, err
	}
	for i, f := range files {
		if i < len(ok) && ok[i] {
			out[f] = true
		}
	}
	return out, nil
}

// FileRef names a stored file by its repository and its path.
type FileRef struct {
	Repo qname.Repo
	Path string
}

// RankedVersion is a version a [ViewRanker] found, with its rank.
type RankedVersion struct {
	ID   VersionID
	Rank int
}

// View is nil: the format has no package screens.
func (Base) View() ViewAdapter { return nil }

// PrereleaseRuleOf is the registered format's one rule of a pre-release (architecture.md Q-ARCH-1508): its view adapter's
// [ViewAdapter.Prerelease], and the flag of the upstream's data where its descriptor declares one (catalog.Facts.PrereleaseFlag). The
// mirror's engine, a pass's bounds, the catalogue's engine and a download's planner read it; an unknown format calls nothing a
// pre-release, and one without a view adapter has none by its number.
func PrereleaseRuleOf(format string) discover.PrereleaseRule {
	f, ok := Lookup(format)
	if !ok {
		return discover.PrereleaseRule{}
	}
	r := discover.PrereleaseRule{Declared: f.Descriptor().PrereleaseFlag != ""}
	if a := f.View(); a != nil {
		r.Number = a.Prerelease
	}
	return r
}
