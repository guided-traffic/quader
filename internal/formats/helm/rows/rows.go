// Package rows holds the values that cross the Helm format's data port (formats/helm.md R-HELM-005, R-HELM-006, R-HELM-010): the
// format (internal/formats/helm) and its data port (internal/formatdata/helm) both import it, and it imports nothing of either. It is a
// leaf.
package rows

import "time"

// The states of a version's row (the column helm_versions.state).
const (
	// StateLive is a version the repository serves.
	StateLive = "live"
	// StateTrashed is a version whose archive is in the trash: a restore brings it back.
	StateTrashed = "trashed"
	// StateDeleted is the tombstone of a deleted version: only its archive's bytes take the version again (R-HELM-010).
	StateDeleted = "deleted"
)

// Version is a row of helm_versions: one chart version of a local repository, live, in the trash or a tombstone.
type Version struct {
	RepoID int64
	// Name is the chart's name as written, the identity (R-HELM-003); Folded its case fold, which a name's case confusion is looked up
	// by (Q-HELM-3).
	Name, Folded string
	// Version is the canonical form (R-HELM-004), Display the version as the archive's Chart.yaml writes it.
	Version, Display string
	// SHA256 and Size are the archive's.
	SHA256 [32]byte
	Size   int64
	// Chart is the JSON of the facts of the archive's Chart.yaml that the index writes (R-HELM-007).
	Chart []byte
	// State is StateLive, StateTrashed or StateDeleted; a write records StateLive.
	State string
	// UploadedAt is when the archive was stored, the entry's `created`; a write sets it to the transaction's time.
	UploadedAt time.Time
	// Files is the JSON of the README and values read from the archive (chartarchive.Docs, R-HELM-021, Q-HELM-42); written by
	// an upload and by a remote's fill, with why the archive was not taken where an upload would refuse it (Q-HELM-901); nil where nothing
	// read it.
	Files []byte
}

// ArchiveRead says whether a version's archive was read as an upload reads it (formats/helm.md Q-HELM-901), from what the row keeps of it.
type ArchiveRead struct {
	// Done is false for a row that holds no README and values: nothing read its archive.
	Done bool
	// Unreadable is why the read did not take the archive (chartarchive.Docs.Unreadable), "" for a chart an upload takes.
	Unreadable string
}

// Revision is the repository's index revision (R-HELM-006): raised in every transaction that changes the repository's versions, so that
// a rendering of the index is keyed by it.
type Revision struct {
	Revision  int64
	ChangedAt time.Time
}

// Published is the event package.published of an upload or a copy that stored a chart version (R-HELM-009, R-HELM-012): the archive,
// the auto claim's outcome and the shadowing check's for the chart's first version, and the repository a copy took it from.
type Published struct {
	RepoKey string
	Name    string
	Version string
	// Path is the archive's canonical path.
	Path   string
	SHA256 [32]byte
	Size   int64
	Actor  string
	// Claim is the outcome of the name's auto claim, "" when the version is not the chart's first.
	Claim string
	// ShadowUndetermined says that the shadowing check of the first version could not determine its answer; Shadowed are the pairs of a
	// virtual repository and its remote member whose chart the upload shadows (R-REPO-048).
	ShadowUndetermined bool
	Shadowed           []ShadowPair
	// CopiedFrom is the source repository ("<project>/<key>") of a version a copy stored, "" for an upload.
	CopiedFrom string
}

// ShadowPair names a virtual repository and its remote member, both "<project>/<key>".
type ShadowPair struct{ Virtual, Remote string }

// IndexRow is a live version of a repository as its index lists it (R-HELM-006, R-HELM-007): the chart's name, the version as written,
// the archive's SHA-256, the facts of its Chart.yaml (JSON, the index's field names) and the time of the upload, the entry's `created`.
type IndexRow struct {
	Name, Display string
	SHA256        [32]byte
	Chart         []byte
	UploadedAt    time.Time
}
