package openpgp_test

import (
	"bytes"
	"crypto"
	"crypto/rsa"
	"encoding/binary"
	"errors"
	"math/big"
	"strings"
	"testing"
	"time"

	pgp "github.com/ProtonMail/go-crypto/openpgp"
	"github.com/ProtonMail/go-crypto/openpgp/armor"
	pgperrors "github.com/ProtonMail/go-crypto/openpgp/errors"
	"github.com/ProtonMail/go-crypto/openpgp/packet"

	"github.com/guided-traffic/quader/internal/openpgp"
	"github.com/guided-traffic/quader/internal/openpgp/openpgptest"
)

// TestR_RPM_017_AVersion3SignatureVerifiesUnderTheRulesOfVersion4: a version 3 signature packet (RFC 4880, section 5.2.2), as openSUSE
// signs repomd.xml with, verifies with a version 4 RSA key of the certificates under the rules of a version 4 one (formats/rpm.md
// R-RPM-017, Q-RPM-89): the issuer key ID names the key, the hash is SHA-256 or stronger, the key's validity and the time are checked,
// the hash prefix is compared before the RSA check; MD5, another algorithm than RSA, another type than a document's and a malformed
// packet are not read, and a version 3 key never verifies. Unit, milliseconds, packets of half a KiB the test signs with the RSA 3072
// fixture key.
func TestR_RPM_017_AVersion3SignatureVerifiesUnderTheRulesOfVersion4(t *testing.T) {
	data := []byte("<repomd/>\n")
	created := openpgptest.RSACreated
	at, now := created.Add(time.Hour), created.Add(2*time.Hour)
	certs, err := openpgp.ParseCertificates(openpgptest.RSAPublicArmored(t), now, openpgp.Limits{})
	if err != nil {
		t.Fatal(err)
	}
	good := openpgptest.SignV3(t, data, packet.SigTypeBinary, crypto.SHA512, at)
	verify := func(sig []byte) (string, error) {
		return openpgp.VerifyDetached(data, armored(t, sig), certs, now, openpgp.Limits{})
	}

	t.Run("R-RPM-017 a binary signature of the key verifies, armored and binary", func(t *testing.T) {
		if signer, err := verify(good); err != nil || signer != openpgptest.RSAFingerprint {
			t.Fatalf("armored: %q, %v", signer, err)
		}
		if signer, err := openpgp.VerifyDetached(data, good, certs, now, openpgp.Limits{}); err != nil || signer != openpgptest.RSAFingerprint {
			t.Fatalf("binary: %q, %v", signer, err)
		}
		if _, err := openpgp.VerifyDetached(append(bytes.Clone(data), 'x'), good, certs, now, openpgp.Limits{}); openpgp.Reason(err) != openpgp.ReasonBadSignature {
			t.Errorf("changed data: %v", err)
		}
		sig, err := openpgp.ReadSignature(good)
		if err != nil || sig.Version != 3 || !sig.CreationTime.Equal(at) || sig.Hash != crypto.SHA512 || *sig.IssuerKeyId != keyID(good) {
			t.Fatalf("ReadSignature: %+v, %v", sig, err)
		}
	})

	t.Run("R-RPM-017 a text signature verifies over the cleartext's canonical line endings", func(t *testing.T) {
		text := "Origin: quader\nSuite: stable\n"
		sig := openpgptest.SignV3(t, []byte(strings.TrimSuffix(text, "\n")), packet.SigTypeText, crypto.SHA256, at)
		msg := "-----BEGIN PGP SIGNED MESSAGE-----\nHash: SHA256\n\n" + text + string(armored(t, sig))
		got, signer, err := openpgp.VerifyClear([]byte(msg), certs, now, openpgp.Limits{})
		if err != nil || signer != openpgptest.RSAFingerprint || string(got) != strings.TrimSuffix(text, "\n") {
			t.Fatalf("VerifyClear = %q, %q, %v", got, signer, err)
		}
		if _, err := openpgp.VerifyDetached(data, sig, certs, now, openpgp.Limits{}); openpgp.Reason(err) != openpgp.ReasonBadSignature {
			t.Errorf("a text signature where a binary one is expected: %v", err)
		}
	})

	t.Run("R-RPM-017 the issuer key ID decides which key verifies", func(t *testing.T) {
		other := bytes.Clone(good)
		other[openpgptest.V3KeyID] ^= 1
		if _, err := verify(other); openpgp.Reason(err) != openpgp.ReasonUnknownKey {
			t.Errorf("another issuer: %v", err)
		}
	})

	t.Run("R-RPM-017 a wrong hash prefix fails before the RSA check", func(t *testing.T) {
		bad := bytes.Clone(good)
		bad[openpgptest.V3HashTag] ^= 0xff
		if _, err := verify(bad); openpgp.Reason(err) != openpgp.ReasonBadSignature {
			t.Errorf("VerifyDetached: %v", err)
		}
		sig, err := openpgp.ReadSignature(bad)
		if err != nil {
			t.Fatal(err)
		}
		_, pub := openpgptest.RSAPrivate(t)
		if err := openpgp.VerifyDigest(pub, sig, digestOf(sig, data)); !errors.Is(err, openpgp.ErrHashTag) {
			t.Errorf("VerifyDigest = %v, want ErrHashTag", err)
		}
	})

	t.Run("R-RPM-017 the hash policy is version 4's", func(t *testing.T) {
		if _, err := verify(openpgptest.SignV3(t, data, packet.SigTypeBinary, crypto.SHA1, at)); openpgp.Reason(err) != openpgp.ReasonWeakHash {
			t.Errorf("SHA-1: %v", err)
		}
		md5 := bytes.Clone(good)
		md5[openpgptest.V3Hash] = 1
		if _, err := verify(md5); openpgp.Reason(err) != openpgp.ReasonNoSignature || !strings.Contains(err.Error(), "hash function 1") {
			t.Errorf("MD5: %v", err)
		}
	})

	t.Run("R-RPM-017 only RSA and only a document's signature are read", func(t *testing.T) {
		dsa := bytes.Clone(good)
		dsa[openpgptest.V3Algorithm] = 17
		if _, err := verify(dsa); openpgp.Reason(err) != openpgp.ReasonNoSignature || !strings.Contains(err.Error(), "only RSA is read") {
			t.Errorf("DSA: %v", err)
		}
		cert := bytes.Clone(good)
		cert[openpgptest.V3Type] = 0x13
		if _, err := verify(cert); openpgp.Reason(err) != openpgp.ReasonNoSignature || !strings.Contains(err.Error(), "type 0x13") {
			t.Errorf("a certification: %v", err)
		}
		// Beside a packet it does not read, a signature it reads still decides.
		if signer, err := openpgp.VerifyDetached(data, append(dsa, good...), certs, now, openpgp.Limits{}); err != nil || signer == "" {
			t.Errorf("with an unread packet first: %q, %v", signer, err)
		}
	})

	t.Run("R-RPM-017 a malformed packet is malformed", func(t *testing.T) {
		long := bytes.Clone(good)
		long[openpgptest.V3HashedLength] = 7
		short := bytes.Clone(good[:len(good)-1])
		binary.BigEndian.PutUint16(short[1:], uint16(len(short)-3)) //nolint:gosec // half a KiB
		for name, sig := range map[string][]byte{"hashed length 7": long, "an MPI shorter than its bit count": short} {
			if _, err := verify(sig); openpgp.Reason(err) != openpgp.ReasonMalformed {
				t.Errorf("%s: %v", name, err)
			}
		}
	})

	t.Run("R-RPM-017 the key's validity and the time are judged as for version 4", func(t *testing.T) {
		before := openpgptest.SignV3(t, data, packet.SigTypeBinary, crypto.SHA512, created.Add(-time.Hour))
		if _, err := verify(before); openpgp.Reason(err) != openpgp.ReasonKeyInvalid {
			t.Errorf("a signature before the key's creation: %v", err)
		}
		future := openpgptest.SignV3(t, data, packet.SigTypeBinary, crypto.SHA512, now.Add(time.Hour))
		if _, err := verify(future); openpgp.Reason(err) != openpgp.ReasonFuture {
			t.Errorf("a signature an hour after now: %v", err)
		}
	})

	t.Run("R-RPM-017 a version 3 signature names a version 4 key only", func(t *testing.T) {
		priv, pub := openpgptest.RSAPrivate(t)
		v6 := packet.NewRSAPublicKey(created, &priv.PublicKey)
		if err := v6.UpgradeToV6(); err != nil {
			t.Fatal(err)
		}
		sig, err := openpgp.ReadSignature(openpgptest.SignV3With(t, priv, v6.KeyId, data, packet.SigTypeBinary, crypto.SHA512, at))
		if err != nil {
			t.Fatal(err)
		}
		if openpgp.Issued(sig, v6) || openpgp.VerifyDigest(v6, sig, digestOf(sig, data)) == nil {
			t.Error("a version 6 key with the signature's key ID verifies a version 3 signature")
		}
		v4, err := openpgp.ReadSignature(good)
		if err != nil || !openpgp.Issued(v4, pub) || openpgp.VerifyDigest(pub, v4, digestOf(v4, data)) != nil {
			t.Errorf("the version 4 key of the same RSA key: %v", err)
		}
	})

	t.Run("R-RPM-017 a version 3 key does not read as a certificate", func(t *testing.T) {
		_, pub := openpgptest.RSAPrivate(t)
		key := v3PublicKey(t, pub)
		var unsupported pgperrors.UnsupportedError
		if _, err := packet.Read(bytes.NewReader(key)); !errors.As(err, &unsupported) {
			t.Errorf("the module reads a version 3 key packet: %v", err)
		}
		if _, err := openpgp.ParseCertificates(armoredKey(t, key), now, openpgp.Limits{}); !errors.Is(err, openpgp.ErrInvalid) {
			t.Errorf("a version 3 key: %v", err)
		}
	})
}

// armored wraps signature packets in an armored signature block.
func armored(t *testing.T, packets []byte) []byte {
	t.Helper()
	var buf bytes.Buffer
	w, err := armor.Encode(&buf, "PGP SIGNATURE", nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := w.Write(packets); err != nil {
		t.Fatal(err)
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	return append(buf.Bytes(), '\n')
}

func armoredKey(t *testing.T, packets []byte) []byte {
	t.Helper()
	var buf bytes.Buffer
	w, err := armor.Encode(&buf, pgp.PublicKeyType, nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := w.Write(packets); err != nil {
		t.Fatal(err)
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	return append(buf.Bytes(), '\n')
}

// keyID is the issuer key ID of a version 3 packet SignV3 wrote.
func keyID(pkt []byte) uint64 {
	return binary.BigEndian.Uint64(pkt[openpgptest.V3KeyID:])
}

// digestOf is the hash of data and the packet's trailer.
func digestOf(sig *packet.Signature, data []byte) []byte {
	h := sig.Hash.New()
	h.Write(data)
	h.Write(sig.HashSuffix)
	return h.Sum(nil)
}

// v3PublicKey is a version 3 public-key packet (RFC 4880, section 5.5.2) of the fixture's RSA key with a user ID: the form the module
// refuses to read.
func v3PublicKey(t *testing.T, pub *packet.PublicKey) []byte {
	t.Helper()
	key, ok := pub.PublicKey.(*rsa.PublicKey)
	if !ok {
		t.Fatal("the fixture key is no RSA key")
	}
	body := []byte{3}
	body = binary.BigEndian.AppendUint32(body, uint32(openpgptest.RSACreated.Unix())) //nolint:gosec // 2026
	body = append(body, 0, 0, byte(packet.PubKeyAlgoRSA))
	for _, v := range []*big.Int{key.N, big.NewInt(int64(key.E))} {
		body = binary.BigEndian.AppendUint16(body, uint16(v.BitLen())) //nolint:gosec // an RSA key's size
		body = append(body, v.Bytes()...)
	}
	pkt := binary.BigEndian.AppendUint16([]byte{0x99}, uint16(len(body))) //nolint:gosec // under a KiB
	pkt = append(pkt, body...)
	uid := "Quader infra/v3"
	pkt = append(pkt, 0xb4, byte(len(uid)))
	return append(pkt, uid...)
}
