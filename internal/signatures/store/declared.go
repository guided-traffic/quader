package store

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/guided-traffic/quader/internal/audit"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
	"github.com/guided-traffic/quader/internal/signatures/anchors"
	"github.com/guided-traffic/quader/internal/signatures/shipped"
)

// Declaration is an anchor of the Helm values (signatures.anchors, R-SIG-018): its key, title, kind and material (the material of a
// ConfigMap already read by the caller), and an optional note.
type Declaration struct {
	Key      string
	Title    string
	Kind     string
	Material anchors.Material
	Note     string
}

// declaredRow is a stored anchor of a declared scope.
type declaredRow struct {
	ID       int64
	Key      string
	Title    string
	Kind     string
	Material json.RawMessage
	Enabled  bool
	Note     string
	// SuspendedAt is the mark a restore left on it, zero without one (R-SIG-041).
	SuspendedAt time.Time
}

// row is r as the events read it.
func (r declaredRow) row(scope string) anchorRow {
	return anchorRow{
		ID: r.ID, Scope: scope, Key: r.Key, Title: r.Title, Kind: r.Kind, Material: r.Material, Enabled: r.Enabled, Note: r.Note,
		SuspendedAt: r.SuspendedAt,
	}
}

func declaredRows(ctx context.Context, qs *q.Queries, scope string) (map[string]declaredRow, error) {
	rows, err := qs.SignatureAnchorsOfScope(ctx, scope)
	if err != nil {
		return nil, fmt.Errorf("read the %s anchors: %w", scope, err)
	}
	out := make(map[string]declaredRow, len(rows))
	for _, r := range rows {
		out[r.Key] = declaredRow{
			ID: r.ID, Key: r.Key, Title: r.Title, Kind: r.Kind, Material: r.Material, Enabled: r.Enabled, Note: r.Note,
			SuspendedAt: timeOf(r.SuspendedAt.Valid, r.SuspendedAt.Time),
		}
	}
	return out, nil
}

// ApplyShipped applies the release's shipped anchors in quader migrate's transaction (R-SIG-017, R-SIG-016): each by its key with the
// release's title, kind and material, an administrator's enabled kept; a shipped row the release no longer ships is removed. The anchor
// epoch rises, the change area is announced and the trust job woken when an anchor came or went or its kind or material changed; a new title
// alone is stored and recorded. Each change is recorded (signature.anchor.created, .updated, .removed) and none is journaled: the release
// is the source of these anchors and is applied after every restore, so there is nothing for a replay to take away again. What an administrator did to one, the switch, is journaled where they
// do it (UpdateAnchor). The first installation, which finds no shipped anchor, records nothing (Q-SIG-109500).
func (s *Store) ApplyShipped(ctx context.Context, tx meta.Tx, list []shipped.Anchor) error {
	qs, err := queries(tx)
	if err != nil {
		return err
	}
	have, err := declaredRows(ctx, qs, anchors.ScopeShipped)
	if err != nil {
		return err
	}
	first, changed := len(have) == 0, false
	record := func(ev audit.Event) error {
		if first {
			return nil
		}
		ev.Journal = nil
		return s.o.Audit.RecordTx(ctx, tx, ev)
	}
	var narrowed []int64
	for _, a := range list {
		material, err := encodeMaterial(a.Material)
		if err != nil {
			return fmt.Errorf("shipped anchor %s: %w", a.Key, err)
		}
		cur, ok := have[a.Key]
		delete(have, a.Key)
		if ok && !sameMaterial(cur.Material, material) {
			narrowed = append(narrowed, cur.ID)
		}
		did, err := s.applyShipped(ctx, qs, a, material, cur, ok, record)
		if err != nil {
			return fmt.Errorf("shipped anchor %s: %w", a.Key, err)
		}
		changed = changed || (did && (!ok || cur.Kind != a.Kind || !sameMaterial(cur.Material, material)))
	}
	for _, gone := range have {
		if _, err := qs.SignatureAnchorDelete(ctx, gone.ID); err != nil {
			return fmt.Errorf("remove the shipped anchor %s: %w", gone.Key, err)
		}
		if err := record(removedEvent(SystemActor(), gone.row(anchors.ScopeShipped), "")); err != nil {
			return err
		}
		changed = true
	}
	if !changed {
		return nil
	}
	return s.changedNarrowing(ctx, qs, tx, narrowed)
}

// applyShipped stores one shipped anchor and records what changed; it reports whether anything did.
func (s *Store) applyShipped(
	ctx context.Context, qs *q.Queries, a shipped.Anchor, material json.RawMessage, cur declaredRow, exists bool, record func(audit.Event) error,
) (bool, error) {
	if !exists {
		ids, err := qs.SignatureAnchorInsert(ctx, q.SignatureAnchorInsertParams{
			Scope: anchors.ScopeShipped, Key: a.Key, Title: a.Title, Kind: a.Kind, Material: material, Enabled: true,
		})
		if err != nil || len(ids) == 0 {
			return false, err
		}
		rec, err := s.anchorRecord(ctx, qs, ids[0])
		if err != nil {
			return false, err
		}
		return true, record(createdEvent(SystemActor(), rec))
	}
	if cur.Title == a.Title && cur.Kind == a.Kind && sameMaterial(cur.Material, material) {
		return false, nil
	}
	if _, err := qs.SignatureAnchorUpdate(ctx, q.SignatureAnchorUpdateParams{
		ID: cur.ID, Title: a.Title, Kind: a.Kind, Material: material, Enabled: cur.Enabled, Note: cur.Note,
	}); err != nil {
		return false, err
	}
	before := cur.row(anchors.ScopeShipped)
	after := before
	after.Title, after.Kind, after.Material = a.Title, a.Kind, material
	return true, record(updatedEvent(SystemActor(), before, after, ""))
}

// changedNarrowing raises the anchor epoch as changed does and records it on the anchors whose material a declaration replaced, which
// the gate of stage 3 counts for no older trust row (R-SIG-066). A change of the shipped or declared anchors may take material away that
// decided an invalid verdict, so those verdicts are computed again (recheckInvalid).
func (s *Store) changedNarrowing(ctx context.Context, qs *q.Queries, tx meta.Tx, narrowed []int64) error {
	epoch, err := s.changed(ctx, qs, tx)
	if err != nil {
		return err
	}
	for _, id := range narrowed {
		if err := qs.SignatureAnchorNarrowed(ctx, q.SignatureAnchorNarrowedParams{ID: id, Epoch: epoch}); err != nil {
			return err
		}
	}
	return s.recheckInvalid(ctx, qs, tx)
}

// sameMaterial compares two stored forms of material, whatever spelling PostgreSQL's jsonb gave the stored one.
func sameMaterial(stored, want json.RawMessage) bool {
	b, err := encodeMaterial(storedMaterial(stored))
	return err == nil && string(b) == string(want)
}

// ApplyConfiguration applies the anchors of the Helm values in quader migrate's transaction (R-SIG-018): each declaration is checked
// as on save (anchors.Validate, agreesWithPublicRoot), and an invalid one is an error naming its key and the reason, which stops the migration; then each is
// stored by its key in the scope configuration and one no longer declared is removed, each recorded (signature.anchor.created,
// .updated, .removed) with actor (system:configuration). The anchor epoch rises when an anchor came, went or was switched on, or its kind or
// material changed; a new title or note alone is stored and recorded.
func (s *Store) ApplyConfiguration(ctx context.Context, tx meta.Tx, actor audit.Actor, list []Declaration) error {
	materials, err := s.checkDeclarations(list)
	if err != nil {
		return err
	}
	qs, err := queries(tx)
	if err != nil {
		return err
	}
	have, err := declaredRows(ctx, qs, anchors.ScopeConfiguration)
	if err != nil {
		return err
	}
	changed := false
	var narrowed []int64
	for i, d := range list {
		cur, ok := have[d.Key]
		delete(have, d.Key)
		if ok && !sameMaterial(cur.Material, materials[i]) {
			narrowed = append(narrowed, cur.ID)
		}
		if err := agreesWithPublicRoot(ctx, qs, d.Kind, materials[i]); err != nil {
			return fmt.Errorf("signatures.anchors: anchor %q: %w", d.Key, err)
		}
		did, err := s.applyDeclaration(ctx, qs, tx, actor, d, materials[i], cur, ok)
		if err != nil {
			return fmt.Errorf("signatures.anchors: anchor %q: %w", d.Key, err)
		}
		changed = changed || (did && (!ok || !cur.Enabled || cur.Kind != d.Kind || !sameMaterial(cur.Material, materials[i])))
	}
	for _, gone := range have {
		if _, err := qs.SignatureAnchorDelete(ctx, gone.ID); err != nil {
			return fmt.Errorf("signatures.anchors: remove anchor %q: %w", gone.Key, err)
		}
		if err := s.o.Audit.RecordTx(ctx, tx, removedEvent(actor, gone.row(anchors.ScopeConfiguration), "")); err != nil {
			return err
		}
		changed = true
	}
	if !changed {
		return nil
	}
	return s.changedNarrowing(ctx, qs, tx, narrowed)
}

// checkDeclarations applies the checks on save to every declaration and answers their stored material: an error names the anchor's key
// and the reason (R-SIG-018).
func (s *Store) checkDeclarations(list []Declaration) ([]json.RawMessage, error) {
	seen := map[string]bool{}
	out := make([]json.RawMessage, 0, len(list))
	for _, d := range list {
		var (
			fe fieldErrors
			m  json.RawMessage
		)
		checkAnchorTexts(&fe, &d.Key, &d.Title, &d.Note)
		if !anchors.KindValid(d.Kind) {
			fe.add(errs.NotOneOf("/kind", anchors.KindCA, anchors.KindOpenPGP, anchors.KindPublicKey, anchors.KindSigstore))
		} else if len(fe) == 0 && s.validateMaterial(&fe, d.Kind, d.Material) != nil {
			var err error
			if m, err = savedMaterial(&fe, d.Key, d.Kind, d.Material); err != nil {
				return nil, fmt.Errorf("signatures.anchors: anchor %q: %w", d.Key, err)
			}
		}
		if len(fe) > 0 {
			return nil, fmt.Errorf("signatures.anchors: anchor %q: %s %s", d.Key, fe[0].Pointer, fe[0].Detail)
		}
		if seen[d.Key] {
			return nil, fmt.Errorf("signatures.anchors: anchor %q is declared twice", d.Key)
		}
		seen[d.Key] = true
		out = append(out, m)
	}
	return out, nil
}

// applyDeclaration stores one declared anchor and records what changed; it reports whether anything did.
func (s *Store) applyDeclaration(ctx context.Context, qs *q.Queries, tx meta.Tx, actor audit.Actor, d Declaration, material json.RawMessage, cur declaredRow, exists bool) (bool, error) {
	if !exists {
		ids, err := qs.SignatureAnchorInsert(ctx, q.SignatureAnchorInsertParams{
			Scope: anchors.ScopeConfiguration, Key: d.Key, Title: d.Title, Kind: d.Kind, Material: material, Enabled: true, Note: d.Note,
		})
		if err != nil || len(ids) == 0 {
			return false, err
		}
		rec, err := s.anchorRecord(ctx, qs, ids[0])
		if err != nil {
			return false, err
		}
		return true, s.o.Audit.RecordTx(ctx, tx, createdEvent(actor, rec))
	}
	if cur.Title == d.Title && cur.Kind == d.Kind && cur.Note == d.Note && cur.Enabled && sameMaterial(cur.Material, material) {
		return false, nil
	}
	if _, err := qs.SignatureAnchorUpdate(ctx, q.SignatureAnchorUpdateParams{
		ID: cur.ID, Title: d.Title, Kind: d.Kind, Material: material, Enabled: true, Note: d.Note, Decided: true,
	}); err != nil {
		return false, err
	}
	before := cur.row(anchors.ScopeConfiguration)
	after := before
	after.Title, after.Kind, after.Material, after.Enabled, after.Note = d.Title, d.Kind, material, true, d.Note
	after.SuspendedAt = time.Time{}
	return true, s.o.Audit.RecordTx(ctx, tx, updatedEvent(actor, before, after, ""))
}
