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

// Document is a metadata document a remote repository stores: its canonical path and variant, when the upstream last confirmed it,
// and its content.
type Document struct {
	Path, Variant string
	ValidatedAt   time.Time
	Body          []byte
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
// R-HF-004): the model info (Info), the refs (Refs) and every model info at a revision, the paths below Revisions. A cleanup rule's
// protection reads them; the pages of a commit's listing are not among them.
type RefsQuery struct {
	Info, Refs, Revisions string
}

// The rows of a local repository (formats/huggingface.md R-HF-020, migration 00268): a commit on its version row, the files of its
// listing, and the branches and tags of its model.

// LocalCommit is a commit of a local repository as the routes read it: its version row's id, its ID and its parent's ("" for a model's
// first commit), its summary and description, the time of its version and the time of its model's first live commit.
type LocalCommit struct {
	VersionID            int64
	Commit, Parent       string
	Summary, Description string
	CreatedAt            time.Time
	ModelCreatedAt       time.Time
}

// LocalFile is a file of a commit's listing: its path, size and SHA-256, and the git blob SHA-1 of a regular file; GitSHA1 is nil for an
// LFS file.
type LocalFile struct {
	Path    string
	Size    int64
	SHA256  [32]byte
	GitSHA1 *[20]byte
}

// NewLocalCommit is a commit to record on its version row (RepoID, VersionID) with its listing.
type NewLocalCommit struct {
	RepoID, VersionID    int64
	Model                string
	Commit, Parent       string
	Summary, Description string
	Files                []LocalFile
}

// The kinds of a name of a commit.
const (
	KindBranch = "branch"
	KindTag    = "tag"
)

// LocalRef is a branch or a tag of a model and the commit it names, with that commit's version row.
type LocalRef struct {
	Name, Kind string
	Commit     string
	VersionID  int64
	Message    string
	CreatedAt  time.Time
}

// MaxLocalRefs bounds the branches and tags of a model the routes read: the bound of a remote's refs (R-HF-016).
const MaxLocalRefs = 10_000

// Shadowed is a model's first create in a local repository that shadows a remote member's model in virtual repositories, on the
// strength of manage (repositories-and-proxy.md R-REPO-048): the repository's key, the model, the actor's id and the pairs of a virtual
// repository and its remote member that serves the model.
type Shadowed struct {
	RepoKey, Model, Actor string
	Pairs                 []ShadowPair
}

// ShadowPair names a virtual repository and the remote member of it that serves the model.
type ShadowPair struct {
	Virtual, Remote string
}
