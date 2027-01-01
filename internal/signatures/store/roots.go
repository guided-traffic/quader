package store

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/guided-traffic/quader/internal/audit"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
	"github.com/guided-traffic/quader/internal/signatures"
	"github.com/guided-traffic/quader/internal/signatures/anchors"
	"github.com/guided-traffic/quader/internal/signatures/shipped"
)

// The writes of the task signature-trust-root and quader migrate's record of the release's snapshot (R-SIG-017, R-SIG-039, Q-SIG-433).

// KeptTUFRoot answers the newest TUF root a refresh verified, nil before the first one: the next refresh starts its chain from it or from a
// newer one of the release (shipped.NewestRoot).
func (s *Store) KeptTUFRoot(ctx context.Context) ([]byte, error) {
	var out []byte
	err := s.in(ctx, func(qs *q.Queries, _ meta.Tx) error {
		have, err := trustRoots(ctx, qs)
		out = have[shipped.MetadataRoot].Document
		return err
	})
	return out, err
}

// StoreTrustRoot stores the two targets of a refresh when its TUF version is newer than the stored one and the release's (R-SIG-017), in
// one transaction: the documents, the last failure cleared, the anchor epoch raised, the change area announced, the trust job woken,
// signature.trust_root.updated recorded, the anchors marked narrowed whose material the refresh took something from (R-SIG-066,
// Q-SIG-431), and the invalid verdicts made due again that the material of the shipped anchors sigstore-public and npmjs may have decided
// (a log entry or a timestamp the previous root refuted, an npm key it replaced; R-SIG-016, Q-SIG-430). Every refresh that is not refused,
// newer or not, clears the last failure, records that the root in use was confirmed current (Q-SIG-536), ends the hold of a restore it has
// reached (Q-SIG-45710: the epoch rises and the verdicts made without the held root are due again), and keeps the TUF root, the snapshot,
// the targets metadata and npm's role it verified where their version rose. A refresh that verified an older version of a role than an
// earlier one or than the release ships, or that has not reached what a restore holds the root for ([rootsHold.reachedBy]), is a
// *shipped.RollbackError and changes nothing, the last failure included. A kept or shipped document that does not verify under the
// refreshed metadata any more holds nothing back (shipped.Floors): what the refresh verified replaces it, the two targets with it,
// whatever their number, and the event names the version let go. A refresh that takes something away or lets a version go is journaled
// ([entryOf]). It reports whether it stored.
func (s *Store) StoreTrustRoot(ctx context.Context, r shipped.Refreshed) (bool, error) {
	stored := false
	err := s.in(ctx, func(qs *q.Queries, tx meta.Tx) error {
		// The settings row is the lock of two refreshes (R-SIG-012), so it is taken before the comparison; a refusal rolls it back, the
		// success it records included.
		held, err := lockHold(ctx, qs)
		if err != nil {
			return err
		}
		if err := qs.SignatureTrustRootSucceeded(ctx); err != nil {
			return err
		}
		have, err := trustRoots(ctx, qs)
		if err != nil {
			return err
		}
		kept, rel := rolesKept(have), shipped.Release()
		floor, relFloor, letGo := shipped.Floors(kept, rel.Metadata, r.Roles())
		if err := shipped.CheckRollback(floor, relFloor, r.Versions()); err != nil {
			return err
		}
		snapshotLetGo := kept.Snapshot.Version > 0 && floor.Snapshot == 0
		if err := endHold(ctx, qs, held, r.TUFVersion, snapshotLetGo); err != nil {
			return err
		}
		if err := keepMetadata(ctx, qs, kept, floor, r.Roles()); err != nil {
			return err
		}
		if floor == kept.Versions() && !newTargets(targetsVersion(have), r.TUFVersion, rel.TUFVersion, relFloor.Snapshot) {
			if !held.active() {
				return nil
			}
			return s.rootsChanged(ctx, qs, tx, false, false)
		}
		inUse, _ := documentsInUse(have)
		for name, doc := range map[string][]byte{shipped.TargetTrustedRoot: r.TrustedRoot, shipped.TargetNPMKeys: r.NPMKeys} {
			if err := qs.SignatureStoreTrustRoot(ctx, q.SignatureStoreTrustRootParams{Name: name, Document: doc, TufVersionNumber: r.TUFVersion}); err != nil {
				return err
			}
		}
		root := shipped.TrustedRootNarrows(inUse.TrustedRoot, r.TrustedRoot)
		npm := shipped.NPMKeysNarrow(inUse.NPMKeys, r.NPMKeys)
		if err := s.o.Audit.RecordTx(ctx, tx, rootsEvent(rootsChange{
			source: signatures.TrustRootRefreshed, tufVersion: r.TUFVersion, rootVersion: max(r.Root.Version, kept.Root.Version),
			trustedRoot: r.TrustedRoot, npmKeys: r.NPMKeys, root: root, npm: npm, snapshotLetGo: snapshotLetGo, letGo: letGo,
		})); err != nil {
			return err
		}
		stored = true
		return s.rootsChanged(ctx, qs, tx, root, npm)
	})
	return stored && err == nil, err
}

// endHold ends the hold a refresh reached, or refuses the refresh as a step back. Without a held document the time a replay remembered goes
// with any refresh.
func endHold(ctx context.Context, qs *q.Queries, held rootsHold, version int64, letGo bool) error {
	if !held.reachedBy(version, letGo) {
		return &shipped.RollbackError{Role: shipped.RoleSnapshot, Got: version, Floor: held.version(), Held: true}
	}
	if held == (rootsHold{}) {
		return nil
	}
	return storeHold(ctx, qs, rootsHold{})
}

// rootsChanged makes a change of the documents in use count: the epoch rises and wakes the trust job, the anchors that read a document that
// narrowed carry it, and the invalid verdicts the documents may have decided are due again.
func (s *Store) rootsChanged(ctx context.Context, qs *q.Queries, tx meta.Tx, root, npm bool) error {
	epoch, err := s.changed(ctx, qs, tx)
	if err != nil {
		return err
	}
	if err := markRootNarrowed(ctx, qs, epoch, root, npm); err != nil {
		return err
	}
	return s.recheckInvalid(ctx, qs, tx)
}

// rootUpdated is the details of signature.trust_root.updated.
type rootUpdated struct {
	// Source is what changed the two documents: the task (signatures.TrustRootRefreshed) or an upgrade (signatures.TrustRootRelease).
	Source     string          `json:"source"`
	TUFVersion int64           `json:"tufVersion"`
	Targets    []string        `json:"targets"`
	LetGo      []shipped.LetGo `json:"letGo,omitempty"`
	// Narrowed are the targets the change took something from; the Bastion's feed reads it (R-SIG-075).
	Narrowed []string `json:"narrowed,omitempty"`
}

// rootsChange is a change of the two documents by a refresh or by a release.
type rootsChange struct {
	source string
	// tufVersion is the version of the snapshot the documents were read at, rootVersion the one of the newest TUF root known then.
	tufVersion, rootVersion int64
	// builtAt is when a release's snapshot was taken, zero for a refresh.
	builtAt              time.Time
	trustedRoot, npmKeys []byte
	// root and npm report which document lost something, snapshotLetGo that the kept snapshot was let go, whatever its number; letGo are the
	// kept versions let go that are above the change's.
	root, npm, snapshotLetGo bool
	letGo                    []shipped.LetGo
}

// takes reports whether the change narrowed a document or let a kept version go: what its event is journaled for.
func (c rootsChange) takes() bool { return c.root || c.npm || c.snapshotLetGo || len(c.letGo) > 0 }

// rootsEvent is signature.trust_root.updated for a change of a refresh and of a release alike, with the journal entry where it takes
// something ([entryOf]).
func rootsEvent(c rootsChange) audit.Event {
	ev := audit.Event{
		Type: audit.EventSignatureTrustRootUpdated, Actor: SystemActor(), Outcome: audit.Success,
		Details: details(rootUpdated{
			Source: c.source, TUFVersion: c.tufVersion, Targets: []string{shipped.TargetTrustedRoot, shipped.TargetNPMKeys}, LetGo: c.letGo,
			Narrowed: narrowedTargets(c.root, c.npm),
		}),
	}
	if entry := entryOf(c); entry != nil {
		ev.Journal = details(entry)
	}
	return ev
}

func narrowedTargets(root, npm bool) []string {
	var out []string
	if root {
		out = append(out, shipped.TargetTrustedRoot)
	}
	if npm {
		out = append(out, shipped.TargetNPMKeys)
	}
	return out
}

// newTargets reports whether a refresh at the snapshot version got, which no floor refuses, brings other targets than those in use: stored
// is the stored targets' version, release the release's, and relFloor 0 when the release's snapshot does not count any more.
func newTargets(stored, got, release, relFloor int64) bool {
	return got != stored && (max(stored, got) > release || relFloor == 0)
}

// targetsVersion is the snapshot's version the stored targets were read at, 0 before the first.
func targetsVersion(have map[string]StoredRoot) int64 {
	return max(have[shipped.TargetTrustedRoot].TUFVersion, have[shipped.TargetNPMKeys].TUFVersion)
}

// rolesKept is the TUF metadata earlier refreshes or a release brought, the zero for a role not kept yet.
func rolesKept(have map[string]StoredRoot) shipped.Roles {
	of := func(name string) shipped.Metadata {
		return shipped.Metadata{Document: have[name].Document, Version: have[name].TUFVersion}
	}
	return shipped.Roles{
		Root: of(shipped.MetadataRoot), Snapshot: of(shipped.MetadataSnapshot),
		Targets: of(shipped.MetadataTargets), NPMRole: of(shipped.MetadataNPMRole),
	}
}

// keepMetadata stores the TUF metadata whose version is above what counts of the kept one: the kept version, or nothing once it was let go
// (floor). The root's version always counts.
func keepMetadata(ctx context.Context, qs *q.Queries, kept shipped.Roles, floor shipped.Versions, r shipped.Roles) error {
	floors := map[string]int64{
		shipped.MetadataRoot: kept.Root.Version, shipped.MetadataSnapshot: floor.Snapshot,
		shipped.MetadataTargets: floor.Targets, shipped.MetadataNPMRole: floor.NPMRole,
	}
	for name, m := range r.ByName() {
		if m.Version <= floors[name] {
			continue
		}
		if err := qs.SignatureStoreTrustRoot(ctx, q.SignatureStoreTrustRootParams{Name: name, Document: m.Document, TufVersionNumber: m.Version}); err != nil {
			return fmt.Errorf("keep %s: %w", name, err)
		}
	}
	return nil
}

// storedInUse reports whether the stored targets are in use rather than the release's (shipped.Snapshot.Compare).
func storedInUse(have map[string]StoredRoot, rel shipped.Snapshot) bool {
	stored := targetsVersion(have)
	return stored > 0 && rel.Compare(rolesKept(have), stored) < 0
}

// documentsInUse is the trusted root and npm's keys the scopes read: the stored targets while they are in use, which stored reports, else
// the release's.
func documentsInUse(have map[string]StoredRoot) (docs shipped.Snapshot, stored bool) {
	rel := shipped.Release()
	if !storedInUse(have, rel) {
		return rel, false
	}
	if r, ok := have[shipped.TargetTrustedRoot]; ok {
		rel.TrustedRoot = r.Document
	}
	if r, ok := have[shipped.TargetNPMKeys]; ok {
		rel.NPMKeys = r.Document
	}
	return rel, true
}

// ApplyRelease records the release's two TUF targets, with the metadata they were verified through, in quader migrate's transaction when its
// TUF version is newer than every stored one or the stored one's kept snapshot does not verify any more (shipped.Snapshot.Compare), and
// narrows as a refresh does what the documents in use before lose by it (R-SIG-017, R-SIG-066, Q-SIG-433): an upgrade whose
// snapshot dropped a log or an npm key holds back the rows of the previous documents until the trust job computed them again. Replicas
// of the previous release read the recorded documents from the commit on, since they are newer than their own snapshot, so during a
// rollout every trust job computes with the same root. A release older than what is stored changes no document. A change of a document in
// use and a kept version let go are recorded and journaled as a refresh's are ([rootsEvent], Q-SIG-109500). The hold of a restore ends
// for a document whose version in use reached the one it is held for, and for both with a release in use that was built after the refresh
// they are held for ([rootsHold.afterRelease], Q-SIG-8430, Q-SIG-55600).
func (s *Store) ApplyRelease(ctx context.Context, tx meta.Tx, rel shipped.Snapshot) error {
	qs, err := queries(tx)
	if err != nil {
		return err
	}
	held, err := lockHold(ctx, qs)
	if err != nil {
		return err
	}
	have, err := trustRoots(ctx, qs)
	if err != nil {
		return err
	}
	step, change := releaseStepOf(have, rel), rootsChange{}
	if step.record {
		kept := rolesKept(have)
		floor, letGo := rel.Floors(kept)
		if err := recordRelease(ctx, qs, kept, floor, rel); err != nil {
			return err
		}
		change = releaseChange(kept, floor, letGo, rel, step)
		if step.changed || change.takes() {
			if err := s.o.Audit.RecordTx(ctx, tx, rootsEvent(change)); err != nil {
				return err
			}
		}
	}
	left := held.afterRelease(usedRoots(have, rel), change.snapshotLetGo)
	if left != held {
		if err := storeHold(ctx, qs, left); err != nil {
			return err
		}
	}
	if !step.changed && left == held {
		return nil
	}
	return s.rootsChanged(ctx, qs, tx, step.root, step.npm)
}

// releaseChange is what a recorded release changes: step of the two documents, floor and letGo of the kept metadata.
func releaseChange(kept shipped.Roles, floor shipped.Versions, letGo []shipped.LetGo, rel shipped.Snapshot, step releaseStep) rootsChange {
	newest, _ := shipped.SnapshotRoot(kept.Root.Document, rel.Metadata.Snapshot.Document)
	return rootsChange{
		source: signatures.TrustRootRelease, tufVersion: rel.TUFVersion, rootVersion: max(newest, kept.Root.Version), builtAt: rel.BuiltAt,
		trustedRoot: rel.TrustedRoot, npmKeys: rel.NPMKeys, root: step.root, npm: step.npm,
		snapshotLetGo: kept.Snapshot.Version > 0 && floor.Snapshot == 0, letGo: letGo,
	}
}

// recordRelease stores the release's two targets and the metadata they were verified through, where it is newer than what counts of the kept
// (floor).
func recordRelease(ctx context.Context, qs *q.Queries, kept shipped.Roles, floor shipped.Versions, rel shipped.Snapshot) error {
	for name, doc := range map[string][]byte{shipped.TargetTrustedRoot: rel.TrustedRoot, shipped.TargetNPMKeys: rel.NPMKeys} {
		if err := qs.SignatureStoreReleaseRoot(ctx, q.SignatureStoreReleaseRootParams{
			Name: name, Document: doc, TufVersionNumber: rel.TUFVersion, BuiltAt: rfc3339(rel.BuiltAt),
		}); err != nil {
			return fmt.Errorf("record the release's %s: %w", name, err)
		}
	}
	return keepMetadata(ctx, qs, kept, floor, rel.Metadata)
}

// releaseStep is what quader migrate does with the release's snapshot: record it, raise the anchor epoch because a document in use
// changed, and which of the two documents it narrowed.
type releaseStep struct {
	record, changed, root, npm bool
}

// releaseStepOf compares the release's snapshot with the stored documents. A snapshot no newer than a stored one that still counts is not
// recorded: a refresh or a newer release is in use. A target stored nowhere is recorded without a comparison: there is nothing in use to
// narrow against but the release's own snapshot.
func releaseStepOf(have map[string]StoredRoot, rel shipped.Snapshot) releaseStep {
	if rel.Compare(rolesKept(have), targetsVersion(have)) <= 0 {
		return releaseStep{}
	}
	out := releaseStep{record: true}
	if r, ok := have[shipped.TargetTrustedRoot]; ok {
		out.root = shipped.TrustedRootNarrows(r.Document, rel.TrustedRoot)
		out.changed = !bytes.Equal(r.Document, rel.TrustedRoot)
	}
	if r, ok := have[shipped.TargetNPMKeys]; ok {
		out.npm = shipped.NPMKeysNarrow(r.Document, rel.NPMKeys)
		out.changed = out.changed || !bytes.Equal(r.Document, rel.NPMKeys)
	}
	return out
}

// markRootNarrowed records an epoch on the anchors whose material a new trusted root or new npm keys narrowed for the gate (R-SIG-066,
// Q-SIG-431): when the trusted root lost or changed an entry, every Sigstore anchor that reads the public root (sigstore-public and an
// identity of any scope with the trust root public); when npm's keys lost or changed one, npmjs. A change that only adds narrows
// nothing: the trust job's new rows bring what it adds.
func markRootNarrowed(ctx context.Context, qs *q.Queries, epoch int64, root, npm bool) error {
	if !root && !npm {
		return nil
	}
	rows, err := qs.SignatureAnchorsEnabled(ctx)
	if err != nil {
		return err
	}
	for _, a := range rows {
		if !readsRefreshed(a.Scope, a.Key, a.Kind, a.Material, root, npm) {
			continue
		}
		if err := qs.SignatureAnchorNarrowed(ctx, q.SignatureAnchorNarrowedParams{ID: a.ID, Epoch: epoch}); err != nil {
			return err
		}
	}
	return nil
}

// readsRefreshed reports whether an anchor's material is a document a refresh narrowed: a Sigstore anchor of the public root when the
// root narrowed, the shipped npmjs when npm's keys did.
func readsRefreshed(scope, key, kind string, material json.RawMessage, root, npm bool) bool {
	if npm && scope == anchors.ScopeShipped && key == shipped.KeyNPMJS {
		return true
	}
	if !root || kind != anchors.KindSigstore {
		return false
	}
	m := storedMaterial(material)
	return m.Sigstore != nil && m.Sigstore.TrustRoot == anchors.TrustRootPublic
}

// TrustRootFailed keeps a failure of the task (the stored documents stay) and records signature.trust_root.failed at most once a day
// for the installation (R-SIG-039, mode A: the event goes through the bounded buffer after the commit).
func (s *Store) TrustRootFailed(ctx context.Context, code, detail string) error {
	report := false
	err := s.in(ctx, func(qs *q.Queries, _ meta.Tx) (err error) {
		report, err = qs.SignatureTrustRootFailed(ctx, detail)
		return err
	})
	if err != nil {
		return err
	}
	if report {
		s.o.Audit.Record(ctx, audit.Event{
			Type: audit.EventSignatureTrustRootFailed, Actor: SystemActor(), Outcome: audit.Failure, Reason: code,
			Details: details(map[string]string{"code": code, "detail": detail}),
		})
	}
	return nil
}
