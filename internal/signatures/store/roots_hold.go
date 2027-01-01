package store

import (
	"context"
	"crypto/sha256"
	"fmt"
	"time"

	"github.com/guided-traffic/quader/internal/jobs"
	"github.com/guided-traffic/quader/internal/journal"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
	"github.com/guided-traffic/quader/internal/signatures/shipped"
)

// The hold of the public Sigstore root and npm's keys after a restore (R-SIG-017, R-SIG-041, Q-SIG-8430). A refresh or an upgrade that takes
// something away journals which document it narrowed; where the restored database uses an older one, the replay puts it out of use until a refresh
// reaches that state (Q-SIG-45710) or a release ships it, by its number or because it was built after that refresh (Q-SIG-55600).

// The task that refreshes the public Sigstore root and npm's keys from the TUF repository (R-SIG-017). Its kind is declared here, because
// the replay of a restore queues it with the hold; the application registers it with its handler (job.RunTrustRoot).
const (
	KindTrustRoot = "signature-trust-root"
	// QueueSignatures is the queue of the signatures' jobs (jobs.workers.signatures), so that neither the malware scanning nor the
	// advisory sync waits behind a backlog of signatures.
	QueueSignatures = "signatures"
)

// TrustRootKind is KindTrustRoot: queue signatures, exclusive (a scheduled task; a second run while one is queued or running adds
// nothing), three attempts.
var TrustRootKind = jobs.DeclareKind(KindTrustRoot, jobs.KindSpec{Queue: QueueSignatures, DedupMode: jobs.Exclusive, MaxAttempts: 3})

// TrustRootEntry is the journal entry of signature.trust_root.updated: the TUF version a refresh or an upgrade stored, the digests of the two
// documents and which of them know less than the ones before, and whether it let the kept snapshot go, whatever its number: the numbers of
// before and after a change of the snapshot's keys do not order (Q-SIG-4040, Q-SIG-45710). RootVersion is the version of the newest TUF root
// it verified or knew kept: the root names the snapshot's keys, so a snapshot that verifies under one as new is of after the change
// (Q-SIG-45720). BuiltAt is when the snapshot of an upgrade's release was taken, absent for a refresh, whose state is of the entry's time
// (Q-SIG-109500).
type TrustRootEntry struct {
	TUFVersion  int64         `json:"tufVersion"`
	RootVersion int64         `json:"rootVersion"`
	TrustedRoot TrustRootFile `json:"trustedRoot"`
	NPMKeys     TrustRootFile `json:"npmKeys"`
	LetGo       bool          `json:"letGo"`
	BuiltAt     time.Time     `json:"builtAt,omitzero"`
}

// stateAt is the time of the entry's state, by which it orders with the releases and with the time a hold keeps: of a refresh its own, which
// is the entry's. A release's is just before its snapshot was taken, so that the same release counts as having reached it, and never after
// the entry: no state is newer than its record.
func (e TrustRootEntry) stateAt(at time.Time) time.Time {
	if e.BuiltAt.IsZero() {
		return at
	}
	if built := dbTime(e.BuiltAt).Add(-time.Microsecond); built.Before(at) {
		return built
	}
	return at
}

// dbTime is a time as the database keeps it, so that a second pass finds its own hold.
func dbTime(t time.Time) time.Time { return t.UTC().Truncate(time.Microsecond) }

// TrustRootFile is one document of a [TrustRootEntry].
type TrustRootFile struct {
	Narrowed bool   `json:"narrowed"`
	SHA256   string `json:"sha256"`
}

// entryOf is the journal entry of a stored change that narrowed the root or npm's keys, let the kept snapshot go or, as its event lists, a
// version of any role; nil for one that took nothing away.
func entryOf(c rootsChange) *TrustRootEntry {
	if !c.takes() {
		return nil
	}
	return &TrustRootEntry{
		TUFVersion: c.tufVersion, RootVersion: c.rootVersion, LetGo: c.snapshotLetGo, BuiltAt: c.builtAt,
		TrustedRoot: trustRootFile(c.trustedRoot, c.root), NPMKeys: trustRootFile(c.npmKeys, c.npm),
	}
}

func trustRootFile(doc []byte, narrowed bool) TrustRootFile {
	sum := sha256.Sum256(doc)
	return TrustRootFile{Narrowed: narrowed, SHA256: hexOf(sum[:])}
}

// rootsHold is the hold of the two documents: the TUF version each is out of use for, 0 for none; when the latest refresh ran that set the
// hold or raised it, zero without a held document; and when the last replayed refresh that let the kept snapshot go ran, zero for none: the
// numbers of the refreshes after it do not order with those before it. Of an upgrade both are the time of its release's state
// ([TrustRootEntry.stateAt]).
type rootsHold struct {
	root, npm int64
	at, letGo time.Time
}

// active reports whether a document is held.
func (h rootsHold) active() bool { return h.root > 0 || h.npm > 0 }

// version is the snapshot's version both documents are back in use at, one snapshot's version covering both.
func (h rootsHold) version() int64 { return max(h.root, h.npm) }

// reachedBy reports whether a refresh at a snapshot version ends the hold: it reaches the version held for, and after a replayed refresh
// that let the kept snapshot go it let the restored one go too, since the numbers of before and after that do not order (Q-SIG-45710).
func (h rootsHold) reachedBy(version int64, letGo bool) bool {
	return !h.active() || version >= h.version() && (letGo || h.letGo.IsZero())
}

// before reports whether a release was built after every refresh the hold knows; the zero time is no release's. A held document without the
// time of its refresh is before none.
func (h rootsHold) before(built time.Time) bool {
	return h.active() != h.at.IsZero() && built.After(h.at) && built.After(h.letGo)
}

// heldAt makes the hold one for a refresh that ran at the time at, unless it is for a later one.
func (h *rootsHold) heldAt(at time.Time) {
	if at.After(h.at) {
		h.at = at
	}
}

// rootsInUse are the documents a database uses: their digests, their TUF version, and when the release was built whose documents they are,
// zero for a refresh's; and the version of the newest TUF root the database knows, with whether the snapshot of those documents verifies
// under it.
type rootsInUse struct {
	root, npm   string
	version     int64
	built       time.Time
	rootVersion int64
	verified    bool
}

// passed reports whether the documents in use are of after every change of the snapshot's keys an entry knew. An entry without a root's
// version says nothing of it.
func (u rootsInUse) passed(e TrustRootEntry) bool {
	return u.verified && e.RootVersion > 0 && u.rootVersion >= e.RootVersion
}

// usedRoots answers what the stored rows and a release make of the documents in use (storedInUse).
func usedRoots(have map[string]StoredRoot, rel shipped.Snapshot) rootsInUse {
	kept := rolesKept(have)
	out, snapshot := rootsInUse{
		root:    trustRootFile(have[shipped.TargetTrustedRoot].Document, false).SHA256,
		npm:     trustRootFile(have[shipped.TargetNPMKeys].Document, false).SHA256,
		version: targetsVersion(have),
	}, kept.Snapshot.Document
	if !storedInUse(have, rel) {
		out, snapshot = rootsInUse{
			root: trustRootFile(rel.TrustedRoot, false).SHA256, npm: trustRootFile(rel.NPMKeys, false).SHA256,
			version: rel.TUFVersion, built: rel.BuiltAt,
		}, rel.Metadata.Snapshot.Document
	}
	out.rootVersion, out.verified = shipped.SnapshotRoot(kept.Root.Document, snapshot)
	return out
}

// rootsReplay is what the replay makes of an entry: the hold afterwards, whether it differs, and the outcome of each document, "" for one
// the entry does not concern.
type rootsReplay struct {
	hold      rootsHold
	changed   bool
	root, npm journal.Outcome
}

// decideRoots replays the entry of a refresh or an upgrade, recorded at the time at, over the documents in use and the hold before it. A
// document it narrowed is held unless the state in use is the entry's or a later one: the same bytes, a release built after the refresh or as
// new as the upgrade's, or a version that reaches the entry's, which a number says only while no refresh between the two let the kept snapshot go, or where the
// documents in use have passed that change of keys (Q-SIG-45720). A hold that is there is raised to a later entry's version, takes the
// version of one whose numbers start again, and is never ended; its time is that of the latest entry it is for, and never moves back. A
// refresh that let the snapshot go is remembered, also when it narrowed nothing, unless the documents in use have passed it. An entry
// follows a let-go when it was recorded after the let-go's state, so one recorded between a release's snapshot and its upgrade follows that
// upgrade's let-go on a pass that knows it, and raises the hold then (more, never less); how old a state is, the time of the state.
func decideRoots(e TrustRootEntry, at time.Time, use rootsInUse, held rootsHold) rootsReplay {
	at = dbTime(at)
	state, hold := e.stateAt(at), held
	later := at.After(held.letGo) // of an entry the hold does not know yet
	newer, passed := use.built.After(state), use.passed(e)
	if e.LetGo && state.After(held.letGo) && !newer {
		if !passed {
			hold.letGo = state
		}
		if hold.root > 0 {
			hold.root = e.TUFVersion
		}
		if hold.npm > 0 {
			hold.npm = e.TUFVersion
		}
		if hold.active() {
			hold.heldAt(state)
		}
	}
	ordered := e.LetGo && passed || !e.LetGo && (held.letGo.IsZero() || !later)
	reached := newer || ordered && use.version >= e.TUFVersion
	one := func(f TrustRootFile, inUse string, version *int64) journal.Outcome {
		switch {
		case !f.Narrowed:
			return ""
		case *version > 0:
			if later {
				*version = max(*version, e.TUFVersion)
				hold.heldAt(state)
			}
			return journal.AlreadyInEffect
		case reached || f.SHA256 == inUse:
			return journal.AlreadyInEffect
		}
		*version = e.TUFVersion
		hold.heldAt(state)
		return journal.Suspended
	}
	out := rootsReplay{root: one(e.TrustedRoot, use.root, &hold.root), npm: one(e.NPMKeys, use.npm, &hold.npm)}
	out.hold, out.changed = hold, hold != held
	return out
}

// after is the hold that is left once a release's migration ran and the database uses use. A release built after every refresh the hold
// knows ends it, whatever its number (Q-SIG-55600). Else a document stays held while the one in use is older than the version it is held
// for, and after a refresh that let the kept snapshot go no number says that it is not older.
func (h rootsHold) after(use rootsInUse) rootsHold {
	if h.before(use.built) {
		return rootsHold{}
	}
	if !h.letGo.IsZero() {
		return h
	}
	if use.version >= h.root {
		h.root = 0
	}
	if use.version >= h.npm {
		h.npm = 0
	}
	if !h.active() {
		h.at = time.Time{}
	}
	return h
}

// afterRelease is what a release's migration leaves of the hold: after, and where the release let the restored snapshot go itself, the
// versions alone. From there on the numbers order again, so the next refresh or migration that reaches them ends the hold (Q-SIG-45710).
func (h rootsHold) afterRelease(use rootsInUse, letGo bool) rootsHold {
	h = h.after(use)
	if letGo {
		h.letGo = time.Time{}
	}
	return h
}

// lockHold reads the hold and locks the settings row, the first statement of a transaction that sets or ends it.
func lockHold(ctx context.Context, qs *q.Queries) (rootsHold, error) {
	r, err := qs.SignatureRootsHeldLock(ctx)
	return rootsHold{
		root: r.TrustedRootHeldFor, npm: r.NpmKeysHeldFor,
		at: timeOf(r.RootsHeldAt.Valid, r.RootsHeldAt.Time), letGo: timeOf(r.RootsLetGoAt.Valid, r.RootsLetGoAt.Time),
	}, err
}

func storeHold(ctx context.Context, qs *q.Queries, h rootsHold) error {
	return qs.SignatureRootsHold(ctx, q.SignatureRootsHoldParams{
		TrustedRootHeldFor: h.root, NpmKeysHeldFor: h.npm, HeldAt: rfc3339(h.at), LetGoAt: rfc3339(h.letGo),
	})
}

// WakeTrustRoot enqueues KindTrustRoot in tx; nothing is added while one is queued or running. The replay that holds a document and the job
// signature-verify while one is held ask with it, whatever maintenance.tasks says of the task's schedule (Q-SIG-109510).
func WakeTrustRoot(ctx context.Context, tx meta.Tx) error {
	if _, err := jobs.EnqueueTx(ctx, tx, TrustRootKind, jobs.EnqueueSpec{DedupKey: KindTrustRoot}); err != nil {
		return fmt.Errorf("wake %s: %w", KindTrustRoot, err)
	}
	return nil
}

// RootsHeld reports whether a restore holds the public root or npm's keys out of use, and when the task signature-trust-root last ran to its
// end, with a success or a failure; the zero time for never.
func (s *Store) RootsHeld(ctx context.Context) (held bool, lastRun time.Time, err error) {
	err = s.in(ctx, func(qs *q.Queries, _ meta.Tx) error {
		r, err := qs.SignatureRootsHeld(ctx)
		if err != nil {
			return err
		}
		held, lastRun = r.Held, timeOf(r.TrustRootCheckedAt.Valid, r.TrustRootCheckedAt.Time)
		if failed := timeOf(r.TrustRootErrorAt.Valid, r.TrustRootErrorAt.Time); failed.After(lastRun) {
			lastRun = failed
		}
		return nil
	})
	return held, lastRun, err
}
