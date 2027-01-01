// Package rows holds the values that cross the data port of the Conan format (Q-ARCH-193, formats/conan.md R-CONAN-005, R-CONAN-006,
// R-CONAN-011 to R-CONAN-015): a revision by its key, the files it holds, the revisions, binaries and references an answer lists, what a
// removal and a copy read of a version, and the published event of a completed revision. The format (internal/formats/conan) declares the
// port and internal/formatdata/conan implements it; both import this leaf, so that neither imports the other.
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
	// Complete says that its manifest was accepted once, Held that the repository holds it as well: a complete revision whose files lie in
	// the trash is not held and may be uploaded again (R-CONAN-013). Every answer asks for Held.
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

// PropUnchecked marks an archive a remote stored past the bounds of the archive check, so that its members were never held to the manifest
// (Q-CONAN-49).
const PropUnchecked = "conan.unchecked"

// HeldRevision is a revision the repository holds with its files, as a copy reads a version (R-CONAN-015).
type HeldRevision struct {
	ID        int64
	Key       Key
	RevisedAt time.Time
	Files     []File
	// Unchecked is the stored path of an archive marked with [PropUnchecked], "" for none.
	Unchecked string
}

// FileBelow is a stored file of a revision or of a binary below it; Complete says that its own revision is complete, so that the file is
// no pending one of an upload.
type FileBelow struct {
	Stored   string
	Complete bool
}

// Dated is a revision of a recipe or of a binary with its time, as the answers latest and revisions give it (R-CONAN-006).
type Dated struct {
	Revision  string
	RevisedAt time.Time
	// GoneAt is when a remote learned that its upstream no longer lists the revision (R-REPO-079, Q-CONAN-79), zero while it does; the
	// stored revisions' alone carry it.
	GoneAt time.Time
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
	// CopiedFrom is the repository a copy or a move brought the revision from, "" for an upload.
	CopiedFrom string
	// Claim is the auto claim's outcome of a first version, "" otherwise; ShadowUndetermined and Shadowed what its shadowing check found.
	Claim              string
	ShadowUndetermined bool
	Shadowed           []ShadowPair
}

// ViewKey names a version of a repository for the screens (R-CONAN-026).
type ViewKey struct {
	RepoID        int64
	Name, Version string
}

// ViewVersion is what the screens read of a version: its newest recipe revision the repository holds, with the facts the reader took of
// its conanfile.py (Q-CONAN-63), nil where it could take none; how many recipe revisions the repository holds of the version; and
// whether a live file of it is an archive marked [PropUnchecked]. At is the place of its key in the request.
type ViewVersion struct {
	At        int
	RRev      string
	RevisedAt time.Time
	Recipe    []byte
	Revisions int
	Unchecked bool
}

// Pending is an unfinished upload of a version (R-CONAN-014): a recipe revision, or a binary's package revision with its package ID, whose
// manifest has not arrived, with the time its last file did and how many files it holds.
type Pending struct {
	RRev, PackageID string
	LastFileAt      time.Time
	Files           int
}

// ViewBinary is a binary of a recipe revision as a version's page shows it: its newest package revision with its time, its
// conaninfo.txt, how many package revisions it has, the size of its archive and whether a file of it is marked [PropUnchecked].
type ViewBinary struct {
	PackageID, PRev string
	RevisedAt       time.Time
	Conaninfo       []byte
	Revisions       int
	Size            int64
	Unchecked       bool
	// GoneAt is the newest package revision's [Dated.GoneAt].
	GoneAt time.Time
}

// RecipeRef names a recipe revision by its repository's qualified name, as a screen that lists files asks for it.
type RecipeRef struct {
	Repo, Name, Version, RRev string
}

// FolderBinary is a binary of a recipe revision as the screens name its folder: its conaninfo.txt, and Recipe, the facts of the recipe
// revision, nil where the reader took none.
type FolderBinary struct {
	RecipeRef
	PackageID         string
	Conaninfo, Recipe []byte
}
