//go:build integration

package signatures

import (
	"context"
	"crypto/sha256"
	"testing"

	"github.com/guided-traffic/quader/internal/formats/vsx/vsxtest"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/signatures"
)

// TestR_SIG_006_KeysARemoteStoresHaveItsSignaturesCheckedAgain: the store of a provider version's download answer with other content in a
// Terraform remote makes that version's signatures due where no key verified them, and neither a valid one nor another version's. A
// verdict and such a store of the same version are ordered: one written before the store commits is judged by it, and one that would be
// written after it is refused, as its keys are no longer those the remote holds. The store of a VS Code extension's key is ordered with a
// verdict the same way. What is made due waits behind every signature that is due for its first check. The store's methods against the real statements, in
// this process, no replica. Integration, under a second beside the stack's start, rows of bytes.
func TestR_SIG_006_KeysARemoteStoresHaveItsSignaturesCheckedAgain(t *testing.T) {
	ctx := context.Background()
	u := newUpstreamRig(t, "sigstoredkeys")
	u.st.Repository("web/providers", "remote", "terraform", "")
	repo := u.st.Number(`SELECT id FROM repositories WHERE key = 'providers'`)
	const folder = "mirror/registry.terraform.io/hashicorp/null/"

	// attach records a signature the remote attaches below folder with the state its check left; "" leaves it due for its first check.
	attach := func(location, state, reason string) int64 {
		t.Helper()
		object := sha256.Sum256([]byte(location))
		b := signatures.Batch{RepoID: repo, Priority: signatures.PriorityFill, Candidates: []signatures.Candidate{{
			Object:  signatures.Object{SHA256: object, Scheme: signatures.SchemeOpenPGP, Raw: []byte(location), Size: int64(len(location))},
			Subject: sha256.Sum256([]byte("sums of " + location)), Role: signatures.RolePublisher, Source: "sibling", Location: folder + location,
		}}}
		if err := u.db.InTx(ctx, func(tx meta.Tx) error { return u.s.Record(ctx, tx, b) }); err != nil {
			t.Fatal(err)
		}
		id := u.st.Number(`SELECT id FROM signatures WHERE object_sha256 = $1`, object[:])
		if state != "" {
			u.st.Exec(`UPDATE signatures SET due = false, attempts = 1, state = $2, reason = nullif($3, '') WHERE id = $1`, id, state, reason)
		}
		return id
	}
	recheck := func(tx meta.Tx, version string) (int64, error) {
		return u.s.RecheckStoredKeys(ctx, tx, repo, folder+version+"/")
	}
	// answer stores the version's download answer in tx, as the fill does beside the recheck.
	answer := func(tx meta.Tx, version string) error {
		n, err := recheck(tx, version)
		if err == nil && n != 0 {
			t.Errorf("a row that is due counts as made due: %d", n)
		}
		if err != nil {
			return err
		}
		return exec(tx, `WITH b AS (INSERT INTO blobs (sha256, sha1, md5, sha512, size)
				SELECT sha256(v), substring(sha512(v) FROM 1 FOR 20), decode(md5(v), 'hex'), sha512(v), octet_length(v) FROM (SELECT '{}'::bytea AS v) c RETURNING sha256)
			INSERT INTO remote_cache_entries (repo_id, path, variant, kind, blob_sha256, upstream_url, fetched_at, validated_at, expires_at, last_used_at)
			SELECT $1, $2, '', 'metadata', sha256, 'https://registry.localhost/', now(), now(), now() + interval '1 hour', now() FROM b`,
			repo, folder+version+"/download/linux/amd64")
	}
	t.Run("the version's undecided and refuted signatures alone", func(t *testing.T) {
		st := u.st.For(t)
		attach("3.2.4/sums.sig", "no_key", "")
		attach("3.2.4/refuted.sig", "invalid", "signature_mismatch")
		attach("3.2.4/other.sig", "invalid", "digest_mismatch")
		attach("3.2.4/verified.sig", "valid", "")
		attach("3.2.40/sums.sig", "no_key", "")
		var n int64
		if err := u.db.InTx(ctx, func(tx meta.Tx) (err error) { n, err = recheck(tx, "3.2.4"); return err }); err != nil {
			t.Fatal(err)
		}
		got := st.Text(`SELECT string_agg(a.location || ' ' || s.state || ' ' || s.attempts || ' ' || s.priority, ', ' ORDER BY a.location)
			FROM signatures s JOIN signature_attachments a ON a.signature_id = s.id WHERE s.due`)
		if want := folder + "3.2.4/refuted.sig invalid 0 3, " + folder + "3.2.4/sums.sig no_key 0 3"; n != 2 || got != want {
			t.Errorf("%d made due: %q, want 2: %q", n, got, want)
		}
	})

	// writtenMeanwhile runs recheck beside a transaction that writes the verdict no_key of the signature and commits once recheck waits
	// for its row, and answers how many signatures recheck made due.
	writtenMeanwhile := func(t *testing.T, id int64, recheck func(tx meta.Tx) (int64, error)) int64 {
		t.Helper()
		u := u.at(t)
		made := make(chan int64, 1)
		if err := u.db.InTx(ctx, func(tx meta.Tx) error {
			if err := exec(tx, `UPDATE signatures SET due = false, state = 'no_key' WHERE id = $1`, id); err != nil {
				return err
			}
			go func() {
				var n int64
				if err := u.db.InTx(ctx, func(tx meta.Tx) (err error) { n, err = recheck(tx); return err }); err != nil {
					t.Error(err)
				}
				made <- n
			}()
			u.waits(t, "the store of the keys at the verdict's row")
			return nil
		}); err != nil {
			t.Fatal(err)
		}
		return <-made
	}

	t.Run("a verdict written while the keys are stored", func(t *testing.T) {
		u := u.at(t)
		id := attach("4.0.0/sums.sig", "", "")
		n := writtenMeanwhile(t, id, func(tx meta.Tx) (int64, error) { return recheck(tx, "4.0.0") })
		if n != 1 || u.st.Text(`SELECT due || ' ' || state FROM signatures WHERE id = $1`, id) != "true no_key" {
			t.Errorf("%d made due after the verdict committed, want 1", n)
		}
	})

	t.Run("a verdict written while a VS Code extension's key is stored", func(t *testing.T) {
		u := u.at(t)
		u.st.Repository("web/vsx", "remote", "vsx", "")
		vsx, key := u.st.Number(`SELECT id FROM repositories WHERE key = 'vsx'`), vsxtest.NewKey(5)
		vsix := u.attachVSIX(t, vsx, key, vsxtest.Spec{Namespace: "acme", Name: "core", Version: "1.0.0"})
		sum := sha256.Sum256(vsix)
		id := u.st.Number(`SELECT id FROM signatures WHERE subject_sha256 = $1`, sum[:])
		if n := writtenMeanwhile(t, id, func(tx meta.Tx) (int64, error) { return u.s.RecheckVSXKey(ctx, tx, vsx, key.ID) }); n != 1 {
			t.Errorf("%d made due after the verdict committed, want 1", n)
		}
	})

	t.Run("a verdict asked for while the keys are stored", func(t *testing.T) {
		u := u.at(t)
		id := attach("5.0.0/sums.sig", "", "")
		before, err := u.s.UpstreamKeys(ctx, []int64{id})
		if err != nil {
			t.Fatal(err)
		}
		asked := make(chan inForce, 1)
		if a := u.inForce(id, before[id].Source); a.err != nil || !a.same {
			t.Fatalf("before the keys are stored: in force %v, %v", a.same, a.err)
		}
		if err := u.db.InTx(ctx, func(tx meta.Tx) error {
			if err := answer(tx, "5.0.0"); err != nil {
				return err
			}
			go func() { asked <- u.inForce(id, before[id].Source) }()
			u.waits(t, "the verdict at the row the store of the keys holds")
			return nil
		}); err != nil {
			t.Fatal(err)
		}
		if a := <-asked; a.err != nil || a.same {
			t.Errorf("after the keys were stored: in force %v, %v, want another source", a.same, a.err)
		}
	})
}
