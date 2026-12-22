package formats

import "context"

// VersionLister is an optional interface of a [RemoteAdapter]: the format reads which versions its upstream offers from the metadata
// documents the remote fetches anyway, so that a version the remote holds carries the fact that its upstream no longer offers it
// (repositories-and-proxy.md R-REPO-079, Q-REPO-620, ADR-684). The core asks it at two points and never sends a request for it: in the
// transaction of every fill that stored a document (a client's read after the document's period, a mirror pass, a background download,
// a fetch of signatures), with what [RemoteAdapter.PrepareFill] returned for it, and after the upstream answered 404 or 410 for a
// document. Both are pure: they read their arguments and nothing else. Register reads it off the adapter into RemoteCaps.Versions.
type VersionLister interface {
	// ListedVersions says which versions a stored document names. data is [Prepared.Data] of the document's fill. ok is false for a
	// document that names no version (a discovery document, a file list, a key).
	ListedVersions(p Path, variant string, data any) (l VersionListing, ok bool)
	// DeletedVersions names what a document the upstream answered 404 or 410 for took with it: the package, as the format stores its
	// name, and the version for a document of one version, "" for the document of the whole package. ok is false for a document whose
	// deletion says nothing of a version (a page of a longer list, a discovery document).
	DeletedVersions(p Path, variant string) (pkg, version string, ok bool)
}

// StoredDeletion is an optional interface of a [VersionLister] whose package has more than one document name at the upstream, of which
// the upstream serves one: Cargo asks every spelling of a crate's name, and a 404 for one it never served says nothing (formats/cargo.md
// Q-CARGO-46). The 404 or 410 of a document the remote had stored, which the upstream answered for before, is the deletion of what it
// named; the core asks DeletedStoredVersions in place of [VersionLister.DeletedVersions] for such a document (ADR-701). It is pure, as
// DeletedVersions is. Register reads it off the adapter into RemoteCaps.StoredDeletion.
type StoredDeletion interface {
	DeletedStoredVersions(p Path, variant string) (pkg, version string, ok bool)
}

// RevisionDeletion is an optional interface of a [VersionLister] whose versions hold revisions the upstream drops one by one, Conan's
// recipe and package revisions (formats/conan.md Q-CONAN-79, repositories-and-proxy.md Q-REPO-727, ADR-915): the 404 or 410 of a document
// of one revision takes that revision with it, not its version, and the format marks it in its own rows. After the upstream answered 404 or
// 410 for a document the core asks DeletesRevisions, which is pure, and where it is true calls RevisionsDeleted in the transaction that
// marks the versions [VersionLister.DeletedVersions] names; it sends no request for it. What a stored document says of the revisions the
// format records in its own [RemoteAdapter.OnFill]. Register reads it off the adapter into RemoteCaps.Revisions.
type RevisionDeletion interface {
	// DeletesRevisions says whether the deletion of the document takes revisions with it.
	DeletesRevisions(p Path, variant string) bool
	// RevisionsDeleted marks the revisions the document took with it.
	RevisionsDeleted(ctx context.Context, tx Tx, ev DeletionEvent) error
}

// DeletionEvent is a document the upstream answered 404 or 410 for, with the format's data port ([FillEvent.Data]).
type DeletionEvent struct {
	Repo    RepoRef
	Path    Path
	Variant string
	Data    any
}

// VersionListing is what a stored document says of the versions its upstream offers ([VersionLister.ListedVersions]).
type VersionListing struct {
	// Packages are the packages the document names, each with the versions it names, as the format stores names and versions in its rows.
	Packages []ListedPackage
	// Partial says that the document names only some versions of its packages (one version's document, one page of a longer list): the
	// versions it names are offered, and nothing is learned of the others.
	Partial bool
	// Every says that the document names every package of the upstream (a Helm chart repository's index.yaml): a held package it does
	// not name has none of its versions at the upstream any more.
	Every bool
}

// ListedPackage is a package a document names, with the versions it names.
type ListedPackage struct {
	Name     string
	Versions []string
	// Covers says which versions the list speaks for; nil speaks for every version. A version it does not cover is never taken as
	// deleted for its absence (Go's list of a module names no pseudo-version).
	Covers func(version string) bool
}
