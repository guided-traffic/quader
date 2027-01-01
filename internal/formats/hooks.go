package formats

import (
	"context"
	"encoding/json"
	"io"
	"time"

	"github.com/guided-traffic/quader/internal/qname"

	"github.com/guided-traffic/quader/internal/formats/scripttext"
	"github.com/guided-traffic/quader/internal/formats/untrusted"
	"github.com/guided-traffic/quader/internal/repository"
	"github.com/guided-traffic/quader/internal/servefacts"
)

// RepoRef names a repository the way a storage hook meets it.
type RepoRef struct {
	// ID is the numeric id of the repository row.
	ID     int64
	Name   qname.Repo
	Class  Class
	Format ID
}

// ItemRef names an item: its row id, its repository and its canonical path.
type ItemRef struct {
	ID   int64
	Repo RepoRef
	Path string
	// Facts are the rows the item lookup read for the key of [ServeFactsKeyer], zero when it read none. A [Format.ServeCheck]
	// that finds its own key in them ([ServeFacts.For]) decides without a query of its own (R-ARCH-027).
	Facts ServeFacts
}

// ServeKey and ServeFacts are the rows a serve-time check decides on and the key the item lookup reads them for, in the
// same statement as the item (R-ARCH-027). The types live in internal/servefacts so that the item store spells the same.
type (
	ServeKey            = servefacts.Key
	ServeFacts          = servefacts.Facts
	ServeKind           = servefacts.Kind
	ServeNPMRemoteFacts = servefacts.NPMRemoteFacts
	// ServeDebRemoteFacts are the columns of the Debian remote kind (R-DEB-022).
	ServeDebRemoteFacts = servefacts.DebRemoteFacts
	// ServeRPMRemoteFacts are the columns of the RPM remote kind (R-RPM-016).
	ServeRPMRemoteFacts = servefacts.RPMRemoteFacts
)

// The kinds of rows the item lookup reads for a [ServeKey].
const (
	ServeNPMLocal   = servefacts.NPMLocal
	ServeNPMRemote  = servefacts.NPMRemote
	ServeNuGetLocal = servefacts.NuGetLocal
	ServeOCILocal   = servefacts.OCILocal
	// ServeIndexUnit is whether an index a job builds waits for a build after a restore (internal/formats/indexhold); ServeDebRemote the digest and
	// size a parsed index announces for a remote path (R-DEB-022); ServeRPMRemote the checksum, the package and the version a remote knows of a
	// package file (R-RPM-016).
	ServeIndexUnit = servefacts.IndexUnit
	ServeDebRemote = servefacts.DebRemote
	ServeRPMRemote = servefacts.RPMRemote
)

// ServeFactsKeyer is an optional interface of a [Format] whose ServeCheck reads rows besides the item: ServeFactsKey names,
// for a path of a repository, the rows the check will want, or the zero key when it wants none. The host passes the key to the
// item lookup, which returns the rows with the item as [ItemRef.Facts]. The check computes the same key itself and uses the
// facts only when they were read for it, so a route that did not pass the key stays correct and only costs its own query.
type ServeFactsKeyer interface {
	ServeFactsKey(repo RepoRef, p Path) ServeKey
}

// PackageID, VersionID and RevSeq are the ids of the generic package rows and the
// package's revision counter (packages.rev_seq, R-ARCH-009).
type (
	PackageID int64
	VersionID int64
	RevSeq    int64
)

// Digests are the digests of a body. A digest the pipeline did not compute is nil.
type Digests struct{ SHA256, SHA512, SHA1, MD5 []byte }

// IngestOptions are what a format asks of the upload pipeline for one request
// (R-ARCH-014 step 3).
type IngestOptions struct {
	// Expect are the digests the protocol announced (npm's integrity is a SHA-512);
	// a body that differs is refused with 409 and nothing is stored.
	Expect Digests
	// MediaType is stored with the item.
	MediaType string
	// MaxSize is a bound below the repository's and the system's; 0 keeps them.
	MaxSize int64
	// Length is the declared length of the body handed to Spool; 0 or less is unknown.
	// The spool refuses a body whose length differs, and a declared length above the
	// limit before it reads a byte. It is the length of the reader the format passes,
	// never the request's: a body that is not the request body - the decoded
	// attachment of an npm publish, one part of a multipart form - has a length of its
	// own or none (Q-ARCH-264). A handler that passes rq.Body states rq.ContentLength.
	Length int64
}

// Spooled is a body in the replica-local spool (R-STOR-004). The core owns its
// lifetime: [Ingestor.Close] and the dispatcher remove it.
type Spooled interface {
	Digests() Digests
	Size() int64
	// Open reads the spool again, for Inspect; it never reads the object store.
	Open() (io.ReadCloser, error)
	// ReaderAt serves a ZIP central directory.
	ReaderAt() (io.ReaderAt, error)
}

// InspectInput is the content Inspect reads.
type InspectInput struct {
	Path      Path
	MediaType string
	Body      Spooled
	// Limits are untrusted.DefaultLimits tightened by Descriptor.Limits and
	// bounded by the document limits; the ctx carries the deadline (R-ARCH-028).
	Limits untrusted.Limits
}

// Inspection is what a format learned of an upload.
type Inspection struct {
	// Package and Version are what the content declares; authorization checks
	// this name (R-ARCH-014 step 5).
	Package, Version string
	// Properties are namespaced; only keys below Descriptor.PropertyPrefix.
	Properties map[string]string
	// Payload is format data handed to OnCommit: the parsed manifest.
	Payload any
}

// Origin says why an item was committed (C-1).
type Origin uint8

const (
	// OriginUpload is a client's upload through the generic layer or a format
	// route.
	OriginUpload Origin = iota + 1
	// OriginFill is the artifact of a remote repository stored as an item of it
	// (R-REPO-025 "artifacts become items of R").
	OriginFill
)

func (o Origin) String() string {
	switch o {
	case OriginUpload:
		return "upload"
	case OriginFill:
		return "fill"
	}
	return "unknown"
}

// CommitEvent is what OnCommit learns of a commit. It runs in the transaction
// that wrote the item row.
type CommitEvent struct {
	Origin Origin
	Repo   RepoRef
	Item   ItemRef
	// Lead is the lead item of the commit when Item is the file of a
	// [Companion]; the zero ItemRef for the lead itself. The lead's own OnCommit
	// has run before a companion's, in the same transaction.
	Lead ItemRef
	Path Path
	Size int64
	// Digests are those of the stored content.
	Digests Digests
	// Verified are the digests the content was held to before the commit, each equal to the one in Digests: for a fill, those the
	// format announced ([RemoteAdapter.BeforeArtifact]) where the engine compared them (a binding checksum policy, or
	// Facts.ChecksumAlwaysVerified; R-REPO-041); for an upload, IngestOptions.Expect. Empty where nothing held the content. A hook that
	// records whether a file was checked reads it here, not from a document it reads again (formats/rubygems.md Q-GEMS-55).
	Verified Digests
	// UpstreamURL is the final upstream URL without user info (OriginFill).
	UpstreamURL string
	// Inspection is what Inspect returned for an upload; nil for a fill, which the
	// format inspects in PrepareFill.
	Inspection *Inspection
	// Payload is Commit.Payload, or the fill's Prepared.Data.
	Payload any
	// Actor is the principal id behind the commit, "" for none.
	Actor string
	// Replaced is true when the commit replaced other content at the path, and ReplacedSHA256 that content's SHA-256, read under the
	// path's lock: the manifest a moved OCI tag named (formats/oci.md R-OCI-058). Nil when it replaced none.
	Replaced       bool
	ReplacedSHA256 []byte
	// Replay is true when a backup's replay links a pointer of an [ItemLinker] again (Q-ARCH-1533): Payload is nil, nobody pushed it, so
	// nothing is claimed or published.
	Replay bool
	// Reread is true when nothing was committed: the job remote-reread read a stored file again that carried [PropertyUnread]
	// ([Descriptor.MarksUnread], storage.md Q-STOR-8750). Origin is OriginFill, Replaced is false, and the item has lost the format's
	// properties, but keeps its version and the rows its fill wrote. The hook ends with exactly the rows, version, facts and properties
	// a fill of the same bytes ends with; a time the first fill recorded stays, and nothing is asked of the upstream.
	Reread bool
	// Packages writes the generic package rows in this transaction (C-2).
	Packages PackageWriter
	// Data is the format's bound data port (C-3); nil without Descriptor.DataPort.
	Data any
}

// RemovedItem is an item a removal took away.
type RemovedItem struct {
	Item ItemRef
	// Version is the version the item belonged to; 0 for none.
	Version VersionID
	// SHA256 is the digest of the removed content, which the item row no longer carries
	// when the hook runs: a format that keeps a record of what it removed (NuGet's
	// tombstone holds the SHA-512 of the blob, read by this digest) needs it. The blob
	// outlives the transaction, because its collection is queued.
	SHA256 []byte
}

// ItemsEvent is what OnItemsRemoved and the optional [ItemsRestorer] learn.
type ItemsEvent struct {
	Repo  RepoRef
	Items []RemovedItem
	// Reason is "delete", "trash", "move", "purge" or "restore".
	Reason string
	// Replay is true for a removal a backup's replay repeats (Q-ARCH-1532). The source made it, so nothing live there named the items,
	// and the journal names whatever else it took: the hook refuses nothing, takes what still names the items, and cascades no further.
	// It is true as well for a restore a replay repeats, whose hook holds the items to no bound of the format's.
	Replay   bool
	Actor    string
	Packages PackageWriter
	Data     any
	// Cascade removes the files at the canonical paths of Repo, a path of a folder with its subtree, in the transaction of the
	// event, and runs [Format.OnItemsRemoved] again for the files it removed, so a format that removes what hangs on a removed
	// item (an OCI manifest takes its tags, a tag takes the manifest nobody else names) does it from the hook and not only
	// from a route that has a request. The removal is recorded as the actor of the event, or as the system actor "removal"
	// when the removal had no request (a retention run, a purge of the trash, a job). Nothing is decided: the format has
	// decided the cascade by its own rules before it calls. A path that holds nothing is skipped. It answers an internal error on
	// a host that cannot remove in the transaction (the restore of a backup replays no hook).
	//
	// A cascade follows the Reason of the event (storage.md Q-STOR-744): every format cascades on every reason, a cascade of an
	// event with the reason "trash" goes to the trash in the same trash operation, and only "delete", "purge" and "move" remove for
	// good. Cascade removes permanently today, because no removal has the reason "trash" until the trash can exists (R-STOR-022):
	// the host that sends one makes Cascade trash first, or a trashed manifest would lose its tags for good.
	Cascade func(ctx context.Context, paths ...string) error
	// InScope reports whether the live file at a canonical path of Repo belongs to the same removal as this event: the delete of a subtree
	// reaches a hook in events of at most 5,000 files, or in the batches of a job, and a hook that refuses a removal because something
	// still references an item (an OCI blob that a manifest names) must not count what the same removal takes in another event. Nil: only
	// the items of this event.
	InScope func(ctx context.Context, path string) (bool, error)
	// Held returns those of the canonical paths of Repo that another file holds once this removal is done, live or in the trash can: the
	// same path was stored again after a deletion, or an earlier deletion of it can still be restored (storage.md Q-STOR-857). A row a
	// format keeps by a path or by the coordinates in it is that file's then, and a "purge", "delete" or "move" leaves it. A format whose
	// rows carry the item's id needs no such question. Nil for a restore.
	Held func(ctx context.Context, paths ...string) (map[string]bool, error)
	// InTrash reports whether a file in the trash can that this removal does not take belongs to the version: two files of one version were
	// deleted apart, and the restore of the other needs the version's row (storage.md Q-STOR-857). A format whose versions are open for
	// files keeps the row in the trash then, whatever the Reason. Nil for a restore.
	InTrash func(ctx context.Context, version VersionID) (bool, error)
}

// ForGood reports whether a version whose last live file this removal took goes for good (PackageWriter.TrashOrDeleteVersion's purge): not
// with a deletion into the trash can, and not while a file of the version deleted before lies there (InTrash).
func (e ItemsEvent) ForGood(ctx context.Context, version VersionID) (bool, error) {
	if e.Reason == "trash" {
		return false, nil
	}
	in, err := e.InTrash(ctx, version)
	return !in, err
}

// PackageRef names a package row.
type PackageRef struct {
	ID   PackageID
	Repo RepoRef
	// Name is the normalized name.
	Name string
	// RevSeq is the revision as read under the lock.
	RevSeq RevSeq
}

// PackageRow is a package as the package view reads it.
type PackageRow struct {
	Ref         PackageRef
	DisplayName string
	Attributes  json.RawMessage
}

// VersionRow is a live version of a package.
type VersionRow struct {
	ID             VersionID
	Version        string
	DisplayVersion string
	// LeadItem is the item id of the version's lead item; 0 for none.
	LeadItem   int64
	Attributes json.RawMessage
	CreatedAt  time.Time
	CreatedBy  string
	// Upstream marks a version of a local repository that is an upstream's: a copy brought it under its name and its version as a remote
	// repository had fetched it, and no publish stored a file in it since. The host writes the mark; a format counts the others with
	// [OwnVersions].
	Upstream bool
}

// NewVersion is a version to insert.
type NewVersion struct {
	Version, DisplayVersion string
	// LeadItem is linked to the version as its lead item; nil for none.
	LeadItem   *ItemRef
	Attributes json.RawMessage
	// CreatedBy is a principal id, "" for none.
	CreatedBy string
	// Prerelease says that the version's data marks it a pre-release beside its number (catalog.Facts.PrereleaseFlag: Open VSX's
	// preRelease of the .vsix that creates it, formats/vsx.md Q-VSX-114). The host stores the view adapter's Prerelease of the version or
	// this with the row (architecture.md Q-ARCH-1507); a format that declares no PrereleaseFlag leaves it false, which the kit's check 11
	// holds it to.
	Prerelease bool
	// Unlisted is a remote's fill saying that the package's document it read ([DocumentRead], held in this transaction) speaks for every
	// version and does not name this one: the host stores the version with the mark that its upstream no longer offers it
	// (repositories-and-proxy.md R-REPO-079). A format that read no such document leaves it false.
	Unlisted bool
}

// OwnershipWrite says what a write is for the ownership rule of R-AUTHZ-018: a
// publish adds a version, a change of a tag or of a version's listing does not (it
// is a write by an owner or a writer, never a claim), and a first version creates the package and
// so claims it.
type OwnershipWrite struct {
	Publish      bool
	FirstVersion bool
}

// AutoClaimResult is the outcome of the namespace auto claim (R-REPO-023): Created
// with the claim's Pattern, or the Reason nothing was created ("disabled",
// "covered", "skipped", "limit", and "fetched" for a copy of a version a remote
// fetched, which the host decides: a copier asks for every first version).
type AutoClaimResult = repository.AutoClaimResult

// PackageWriter writes the generic package rows inside a storage transaction
// (R-ARCH-009, C-2). It is bound to the transaction of the hook or of
// [Host.Write] that handed it out, and to nothing else.
//
// Every call that changes the rows of a package raises packages.rev_seq of that
// package once per transaction, however many calls there are, so a write of
// generic rows cannot forget the revision (Q-ARCH-212). A change that writes only
// the format's own side rows - npm's dist-tags, NuGet's listing - calls BumpRevision, which does the
// same and returns the clock read after the row lock.
//
// No SQL leaves the core: a format names packages and versions by their values.
type PackageWriter interface {
	// EnsureLocked locks the package row of (repository, normalized name) FOR
	// UPDATE and inserts it when it is missing. It does not bump the revision of a
	// package that exists; a created package starts at revision 1.
	EnsureLocked(ctx context.Context, repo RepoRef, name, displayName string) (pkg PackageRef, created bool, err error)
	// SetDisplayName gives an existing package of repo another display name, the
	// name the screens show; the normalized name, which rules and grants decide on,
	// stays. changed is false for a package that does not exist or has the name
	// already; a change raises the package's revision.
	SetDisplayName(ctx context.Context, repo RepoRef, name, displayName string) (changed bool, err error)
	// LockPackageOf locks the row of the package a version belongs to, as EnsureLocked does by its name: a removed file names its version,
	// and its path may name another package or none. ok is false for a version that is gone.
	LockPackageOf(ctx context.Context, v VersionID) (pkg PackageRef, ok bool, err error)
	// Versions lists the live versions of a locked package.
	Versions(ctx context.Context, pkg PackageRef) ([]VersionRow, error)
	// InsertVersion adds a version and links its lead item.
	InsertVersion(ctx context.Context, pkg PackageRef, v NewVersion) (VersionID, error)
	// TrashOrDeleteVersion trashes a version, or deletes its row when purge is set. A version that lies in the trash already stays there.
	// After the hook of a purge the host deletes the trashed versions of the purged items that no item belongs to any more (storage.md
	// Q-STOR-858).
	TrashOrDeleteVersion(ctx context.Context, v VersionID, purge bool) error
	// KeepVersion is asked of a version one of whose files was removed: kept is true while a live file is linked to it. A version
	// without a lead then gets the first of them by path as its lead. A version that is not kept is TrashOrDeleteVersion's.
	KeepVersion(ctx context.Context, v VersionID) (kept bool, err error)
	SetPackageAttributes(ctx context.Context, pkg PackageRef, attrs json.RawMessage) error
	SetVersionAttributes(ctx context.Context, v VersionID, attrs json.RawMessage) error
	// LinkItem attaches an item to a version; lead makes it the version's lead item.
	LinkItem(ctx context.Context, it ItemRef, v VersionID, lead bool) error
	// SetProperties replaces the namespaced properties of an item; only keys below
	// Descriptor.PropertyPrefix are accepted.
	SetProperties(ctx context.Context, it ItemRef, props map[string]string) error
	// SetScripts replaces what is known of the scripts the package file it carries (R-UI-221), each made by internal/formats/scripttext,
	// for a format that reads them as it stores the file ([ScriptCarrier]). read is false for a file that could not be read to the end
	// of its scripts: nothing is then said of them, never that there are none. The scripts belong to the content the item holds in this
	// transaction; content that replaces it has none until they are set again.
	SetScripts(ctx context.Context, it ItemRef, read bool, scripts []scripttext.Script) error
	// BumpRevision raises rev_seq of the package (idempotent within the
	// transaction) and returns it with clock_timestamp() read after the row lock
	// (R-NPM-012: times come from PostgreSQL after the lock).
	BumpRevision(ctx context.Context, pkg PackageRef) (RevSeq, time.Time, error)
	// Claim checks ownership and claims the package in the commit transaction
	// (R-AUTHZ-018; C-14): 403 package_owned_by_other_owner. w says what kind of
	// write it is, so a publish and a tag change are told apart. A writer bound to
	// no request - a fill, a job - answers errs.Internal: those paths decide no
	// ownership.
	Claim(ctx context.Context, t Target, w OwnershipWrite) error
	// AutoClaim applies the namespace auto claim of R-REPO-023 (C-15) and returns
	// what it did, which the audit event of the publish records. A writer bound to
	// no request answers errs.Internal.
	AutoClaim(ctx context.Context, name string) (AutoClaimResult, error)
	// DeleteItems removes the files at the canonical paths of repo permanently, as
	// R-STOR-018 removes them, in this transaction and as the actor of the request
	// the writer is bound to; a path of a folder removes its subtree, a path that
	// holds nothing is skipped. OnItemsRemoved runs for the removed files in this
	// transaction, so a format that removes a version does its side rows there and
	// a raw delete through /files/ takes the same road. A writer bound to no request
	// answers errs.Internal. The caller has decided the action on every path.
	DeleteItems(ctx context.Context, repo RepoRef, paths ...string) error
	// Notify attaches a notification to the transaction for an area the format
	// declared in [Descriptor.NotifyAreas]; a signal area is published after the
	// commit and a rollback sends nothing (R-ARCH-018). Any other area is refused
	// with an internal error. The signal that a package changed is not raised
	// here: the writer attaches it once per package it raised (Q-ARCH-259), so Notify
	// is for a change that raised no package row (a replaced remote document).
	Notify(area string, payload any) error
}
