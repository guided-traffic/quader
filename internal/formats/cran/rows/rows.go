// Package rows holds the values that cross the data port of the CRAN format (Q-ARCH-193): the format (internal/formats/cran, edge) and
// its store (internal/formatdata/cran, domain) both import it, and neither imports the other. It is a leaf: the standard library only.
package rows

import (
	"strings"
	"time"
)

// The states of a file's row: live, or in the trash with its item.
const (
	StateLive    = "live"
	StateTrashed = "trashed"
)

// SourceDir is the contrib directory of the source packages.
const SourceDir = "src/contrib"

// File is a row of cran_files: one package file of a contrib directory (R-CRAN-010, R-CRAN-011).
type File struct {
	ItemID int64
	RepoID int64
	// Dir is the contrib directory below the repository, "src/contrib" or a binary tree's "bin/windows/contrib/4.6".
	Dir  string
	File string
	// Name and Version are the DESCRIPTION's Package and Version as written; Canon is the version as R compares it (R-CRAN-003): its
	// parts as numbers, the zero parts at its end dropped, so that two versions R holds equal share it.
	Name    string
	Version string
	Canon   string
	SHA256  [32]byte
	MD5     [16]byte
	Size    int64
	// Built is the binary's Built as written, "" for a source package.
	Built string
	// Description is the DESCRIPTION's fields in their order as a JSON array of [name, value] pairs, every value in UTF-8.
	Description []byte
	StoredAt    time.Time
	State       string
}

// Revision is the revision of a contrib directory and the time it was raised (R-CRAN-008).
type Revision struct {
	Revision  int64
	ChangedAt time.Time
}

// Published is the event package.published of an upload (R-CRAN-010) or of a copy (R-CRAN-014).
type Published struct {
	RepoKey string
	Name    string
	Version string
	Path    string
	SHA256  [32]byte
	Size    int64
	Actor   string
	// Claim is the outcome of the name's auto claim, "" when the upload is not the name's first version.
	Claim string
	// ShadowUndetermined says that the shadowing check of the first version could not determine its answer; Shadowed are the pairs of a
	// virtual repository and its remote member whose package the upload shadows (R-REPO-048).
	ShadowUndetermined bool
	Shadowed           []ShadowPair
	// CopiedFrom is the source repository, "<project>/<key>", of a file a copy stored; "" for an upload (R-CRAN-014).
	CopiedFrom string
}

// ShadowPair names a virtual repository and its remote member, both "<project>/<key>".
type ShadowPair struct{ Virtual, Remote string }

// ViewFile is a live file of a generic version as the screens read it (formats/cran.md R-CRAN-024, R-CRAN-025): the file whose
// DESCRIPTION speaks for the version carries it, every other file of the version is read without it.
type ViewFile struct {
	VersionID int64
	File
}

// StoredDocument is a package list a remote stores (R-CRAN-019's shadowing check): its path below the repository and its blob.
type StoredDocument struct {
	Path   string
	SHA256 [32]byte
	Size   int64
	// Lost says that a read found the blob missing or corrupt in the object store: it is read again once the list is stored again.
	Lost bool
}

// Source reports the list of the source packages, src/contrib's.
func (d StoredDocument) Source() bool { return strings.HasPrefix(d.Path, "src/") }
