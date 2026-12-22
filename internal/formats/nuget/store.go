package nuget

import (
	"context"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/nuget/rows"
)

// Store is the data port of the NuGet format (Q-ARCH-193, D-1): everything the
// format needs of its own tables (internal/meta/postgres/migrations/00017_nuget.sql),
// behind an interface the format declares and internal/formatdata/nuget implements.
// The format runs no SQL (R-ARCH-008); the composition root binds the implementation
// per format ID and refuses to start without it ([Format.Descriptor] names the type).
//
// The store persists what the format decided. The format holds the version order, the
// ID rules and the SemVer 2.0.0 classification, so the values that cross the port
// arrive computed ([rows]); the store never parses a version. The methods that take a
// transaction use it for every statement, and the package row of the write is locked by
// then: the writes of one package serialize on that lock, and the version and tombstone
// checks read only after it (R-NUGET-006).
//
// Every read leaves out a version whose trashed_at is set (R-NUGET-005).
type Store interface {
	// VersionFacts reads, outside a transaction, what the immutability and the
	// acknowledged-retry rules need of a stored version (R-NUGET-006). found is false
	// for a version that is not stored.
	VersionFacts(ctx context.Context, repoID int64, lowerID, lowerVersion string) (facts rows.VersionFacts, found bool, err error)
	// Tombstone reads the tombstone of a version number (R-NUGET-006); found is false
	// when there is none. With a transaction it reads in it, after the package row lock
	// the transaction took: it sees every removal that committed before, which is the
	// order the rule needs (READ COMMITTED). A nil tx reads outside any transaction.
	// A hook must pass its transaction: a second connection taken while the first waits
	// for a lock could starve the pool of the connection it needs to finish.
	Tombstone(ctx context.Context, tx formats.Tx, repoID int64, lowerID, lowerVersion string) (t rows.Tombstone, found bool, err error)
	// InsertVersion stores the NuGet row of a new version in the transaction of a push, a
	// copy or a cache fill (R-NUGET-005 step 6), with the search document built from the
	// parts the format hands over.
	InsertVersion(ctx context.Context, tx formats.Tx, in rows.VersionInput) error
	// InsertTombstone writes the tombstone of a version that is being removed, with the
	// SHA-512 of its .nupkg, in the transaction that removes the version, and returns that
	// digest. The digest is read from the blob by the SHA-256 the removal carries, because
	// the item rows are gone when the hook runs. A number that is tombstoned already keeps
	// its first tombstone. It records package.deleted with its journal entry
	// (R-NUGET-028, R-NUGET-033).
	InsertTombstone(ctx context.Context, tx formats.Tx, in rows.TombstoneInput) (sha512 []byte, err error)
	// PromoteReserved turns the tombstone of kind reserved of a number into one of kind
	// removed and records package.deleted with its journal entry, so that the journaled
	// bytes are refused as well (R-NUGET-007). It reports whether a reserved tombstone was
	// there; the digest is the one it holds.
	PromoteReserved(ctx context.Context, tx formats.Tx, in rows.ReservedInput) (sha512 []byte, changed bool, err error)
	// DeleteTombstone removes the tombstone of a version that is stored again with the
	// SHA-512 the tombstone holds: a restore from the trash can, or the identical push
	// against a reserved number (R-NUGET-006, Q-NUGET-10). It reports whether one went.
	DeleteTombstone(ctx context.Context, tx formats.Tx, versionID int64) (bool, error)
	// FindVersion reads, in the transaction and under the package row lock, the live
	// version of a number: its row and its listing state. found is false when the
	// repository holds none (R-NUGET-007).
	FindVersion(ctx context.Context, tx formats.Tx, repoID int64, lowerID, lowerVersion string) (ref rows.VersionRef, found bool, err error)
	// SetListed unlists or relists a version (R-NUGET-007) and records
	// package.metadata_changed. It reports whether the listing changed: a version that is
	// listed already, or unlisted already, changes nothing and records nothing. The caller
	// raises the package revision in the same transaction.
	SetListed(ctx context.Context, tx formats.Tx, in rows.ListingInput) (changed bool, err error)
	// SetDeprecation sets or clears the deprecation of a local version (R-NUGET-036) and records package.metadata_changed with the
	// change deprecate or undeprecate. It reports whether anything changed: a version that holds that deprecation already changes
	// nothing and records nothing. The caller raises the package revision in the same transaction.
	SetDeprecation(ctx context.Context, tx formats.Tx, in rows.DeprecationInput) (changed bool, err error)
	// SetRemoteDeprecations writes the deprecation a registration document of a remote's upstream states of each version of the ID it
	// names, nil for none (R-NUGET-036), in the transaction of the document's fill, or in one of its own for a nil tx (the job
	// nuget-remote-describe); a version the remote does not hold is skipped. It records nothing: the remote shows its upstream's state.
	SetRemoteDeprecations(ctx context.Context, tx formats.Tx, repoID int64, lowerID string, deps map[string]*rows.Deprecation) error
	// RecordUpstreamVersions records, in a transaction of its own, what a remote's upstream says of every version it offers of an ID
	// (repositories-and-proxy.md R-REPO-079): a version the remote holds that the list leaves out is marked as no longer offered, one
	// it names loses its mark. A remote of a v2 upstream records the versions of an ID's feed of more than one page when it has read
	// every page, which no single fill holds (R-NUGET-045).
	RecordUpstreamVersions(ctx context.Context, repoID int64, lowerID string, versions []string) error
	// QueueDescribe queues, in the transaction of a remote's fill of a package, the job nuget-remote-describe of the ID: it reads the
	// registration through the remote and writes the deprecation of every version the remote holds (R-NUGET-036). The job coalesces
	// per repository and ID.
	QueueDescribe(ctx context.Context, tx formats.Tx, repoID int64, lowerID string) error
	// ServeState reads, outside a transaction and in one statement, what a GET of a file
	// of a version decides on: stored or not, listed or not, tombstoned or not
	// (R-NUGET-007).
	ServeState(ctx context.Context, repoID int64, lowerID, lowerVersion string) (rows.ServeState, error)
	// InsertSymbolPackage records the symbol package of a version (R-NUGET-020) and enqueues its
	// indexing job; an older one in the trash can keeps its own row (Q-NUGET-262).
	InsertSymbolPackage(ctx context.Context, tx formats.Tx, in rows.SymbolPackageInput) error
	// RestoreSymbolPackage queues the indexing of a symbol package a restore brought back that still
	// waits for it (R-STOR-023); it reports false when the package of its version is not stored.
	RestoreSymbolPackage(ctx context.Context, tx formats.Tx, itemID int64) (bool, error)
	// CopySource reads, in the transaction of a copy, what the copy decides on of a source's live version (storage.md R-STOR-019);
	// found is false when the source keeps no NuGet row of it (a remote's package that could not be read).
	CopySource(ctx context.Context, tx formats.Tx, versionID int64) (src rows.CopySource, found bool, err error)
	// CopyVersion stores the NuGet row of a version a copy gives a local repository: the source's row with the target's ids, its
	// listing, metadata and search document, origin copy, published at in.PublishedAt; the rows CopySymbols writes; and
	// package.published with the journal entry (R-NUGET-033) and the source it names; with in.ExtractNuspec the job
	// nuget-nuspec-extract of the version (Q-NUGET-193). found is false when the source's row is gone.
	CopyVersion(ctx context.Context, tx formats.Tx, in rows.CopyInput) (found bool, err error)
	// CopySymbols writes the symbol rows of the items a copy linked anew (in.Items): the source's symbol package on its copy, with
	// its indexing state (a package that waits gets its own indexing job, Q-NUGET-11), and the key of every indexed PDB on its copy,
	// so that the target's symbol server serves it (R-NUGET-021). An item the source keeps no symbol row of writes nothing.
	CopySymbols(ctx context.Context, tx formats.Tx, in rows.CopyInput) error

	// >>> M3 nuget-read

	// Versions lists, outside a transaction and in one statement, every stored version
	// of an ID, listed or not, ascending by sort key: the version list of the flat
	// container (R-NUGET-008). It is empty for an ID that holds none.
	Versions(ctx context.Context, repoID int64, lowerID string) ([]rows.VersionEntry, error)
	// Registration reads, in one statement, what the registration documents of an ID
	// render from (R-NUGET-009): the package's revision and every visible version with
	// its metadata. found is false for an ID that holds no version.
	Registration(ctx context.Context, repoID int64, lowerID string) (pkg rows.RegistrationPackage, found bool, err error)
	// Search returns the page [q.Offset, q.Offset+q.Limit) of the packages of a repository
	// that match a query, one hit per package, in the rank order of R-NUGET-010, each with
	// its latest visible version and its listed versions. With q.KeysOnly the hits carry no
	// metadata; with q.Only they are the packages holding those versions (see
	// [rows.SearchQuery]). The format decides what the caller may read: a repository the
	// caller reads whole is paged here, any other is scanned in pages and cut by the format
	// (Q-NUGET-45).
	Search(ctx context.Context, q rows.SearchQuery) ([]rows.SearchHit, error)
	// SearchCount counts the packages that match a query, whatever its page (R-NUGET-010:
	// totalHits).
	SearchCount(ctx context.Context, q rows.SearchQuery) (int, error)
	// VerifiedIDs reports which of the IDs of a local repository a search result marks verified (R-NUGET-010, R-AUTHZ-018
	// rule 1): the ID was claimed under a reservation of the repository (an owner with the reason reserved) and a reservation
	// of the repository still covers it, the protocol's own meaning of the flag (the ID lies under a prefix reserved for its
	// owner). One statement per call, whatever the number of IDs.
	VerifiedIDs(ctx context.Context, repoID int64, lowerIDs []string) (map[string]bool, error)

	// <<< M3 nuget-read

	// >>> M3 fix wave FX-L

	// FlatIndex reads, outside a transaction and in one statement, the package's revision
	// and every stored version of an ID, listed or not, ascending by sort key: the version
	// list of the flat container, validated and cached under the revision of the rows it
	// shows (R-NUGET-008, R-NUGET-030). It is empty, with revision 0, for an ID that holds
	// none.
	FlatIndex(ctx context.Context, repoID int64, lowerID string) (rows.FlatIndex, error)

	// <<< M3 fix wave FX-L

	// >>> NuGet v2

	// V2Versions reads, outside a transaction and in one statement, the versions a v2 answer
	// selects from (R-NUGET-042): every stored version of the IDs q names or, when it names
	// none, of the first q.Limit IDs after q.After that hold a version, ascending by ID and sort
	// key, with the texts a $filter compares and the download count of each version.
	V2Versions(ctx context.Context, q rows.V2Query) ([]rows.V2Version, error)
	// V2Entries reads, outside a transaction and in one statement, what the v2 entries of the
	// versions by id are written from (R-NUGET-041): each version's row with its metadata, its
	// download count, and the SHA-512 and the size of its stored .nupkg. A version that is no
	// longer stored is left out.
	V2Entries(ctx context.Context, repoID int64, versionIDs []int64) ([]rows.V2Entry, error)

	// <<< NuGet v2
}
