// Package items is the item store: the files of a repository on the blob store
// and the items tables, independent of the format that gives them a meaning
// (R-ARCH-009 `Host.Ingest()` and `Host.Items()`, R-STOR-005, R-STOR-007,
// R-STOR-012, R-STOR-013, R-STOR-015 to R-STOR-018). It spools a body, commits
// it with the link protocol (ancestor folders, the item row, the overwrite
// gate), reads items from PostgreSQL alone, opens their content through the
// verifying reader, lists a folder, removes a subtree (at once or by the
// `items-delete` job) and counts downloads.
//
// The package makes no decision and imports no authorization: whoever calls it
// has decided what it asks for. The generic layer (internal/files) decides on the
// request's index before it calls and hands the store the checks that must run in
// the store's transactions as callbacks; the proxy commits a remote fill with no
// caller to decide for; a format commits an upload through the host. The
// architecture test refuses an import of internal/authz here (R-ARCH-002), which
// is how "no authz calls" is held by construction.
//
// A format's storage hooks run in the transaction of the change they concern
// ([Hooks]); the audit events of a commit and of a removal are written in that
// transaction too. Nothing here keeps state between requests (R-ARCH-032) except
// the write-only buffer of the download statistics.
package items

import (
	"context"
	"io"
	"log/slog"
	"strconv"
	"strings"
	"sync/atomic"

	"github.com/guided-traffic/quader/internal/qname"

	"github.com/guided-traffic/quader/internal/audit"
	"github.com/guided-traffic/quader/internal/auth/principal"
	"github.com/guided-traffic/quader/internal/blob"
	"github.com/guided-traffic/quader/internal/config"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/jobs"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
	"github.com/guided-traffic/quader/internal/repository"
	"github.com/guided-traffic/quader/internal/servefacts"
	"github.com/guided-traffic/quader/internal/vuln"
)

// Spooled is a body in the replica-local spool with its digests, ready to commit
// (R-STOR-004). The store owns neither it nor its lifetime: the caller closes it.
type Spooled = blob.Spooled

// Expected are digests a client announced for a body; a body that differs is
// refused after it was read (R-STOR-007). The same values are stored with the item
// as its declared digests.
type Expected = blob.Expected

// Blobs is the part of the blob store the item store uses; *blob.Store implements
// it.
type Blobs interface {
	Ingest(ctx context.Context, body io.Reader, o blob.IngestOptions) (*blob.Spooled, error)
	Bound(body io.Reader, o blob.IngestOptions) (io.Reader, error)
	CommitAll(ctx context.Context, sps []*blob.Spooled, link blob.LinkFunc) ([]blob.CommitResult, error)
	LinkExisting(ctx context.Context, d blob.Digest, link blob.LinkFunc) error
	Open(ctx context.Context, d blob.Digest, size int64, o blob.OpenOptions) (io.ReadCloser, error)
	RecheckMissing(ctx context.Context, d blob.Digest, size int64) bool
}

// JobEnqueuer enqueues a job in the caller's transaction; *jobs.Queue implements
// it.
type JobEnqueuer interface {
	Enqueue(ctx context.Context, tx meta.Tx, e jobs.EnqueueSpec) (jobs.Result, error)
}

// ActivitySink receives "this repository was used" (repository.Activity).
type ActivitySink interface{ Touch(repoID string) }

// Runner is the database of the store: its transactions, and a read of one statement outside a transaction, which the item
// lookup of a download runs on (architecture.md R-ARCH-027, Q-ARCH-1292). *postgres.DB and the restore's session implement it.
type Runner interface {
	meta.Runner
	Read(ctx context.Context, fn func(q.DBTX) error) error
}

// Options configure [New].
type Options struct {
	Runner Runner
	Blobs  Blobs
	// Recorder records the artifact.* events; nil discards them.
	Recorder audit.Recorder
	// Jobs enqueues the deletion job of a large subtree; nil makes a subtree above
	// storage.delete.max_sync_items fail with 503.
	Jobs JobEnqueuer
	// Hooks are the storage hooks of the formats; nil runs none.
	Hooks Hooks
	// Storage is the storage section: delete bounds.
	Storage config.Storage
	// RecordDownloads is audit.record_downloads (R-OPS-015).
	RecordDownloads bool
	// Activity and Stats are the write-only buffers; nil disables them.
	Activity ActivitySink
	Stats    *Stats
	Log      *slog.Logger
	// Units names the unit of an item that a change of it is part of (operations-and-observability.md R-OPS-056): what the
	// repository's format classifies the path in and declares its unit to be. The events of a push and of a delete name it, so that
	// the audit log shows the act as one row. Nil names none.
	Units func(format, path string) DownloadUnit
	// NoDownload reports whether the answer of a request is no download although it serves the content: the GET a Bastion sends
	// to answer a caller's HEAD (bastion.md R-BAS-059, Q-BAS-479) and the stored file a Bastion asks for as the source of a Xet
	// xorb (Q-BAS-570), which [Store.Served] records as it records a HEAD, not at all. Nil makes every served answer a download.
	NoDownload func(ctx context.Context) bool
	// Cursors seal the hidden position of a listing's cursor (R-STOR-017): the key ring's keys under CursorKeyInfo, the same on every
	// replica. Nil seals with a random key of this process (the restore's store and the unit tests list nothing across replicas).
	Cursors CursorKeys
	// OwnJournal reports that a format journals its removals and restores with events and a replay of its own
	// (formats.Descriptor.RemovalJournal), so the item store writes no entry of the revocation journal for its files (Q-STOR-792). Nil:
	// the item store journals every format's.
	OwnJournal func(format string) bool
	// StoredJournal reports that the item store journals the file stored at the path of a local repository of the format
	// (formats.Descriptor.StoredJournal, Q-ARCH-1523; formats.ItemLinker.JournalsStored, Q-ARCH-1533); lead is false for the companion
	// of a commit. Nil: no format's.
	StoredJournal func(format, path string, lead bool) bool
}

// Store is the item store.
type Store struct {
	run      Runner
	blobs    Blobs
	rec      audit.Recorder
	jobs     JobEnqueuer
	hooks    Hooks
	jobGuard atomic.Pointer[JobGuard]
	cfg      config.Storage
	download bool
	activity ActivitySink
	stats    *Stats
	log      *slog.Logger
	units    func(format, path string) DownloadUnit
	noDl     func(ctx context.Context) bool
	cursors  CursorKeys
	ownJrnl  func(format string) bool
	stored   func(format, path string, lead bool) bool
}

// New creates the store.
func New(o Options) (*Store, error) {
	switch {
	case o.Runner == nil:
		return nil, errs.E(errs.Internal, errs.CodeInternal, "items: no transaction runner")
	case o.Blobs == nil:
		return nil, errs.E(errs.Internal, errs.CodeInternal, "items: no blob store")
	}
	if o.Recorder == nil {
		o.Recorder = audit.Nop{}
	}
	if o.Hooks == nil {
		o.Hooks = NoHooks{}
	}
	if o.Log == nil {
		o.Log = slog.New(slog.DiscardHandler)
	}
	if o.Cursors == nil {
		o.Cursors = newProcessKeys()
	}
	return &Store{
		run: o.Runner, blobs: o.Blobs, rec: o.Recorder, jobs: o.Jobs, hooks: o.Hooks, cfg: o.Storage,
		download: o.RecordDownloads, activity: o.Activity, stats: o.Stats, log: o.Log, units: o.Units, noDl: o.NoDownload,
		cursors: o.Cursors, ownJrnl: o.OwnJournal, stored: o.StoredJournal,
	}, nil
}

// RepoRef names the repository an operation concerns: the numeric id of the items
// tables, the key the audit events carry, and the class and format a storage hook
// dispatches on. Class and Format are empty for a job queued before the job
// carried them.
type RepoRef struct {
	ID     int64
	Name   qname.Repo
	Class  string
	Format string
	// Vuln is the download policy of the vulnerability scanning for the repository (R-VULN-015). A lookup of an item
	// through Live reads the blocking finding of the item's version in the same query when the policy is enabled
	// (Item.Block); the zero value is a repository that is not scanned and a caller that is no download. It never
	// travels in a job: the job carries the reference it was queued with.
	Vuln vuln.Policy `json:"-"`
	// Facts names the rows the serve-time check of the format decides on; Live reads them with the item, in the same
	// statement (R-ARCH-027, [servefacts]). The zero value reads none. Like Vuln it never travels in a job.
	Facts servefacts.Key `json:"-"`
	// Entry asks Live for the cache entry of a remote repository's artifact at the path, in the same statement
	// (Item.EntryStored). Nil asks for none.
	Entry *EntryProbe `json:"-"`
}

// EntryProbe names the cache entry [Store.Live] looks for beside the item: the variant of the entry at the item's path.
type EntryProbe struct{ Variant string }

// RepoOf converts a repository read model. The id of a repository is the decimal
// text of its row; one that is not a number yields 0 and matches no item.
func RepoOf(r repository.Repository) RepoRef {
	var n int64
	for i := range len(r.ID) {
		if r.ID[i] < '0' || r.ID[i] > '9' {
			n = 0
			break
		}
		n = n*10 + int64(r.ID[i]-'0')
	}
	return RepoRef{ID: n, Name: r.Name, Class: string(r.Class), Format: r.Format}
}

// touch records the use of a repository.
func (s *Store) touch(repoID int64) {
	if s.activity != nil {
		s.activity.Touch(strconv.FormatInt(repoID, 10))
	}
}

// ParentOf returns the parent path of a canonical path: "" for a top-level entry.
func ParentOf(p string) string {
	if i := strings.LastIndexByte(p, '/'); i >= 0 {
		return p[:i]
	}
	return ""
}

// ancestors lists the ancestor folders of a canonical path from the top:
// "a/b/c" has "a" and "a/b".
func ancestors(p string) []string {
	var out []string
	for i := range len(p) {
		if p[i] == '/' {
			out = append(out, p[:i])
		}
	}
	return out
}

// subtreeBounds returns the range [lo, hi) of the paths below a folder in the "C"
// collation: lo is the folder plus "/", hi the folder plus "0" (the byte after
// "/"). The root has no bounds.
func subtreeBounds(p string) (lo, hi string) {
	if p == "" {
		return "", ""
	}
	return p + "/", p + "0"
}

// actorID returns the actor's principal id when it is one, "" otherwise (a
// break-glass administrator has no row of the principal table).
func actorID(a audit.Actor) string { return principal.IDOrEmpty(a.ID) }
