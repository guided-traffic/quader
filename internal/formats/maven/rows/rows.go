// Package rows holds the values that cross the Maven format's data port (formats/maven.md R-MVN-006, R-MVN-008, R-MVN-012): the format
// (internal/formats/maven) and its data port (internal/formatdata/maven) both import it, and it imports nothing of either. It is a leaf.
package rows

import "time"

// File is a row of maven_files: one file a local repository took at a path of the layout (R-MVN-003), a release's, a snapshot build's
// or a signature beside one. It stays when the file is removed, as the tombstone of its bytes: a path takes the bytes it held once and
// no others (R-MVN-006, Q-MVN-6).
type File struct {
	RepoID int64
	// Path is the canonical path below the repository's root.
	Path string
	// GroupID, ArtifactID and Version are the coordinates of the version folder; Version is the snapshot version, `4.3-SNAPSHOT`, for a
	// build's file.
	GroupID, ArtifactID, Version string
	// BuildNumber and BuildTime are a snapshot build's stamp (R-MVN-008); BuildNumber is 0 for a release's file.
	BuildNumber int
	BuildTime   time.Time
	// Classifier is empty for the main file; Extension is the file's, `jar.asc` for a signature as Maven names its kind.
	Classifier, Extension string
	SHA256                [32]byte
	// StoredAt is when the bytes were stored; a write sets it to the transaction's time.
	StoredAt time.Time
	// Removed says that no item holds the path: the row is the tombstone of its bytes.
	Removed bool
}

// Build is a row of maven_builds: one build of a snapshot version, the files that share its stamp (R-MVN-008).
type Build struct {
	RepoID                       int64
	GroupID, ArtifactID, Version string
	Number                       int
	// Time is the stamp's time, the client's; StoredAt when its first file was stored.
	Time     time.Time
	StoredAt time.Time
	// Uploader is the principal that stored its first file, "" for none.
	Uploader string
}

// Published is the event package.published of a deploy that stored a file (R-MVN-006): the file, the auto claim's outcome and the
// shadowing check's for the package's first version.
type Published struct {
	RepoKey string
	// Package is `groupId:artifactId`; Version the version folder's version.
	Package, Version string
	// Path is the file's canonical path.
	Path   string
	SHA256 [32]byte
	Size   int64
	Actor  string
	// Claim is the outcome of the name's auto claim, "" when the file did not create the package's first version.
	Claim string
	// ShadowUndetermined says that the shadowing check of the first version could not determine its answer; Shadowed are the pairs of a
	// virtual repository and its remote member whose package the deploy shadows (R-REPO-048).
	ShadowUndetermined bool
	Shadowed           []ShadowPair
}

// ShadowPair names a virtual repository and its remote member, both "<project>/<key>".
type ShadowPair struct{ Virtual, Remote string }
