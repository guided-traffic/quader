// Package rows holds the values of the huggingface format's data port (Q-ARCH-193): a metadata document a remote stores, as the
// screens read it (formats/huggingface.md R-HF-014), and the bounds of that read. The format (internal/formats/huggingface) and its data
// package (internal/formatdata/huggingface) share them; the package imports nothing but the standard library.
package rows

import "time"

// The bounds of what the screens read of a model's stored documents: a model of a few hundred commits, each with the pages of its
// listing, and its branches and tags; and the content of those kept, the bound of one commit's listing (R-HF-016).
const (
	MaxDocuments     = 10_000
	MaxDocumentBytes = 64 << 20
)

// The bounds of what one call reads to name the commits of a list's rows (R-HF-014, api-and-ui.md R-UI-283), which a screen asks again every
// few seconds: the documents looked at per model, the largest one read, which is the largest the replica's cache of documents keeps, and
// the content of all the models of the call, a quarter of that cache.
const (
	MaxNameDocuments = 1_000
	MaxNameDocument  = 1 << 20
	MaxNameBytes     = 8 << 20
)

// NameBudget is what is left of MaxNameBytes in one call; its zero value has read nothing.
type NameBudget struct{ read int64 }

// Admit reports whether the documents of a model, found by their sizes, are read within the bounds, and counts them where they are. The
// documents of a model name its commits together, so a model is read whole or not at all.
func (b *NameBudget) Admit(found int, sizes []int64) bool {
	if found > MaxNameDocuments {
		return false
	}
	read := b.read
	for _, n := range sizes {
		if read += n; n > MaxNameDocument || read > MaxNameBytes {
			return false
		}
	}
	b.read = read
	return true
}

// Commit is a commit of a package of a repository, stored or not.
type Commit struct {
	Package, ID string
}

// Document is a metadata document a remote repository stores: its canonical path and variant, when the upstream last confirmed it,
// and its content.
type Document struct {
	Path, Variant string
	ValidatedAt   time.Time
	// GoneAt is when the upstream first answered that the document it once served exists no longer, since the last invalidation; zero
	// while it does. Only RefDocuments reads it.
	GoneAt time.Time
	Body   []byte
}

// LatestQuery names, for a version of a model (its row id), the paths of the model's documents that name its default branch's commit:
// the model info, the refs and the model info at revision main (formats/huggingface.md R-HF-014).
type LatestQuery struct {
	VersionID        int64
	Info, Refs, Main string
}

// LatestFacts is what names a model's latest commit in the repository that holds a version of it: the stored documents of its
// LatestQuery, and the stored commit with the newest recorded upstream date ("" when none records one).
type LatestFacts struct {
	Documents []Document
	Newest    string
}

// RefsQuery names the paths of a model's stored documents that name its commits by a branch, a tag or a revision (formats/huggingface.md
// R-HF-004): the model (Model), its model info (Info), its refs (Refs) and every model info at a revision, the paths below Revisions. A
// cleanup rule's protection reads them; the pages of a commit's listing are not among them.
type RefsQuery struct {
	Model, Info, Refs, Revisions string
}

// The rows of a local repository (formats/huggingface.md R-HF-020, R-HF-045, migrations 00268 and 00318): a commit on its version row,
// the files of its listing, and the branches and tags of its package, a model or a dataset (its package name, datasets/{id}).

// LocalCommit is a commit of a local repository as the routes read it: its version row's id, its ID and its parent's ("" for a model's
// first commit), its summary and description, the time of its version and the time of its package's first live commit.
type LocalCommit struct {
	VersionID            int64
	Commit, Parent       string
	Summary, Description string
	CreatedAt            time.Time
	PackageCreatedAt     time.Time
}

// LocalFile is a file of a commit's listing: its path, size and SHA-256, and the git blob SHA-1 of a regular file; GitSHA1 is nil for an
// LFS file.
type LocalFile struct {
	Path    string
	Size    int64
	SHA256  [32]byte
	GitSHA1 *[20]byte
}

// StoredFile is a file of a package's live commit found by its SHA-256 (R-HF-027, R-HF-025): its commit, its path in the commit and the
// size of its live item.
type StoredFile struct {
	Commit, Path string
	Size         int64
}

// NewLocalCommit is a commit to record on its version row (RepoID, VersionID) with its listing.
type NewLocalCommit struct {
	RepoID, VersionID    int64
	Package              string
	Commit, Parent       string
	Summary, Description string
	Files                []LocalFile
}

// The kinds of a name of a commit.
const (
	KindBranch = "branch"
	KindTag    = "tag"
)

// LocalRef is a branch or a tag of a package and the commit it names, with that commit's version row. Message is a tag's, which a read of
// one name and LocalNames carry and a list does not.
type LocalRef struct {
	Name, Kind string
	Commit     string
	VersionID  int64
	Message    string
	CreatedAt  time.Time
}

// CommitName is what names a commit of a local repository in a list (R-HF-014): some of the branches and tags on it, Name and Kind of each
// set, and its time.
type CommitName struct {
	Refs []LocalRef
	At   time.Time
}

// LocalView is what the screens name a local commit by (formats/huggingface.md R-HF-037): its summary and the branches and tags that
// name it now, by kind and name (Name and Kind of each LocalRef set).
type LocalView struct {
	Summary string
	Names   []LocalRef
}

// MaxLocalRefs bounds the branches and tags of a package, the bound of a remote's refs (R-HF-016): a write that would pass it is refused
// (R-HF-026, Q-HF-185), so what reads them never meets more.
const MaxLocalRefs = 10_000

// Published is a commit of a package in a local repository, the publish of a version (formats/huggingface.md R-HF-022, Q-HF-117): the
// repository's key, the package (a model's ID or a dataset's datasets/{id}), the commit, the actor's id and the commit's files, and with
// a package's first commit (its create) the guards of a first version (audit.PublishGuards): the outcome of the repository's auto claim,
// whether the shadowing check could not be determined, and the pairs of a virtual repository and its remote member that serves the
// package when the create shadows it on the strength of manage (repositories-and-proxy.md R-REPO-048).
type Published struct {
	RepoKey, Package, Commit, Actor string
	Files                           []LocalFile
	Claim                           string
	ShadowUndetermined              bool
	Shadowed                        []ShadowPair
}

// ShadowPair names a virtual repository and the remote member of it that serves the package.
type ShadowPair struct {
	Virtual, Remote string
}
