// Package rows holds the values that cross the data port of the RubyGems format (Q-ARCH-193, formats/rubygems.md R-GEMS-005,
// R-GEMS-009, R-GEMS-010, R-GEMS-012): the gem of a local repository with the MD5 of its info as served, a file of a version with its
// kept specification and its line of the compact index, a change of a version's yank, the published event and what the screens read of
// a version's files. The format
// (internal/formats/rubygems) declares the port and internal/formatdata/rubygems implements it; both import this leaf, so that neither
// imports the other.
//
//	rubygems_gems   (repo, fold)                    the spelling, the info MD5
//	rubygems_files  (repo, fold, version, platform) the SHA-256, the specification, the info line, the yank, the state
//
// The fold is the key of a gem's rows, one of two: in a local repository the name folded to lower case, which holds one spelling of a name
// ignoring case (Q-GEMS-6), in a remote the name as its upstream writes it (Q-GEMS-38910).
//
// It is a leaf: it imports the standard library only.
package rows

import "time"

// The states of a file's row (R-GEMS-010, R-GEMS-013): served, in the trash with its item, or the tombstone of a deleted file, which
// keeps its SHA-256 and its line so that the same file, and the same build, take no other bytes.
const (
	StateLive    = "live"
	StateTrashed = "trashed"
	StateDeleted = "deleted"
)

// Ruby is the platform of a pure-Ruby gem as the rows keep it.
const Ruby = "ruby"

// NoSpec is the kept specification of a file Quader did not read (File.Unread): none of its members.
const NoSpec = "{}"

// Gem is a gem name a repository holds or held: its spelling, the key of its rows and the MD5 of its info file as served, "" while no file
// of it is listed.
type Gem struct {
	RepoID  int64
	Fold    string
	Name    string
	InfoMD5 string
}

// File is a file of a gem version: the .gem of one platform, or of one platform and Ruby.
type File struct {
	RepoID int64
	// Fold is the gem's key, Name its spelling.
	Fold, Name string
	// Version is the version as RubyGems writes it; Platform the last part of its file name: Ruby for a pure gem, else its platform or
	// the file's content address, in a remote and in what was copied from one also the upstream's own spelling of the platform (Q-GEMS-63).
	Version, Platform string
	SHA256            [32]byte
	Size              int64
	// Prerelease is the version's: a version with a letter.
	Prerelease bool
	// Spec is the kept specification as JSON (gemfile.Spec); set where it is written and where Spec reads it, nil elsewhere.
	Spec []byte
	// Unread says that Quader did not read the .gem, a remote's alone (R-GEMS-017): the row holds what its path, its bytes and its
	// upstream's line say, Spec is NoSpec, and no document Quader writes lists the file.
	Unread bool
	// Line is the file's line of the gem's info file, without its "\n".
	Line string
	// Attestations says that the push kept Sigstore bundles beside the file (R-GEMS-009).
	Attestations bool
	Yanked       bool
	YankReason   string
	State        string
	PublishedAt  time.Time
	// RemovedAt is when the file went to the trash or became a tombstone; zero for a live one.
	RemovedAt time.Time
}

// InIndex reports whether an index lists the file: a live file of an unyanked version (R-GEMS-005, R-GEMS-012) that Quader read
// (R-GEMS-017).
func (f File) InIndex() bool { return f.State == StateLive && !f.Yanked && !f.Unread }

// IndexLines are the lines of those of the files an index lists, in their order.
func IndexLines(files []File) []string {
	var out []string
	for _, f := range files {
		if f.InIndex() {
			out = append(out, f.Line)
		}
	}
	return out
}

// Listed is a file of a version the repository lists: a live file, not yanked, that Quader read, with its gem's spelling and info
// MD5.
type Listed struct {
	Fold, Name, InfoMD5 string
	Version, Platform   string
	Prerelease          bool
}

// YankChange is a change of the yank of a version's live files: Files names them by the last part of their file names, Platform is the
// platform the change was asked for, "" for the whole version. Actor is the principal of the change, RepoKey the repository's qualified
// name; both and Platform go to the audit event.
type YankChange struct {
	RepoID     int64
	RepoKey    string
	Fold, Name string
	Version    string
	Files      []string
	Platform   string
	Yanked     bool
	Reason     string
	Actor      string
}

// ViewFile is a live file of a package version as the screens read it (R-GEMS-024): the last part of its file name, the .gem's SHA-256 and size, whether
// its push kept attestations, its yank, the specification's summary and, for a version's page, the kept specification as JSON
// (nil for a list, which reads the summary alone). A file Quader did not read (Unread) says nothing beyond its name, digest and size.
type ViewFile struct {
	VersionID    int64
	Platform     string
	SHA256       [32]byte
	Size         int64
	Unread       bool
	Attestations bool
	Yanked       bool
	YankReason   string
	Summary      string
	Spec         []byte
}

// VersionRef is a version of a gem in a repository, by the repository's qualified name and the gem's key.
type VersionRef struct {
	Repo, Fold, Version string
}

// AddressFile is a file whose name ends in a content address (names.Address), its gem's spelling, and what its specification says it is
// built for: the platform and the required Ruby as JSON.
type AddressFile struct {
	VersionRef
	Name         string
	Address      string
	Platform     string
	RequiredRuby []byte
}

// ShadowPair is a virtual repository and the remote member of it whose gem a first version shadows (R-REPO-048).
type ShadowPair struct {
	Virtual, Remote string
}

// CopiedFile is a file a copy stores in a target repository: the source's row of the gem's key there (FromFold), version and platform, with
// the target's key (Fold) and the yank it takes there.
type CopiedFile struct {
	FromRepoID, ToRepoID int64
	FromFold, Fold       string
	Version, Platform    string
	Yanked               bool
	YankReason           string
}

// Published is what package.published of a push or a copy records.
type Published struct {
	RepoKey, Name, Version, Platform, Path string
	SHA256                                 [32]byte
	Size                                   int64
	Actor                                  string
	// CopiedFrom is the source repository ("<project>/<key>") of a file a copy stored, "" for a push.
	CopiedFrom string
	// Claim is the auto claim's outcome of a first version, "" otherwise; ShadowUndetermined and Shadowed what its shadowing check found.
	Claim              string
	ShadowUndetermined bool
	Shadowed           []ShadowPair
}

// The files of a build of a virtual repository or of a remote with delivery rules (R-GEMS-020): the compact index's versions and names,
// the three specs files, and the build's state, the lines it serves per name, which the next run appends to.
const (
	BuildVersions        = "versions"
	BuildNames           = "names"
	BuildSpecs           = "specs.4.8.gz"
	BuildLatestSpecs     = "latest_specs.4.8.gz"
	BuildPrereleaseSpecs = "prerelease_specs.4.8.gz"
	BuildState           = "state"
)

// Blob is a stored blob: a remote's stored document or a file of a build.
type Blob struct {
	SHA256 [32]byte
	Size   int64
}

// Cursor is how far a build read a remote member's stored versions: the file's header line (its created_at), the offset up to which its
// lines were read, how many version entries they list, and the last line before the offset, which the next run finds there again before it
// reads on from it; a file that begins otherwise or holds another line there was written anew and is read whole.
type Cursor struct {
	Member  int64  `json:"member"`
	Header  string `json:"header"`
	Offset  int64  `json:"offset"`
	Entries int    `json:"entries"`
	Last    string `json:"last"`
}

// Build is the build of a repository's index (R-GEMS-020): the state it was made from (Fingerprint: the settings, rules and claims, and
// the members' stored states; Config: the settings, rules and claims alone), its members in the resolution order, the versions file's
// created_at, the cursors of its remote members, its files and when it was built. Failed is the fingerprint the last failed build was
// asked for and Failure its reason. A row of a repository whose first build failed has a zero BuiltAt.
type Build struct {
	RepoID              int64
	Fingerprint, Config string
	Members             []int64
	CreatedAt           time.Time
	Cursors             []Cursor
	Files               map[string]Blob
	BuiltAt             time.Time
	// Started is when the run that made the build began to read its members, for the store alone, which keeps how long the build took.
	Started         time.Time
	Failed, Failure string
}

// NameMembers are the members of a build by name, as a run changes them (R-GEMS-019, Q-GEMS-19941): the id of the member the name's
// versions line was made from, 0 for a name that versions still names and nobody serves any more (Q-GEMS-66970). Whole says that Members
// are every name of the build, whatever is stored; Rewritten that the run wrote versions anew, so that no name with 0 stays.
type NameMembers struct {
	Whole, Rewritten bool
	Members          map[string]int64
}

// Built reports whether the build stored its files.
func (b Build) Built() bool { return !b.BuiltAt.IsZero() }
