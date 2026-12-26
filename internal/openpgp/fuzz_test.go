package openpgp

import (
	"bytes"
	"os"
	"testing"
	"time"

	"github.com/ProtonMail/go-crypto/openpgp/armor"
	"github.com/ProtonMail/go-crypto/openpgp/packet"
)

// armoredDebianKeyring is the archive keyring of debian:13 (package debian-archive-keyring 2025.1, whose keys "don't fall under
// any copyright", see testdata/README.md) in the armored form an operator pastes into deb.upstreamKeys.
func armoredDebianKeyring(tb testing.TB) []byte {
	tb.Helper()
	raw, err := os.ReadFile("testdata/debian-archive-keyring.pgp")
	if err != nil {
		tb.Fatal(err)
	}
	var buf bytes.Buffer
	w, err := armor.Encode(&buf, "PGP PUBLIC KEY BLOCK", nil)
	if err != nil {
		tb.Fatal(err)
	}
	if _, err := w.Write(raw); err != nil {
		tb.Fatal(err)
	}
	if err := w.Close(); err != nil {
		tb.Fatal(err)
	}
	return buf.Bytes()
}

func seedKeys(f *testing.F) (secret, public []byte) {
	f.Helper()
	secret, public, _, err := Generate("quader p/r", base.Add(-time.Hour))
	if err != nil {
		f.Fatal(err)
	}
	return secret, public
}

func FuzzParseCertificates(f *testing.F) {
	_, public := seedKeys(f)
	f.Add(public)
	f.Add(append([]byte("pub   vendor\n"), public...))
	f.Add([]byte("-----BEGIN PGP PUBLIC KEY BLOCK-----\n\n=\n-----END PGP PUBLIC KEY BLOCK-----\n"))
	f.Fuzz(func(t *testing.T, in []byte) {
		certs, err := ParseCertificates(in, base, Limits{})
		if err == nil && len(certs) == 0 {
			t.Fatal("success with no certificate")
		}
		// What is taken as a remote's keys reads again from the stored text, whatever stands around the blocks (Q-RPM-1870).
		if keys, err := ParseArchiveKeys(in, base, Limits{}, KeyPolicy{}); err == nil {
			if stored, err := ParseStoredArchiveKeys(in, Limits{}, KeyPolicy{}); err != nil || len(keys) == 0 || len(stored) != len(keys) {
				t.Fatalf("%d keys taken, %d read again: %v", len(keys), len(stored), err)
			}
		}
	})
}

func FuzzParseSecret(f *testing.F) {
	secret, _ := seedKeys(f)
	f.Add(secret)
	f.Fuzz(func(t *testing.T, in []byte) {
		if k, err := ParseSecret(in, []byte("pw"), base, Limits{}); err == nil && k == nil {
			t.Fatal("success with no key")
		}
	})
}

func FuzzVerifyClear(f *testing.F) {
	secret, public, _, err := Generate("quader p/r", base.Add(-time.Hour))
	if err != nil {
		f.Fatal(err)
	}
	k, err := ParseSecret(secret, nil, base, Limits{})
	if err != nil {
		f.Fatal(err)
	}
	certs, err := ParseCertificates(public, base, Limits{})
	if err != nil {
		f.Fatal(err)
	}
	signed, err := ClearSign([]byte(release), []*Key{k}, base.Add(-time.Minute))
	if err != nil {
		f.Fatal(err)
	}
	detached, err := DetachSign([]byte(release), []*Key{k}, base.Add(-time.Minute))
	if err != nil {
		f.Fatal(err)
	}
	f.Add(signed, detached)
	f.Add(signed, v3Seed())
	f.Fuzz(func(t *testing.T, msg, sig []byte) {
		_, _, _ = VerifyClear(msg, certs, base, Limits{})
		_, _ = VerifyDetached([]byte(release), sig, certs, base, Limits{})
	})
}

// v3Seed is a version 3 signature packet of RSA over SHA-512 as openSUSE's signer frames one (formats/rpm.md Q-RPM-89): the old packet
// header with two length octets, the fixed part and an MPI of 4096 bits. Its value is no signature of anything, which a seed of the
// reader needs not be.
func v3Seed() []byte {
	body := []byte{3, 5, 0, 0x6a, 0x23, 0x20, 0x0c, 0x35, 0xa2, 0xf8, 0x6e, 0x29, 0xb7, 0x00, 0xa4, 1, 10, 0x1c, 0x6b, 0x10, 0x00}
	body = append(body, bytes.Repeat([]byte{0xc9}, 512)...)
	return append([]byte{0x89, byte(len(body) >> 8), byte(len(body))}, body...)
}

// FuzzReadSignature holds the reader of one signature packet: whatever the bytes, it answers a signature of version 3, 4 or 6 or an
// error, and a version 3 one is a document's RSA signature with its trailer and its issuer key ID.
func FuzzReadSignature(f *testing.F) {
	secret, _ := seedKeys(f)
	k, err := ParseSecret(secret, nil, base, Limits{})
	if err != nil {
		f.Fatal(err)
	}
	detached, err := DetachSign([]byte(release), []*Key{k}, base.Add(-time.Minute))
	if err != nil {
		f.Fatal(err)
	}
	v4, err := armorDecode(bytes.TrimSpace(detached), typeSignature, 1<<20)
	if err != nil {
		f.Fatal(err)
	}
	f.Add(v4)
	f.Add(v3Seed())
	f.Fuzz(func(t *testing.T, in []byte) {
		sig, err := ReadSignature(in)
		if err != nil {
			return
		}
		switch sig.Version {
		case 4, 6:
		case 3:
			if len(sig.HashSuffix) != 5 || sig.IssuerKeyId == nil || sig.RSASignature == nil || sig.PubKeyAlgo != packet.PubKeyAlgoRSA ||
				(sig.SigType != packet.SigTypeBinary && sig.SigType != packet.SigTypeText) {
				t.Fatalf("a version 3 signature read as %+v", sig)
			}
		default:
			t.Fatalf("a signature of version %d", sig.Version)
		}
	})
}
