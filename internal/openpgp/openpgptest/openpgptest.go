// Package openpgptest holds the RSA 3072 key of the tests that sign as a Terraform repository does (formats/terraform.md R-TF-008).
// It was made once by openpgp.GenerateRSA with the user ID "Quader infra/tf-local", created 2026-12-10T00:00:00Z, so that no test
// but the generator's own spends a second making an RSA key. It signs nothing outside tests.
package openpgptest

import (
	"embed"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/openpgp"
)

//go:embed testdata/rsa-3072.asc testdata/rsa-3072.pub.asc
var fixtures embed.FS

// RSAFingerprint is the fingerprint of the fixture key.
const RSAFingerprint = "724D41837E65435A79362A028A8662EDBF94A643"

// RSACreated is the creation time of the fixture key: a signature is made no earlier than a second after it.
var RSACreated = time.Date(2026, 12, 10, 0, 0, 0, 0, time.UTC)

// RSASecretArmored is the fixture's unprotected armored secret key, the form GenerateRSA returns for its caller to seal.
func RSASecretArmored(t testing.TB) []byte { return read(t, "testdata/rsa-3072.asc") }

// RSAPublicArmored is the fixture's armored public key as GenerateRSA returns it.
func RSAPublicArmored(t testing.TB) []byte { return read(t, "testdata/rsa-3072.pub.asc") }

// RSAKey opens the fixture key.
func RSAKey(t testing.TB) *openpgp.Key {
	t.Helper()
	k, err := openpgp.ParseSecret(RSASecretArmored(t), nil, RSACreated.Add(time.Hour), openpgp.Limits{})
	if err != nil {
		t.Fatalf("openpgptest: the fixture key does not open: %v", err)
	}
	return k
}

// RSASecret and RSAPublic are the fixture's armored keys for a test double that has no testing.TB (a data port's in-memory twin).
func RSASecret() ([]byte, error) { return fixtures.ReadFile("testdata/rsa-3072.asc") }

// RSAPublic is the fixture's armored public key.
func RSAPublic() ([]byte, error) { return fixtures.ReadFile("testdata/rsa-3072.pub.asc") }

func read(t testing.TB, name string) []byte {
	t.Helper()
	b, err := fixtures.ReadFile(name)
	if err != nil {
		t.Fatalf("openpgptest: %v", err)
	}
	return b
}
