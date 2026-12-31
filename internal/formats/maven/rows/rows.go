// Package rows holds the values that cross the Maven format's data port (formats/maven.md R-MVN-006, R-MVN-008, R-MVN-012, R-MVN-023)
// and the facts a version keeps, whose JSON both sides read: the format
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
	// Archetype marks the main JAR of an archetype, by the descriptor the store of the JAR read in it (R-MVN-4900).
	Archetype bool
	// StoredAt is when the bytes were stored; a write sets it to the transaction's time.
	StoredAt time.Time
	// Removed says that no item holds the path: the row is the tombstone of its bytes.
	Removed bool
}

// ArchetypeKey is the key the archetypes of a repository are read by; the zero key is before the first.
type ArchetypeKey struct{ GroupID, ArtifactID, Version, Path string }

// Archetype is a live JAR marked as an archetype's (File.Archetype), its build's stamp and its version's description, as the POM has it
// (R-MVN-4900).
type Archetype struct {
	ArchetypeKey
	BuildNumber int
	BuildTime   time.Time
	Description string
}

// MaxArchetypeDescription is the longest description, in bytes, a read of the archetypes returns; a longer one reads as "".
const MaxArchetypeDescription = 4096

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
	// Stamped says that a deploy of a base-version name opened the build with Quader's number and clock (R-MVN-028): only such a build
	// takes the uploader's next base-version files. A build a client stamped, a copied one and a remote's are not.
	Stamped bool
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
	// CopiedFrom is the source repository ("<projectKey>/<repoKey>") of a file a copy stored (formats/maven.md R-MVN-025), "" for a
	// deploy.
	CopiedFrom string
}

// ShadowPair names a virtual repository and its remote member, both "<project>/<key>".
type ShadowPair struct{ Virtual, Remote string }

// Facts are what a version keeps of its POM and its main JAR (formats/maven.md R-MVN-007, R-MVN-010, R-MVN-023), the version's
// attributes: what the screens, the dependencies, the runtime and the group's document read. A snapshot version keeps its newest
// build's POM, whose number Build holds.
type Facts struct {
	Packaging    string       `json:"packaging,omitempty"`
	Name         string       `json:"name,omitempty"`
	Description  string       `json:"description,omitempty"`
	URL          string       `json:"url,omitempty"`
	Parent       *Coordinates `json:"parent,omitempty"`
	Licenses     []License    `json:"licenses,omitempty"`
	SCM          *SCM         `json:"scm,omitempty"`
	Dependencies []Dependency `json:"dependencies,omitempty"`
	Relocation   *Relocation  `json:"relocation,omitempty"`
	// Build is the number of the snapshot build whose POM these are; 0 for a release.
	Build int `json:"build,omitempty"`
	// GoalPrefix and PluginName are what the upload read of the main JAR's plugin descriptor (R-MVN-010, Q-MVN-12), PluginBuild the
	// number of the snapshot build whose JAR it was (0 for a release): the group's document names the prefix of its newest version.
	GoalPrefix  string `json:"goalPrefix,omitempty"`
	PluginName  string `json:"pluginName,omitempty"`
	PluginBuild int    `json:"pluginBuild,omitempty"`
	// Java is the Java line the main JAR's classes need, "8" for class files of major version 52 (R-MVN-023, Q-MVN-20), JavaBuild the
	// number of the snapshot build whose JAR it was (0 for a release).
	Java      string `json:"java,omitempty"`
	JavaBuild int    `json:"javaBuild,omitempty"`
	// Processors are the classes the main JAR names as annotation processors (R-MVN-023), ProcessorsBuild the number of the snapshot build
	// whose JAR it was (0 for a release).
	Processors      []string `json:"processors,omitempty"`
	ProcessorsBuild int      `json:"processorsBuild,omitempty"`
}

// Coordinates are a POM's parent.
type Coordinates struct {
	GroupID    string `json:"groupId"`
	ArtifactID string `json:"artifactId"`
	Version    string `json:"version"`
}

// License is a POM's `<license>`.
type License struct {
	Name string `json:"name,omitempty"`
	URL  string `json:"url,omitempty"`
}

// SCM is a POM's `<scm>`.
type SCM struct {
	Connection          string `json:"connection,omitempty"`
	DeveloperConnection string `json:"developerConnection,omitempty"`
	URL                 string `json:"url,omitempty"`
	Tag                 string `json:"tag,omitempty"`
}

// Dependency is a `<dependency>` of a POM's `<dependencies>`, its coordinates with the POM's own properties applied where they resolve;
// Scope is as written, "" for Maven's default `compile`.
type Dependency struct {
	GroupID    string `json:"groupId"`
	ArtifactID string `json:"artifactId"`
	Version    string `json:"version,omitempty"`
	Type       string `json:"type,omitempty"`
	Classifier string `json:"classifier,omitempty"`
	Scope      string `json:"scope,omitempty"`
	Optional   bool   `json:"optional,omitempty"`
}

// Relocation is a POM's `distributionManagement/relocation`.
type Relocation struct {
	GroupID    string `json:"groupId,omitempty"`
	ArtifactID string `json:"artifactId,omitempty"`
	Version    string `json:"version,omitempty"`
	Message    string `json:"message,omitempty"`
}

// VersionRef names a stored version for the view (R-MVN-021): its id and the coordinates of its folder.
type VersionRef struct {
	ID                           int64
	GroupID, ArtifactID, Version string
}

// ViewVersion is what the screens read of a version: its attributes (the JSON of Facts), of each classifier and extension among its
// live files, the newest build's file, and of a snapshot version its earlier builds (R-MVN-009): at most as many as asked for, newest
// first, and the count of them all.
type ViewVersion struct {
	Attributes        []byte
	Files             []ViewFile
	EarlierBuilds     []ViewBuild
	EarlierBuildCount int
}

// MaxEarlierBuilds bounds the earlier builds a version page reads (R-MVN-009, R-MVN-021); ViewVersion.EarlierBuildCount names them all.
const MaxEarlierBuilds = 100

// ViewBuild is a live build of a snapshot version below its newest (R-MVN-009): its stamp, when its first file was stored, the name of
// the principal that stored it ("" for none) and the size of its live files.
type ViewBuild struct {
	Number   int
	Time     time.Time
	StoredAt time.Time
	Uploader string
	Size     int64
}

// The sweep of superseded snapshot builds (R-MVN-009, Q-MVN-27): maven.snapshotBuildSweep is off unless a repository turns it on, and
// its window maven.snapshotBuildRetentionDays holds DefaultSnapshotBuildRetentionDays, 1 to MaxSnapshotBuildRetentionDays. The format's
// settings schema names the same numbers; its unit test holds them together.
const (
	DefaultSnapshotBuildRetentionDays = 7
	MaxSnapshotBuildRetentionDays     = 3650
)

// ViewFile is a live file of a version: its path, classifier and extension (`jar.asc` for a signature), its build's stamp (0 and the
// zero time for a release's file) and its size, 0 while no item holds the path.
type ViewFile struct {
	Path, Classifier, Extension string
	BuildNumber                 int
	BuildTime                   time.Time
	Size                        int64
}
