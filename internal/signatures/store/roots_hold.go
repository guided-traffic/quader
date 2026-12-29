package store

import (
	"context"
	"crypto/sha256"
	"time"

	"github.com/guided-traffic/quader/internal/jobs"
	"github.com/guided-traffic/quader/internal/journal"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
	"github.com/guided-traffic/quader/internal/signatures/shipped"
)

// The hold of the public Sigstore root and npm's keys after a restore (R-SIG-017, R-SIG-041, Q-SIG-8430). A refresh that takes something
// away journals which document it narrowed; where the restored database uses an older one, the replay puts it out of use until a refresh
// succeeds or a release ships that state.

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

// TrustRootEntry is the journal entry of signature.trust_root.updated: the TUF version a refresh stored, the digests of the two documents
// and which of them know less than the ones before, and whether the refresh let a kept version go, after which a lower number is the later
// state (Q-SIG-4040).
type TrustRootEntry struct {
	TUFVersion  int64         `json:"tufVersion"`
	TrustedRoot TrustRootFile `json:"trustedRoot"`
	NPMKeys     TrustRootFile `json:"npmKeys"`
	LetGo       bool          `json:"letGo"`
}

// TrustRootFile is one document of a [TrustRootEntry].
type TrustRootFile struct {
	Narrowed bool   `json:"narrowed"`
	SHA256   string `json:"sha256"`
}

func trustRootFile(doc []byte, narrowed bool) TrustRootFile {
	sum := sha256.Sum256(doc)
	return TrustRootFile{Narrowed: narrowed, SHA256: hexOf(sum[:])}
}

// rootsHold is the hold of the two documents: the TUF version each is out of use for, 0 for none, and when the last replayed refresh that
// let a version go ran, zero for none: the numbers of the refreshes after it do not order with those before it.
type rootsHold struct {
	root, npm int64
	letGo     time.Time
}

// active reports whether a document is held.
func (h rootsHold) active() bool { return h.root > 0 || h.npm > 0 }

// rootsInUse are the documents a database uses: their digests, their TUF version, and when the release was built whose documents they are,
// zero for a refresh's.
type rootsInUse struct {
	root, npm string
	version   int64
	built     time.Time
}

// usedRoots answers what the stored rows and a release make of the documents in use (storedInUse).
func usedRoots(have map[string]StoredRoot, rel shipped.Snapshot) rootsInUse {
	if !storedInUse(have, rel) {
		return rootsInUse{
			root: trustRootFile(rel.TrustedRoot, false).SHA256, npm: trustRootFile(rel.NPMKeys, false).SHA256,
			version: rel.TUFVersion, built: rel.BuiltAt,
		}
	}
	return rootsInUse{
		root:    trustRootFile(have[shipped.TargetTrustedRoot].Document, false).SHA256,
		npm:     trustRootFile(have[shipped.TargetNPMKeys].Document, false).SHA256,
		version: targetsVersion(have),
	}
}

// rootsReplay is what the replay makes of an entry: the hold afterwards, whether it differs, and the outcome of each document, "" for one
// the entry does not concern.
type rootsReplay struct {
	hold      rootsHold
	changed   bool
	root, npm journal.Outcome
}

// decideRoots replays the entry of a refresh, which ran at the time at, over the documents in use and the hold before it. A document the
// refresh narrowed is held unless the state in use is the entry's or a later one: the same bytes, a release built after the refresh, or a
// version that reaches the entry's, which a number says only while no refresh between the two let a version go. A hold that is there is
// raised to a later entry's version and never ended. A refresh that let a version go is remembered also when it narrowed nothing.
func decideRoots(e TrustRootEntry, at time.Time, use rootsInUse, held rootsHold) rootsReplay {
	at = at.UTC().Truncate(time.Microsecond) // as the database keeps it, so that a second pass finds its own hold
	hold := held
	later := at.After(held.letGo) // of an entry the hold does not know yet
	newer := use.built.After(at)
	same := e.TrustedRoot.SHA256 == use.root && e.NPMKeys.SHA256 == use.npm
	if e.LetGo && later && !newer && !same {
		hold.letGo = at
		if hold.root > 0 {
			hold.root = e.TUFVersion
		}
		if hold.npm > 0 {
			hold.npm = e.TUFVersion
		}
	}
	ordered := !e.LetGo && (held.letGo.IsZero() || !later)
	reached := newer || ordered && use.version >= e.TUFVersion
	one := func(f TrustRootFile, inUse string, version *int64) journal.Outcome {
		switch {
		case !f.Narrowed:
			return ""
		case *version > 0:
			if later {
				*version = max(*version, e.TUFVersion)
			}
			return journal.AlreadyInEffect
		case reached || f.SHA256 == inUse:
			return journal.AlreadyInEffect
		}
		*version = e.TUFVersion
		return journal.Suspended
	}
	out := rootsReplay{root: one(e.TrustedRoot, use.root, &hold.root), npm: one(e.NPMKeys, use.npm, &hold.npm)}
	out.hold, out.changed = hold, hold != held
	return out
}

// after is the hold that is left once a release's migration ran and the database uses use: a document stays held while the one in use is
// older than the version it is held for. After a refresh that let a version go only a release built later says that it is not older.
func (h rootsHold) after(use rootsInUse) rootsHold {
	if !h.letGo.IsZero() && !use.built.After(h.letGo) {
		return h
	}
	if use.version >= h.root {
		h.root = 0
	}
	if use.version >= h.npm {
		h.npm = 0
	}
	if !h.active() {
		h.letGo = time.Time{}
	}
	return h
}

// lockHold reads the hold and locks the settings row, the first statement of a transaction that sets or ends it.
func lockHold(ctx context.Context, qs *q.Queries) (rootsHold, error) {
	r, err := qs.SignatureRootsHeldLock(ctx)
	return rootsHold{root: r.TrustedRootHeldFor, npm: r.NpmKeysHeldFor, letGo: timeOf(r.RootsLetGoAt.Valid, r.RootsLetGoAt.Time)}, err
}

func storeHold(ctx context.Context, qs *q.Queries, h rootsHold) error {
	return qs.SignatureRootsHold(ctx, q.SignatureRootsHoldParams{TrustedRootHeldFor: h.root, NpmKeysHeldFor: h.npm, LetGoAt: rfc3339(h.letGo)})
}
