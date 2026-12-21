package openvsx_test

import (
	"context"
	"crypto/ed25519"
	"encoding/json"
	"slices"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/formats/vsx/vsxtest"
	"github.com/guided-traffic/quader/internal/signatures"
	"github.com/guided-traffic/quader/internal/signatures/anchors"
	"github.com/guided-traffic/quader/internal/signatures/scheme"
	"github.com/guided-traffic/quader/internal/signatures/scheme/all"
	"github.com/guided-traffic/quader/internal/signatures/scheme/rawkey/pki"
	"github.com/guided-traffic/quader/internal/signatures/scheme/rawkey/pki/pkitest"
)

// The keys of the tests, made from seed bytes as vsxtest makes Open VSX's: the signer's and another.
var (
	signerKey = vsxtest.NewKey(7)
	otherKey  = vsxtest.NewKey(9)
)

var spec = vsxtest.Spec{Namespace: "acme", Name: "hello", Version: "1.0.0"}

// parsed is a key as the store hands it: parsed from the PEM Open VSX serves, named by Open VSX's ID of it when id is set.
func parsed(t *testing.T, k vsxtest.Key, id string) anchors.ParsedKey {
	t.Helper()
	p, err := anchors.Parse(anchors.KindPublicKey, anchors.Material{PublicKey: &anchors.PublicKeyMaterial{Keys: []anchors.PublicKeyEntry{{PEM: string(k.PEM())}}}})
	if err != nil || len(p.Public) != 1 {
		t.Fatalf("the key: %v", err)
	}
	p.Public[0].KeyID = id
	return p.Public[0]
}

// input is the check of a stored .sigzip as the detector names it: the .sigzip a remote's document, the .vsix the subject.
func input(sigzip, vsix []byte, keys ...anchors.ParsedKey) scheme.Input {
	blobs := pkitest.NewBlobs()
	return scheme.Input{
		Scheme: signatures.SchemeOpenVSXEd25519, Role: signatures.RoleRegistry, ItemBlob: blobs.Put(sigzip), ObjectSize: int64(len(sigzip)),
		Subject: blobs.Put(vsix), Blobs: blobs, Keys: scheme.Keys{Public: keys}, Limits: scheme.DefaultLimits(), ReceivedAt: time.Now(),
	}
}

func run(t *testing.T, in scheme.Input) (scheme.Output, signatures.Signer) {
	t.Helper()
	out, err := all.Check(context.Background(), in, time.Minute)
	if err != nil {
		t.Fatalf("Check: %v", err)
	}
	var s signatures.Signer
	if err := json.Unmarshal(out.Result.Signer, &s); err != nil {
		t.Fatalf("the signer: %v", err)
	}
	return out, s
}

func want(t *testing.T, name string, out scheme.Output, state signatures.State, reason string) {
	t.Helper()
	if out.Result.State != state || out.Result.Reason != reason {
		t.Errorf("%s: the check is %s (%s), want %s (%s): %s", name, out.Result.State, out.Result.Reason, state, reason, out.Result.Signer)
	}
}

// TestR_SIG_006_OpenVSXSignatureIsCheckedOverTheWholeVsix is R-SIG-006's row of openvsx-ed25519 (formats/vsx.md R-VSX-015): through the
// dispatch of the job, the .vsix's signature is valid with the key Open VSX names, the signer that key's ID and fingerprint; a flipped
// byte of the .vsix or of the signature leaves it no_key, since pure Ed25519 commits to the key and the check cannot tell a wrong key from
// wrong content (Q-VSX-66); no key, or only another's, is no_key; a .sigzip without its signature or with one of another length is
// malformed. Bytes made by the test, a .vsix of under a kilobyte; milliseconds.
func TestR_SIG_006_OpenVSXSignatureIsCheckedOverTheWholeVsix(t *testing.T) {
	vsix := vsxtest.VSIX(spec)
	good := signerKey.Sigzip(vsix)
	named := parsed(t, signerKey, signerKey.ID)

	out, s := run(t, input(good, vsix, parsed(t, otherKey, ""), named))
	want(t, "the signer's key among others", out, signatures.StateValid, "")
	fp := named.SHA256
	if s.KeyID != signerKey.ID || s.Fingerprint != fp || s.Algorithm != "Ed25519" || !slices.Contains(out.Result.KeyIDs, fp) ||
		!slices.Contains(out.Result.KeyIDs, signerKey.ID) {
		t.Errorf("the signer is %+v, key IDs %v; want the key %s with the fingerprint %s", s, out.Result.KeyIDs, signerKey.ID, fp)
	}
	if out.Evidence != nil || len(out.Result.SignedDigest) != 0 {
		t.Errorf("pure Ed25519 keeps no digest a key added later could verify: evidence %+v, digest %x", out.Evidence, out.Result.SignedDigest)
	}

	unnamed := parsed(t, signerKey, "")
	if out, s := run(t, input(good, vsix, unnamed)); out.Result.State != signatures.StateValid || s.KeyID != unnamed.SHA256 {
		t.Errorf("an anchor's key without an ID: %s, signer %+v", out.Result.State, s)
	}

	altered := append([]byte(nil), vsix...)
	altered[len(altered)/2] ^= 1
	want(t, "an altered .vsix", first(run(t, input(good, altered, named))), signatures.StateNoKey, "")
	flipped := ed25519.Sign(ed25519.NewKeyFromSeed(make([]byte, ed25519.SeedSize)), vsix)
	want(t, "another key's signature", first(run(t, input(vsxtest.SigzipOf(flipped), vsix, named))), signatures.StateNoKey, "")
	want(t, "no key", first(run(t, input(good, vsix))), signatures.StateNoKey, "")
	want(t, "only another key", first(run(t, input(good, vsix, parsed(t, otherKey, "")))), signatures.StateNoKey, "")

	sig := ed25519.Sign(ed25519.NewKeyFromSeed(make([]byte, ed25519.SeedSize)), vsix)
	sig[63] |= 0xe0
	want(t, "an S that no key verifies", first(run(t, input(vsxtest.SigzipOf(sig), vsix, named))), signatures.StateInvalid,
		signatures.ReasonSignatureMismatch)
	want(t, "a short signature", first(run(t, input(vsxtest.SigzipOf(sig[:32]), vsix, named))), signatures.StateMalformed,
		signatures.ReasonContentUnreadable)
	want(t, "a .sigzip that is no zip", first(run(t, input([]byte("not a zip"), vsix, named))), signatures.StateMalformed,
		signatures.ReasonContentUnreadable)

	in := input(good, vsix, named)
	in.Limits.MaxContentSize = int64(len(vsix) - 1)
	want(t, "a .vsix above signatures.max_content_size", first(run(t, in)), signatures.StateUnsupported, signatures.ReasonLimitsExceeded)
	if got := pki.KeyID(named.Key); got != fp {
		t.Errorf("the fingerprint %s is not the key's PKIX SHA-256 %s", fp, got)
	}
}

func first(out scheme.Output, _ signatures.Signer) scheme.Output { return out }
