package openpgp

import (
	"crypto/dsa" //nolint:staticcheck // the sizes of an upstream's key are what is tested
	"crypto/rsa"
	"errors"
	"math/big"
	"os"
	"strings"
	"testing"

	"github.com/ProtonMail/go-crypto/openpgp/elgamal"
	"github.com/ProtonMail/go-crypto/openpgp/packet"
)

// The document the detached signatures of testdata/dsa*.sig.asc sign.
const dsaDocument = "Quader test document\n"

func readTestdata(t *testing.T, name string) []byte {
	t.Helper()
	b, err := os.ReadFile("testdata/" + name)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func TestR_DEB_020_ADSAKeyBelow2048BitsVerifiesNothing(t *testing.T) {
	armored, sig := readTestdata(t, "dsa1024.asc"), readTestdata(t, "dsa1024.sig.asc")

	_, err := ParseCertificates(armored, base, Limits{})
	if !errors.Is(err, ErrInvalid) || !errors.Is(err, ErrWeakKey) || !strings.Contains(err.Error(), "has a DSA key below 2048 bits") {
		t.Errorf("saving the certificate: %v, want the refusal that names the key's size", err)
	}
	// A set saved earlier is read without the check of its strength; the key still verifies nothing, and the refusal says why by the key's
	// name.
	certs, err := ParseStoredCertificates(armored, Limits{})
	if err != nil || len(certs) != 1 {
		t.Fatalf("ParseStoredCertificates: %d certificates, %v", len(certs), err)
	}
	signer, err := VerifyDetached([]byte(dsaDocument), sig, certs, base, Limits{})
	want := `the key "` + certs[0].UserID + `" is too weak to trust: it is a DSA key below 2048 bits`
	if ve := (*VerifyError)(nil); !errors.As(err, &ve) || ve.Reason != ReasonWeakKey || ve.Detail != want || certs[0].UserID == "" {
		t.Errorf("the signature verified by %q (%v), want the reason %s and %q", signer, err, ReasonWeakKey, want)
	}
	// Beside a key that is not configured at all the reason stays unknown_key.
	other, err := ParseCertificates(readTestdata(t, "dsa2048.asc"), base, Limits{})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := VerifyDetached([]byte(dsaDocument), sig, other, base, Limits{}); Reason(err) != ReasonUnknownKey {
		t.Errorf("a set without the key: %v, want %s", err, ReasonUnknownKey)
	}
}

func TestR_TF_016_ADSAKeyOf2048BitsVerifies(t *testing.T) {
	certs, err := ParseCertificates(readTestdata(t, "dsa2048.asc"), base, Limits{})
	if err != nil || len(certs) != 1 {
		t.Fatalf("ParseCertificates: %d certificates, %v", len(certs), err)
	}
	signer, err := VerifyDetached([]byte(dsaDocument), readTestdata(t, "dsa2048.sig.asc"), certs, base, Limits{})
	if err != nil || signer != certs[0].Fingerprint {
		t.Errorf("VerifyDetached: %q, %v", signer, err)
	}
}

func TestR_DEB_020_TheFloorOfAnUpstreamsSigningKey(t *testing.T) {
	// number is the least number of that many bits: only the sizes are judged, no key here signs.
	number := func(bits uint) *big.Int { return new(big.Int).Lsh(big.NewInt(1), bits-1) }
	rsaKey := func(bits uint) *packet.PublicKey {
		return packet.NewRSAPublicKey(base, &rsa.PublicKey{N: number(bits), E: 65537})
	}
	dsaKey := func(p, q uint) *packet.PublicKey {
		return packet.NewDSAPublicKey(base, &dsa.PublicKey{Parameters: dsa.Parameters{P: number(p), Q: number(q), G: big.NewInt(2)}, Y: big.NewInt(3)})
	}
	for name, tc := range map[string]struct {
		key  *packet.PublicKey
		want string
	}{
		"RSA 1024":       {rsaKey(1024), "an RSA key below 2048 bits"},
		"RSA 2047":       {rsaKey(2047), "an RSA key below 2048 bits"},
		"RSA 2048":       {rsaKey(2048), ""},
		"DSA 1024/160":   {dsaKey(1024, 160), "a DSA key below 2048 bits"},
		"DSA 2048/160":   {dsaKey(2048, 160), "a DSA key with a subgroup below 224 bits"},
		"DSA 2048/224":   {dsaKey(2048, 224), ""},
		"DSA 3072/256":   {dsaKey(3072, 256), ""},
		"ElGamal":        {packet.NewElGamalPublicKey(base, &elgamal.PublicKey{P: number(4096), G: big.NewInt(2), Y: big.NewInt(3)}), "an ElGamal key for signing"},
		"EdDSA (legacy)": {newEntity(t, "eddsa", base, nil).PrimaryKey, ""},
	} {
		if got := tooWeak(tc.key); got != tc.want {
			t.Errorf("%s: %q, want %q", name, got, tc.want)
		}
	}
}
