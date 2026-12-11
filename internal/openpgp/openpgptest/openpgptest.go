// Package openpgptest holds the two RSA 3072 keys of the tests that sign as a Terraform repository does (formats/terraform.md R-TF-008):
// the primary key and the next key of a rotation (R-TF-021). Each was made once by openpgp.GenerateRSA with the user ID
// "Quader infra/tf-local", created 2026-12-10T00:00:00Z, so that no test but the generator's own spends a second making an RSA key.
// They sign nothing outside tests.
package openpgptest

import (
	"embed"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/openpgp"
)

//go:embed testdata/rsa-3072.asc testdata/rsa-3072.pub.asc testdata/rsa-3072-next.asc testdata/rsa-3072-next.pub.asc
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

// NextFingerprint is the fingerprint of the second fixture key, the next key of a rotation; it was created at RSACreated as well.
const NextFingerprint = "A5500B73C5BFCB01FEC496F0F31B10CF819D2DA4"

// NextSecretArmored is the second fixture's unprotected armored secret key: what an import of a next key sends.
func NextSecretArmored(t testing.TB) []byte { return read(t, "testdata/rsa-3072-next.asc") }

// NextKey opens the second fixture key.
func NextKey(t testing.TB) *openpgp.Key {
	t.Helper()
	k, err := openpgp.ParseSecret(NextSecretArmored(t), nil, RSACreated.Add(time.Hour), openpgp.Limits{})
	if err != nil {
		t.Fatalf("openpgptest: the second fixture key does not open: %v", err)
	}
	return k
}

// NextSecret and NextPublic are the second fixture's armored keys for a test double that has no testing.TB.
func NextSecret() ([]byte, error) { return fixtures.ReadFile("testdata/rsa-3072-next.asc") }

// NextPublic is the second fixture's armored public key.
func NextPublic() ([]byte, error) { return fixtures.ReadFile("testdata/rsa-3072-next.pub.asc") }

func read(t testing.TB, name string) []byte {
	t.Helper()
	b, err := fixtures.ReadFile(name)
	if err != nil {
		t.Fatalf("openpgptest: %v", err)
	}
	return b
}
