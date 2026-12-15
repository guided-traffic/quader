package oci

import (
	"context"
	"time"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/chartarchive"
	"github.com/guided-traffic/quader/internal/formats/oci/rows"
)

// Store is the data port of the OCI format (Q-ARCH-193, D-1): everything the format needs of its own tables
// (internal/meta/postgres/migrations/00055_oci.sql), behind an interface the format declares and internal/formatdata/oci
// implements. The format runs no SQL (R-ARCH-008); the composition root binds the implementation per format ID and refuses to
// start without it ([Format.Descriptor] names the type).
//
// The methods that take a transaction use it for every statement: the rows are written in the transaction that writes the
// items, under the lock of the image name's package row, and every change raises the package's rev_seq through the
// PackageWriter of the hook (R-OCI-007, R-STOR-003).
type Store interface {
	// PutManifest records a manifest row and the references it names. A manifest that is recorded already changes nothing. A
	// reference list that names one target twice (the empty descriptor as the config and as a layer, a layer used by two entries)
	// yields one row: the store keeps the first occurrence, the caller need not deduplicate.
	PutManifest(ctx context.Context, tx formats.Tx, in rows.ManifestInput) error
	// CopyManifests records, in a copy's transaction, the rows and references of the manifests the copy linked under the target's
	// repository and name, as the source records them (R-OCI-059, Q-OCI-337): a row is a function of the bytes the copy shares. A manifest
	// the target records already changes nothing.
	CopyManifests(ctx context.Context, tx formats.Tx, in rows.ManifestCopy) error
	// RemoveManifest removes the row of a manifest and, with it, the references it names (R-OCI-018). The rows of a remote
	// repository are tied to the alias item `<name>/_manifests/<digest>` its fill entered (R-OCI-022, Q-OCI-25): the eviction of
	// a metadata entry reaches no format hook, the removal of that item does, and the hook removes the rows; the rows of a local
	// repository stay while the item is in the trash, as NuGet's do, and go when the item is removed for good.
	RemoveManifest(ctx context.Context, tx formats.Tx, repoID int64, name string, digest [32]byte) error

	// Manifest reads the row of a manifest; found is false for one that is not recorded.
	Manifest(ctx context.Context, repoID int64, name string, digest [32]byte) (m rows.Manifest, found bool, err error)
	// LayerOfTypes reads the first layer the row of an image manifest records whose media type is one of mediaTypes (its digest and
	// media type); found is false for a manifest that records none, or that is not recorded. The format asks it for the foreign media
	// types before it serves, copies or restores a stored manifest (R-OCI-056, Q-OCI-346). With a transaction it reads in it.
	LayerOfTypes(ctx context.Context, tx formats.Tx, repoID int64, name string, digest [32]byte, mediaTypes []string) (layer rows.BlobDescriptor, found bool, err error)
	// References lists what a manifest names. With a transaction it reads in it.
	References(ctx context.Context, tx formats.Tx, repoID int64, name string, manifest [32]byte) ([]rows.Reference, error)
	// ReferencedBy lists the manifests of the name that name target, those in the trash can included: the check of a deletion that
	// must not leave a dangling reference (R-OCI-018) keeps only the live ones (liveHolders, Q-OCI-340). With a transaction it reads in
	// it.
	ReferencedBy(ctx context.Context, tx formats.Tx, repoID int64, name string, target [32]byte) ([][32]byte, error)
	// SharedBlob names a live blob item of another image name of the repository with the digest's content: what a remote links to
	// a name whose manifest names the digest instead of fetching it again (R-OCI-023, Q-OCI-280). found is false when no other name
	// holds it.
	SharedBlob(ctx context.Context, repoID int64, name string, digest [32]byte) (path string, found bool, err error)
	// Referrers lists the manifests whose subject is the digest, in digest order after the cursor, at most limit; a non-empty
	// artifactType keeps only the manifests of that artifact type (R-OCI-016).
	Referrers(ctx context.Context, repoID int64, name string, subject [32]byte, artifactType string, after *[32]byte, limit int) ([]rows.Manifest, error)
	// Tags lists the tags of an image name after the cursor, at most limit (R-OCI-015).
	Tags(ctx context.Context, repoID int64, name, after string, limit int) (rows.TagPage, error)
	// Tombstone reads the withheld mark of a digest under an image name; found is false when there is none. The serve check
	// reads the same fact with the item (servefacts.OCILocal) and asks the port only when the lookup did not.
	Tombstone(ctx context.Context, repoID int64, name string, digest [32]byte) (t rows.Tombstone, found bool, err error)
	// NameWithheld reports from the replica's memory whether the image name carries a withheld mark in the repository (R-OCI-033,
	// Q-OCI-278); known is false while the replica has not read the set of such names, and the caller then decides as if it did. It
	// runs no statement: the serve check of every blob asks it.
	NameWithheld(repoID int64, name string) (withheld, known bool)
	// BlobServed reports whether a blob of the image name is served: the name carries no withheld mark, or a manifest of it that is not
	// withheld references the blob. The item lookup reads the same fact with the item (servefacts.OCILocalBlob); the serve check asks
	// the port only when the lookup did not.
	BlobServed(ctx context.Context, repoID int64, name string, blob [32]byte) (bool, error)
	// UnreferencedBlobs lists up to limit blob items of the repository that no manifest references and that are older than the
	// grace period, for the sweep (R-OCI-019).
	UnreferencedBlobs(ctx context.Context, repoID int64, before time.Time, limit int) ([]rows.Blob, error)

	// ExistingItems returns those of the canonical item paths that are live files of the repository, with their stored sizes: the
	// check of a push that everything a manifest names is stored under the name at the size its descriptor declares (R-OCI-013 step
	// 4). With a transaction it reads in it and holds the rows against a concurrent removal until the transaction ends, so a blob
	// cannot go between the check and the manifest's rows.
	ExistingItems(ctx context.Context, tx formats.Tx, repoID int64, paths []string) (map[string]int64, error)
	// TrashedOnly returns those of the item paths whose file is in the trash can and that hold no live file: a manifest there refuses no
	// deletion (Q-OCI-340). A path that holds no file at all is not returned. With a transaction it reads in it.
	TrashedOnly(ctx context.Context, tx formats.Tx, repoID int64, paths []string) (map[string]bool, error)
	// WithheldAmong returns those of the digests that carry a withheld mark under the image name (R-OCI-033). With a transaction it
	// reads in it: the commit transaction takes no second connection of the pool.
	WithheldAmong(ctx context.Context, tx formats.Tx, repoID int64, name string, digests [][32]byte) ([][32]byte, error)
	// TagViews reads, for the tags with the given version ids (of any number of image names), the facts of the manifests they point at
	// and, for an index, its children (R-OCI-031); a version that is not a stored tag of a recorded manifest is absent.
	TagViews(ctx context.Context, versionIDs []int64) ([]rows.TagView, error)
	// TagFacts reads, for the tags with the given version ids, the facts of the manifests they point at and of the children of an index
	// the repository holds, in platform order: the annotations always, the blobs and the configuration with full (R-OCI-039, R-OCI-040).
	// A version that is not a stored tag of a recorded manifest is absent.
	TagFacts(ctx context.Context, versionIDs []int64, full bool) ([]rows.TagFacts, error)
	// BuildCacheLatest names, for each of the tags with the given version ids (stored ones and a remote's) whose manifest is BuildKit's
	// cache (R-OCI-053), the tags of its package row whose manifest is none, in the order a latest is picked (releases highest first,
	// then pre-releases, then the tags no order ranks newest first), at most limit each; a tag that is no cache is absent.
	BuildCacheLatest(ctx context.Context, versionIDs []int64, limit int) (map[int64][]string, error)
	// ViewDeprecated lists, of the repositories (qualified names), the tags whose Helm chart's Chart.yaml says it is deprecated, stored
	// ones and a remote's (a remote's by its negative id, as the listing names it), at most limit (R-API-085).
	ViewDeprecated(ctx context.Context, repos []string, limit int) ([]int64, error)
	// ViewFind lists the tags of the repositories (qualified names), stored ones and a remote's, whose image description of the
	// annotations contains the text, whatever the case, at most limit (R-OCI-039, the package search).
	ViewFind(ctx context.Context, repos []string, text string, limit int) ([]int64, error)
	// QueueConfigRead queues, in the transaction that commits a blob, the read of the configuration of every manifest of the name that
	// names the blob as an image's or a chart's configuration not read yet (R-OCI-040, R-OCI-042, Q-OCI-271); a blob no such manifest
	// waits for queues nothing.
	QueueConfigRead(ctx context.Context, tx formats.Tx, repoID int64, name string, config [32]byte) error
	// ChartFiles reads the README and values of a Helm chart's stored content layer, kept per digest for the OCI and the Helm formats'
	// pages (R-OCI-042, Q-OCI-341); ok is false on a store that reads no blobs, err the failure to open the layer.
	ChartFiles(ctx context.Context, sha256 [32]byte, size int64) (files chartarchive.Files, ok bool, err error)
	// TagSizes reads, for the tags with the given version ids, what the size of the image each points at is made of: the content
	// size of its manifest and, for an index, its children and the ones the repository holds (R-OCI-031, Q-OCI-221). One read for
	// any number of tags; a version that is not a stored tag of a recorded manifest is absent.
	TagSizes(ctx context.Context, versionIDs []int64) (map[int64]rows.TagSize, error)
	// StoredTags lists the tags a local repository serves of an image name, newest push first, at most limit: the live versions
	// whose manifest the journal replay did not withhold.
	StoredTags(ctx context.Context, repoID int64, name string, limit int) ([]string, error)
	// WithheldVersions returns the ids of the live tags of the repositories (by "<project>/<repository>") that point at a
	// withheld manifest.
	WithheldVersions(ctx context.Context, repos []string) ([]int64, error)
	// AttestationReferrers returns those of the manifest digests that are the referrers of Quader's own attestations in one of the
	// repositories (R-SIG-054): a virtual repository leaves them out of its referrers where a member holds an older cosign signature tag.
	AttestationReferrers(ctx context.Context, repoIDs []int64, digests [][32]byte) ([][32]byte, error)
	// Holds reports whether the repository holds any live item below the image name: a tag, a manifest or a blob. A tags list of
	// a name it holds nothing of answers 404 NAME_UNKNOWN (R-OCI-015).
	Holds(ctx context.Context, repoID int64, name string) (bool, error)
	// ExposureGraph reads the manifest graph of an image name that the exposure of an endpoint decides a digest over (R-OCI-057): the
	// recorded manifests with their subjects, the references they name, and the tags with the digest each holds (a remote repository's
	// stored tag documents with remote, a local one's tag items otherwise). Each read stops at limit rows and says so (H-3341).
	ExposureGraph(ctx context.Context, repoID int64, name string, remote bool, limit int) (rows.Graph, error)
	// CatalogNames lists the image names of the repository that hold a manifest, in byte order after the cursor name, at most
	// limit: the page of one repository that the catalog of the registry root merges (R-OCI-017).
	CatalogNames(ctx context.Context, repoID int64, after string, limit int) ([]string, error)

	// The reads of the removal hook run in the transaction that removed the items and see its effects (R-OCI-018, Q-OCI-24).

	// TagsPointingAt lists the tags of an image name whose item holds the manifest with the digest.
	TagsPointingAt(ctx context.Context, tx formats.Tx, repoID int64, name string, digest [32]byte) ([]string, error)
	// SubjectManifests lists the manifests of the name whose subject is the digest.
	SubjectManifests(ctx context.Context, tx formats.Tx, repoID int64, name string, subject [32]byte) ([][32]byte, error)
	// Children lists the manifests that a manifest names (the entries of an index).
	Children(ctx context.Context, tx formats.Tx, repoID int64, name string, manifest [32]byte) ([][32]byte, error)
	// RecordManifestDeleted writes the audit event oci.manifest.deleted with the journal entry a restore's replay withholds the
	// manifest by (R-OCI-033).
	RecordManifestDeleted(ctx context.Context, tx formats.Tx, in rows.ManifestDeleted) error
	// RecordManifestRestored writes the audit event oci.manifest.restored with the journal entry a restore's replay lifts the
	// deletion's mark by (storage.md R-STOR-023, R-OCI-033).
	RecordManifestRestored(ctx context.Context, tx formats.Tx, in rows.ManifestRestored) error
	// RecordPublished writes the audit event package.published of a version the name was given, with the outcome of the name's auto
	// claim and of its shadowing check, and the security event repository.remote_package_shadowed when the version shadows a remote
	// member's name on the strength of manage (R-REPO-048).
	RecordPublished(ctx context.Context, tx formats.Tx, in rows.Published) error
	// GateFacts reads, for manifests of image names of the repository, whether each is an attachment the format recognised at its
	// commit and the indexes of the name that list it (signatures.md R-SIG-063). A manifest that is not recorded is absent.
	GateFacts(ctx context.Context, repoID int64, keys []rows.ManifestKey) (map[rows.ManifestKey]rows.GateFacts, error)
	// TagTargets reads the manifests the tags at the canonical paths point at: a local tag item's content, a remote's stored tag
	// document. A path that holds no tag is absent. The removal of a manifest takes its attachment tags and what they point at
	// (signatures.md R-SIG-025).
	TagTargets(ctx context.Context, tx formats.Tx, repoID int64, paths []string) (map[string][32]byte, error)
	// HeldTags reads the tags of an image name a remote repository holds (its stored tag documents), in byte order: the tags list the
	// remote serves keeps them when the upstream's list no longer names them (R-OCI-024, repositories-and-proxy.md Q-REPO-494).
	HeldTags(ctx context.Context, repoID int64, name string) ([]string, error)

	// RecordTagReplaced records, in the commit's transaction, that a tag of a local repository stopped naming a manifest: a push moved
	// it or a removal took it (R-OCI-058). A manifest the name holds no row of records nothing; a tag that named the digest before
	// renews its record.
	RecordTagReplaced(ctx context.Context, tx formats.Tx, in rows.TagReplaced) error
	// EarlierImages reads, for the tags with the given version ids, the manifests each named before and the repository still holds,
	// newest first, at most limit each, with their number (R-OCI-058). A tag never moved and a remote's tag are absent.
	EarlierImages(ctx context.Context, versionIDs []int64, limit int) (map[int64]rows.EarlierImages, error)

	// EnqueueSignatureFetch queues the background fetch of a remote's signatures for a top-level manifest (signatures.md R-SIG-026):
	// target is SignatureFetchTarget's, subject the manifest's digest. A target fetched before is fetched again only with refresh,
	// after signatures.remote.refresh_after. tx nil runs a transaction of the port's own.
	EnqueueSignatureFetch(ctx context.Context, tx formats.Tx, repoID int64, target string, subject [32]byte, refresh bool) error
}
