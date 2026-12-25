package terraform

import (
	"crypto/rand"
	"encoding/base64"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/config"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/openpgp"
	"github.com/guided-traffic/quader/internal/openpgp/openpgptest"
	"github.com/guided-traffic/quader/internal/secrets"
)

func ring(t *testing.T) *secrets.KeyRing {
	t.Helper()
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "k1.key")
	if err := os.WriteFile(path, []byte(base64.StdEncoding.EncodeToString(b)), 0o600); err != nil {
		t.Fatal(err)
	}
	r, err := secrets.Load(config.Secrets{EncryptionKeyFiles: []string{path}, ActiveKeyID: "k1"})
	if err != nil {
		t.Fatal(err)
	}
	return r
}

// TestR_TF_008_ASealedKeyOpensOnlyWithTheRingAndItsRow: a signing key sealed for its row opens with the ring and that row's id into the
// key it was, and neither for another row (the AAD binds it to its row) nor with another ring; the sealed text holds no armor.
// Milliseconds; the fixture key of internal/openpgp/openpgptest.
func TestR_TF_008_ASealedKeyOpensOnlyWithTheRingAndItsRow(t *testing.T) {
	r := ring(t)
	const id = "0192f0c4-7a7e-7b51-9b1e-2f0d6c9e1a20"
	sealed, err := sealKey(r, id, openpgptest.RSASecretArmored(t))
	if err != nil {
		t.Fatal(err)
	}
	// the armor's header line, which no encoding of the sealed bytes can hold: the three letters alone turn up by chance in the
	// base64 of about two sealed keys in a hundred
	if strings.Contains(sealed, "-----BEGIN PGP") {
		t.Fatal("the sealed key holds its armor")
	}
	now := openpgptest.RSACreated.Add(time.Hour)
	k, err := openKey(r, id, sealed, now)
	if err != nil || k.Fingerprint != openpgptest.RSAFingerprint || k.Bits != 3072 {
		t.Fatalf("open: %v %+v", err, k)
	}
	if _, err := openKey(r, "0192f0c4-7a7e-7b51-9b1e-2f0d6c9e1a21", sealed, now); err == nil {
		t.Error("the key opens for another row")
	}
	if _, err := openKey(ring(t), id, sealed, now); err == nil {
		t.Error("the key opens with another ring")
	}
	if got := SigningKeys.String(); got != "tf_signing_keys.private_key" {
		t.Errorf("the sealed column is %q", got)
	}
}

// TestR_TF_008_AGeneratedKeyIsECDSAOnP256: the key of a new repository, as the row, the audit event and the seal get it (Q-TF-9). One
// key generated, milliseconds.
func TestR_TF_008_AGeneratedKeyIsECDSAOnP256(t *testing.T) {
	now := time.Now().UTC().Truncate(time.Second)
	k, err := newKeyMaterial("infra/tf-local", now)
	if err != nil {
		t.Fatal(err)
	}
	if name := algorithmName(k.algorithm, k.bits); name != "ecdsa-p256" || k.algorithm != openpgp.AlgorithmECDSA || !k.created.Equal(now.Add(-time.Hour)) {
		t.Fatalf("the key is %s, created %s; want ecdsa-p256, an hour before %s", name, k.created, now)
	}
	r := ring(t)
	const id = "0192f0c4-7a7e-7b51-9b1e-2f0d6c9e1a20"
	sealed, err := sealKey(r, id, k.secret)
	if err != nil {
		t.Fatal(err)
	}
	if opened, err := openKey(r, id, sealed, now); err != nil || opened.Fingerprint != k.fingerprint || opened.Bits != k.bits {
		t.Fatalf("open: %v %+v", err, opened)
	}
}

// TestR_TF_021_AnImportTakesWhatEveryClientReads: an ECDSA and an RSA key are taken as they are, an Ed25519 key, which Terraform up to
// 1.5 cannot read, is 422 terraform_key_unsupported (Q-TF-58). The keys of internal/openpgp/openpgptest and two generated ones,
// milliseconds.
func TestR_TF_021_AnImportTakesWhatEveryClientReads(t *testing.T) {
	now := time.Now()
	ecdsa, _, _, err := openpgp.GenerateECDSA("release", now.Add(-time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	eddsa, _, _, err := openpgp.Generate("release", now.Add(-time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	for want, armored := range map[string][]byte{"ecdsa-p256": ecdsa, "rsa3072": openpgptest.RSASecretArmored(t)} {
		k, err := readImport(NewKey{Armored: armored}, now)
		if err != nil || algorithmName(k.algorithm, k.bits) != want {
			t.Errorf("the import of %s: %v, %s", want, err, algorithmName(k.algorithm, k.bits))
		}
	}
	_, err = readImport(NewKey{Armored: eddsa}, now)
	if e, ok := errs.As(err); !ok || e.Code != errs.CodeTerraformKeyUnsupported || !strings.Contains(e.Detail, "ECDSA on P-256") {
		t.Errorf("the import of an Ed25519 key: %v, want %s", err, errs.CodeTerraformKeyUnsupported)
	}
}
