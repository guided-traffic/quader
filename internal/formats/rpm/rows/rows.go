// Package rows holds the values that cross the data port of the rpm format (Q-ARCH-193): the row of a package a local repository took
// with its rendered frames (formats/rpm.md R-RPM-005, R-RPM-009), a root's attached document and index state (R-RPM-011, R-RPM-012) and
// the event of a publish. It is a leaf: the standard library only, so that internal/formatdata/rpm and the format share the types
// without importing each other.
package rows

import "time"

// The states of a row: live, or with its file in the trash can (R-RPM-013). A file removed for good takes its row with it.
const (
	StateLive    = "live"
	StateTrashed = "trashed"
)

// ScriptFile is a live package file of a version with its architecture as its header says it, empty where no header of the file is read,
// whether it is a source package, and whether its scripts are read and it has none (R-RPM-8530).
type ScriptFile struct {
	Path, Arch        string
	Source, NoScripts bool
}

// PathVersion is the name and the <EVR>, its epoch included, a row gives the package file at a path, whose own name carries no epoch.
type PathVersion struct{ Path, Name, EVR string }

// Package is a row of rpm_packages: one package file of a local repository (R-RPM-009). What a root's metadata list of the package come
// from here and never from the file (R-RPM-005, R-RPM-012): the three entries are rendered once, at the upload, and stored as one zstd
// frame each.
type Package struct {
	ItemID, RepoID int64
	// VersionID is the package version the file belongs to; the removal hooks count a version's files by it (R-RPM-013).
	VersionID int64
	// Path is the file's path in the repository; Root the metadata root it is indexed in, "" for the depth 0 (R-RPM-002).
	Path, Root string
	// Name, EVR and Arch are the package's name, its <EVR> as R-RPM-004 writes it and its architecture ("src" for a source package);
	// NEVRA is name-epoch:version-release.arch with the epoch always written, the key of "a <NEVRA> once per root" (R-RPM-010).
	Name, EVR, Arch, NEVRA string
	// Source tells a source package; SourceRPM is a binary package's source package file name.
	Source    bool
	SourceRPM string
	// SHA256 is the file's digest, the pkgid of the metadata (R-RPM-003); Size its size.
	SHA256 [32]byte
	Size   int64
	// Primary, Filelists and Other are the package's entries of the three metadata files, one zstd frame each (Q-RPM-6).
	Primary, Filelists, Other []byte
	// PrimaryBytes, FilelistsBytes and OtherBytes are the entries' sizes uncompressed, KeptBytes what a reader keeps of the package's row
	// of primary: what the package counts against the bounds of its root (repodata.Sizes, Q-RPM-4250). Only a row being stored has them.
	PrimaryBytes, FilelistsBytes, OtherBytes, KeptBytes int64
	State                                               string
}

// Frames are the frames of a package a version is described by (R-RPM-026); Other is nil where it was not asked for.
type Frames struct{ Primary, Other []byte }

// Published is the event package.published of a publish (R-RPM-009).
type Published struct {
	RepoKey string
	Name    string
	Version string
	Path    string
	SHA256  [32]byte
	Size    int64
	Actor   string
	// Claim is the outcome of the name's auto claim, "" when the publish is not the name's first version.
	Claim string
	// ShadowUndetermined says that the shadowing check of the first version could not determine its answer; Shadowed are the pairs of a
	// virtual repository and its remote member whose package the publish shadows (R-REPO-048).
	ShadowUndetermined bool
	Shadowed           []ShadowPair
}

// ShadowPair names a virtual repository and its remote member, both "<project>/<key>".
type ShadowPair struct{ Virtual, Remote string }

// Document is an attached document of a root (R-RPM-011): comps.xml, modules.yaml or updateinfo.xml as uploaded.
type Document struct {
	Body   []byte
	SHA256 [32]byte
	// UploadedAt is the time of the upload that wrote it, the Last-Modified it is served with.
	UploadedAt time.Time
}

// Root is a metadata root of a local repository with its index state (R-RPM-012, R-API-090).
type Root struct {
	// Root is the root's directory, "" for the depth 0.
	Root                            string
	ChangeSeq, BuiltSeq, Generation int64
	// PublishedAt is the time the published generation is dated with (repomd.xml's revision); nil before the first build.
	PublishedAt *time.Time
	State       string
	Reason      string
	SignedBy    []string
}
