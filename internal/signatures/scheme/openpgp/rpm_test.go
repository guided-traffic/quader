package openpgp

import (
	"bytes"
	"crypto"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/ProtonMail/go-crypto/openpgp/packet"

	"github.com/guided-traffic/quader/internal/formats/rpm/keys"
	"github.com/guided-traffic/quader/internal/formats/rpm/rpmfile"
	"github.com/guided-traffic/quader/internal/formats/rpm/rpmtest"
	qopenpgp "github.com/guided-traffic/quader/internal/openpgp"
	"github.com/guided-traffic/quader/internal/openpgp/openpgptest"
	"github.com/guided-traffic/quader/internal/signatures"
	"github.com/guided-traffic/quader/internal/signatures/anchors"
	"github.com/guided-traffic/quader/internal/signatures/scheme"
	"github.com/guided-traffic/quader/internal/signatures/scheme/rawkey/pki/pkitest"
)

// rpmInput is the check of a header signature of an RPM package as the job hands it: the packet as bytes, the package as the subject and
// its header as the content (Q-SIG-510).
func rpmInput(sig, pkg []byte, certs ...anchors.OpenPGPCertificate) scheme.Input {
	blobs := pkitest.NewBlobs()
	d := blobs.Put(pkg)
	return scheme.Input{
		Scheme: signatures.SchemeOpenPGP, Role: signatures.RolePublisher, Raw: sig, ObjectSize: int64(len(sig)), Subject: d, ContentBlob: d,
		ContentLocator: locatorRPMHeader, Blobs: blobs, Keys: scheme.Keys{OpenPGP: certs}, Limits: scheme.DefaultLimits(), ReceivedAt: time.Now(),
	}
}

// signedRPM writes a package of a few hundred bytes whose header k signs, and the signature packet.
func signedRPM(t *testing.T, k *qopenpgp.Key, spec rpmtest.Spec) (pkg, sig []byte) {
	t.Helper()
	pkg = rpmtest.BuildSigned(spec, func(hdr []byte) []rpmtest.Entry {
		var err error
		if sig, err = qopenpgp.DetachSignBinary(hdr, []*qopenpgp.Key{k}, time.Now().Add(-time.Minute)); err != nil {
			t.Fatal(err)
		}
		return []rpmtest.Entry{rpmtest.Bin(268, sig)}
	})
	return pkg, sig
}

// TestR_RPM_030_AHeaderSignatureCoversThePayloadThroughItsDigest: a header signature is valid when the payload is the one the header names
// by its digest; a changed payload is invalid (digest_mismatch) whatever key is known, the committed package of rpmsign included; a
// header that names no payload digest (rpm before 4.14) is unsupported (version_unsupported); a content that is no package is malformed;
// a package above signatures.max_content_size is unsupported (limits_exceeded) and not read (formats/rpm.md R-RPM-030, Q-SIG-510).
// Unit, milliseconds, packages of a few hundred bytes and the committed fixture of 9.4 KB.
func TestR_RPM_030_AHeaderSignatureCoversThePayloadThroughItsDigest(t *testing.T) {
	k, cert := releaseKey(t)
	pkg, sig := signedRPM(t, k, rpmtest.Spec{PayloadDigest: true, Payload: []byte("the payload")})
	wantState(t, run(t, rpmInput(sig, pkg, cert)), signatures.StateValid, "")

	changed := bytes.Clone(pkg)
	changed[len(changed)-1] ^= 1
	wantState(t, run(t, rpmInput(sig, changed, cert)), signatures.StateInvalid, signatures.ReasonDigestMismatch)
	wantState(t, run(t, rpmInput(sig, changed)), signatures.StateInvalid, signatures.ReasonDigestMismatch)

	old, oldSig := signedRPM(t, k, rpmtest.Spec{Payload: []byte("the payload")})
	wantState(t, run(t, rpmInput(oldSig, old, cert)), signatures.StateUnsupported, signatures.ReasonVersionUnsupported)

	wantState(t, run(t, rpmInput(sig, []byte("no rpm package"), cert)), signatures.StateMalformed, signatures.ReasonContentUnreadable)

	big := rpmInput(sig, pkg, cert)
	big.Limits.MaxContentSize = int64(len(pkg)) - 1
	wantState(t, run(t, big), signatures.StateUnsupported, signatures.ReasonLimitsExceeded)

	real, err := os.ReadFile(filepath.Join("..", "..", "..", "formats", "rpm", "testdata", "signed", "quader-hello-1.0-1.noarch.rpm"))
	if err != nil {
		t.Fatal(err)
	}
	sigs, err := rpmfile.ReadSignatures(bytes.NewReader(real))
	if err != nil {
		t.Fatal(err)
	}
	publisher := anchors.OpenPGPCertificate{Armored: rpmKey(t)}
	wantState(t, run(t, rpmInput(sigs.RSA, real, publisher)), signatures.StateValid, "")
	real[len(real)-1] ^= 1
	wantState(t, run(t, rpmInput(sigs.RSA, real, publisher)), signatures.StateInvalid, signatures.ReasonDigestMismatch)
}

// rpmKey reads the public half of the key the committed RPM fixture is signed with.
func rpmKey(t *testing.T) []byte {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("..", "..", "..", "formats", "rpm", "testdata", "signed", "publisher.asc"))
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// TestR_SIG_006_AVersion3SignatureIsReadAsAVersion4One: a version 3 signature packet of a package's header, as CentOS Stream 9 and
// openSUSE sign with, is checked as a version 4 one (R-SIG-006, formats/rpm.md Q-RPM-89): valid with the version 4 RSA key its key ID
// names, its stored digest verifying later with the same answer; a changed payload is digest_mismatch, a key not known no_key, MD5
// weak_algorithm, another algorithm than RSA version_unsupported with the reason; CentOS Stream 9's own packet verifies with CentOS's
// key against its digest. Unit, milliseconds, packages of a few hundred bytes and the 536-byte packet of testdata.
func TestR_SIG_006_AVersion3SignatureIsReadAsAVersion4One(t *testing.T) {
	cert := anchors.OpenPGPCertificate{Armored: openpgptest.RSAPublicArmored(t), Fingerprint: openpgptest.RSAFingerprint}
	at := openpgptest.RSACreated.Add(time.Hour)
	var sig []byte
	pkg := rpmtest.BuildSigned(rpmtest.Spec{PayloadDigest: true, Payload: []byte("the payload")}, func(hdr []byte) []rpmtest.Entry {
		sig = openpgptest.SignV3(t, hdr, packet.SigTypeBinary, crypto.SHA256, at)
		return []rpmtest.Entry{rpmtest.Bin(268, sig)}
	})
	keyID := openpgptest.RSAFingerprint[24:]

	out := run(t, rpmInput(sig, pkg, cert))
	wantState(t, out, signatures.StateValid, "")
	s := signerOf(t, out)
	if s.KeyID != keyID || s.Fingerprint != openpgptest.RSAFingerprint || s.Algorithm != "RSA 3072" || s.HashAlgorithm != "SHA-256" ||
		!out.Result.ClaimedAt.Equal(at) {
		t.Fatalf("signer %+v, claimed %s", s, out.Result.ClaimedAt)
	}
	m, err := VerifyDigest(sig, out.Result.SignedDigest, cert, at.Add(time.Minute), scheme.DefaultLimits())
	if err != nil || !m.Named || !m.Verified || !m.ValidAt || m.Bits != 3072 {
		t.Fatalf("the stored digest with the key: %+v, %v", m, err)
	}

	changed := bytes.Clone(pkg)
	changed[len(changed)-1] ^= 1
	wantState(t, run(t, rpmInput(sig, changed, cert)), signatures.StateInvalid, signatures.ReasonDigestMismatch)
	if s := signerOf(t, run(t, rpmInput(sig, pkg))); s.KeyID != keyID {
		t.Errorf("no key known: the signer names %q, want the key ID %s", s.KeyID, keyID)
	}
	wantState(t, run(t, rpmInput(sig, pkg)), signatures.StateNoKey, "")

	md5 := bytes.Clone(sig)
	md5[openpgptest.V3Hash] = 1
	wantState(t, run(t, rpmInput(md5, pkg, cert)), signatures.StateUnsupported, signatures.ReasonWeakAlgorithm)
	dsa := bytes.Clone(sig)
	dsa[openpgptest.V3Algorithm] = 17
	out = run(t, rpmInput(dsa, pkg, cert))
	wantState(t, out, signatures.StateUnsupported, signatures.ReasonVersionUnsupported)
	if d := signerOf(t, out).Detail; !strings.Contains(d, "only RSA is read") {
		t.Errorf("a DSA packet's detail: %q", d)
	}

	t.Run("R-SIG-006 CentOS Stream 9's packet verifies with CentOS's key", func(t *testing.T) {
		real, err := os.ReadFile(filepath.Join("testdata", "centos-stream-9-zlib-rsaheader.pgp"))
		if err != nil {
			t.Fatal(err)
		}
		digest, err := hex.DecodeString("a428c0d26ad51ff9f081e39e0672497c6ac55880a23101ac3c1eb0faf1b32510")
		if err != nil {
			t.Fatal(err)
		}
		centos := anchors.OpenPGPCertificate{Armored: keys.CentOS()}
		signed := time.Date(2022, 11, 16, 16, 11, 34, 0, time.UTC)
		m, err := VerifyDigest(real, digest, centos, signed.Add(time.Hour), scheme.DefaultLimits())
		if err != nil || !m.Verified || !m.ValidAt || m.Fingerprint != "99DB70FAE1D7CE227FB6488205B555B38483C65D" || m.Bits != 4096 {
			t.Fatalf("%+v, %v", m, err)
		}
		digest[len(digest)-1] ^= 1
		if m, err := VerifyDigest(real, digest, centos, time.Time{}, scheme.DefaultLimits()); err != nil || !m.Named || m.Verified {
			t.Errorf("another digest: %+v, %v", m, err)
		}
	})
}

func signerOf(t *testing.T, out scheme.Output) signatures.Signer {
	t.Helper()
	var s signatures.Signer
	if err := json.Unmarshal(out.Result.Signer, &s); err != nil {
		t.Fatal(err)
	}
	return s
}

// TestR_SIG_017_LeapsPackagesVerifyWithTheOpenSUSEAndSUSEKeys: the header signature of a package of each signer of openSUSE Leap's
// packages verifies against its header's digest with a certificate of the shipped anchor that holds its key, opensuse-keys or suse-keys,
// parsed as the anchor is stored (signatures.md R-SIG-017, Q-SIG-519, Q-SIG-520): valid from its making until the key's expiry, not valid
// a minute after it, and named by no certificate of the other anchor. Unit, milliseconds, five version 3 packets of 280 to 536 bytes read
// from Leap's packages on 2026-12-18 (testdata/README.md).
func TestR_SIG_017_LeapsPackagesVerifyWithTheOpenSUSEAndSUSEKeys(t *testing.T) {
	anchor := func(armored []byte) []anchors.OpenPGPCertificate {
		p, err := anchors.Parse(anchors.KindOpenPGP, anchors.Material{OpenPGP: &anchors.OpenPGPMaterial{Keys: string(armored)}})
		if err != nil {
			t.Fatal(err)
		}
		return p.OpenPGP
	}
	openSUSE, suse := anchor(keys.OpenSUSE()), anchor(keys.SUSE())
	for _, tc := range []struct {
		file, digest    string
		anchor, other   []anchors.OpenPGPCertificate
		fingerprint     string
		bits            int
		signed, expires int64
	}{
		{
			"leap-15.6-libverto-libev1-32bit-rsaheader.pgp", "efcf4d789c19cfb58e7d4122d3847938ebf0819f213085c822096ef08e0e1cc6",
			suse, openSUSE, "FEAB502539D846DB2C0961CA70AF9E8139DB7C82", 2048, 1704290682, 1854101402,
		},
		{
			"leap-15.6-389-ds-rsaheader.pgp", "b3df8f70df1dbb71771e13446b188f7a04c6105d434328d1655d1b05d7323c24",
			suse, openSUSE, "7F009157B127B994D5CFBE76F74F09BC3FA1D6CE", 4096, 1715251635, 1867413102,
		},
		{
			"leap-16.0-389-ds-rsaheader.pgp", "85121d02024b6b8c16e494b4cc5c0d6f2aa0b6aada9960d1401b1f6bb7aefd1f" +
				"e25e3cba3b6a50d0a3eb2c3d7664cefe45c7cae6fc23e75241c5fa5329ba7f86",
			suse, openSUSE, "1C59D66FCD52563A16933DBCFEC28EAF09D9EA69", 4096, 1774374529, 1880286348,
		},
		{
			"leap-15.6-libomalloc-devel-rsaheader.pgp", "c0419ca6fec7975fe9f3f4cab93cd9b7b80b3c4ac77f535822bdb68235aaa2df" +
				"c87de6a07e6a31636d6beb60b9166fdff1c3c12037487978d1032c4d55e14ea5",
			openSUSE, suse, "F044C2C507A1262B538AAADD8A49EB0325DB7AE0", 4096, 1715620750, 1809873972,
		},
		{
			"leap-16.0-radcli-compat-devel-rsaheader.pgp", "62661d2913817aca8583ea31b791d8764a9ad692de97dfbb26a90970650deabb" +
				"f6640542d89835f4924e5d575b4ba6a7007fbc0e54bd72f588c6286aafb43022",
			openSUSE, suse, "BF3F9A67D3A2FF98A73F5E07488C583D287A0027", 4096, 1757504679, 2092820451,
		},
	} {
		t.Run("R-SIG-017 "+tc.file, func(t *testing.T) {
			sig, err := os.ReadFile(filepath.Join("testdata", tc.file))
			if err != nil {
				t.Fatal(err)
			}
			digest, err := hex.DecodeString(tc.digest)
			if err != nil {
				t.Fatal(err)
			}
			// match is the anchor's certificate that names the packet's key, verified at the time asked.
			match := func(certs []anchors.OpenPGPCertificate, d []byte, at time.Time) KeyMatch {
				for _, c := range certs {
					m, err := VerifyDigest(sig, d, c, at, scheme.DefaultLimits())
					if err != nil {
						t.Fatalf("%s: %v", c.Fingerprint, err)
					}
					if m.Named {
						return m
					}
				}
				return KeyMatch{}
			}
			signed, expires := time.Unix(tc.signed, 0), time.Unix(tc.expires, 0)
			for _, c := range []struct {
				at    time.Time
				valid bool
			}{{signed.Add(time.Hour), true}, {expires.Add(-time.Minute), true}, {expires.Add(time.Minute), false}} {
				m := match(tc.anchor, digest, c.at)
				if !m.Verified || m.ValidAt != c.valid || m.Fingerprint != tc.fingerprint || m.Bits != tc.bits {
					t.Fatalf("at %s: %+v; want verified, valid %v", c.at.UTC().Format(time.RFC3339), m, c.valid)
				}
			}
			if m := match(tc.other, digest, signed.Add(time.Hour)); m.Named {
				t.Errorf("the other anchor names the key: %+v", m)
			}
			digest[0] ^= 1
			if m := match(tc.anchor, digest, signed.Add(time.Hour)); !m.Named || m.Verified {
				t.Errorf("another digest: %+v", m)
			}
		})
	}
}
