package store

import (
	"context"
	"encoding/json"

	"github.com/guided-traffic/quader/internal/audit"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
	"github.com/guided-traffic/quader/internal/signatures/anchors"
	"github.com/guided-traffic/quader/internal/signatures/shipped"
)

// The writes of the task signature-trust-root (R-SIG-017, R-SIG-039).

// TrustRoots answers the TUF targets the task stored, by name (shipped.TargetTrustedRoot, shipped.TargetNPMKeys).
func (s *Store) TrustRoots(ctx context.Context) (map[string]StoredRoot, error) {
	var out map[string]StoredRoot
	err := s.in(ctx, func(qs *q.Queries, _ meta.Tx) (err error) {
		out, err = trustRoots(ctx, qs)
		return err
	})
	return out, err
}

// StoreTrustRoot stores the two targets of a refresh when its TUF version is newer than the stored one and the release's (R-SIG-017),
// in one transaction: the documents, the last failure cleared, the anchor epoch raised, the change area announced, the trust job woken,
// signature.trust_root.updated recorded, the anchors marked narrowed whose material the refresh took something from (R-SIG-066,
// Q-SIG-431), and the invalid verdicts made due again that the material of the shipped anchors sigstore-public and npmjs may have decided
// (a log entry or a timestamp the previous root refuted, an npm key it replaced; R-SIG-016, Q-SIG-430). A refresh that is not newer
// clears the last failure only. It reports whether it stored.
func (s *Store) StoreTrustRoot(ctx context.Context, r shipped.Refreshed) (bool, error) {
	stored := false
	err := s.in(ctx, func(qs *q.Queries, tx meta.Tx) error {
		if err := qs.SignatureTrustRootSucceeded(ctx); err != nil {
			return err
		}
		have, err := trustRoots(ctx, qs)
		if err != nil {
			return err
		}
		newest := shipped.Release().TUFVersion
		for _, name := range []string{shipped.TargetTrustedRoot, shipped.TargetNPMKeys} {
			newest = max(newest, have[name].TUFVersion)
		}
		if r.TUFVersion <= newest {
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
		if err := markRefreshNarrowed(ctx, qs, epoch, inUse, r); err != nil {
			return err
		}
		return s.recheckInvalid(ctx, qs, tx)
	})
	return stored && err == nil, err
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

// markRefreshNarrowed records the refresh's epoch on the anchors whose material it narrowed for the gate (R-SIG-066, Q-SIG-431): when the
// trusted root lost or changed an entry, every Sigstore anchor that reads the public root (sigstore-public and an identity of any scope
// with the trust root public); when npm's keys lost or changed one, npmjs. A refresh that only adds narrows nothing: the trust job's new
// rows bring what it adds.
func markRefreshNarrowed(ctx context.Context, qs *q.Queries, epoch int64, before shipped.Snapshot, after shipped.Refreshed) error {
	root := shipped.TrustedRootNarrows(before.TrustedRoot, after.TrustedRoot)
	npm := shipped.NPMKeysNarrow(before.NPMKeys, after.NPMKeys)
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
