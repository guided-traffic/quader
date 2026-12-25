//go:build integration

package signatures

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"testing"

	"github.com/guided-traffic/quader/internal/audit"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/signatures/shipped"
	"github.com/guided-traffic/quader/internal/signatures/shipped/tuftest"
	sigstore "github.com/guided-traffic/quader/internal/signatures/store"
)

// TestR_SIG_017_AKeptVersionHoldsWhileItsDocumentVerifies: a refresh older than the kept snapshot is refused and changes nothing while the
// kept document verifies under the root the refresh ended at. Once a newer root replaced the snapshot's key, the same version goes through:
// the rows carry what it verified and the event names the version let go, once. quader migrate applies the release's documents over a kept
// snapshot that does not verify under the newest root known, and leaves one that does (R-SIG-017). Integration in process, about a second,
// an update repository in memory with documents of a few KB.
func TestR_SIG_017_AKeptVersionHoldsWhileItsDocumentVerifies(t *testing.T) {
	e := newEpochEnv(t, 0)
	ctx := context.Background()
	rec, err := audit.New(audit.Options{DB: e.db, Replica: "sigepoch"})
	if err != nil {
		t.Fatal(err)
	}
	s := sigstore.New(sigstore.Options{Runner: e.db, Audit: rec})
	rel, floor := shipped.Release(), shipped.ReleaseVersions()
	at := func(snapshot, targets, npm int64) tuftest.Versions {
		return tuftest.Versions{Snapshot: floor.Snapshot + snapshot, Targets: floor.Targets + targets, NPMRole: floor.NPMRole + npm}
	}
	targets := func(root []byte) map[string][]byte {
		return map[string][]byte{shipped.TargetTrustedRoot: root, shipped.TargetNPMKeys: rel.NPMKeys}
	}
	repo := tuftest.New(t, targets(rel.TrustedRoot))
	repo.Delegate()
	start := repo.Root()
	store := func() (shipped.Refreshed, bool, error) {
		t.Helper()
		r, err := shipped.Refresh(ctx, shipped.RefreshOptions{URL: repo.URL, Client: repo.Client(), Root: start})
		if err != nil {
			t.Fatal(err)
		}
		stored, err := s.StoreTrustRoot(ctx, r)
		return r, stored, err
	}
	rows := func() string {
		return e.st.Text(`SELECT string_agg(name || ' ' || tuf_version_number || ' ' || encode(sha256(document), 'hex'), E'\n' ORDER BY name)
			FROM signature_trust_roots`)
	}
	want := func(root, snapshot, targets, npm shipped.Metadata, trustedRoot, npmKeys []byte) string {
		return e.st.Text(`SELECT string_agg(n || ' ' || v || ' ' || encode(sha256(d), 'hex'), E'\n' ORDER BY n)
			FROM unnest($1::text[], $2::bigint[], $3::bytea[]) x(n, v, d)`,
			[]string{
				shipped.MetadataRoot, shipped.MetadataSnapshot, shipped.MetadataTargets, shipped.MetadataNPMRole,
				shipped.TargetTrustedRoot, shipped.TargetNPMKeys,
			},
			[]int64{root.Version, snapshot.Version, targets.Version, npm.Version, snapshot.Version, snapshot.Version},
			[][]byte{root.Document, snapshot.Document, targets.Document, npm.Document, trustedRoot, npmKeys})
	}
	wantOf := func(r shipped.Refreshed) string {
		return want(r.Root, r.Snapshot, r.Targets, r.NPMRole, r.TrustedRoot, r.NPMKeys)
	}
	events := func() string {
		return e.st.Text(`SELECT COALESCE(string_agg((details->>'tufVersion') || ' ' || COALESCE(details->>'letGo', '-'), '; ' ORDER BY occurred_at, id), '')
			FROM audit_event WHERE action = 'signature.trust_root.updated'`)
	}

	repo.PublishAt(targets(rel.TrustedRoot), at(900, 1, 1))
	first, stored, err := store()
	if err != nil || !stored || rows() != wantOf(first) {
		t.Fatalf("the first refresh: stored %v, %v\n%s", stored, err, rows())
	}

	newer := tuftest.TrustedRoot(t, "newer")
	repo.PublishAt(targets(newer), at(5, 2, 2))
	var back *shipped.RollbackError
	if _, stored, err := store(); stored || !errors.As(err, &back) || back.Role != "snapshot" || back.Floor != floor.Snapshot+900 {
		t.Fatalf("an older snapshot under the same key: stored %v, %v", stored, err)
	}
	if rows() != wantOf(first) {
		t.Fatalf("the refused refresh changed the rows:\n%s", rows())
	}

	repo.RotateOnlineKey()
	repo.PublishAt(targets(newer), at(5, 2, 2))
	healed, stored, err := store()
	if err != nil || !stored || rows() != wantOf(healed) {
		t.Fatalf("the same version after the key was replaced: stored %v, %v\n%s", stored, err, rows())
	}
	if _, stored, err := store(); err != nil || stored {
		t.Fatalf("the same refresh again: stored %v, %v", stored, err)
	}
	wantEvents := fmt.Sprintf(`%d -; %d [{"role": "snapshot", "version": %d}]`, floor.Snapshot+900, floor.Snapshot+5, floor.Snapshot+900)
	if got := events(); got != wantEvents {
		t.Fatalf("the events: %s, want %s", got, wantEvents)
	}

	// The update repository of the test has a root of its own, so no kept document of it verifies under the release's root, the newest
	// known here; the release's do.
	migrate := func(snap shipped.Snapshot) {
		t.Helper()
		if err := e.db.InTx(ctx, func(tx meta.Tx) error { return s.ApplyRelease(ctx, tx, snap) }); err != nil {
			t.Fatal(err)
		}
	}
	migrate(rel)
	m := rel.Metadata
	if got := want(m.Root, m.Snapshot, m.Targets, m.NPMRole, rel.TrustedRoot, rel.NPMKeys); rows() != got {
		t.Fatalf("the release over a kept snapshot that does not verify:\n%s\nwant\n%s", rows(), got)
	}
	older := rel
	older.TrustedRoot, older.TUFVersion = newer, rel.TUFVersion-1
	migrate(older)
	if in, err := s.TrustMaterial(ctx); err != nil || !bytes.Equal(in.PublicRoot, rel.TrustedRoot) {
		t.Fatalf("an older release changed the root in use: %v", err)
	}
}
