//go:build integration

package signatures

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/guided-traffic/quader/internal/audit"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/signatures"
	"github.com/guided-traffic/quader/internal/signatures/anchors"
	"github.com/guided-traffic/quader/internal/signatures/shipped"
	sigstore "github.com/guided-traffic/quader/internal/signatures/store"
)

// TestR_SIG_041_ADecisionEndsTheMarkOfASuspendedAnchor: the mark a restore left on an anchor stays with a new title and with a release that
// ships other material, and ends once the anchor is switched on or gets other material; the change's event names the mark (R-SIG-036). Integration, area signatures,
// milliseconds after the stack, three rows and two certificates.
func TestR_SIG_041_ADecisionEndsTheMarkOfASuspendedAnchor(t *testing.T) {
	e := newEpochEnv(t, 0)
	ctx := context.Background()
	rec, err := audit.New(audit.Options{DB: e.db, Replica: "sigepoch"})
	if err != nil {
		t.Fatal(err)
	}
	s := sigstore.New(sigstore.Options{Runner: e.db, Audit: rec})
	ca := func() json.RawMessage {
		raw, err := json.Marshal(anchors.Material{CA: &anchors.CAMaterial{Certificates: caPEM(t)}})
		if err != nil {
			t.Fatal(err)
		}
		return raw
	}
	suspended := func(key string) int64 {
		return e.st.Number(`INSERT INTO signature_anchors (scope, key, title, kind, material, enabled, suspended_at)
			VALUES ('installation', $1, $1, 'ca', $2::jsonb, false, now()) RETURNING id`, key, string(ca()))
	}
	marked := func(id int64) bool {
		t.Helper()
		a, err := s.Anchor(ctx, id)
		if err != nil {
			t.Fatal(err)
		}
		return !a.SuspendedAt.IsZero()
	}
	patch := func(id int64, p signatures.AnchorPatch) bool {
		t.Helper()
		if _, err := s.UpdateAnchor(ctx, admin, id, p, 0); err != nil {
			t.Fatal(err)
		}
		return marked(id)
	}

	first, second := suspended("first-ca"), suspended("second-ca")
	// Whether the event of the last change says that the anchor was marked before it and is after it.
	event := func() string {
		return e.st.Text(`SELECT (details->'before' ? 'suspendedAt') || ' ' || (details->'after' ? 'suspendedAt')
			FROM audit_event WHERE action = 'signature.anchor.updated' ORDER BY occurred_at DESC, id DESC LIMIT 1`)
	}
	title, on, off := "Renamed", true, false
	if !patch(first, signatures.AnchorPatch{Title: &title}) || event() != "true true" {
		t.Errorf("a new title ended the mark, or its event says so: %s", event())
	}
	if patch(first, signatures.AnchorPatch{Enabled: &on}) || event() != "true false" {
		t.Errorf("the switched-on anchor is still marked, or its event does not name the mark: %s", event())
	}
	if patch(first, signatures.AnchorPatch{Enabled: &off}) || event() != "false false" {
		t.Errorf("an anchor somebody switched off is marked: %s", event())
	}
	if patch(second, signatures.AnchorPatch{Material: ca()}) {
		t.Error("the anchor of other material is still marked")
	}

	release := func() {
		t.Helper()
		if err := e.db.InTx(ctx, func(tx meta.Tx) error { return s.ApplyShipped(ctx, tx, shipped.Anchors()) }); err != nil {
			t.Fatal(err)
		}
	}
	release()
	e.st.Exec(`UPDATE signature_anchors SET kind = 'ca', material = $1::jsonb, enabled = false, suspended_at = now() WHERE scope = 'shipped' AND key = 'npmjs'`, string(ca()))
	release()
	if n := e.st.Number(`SELECT count(*) FROM signature_anchors WHERE scope = 'shipped' AND key = 'npmjs' AND kind <> 'ca' AND NOT enabled AND suspended_at IS NOT NULL`); n != 1 {
		t.Error("a release's own material switched the suspended anchor on or ended its mark")
	}
}
