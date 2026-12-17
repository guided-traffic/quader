package openpgp

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/formats/rpm/rpmfile"
	"github.com/guided-traffic/quader/internal/formats/rpm/rpmtest"
	qopenpgp "github.com/guided-traffic/quader/internal/openpgp"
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
