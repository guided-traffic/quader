// Package rows holds the values that cross the data port of the Conan format (Q-ARCH-193, formats/conan.md R-CONAN-005, R-CONAN-006,
// R-CONAN-011 to R-CONAN-014): a revision by its key, the files it holds, the revisions, binaries and references an answer lists, and the
// published event of a completed revision. The format
// (internal/formats/conan) declares the port and internal/formatdata/conan implements it; both import this leaf, so that neither imports
// the other.
//
//	conan_revisions  (repo, name, version, rrev, '', '')          a recipe revision: pending or complete, its time
//	                 (repo, name, version, rrev, pkgid, prev)     a package revision of the binary pkgid, its conaninfo.txt
//	conan_files      (item)                                       a file of a revision, by its path in it
//
// It is a leaf: it imports the standard library only.
package rows

import "time"

// Key names a revision: a recipe revision, or with PackageID and PRev a package revision of one of its binaries.
type Key struct {
	RepoID int64
	// Name is the package; Version the reference without its name, as Quader names the version (1.3.1, 1.3.1@acme/stable).
	Name, Version string
	RRev          string
	// PackageID and PRev are both "" for a recipe revision.
	PackageID, PRev string
}

// Recipe is the key of the recipe revision a package revision belongs to, the key itself for a recipe revision.
func (k Key) Recipe() Key {
	k.PackageID, k.PRev = "", ""
	return k
}

// IsRecipe tells a recipe revision from a package revision.
func (k Key) IsRecipe() bool { return k.PackageID == "" }

// Revision is a revision's row.
type Revision struct {
	ID int64
	// Complete says that its manifest was accepted, Held that the repository holds it as well: a complete revision whose files were
	// removed or lie in the trash is not held and may be uploaded again (R-CONAN-013).
	Complete, Held bool
	// RevisedAt is the revision's time, zero while it is pending; LastFileAt when its last file arrived.
	RevisedAt, LastFileAt time.Time
}

// File is a file a revision holds.
type File struct {
	ItemID int64
	// Path is the file's path in the revision (conanfile.py, metadata/logs/build.log), Stored its item's path in the repository.
	Path, Stored string
	SHA256       [32]byte
	Size         int64
}

// Dated is a revision of a recipe or of a binary with its time, as the answers latest and revisions give it (R-CONAN-006).
type Dated struct {
	Revision  string
	RevisedAt time.Time
}

// Binary is a binary of a recipe revision by its package ID, with its conaninfo.txt.
type Binary struct {
	PackageID string
	Conaninfo []byte
}

// Reference is a package and a version of it, as [Key] names them.
type Reference struct {
	Name, Version string
}

// ShadowPair is a virtual repository and the remote member of it whose package a first version shadows (R-REPO-048).
type ShadowPair struct {
	Virtual, Remote string
}

// Published is what package.published of a completed revision records.
type Published struct {
	RepoKey string
	Key     Key
	Files   []File
	Actor   string
	// Claim is the auto claim's outcome of a first version, "" otherwise; ShadowUndetermined and Shadowed what its shadowing check found.
	Claim              string
	ShadowUndetermined bool
	Shadowed           []ShadowPair
}
