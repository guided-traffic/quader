package openpgp_test

import (
	"bytes"
	"crypto"
	"errors"
	"fmt"
	"io"
	"strings"
	"testing"
	"time"

	pgp "github.com/ProtonMail/go-crypto/openpgp"
	"github.com/ProtonMail/go-crypto/openpgp/packet"

	"github.com/guided-traffic/quader/internal/openpgp"
	"github.com/guided-traffic/quader/internal/openpgp/openpgptest"
)

// The key of a new Terraform repository: read back by the library of Terraform 1.6 and later, opened as the store opens it, and its
// signature checked, also over altered bytes. Milliseconds.
func TestR_TF_008_AGeneratedKeyIsAVersion4ECDSASigningKeyWithoutExpiry(t *testing.T) {
	const uid = "Quader infra/tf-local"
	created := time.Now().Add(-time.Hour).UTC().Truncate(time.Second)
	secret, public, fp, err := openpgp.GenerateECDSA(uid, created)
	if err != nil {
		t.Fatal(err)
	}
	for name, armored := range map[string][]byte{"secret": secret, "public": public} {
		ents, err := pgp.ReadArmoredKeyRing(bytes.NewReader(armored))
		if err != nil || len(ents) != 1 {
			t.Fatalf("%s: read back: %v, %d entities", name, err, len(ents))
		}
		e := ents[0]
		pk := e.PrimaryKey
		curve, _ := pk.Curve()
		if pk.PubKeyAlgo != packet.PubKeyAlgoECDSA || curve != packet.CurveNistP256 || pk.Version != 4 || !pk.CreationTime.Equal(created) {
			t.Errorf("%s: algorithm %d, curve %s, version %d, created %s; want ECDSA, P-256, 4, %s", name, pk.PubKeyAlgo, curve, pk.Version, pk.CreationTime, created)
		}
		if len(e.Subkeys) != 0 {
			t.Errorf("%s: %d subkeys, want none", name, len(e.Subkeys))
		}
		id := e.Identities[uid]
		if len(e.Identities) != 1 || id == nil {
			t.Fatalf("%s: identities %v, want only %q", name, e.Identities, uid)
		}
		if self := id.SelfSignature; !self.FlagsValid || !self.FlagSign || (self.KeyLifetimeSecs != nil && *self.KeyLifetimeSecs != 0) {
			t.Errorf("%s: the self-signature does not make a signing key without expiry", name)
		}
	}
	if armorType(secret) != "PGP PRIVATE KEY BLOCK" || armorType(public) != "PGP PUBLIC KEY BLOCK" {
		t.Errorf("armor types %q and %q", armorType(secret), armorType(public))
	}
	k, err := openpgp.ParseSecret(secret, nil, time.Now(), openpgp.Limits{Keys: openpgp.ProviderKeys})
	if err != nil {
		t.Fatal(err)
	}
	if k.Fingerprint != fp || k.Algorithm != openpgp.AlgorithmECDSA || k.Bits != openpgp.GeneratedECDSABits || len(fp) != 40 || fp != strings.ToUpper(fp) {
		t.Errorf("the opened key is %s, algorithm %d, %d bits; generated as %s", k.Fingerprint, k.Algorithm, k.Bits, fp)
	}
	certs, err := openpgp.ParseCertificates(public, time.Now(), openpgp.Limits{})
	if err != nil || len(certs) != 1 || certs[0].UserID != uid || certs[0].Bits != openpgp.GeneratedECDSABits {
		t.Fatalf("public key: %v, %d certificates", err, len(certs))
	}
	sig, err := openpgp.DetachSignBinary([]byte("data\n"), []*openpgp.Key{k}, time.Now().Add(-time.Minute))
	if err != nil {
		t.Fatal(err)
	}
	if signer, err := openpgp.VerifyDetached([]byte("data\n"), sig, certs, time.Now(), openpgp.Limits{}); err != nil || signer != fp {
		t.Errorf("a signature of the generated key: signer %q, %v", signer, err)
	}
	if _, err := openpgp.VerifyDetached([]byte("date\n"), sig, certs, time.Now(), openpgp.Limits{}); !errors.Is(err, openpgp.ErrVerify) {
		t.Errorf("the signature over other bytes: %v, want ErrVerify", err)
	}
}

// armorType is the type of an armor block's first line.
func armorType(armored []byte) string {
	line, _, _ := bytes.Cut(armored, []byte("\n"))
	return strings.TrimSuffix(strings.TrimPrefix(string(line), "-----BEGIN "), "-----")
}

const fixtureSums = "1f2c51bdc0d3bbd1f7b5c8dcd30b3b7c0f8a6c8bb2a7f3b44b5c6d7e8f9a0b1c  terraform-provider-inventory_0.3.0_darwin_arm64.zip\n" +
	"9a8b7c6d5e4f30211203f4e5d6c7b8a99a8b7c6d5e4f30211203f4e5d6c7b8a9  terraform-provider-inventory_0.3.0_linux_amd64.zip\n"

func TestR_TF_008_ABinarySignatureOverSHA256SUMSVerifiesWithTheRepositoryKey(t *testing.T) {
	k := openpgptest.RSAKey(t)
	cert := k.Certificate()
	at := time.Now().Add(-time.Minute)
	sig, err := openpgp.DetachSignBinary([]byte(fixtureSums), []*openpgp.Key{k}, at)
	if err != nil {
		t.Fatal(err)
	}
	if len(sig) == 0 || sig[0]&0x80 == 0 || bytes.HasPrefix(sig, []byte("-----")) {
		t.Fatalf("the signature is not a binary packet: % x", sig[:min(len(sig), 8)])
	}
	var sigs []*packet.Signature
	for r := packet.NewReader(bytes.NewReader(sig)); ; {
		p, err := r.Next()
		if errors.Is(err, io.EOF) {
			break
		}
		s, ok := p.(*packet.Signature)
		if err != nil || !ok {
			t.Fatalf("a packet of the signature: %T, %v", p, err)
		}
		sigs = append(sigs, s)
	}
	if len(sigs) != 1 {
		t.Fatalf("%d signature packets, want 1", len(sigs))
	}
	if s := sigs[0]; s.SigType != packet.SigTypeBinary || s.Hash != crypto.SHA512 || s.IssuerKeyId == nil || fmt.Sprintf("%016X", *s.IssuerKeyId) != cert.KeyID() {
		t.Errorf("signature type %d, hash %v; want binary, SHA-512, issued by %s", s.SigType, s.Hash, cert.KeyID())
	}
	// The check of internal/openpgp, and the call Terraform 1.6 and later and OpenTofu make (package_authentication.go): the armored
	// keys of the download answer as a key ring, CheckDetachedSignature over the bytes of SHA256SUMS.
	if signer, err := openpgp.VerifyDetached([]byte(fixtureSums), sig, []openpgp.Certificate{cert}, time.Now(), openpgp.Limits{}); err != nil || signer != openpgptest.RSAFingerprint {
		t.Errorf("VerifyDetached: signer %q, %v", signer, err)
	}
	ring, err := pgp.ReadArmoredKeyRing(bytes.NewReader(openpgp.ArmorCertificates(cert)))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := pgp.CheckDetachedSignature(ring, strings.NewReader(fixtureSums), bytes.NewReader(sig), nil); err != nil {
		t.Errorf("the clients' check refuses the signature: %v", err)
	}
	altered := strings.Replace(fixtureSums, "1f2c", "1f2d", 1)
	if _, err := openpgp.VerifyDetached([]byte(altered), sig, []openpgp.Certificate{cert}, time.Now(), openpgp.Limits{}); !errors.Is(err, openpgp.ErrVerify) {
		t.Errorf("VerifyDetached of altered sums: %v, want ErrVerify", err)
	}
	if _, err := pgp.CheckDetachedSignature(ring, strings.NewReader(altered), bytes.NewReader(sig), nil); err == nil {
		t.Error("the clients' check accepts a signature over other sums")
	}
}

func TestR_TF_007_TheKeyIDIsTheLastSixteenDigitsOfTheFingerprint(t *testing.T) {
	c := openpgptest.RSAKey(t).Certificate()
	if got, want := c.KeyID(), openpgptest.RSAFingerprint[24:]; got != want {
		t.Errorf("KeyID = %q, want %q", got, want)
	}
	if got := (openpgp.Certificate{}).KeyID(); got != "" {
		t.Errorf("the zero certificate's KeyID = %q, want empty", got)
	}
}
