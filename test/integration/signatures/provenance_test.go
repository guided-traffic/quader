//go:build integration

package signatures

import (
	"context"
	"crypto/sha256"
	"testing"

	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres"
	"github.com/guided-traffic/quader/internal/signatures"
	"github.com/guided-traffic/quader/internal/signatures/shipped"
	sigstore "github.com/guided-traffic/quader/internal/signatures/store"
	"github.com/guided-traffic/quader/test/integration/testenv"
)

// TestR_SIG_084_AProvenanceHeldToAnotherRepositoryIsStillOfferedToNpm: npm's attestations endpoint of a local repository reads the
// Sigstore steps' outcome, not the state (Q-SIG-455). A bundle invalid by publisher_mismatch with the job's record that the public root
// verified it is listed as a valid one is; without the record, by another reason, once a block matches its signer and while
// sigstore-public is off, or a restore holds the public root (R-SIG-041), it is not. Integration in process, no replica, under a second, rows written by the test.
func TestR_SIG_084_AProvenanceHeldToAnotherRepositoryIsStillOfferedToNpm(t *testing.T) {
	ctx := context.Background()
	st := testenv.NewStack(t, testenv.StackOptions{Name: "sigheld"})
	st.Repository("web/files-internal", "local", "generic", `{}`)
	db, err := postgres.Open(ctx, st.DatabaseConfig(), "sigheld", meta.RoleWorker, testenv.Quiet())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(db.Close)
	s := sigstore.New(sigstore.Options{Runner: db})
	if err := db.InTx(ctx, func(tx meta.Tx) error { return s.ApplyShipped(ctx, tx, shipped.Anchors()) }); err != nil {
		t.Fatal(err)
	}
	st.Exec(`UPDATE signature_anchors SET enabled = true WHERE scope = 'shipped' AND key = 'sigstore-public'`)
	repo := st.Number(`SELECT id FROM repositories WHERE key = 'files-internal'`)

	const path = "acme-tools/-/acme-tools-1.0.0.sigstore"
	raw := []byte(`{"mediaType":"application/vnd.dev.sigstore.bundle.v0.3+json"}`)
	if err := db.InTx(ctx, func(tx meta.Tx) error {
		return s.Record(ctx, tx, signatures.Batch{RepoID: repo, Priority: signatures.PriorityUpload, Candidates: []signatures.Candidate{{
			Object:  signatures.Object{SHA256: sha256.Sum256(raw), Scheme: signatures.SchemeSigstoreBundle, Raw: raw, Size: int64(len(raw))},
			Subject: sha256.Sum256([]byte("a tarball")), Role: signatures.RoleProvenance, Source: "sibling", Location: path,
			Publisher: []byte(`{"kind":"npm","repository":"https://github.com/acme/other"}`),
		}}})
	}); err != nil {
		t.Fatal(err)
	}
	// What the job writes for a bundle of acme/tools's workflow held to acme/other after the public root verified it.
	st.Exec(`UPDATE signatures SET state = 'invalid', reason = 'publisher_mismatch', due = false, predicate_type = 'https://slsa.dev/provenance/v1',
		signer = '{"identity":"https://github.com/acme/tools/.github/workflows/release.yml@refs/heads/main","oidcIssuer":"https://token.actions.githubusercontent.com"}',
		evidence = convert_to('{"sigstore":{"bundle":{},"digestAlg":"sha512","digest":"AA=="},"publicRoot":true}', 'UTF8')`)
	offered := func() bool {
		t.Helper()
		got, err := s.PublicProvenance(ctx, repo, []string{path})
		if err != nil {
			t.Fatal(err)
		}
		pt, ok := got[path]
		if ok && pt != "https://slsa.dev/provenance/v1" {
			t.Fatalf("predicate type %q", pt)
		}
		return ok
	}
	if !offered() {
		t.Fatal("a bundle the public root verified, held to another repository, is not offered")
	}

	t.Run("without the record", func(t *testing.T) {
		st := st.For(t)
		st.Exec(`UPDATE signatures SET evidence = convert_to('{"sigstore":{"bundle":{},"digestAlg":"sha512","digest":"AA=="}}', 'UTF8')`)
		defer st.Exec(`UPDATE signatures SET evidence = convert_to('{"publicRoot":true}', 'UTF8')`)
		if offered() {
			t.Fatal("a bundle the public root did not verify is offered")
		}
	})
	t.Run("invalid by another reason", func(t *testing.T) {
		st := st.For(t)
		st.Exec(`UPDATE signatures SET reason = 'digest_mismatch'`)
		defer st.Exec(`UPDATE signatures SET reason = 'publisher_mismatch'`)
		if offered() {
			t.Fatal("a bundle that does not match its tarball is offered")
		}
	})
	t.Run("sigstore-public switched off", func(t *testing.T) {
		st := st.For(t)
		st.Exec(`UPDATE signature_anchors SET enabled = false WHERE scope = 'shipped' AND key = 'sigstore-public'`)
		defer st.Exec(`UPDATE signature_anchors SET enabled = true WHERE scope = 'shipped' AND key = 'sigstore-public'`)
		if offered() {
			t.Fatal("a bundle is offered while sigstore-public is off")
		}
	})
	t.Run("the public root held since a restore", func(t *testing.T) {
		st := st.For(t)
		st.Exec(`UPDATE signature_settings SET trusted_root_held_for = 15`)
		defer st.Exec(`UPDATE signature_settings SET trusted_root_held_for = 0`)
		if offered() {
			t.Fatal("a bundle is offered while the public root that verified it is held")
		}
	})
	if !offered() {
		t.Fatal("the bundle is not offered again")
	}
	t.Run("a block of its signer", func(t *testing.T) {
		st := st.For(t)
		st.Exec(`INSERT INTO signature_blocks (kind, value, issuer, reason)
			VALUES ('identity', 'https://github\.com/acme/tools/.*', 'https://token.actions.githubusercontent.com', 'the workflow was taken over')`)
		if offered() {
			t.Fatal("a bundle whose signer is blocked is offered")
		}
	})
}
