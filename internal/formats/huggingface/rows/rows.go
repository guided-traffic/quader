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
