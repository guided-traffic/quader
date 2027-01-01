package store

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"slices"

	"github.com/guided-traffic/quader/internal/audit"
	"github.com/guided-traffic/quader/internal/cluster"
	"github.com/guided-traffic/quader/internal/jobs"
	"github.com/guided-traffic/quader/internal/journal"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
	"github.com/guided-traffic/quader/internal/signatures"
	"github.com/guided-traffic/quader/internal/signatures/anchors"
	"github.com/guided-traffic/quader/internal/signatures/shipped"
)

// The replay of what narrowed trust (R-SIG-041, Q-SIG-42). A restore to t brings the anchors, the blocks and the switch back as they
// were at t; the replay re-applies what narrowed after t:
//
//   - signature.anchor.removed removes the anchor of the id, scope, project and key again;
//   - signature.anchor.updated cuts the anchor to what it and the journaled state both hold, or switches it off where the two cannot be
//     compared ([decideAnchor]); it adds no certificate, no key and no looser restriction. Of a shipped anchor it keeps a switch-off alone
//     ([replayShippedSwitch]);
//   - signature.signer.blocked blocks the signer again;
//   - signature.settings.changed that turned the switch off turns it off again;
//   - signature.release.withdrawn withdraws the release of the repository's gate again (stage 3, R-SIG-076);
//   - signature.trust_root.updated puts the public Sigstore root or npm's keys out of use where the restored ones are older than what the
//     refresh or the upgrade stored, and queues a refresh ([decideRoots], Q-SIG-8430).
//
// An anchor added after t is lost, which narrows (a timestamping authority apart: without it a signer is judged at the time of receipt
// again), and so is a release granted after t. The trust rows are transient: the trust job recomputes every one after the restore
// (R-SIG-041). A platform restore keeps them, so an anchor the replay wrote and a block it added carry the epoch of that write, by which
// the gate leaves older rows out (R-SIG-066), and the invalid verdicts that what an anchor lost may have decided are due ([replayedFrom]).
// The replay writes no audit event (Q-AUTHZ-232).

func init() {
	journal.Register(journal.Handler{Domain: "signatures", Events: []string{audit.EventSignatureAnchorRemoved}, Apply: replayAnchorRemoved})
	journal.Register(journal.Handler{Domain: "signatures", Events: []string{audit.EventSignatureAnchorUpdated}, Apply: replayAnchorUpdated})
	journal.Register(journal.Handler{Domain: "signatures", Events: []string{audit.EventSignatureSignerBlocked}, Apply: replayBlock})
	journal.Register(journal.Handler{Domain: "signatures", Events: []string{audit.EventSignatureSettingsChanged}, Apply: replaySwitchOff})
	journal.Register(journal.Handler{Domain: "signatures", Events: []string{audit.EventSignatureReleaseWithdrawn}, Apply: replayReleaseWithdrawn})
	journal.Register(journal.Handler{Domain: "signatures", Events: []string{audit.EventSignatureTrustRootUpdated}, Apply: replayTrustRoot})
}

// replayed raises the anchor epoch and announces the change area after a replay changed something; it answers the epoch.
func replayed(ctx context.Context, qs *q.Queries, tx meta.Tx, env journal.Env) (int64, error) {
	epoch, err := qs.SignatureRaiseEpoch(ctx)
	if err != nil {
		return 0, err
	}
	return epoch, env.Notify(tx, cluster.AreaSignatureAnchors, 1, map[string]int64{"epoch": epoch})
}

// replayedFrom is replayed for an anchor of scope the replay removed or took material from: the invalid verdicts that material may have
// decided are due again in the entry's transaction, as at the change itself (recheckInvalid). A project's anchor decides none. No job is
// woken: no worker runs beside the replay, and the task signature-verify takes the due rows.
func replayedFrom(ctx context.Context, qs *q.Queries, tx meta.Tx, env journal.Env, scope string) (int64, error) {
	epoch, err := replayed(ctx, qs, tx, env)
	if err != nil || scope == anchors.ScopeProject {
		return epoch, err
	}
	_, err = qs.SignatureRecheckInvalid(ctx)
	return epoch, err
}

func replayAnchorRemoved(ctx context.Context, tx meta.Tx, env journal.Env, o journal.Object) (journal.Result, error) {
	var e AnchorRemovedEntry
	if !o.Into(&e) || e.ID <= 0 || !anchorKey.MatchString(e.Key) {
		return o.Malformed("is not a signature.anchor.removed entry"), nil
	}
	qs, err := queries(tx)
	if err != nil {
		return journal.Result{}, err
	}
	n, err := qs.SignatureJournalRemoveAnchor(ctx, q.SignatureJournalRemoveAnchorParams{
		ID: e.ID, Scope: e.Scope, Key: e.Key, ProjectID: e.ProjectID,
	})
	if err != nil {
		return journal.Result{}, err
	}
	subject := anchorSubject(e.Scope, e.ProjectKey, e.Key)
	if n == 0 {
		return o.Result(journal.AlreadyInEffect, subject), nil
	}
	if _, err := replayedFrom(ctx, qs, tx, env, e.Scope); err != nil {
		return journal.Result{}, err
	}
	return o.Result(journal.Applied, subject), nil
}

func replayAnchorUpdated(ctx context.Context, tx meta.Tx, env journal.Env, o journal.Object) (journal.Result, error) {
	var e AnchorUpdatedEntry
	if !o.Into(&e) || e.ID <= 0 || !anchorKey.MatchString(e.Key) || !anchors.KindValid(e.Kind) {
		return o.Malformed("is not a signature.anchor.updated entry"), nil
	}
	if len(e.After.Material) == 0 || !json.Valid(e.After.Material) {
		return o.Malformed("names no material"), nil
	}
	qs, err := queries(tx)
	if err != nil {
		return journal.Result{}, err
	}
	subject := anchorSubject(e.Scope, e.ProjectKey, e.Key)
	if e.Scope == anchors.ScopeShipped {
		return replayShippedSwitch(ctx, qs, tx, env, o.Result(journal.AlreadyInEffect, subject), e)
	}
	rows, err := qs.SignatureAnchorLock(ctx, e.ID)
	if err != nil {
		return journal.Result{}, err
	}
	// The ID alone does not name the entry's anchor: a restored database gives out again the IDs it gave after the backup. Scope, project,
	// key and kind must be the entry's.
	if len(rows) == 0 || rows[0].Scope != e.Scope || rows[0].ProjectID != e.ProjectID || rows[0].Key != e.Key || rows[0].Kind != e.Kind {
		return o.Result(journal.SubjectUnknown, subject), nil
	}
	cur := rows[0]
	d := decideAnchor(e.Kind, AnchorState{Enabled: cur.Enabled, Material: cur.Material}, e.After)
	if d.write != nil {
		if _, err := qs.SignatureAnchorUpdate(ctx, q.SignatureAnchorUpdateParams{
			ID: cur.ID, Title: cur.Title, Kind: cur.Kind, Material: d.write.Material, Enabled: d.write.Enabled, Note: cur.Note,
		}); err != nil {
			return journal.Result{}, err
		}
		epoch, err := replayedFrom(ctx, qs, tx, env, cur.Scope)
		if err != nil {
			return journal.Result{}, err
		}
		if err := qs.SignatureAnchorNarrowed(ctx, q.SignatureAnchorNarrowedParams{ID: cur.ID, Epoch: epoch}); err != nil {
			return journal.Result{}, err
		}
	}
	if d.mark {
		// The mark of its page (R-SIG-041), also for an anchor the backup holds switched off.
		if err := qs.SignatureAnchorSuspended(ctx, cur.ID); err != nil {
			return journal.Result{}, err
		}
	}
	r := o.Result(d.outcome, subject)
	r.Detail, r.Note = d.detail, d.note
	return r, nil
}

// noteShippedStored is the note of a shipped anchor the restored database does not hold yet.
const noteShippedStored = "Quader's release ships this anchor; it is stored switched off."

// replayShippedSwitch keeps a shipped anchor switched off (R-SIG-041, Q-SIG-80750). Everything else of it is the release's: the row is found
// by its key, whatever ID the entry names, and its material is never cut. Where the restored database does not hold the anchor yet, the
// replay stores the anchor this release ships under the key, switched off; the migration keeps that switch ([Store.ApplyShipped]). A key this
// release does not ship gets no row: the migration would store none. Nothing of an entry's material is stored, and no other entry makes the
// replay store an anchor. An entry whose state is on changes nothing. r is the line of an entry that is in effect.
func replayShippedSwitch(ctx context.Context, qs *q.Queries, tx meta.Tx, env journal.Env, r journal.Result, e AnchorUpdatedEntry) (journal.Result, error) {
	if e.After.Enabled {
		return r, nil
	}
	rows, err := qs.SignatureAnchorLockShipped(ctx, e.Key)
	if err != nil || len(rows) > 0 && !rows[0].Enabled {
		return r, err
	}
	if len(rows) == 0 {
		return storeShippedOff(ctx, qs, tx, env, r, e.Key)
	}
	r.Outcome = journal.Applied
	cur := rows[0]
	if _, err := qs.SignatureAnchorUpdate(ctx, q.SignatureAnchorUpdateParams{
		ID: cur.ID, Title: cur.Title, Kind: cur.Kind, Material: cur.Material, Note: cur.Note,
	}); err != nil {
		return r, err
	}
	epoch, err := replayedFrom(ctx, qs, tx, env, anchors.ScopeShipped)
	if err != nil {
		return r, err
	}
	return r, qs.SignatureAnchorNarrowed(ctx, q.SignatureAnchorNarrowedParams{ID: cur.ID, Epoch: epoch})
}

// storeShippedOff stores the anchor this release ships under key, switched off, where the database holds none.
func storeShippedOff(ctx context.Context, qs *q.Queries, tx meta.Tx, env journal.Env, r journal.Result, key string) (journal.Result, error) {
	list := shipped.Anchors()
	i := slices.IndexFunc(list, func(a shipped.Anchor) bool { return a.Key == key })
	if i < 0 {
		return r, nil
	}
	material, err := encodeMaterial(list[i].Material)
	if err != nil {
		return r, fmt.Errorf("shipped anchor %s: %w", key, err)
	}
	ids, err := qs.SignatureAnchorInsert(ctx, q.SignatureAnchorInsertParams{
		Scope: anchors.ScopeShipped, Key: key, Title: list[i].Title, Kind: list[i].Kind, Material: material,
	})
	if err != nil {
		return r, err
	}
	if len(ids) == 0 {
		return r, fmt.Errorf("the shipped anchor %s was stored while its entry was replayed", key)
	}
	r.Outcome, r.Note = journal.Applied, noteShippedStored
	_, err = replayed(ctx, qs, tx, env)
	return r, err
}

func replayBlock(ctx context.Context, tx meta.Tx, env journal.Env, o journal.Object) (journal.Result, error) {
	var e BlockEntry
	if !o.Into(&e) {
		return o.Malformed("is not a signature.signer.blocked entry"), nil
	}
	if checkBlock(blockInput(e)) != nil {
		return o.Malformed("names no valid block"), nil //nolint:nilerr // a broken entry is skipped, not an error of the replay
	}
	qs, err := queries(tx)
	if err != nil {
		return journal.Result{}, err
	}
	ids, err := qs.SignatureJournalBlock(ctx, q.SignatureJournalBlockParams{Kind: e.Kind, Value: e.Value, Issuer: e.Issuer, Reason: e.Reason})
	if err != nil {
		return journal.Result{}, err
	}
	subject := "signature block " + e.Kind + ":" + e.Value
	if len(ids) == 0 {
		return o.Result(journal.AlreadyInEffect, subject), nil
	}
	epoch, err := replayed(ctx, qs, tx, env)
	if err != nil {
		return journal.Result{}, err
	}
	if err := qs.SignatureBlockEpoch(ctx, q.SignatureBlockEpochParams{ID: ids[0], Epoch: epoch}); err != nil {
		return journal.Result{}, err
	}
	return o.Result(journal.Applied, subject), nil
}

func replaySwitchOff(ctx context.Context, tx meta.Tx, env journal.Env, o journal.Object) (journal.Result, error) {
	var e SettingsEntry
	if !o.Into(&e) || e.ProjectAnchors {
		return o.Malformed("is not an entry that turned the switch off"), nil
	}
	qs, err := queries(tx)
	if err != nil {
		return journal.Result{}, err
	}
	n, err := qs.SignatureJournalSwitchOff(ctx)
	if err != nil {
		return journal.Result{}, err
	}
	if n == 0 {
		return o.Result(journal.AlreadyInEffect, "signatures.projectAnchors"), nil
	}
	if err := env.Notify(tx, cluster.AreaSignatureAnchors, 1, map[string]string{"what": "replay"}); err != nil {
		return journal.Result{}, err
	}
	return o.Result(journal.Applied, "signatures.projectAnchors"), nil
}

// replayReleaseWithdrawn withdraws a release again (R-SIG-076). The gate reads the releases with its own statement at every download, so no
// change area is announced.
func replayReleaseWithdrawn(ctx context.Context, tx meta.Tx, _ journal.Env, o journal.Object) (journal.Result, error) {
	var e ReleaseWithdrawnEntry
	if !o.Into(&e) || e.RepoID <= 0 {
		return o.Malformed("is not a signature.release.withdrawn entry"), nil
	}
	d, err := hex.DecodeString(e.SHA256)
	if err != nil || len(d) != 32 || hex.EncodeToString(d) != e.SHA256 {
		return o.Malformed("names no SHA-256"), nil //nolint:nilerr // a broken entry is skipped, not an error of the replay
	}
	qs, err := queries(tx)
	if err != nil {
		return journal.Result{}, err
	}
	gone, err := qs.SignatureReleaseDelete(ctx, q.SignatureReleaseDeleteParams{RepoID: e.RepoID, Subject: d})
	if err != nil {
		return journal.Result{}, err
	}
	subject := "signature release " + e.Repository + "@sha256:" + e.SHA256
	if len(gone) == 0 {
		return o.Result(journal.AlreadyInEffect, subject), nil
	}
	return o.Result(journal.Applied, subject), nil
}

// The subjects of a replayed change of the two documents, one line each (Q-SIG-8430).
const (
	subjectPublicRoot = "public Sigstore root"
	subjectNPMKeys    = "npm registry signing keys"
)

// noteRootsHeld says what ends a hold.
const noteRootsHeld = "It is out of use until a refresh reaches this state, which is queued, or a release of Quader that ships it is installed."

// The notes of an entry that narrowed neither document: of a refresh, and of an upgrade.
const (
	noteRootsLetGo   = "The refresh let a kept version go and took nothing from the root or the keys."
	noteReleaseLetGo = "The upgrade let a kept version go and took nothing from the root or the keys."
)

// replayTrustRoot holds the documents a refresh or an upgrade narrowed where the restored ones are older ([decideRoots]), and queues the refresh that
// ends the hold in the same transaction.
func replayTrustRoot(ctx context.Context, tx meta.Tx, env journal.Env, o journal.Object) (journal.Result, error) {
	var e TrustRootEntry
	if !o.Into(&e) || e.TUFVersion <= 0 {
		return o.Malformed("is not a signature.trust_root.updated entry"), nil
	}
	qs, err := queries(tx)
	if err != nil {
		return journal.Result{}, err
	}
	held, err := lockHold(ctx, qs)
	if err != nil {
		return journal.Result{}, err
	}
	have, err := trustRoots(ctx, qs)
	if err != nil {
		return journal.Result{}, err
	}
	d := decideRoots(e, o.At, usedRoots(have, shipped.Release()), held)
	if d.changed {
		if err := storeHold(ctx, qs, d.hold); err != nil {
			return journal.Result{}, err
		}
	}
	root, npm := d.root == journal.Suspended, d.npm == journal.Suspended
	if root || npm {
		if err := holdRoots(ctx, qs, tx, env, root, npm); err != nil {
			return journal.Result{}, err
		}
	}
	return rootsResult(o, e, d), nil
}

// holdRoots makes a new hold count: the epoch rises, the anchors that read a held document are narrowed at it (R-SIG-066), and the refresh
// is queued.
func holdRoots(ctx context.Context, qs *q.Queries, tx meta.Tx, env journal.Env, root, npm bool) error {
	epoch, err := replayed(ctx, qs, tx, env)
	if err != nil {
		return err
	}
	if err := markRootNarrowed(ctx, qs, epoch, root, npm); err != nil {
		return err
	}
	_, err = jobs.EnqueueTx(ctx, tx, TrustRootKind, jobs.EnqueueSpec{DedupKey: KindTrustRoot})
	return err
}

// rootsResult is the line of each document the entry concerns. An entry that concerns none is journaled for the version it let go: it is in
// effect.
func rootsResult(o journal.Object, e TrustRootEntry, d rootsReplay) journal.Result {
	var out []journal.Result
	for _, l := range []struct {
		subject string
		outcome journal.Outcome
	}{{subjectPublicRoot, d.root}, {subjectNPMKeys, d.npm}} {
		if l.outcome == "" {
			continue
		}
		r := o.Result(l.outcome, l.subject)
		if l.outcome == journal.Suspended {
			r.Detail, r.Note = details(map[string]int64{"tufVersion": e.TUFVersion}), noteRootsHeld
		}
		out = append(out, r)
	}
	if len(out) == 0 {
		r := o.Result(journal.AlreadyInEffect, subjectPublicRoot)
		r.Note = noteRootsLetGo
		if !e.BuiltAt.IsZero() {
			r.Note = noteReleaseLetGo
		}
		return r
	}
	out[0].Also = out[1:]
	return out[0]
}

// blockInput is a journaled block as the checks of a new one read it.
func blockInput(e BlockEntry) signatures.BlockInput {
	return signatures.BlockInput{Kind: e.Kind, Value: e.Value, Issuer: e.Issuer, Reason: e.Reason}
}
