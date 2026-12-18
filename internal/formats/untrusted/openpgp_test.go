package untrusted_test

import (
	"crypto"
	"encoding/hex"
	"strings"
	"testing"
	"time"

	"github.com/ProtonMail/go-crypto/openpgp/packet"

	"github.com/guided-traffic/quader/internal/formats/untrusted"
	"github.com/guided-traffic/quader/internal/openpgp"
	"github.com/guided-traffic/quader/internal/openpgp/openpgptest"
)

// signDetached signs data with a key made by the test (Ed25519, milliseconds) and returns the armored signature and the key's
// fingerprint.
func signDetached(t *testing.T, data []byte) ([]byte, string) {
	t.Helper()
	secret, _, fp, err := openpgp.Generate("Release key", time.Now().Add(-time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	key, err := openpgp.ParseSecret(secret, nil, time.Now(), openpgp.Limits{})
	if err != nil {
		t.Fatal(err)
	}
	sig, err := openpgp.DetachSign(data, []*openpgp.Key{key}, time.Now().Add(-time.Minute))
	if err != nil {
		t.Fatal(err)
	}
	return sig, fp
}

// TestR_SIG_031_APostedSignatureIsReadWithoutAKey: the facts of a detached signature (its issuer fingerprint, the prefix of the hash it
// signs) are read from the packet alone, and the prefix tells a signature of MANIFEST.json from one of other content. Unit,
// milliseconds, a key made by the test.
func TestR_SIG_031_APostedSignatureIsReadWithoutAKey(t *testing.T) {
	manifest := []byte(`{"collection_info":{"namespace":"acme","name":"tools","version":"1.0.0"}}`)
	sig, fp := signDetached(t, manifest)
	facts, err := untrusted.OpenPGPSignatureFacts(sig)
	if err != nil {
		t.Fatal(err)
	}
	if len(facts) != 1 {
		t.Fatalf("%d signatures, want 1", len(facts))
	}
	f := facts[0]
	if f.Version != 4 || f.SigType != 0 {
		t.Errorf("version %d type %d, want a version 4 signature of a binary document", f.Version, f.SigType)
	}
	if got := hex.EncodeToString(f.Fingerprint); !strings.EqualFold(got, strings.ReplaceAll(fp, " ", "")) {
		t.Errorf("fingerprint %s, want %s", got, fp)
	}
	if checked, ok := f.MatchesHashPrefix(manifest); !checked || !ok {
		t.Errorf("the prefix of the signed content: checked %t, matches %t", checked, ok)
	}
	if checked, ok := f.MatchesHashPrefix([]byte(`{"collection_info":{"namespace":"evil"}}`)); checked && ok {
		t.Error("the prefix matches other content")
	}
	for _, bad := range [][]byte{nil, []byte("not a signature"), []byte("-----BEGIN PGP SIGNATURE-----\n\nAAAA\n-----END PGP SIGNATURE-----\n")} {
		if _, err := untrusted.OpenPGPSignatureFacts(bad); err == nil {
			t.Errorf("%q is read as a signature", bad)
		}
	}
}

// TestR_SIG_031_AVersion3SignatureIsReadWithoutAKey: a version 3 packet, which carries no fingerprint, is read for its key ID, the last
// 16 digits of the fingerprint of the key that made it, its type, hash algorithm and hash prefix; the prefix is not judged, for the
// hash of a version 3 packet has no version 4 trailer (Q-RPM-90). A version 3 packet shorter than its fixed fields is refused. Unit,
// milliseconds, a packet of half a kilobyte signed with the RSA fixture key.
func TestR_SIG_031_AVersion3SignatureIsReadWithoutAKey(t *testing.T) {
	data := []byte("<repomd/>")
	sig := openpgptest.SignV3(t, data, packet.SigTypeText, crypto.SHA512, openpgptest.RSACreated.Add(time.Hour))
	facts, err := untrusted.OpenPGPSignatureFacts(sig)
	if err != nil || len(facts) != 1 {
		t.Fatalf("%d signatures, %v", len(facts), err)
	}
	f := facts[0]
	if f.Version != 3 || f.SigType != 1 || f.HashAlgo != 10 || len(f.Fingerprint) != 0 || f.Left16 != [2]byte(sig[openpgptest.V3HashTag:]) {
		t.Errorf("the facts are %+v", f)
	}
	if got := strings.ToUpper(hex.EncodeToString(f.KeyID)); got != openpgptest.RSAFingerprint[24:] {
		t.Errorf("key ID %s, want %s", got, openpgptest.RSAFingerprint[24:])
	}
	if checked, _ := f.MatchesHashPrefix(data); checked {
		t.Error("the prefix of a version 3 packet is judged")
	}
	short := append([]byte{0x88, 18}, sig[3:21]...) // version to the first octet of the hash prefix
	if _, err := untrusted.OpenPGPSignatureFacts(short); err == nil {
		t.Error("a version 3 packet without its hash prefix is read")
	}
}

// TestR_SIG_031_AVersion4SignatureWithoutAFingerprintIsReadForItsKeyID: a version 4 packet that names its key by the issuer key ID
// subpacket alone, as a signer of RFC 4880 writes it, is read for that key ID, the last 16 digits of the key's fingerprint, and its hash
// prefix is judged as any version 4 packet's (Q-RPM-90). Unit, milliseconds, a packet of half a kilobyte the test builds with the RSA
// fixture key.
func TestR_SIG_031_AVersion4SignatureWithoutAFingerprintIsReadForItsKeyID(t *testing.T) {
	data := []byte("<repomd/>")
	sig := openpgptest.SignV4KeyID(t, data, openpgptest.RSACreated.Add(time.Hour))
	facts, err := untrusted.OpenPGPSignatureFacts(openpgptest.ArmorSignature(t, sig))
	if err != nil || len(facts) != 1 {
		t.Fatalf("%d signatures, %v", len(facts), err)
	}
	f := facts[0]
	if f.Version != 4 || f.SigType != 0 || f.HashAlgo != 8 || len(f.Fingerprint) != 0 {
		t.Errorf("the facts are %+v", f)
	}
	if got := strings.ToUpper(hex.EncodeToString(f.KeyID)); got != openpgptest.RSAFingerprint[24:] {
		t.Errorf("key ID %s, want %s", got, openpgptest.RSAFingerprint[24:])
	}
	if checked, ok := f.MatchesHashPrefix(data); !checked || !ok {
		t.Errorf("the prefix of the signed content: checked %t, matches %t", checked, ok)
	}
}
