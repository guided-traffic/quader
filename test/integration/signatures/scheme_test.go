//go:build integration

package signatures

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres"
	"github.com/guided-traffic/quader/internal/signatures"
	sigstore "github.com/guided-traffic/quader/internal/signatures/store"
	"github.com/guided-traffic/quader/test/integration/testenv"
)

// TestR_SIG_011_AnObjectRecordedWithoutItsSchemeIsCheckedAnewOnceARecordNamesIt: a referrers tag names a listed manifest by its
// descriptor, which names no layer, and the manifest's own commit names it by its layer. A DSSE attestation the tag recorded as
// unknown, attestation and checked unsupported takes the scheme and the role its manifest names, pending and due at once with an
// arrival counted; a Notation envelope the tag named notation-jws and checked valid takes notation-cose and loses its verdict and its
// trust rows. The tag recorded again names nothing less over them, and a check that read the old scheme writes neither its verdict nor
// its deferral over the rename. The records and the check's writes are the test's, against the real statements. Integration in
// process, no replica, about 0.2 s beside its stack and 2 s with it, rows of bytes.
func TestR_SIG_011_AnObjectRecordedWithoutItsSchemeIsCheckedAnewOnceARecordNamesIt(t *testing.T) {
	ctx := context.Background()
	st := testenv.NewStack(t, testenv.StackOptions{Name: "sigscheme"})
	st.Repository("web/images", "local", "generic", `{}`)
	db, err := postgres.Open(ctx, st.DatabaseConfig(), "sigscheme", meta.RoleWorker, testenv.Quiet())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(db.Close)
	s := sigstore.New(sigstore.Options{Runner: db})
	repo := st.Number(`SELECT id FROM repositories WHERE key = 'images'`)
	in := func(fn func(tx meta.Tx) error) {
		t.Helper()
		if err := db.InTx(ctx, fn); err != nil {
			t.Fatal(err)
		}
	}
	subject := sha256.Sum256([]byte("an image's manifest"))
	tagPath := "app/_tags/sha256-" + hex.EncodeToString(subject[:])
	// listed is a manifest a referrers tag lists and the record of it a commit makes: the tag's (source referrers_tag, at the tag) or
	// its own (source referrer, at the manifest), with the scheme and the role that commit names.
	type listed struct{ object [32]byte }
	record := func(m listed, scheme, role, source string) {
		t.Helper()
		location := tagPath
		if source == "referrer" {
			location = "app/_manifests/sha256:" + hex.EncodeToString(m.object[:])
		}
		in(func(tx meta.Tx) error {
			return s.Record(ctx, tx, signatures.Batch{RepoID: repo, Priority: signatures.PriorityFill, Candidates: []signatures.Candidate{{
				Object:  signatures.Object{SHA256: m.object, Scheme: scheme, ItemBlob: m.object, Size: 512},
				Subject: subject, Role: role, Source: source, Location: location,
			}}})
		})
	}
	read := func(m listed) sigstore.Check {
		t.Helper()
		due, err := s.DueChecks(ctx, 50, nil)
		if err != nil {
			t.Fatal(err)
		}
		for _, c := range due {
			if c.Object.SHA256 == m.object {
				return c
			}
		}
		t.Fatalf("the row of %x is not due", m.object[:4])
		return sigstore.Check{}
	}
	// verdict is the check's write of a result for the row it read, under the scheme it read; it answers whether the store wrote it.
	verdict := func(c sigstore.Check, r signatures.Result) bool {
		t.Helper()
		var ok bool
		in(func(tx meta.Tx) (err error) {
			_, ok, err = s.WriteCheck(ctx, tx, c.Signature.ID, c.Object.Scheme, r, time.Time{})
			return err
		})
		return ok
	}
	// deferral is the check's write of an attempt spent, with the arrivals its read found.
	deferral := func(c sigstore.Check) bool {
		t.Helper()
		var ok bool
		in(func(tx meta.Tx) (err error) {
			ok, err = s.Defer(ctx, tx, sigstore.Deferral{
				ID: c.Signature.ID, Arrivals: c.Arrivals, Spend: 1, NotBefore: time.Now().Add(time.Minute), Due: true, State: signatures.StatePending,
			})
			return err
		})
		return ok
	}
	// row is what a reader and the job see: the object's scheme, the row's state, reason, role, attempts, arrivals, due, whether its
	// time has come, whether a check wrote it, its key IDs and its trust rows.
	row := func(m listed) string {
		return st.Text(`SELECT o.scheme || ' ' || s.state || ':' || coalesce(s.reason, '') || ' ' || s.role || ' a' || s.attempts || ' n' ||
		                       s.arrivals || ' ' || s.due || ' ' || (s.not_before <= now()) || ' ' || (s.checked_at IS NOT NULL) || ' ' ||
		                       cardinality(s.key_ids) || ' t' || (SELECT count(*) FROM signature_trust t WHERE t.signature_id = s.id)
		                  FROM signatures s JOIN signature_objects o ON o.sha256 = s.object_sha256 WHERE s.object_sha256 = $1`, m.object[:])
	}

	t.Run("a DSSE attestation the tag recorded as unknown takes its manifest's scheme and role", func(t *testing.T) {
		att := listed{object: sha256.Sum256([]byte("a DSSE attestation's manifest"))}
		record(att, signatures.SchemeUnknown, signatures.RoleAttestation, "referrers_tag")
		if !verdict(read(att), signatures.Result{State: signatures.StateUnsupported, Reason: signatures.ReasonSchemeUnknown, Role: signatures.RoleAttestation}) {
			t.Fatal("the check of the attachment without a signature was not written")
		}
		if got := row(att); got != "unknown unsupported:scheme_unknown attestation a0 n0 false true true 0 t0" {
			t.Fatalf("the tag's record, checked: %s", got)
		}
		record(att, signatures.SchemeCosignLegacy, signatures.RoleProvenance, "referrer")
		if got, want := row(att), "cosign-legacy pending: provenance a0 n1 true true false 0 t0"; got != want {
			t.Fatalf("after the manifest's commit named it: %s, want %s (renamed, due at once, an arrival counted)", got, want)
		}
		record(att, signatures.SchemeUnknown, signatures.RoleAttestation, "referrers_tag")
		if got, want := row(att), "cosign-legacy pending: provenance a0 n1 true true false 0 t0"; got != want {
			t.Fatalf("after the tag named it again: %s, want %s (never unknown again)", got, want)
		}
	})

	t.Run("a Notation envelope the tag named notation-jws takes notation-cose without its verdict", func(t *testing.T) {
		st := st.For(t)
		env := listed{object: sha256.Sum256([]byte("a Notation COSE envelope's manifest"))}
		record(env, signatures.SchemeNotationJWS, signatures.RolePublisher, "referrers_tag")
		c := read(env)
		if !verdict(c, signatures.Result{State: signatures.StateValid, Role: signatures.RolePublisher, KeyIDs: []string{"a-key"}, Signer: []byte(`{"subject":"CN=ci"}`)}) {
			t.Fatal("the valid check was not written")
		}
		st.Exec(`INSERT INTO signature_trust (signature_id, state, time_anchor_ids, anchor_epoch) VALUES ($1, 'internal', '{}', 0)`, c.Signature.ID)
		if got := row(env); got != "notation-jws valid: publisher a0 n0 false true true 1 t1" {
			t.Fatalf("the tag's record, checked: %s", got)
		}
		record(env, signatures.SchemeNotationCOSE, signatures.RolePublisher, "referrer")
		if got, want := row(env), "notation-cose pending: publisher a0 n1 true true false 0 t0"; got != want {
			t.Fatalf("after the manifest's commit named it: %s, want %s (no verdict and no trust of the old name)", got, want)
		}
		record(env, signatures.SchemeNotationJWS, signatures.RolePublisher, "referrers_tag")
		if got, want := row(env), "notation-cose pending: publisher a0 n1 true true false 0 t0"; got != want {
			t.Fatalf("after the tag named it again: %s, want %s", got, want)
		}
	})

	t.Run("a check that read the old scheme writes nothing over the rename", func(t *testing.T) {
		att := listed{object: sha256.Sum256([]byte("an attestation's manifest named while its check runs"))}
		record(att, signatures.SchemeUnknown, signatures.RoleAttestation, "referrers_tag")
		c := read(att)
		record(att, signatures.SchemeCosignLegacy, signatures.RoleProvenance, "referrer")
		if verdict(c, signatures.Result{State: signatures.StateUnsupported, Reason: signatures.ReasonSchemeUnknown, Role: signatures.RoleAttestation}) {
			t.Error("the verdict of the old scheme was written over the rename")
		}
		if deferral(c) {
			t.Error("the deferral of the old scheme's check was written over the rename")
		}
		if got, want := row(att), "cosign-legacy pending: provenance a0 n1 true true false 0 t0"; got != want {
			t.Fatalf("after the check that read the old scheme: %s, want %s (due at once for the new one)", got, want)
		}
		if !verdict(read(att), signatures.Result{State: signatures.StateValid, Role: signatures.RoleProvenance}) {
			t.Fatal("the check of the new scheme was not written")
		}
	})
}
