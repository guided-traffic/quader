// Package rows holds the values that cross the data port of the conda format (Q-ARCH-193): the record of a file a local repository
// took (formats/conda.md R-CONDA-005), a name's shard (R-CONDA-010), the repository's index revision and the event of a publish. It is a
// leaf: the standard library only, so that internal/formatdata/conda and the format share the types without importing each other.
package rows

import "time"

// The states of a record: live, or with its file in the trash can (R-CONDA-011). A file removed for good takes its record with it.
const (
	StateLive    = "live"
	StateTrashed = "trashed"
)

// Record is a row of conda_records: one package file of a subdir (R-CONDA-005, R-CONDA-008). What an index lists of the file comes
// from here and never from the file.
type Record struct {
	ItemID, RepoID int64
	// Subdir and File are the file's path, `<subdir>/<file>`.
	Subdir, File string
	// Name, Version, Build and BuildNumber are the file's index.json's, as the file name repeats them.
	Name, Version, Build string
	BuildNumber          int64
	// SHA256 is the file's digest, by which a second upload of the path is told apart (Q-CONDA-6).
	SHA256 [32]byte
	// JSON is the record in the form Stored (condapkg.Record.JSON): compact, keys sorted, run_exports included.
	JSON []byte
	// Facts are the attributes the file gives its version, nil for a file whose about.json has no fact (Q-CONDA-52490): written by PutRecord,
	// read by VersionFacts alone.
	Facts []byte
	State string
}

// Revision is the repository's index revision (R-CONDA-010): raised by every commit, removal and restore, the key of a rendering.
// ChangedAt is its time, the created_at of a shard index and the time a shard written by it carries.
type Revision struct {
	Revision  int64
	ChangedAt time.Time
}

// Shard is a name's shard in a subdir as the commit wrote it (R-CONDA-006, R-CONDA-010): its compressed bytes and their SHA-256, the
// shard's name.
type Shard struct {
	RepoID       int64
	Subdir, Name string
	SHA256       [32]byte
	Body         []byte
}

// ShardEntry is one entry of a shard index: a name and its current shard's hash.
type ShardEntry struct {
	Name   string
	SHA256 [32]byte
}

// ViewFile is one live file of a package version as its page shows it (R-CONDA-022): the record as stored, when the file was stored, and
// whether a remote stored it unverified (Q-CONDA-41).
type ViewFile struct {
	VersionID    int64
	Subdir, File string
	JSON         []byte
	StoredAt     time.Time
	Unverified   bool
}

// Listed is one live file of a subdir by its name: what the caller's filter decides (R-CONDA-010). WrittenAt is when the current shard of
// the name was written.
type Listed struct {
	Name, File string
	WrittenAt  time.Time
}

// ListingPage is one page of the live files of a subdir, by name and file name.
type ListingPage struct {
	Files []Listed
	// More is whether the subdir may hold files after the last one here.
	More bool
}

// Classic is one live record of a subdir as the classic index lists it: the file name and the stored record.
type Classic struct {
	Name, File string
	JSON       []byte
}

// ClassicPage is one page of the records of a subdir's section, by file name, with the revision it was read at (the zero Revision for a
// repository that never stored a file).
type ClassicPage struct {
	Revision Revision
	Records  []Classic
	// More is whether the section may hold records after the last one here.
	More bool
}

// Published is the event package.published of a publish (R-CONDA-008).
type Published struct {
	RepoKey string
	Name    string
	Version string
	Path    string
	SHA256  [32]byte
	Size    int64
	Actor   string
	// Claim is the outcome of the name's auto claim, "" when the publish is not the name's first own version.
	Claim string
	// ShadowUndetermined says that the shadowing check of the first version could not determine its answer; Shadowed are the pairs of a
	// virtual repository and its remote member whose package the publish shadows (R-REPO-048).
	ShadowUndetermined bool
	Shadowed           []ShadowPair
	// CopiedFrom is the source repository of a copied file, "<project>/<key>"; "" for an upload.
	CopiedFrom string
}

// Copied is one file of a copy (R-CONDA-001): the source's item, the target's item linked to the same bytes, and the path and the digest
// both have.
type Copied struct {
	Source, Target int64
	Subdir, File   string
	SHA256         [32]byte
}

// ShadowPair names a virtual repository and its remote member, both "<project>/<key>".
type ShadowPair struct{ Virtual, Remote string }

// StoredDocument is an index a remote stores (R-CONDA-016): its path below the repository and its blob, which the shadowing check reads.
type StoredDocument struct {
	Path   string
	SHA256 [32]byte
	Size   int64
	// Lost says that a read found the blob missing or corrupt in the object store: it is read again once the index is stored again.
	Lost bool
}

// Build is the built classic index of a subdir of a virtual repository or of a remote with delivery rules (R-CONDA-018): the stored
// repodata.json.zst, the state of the members it was built from and when. Doc is the zero StoredDocument for a subdir whose first build
// failed; Failed is the fingerprint of the state the last failed build was asked for, and Failure its reason.
type Build struct {
	RepoID      int64
	Subdir      string
	Fingerprint string
	Members     []int64
	Doc         StoredDocument
	BuiltAt     time.Time
	Failed      string
	Failure     string
}

// Built reports whether the build holds an index.
func (b Build) Built() bool { return b.Doc.Size > 0 }

// IndexedName is a name of a local repository's subdir: one its records or its current shards list.
type IndexedName struct{ Subdir, Name string }
