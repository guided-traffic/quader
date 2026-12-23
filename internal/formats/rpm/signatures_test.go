package rpm

import (
	"bytes"
	"context"
	"crypto"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/ProtonMail/go-crypto/openpgp/packet"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/formattest"
	"github.com/guided-traffic/quader/internal/formats/rpm/rpmfile"
	"github.com/guided-traffic/quader/internal/formats/rpm/rpmtest"
	"github.com/guided-traffic/quader/internal/openpgp/openpgptest"
	"github.com/guided-traffic/quader/internal/signatures"
	"github.com/guided-traffic/quader/internal/signatures/anchors"
	"github.com/guided-traffic/quader/internal/signatures/scheme"
	"github.com/guided-traffic/quader/internal/signatures/scheme/openpgp"
	"github.com/guided-traffic/quader/internal/signatures/scheme/rawkey/pki/pkitest"
)

// signedPath is where the kit stores the signed fixture.
const signedPath = "el10/quader-hello-1.0-1.noarch.rpm"

// signedFile reads a file of the signature fixtures make-signed-fixture.sh wrote with rpmsign 6.1.0 (testdata/signed): the binary
// package of make-fixtures.sh in rpm's format 4 signed with the test key publisher (9.4 KB), an empty package of format 6 signed with
// publisher and second (6.6 KB), each key's public half and what rpm -Kv says of each package.
func signedFile(name string) []byte {
	b, err := os.ReadFile(filepath.Join("testdata", "signed", name))
	if err != nil {
		panic(err)
	}
	return b
}

func signedFixture() []byte { return signedFile("quader-hello-1.0-1.noarch.rpm") }

// rpmFingerprints are the fingerprints rpm -Kv named for the keys that verify a fixture's signatures, in its order.
func rpmFingerprints(t *testing.T, pkg string) []string {
	t.Helper()
	var out []string
	for _, line := range strings.Split(string(signedFile(pkg+".checksig")), "\n") {
		if _, fp, ok := strings.Cut(line, "key fingerprint: "); ok {
			fp, _, _ = strings.Cut(fp, ":")
			out = append(out, fp)
		}
	}
	return out
}

// signatureCases is check 18's sample of the one kind (R-RPM-030): the signed fixture of format 4, uploaded, names the signature of its
// RSAHEADER, with the package as the subject and its header as the signed content.
func signatureCases() []formattest.SignatureCase {
	body := signedFixture()
	sigs, err := rpmfile.ReadSignatures(bytes.NewReader(body))
	if err != nil {
		panic(err)
	}
	pkg := sha256.Sum256(body)
	return []formattest.SignatureCase{{
		Kind: kindPackageSignature, Path: signedPath, Commit: uploaded(signedPath, body),
		Want: []formats.SignatureCandidate{{
			Object: formats.SignatureLocator{Raw: sigs.RSA}, Subject: pkg, Role: formats.SignatureRolePublisher,
			SchemeHint: formats.SignatureSchemeOpenPGP, Source: formats.SignatureSourceEmbedded, Location: signedPath,
			SignedContent: formats.SignatureLocator{Blob: pkg, Locator: formats.SignatureLocatorRPMHeader},
		}},
	}}
}

// detect hands a package to the detector as a commit of a local repository stores it.
func detect(t *testing.T, p string, body []byte) []formats.SignatureCandidate {
	t.Helper()
	sum := sha256.Sum256(body)
	got, err := signatureAdapter{f: New()}.Detect(context.Background(), formats.SignatureEvent{
		Repo: formats.RepoRef{ID: 1, Class: formats.Local}, Item: formats.ItemRef{ID: 7, Path: p}, Path: formats.Path{Path: p},
		MediaType: MediaType, Digests: formats.Digests{SHA256: sum[:]}, Content: formattest.ContentOf(body),
	})
	if err != nil {
		t.Fatal(err)
	}
	return got
}

// check runs the platform's OpenPGP check of a candidate over the package, with the keys given, as the job runs it.
func check(t *testing.T, c formats.SignatureCandidate, body []byte, keys ...anchors.OpenPGPCertificate) signatures.Result {
	t.Helper()
	blobs := pkitest.NewBlobs()
	pkg := blobs.Put(body)
	out, err := openpgp.Check(context.Background(), scheme.Input{
		Scheme: c.SchemeHint, Role: c.Role, MediaType: c.Object.MediaType, Part: c.Part, ObjectSHA256: sha256.Sum256(c.Object.Raw),
		Raw: c.Object.Raw, ObjectSize: int64(len(c.Object.Raw)), Subject: pkg, ContentBlob: c.SignedContent.Blob,
		ContentLocator: c.SignedContent.Locator, Blobs: blobs, Keys: scheme.Keys{OpenPGP: keys}, Limits: scheme.DefaultLimits(),
		ReceivedAt: time.Now(), Now: time.Now(),
	})
	if err != nil {
		t.Fatal(err)
	}
	return out.Result
}

// signer is the fingerprint the check names of a valid signature's signer, lower-case.
func signer(r signatures.Result) string {
	var s struct{ Fingerprint string }
	_ = json.Unmarshal(r.Signer, &s)
	return strings.ToLower(s.Fingerprint)
}

// TestR_RPM_030_APackageOfFormat4NamesItsOneSignature: the package of rpm's format 4 rpmsign signed names one publisher signature, the
// packet of its RSAHEADER, embedded, its subject the package and its signed content the header; the platform's OpenPGP check finds it
// valid with the test key, signed by the key rpm -Kv named, which rpm.signatureKey names too, and no_key with another; an unsigned
// package, a file that is no package and a path that is no package's name none (R-RPM-030, Q-RPM-53, signatures.md Q-SIG-510). Unit, milliseconds, the committed fixture of 9.4 KB.
func TestR_RPM_030_APackageOfFormat4NamesItsOneSignature(t *testing.T) {
	body := signedFixture()
	sigs, err := rpmfile.ReadSignatures(bytes.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	got := detect(t, signedPath, body)
	if len(got) != 1 {
		t.Fatalf("%d candidates, want the one signature", len(got))
	}
	c := got[0]
	if c.Role != formats.SignatureRolePublisher || c.Source != formats.SignatureSourceEmbedded || c.Subject != sha256.Sum256(body) ||
		c.SignedContent.Blob != c.Subject || c.SignedContent.Locator != formats.SignatureLocatorRPMHeader || !bytes.Equal(c.Object.Raw, sigs.RSA) {
		t.Fatalf("the candidate is %+v", c)
	}
	r := check(t, c, body, anchors.OpenPGPCertificate{Armored: signedFile("publisher.asc")})
	if fps := rpmFingerprints(t, "quader-hello-1.0-1.noarch.rpm"); r.State != signatures.StateValid || len(fps) != 1 || signer(r) != fps[0] {
		t.Fatalf("with the test key: %s %s, signer %s, rpm's %v", r.State, r.Reason, r.Signer, fps)
	}
	if p, err := rpmfile.Read(t.Context(), bytes.NewReader(body)); err != nil || propertiesOf(p)["rpm.signatureKey"] != signer(r) {
		t.Fatalf("rpm.signatureKey: %v %v, want %s", err, p, signer(r))
	}
	if _, ok := propertiesOf(&rpmfile.Package{})["rpm.signatureKey"]; ok {
		t.Fatal("an unsigned package has the property rpm.signatureKey")
	}
	_, other := pkitest.ReleaseKey(t, "Another publisher", time.Now().Add(-time.Hour))
	if r := check(t, c, body, other); r.State != signatures.StateNoKey {
		t.Fatalf("with another key: %s %s, want no_key", r.State, r.Reason)
	}

	if got := detect(t, "el10/quader-tiny-1.0-1.noarch.rpm", rpmtest.Build(rpmtest.Spec{PayloadDigest: true})); len(got) != 0 {
		t.Fatalf("an unsigned package names %d signatures", len(got))
	}
	if got := detect(t, signedPath, []byte("no rpm")); len(got) != 0 {
		t.Fatalf("a file that is no package names %d signatures", len(got))
	}
	if got := detect(t, "el10/repodata/"+RepoMD, body); len(got) != 0 {
		t.Fatalf("a path that is no package names %d signatures", len(got))
	}
}

// TestR_RPM_030_AHeaderSignatureWithoutAFingerprintIsNamedByItsKeyID: a package whose RSAHEADER names no fingerprint, a version 3
// packet as CentOS Stream 9 and openSUSE sign or a version 4 packet with the issuer key ID alone, names it as its one publisher signature,
// which the platform's OpenPGP check finds valid with the key; rpm.signatureKey names the packet's key ID, the last 16 digits of the
// fingerprint the check names (R-RPM-030, Q-RPM-90). Unit, milliseconds, packages of a few hundred bytes signed with the 3072-bit RSA
// fixture key.
func TestR_RPM_030_AHeaderSignatureWithoutAFingerprintIsNamedByItsKeyID(t *testing.T) {
	at := openpgptest.RSACreated.Add(time.Hour)
	fp := strings.ToLower(openpgptest.RSAFingerprint)
	for name, sign := range map[string]func(hdr []byte) []byte{
		"version 3":                       func(hdr []byte) []byte { return openpgptest.SignV3(t, hdr, packet.SigTypeBinary, crypto.SHA256, at) },
		"version 4 with the key ID alone": func(hdr []byte) []byte { return openpgptest.SignV4KeyID(t, hdr, at) },
	} {
		body := rpmtest.BuildSigned(rpmtest.Spec{PayloadDigest: true}, func(hdr []byte) []rpmtest.Entry {
			return []rpmtest.Entry{rpmtest.Bin(268, sign(hdr))}
		})
		got := detect(t, signedPath, body)
		if len(got) != 1 || got[0].SignedContent.Locator != formats.SignatureLocatorRPMHeader {
			t.Fatalf("%s: the candidates are %+v, want the one header signature", name, got)
		}
		key := anchors.OpenPGPCertificate{Armored: openpgptest.RSAPublicArmored(t)}
		if r := check(t, got[0], body, key); r.State != signatures.StateValid || signer(r) != fp {
			t.Errorf("%s with the key: %s %s, signer %s, want %s", name, r.State, r.Reason, signer(r), fp)
		}
		if p, err := rpmfile.Read(t.Context(), bytes.NewReader(body)); err != nil || propertiesOf(p)["rpm.signatureKey"] != fp[24:] {
			t.Errorf("%s: rpm.signatureKey %v %v, want %s", name, err, p, fp[24:])
		}
	}
}

// TestR_RPM_030_APackageOfFormat6NamesEachOfItsSignatures: the package of rpm's format 6 that rpmsign signed twice names the two packets
// of its OPENPGP, each valid with its own key and signed by the keys rpm -Kv named, which rpm.signatureKey names too; its payload is held
// to its SHA-256, SHA-512 and SHA3-256 digests (R-RPM-030, Q-RPM-53). Unit, milliseconds, the committed fixture of 6.6 KB.
func TestR_RPM_030_APackageOfFormat6NamesEachOfItsSignatures(t *testing.T) {
	const six = "quader-six-1.0-1.noarch.rpm"
	body := signedFile(six)
	p, err := rpmfile.Read(t.Context(), bytes.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	algs := make([]string, 0, len(p.PayloadDigests))
	for _, d := range p.PayloadDigests {
		algs = append(algs, d.Algorithm)
	}
	if len(p.Signatures.RSA) != 0 || len(p.Signatures.OpenPGP) != 2 || strings.Join(algs, ",") != "sha256,sha512,sha3-256" {
		t.Fatalf("the fixture holds RSAHEADER of %d bytes, %d OPENPGP values and the payload digests %v", len(p.Signatures.RSA),
			len(p.Signatures.OpenPGP), algs)
	}
	got := detect(t, "el10/"+six, body)
	if len(got) != 2 {
		t.Fatalf("%d candidates, want two", len(got))
	}
	keys := []anchors.OpenPGPCertificate{{Armored: signedFile("publisher.asc")}, {Armored: signedFile("second.asc")}}
	var signers []string
	for _, c := range got {
		r := check(t, c, body, keys...)
		if r.State != signatures.StateValid {
			t.Fatalf("a signature of OPENPGP: %s %s", r.State, r.Reason)
		}
		signers = append(signers, signer(r))
	}
	want := rpmFingerprints(t, six)
	slices.Sort(signers)
	slices.Sort(want)
	if !slices.Equal(signers, want) {
		t.Fatalf("the signers are %v, rpm -Kv named %v", signers, want)
	}
	claimed := strings.Split(propertiesOf(p)["rpm.signatureKey"], ",")
	slices.Sort(claimed)
	if !slices.Equal(claimed, want) {
		t.Fatalf("rpm.signatureKey names %v, rpm -Kv %v", claimed, want)
	}
}

// TestR_RPM_030_APacketInTwoTagsIsOneSignature: a packet that stands in RSAHEADER and in OPENPGP is one candidate, each other packet one
// more, a value of OPENPGP that is no base64 none (R-RPM-030). Unit, milliseconds, a package of a few hundred bytes.
func TestR_RPM_030_APacketInTwoTagsIsOneSignature(t *testing.T) {
	a, b := []byte{0x88, 1, 2}, []byte{0x88, 3, 4}
	body := rpmtest.BuildSigned(rpmtest.Spec{PayloadDigest: true}, func([]byte) []rpmtest.Entry {
		return []rpmtest.Entry{
			rpmtest.Bin(268, a),
			rpmtest.Strings(278, base64.StdEncoding.EncodeToString(a), base64.StdEncoding.EncodeToString(b), "not base64!"),
		}
	})
	got := detect(t, "el10/quader-tiny-1.0-1.noarch.rpm", body)
	if len(got) != 2 || !bytes.Equal(got[0].Object.Raw, a) || !bytes.Equal(got[1].Object.Raw, b) {
		t.Fatalf("%d candidates, want the two distinct packets", len(got))
	}
}

// TestR_RPM_030_TheGateJudgesPackagesAndAttestsThemUnderTheirEVR: a package is an artifact, attested under its name and <EVR> with the
// epoch its row holds; a root's metadata and the key file are nothing of their own; a package's gate name is its file name without .rpm
// (R-RPM-030, signatures.md R-SIG-044, R-SIG-063). Unit, milliseconds, the signed fixture.
func TestR_RPM_030_TheGateJudgesPackagesAndAttestsThemUnderTheirEVR(t *testing.T) {
	h := formattest.NewHost(New(), hostOptions())
	if err := uploaded(signedPath, signedFixture())(h); err != nil {
		t.Fatal(err)
	}
	sa := New().Signatures()
	paths := []string{signedPath, "el10/repodata/" + RepoMD, SigningKeyFile}
	items := make([]formats.GateItem, len(paths))
	att := make([]formats.AttestationItem, len(paths))
	for i, p := range paths {
		items[i], att[i] = formats.GateItem{Path: p}, formats.AttestationItem{Path: p}
	}
	gate, err := sa.Gate(context.Background(), h, h.Ref(), items)
	if err != nil {
		t.Fatal(err)
	}
	if gate[0].Kind != formats.GateArtifact || gate[1].Kind != formats.GateNone || gate[2].Kind != formats.GateNone {
		t.Fatalf("the gate names %v", gate)
	}
	subj, err := sa.AttestationSubjects(context.Background(), h, h.Ref(), att)
	if err != nil {
		t.Fatal(err)
	}
	if s := subj[0]; !s.Attested || s.Name != "quader-hello" || s.Version != "2:1.0-1" || subj[1].Attested || subj[2].Attested {
		t.Fatalf("the attestation names %+v", subj)
	}
	if n := sa.Declaration().ArtifactName(signedPath, formats.PathInfo{}); n != "quader-hello-1.0-1.noarch" {
		t.Fatalf("the gate's name is %q", n)
	}
}
