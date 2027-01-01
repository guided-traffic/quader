package store

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"time"

	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
	"github.com/guided-traffic/quader/internal/signatures"
	"github.com/guided-traffic/quader/internal/signatures/anchors"
	"github.com/guided-traffic/quader/internal/signatures/scheme"
	"github.com/guided-traffic/quader/internal/signatures/shipped"
	"github.com/guided-traffic/quader/internal/signatures/trust"
	"github.com/guided-traffic/quader/internal/wellknown"
)

// The reads and writes of the trust step (R-SIG-008, R-SIG-012).

// ScopedAnchor is an enabled anchor parsed, with the project it belongs to ("" for the installation's scopes). Anchor.Parsed is nil
// when the stored material does not parse any more: the trust step skips the anchor (and the job logs it).
type ScopedAnchor struct {
	Anchor  anchors.Anchor
	Project string
	// Err is why the material did not parse.
	Err error
}

// TrustMaterial is what the job builds its scopes from once per run (R-SIG-008, R-SIG-016, R-SIG-017): the anchor epoch and the switch
// it read them under, every enabled anchor (the project anchors only while the switch is on), the blocks, and the public Sigstore root in
// use (the stored trusted_root.json when the task stored one newer than the release's snapshot, else the snapshot's). While a restore holds
// the public root (PublicRootHeld), PublicRoot is empty; while it holds npm's keys, the anchor npmjs is left out (Q-SIG-8430).
type TrustMaterial struct {
	Epoch          int64
	ProjectAnchors bool
	Anchors        []ScopedAnchor
	Blocks         []trust.Block
	PublicRoot     []byte
	PublicRootHeld bool
}

// HoldEpoch answers the anchor epoch in tx and holds it until tx ends (R-SIG-012): a write of anchors, blocks or the switch waits for tx,
// and tx reads the epoch a write committed before it. The job keeps a transaction's verdicts only when the epoch is still the one it built
// its scopes under, so that no verdict decided under removed material outlives the write that made such verdicts due again.
func (s *Store) HoldEpoch(ctx context.Context, tx meta.Tx) (int64, error) {
	qs, err := queries(tx)
	if err != nil {
		return 0, err
	}
	return qs.SignatureHoldEpoch(ctx)
}

// HeldEpoch answers the anchor epoch under which the trust step last followed the held provenances (R-SIG-028, R-SIG-084).
func (s *Store) HeldEpoch(ctx context.Context) (int64, error) {
	var epoch int64
	err := s.in(ctx, func(qs *q.Queries, _ meta.Tx) (err error) {
		epoch, err = qs.SignatureHeldEpoch(ctx)
		return err
	})
	return epoch, err
}

// Held answers, in tx, the held provenances in id order: invalid by publisher_mismatch alone after the public root verified the bundle,
// which npm's attestations endpoint serves while no block matches the signer and sigstore-public is on (R-SIG-084).
func (s *Store) Held(ctx context.Context, tx meta.Tx) ([]int64, error) {
	qs, err := queries(tx)
	if err != nil {
		return nil, err
	}
	return qs.SignatureHeld(ctx)
}

// SetHeldEpoch records in tx that the trust step followed the held provenances under epoch; false when the anchor epoch moved since.
func (s *Store) SetHeldEpoch(ctx context.Context, tx meta.Tx, epoch int64) (bool, error) {
	qs, err := queries(tx)
	if err != nil {
		return false, err
	}
	n, err := qs.SignatureSetHeldEpoch(ctx, epoch)
	return n == 1, err
}

// TrustMaterial reads the material of the scopes in one transaction. The shipped anchor npmjs takes its keys from the stored
// registry.npmjs.org/keys.json while the stored targets are in use rather than the release's (documentsInUse, R-SIG-017). A document a
// restore holds out of use is left out, the release's own too (Q-SIG-8430).
func (s *Store) TrustMaterial(ctx context.Context) (TrustMaterial, error) {
	var out TrustMaterial
	err := s.in(ctx, func(qs *q.Queries, _ meta.Tx) (err error) {
		out, err = trustMaterial(ctx, qs)
		return err
	})
	return out, err
}

// HoldTrustMaterial is TrustMaterial in tx, which first holds the blocks and then the anchor epoch until it ends (R-SIG-012): a write of
// anchors, blocks or the switch waits for tx, and tx reads what one committed before it. fits is false when a block came between the two
// holds, which tx does not hold: tx then ends without a write.
func (s *Store) HoldTrustMaterial(ctx context.Context, tx meta.Tx) (m TrustMaterial, fits bool, err error) {
	qs, err := queries(tx)
	if err != nil {
		return TrustMaterial{}, false, err
	}
	held, err := qs.SignatureBlocksHold(ctx)
	if err != nil {
		return TrustMaterial{}, false, fmt.Errorf("hold the blocks: %w", err)
	}
	if _, err := qs.SignatureHoldEpoch(ctx); err != nil {
		return TrustMaterial{}, false, fmt.Errorf("hold the anchor epoch: %w", err)
	}
	if m, err = trustMaterial(ctx, qs); err != nil {
		return TrustMaterial{}, false, err
	}
	return m, !slices.ContainsFunc(m.Blocks, func(b trust.Block) bool { return !slices.Contains(held, b.ID) }), nil
}

func trustMaterial(ctx context.Context, qs *q.Queries) (TrustMaterial, error) {
	var out TrustMaterial
	st, err := qs.SignatureEpoch(ctx)
	if err != nil {
		return TrustMaterial{}, err
	}
	out.Epoch, out.ProjectAnchors = st.AnchorEpoch, st.ProjectAnchors
	roots, err := trustRoots(ctx, qs)
	if err != nil {
		return TrustMaterial{}, err
	}
	inUse, stored := documentsInUse(roots)
	if out.PublicRootHeld = st.TrustedRootHeldFor > 0; !out.PublicRootHeld {
		out.PublicRoot = inUse.TrustedRoot
	}
	var npm *anchors.PublicKeyMaterial
	if stored {
		if m, err := shipped.NPMKeys(inUse.NPMKeys); err == nil {
			npm = m
		}
	}
	rows, err := qs.SignatureAnchorsEnabled(ctx)
	if err != nil {
		return TrustMaterial{}, err
	}
	for _, r := range rows {
		if r.Scope == anchors.ScopeProject && !st.ProjectAnchors {
			continue
		}
		npmjs := r.Scope == anchors.ScopeShipped && r.Key == shipped.KeyNPMJS
		if npmjs && st.NpmKeysHeldFor > 0 {
			continue
		}
		m := storedMaterial(r.Material)
		if npmjs && npm != nil {
			m = anchors.Material{PublicKey: npm}
		}
		a := ScopedAnchor{
			Anchor:  anchors.Anchor{ID: r.ID, Scope: r.Scope, ProjectID: r.ProjectID, Key: r.Key, Title: r.Title, Kind: r.Kind, Enabled: true, Material: m},
			Project: r.ProjectID,
		}
		a.Anchor.Parsed, a.Err = anchors.Parse(r.Kind, m)
		if a.Err != nil {
			a.Anchor.Parsed = nil
		}
		out.Anchors = append(out.Anchors, a)
	}
	blocks, err := qs.SignatureBlocks(ctx, []int64{})
	if err != nil {
		return TrustMaterial{}, err
	}
	for _, b := range blocks {
		out.Blocks = append(out.Blocks, trust.Block{ID: b.ID, Kind: b.Kind, Value: b.Value, Issuer: b.Issuer})
	}
	return out, nil
}

// TrustMissing reads, in tx, the next signatures in id order after afterID whose state the trust step judges (valid, no_key) and that
// have no row of the installation, at most limit (R-SIG-012).
func (s *Store) TrustMissing(ctx context.Context, tx meta.Tx, afterID int64, limit int) ([]trust.Signature, error) {
	qs, err := queries(tx)
	if err != nil {
		return nil, err
	}
	rows, err := qs.SignatureTrustMissing(ctx, q.SignatureTrustMissingParams{AfterID: afterID, RowLimit: int32(min(max(limit, 1), 10000))}) //nolint:gosec // bounded
	if err != nil {
		return nil, err
	}
	out := make([]trust.Signature, 0, len(rows))
	for _, r := range rows {
		out = append(out, trustSignature(q.SignatureTrustOfRow(r)))
	}
	return out, nil
}

// StaleRow is a place in the order of the installation's trust rows by the epoch each was computed under, then by signature (R-SIG-012).
type StaleRow struct {
	Epoch       int64
	SignatureID int64
}

// TrustStale reads, in tx, the next signatures after a place whose row of the installation was computed under an older epoch than epoch,
// the oldest first, at most limit; with the place of each (R-SIG-012).
func (s *Store) TrustStale(ctx context.Context, tx meta.Tx, after StaleRow, epoch int64, limit int) ([]trust.Signature, []StaleRow, error) {
	qs, err := queries(tx)
	if err != nil {
		return nil, nil, err
	}
	rows, err := qs.SignatureTrustStale(ctx, q.SignatureTrustStaleParams{
		Epoch: epoch, AfterEpoch: after.Epoch, AfterID: after.SignatureID, RowLimit: int32(min(max(limit, 1), 10000)), //nolint:gosec // bounded
	})
	if err != nil {
		return nil, nil, err
	}
	out, places := make([]trust.Signature, 0, len(rows)), make([]StaleRow, 0, len(rows))
	for _, r := range rows {
		out = append(out, trustSignature(q.SignatureTrustOfRow{
			ID: r.ID, Scheme: r.Scheme, State: r.State, KeyIds: r.KeyIds, SignedDigest: r.SignedDigest, DigestAlg: r.DigestAlg,
			Evidence: r.Evidence, Signer: r.Signer, ReceivedAt: r.ReceivedAt, ProvenAt: r.ProvenAt, TimeProof: r.TimeProof, CheckedAt: r.CheckedAt,
		}))
		places = append(places, StaleRow{Epoch: r.AnchorEpoch, SignatureID: r.ID})
	}
	return out, places, nil
}

// ReachedRepositories answers, in id order, the repositories whose signatures a project reaches (R-SIG-008): [Store.ReachingProjects] the
// other way.
func (s *Store) ReachedRepositories(ctx context.Context, project string) ([]int64, error) {
	var out []int64
	err := s.in(ctx, func(qs *q.Queries, _ meta.Tx) (err error) {
		out, err = qs.SignatureReachedRepositories(ctx, q.SignatureReachedRepositoriesParams{ProjectID: project, UpstreamKey: wellknown.ProjectKey})
		return err
	})
	return out, err
}

// AwaitChecks waits for the checks that write a verdict of a repository's signatures now, limit signatures a transaction (R-SIG-012): a
// check that read which projects reach its signature before a change of that reach committed has written its verdict when this returns.
func (s *Store) AwaitChecks(ctx context.Context, repoID int64, limit int) error {
	for after := int64(0); ; {
		var row q.SignatureAwaitChecksRow
		if err := s.in(ctx, func(qs *q.Queries, _ meta.Tx) (err error) {
			row, err = qs.SignatureAwaitChecks(ctx, q.SignatureAwaitChecksParams{RepoID: repoID, AfterID: after, RowLimit: int32(min(max(limit, 1), 10000))}) //nolint:gosec // bounded
			return err
		}); err != nil {
			return fmt.Errorf("wait for the checks of a repository's signatures: %w", err)
		}
		if int(row.LookedAt) < limit {
			return nil
		}
		after = row.LastID
	}
}

// TrustReachBatch reads, in tx, the next signatures in id order after afterID that are attached in a repository the project reaches, whose
// state the trust step judges and whose row of the project is missing or computed under an older epoch than epoch, at most limit (R-SIG-012).
func (s *Store) TrustReachBatch(ctx context.Context, tx meta.Tx, project string, repoID, afterID, epoch int64, limit int) ([]trust.Signature, error) {
	qs, err := queries(tx)
	if err != nil {
		return nil, err
	}
	rows, err := qs.SignatureTrustReachBatch(ctx, q.SignatureTrustReachBatchParams{
		RepoID: repoID, AfterID: afterID, ProjectID: project, Epoch: epoch, RowLimit: int32(min(max(limit, 1), 10000)), //nolint:gosec // bounded
	})
	if err != nil {
		return nil, err
	}
	out := make([]trust.Signature, 0, len(rows))
	for _, r := range rows {
		out = append(out, trustSignature(q.SignatureTrustOfRow(r)))
	}
	return out, nil
}

// TrustOf reads, in tx, the stored fields the judgement reads of the signatures named, in id order.
func (s *Store) TrustOf(ctx context.Context, tx meta.Tx, ids []int64) ([]trust.Signature, error) {
	qs, err := queries(tx)
	if err != nil {
		return nil, err
	}
	rows, err := qs.SignatureTrustOf(ctx, ids)
	if err != nil {
		return nil, err
	}
	out := make([]trust.Signature, 0, len(rows))
	for _, r := range rows {
		out = append(out, trustSignature(r))
	}
	return out, nil
}

// trustSignature is a row as the judgement reads it; evidence or a signer that does not read is none.
func trustSignature(r q.SignatureTrustOfRow) trust.Signature {
	sig := trust.Signature{
		ID: r.ID, Scheme: r.Scheme, State: signatures.State(r.State), KeyIDs: r.KeyIds, SignedDigest: r.SignedDigest, DigestAlg: r.DigestAlg,
		ReceivedAt: timeOf(r.ReceivedAt.Valid, r.ReceivedAt.Time), ProvenAt: timeOf(r.ProvenAt.Valid, r.ProvenAt.Time), TimeProof: r.TimeProof,
		CheckedAt: timeOf(r.CheckedAt.Valid, r.CheckedAt.Time),
	}
	if len(r.Evidence) > 0 {
		var ev scheme.Evidence
		if json.Unmarshal(r.Evidence, &ev) == nil {
			sig.Evidence = &ev
		}
	}
	if len(r.Signer) > 0 && string(r.Signer) != "null" {
		var sg signatures.Signer
		if json.Unmarshal(r.Signer, &sg) == nil {
			sig.Signer = &sg
		}
	}
	return sig
}

// HoldTrust holds, in tx, the signatures named that the trust step still judges (valid, no_key), and answers when each was checked last
// (R-SIG-012): what attaches one of them, or checks it, committed before and is read by tx from here on, or waits for tx. One that is not
// answered went, or has a state without a trust step by now.
func (s *Store) HoldTrust(ctx context.Context, tx meta.Tx, ids []int64) (map[int64]time.Time, error) {
	qs, err := queries(tx)
	if err != nil {
		return nil, err
	}
	rows, err := qs.SignatureTrustHold(ctx, ids)
	if err != nil {
		return nil, fmt.Errorf("hold the signatures of a batch: %w", err)
	}
	out := make(map[int64]time.Time, len(rows))
	for _, r := range rows {
		out[r.ID] = timeOf(r.CheckedAt.Valid, r.CheckedAt.Time)
	}
	return out, nil
}

// ReachingProjects answers, in tx, which of the projects reach each signature (R-SIG-008, Q-SIG-26): an attachment in one of their
// repositories, or in a repository of the project upstream that one of their virtual repositories lists.
func (s *Store) ReachingProjects(ctx context.Context, tx meta.Tx, signatureIDs []int64, projects []string) (map[int64][]string, error) {
	out := map[int64][]string{}
	if len(signatureIDs) == 0 || len(projects) == 0 {
		return out, nil
	}
	qs, err := queries(tx)
	if err != nil {
		return nil, err
	}
	rows, err := qs.SignatureReachingProjects(ctx, q.SignatureReachingProjectsParams{
		SignatureIds: signatureIDs, ProjectIds: projects, UpstreamKey: wellknown.ProjectKey,
	})
	if err != nil {
		return nil, err
	}
	for _, r := range rows {
		out[r.SignatureID] = append(out[r.SignatureID], r.ProjectID)
	}
	return out, nil
}

// TrustRow is the verdict of one signature in one scope (R-SIG-008): Project "" for the installation's. TimeAnchorIDs are the timestamping
// anchors that proved the time it was judged at (R-SIG-066).
type TrustRow struct {
	SignatureID   int64
	Project       string
	State         string
	AnchorIDs     []int64
	TimeAnchorIDs []int64
	BlockID       int64
}

// WriteTrust writes, in tx, the trust rows of the signatures named under epoch and removes their project rows the batch does not write
// again (a project that no longer reaches a signature, or whose anchors no longer apply).
func (s *Store) WriteTrust(ctx context.Context, tx meta.Tx, epoch int64, signatureIDs []int64, rows []TrustRow) error {
	if len(signatureIDs) == 0 {
		return nil
	}
	qs, err := queries(tx)
	if err != nil {
		return err
	}
	up := q.SignatureTrustUpsertParams{Epoch: epoch}
	keep := q.SignatureTrustPruneParams{SignatureIds: signatureIDs, KeepSignatureIds: []int64{}, KeepProjectIds: []string{}}
	for _, r := range rows {
		up.SignatureIds, up.ProjectIds = append(up.SignatureIds, r.SignatureID), append(up.ProjectIds, r.Project)
		up.States, up.AnchorIds = append(up.States, r.State), append(up.AnchorIds, int64Array(r.AnchorIDs))
		up.TimeAnchorIds, up.BlockIds = append(up.TimeAnchorIds, int64Array(r.TimeAnchorIDs)), append(up.BlockIds, r.BlockID)
		if r.Project != "" {
			keep.KeepSignatureIds, keep.KeepProjectIds = append(keep.KeepSignatureIds, r.SignatureID), append(keep.KeepProjectIds, r.Project)
		}
	}
	if len(rows) > 0 {
		if err := qs.SignatureTrustUpsert(ctx, up); err != nil {
			return fmt.Errorf("write the trust rows: %w", err)
		}
	}
	if _, err := qs.SignatureTrustPrune(ctx, keep); err != nil {
		return fmt.Errorf("remove the trust rows of projects that no longer reach: %w", err)
	}
	return nil
}

// DeleteTrust removes, in tx, every trust row of the signatures named (an integrity verdict that has no trust step).
func (s *Store) DeleteTrust(ctx context.Context, tx meta.Tx, signatureIDs []int64) error {
	if len(signatureIDs) == 0 {
		return nil
	}
	qs, err := queries(tx)
	if err != nil {
		return err
	}
	_, err = qs.SignatureTrustDelete(ctx, signatureIDs)
	return err
}

// SetIntegrity writes, in tx, the integrity verdict an anchor's key decided for a no_key signature (R-SIG-012): valid, or invalid with
// the reason. It reports whether the row was no_key and changed.
func (s *Store) SetIntegrity(ctx context.Context, tx meta.Tx, id int64, state signatures.State, reason string) (bool, error) {
	qs, err := queries(tx)
	if err != nil {
		return false, err
	}
	n, err := qs.SignatureSetIntegrity(ctx, q.SignatureSetIntegrityParams{ID: id, State: string(state), Reason: reason})
	return n > 0, err
}

// AddKeyIDs adds, in tx, the identifiers of the keys of anchors that verified a signature in the trust step to its key_ids (R-SIG-066):
// the gate matches a block newer than the trust row against key_ids, so a key the trust step learnt is blocked at once as one the check
// read. An identifier the row holds already is not added twice.
func (s *Store) AddKeyIDs(ctx context.Context, tx meta.Tx, id int64, keyIDs []string) error {
	if len(keyIDs) == 0 {
		return nil
	}
	qs, err := queries(tx)
	if err != nil {
		return err
	}
	return qs.SignatureAddKeyIDs(ctx, q.SignatureAddKeyIDsParams{ID: id, KeyIds: keyIDs})
}

// DropOtherTrust removes, in its own transaction, at most limit trust rows of signatures in a state without a trust step, and answers
// how many (R-SIG-008: anchors never repair the bytes).
func (s *Store) DropOtherTrust(ctx context.Context, limit int) (int64, error) {
	var n int64
	err := s.in(ctx, func(qs *q.Queries, _ meta.Tx) (err error) {
		n, err = qs.SignatureTrustDropOther(ctx, int32(min(max(limit, 1), 10000))) //nolint:gosec // bounded
		return err
	})
	return n, err
}

// TrustPending reports whether the trust step has work: a valid or no_key signature without an installation row at the current epoch
// (after a restore every one, R-SIG-041), or a trust row of a signature in another state.
func (s *Store) TrustPending(ctx context.Context) (bool, error) {
	var pending bool
	err := s.in(ctx, func(qs *q.Queries, _ meta.Tx) (err error) {
		pending, err = qs.SignatureTrustBacklog(ctx)
		return err
	})
	return pending, err
}

// StoredRoot is a TUF target, or a TUF role's metadata, the task stored (R-SIG-017). TUFVersion is the snapshot's for a target, the role's
// own for metadata.
type StoredRoot struct {
	Document   []byte
	TUFVersion int64
	FetchedAt  time.Time
}

func trustRoots(ctx context.Context, qs *q.Queries) (map[string]StoredRoot, error) {
	rows, err := qs.SignatureTrustRoots(ctx)
	if err != nil {
		return nil, err
	}
	out := make(map[string]StoredRoot, len(rows))
	for _, r := range rows {
		out[r.Name] = StoredRoot{Document: r.Document, TUFVersion: r.TufVersionNumber, FetchedAt: timeOf(r.FetchedAt.Valid, r.FetchedAt.Time)}
	}
	return out, nil
}
