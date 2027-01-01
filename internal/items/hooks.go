package items

import (
	"context"

	"github.com/guided-traffic/quader/internal/audit"
	"github.com/guided-traffic/quader/internal/blob"
	"github.com/guided-traffic/quader/internal/meta"
)

// Origin says why an item was committed. A format's hook tells an upload by a
// client from the fill of a remote cache by it (R-ARCH-009, R-REPO-025).
type Origin uint8

const (
	// OriginUpload is a client's upload through the generic layer or through a
	// format's route.
	OriginUpload Origin = iota + 1
	// OriginFill is the artifact of a remote repository the proxy stored as an
	// item of that repository (R-REPO-025). Nobody decided it for a caller: the
	// request that asked for the artifact was decided before the fill started.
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

// Ref names an item: its row id, the repository and its canonical path.
type Ref struct {
	ID   int64
	Repo RepoRef
	Path string
}

// CommitEvent is what a storage hook learns of a commit. It is raised once per
// commit that changed an item row, in the transaction that wrote the row.
type CommitEvent struct {
	Origin Origin
	Repo   RepoRef
	Item   Ref
	// Lead is the lead item of the commit when Item is the file of a
	// [Companion]; the zero Ref for the lead itself.
	Lead Ref
	// Digests are those of the stored content.
	Digests blob.Digests
	// Verified is CommitSpec.Verified: the digests the content was held to before the commit, empty where nothing held it.
	Verified  Expected
	MediaType string
	// UpstreamURL is the URL an OriginFill came from, without user info.
	UpstreamURL string
	// Payload is CommitSpec.Payload: format data the committer parsed before the
	// commit, such as a manifest.
	Payload any
	// Actor is the principal id behind the commit, "" for none.
	Actor string
	// Replaced is true when the commit replaced other content at the path, and ReplacedSHA256 that content's SHA-256, read under the
	// path's lock (an OCI tag's earlier manifest, formats/oci.md R-OCI-058); nil when it replaced none.
	Replaced       bool
	ReplacedSHA256 []byte
	// Generated is true for an item Quader derived from the lead (CommitSpec.Generated): its bytes are Quader's own writing, which the
	// malware scanning does not scan (malware-scanning.md Q-MAL-22).
	Generated bool
	// By is the actor of the commit as its audit row records it: the origin of an upload (signatures.md R-SIG-010).
	By audit.Actor
	// Replay is true when the replay of the journal links a pointer again (Linker, Q-ARCH-1533): nobody pushed it, so nothing is claimed.
	Replay bool
	// Content reads the committed bytes, bounded, for a hook that names what they carry (the signatures of R-SIG-011).
	Content Content
}

// Removed is an item a removal took away.
type Removed struct {
	Item   Ref
	Digest blob.Digest
	Size   int64
	// Version is the id of the package version the item belonged to, 0 for none:
	// a hook that keeps package rows needs it after the item row is gone.
	Version int64
}

// RemovedEvent is what a storage hook learns of the removal of files: the sync
// delete and every batch of the `items-delete` job raise one per statement that
// removed files (at most 5,000), in the removing transaction. Folders are not
// reported.
type RemovedEvent struct {
	Repo  RepoRef
	Items []Removed
	// Reason is "delete" for a permanent removal, "trash" for a move to the trash can (R-STOR-022), "purge" for the removal of trashed
	// items, "move" for the source's files of a move (Q-STOR-743), or the reason of the removal a cascade follows.
	Reason string
	// Operation is the trash operation of a removal with the reason "trash": a cascade of the hook joins it (Q-STOR-744); "" otherwise.
	Operation string
	// Actor is the principal id behind the removal, "" for none.
	Actor string
	// By is the audit actor of the removal, the zero value for a removal without a request (a retention run, a trash purge, a job).
	By audit.Actor
	// Source is the source of the request behind the removal, the zero value for none.
	Source audit.Source
	// InScope reports whether the live file at a path belongs to the same removal as this event, in this batch, an earlier one or a later
	// one: a delete of a subtree tells the hook in events of at most 5,000 files, or in the batches of a job, and a hook that refuses a
	// removal for what still references an item must not count what the same removal takes next. Nil: only the items of this event.
	InScope func(ctx context.Context, path string) (bool, error)
	// Held returns those of the paths that another file holds, live or in the trash can, once this removal is done: the same path was
	// stored again after a deletion, or a deletion of it can still be restored (Q-STOR-857). What the hook keeps by a path is that file's.
	Held func(ctx context.Context, paths ...string) (map[string]bool, error)
	// InTrash reports whether a file in the trash can that this removal does not take belongs to the package version: its restore needs the
	// version's row (Q-STOR-857).
	InTrash func(ctx context.Context, version int64) (bool, error)
	// Replay is true for a removal the replay of the journal repeats (Q-ARCH-1532): the source made it, so nothing live there named the
	// files, and the entries name whatever else it took. A hook refuses nothing then: it takes what still names the files, and no more.
	Replay bool
}

// Hooks are the storage hooks of the formats, injected by the composition root
// (internal/formathost turns the events into the format contract's). A hook runs
// in the transaction of the change; an error rolls the change back, and the
// hook's own writes with it (R-ARCH-009).
type Hooks interface {
	// OnCommit runs after the item row and CommitSpec.Extra, before the audit row.
	OnCommit(ctx context.Context, tx meta.Tx, e CommitEvent) error
	// OnItemsRemoved runs after the rows were deleted or trashed, before their audit rows.
	OnItemsRemoved(ctx context.Context, tx meta.Tx, e RemovedEvent) error
}

// CascadeGuard decides the paths a storage hook cascades to (RemovedEvent's Cascade): the caller of a removal that has a subject installs
// one in the context, and the host refuses the cascade when it returns an error, so the items a hook takes besides the ones the caller
// named are held to the grants of the caller (Q-OCI-76). The delete job installs the check of its batch, on what its subject holds
// then (BatchGuard, Q-STOR-190). A removal without a guard (a retention run, a job no subject asked for) cascades unchecked.
type CascadeGuard func(ctx context.Context, paths []string) error

type cascadeGuardKey struct{}

// WithCascadeGuard returns ctx carrying g.
func WithCascadeGuard(ctx context.Context, g CascadeGuard) context.Context {
	return context.WithValue(ctx, cascadeGuardKey{}, g)
}

// CascadeGuardFrom returns the guard ctx carries, nil for none.
func CascadeGuardFrom(ctx context.Context) CascadeGuard {
	g, _ := ctx.Value(cascadeGuardKey{}).(CascadeGuard)
	return g
}

// RemovalLocker is an optional interface of Hooks: LockRemoval runs in the transaction of a removal, of a restore from the trash can and of
// a permanent removal from it, before the rows of the files at paths are written, so that a format can take the locks its own writers take
// first (a package row) and the act waits in the order a commit does. Without it a removal that deletes item rows first and takes the
// package lock in the hook can meet a commit that holds the package lock and waits for those rows (R-ARCH-019 retries the one the database
// ends, but the order is the cheaper answer).
// The item store itself takes the package rows of the versions of the files it deletes for good, after this hook and before the delete.
type RemovalLocker interface {
	LockRemoval(ctx context.Context, tx meta.Tx, repo RepoRef, paths []string) error
}

// PackagesLocker is an optional interface of Hooks (formats.PackagesLocker, storage.md R-STOR-019): LockPackages runs once per repository
// in the transaction of a copy, a move, a restore or a permanent removal from the trash can, before the first unit, with the paths of the
// whole act in that repository, so that a format takes all their package rows before its hooks take a row of the whole repository. settle,
// which the act calls after its last unit, removes the package rows the call made and no version uses; nil for none. internal/formathost
// implements it.
type PackagesLocker interface {
	LockPackages(ctx context.Context, tx meta.Tx, repo RepoRef, paths []string) (settle func(context.Context) error, err error)
}

// LockPackagesOf hands LockPackages through a wrapper of [Hooks]: the wrapped hooks' answer, or nothing when they do not implement it.
func LockPackagesOf(ctx context.Context, inner Hooks, tx meta.Tx, repo RepoRef, paths []string) (func(context.Context) error, error) {
	if l, ok := inner.(PackagesLocker); ok {
		return l.LockPackages(ctx, tx, repo, paths)
	}
	return nil, nil
}

// Linker is an optional interface of Hooks for a format whose files name each other by digest (formats.ItemLinker, Q-ARCH-1533): the
// replay of the journal brings a file back with every file it names, and links a pointer again. internal/formathost implements it.
type Linker interface {
	// PointsAt is the file a pointer, a path that names another file's bytes (an OCI tag), points at with the digest; false for any
	// other path.
	PointsAt(repo RepoRef, f EntryFile) (PointedFile, bool)
	// NamedBy lists the files that files name, directly or through one another: without one of them they are not served.
	NamedBy(ctx context.Context, tx meta.Tx, repo RepoRef, files []EntryFile) ([]EntryFile, error)
}

// PointedFile is the file a pointer points at; Twin is another path that may hold its bytes, "" for none, and MediaType the media type of the
// file the replay then stores at Path (formats.PointedFile, Q-ARCH-1539).
type PointedFile struct {
	EntryFile
	Twin, MediaType string
}

// NoHooks is the Hooks of a store without formats: it does nothing.
type NoHooks struct{}

// OnCommit implements [Hooks].
func (NoHooks) OnCommit(context.Context, meta.Tx, CommitEvent) error { return nil }

// OnItemsRemoved implements [Hooks].
func (NoHooks) OnItemsRemoved(context.Context, meta.Tx, RemovedEvent) error { return nil }
