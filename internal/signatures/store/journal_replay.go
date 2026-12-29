package store

import (
	"context"
	"encoding/hex"
	"encoding/json"

	"github.com/guided-traffic/quader/internal/audit"
	"github.com/guided-traffic/quader/internal/cluster"
	"github.com/guided-traffic/quader/internal/journal"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
	"github.com/guided-traffic/quader/internal/signatures"
	"github.com/guided-traffic/quader/internal/signatures/anchors"
)

// The replay of what narrowed trust (R-SIG-041, Q-SIG-42). A restore to t brings the anchors, the blocks and the switch back as they
// were at t; the replay re-applies what narrowed after t:
//
//   - signature.anchor.removed removes the anchor of the id, scope and key again;
//   - signature.anchor.updated cuts the anchor to what it and the journaled state both hold, or switches it off where the two cannot be
//     compared ([decideAnchor]); it adds no certificate, no key and no looser restriction;
//   - signature.signer.blocked blocks the signer again;
//   - signature.settings.changed that turned the switch off turns it off again;
//   - signature.release.withdrawn withdraws the release of the repository's gate again (stage 3, R-SIG-076).
//
// An anchor added after t is lost, which narrows, and so is a release granted after t. The trust rows are transient: the trust job recomputes every one after the restore
// (R-SIG-041). A platform restore keeps them, so an anchor the replay wrote and a block it added carry the epoch of that write, by which
// the gate leaves older rows out (R-SIG-066). The replay writes no audit event (Q-AUTHZ-232).

func init() {
	journal.Register(journal.Handler{Domain: "signatures", Events: []string{audit.EventSignatureAnchorRemoved}, Apply: replayAnchorRemoved})
	journal.Register(journal.Handler{Domain: "signatures", Events: []string{audit.EventSignatureAnchorUpdated}, Apply: replayAnchorUpdated})
	journal.Register(journal.Handler{Domain: "signatures", Events: []string{audit.EventSignatureSignerBlocked}, Apply: replayBlock})
	journal.Register(journal.Handler{Domain: "signatures", Events: []string{audit.EventSignatureSettingsChanged}, Apply: replaySwitchOff})
	journal.Register(journal.Handler{Domain: "signatures", Events: []string{audit.EventSignatureReleaseWithdrawn}, Apply: replayReleaseWithdrawn})
}

// replayed raises the anchor epoch and announces the change area after a replay changed something; it answers the epoch.
func replayed(ctx context.Context, qs *q.Queries, tx meta.Tx, env journal.Env) (int64, error) {
	epoch, err := qs.SignatureRaiseEpoch(ctx)
	if err != nil {
		return 0, err
	}
	return epoch, env.Notify(tx, cluster.AreaSignatureAnchors, 1, map[string]int64{"epoch": epoch})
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
	n, err := qs.SignatureJournalRemoveAnchor(ctx, q.SignatureJournalRemoveAnchorParams{ID: e.ID, Scope: e.Scope, Key: e.Key})
	if err != nil {
		return journal.Result{}, err
	}
	subject := "signature anchor " + e.Key
	if n == 0 {
		return o.Result(journal.AlreadyInEffect, subject), nil
	}
	if _, err := replayed(ctx, qs, tx, env); err != nil {
		return journal.Result{}, err
	}
	return o.Result(journal.Applied, subject), nil
}

func replayAnchorUpdated(ctx context.Context, tx meta.Tx, env journal.Env, o journal.Object) (journal.Result, error) {
	var e AnchorUpdatedEntry
	if !o.Into(&e) || e.ID <= 0 || !anchors.KindValid(e.Kind) {
		return o.Malformed("is not a signature.anchor.updated entry"), nil
	}
	qs, err := queries(tx)
	if err != nil {
		return journal.Result{}, err
	}
	subject := "signature anchor " + e.Key
	rows, err := qs.SignatureAnchorLock(ctx, e.ID)
	if err != nil {
		return journal.Result{}, err
	}
	if len(rows) == 0 || rows[0].Key != e.Key || rows[0].Kind != e.Kind {
		return o.Result(journal.SubjectUnknown, subject), nil
	}
	cur := rows[0]
	if len(e.After.Material) == 0 || !json.Valid(e.After.Material) {
		return o.Malformed("names no material"), nil
	}
	d := decideAnchor(e.Kind, AnchorState{Enabled: cur.Enabled, Material: cur.Material}, e.After)
	if d.write != nil {
		if _, err := qs.SignatureAnchorUpdate(ctx, q.SignatureAnchorUpdateParams{
			ID: cur.ID, Title: cur.Title, Kind: cur.Kind, Material: d.write.Material, Enabled: d.write.Enabled, Note: cur.Note,
		}); err != nil {
			return journal.Result{}, err
		}
		epoch, err := replayed(ctx, qs, tx, env)
		if err != nil {
			return journal.Result{}, err
		}
		if err := qs.SignatureAnchorNarrowed(ctx, q.SignatureAnchorNarrowedParams{ID: cur.ID, Epoch: epoch}); err != nil {
			return journal.Result{}, err
		}
	}
	r := o.Result(d.outcome, subject)
	r.Detail, r.Note = d.detail, d.note
	return r, nil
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

// blockInput is a journaled block as the checks of a new one read it.
func blockInput(e BlockEntry) signatures.BlockInput {
	return signatures.BlockInput{Kind: e.Kind, Value: e.Value, Issuer: e.Issuer, Reason: e.Reason}
}
