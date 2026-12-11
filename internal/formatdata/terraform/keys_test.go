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
