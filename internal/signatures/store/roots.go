package store

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"

	"github.com/guided-traffic/quader/internal/audit"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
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

// StoreTrustRoot stores the two targets of a refresh when its TUF version is newer than the stored one and the release's (R-SIG-017),
// in one transaction: the documents, the last failure cleared, the anchor epoch raised, the change area announced, the trust job woken,
// signature.trust_root.updated recorded, the anchors marked narrowed whose material the refresh took something from (R-SIG-066,
// Q-SIG-431), and the invalid verdicts made due again that the material of the shipped anchors sigstore-public and npmjs may have decided
// (a log entry or a timestamp the previous root refuted, an npm key it replaced; R-SIG-016, Q-SIG-430). Every refresh, newer or not,
// clears the last failure and records that the root in use was confirmed current (Q-SIG-536), and keeps the TUF root, the targets
// metadata and npm's role it verified where their version rose. A refresh that verified an older version of a role than an earlier one or
// than the release ships is a *shipped.RollbackError and changes nothing, the last failure included. It reports whether it stored.
func (s *Store) StoreTrustRoot(ctx context.Context, r shipped.Refreshed) (bool, error) {
	stored := false
	err := s.in(ctx, func(qs *q.Queries, tx meta.Tx) error {
		// The settings row is the lock of two refreshes (R-SIG-012), so it is taken before the comparison; a refusal rolls it back.
		if err := qs.SignatureTrustRootSucceeded(ctx); err != nil {
			return err
		}
		have, err := trustRoots(ctx, qs)
		if err != nil {
			return err
		}
		kept := versionsKept(have)
		if err := shipped.CheckRollback(kept, shipped.ReleaseVersions(), r.Versions()); err != nil {
			return err
		}
		if err := keepMetadata(ctx, qs, have, r); err != nil {
			return err
		}
		if r.TUFVersion <= max(kept.Snapshot, shipped.Release().TUFVersion) {
			return nil
		}
		inUse := documentsInUse(have)
		for name, doc := range map[string][]byte{shipped.TargetTrustedRoot: r.TrustedRoot, shipped.TargetNPMKeys: r.NPMKeys} {
			if err := qs.SignatureStoreTrustRoot(ctx, q.SignatureStoreTrustRootParams{Name: name, Document: doc, TufVersionNumber: r.TUFVersion}); err != nil {
				return err
			}
		}
		if err := s.o.Audit.RecordTx(ctx, tx, audit.Event{
			Type: audit.EventSignatureTrustRootUpdated, Actor: SystemActor(), Outcome: audit.Success,
			Details: details(map[string]any{
				"tufVersion": r.TUFVersion, "targets": []string{shipped.TargetTrustedRoot, shipped.TargetNPMKeys},
			}),
		}); err != nil {
			return err
		}
		stored = true
		epoch, err := s.changed(ctx, qs, tx)
		if err != nil {
			return err
		}
		root := shipped.TrustedRootNarrows(inUse.TrustedRoot, r.TrustedRoot)
		npm := shipped.NPMKeysNarrow(inUse.NPMKeys, r.NPMKeys)
		if err := markRootNarrowed(ctx, qs, epoch, root, npm); err != nil {
			return err
		}
		return s.recheckInvalid(ctx, qs, tx)
	})
	return stored && err == nil, err
}

// versionsKept are the versions of the TUF roles earlier refreshes verified, 0 for one not kept yet; the snapshot's is the version the stored
// targets were read at.
func versionsKept(have map[string]StoredRoot) shipped.Versions {
	return shipped.Versions{
		Snapshot: max(have[shipped.TargetTrustedRoot].TUFVersion, have[shipped.TargetNPMKeys].TUFVersion),
		Targets:  have[shipped.MetadataTargets].TUFVersion,
		NPMRole:  have[shipped.MetadataNPMRole].TUFVersion,
	}
}

// keepMetadata stores the TUF metadata of a refresh whose version is above the kept one.
func keepMetadata(ctx context.Context, qs *q.Queries, have map[string]StoredRoot, r shipped.Refreshed) error {
	for name, m := range map[string]shipped.Metadata{
		shipped.MetadataRoot: r.Root, shipped.MetadataTargets: r.Targets, shipped.MetadataNPMRole: r.NPMRole,
	} {
		if m.Version <= have[name].TUFVersion {
			continue
		}
		if err := qs.SignatureStoreTrustRoot(ctx, q.SignatureStoreTrustRootParams{Name: name, Document: m.Document, TufVersionNumber: m.Version}); err != nil {
			return fmt.Errorf("keep %s: %w", name, err)
		}
	}
	return nil
}

// documentsInUse is the trusted root and npm's keys the scopes read before a refresh: a stored target newer than the release's, else the
// release's (TrustMaterial).
func documentsInUse(have map[string]StoredRoot) shipped.Snapshot {
	rel := shipped.Release()
	if r, ok := have[shipped.TargetTrustedRoot]; ok && r.TUFVersion > rel.TUFVersion {
		rel.TrustedRoot = r.Document
	}
	if r, ok := have[shipped.TargetNPMKeys]; ok && r.TUFVersion > rel.TUFVersion {
		rel.NPMKeys = r.Document
	}
	return rel
}

// ApplyRelease records the release's two TUF targets in quader migrate's transaction when its TUF version is newer than every stored
// one, and narrows as a refresh does what the documents in use before lose by it (R-SIG-017, R-SIG-066, Q-SIG-433): an upgrade whose
// snapshot dropped a log or an npm key holds back the rows of the previous documents until the trust job computed them again. Replicas
// of the previous release read the recorded documents from the commit on, since they are newer than their own snapshot, so during a
// rollout every trust job computes with the same root. A release older than what is stored changes nothing.
func (s *Store) ApplyRelease(ctx context.Context, tx meta.Tx, rel shipped.Snapshot) error {
	qs, err := queries(tx)
	if err != nil {
		return err
	}
	have, err := trustRoots(ctx, qs)
	if err != nil {
		return err
	}
	step := releaseStepOf(have, rel)
	if !step.record {
		return nil
	}
	for name, doc := range map[string][]byte{shipped.TargetTrustedRoot: rel.TrustedRoot, shipped.TargetNPMKeys: rel.NPMKeys} {
		if err := qs.SignatureStoreReleaseRoot(ctx, q.SignatureStoreReleaseRootParams{
			Name: name, Document: doc, TufVersionNumber: rel.TUFVersion, BuiltAt: rfc3339(rel.BuiltAt),
		}); err != nil {
			return fmt.Errorf("record the release's %s: %w", name, err)
		}
	}
	if !step.changed {
		return nil
	}
	epoch, err := s.changed(ctx, qs, tx)
	if err != nil {
		return err
	}
	if err := markRootNarrowed(ctx, qs, epoch, step.root, step.npm); err != nil {
		return err
	}
	return s.recheckInvalid(ctx, qs, tx)
}

// releaseStep is what quader migrate does with the release's snapshot: record it, raise the anchor epoch because a document in use
// changed, and which of the two documents it narrowed.
type releaseStep struct {
	record, changed, root, npm bool
}

// releaseStepOf compares the release's snapshot with the stored documents. A snapshot no newer than a stored one is not recorded: a
// refresh or a newer release is in use. A target stored nowhere is recorded without a comparison: there is nothing in use to narrow
// against but the release's own snapshot.
func releaseStepOf(have map[string]StoredRoot, rel shipped.Snapshot) releaseStep {
	newest := int64(0)
	for _, name := range []string{shipped.TargetTrustedRoot, shipped.TargetNPMKeys} {
		newest = max(newest, have[name].TUFVersion)
	}
	if rel.TUFVersion <= newest {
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
