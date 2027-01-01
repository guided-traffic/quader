// Package rows holds the values that cross the data port of the Debian (APT) format (Q-ARCH-193, D-1, R-DEB-008): the format, an
// edge package that runs no SQL, passes them to the store, and internal/formatdata/deb, a domain package that may not import the
// format, receives them. Both import this leaf, which holds plain data and imports nothing of the module.
//
// Keys cross the port as plain data: armored bytes, fingerprints and times. The OpenPGP library is a leaf of its own and the
// contracts of the format do not import it (T-17's plan, WP0).
package rows

import (
	"encoding/json"
	"time"
)

// The states of a suite's published generation (R-DEB-014).
const (
	SuitePending = "pending"
	SuiteCurrent = "current"
	SuiteFailed  = "failed"
)

// The documents a remote stores of a release directory (deb_remote_releases.document).
const (
	DocInRelease = "InRelease"
	DocRelease   = "Release"
	DocAbsent    = "absent"
)

// Coordinate is a suite and component a package file is listed in (R-DEB-009).
type Coordinate struct {
	Suite     string
	Component string
}

// Listed is a version of a package a local repository lists for a suite, a component and an architecture (ViewStore.Listed).
type Listed struct {
	Suite, Component, Architecture, Version string
}

// SuiteSeq is the pair of sequence numbers of a suite a client holds a changeSeq of (R-DEB-006, R-DEB-014).
type SuiteSeq struct {
	Suite        string
	ChangeSeq    int64
	PublishedSeq int64
}

// Binary is the row of a stored package file of a local repository (deb_binaries).
type Binary struct {
	ItemID int64
	RepoID int64
	// Path is the canonical pool path of the item, SHA256 the digest and Size the length of its bytes; set by the reads.
	Path   string
	SHA256 [32]byte
	Size   int64
	// Trashed says the item is in the trash can: its row stays until it is removed for good.
	Trashed      bool
	Package      string
	Version      string
	Architecture string
	Source       string
	// Control is the normalized paragraph (R-DEB-007).
	Control     string
	Coordinates []Coordinate
}

// UploadInput is a package file to record in the transaction that writes its item (R-DEB-006).
type UploadInput struct {
	// Binary holds the repository and item ids, the identity, the normalized paragraph and the requested coordinates.
	Binary
	// Actor is the principal id of the upload, "" for none.
	Actor string
}

// UploadResult is what an upload recorded: whether the bytes are new, the coordinates the file has now, and the suites whose
// change_seq was raised, with the numbers the answer reports.
type UploadResult struct {
	// Created is false when the identical bytes were stored already and only coordinates were added.
	Created bool
	// Coordinates are all the coordinates of the file after the call; Added the ones it added.
	Coordinates []Coordinate
	Added       []Coordinate
	// Suites are the suites of Coordinates with their numbers after the call.
	Suites []SuiteSeq
}

// CoordinatesChange replaces the coordinates of a stored file (R-DEB-009).
type CoordinatesChange struct {
	RepoID      int64
	Path        string
	Coordinates []Coordinate
	Actor       string
}

// CoordinatesChanged is the outcome of a replacement: the file, what was added and removed, and the suites it raised.
type CoordinatesChanged struct {
	ItemID  int64
	SHA256  [32]byte
	Package string
	Version string
	Added   []Coordinate
	Removed []Coordinate
	Suites  []SuiteSeq
}

// RemovedFile is what the removal of a package file left to report: the identity the audit event names, and
// the suites whose content changed.
type RemovedFile struct {
	ItemID       int64
	Path         string
	SHA256       [32]byte
	Package      string
	Version      string
	Architecture string
	Suites       []string
	// VersionFiles is the number of files of the same package and version the repository still holds after the removal.
	VersionFiles int
}

// Published is a package file an upload stored (R-REPO-048, R-OPS-014): its event package.published carries what the guards of a first
// version decided.
type Published struct {
	// RepoKey is "<projectKey>/<repoKey>".
	RepoKey string
	Path    string
	Package string
	Version string
	SHA256  [32]byte
	Size    int64
	// Actor is the principal id of the upload.
	Actor string
	// Claim is the outcome of the namespace auto claim of the name's first version, "" for a later upload.
	Claim string
	// ShadowUndetermined says that a remote member of a containing virtual repository could not be asked whether it serves the name;
	// Shadowed are the virtual repositories and the remote members that serve it, uploaded on the strength of manage.
	ShadowUndetermined bool
	Shadowed           []ShadowPair
	// Unit is the version the file's path names (<package>@<version>), the unit the audit log joins the upload's events by (R-OPS-056).
	Unit string
	// CopiedFrom is the source repository ("<projectKey>/<repoKey>") of a file a copy stored (R-STOR-019, Q-DEB-158), "" for an upload.
	CopiedFrom string
}

// CopyFile is a live file of a version that a copy takes (R-STOR-019, Q-DEB-158): its path and the identity its row gives. Described is
// false for a file a remote cached whose row the describe job has not written yet (R-DEB-037).
type CopyFile struct {
	Path                                   string
	Described                              bool
	Package, Version, Architecture, Source string
}

// ShadowPair names a virtual repository and its remote member that serves a name.
type ShadowPair struct {
	Virtual, Remote string
}

// PackageDeleted is the data of the audit event deb.package.deleted (R-DEB-013).
type PackageDeleted struct {
	RepoID  int64
	RepoKey string
	RemovedFile
	Actor string
	// Unit is the package the file's path names, the unit of a delete the audit log joins the act's events by (R-OPS-056).
	Unit string
}

// CoordinatesChangedEvent is the data of the audit event deb.coordinates.changed with its journal entry (R-DEB-009, Q-DEB-302): what the
// change added and removed, and the coordinates the file has after it, which a restore's replay sets again.
type CoordinatesChangedEvent struct {
	RepoID  int64
	RepoKey string
	Path    string
	SHA256  [32]byte
	Added   []Coordinate
	Removed []Coordinate
	// Coordinates are every coordinate of the file after the change.
	Coordinates []Coordinate
	Actor       string
}

// Suite is the state of one suite of a repository (deb_suites), as the index state read reports it (R-DEB-014).
type Suite struct {
	RepoID      int64
	Suite       string
	ChangeSeq   int64
	BuiltSeq    int64
	Generation  int64
	ReleaseDate *time.Time
	PublishedAt *time.Time
	State       string
	Reason      string
	// Inputs is the fingerprint of each member's input of a virtual suite (R-DEB-026).
	Inputs    json.RawMessage
	CheckedAt *time.Time
	// SignedBy are the fingerprints of the keys that signed the current generation.
	SignedBy []string
	// Components are the components the current generation lists, in order (the index state read, Q-DEB-152); none before the first
	// build.
	Components []string
	// Hold is the token of the suite's hold as the build's snapshot read it, "" for none: a restore's replay took a file out that its
	// index files name, and they are not served before this build published (Q-ARCH-1534).
	Hold string
	// DirtySince is the time of the first change no build has published yet (R-DEB-010); nil when there is none.
	DirtySince *time.Time
	// MergedDates is, for a virtual suite, the Date of each remote member's release its last build merged, by the member's full name
	// (the index state read, H-727); nil for a local suite and before the first build.
	MergedDates map[string]time.Time
}

// IndexKey is a file listed in a component of a suite as a build reads it in its snapshot (R-DEB-010): what decides which indexes list it
// and where, without its paragraph, which the build reads when it writes them (IndexEntry).
type IndexKey struct {
	ItemID       int64
	Component    string
	Architecture string
	Package      string
	Version      string
	// Filename is the canonical pool path, Bytes what the file's paragraph adds to an index (R-DEB-009).
	Filename string
	Bytes    int64
}

// IndexEntry is one paragraph of an index a build writes: the file's normalized paragraph and the fields the index computes from
// the item (R-DEB-011).
type IndexEntry struct {
	Architecture string
	Package      string
	Version      string
	Control      string
	// Filename is the canonical pool path; Size, MD5 and SHA256 are the item's blob's.
	Filename string
	Size     int64
	MD5      string
	SHA256   string
}

// BuildSuite is one suite of a build as its snapshot read it (R-DEB-010): its sequence numbers, the keys of the files it lists and the
// generations published so far.
type BuildSuite struct {
	Suite Suite
	Keys  []IndexKey
	// Generations are the suite's published generations, oldest first; the one with SupersededAt nil is the current one.
	Generations []GenerationRow
	// Now is the database time of the snapshot.
	Now time.Time
}

// GenerationRow is a published generation of a suite as retention reads it (deb_generations).
type GenerationRow struct {
	Generation   int64
	SupersededAt *time.Time
	// Files maps the path of each index file relative to dists/<suite>/ to its SHA-256 (hex).
	Files map[string]string
}

// GenerationRecord is the outcome of a build for one suite, written in the publication's transaction (R-DEB-010, R-DEB-012).
type GenerationRecord struct {
	RepoID      int64
	Suite       string
	ReadSeq     int64
	Generation  int64
	ReleaseDate time.Time
	// PrevGeneration is the generation the build started from; the record applies only while the suite still has it.
	PrevGeneration int64
	// Full says the build is a full one (a reindex, a restore): it publishes also when the suite has been built up to the number it read.
	Full bool
	// Files maps the path relative to dists/<suite>/ to the SHA-256 (hex) of the index file.
	Files    map[string]string
	SignedBy []string
	// Inputs is what a virtual build compared (R-DEB-026), stored with the generation; nil for a local suite.
	Inputs json.RawMessage
	// DropGenerations are the generations retention gives up; their rows go.
	DropGenerations []int64
	// Drop removes the suite instead (a full build of a suite without files, R-DEB-014); Files and SignedBy are empty then.
	Drop bool
}

// BuildFailure is a build that published nothing for a suite: the suite keeps its generation and gets state failed with the reason.
type BuildFailure struct {
	RepoID  int64
	Suite   string
	ReadSeq int64
	Reason  string
}

// Release is the stored release document of a release directory of a remote (deb_remote_releases).
type Release struct {
	RepoID      int64
	Dir         string
	Document    string
	SHA256      [32]byte
	ReleaseDate *time.Time
	ByHash      bool
	VerifiedBy  string
	StoredAt    time.Time
	// Upstream is the address the document was fetched from, or whose upstream has no such suite; "" when the record names none. Set by the
	// reads of a directory's release (RemoteStore.Release, Releases).
	Upstream string
	// Stored is set by the reads of a directory's release (RemoteStore.Release, Releases) when the document's cache entry is stored: the cache
	// cleanup removes the entry and keeps the record (storage.md R-STOR-045, Q-STOR-788), and
	// the parse fetches the release again before it reads the indexes a record without its document names.
	Stored bool
}

// RemovedIndex is a copy of a parsed index the remote no longer holds (storage.md R-STOR-045, Q-STOR-788): a plain copy by the
// canonical path of the index without its compression suffix (Base, "dists/bookworm/main/binary-amd64/Packages"), or a by-hash copy
// by the directory that holds by-hash/ (Folder, "dists/bookworm/main/binary-amd64") and the SHA-256 its path names. The rows of the
// index go when no other copy of it is stored.
type RemovedIndex struct {
	Base   string
	Folder string
	SHA256 [32]byte
}

// ReleaseFile is one file a release lists: its path relative to the release directory, its SHA-256 and its size.
type ReleaseFile struct {
	Path   string
	SHA256 [32]byte
	Size   int64
}

// UpstreamKeys are the keys a remote verifies its upstream's releases with, as its settings hold them (R-DEB-020). Two values are equal
// when a release that verified under one is verified under the other.
type UpstreamKeys struct {
	// Armored is deb.upstreamKeys, trimmed; "" for none.
	Armored string
	// AcceptExpired is deb.acceptExpiredKeys: a key that has expired since verifies what it signed while it was valid.
	AcceptExpired bool
}

// Set says that the remote has keys.
func (k UpstreamKeys) Set() bool { return k.Armored != "" }

// Upstream is what a release is recorded under: the address it was fetched from, remote.url as the request was built from it, and the
// keys it was verified with. What a repository's settings hold is one as well.
type Upstream struct {
	URL  string
	Keys UpstreamKeys
	// AcceptExpiredReleases is deb.acceptExpiredReleases: the Valid-Until of a release is not asked (Q-DEB-23060).
	AcceptExpiredReleases bool
}

// ReleaseRecord is a release document a fill stores (R-DEB-019, R-DEB-020): the anti-rollback decision is made on it in OnFill.
type ReleaseRecord struct {
	RepoID      int64
	Dir         string
	Document    string
	SHA256      [32]byte
	ReleaseDate time.Time
	ByHash      bool
	// Upstream is the address the document was fetched from; the rollback floor is that address's (Q-DEB-45090).
	Upstream string
	// KeysSet says that the remote has deb.upstreamKeys, so the anti-rollback rule applies and an unverified record is not used.
	KeysSet bool
	// VerifiedBy is the fingerprint that verified the document, "" when the remote has no upstreamKeys or the document is not
	// verified yet (a Release waits for its Release.gpg).
	VerifiedBy string
	// AcceptExpired says that VerifiedBy was found under deb.acceptExpiredKeys: the record is refused when the setting was switched off
	// since (Q-DEB-7390).
	AcceptExpired bool
	// DateWaived says that the document has a Valid-Until nobody asked, under deb.acceptExpiredReleases: a verification is refused when the
	// setting was switched off since (Q-DEB-91000).
	DateWaived bool
	// Files are the files the release lists with their SHA-256 (the checksum section of the document); they name the index files
	// the remote serves (R-DEB-021). They are kept only from a document that is usable: verified when KeysSet.
	Files []ReleaseFile
	// Absent records that the upstream has no such suite (Q-DEB-41): of the other fields only RepoID, Dir, Upstream and AskedAt count.
	Absent bool
	// AskedAt is when the upstream was asked for the documents of an absent suite, the earlier of the two times: the record carries it, not
	// the time of its write.
	AskedAt time.Time
}

// Earlier is the earlier of the times the two release documents of a suite were asked for.
func Earlier(a, b time.Time) time.Time {
	if b.Before(a) {
		return b
	}
	return a
}

// Usable says that the record may name index files: the remote has no keys, or a key verified the document.
func (r ReleaseRecord) Usable() bool { return !r.KeysSet || r.VerifiedBy != "" }

// ReleaseDecision is the answer to a ReleaseRecord: whether the document is stored (FillReplaceStored) or kept out as older than the
// floor (R-DEB-019).
type ReleaseDecision struct {
	Stored     bool
	RolledBack bool
	// Moved says that nothing is recorded because the document came from an address the repository has left (Q-DEB-45090).
	Moved bool
	// Parses is the number of parse jobs the record enqueued for indexes the new release changed (Q-DEB-36).
	Parses int
}

// IndexRef is the index of a release the remote parses: Path is the canonical path relative to the release directory without the
// compression suffix ("main/binary-amd64/Packages"), File the listed variant the job reads (the one it prefers) and SHA256 its digest.
type IndexRef struct {
	Path   string
	File   string
	SHA256 [32]byte
	Size   int64
}

// Entry is one parsed row of a remote's index (deb_remote_entries): the digest and size the index lists for a path.
type Entry struct {
	Dir          string
	IndexPath    string
	Package      string
	Version      string
	Architecture string
	Path         string
	SHA256       [32]byte
	Size         int64
	// Description is the row's short description as the parse kept it (R-DEB-036); only the upstream catalogue's read of the rows
	// of a name fills it (remote-curation.md R-CUR-028).
	Description string
}

// NameScope is the scope a remote is asked about a name in (Q-DEB-37): the suites, components and architectures the virtual
// repository serves, or those of a mirror.
type NameScope struct {
	RepoID        int64
	Name          string
	Suites        []string
	Components    []string
	Architectures []string
	// KeysSet says that the remote has deb.upstreamKeys: only a verified release settles a suite.
	KeysSet bool
	// Upstream is the address the remote has now: only a release or an 'absent' record of it settles a suite.
	Upstream string
	// NotFoundTTL is the remote's not-found period: an 'absent' record older than it, and than a minute, counts as unknown (Q-DEB-41).
	NotFoundTTL time.Duration
}

// NameAnswer is what the stored rows say of a name in a scope (R-DEB-023): Served, a parsed row of the scope lists it; Known, every suite is
// settled. Releases are the stored release documents the settled suites go by, one each. Former are, of an answer that is not known, the
// indexes the releases of the scope list anew and whose rows are of the file before; none where one of the scope never had rows or a suite
// is unsettled for another reason.
type NameAnswer struct {
	Served, Known bool
	Releases      []string
	Former        []FormerIndex
}

// FormerIndex is a parsed index whose release lists another file by now: its path from the root of the archive, and the time its rows count
// for (deb_remote_indexes.parsed_at).
type FormerIndex struct {
	Path     string
	ParsedAt time.Time
}

// MirrorScope is what a mirror keeps of an archive (R-DEB-024): the suites, components and architectures of a pass.
type MirrorScope struct {
	RepoID        int64
	Suites        []string
	Components    []string
	Architectures []string
	// Translations are the languages of the i18n/Translation-<language> files a pass keeps.
	Translations []string
	Sources      bool
	// AnyIndex widens the scope to every suite whose stored release a key verifies and every binary index parsed below it, whatever
	// Suites, Components and Architectures say: the files of one version a download ahead looks for (remote-curation.md R-CUR-011).
	AnyIndex bool
	// Index narrows the scope to one of its indexes; nil is all of them.
	Index *MirrorIndex
}

// MirrorIndex is one index of a mirror's scope: the canonical path (without a compression suffix) in the release of a suite.
type MirrorIndex struct{ Suite, Path string }

// Dir is the release directory of the suite.
func (x MirrorIndex) Dir() string { return "dists/" + x.Suite }

// VirtualInputs are what a build of a virtual repository reads in its snapshot (R-DEB-026): the repository's own suites with their
// generations, and the published generations of its local members.
type VirtualInputs struct {
	// Now is the database time of the snapshot.
	Now time.Time
	// Suites are the suites the virtual repository has.
	Suites []VirtualSuite
	// Locals maps the id of a local member to its published suites.
	Locals map[int64][]LocalSuite
}

// VirtualSuite is a suite row of a virtual repository with what its last build compared (Inputs, CheckedAt) and its generations.
type VirtualSuite struct {
	Suite       Suite
	Generations []GenerationRow
}

// HeldFile is a package file of a remote member that a virtual repository keeps listing after the member's upstream index dropped it
// (R-DEB-025, Q-REPO-494): its path below the member (the member's Filename) and the SHA-256 (hex) its paragraph names.
type HeldFile struct {
	Path   string `json:"path"`
	SHA256 string `json:"sha256"`
}

// RecordedCandidate is a package file a remote member holds that an index of a suite and component listed when the member cached it
// (deb_remote_coordinates, R-DEB-025): what a virtual repository may list of it when no member lists it now.
type RecordedCandidate struct {
	ItemID                         int64
	Package, Version, Architecture string
}

// RecordedFile is the paragraph of a recorded package file a virtual repository lists (R-DEB-025): the control paragraph of its row,
// its path below the member, and the size and digests (hex) of its blob.
type RecordedFile struct {
	ItemID      int64
	Path        string
	Control     string
	Size        int64
	MD5, SHA256 string
}

// LocalSuite is the published generation of one suite of a local member: the number and Date of its Release and the index files it names
// (path relative to dists/<suite>/ to SHA-256).
type LocalSuite struct {
	Suite      string
	Generation int64
	Date       *time.Time
	Files      map[string]string
	// Withheld says that a restore's replay took a file out that this generation names: no virtual repository merges it before the next
	// build (Q-ARCH-1534).
	Withheld bool
}

// VersionView is what a package screen shows of one version (R-DEB-030).
type VersionView struct {
	VersionID     int64
	Architectures []string
	Coordinates   []Coordinate
	Description   string
	Fields        map[string]string
	// Licenses are the licences of the copyright file of the version's first file, as the reader of its data archive kept them.
	Licenses []string
	// Scripts are the names of the maintainer scripts of the version's files (R-DEB-3980), each once; ScriptsRead is false until the
	// current reader has read the scripts of every file, and then nothing is said of them.
	Scripts     []string
	ScriptsRead bool
}

// RepositoryMeta is the key, class and upstream of a repository as a virtual build names its members.
type RepositoryMeta struct {
	ID      int64
	Project string
	Key     string
	Class   string
	Format  string
	// URL is remote.url of a remote repository: its upstream identity (R-REPO-011, Q-DEB-43).
	URL string
}

// The states of the reading of a package file's data archive (R-DEB-039, the column deb_contents.state); a file without a row is
// ContentsPending.
const (
	ContentsPending = ""
	ContentsRead    = "read"
	ContentsRefused = "refused"
)

// ContentsHead is what the reader kept of one package file of a version, without its texts and its file list (R-DEB-039).
type ContentsHead struct {
	Architecture   string
	ItemID         int64
	State          string
	Reason, Detail string
	DocLink        string
	// FileCount counts every entry of the archive that is not a directory.
	FileCount int
	ReadAt    time.Time
}

// ContentsTexts are the changelog and the copyright file the reader kept of one package file, each empty where the package has none.
type ContentsTexts struct {
	Changelog          string
	ChangelogFile      string
	ChangelogTruncated bool
	Copyright          string
	CopyrightTruncated bool
	Licenses           []string
}

// ContentsFile is one entry of a kept file list: the path, the declared size of a regular file, the kind ("" for a regular file,
// "link", "hardlink", "special") and the target a link names.
type ContentsFile struct {
	Path   string `json:"p"`
	Size   int64  `json:"s,omitempty"`
	Kind   string `json:"k,omitempty"`
	Target string `json:"t,omitempty"`
}

// ContentsPage is a page of a kept file list, the length of the whole list and the number of its entries that match the filter.
type ContentsPage struct {
	Files         []ContentsFile
	Kept, Matched int
}
