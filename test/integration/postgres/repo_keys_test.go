//go:build integration

package postgres

import (
	"encoding/base64"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/backup/tables"
	"github.com/guided-traffic/quader/internal/config"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres"
	"github.com/guided-traffic/quader/internal/repokeys"
	"github.com/guided-traffic/quader/internal/secrets"
)

func ringWith(t *testing.T, active string, ids ...string) *secrets.KeyRing {
	t.Helper()
	dir := t.TempDir()
	var files []string
	for i, id := range ids {
		raw := make([]byte, 32)
		for j := range raw {
			raw[j] = byte(i*37 + j + 1)
		}
		p := filepath.Join(dir, id+".key")
		if err := os.WriteFile(p, []byte(base64.StdEncoding.EncodeToString(raw)), 0o600); err != nil {
			t.Fatal(err)
		}
		files = append(files, p)
	}
	ring, err := secrets.Load(config.Secrets{EncryptionKeyFiles: files, ActiveKeyID: active})
	if err != nil {
		t.Fatal(err)
	}
	return ring
}

// TestRepoSigningKeysAreResealed: the walk of secrets-reencrypt over repo_signing_keys.private_key (R-ARCH-021 rotation step 3) seals
// each key under the active key of the ring, leaves a key that is under it already, counts a value the ring cannot open and touches no
// retired key, which has no private part.
func TestRepoSigningKeysAreResealed(t *testing.T) {
	st := getStack(t)
	cfg, _, admin := migrated(t, st)
	f := newM2Fixture(t, admin)
	db, err := postgres.Open(ctxT(t, 30*time.Second), cfg, "it-repo-keys-reseal", meta.RoleWorker, quiet)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(db.Close)

	old := ringWith(t, "2027-04", "2027-04")
	both := ringWith(t, "2027-10", "2027-04", "2027-10")
	repo := f.repo("deb-reseal", "deb", "local")
	ids := []string{"0192f0c4-7a1e-7c3b-9d2e-000000000011", "0192f0c4-7a1e-7c3b-9d2e-000000000012", "0192f0c4-7a1e-7c3b-9d2e-000000000013"}
	const ins = `INSERT INTO quader.repo_signing_keys (id, repo_id, format, kind, fingerprint, algorithm, bits, key_created, bound_since, state, origin, public_key, private_key)
		VALUES ($1, $2, 'deb', 'openpgp', $3, 22, 256, now() - interval '1 hour', now() - interval '1 hour', $4, 'generated', 'pub', $5)`
	seal := func(ring *secrets.KeyRing, id, secret string) string {
		s, err := ring.Seal(repokeys.SealedColumn, secrets.Row(id), []byte(secret))
		if err != nil {
			t.Fatal(err)
		}
		return s
	}
	mustExec(t, admin, ins, ids[0], repo, strings.Repeat("A", 40), "primary", seal(old, ids[0], "secret one"))
	mustExec(t, admin, ins, ids[1], repo, strings.Repeat("B", 40), "next", seal(both, ids[1], "secret two"))
	mustExec(t, admin, ins, ids[2], repo, strings.Repeat("C", 40), "withheld", seal(old, ids[2], "secret three"))
	mustExec(t, admin, `INSERT INTO quader.repo_signing_keys (id, repo_id, format, kind, fingerprint, algorithm, bits, key_created, bound_since, state, origin, public_key)
		VALUES (gen_random_uuid(), $1, 'deb', 'openpgp', $2, 22, 256, now(), now(), 'retired', 'generated', 'pub')`, repo, strings.Repeat("D", 40))

	res, err := repokeys.Reseal(ctxT(t, 30*time.Second), db, both, 1)
	if err != nil {
		t.Fatal(err)
	}
	if res.Resealed != 2 || res.Current != 1 || res.Failed != 0 {
		t.Fatalf("result = %+v, want 2 resealed, 1 current", res)
	}
	for i, secret := range []string{"secret one", "secret two", "secret three"} {
		sealed := scalar[string](t, admin, `SELECT private_key FROM quader.repo_signing_keys WHERE id = $1`, ids[i])
		if !strings.HasPrefix(sealed, "v1:2027-10:") {
			t.Errorf("key %d is sealed %q, want the active key", i, sealed[:min(len(sealed), 16)])
		}
		got, err := both.Open(repokeys.SealedColumn, secrets.Row(ids[i]), sealed)
		if err != nil || string(got) != secret {
			t.Errorf("key %d opens as %q, %v", i, got, err)
		}
	}
	// A second walk finds nothing to do.
	res, err = repokeys.Reseal(ctxT(t, 30*time.Second), db, both, 0)
	if err != nil || res.Resealed != 0 || res.Current != 3 {
		t.Fatalf("second walk = %+v, %v", res, err)
	}
	// A key sealed under a key the ring lacks is counted and left as it is.
	other := ringWith(t, "2026-01", "2026-01")
	foreign := seal(other, ids[0], "foreign")
	mustExec(t, admin, `UPDATE quader.repo_signing_keys SET private_key = $2 WHERE id = $1`, ids[0], foreign)
	res, err = repokeys.Reseal(ctxT(t, 30*time.Second), db, both, 0)
	if err != nil || res.Failed != 1 || res.Current != 2 {
		t.Fatalf("walk with a foreign key = %+v, %v", res, err)
	}
	if scalar[string](t, admin, `SELECT private_key FROM quader.repo_signing_keys WHERE id = $1`, ids[0]) != foreign {
		t.Error("a value the ring cannot open was changed")
	}
}

// TestRepoSigningKeysMigration checks 00296_repo_signing_keys against the migrated schema (R-REPO-080, R-BAK-004): a data table with a
// sealed column, at most one primary and one next key per repository, a fingerprint known once in every state, repository and format,
// a private part exactly while a key is not retired, and the rules of the kind openpgp.
func TestRepoSigningKeysMigration(t *testing.T) {
	st := getStack(t)
	_, _, admin := migrated(t, st)
	f := newM2Fixture(t, admin)
	if got, ok := tables.Lookup("repo_signing_keys"); !ok || got.Class != tables.Data {
		t.Errorf("repo_signing_keys registered as %+v (%v), want data", got, ok)
	}
	if !slices.ContainsFunc(secrets.Columns(), func(c secrets.Column) bool { return c.String() == repokeys.SealedColumn.String() }) {
		t.Error("repo_signing_keys.private_key is not in the sealed-column registry")
	}
	if scalar[bool](t, admin, "SELECT to_regclass($1) IS NOT NULL", schemaName+".deb_signing_keys") {
		t.Error("deb_signing_keys still exists")
	}
	a := f.repo("keys-a", "deb", "local")
	b := f.repo("keys-b", "deb", "virtual")
	const key = `INSERT INTO quader.repo_signing_keys (id, repo_id, format, kind, fingerprint, algorithm, bits, key_created, bound_since, state, origin, public_key, private_key, key_name)
		VALUES (gen_random_uuid(), $1, 'deb', $2, $3, $4, 256, now() - interval '1 hour', now() - interval '1 hour', $5, 'generated', 'pub', $6, $7)`
	fpr := func(c string) string { return strings.Repeat(c, 40) }
	mustExec(t, admin, key, a, "openpgp", fpr("A"), 22, "primary", "v1:k:sealed", nil)
	wantState(t, admin, "23505", key, a, "openpgp", fpr("B"), 22, "primary", "v1:k:sealed", nil)
	mustExec(t, admin, key, a, "openpgp", fpr("B"), 22, "next", "v1:k:sealed", nil)
	wantState(t, admin, "23505", key, a, "openpgp", fpr("C"), 22, "next", "v1:k:sealed", nil)
	// Withheld and retired keys are not limited, and a fingerprint is unique in every state and repository.
	mustExec(t, admin, key, a, "openpgp", fpr("C"), 22, "withheld", "v1:k:sealed", nil)
	mustExec(t, admin, key, a, "openpgp", fpr("D"), 1, "retired", nil, nil)
	wantState(t, admin, "23505", key, b, "openpgp", fpr("D"), 22, "primary", "v1:k:sealed", nil)
	wantState(t, admin, "23514", key, b, "openpgp", fpr("E"), 22, "retired", "v1:k:sealed", nil)
	wantState(t, admin, "23514", key, b, "openpgp", fpr("F"), 22, "primary", nil, nil)
	// The kind's rules: openpgp has an upper-case v4 fingerprint, RSA or EdDSA, and no key name; no other kind exists yet.
	wantState(t, admin, "23514", key, b, "openpgp", fpr("a"), 22, "primary", "v1:k:sealed", nil)
	wantState(t, admin, "23514", key, b, "openpgp", fpr("G"), 25, "primary", "v1:k:sealed", nil)
	wantState(t, admin, "23514", key, b, "openpgp", fpr("H"), 22, "primary", "v1:k:sealed", "quader.rsa.pub")
	wantState(t, admin, "23514", key, b, "rsa", fpr("I"), 1, "primary", "v1:k:sealed", nil)
	wantState(t, admin, "23514", key, b, "openpgp", fpr("J"), 22, "lost", "v1:k:sealed", nil)
	// A repository's removal takes its keys.
	mustExec(t, admin, `DELETE FROM quader.repositories WHERE id = $1`, a)
	if n := f.count("repo_signing_keys", "repo_id = $1", a); n != 0 {
		t.Errorf("%d keys outlive their repository", n)
	}
}
