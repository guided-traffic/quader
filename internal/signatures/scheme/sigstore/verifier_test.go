package sigstore

import (
	"context"
	"crypto"
	"crypto/ecdsa"
	"crypto/ed25519"
	"crypto/elliptic"
	"crypto/mldsa"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha512"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"math/big"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/secure-systems-lab/go-securesystemslib/dsse"
	protobundle "github.com/sigstore/protobuf-specs/gen/pb-go/bundle/v1"
	protocommon "github.com/sigstore/protobuf-specs/gen/pb-go/common/v1"
	protodsse "github.com/sigstore/protobuf-specs/gen/pb-go/dsse"
	protorekor "github.com/sigstore/protobuf-specs/gen/pb-go/rekor/v1"

	"github.com/guided-traffic/quader/internal/signatures"
	"github.com/guided-traffic/quader/internal/signatures/anchors"
	"github.com/guided-traffic/quader/internal/signatures/scheme"
)

// The keys and hashes of the Sigstore family (R-SIG-006): what each key verifies in each form a signature of the family has.

// The three forms of a signature: a message signature names its hash, an envelope and cosign's simple signing name none.
const (
	formMessage  = "message"
	formEnvelope = "envelope"
	formLegacy   = "cosign-legacy"
)

func ecdsaKey(t *testing.T, c elliptic.Curve) *ecdsa.PrivateKey {
	t.Helper()
	k, err := ecdsa.GenerateKey(c, rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	return k
}

func rsaKey(t *testing.T, bits int) *rsa.PrivateKey {
	t.Helper()
	k, err := rsa.GenerateKey(rand.Reader, bits)
	if err != nil {
		t.Fatal(err)
	}
	return k
}

// oddRSA is the package's RSA key of a size other than 2048, 3072 and 4096 bits, made once.
var oddRSA = sync.OnceValues(func() (*rsa.PrivateKey, error) { return rsa.GenerateKey(rand.Reader, 2500) })

func oddRSAKey(t *testing.T) *rsa.PrivateKey {
	t.Helper()
	k, err := oddRSA()
	if err != nil {
		t.Fatal(err)
	}
	return k
}

func sumOf(h crypto.Hash, b []byte) []byte {
	w := h.New()
	w.Write(b)
	return w.Sum(nil)
}

// signOver signs msg with k over its hash h; h 0 signs the message itself (Ed25519).
func signOver(t *testing.T, k crypto.Signer, h crypto.Hash, msg []byte) []byte {
	t.Helper()
	in := msg
	if h != 0 {
		in = sumOf(h, msg)
	}
	sig, err := k.Sign(rand.Reader, in, h)
	if err != nil {
		t.Fatal(err)
	}
	return sig
}

// certOf is a certificate of a private PKI for pub.
func certOf(t *testing.T, pub crypto.PublicKey) *x509.Certificate {
	t.Helper()
	caKey := newKey(t)
	ca := makeCert(t, caTemplate("Example Signing CA", 20), nil, caKey.Public(), caKey)
	return makeCert(t, &x509.Certificate{
		SerialNumber: big.NewInt(21), Subject: pkix.Name{CommonName: "Release signing"}, NotBefore: time.Now().Add(-time.Hour),
		NotAfter: time.Now().Add(time.Hour), KeyUsage: x509.KeyUsageDigitalSignature, ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageCodeSigning},
	}, ca, pub, caKey)
}

// hashNames are a hash as the evidence, the signer and the bundle name it.
var hashNames = map[crypto.Hash]struct {
	key, shown string
	proto      protocommon.HashAlgorithm
}{
	crypto.SHA256: {"sha256", "SHA-256", protocommon.HashAlgorithm_SHA2_256},
	crypto.SHA384: {"sha384", "SHA-384", protocommon.HashAlgorithm_SHA2_384},
	crypto.SHA512: {"sha512", "SHA-512", protocommon.HashAlgorithm_SHA2_512},
}

// signedAs is a signature of k over the hash h in one form, with the certificate leaf or, without one, a key named by hint. entries are
// its log entries.
func signedAs(t *testing.T, form string, k crypto.Signer, h crypto.Hash, leaf *x509.Certificate, hint string, entry func(alg string, digest, sig []byte) *protorekor.TransparencyLogEntry) scheme.Input {
	t.Helper()
	file := []byte("tool.tar.gz, a kilobyte of it")
	blobs := newBlobs()
	sha512Sum := sha512.Sum512(file)
	in := scheme.Input{
		Scheme: signatures.SchemeSigstoreBundle, Role: signatures.RolePublisher, Subject: blobs.put(file), SubjectSHA512: sha512Sum[:],
		SubjectSize: int64(len(file)), Blobs: blobs, Limits: scheme.DefaultLimits(),
	}
	if form == formLegacy {
		payload := simpleSigningPayload(in.Subject)
		sig := signOver(t, k, h, payload)
		ann := map[string]string{annSignature: base64.StdEncoding.EncodeToString(sig)}
		if leaf != nil {
			ann[annCertificate] = string(certPEM(leaf))
		}
		if entry != nil {
			e := entry(hashNames[h].key, sumOf(h, payload), sig)
			doc, err := json.Marshal(map[string]any{
				"SignedEntryTimestamp": base64.StdEncoding.EncodeToString(e.GetInclusionPromise().GetSignedEntryTimestamp()),
				"Payload": map[string]any{
					"body": base64.StdEncoding.EncodeToString(e.GetCanonicalizedBody()), "integratedTime": e.GetIntegratedTime(),
					"logIndex": e.GetLogIndex(), "logID": hex.EncodeToString(e.GetLogId().GetKeyId()),
				},
			})
			if err != nil {
				t.Fatal(err)
			}
			ann[annBundle] = string(doc)
		}
		in.Scheme = signatures.SchemeCosignLegacy
		in.ItemBlob = ociManifest(t, blobs, "", in.Subject, [][]byte{payload}, []string{mediaSimpleSigning}, []map[string]string{ann})
		return in
	}
	b := &protobundle.Bundle{MediaType: mediaBundleV01, VerificationMaterial: &protobundle.VerificationMaterial{
		Content: &protobundle.VerificationMaterial_PublicKey{PublicKey: &protocommon.PublicKeyIdentifier{Hint: hint}},
	}}
	if leaf != nil {
		b.VerificationMaterial.Content = &protobundle.VerificationMaterial_X509CertificateChain{X509CertificateChain: &protocommon.X509CertificateChain{
			Certificates: []*protocommon.X509Certificate{{RawBytes: leaf.Raw}},
		}}
	}
	if form == formEnvelope {
		stmt := statementOf(predicateSLSA1, "tool.tar.gz", "sha256", in.Subject[:])
		b.Content = &protobundle.Bundle_DsseEnvelope{DsseEnvelope: &protodsse.Envelope{
			Payload: stmt, PayloadType: payloadInToto, Signatures: []*protodsse.Signature{{Sig: signOver(t, k, h, dsse.PAE(payloadInToto, stmt))}},
		}}
	} else {
		sig, digest := signOver(t, k, h, file), sumOf(h, file)
		b.Content = &protobundle.Bundle_MessageSignature{MessageSignature: &protocommon.MessageSignature{
			MessageDigest: &protocommon.HashOutput{Algorithm: hashNames[h].proto, Digest: digest}, Signature: sig,
		}}
		if entry != nil {
			b.VerificationMaterial.TlogEntries = []*protorekor.TransparencyLogEntry{entry(hashNames[h].key, digest, sig)}
		}
	}
	in.Raw = bundleJSON(t, b)
	return in
}

// hintOf is the hint a bundle names a key by: the base64 of its SHA-256.
func hintOf(t *testing.T, pub crypto.PublicKey) string {
	t.Helper()
	sum, err := hex.DecodeString(keyID(pub))
	if err != nil {
		t.Fatal(err)
	}
	return base64.StdEncoding.EncodeToString(sum)
}

// TestR_SIG_006_ASigstoreSignatureVerifiesWithTheHashItsSignerUsed: a message signature verifies over the hash its bundle names, an
// envelope and cosign's simple signing over the hash of the key's curve or over SHA-256, whether a certificate or a key made it and whether
// a hint names the key; the answer names the hash that verified. Any other hash is a mismatch. Unit, 0.4 s (two RSA keys), bytes.
func TestR_SIG_006_ASigstoreSignatureVerifiesWithTheHashItsSignerUsed(t *testing.T) {
	_, edKey, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	hashes := []crypto.Hash{crypto.SHA256, crypto.SHA384, crypto.SHA512}
	for _, k := range []struct {
		name   string
		signer crypto.Signer
		// unnamed are the hashes the key verifies where the format names none.
		unnamed map[crypto.Hash]bool
	}{
		{"P-256", ecdsaKey(t, elliptic.P256()), map[crypto.Hash]bool{crypto.SHA256: true}},
		{"P-384", ecdsaKey(t, elliptic.P384()), map[crypto.Hash]bool{crypto.SHA256: true, crypto.SHA384: true}},
		{"P-521", ecdsaKey(t, elliptic.P521()), map[crypto.Hash]bool{crypto.SHA256: true, crypto.SHA512: true}},
		{"RSA 3072", rsaKey(t, 3072), map[crypto.Hash]bool{crypto.SHA256: true}},
		{"RSA 2500", oddRSAKey(t), map[crypto.Hash]bool{crypto.SHA256: true}},
		{"Ed25519", edKey, map[crypto.Hash]bool{0: true}},
	} {
		leaf := certOf(t, k.signer.Public())
		for _, form := range []string{formMessage, formEnvelope, formLegacy} {
			over := hashes
			if _, ok := k.signer.(ed25519.PrivateKey); ok {
				// Ed25519 signs a message's SHA-512 pre-hashed (Ed25519ph), an envelope and a payload as they are.
				over = []crypto.Hash{0}
				if form == formMessage {
					over = []crypto.Hash{crypto.SHA512}
				}
			}
			for _, h := range over {
				verifies := form == formMessage || k.unnamed[h]
				t.Run(k.name+"/"+form+"/"+h.String(), func(t *testing.T) {
					checkPaths(t, form, k.signer, h, leaf, verifies)
				})
			}
		}
	}
}

// checkPaths checks one signature of k by its certificate, by its key with and without a hint, and with no known key.
func checkPaths(t *testing.T, form string, k crypto.Signer, h crypto.Hash, leaf *x509.Certificate, verifies bool) {
	t.Helper()
	known := []anchors.ParsedKey{publicKeyOf(newKey(t).Public()), publicKeyOf(k.Public())}
	want := func(in scheme.Input, otherwise signatures.State, reason string) scheme.Output {
		out := check(t, in)
		if verifies {
			wantState(t, out, signatures.StateValid, "")
			wantHash(t, out, form, h)
		} else {
			wantState(t, out, otherwise, reason)
		}
		return out
	}
	want(signedAs(t, form, k, h, leaf, "", nil), signatures.StateInvalid, signatures.ReasonSignatureMismatch)
	unnamed := signedAs(t, form, k, h, nil, "", nil)
	wantState(t, check(t, unnamed), signatures.StateNoKey, "")
	unnamed.Keys.Public = known
	want(unnamed, signatures.StateNoKey, "")
	if form == formLegacy {
		return // cosign's older layout carries no hint
	}
	named := signedAs(t, form, k, h, nil, hintOf(t, k.Public()), nil)
	named.Keys.Public = known
	want(named, signatures.StateInvalid, signatures.ReasonSignatureMismatch)
}

// wantHash checks that a valid answer names the hash h the signature verified over; Ed25519 over the bytes themselves (h 0) names none.
func wantHash(t *testing.T, out scheme.Output, form string, h crypto.Hash) {
	t.Helper()
	if h == 0 {
		return
	}
	name := hashNames[h]
	if s := signerOf(t, out); s.HashAlgorithm != name.shown {
		t.Fatalf("the signer shows the hash %q, want %q", s.HashAlgorithm, name.shown)
	}
	if ev := out.Evidence.Key; ev != nil && (ev.Hash != name.key || out.Result.DigestAlg != name.key || len(out.Result.SignedDigest) != h.Size()) {
		t.Fatalf("evidence hash %q, digest %s of %d bytes, want %s", ev.Hash, out.Result.DigestAlg, len(out.Result.SignedDigest), name.key)
	}
	if form == formEnvelope {
		return // the evidence's artifact digest is the statement's subject
	}
	if ev := out.Evidence.Sigstore; ev.DigestAlg != name.key || !strings.Contains(string(ev.Bundle), name.proto.String()) {
		t.Fatalf("the bundle was checked against %s and reads %s, want %s in both", ev.DigestAlg, ev.Bundle, name.proto)
	}
}

// TestR_SIG_006_ASubjectNamedBySHA384IsHashedWithinItsBound: Quader keeps no SHA-384 of a subject, so the check reads the content once, up
// to signatures.max_content_size. Unit, milliseconds, bytes.
func TestR_SIG_006_ASubjectNamedBySHA384IsHashedWithinItsBound(t *testing.T) {
	k := ecdsaKey(t, elliptic.P384())
	in := signedAs(t, formMessage, k, crypto.SHA384, certOf(t, k.Public()), "", nil)
	bounded := in
	bounded.Limits.MaxContentSize = in.SubjectSize - 1
	wantState(t, check(t, bounded), signatures.StateUnsupported, signatures.ReasonVersionUnsupported)
	other := in
	other.Subject = in.Blobs.(*memBlobs).put([]byte("tool.tar.gz, replaced"))
	wantState(t, check(t, other), signatures.StateInvalid, signatures.ReasonDigestMismatch)
	in.Blobs.(*memBlobs).err = errors.New("the object store is down")
	if _, err := Check(context.Background(), in); !errors.Is(err, scheme.ErrTransient) {
		t.Fatalf("error %v, want a transient one", err)
	}
}

// TestR_SIG_006_AKeyTheSigstoreFamilyDoesNotReadIsUnsupportedAndNamed: a certificate or a named key of a curve or a kind Quader does
// not read is unsupported with what it is, never a mismatch; a key no hint names is passed over. Unit, milliseconds, bytes.
func TestR_SIG_006_AKeyTheSigstoreFamilyDoesNotReadIsUnsupportedAndNamed(t *testing.T) {
	p224, p256 := ecdsaKey(t, elliptic.P224()), ecdsaKey(t, elliptic.P256())
	ml, err := mldsa.GenerateKey(mldsa.MLDSA65())
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name   string
		signer crypto.Signer
		// leaf is the key of the certificate; a kind that makes no signature of the family stands on a signature of another key.
		leaf   crypto.PublicKey
		detail string
	}{
		{"P-224", p224, p224.Public(), "the curve P-224"},
		{"ML-DSA-65", p256, ml.PublicKey(), "(ML-DSA-65)"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			unread := func(in scheme.Input) {
				t.Helper()
				out := check(t, in)
				wantState(t, out, signatures.StateUnsupported, signatures.ReasonVersionUnsupported)
				if s := signerOf(t, out); !strings.Contains(s.Detail, tc.detail) {
					t.Fatalf("detail %q does not name %q", s.Detail, tc.detail)
				}
			}
			unread(signedAs(t, formMessage, tc.signer, crypto.SHA256, certOf(t, tc.leaf), "", nil))
			named := signedAs(t, formEnvelope, tc.signer, crypto.SHA256, nil, hintOf(t, tc.leaf), nil)
			named.Keys.Public = []anchors.ParsedKey{publicKeyOf(tc.leaf)}
			unread(named)
			unnamed := signedAs(t, formEnvelope, tc.signer, crypto.SHA256, nil, "", nil)
			unnamed.Keys.Public = named.Keys.Public
			wantState(t, check(t, unnamed), signatures.StateNoKey, "")
		})
	}
}

// TestR_SIG_007_ALogEntryOfALargeCurvesSignatureProvesItsTime: the log entry of a P-384 signature names the hash its signer used, and the
// check and the trust step read one bundle that names the same, for a certificate, for a known key and for a key not known yet. Unit,
// milliseconds, documents of about a kilobyte.
func TestR_SIG_007_ALogEntryOfALargeCurvesSignatureProvesItsTime(t *testing.T) {
	f := newFixture(t)
	k := ecdsaKey(t, elliptic.P384())
	at := time.Now().Add(-3 * time.Minute)
	leaf := f.co.leafOf(t, at, k.Public())
	for _, form := range []string{formMessage, formLegacy} {
		for _, h := range []crypto.Hash{crypto.SHA256, crypto.SHA384} {
			t.Run(form+"/"+h.String(), func(t *testing.T) {
				logged := func(pemBytes []byte) func(string, []byte, []byte) *protorekor.TransparencyLogEntry {
					return func(alg string, digest, sig []byte) *protorekor.TransparencyLogEntry {
						return f.co.signedEntry(t, hashedRekordOf(alg, digest, sig, pemBytes), at.Add(time.Minute), 1000)
					}
				}
				in := signedAs(t, form, k, h, leaf, "", logged(certPEM(leaf)))
				in.Roots = f.roots
				out := check(t, in)
				wantState(t, out, signatures.StateValid, "")
				if out.Result.TimeProof != "log" {
					t.Fatalf("time proof %q, want the log's", out.Result.TimeProof)
				}
				j, err := Judge(out.Evidence.Sigstore, mustRoot(t, f.co.trustRoot), Identity{Issuer: gitlabIssuer, Identity: gitlabIdentity})
				if err != nil || !j.Known {
					t.Fatalf("the trust step does not know the signer: %+v %v", j, err)
				}
				keyed := signedAs(t, form, k, h, nil, "", logged(keyPEM(t, k.Public())))
				keyed.Roots = f.roots
				for state, keys := range map[signatures.State][]anchors.ParsedKey{
					signatures.StateNoKey: nil, signatures.StateValid: {publicKeyOf(k.Public())},
				} {
					keyed.Keys.Public = keys
					out := check(t, keyed)
					wantState(t, out, state, "")
					if out.Result.TimeProof != "log" {
						t.Fatalf("%s: time proof %q, want the log's", state, out.Result.TimeProof)
					}
				}
			})
		}
	}
}

// TestR_SIG_012_TheEvidenceHoldsWhatAnEd25519KeySigns: an Ed25519 key signs the bytes themselves, so the evidence answers them for an
// envelope, from its bundle, and for cosign's older layout, whose payload it keeps, whether or not the key was known; it keeps no payload
// for another key and answers nothing for a message signature. Unit, milliseconds, bytes.
func TestR_SIG_012_TheEvidenceHoldsWhatAnEd25519KeySigns(t *testing.T) {
	_, edKey, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name, form string
		key        crypto.Signer
		hash       crypto.Hash
		// kept is whether the payload stands beside the signature; signed whether the evidence answers the bytes.
		kept, signed bool
	}{
		{"an envelope", formEnvelope, edKey, 0, false, true},
		{"cosign's older layout", formLegacy, edKey, 0, true, true},
		{"cosign's older layout by an ECDSA key", formLegacy, newKey(t), crypto.SHA256, false, false},
		{"a message signature", formMessage, edKey, crypto.SHA512, false, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			in := signedAs(t, tc.form, tc.key, tc.hash, nil, "", nil)
			for _, keys := range [][]anchors.ParsedKey{nil, {publicKeyOf(tc.key.Public())}} {
				in.Keys.Public = keys
				// The trust step reads the evidence as the database keeps it.
				var ev scheme.Evidence
				if err := json.Unmarshal(check(t, in).Result.Evidence, &ev); err != nil {
					t.Fatal(err)
				}
				msg := SignedBytes(&ev)
				if (len(ev.Key.Signed) > 0) != tc.kept || (msg != nil) != tc.signed {
					t.Fatalf("%d keys known: payload %q, signed bytes %q", len(keys), ev.Key.Signed, msg)
				}
				if tc.signed && !ed25519.Verify(edKey.Public().(ed25519.PublicKey), msg, ev.Key.Signature) {
					t.Fatalf("%d keys known: the bytes %q are not what the key signed", len(keys), msg)
				}
			}
		})
	}
}

// TestR_SIG_007_ALogEntryOfAnRSAKeyOfAnySizeProvesItsTime: the log entry of a signature by an RSA key of another size than the usual ones is
// compared with the key and proves its time, for a certificate, a named key, a key no hint names and a key not known yet. A Sigstore
// identity does not know such a certificate. Unit, milliseconds, documents of about a kilobyte.
func TestR_SIG_007_ALogEntryOfAnRSAKeyOfAnySizeProvesItsTime(t *testing.T) {
	f := newFixture(t)
	k := oddRSAKey(t)
	at := time.Now().Add(-3 * time.Minute)
	logged := func(pemBytes []byte) func(string, []byte, []byte) *protorekor.TransparencyLogEntry {
		return func(alg string, digest, sig []byte) *protorekor.TransparencyLogEntry {
			return f.co.signedEntry(t, hashedRekordOf(alg, digest, sig, pemBytes), at.Add(time.Minute), 1000)
		}
	}
	proven := func(in scheme.Input, state signatures.State) scheme.Output {
		t.Helper()
		in.Roots = f.roots
		out := check(t, in)
		wantState(t, out, state, "")
		if out.Result.TimeProof != "log" {
			t.Fatalf("%s: time proof %q, want the log's", state, out.Result.TimeProof)
		}
		return out
	}
	leaf := f.co.leafOf(t, at, k.Public())
	out := proven(signedAs(t, formMessage, k, crypto.SHA256, leaf, "", logged(certPEM(leaf))), signatures.StateValid)
	j, err := Judge(out.Evidence.Sigstore, mustRoot(t, f.co.trustRoot), Identity{Issuer: gitlabIssuer, Identity: gitlabIdentity})
	if err != nil || j.Known {
		t.Fatalf("a Sigstore identity's answer changed, and with it what the pages say of it: %+v %v", j, err)
	}
	for _, hint := range []string{"", hintOf(t, k.Public())} {
		in := signedAs(t, formMessage, k, crypto.SHA256, nil, hint, logged(keyPEM(t, k.Public())))
		proven(in, signatures.StateNoKey)
		in.Keys.Public = []anchors.ParsedKey{publicKeyOf(k.Public())}
		proven(in, signatures.StateValid)
	}
}

// TestR_SIG_013_AnRSAKeyAboveTheBoundVerifiesNothing: a named RSA key above the largest modulus is limits_exceeded; one no hint names is
// passed over, and the log entry that holds it is compared, not called invalid. Unit, milliseconds, bytes.
func TestR_SIG_013_AnRSAKeyAboveTheBoundVerifiesNothing(t *testing.T) {
	f := newFixture(t)
	k := oddRSAKey(t)
	at := time.Now().Add(-3 * time.Minute)
	entry := func(alg string, digest, sig []byte) *protorekor.TransparencyLogEntry {
		return f.co.signedEntry(t, hashedRekordOf(alg, digest, sig, keyPEM(t, k.Public())), at, 1000)
	}
	for _, tc := range []struct {
		hint, reason string
		state        signatures.State
	}{
		{hintOf(t, k.Public()), signatures.ReasonLimitsExceeded, signatures.StateMalformed},
		{"", "", signatures.StateNoKey},
	} {
		in := signedAs(t, formMessage, k, crypto.SHA256, nil, tc.hint, entry)
		in.Roots, in.Keys.Public, in.Limits.MaxRSABits = f.roots, []anchors.ParsedKey{publicKeyOf(k.Public())}, 2048
		wantState(t, check(t, in), tc.state, tc.reason)
	}
}
