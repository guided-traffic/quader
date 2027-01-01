package sigstore

import (
	"bytes"
	"context"
	"crypto"
	"crypto/ecdsa"
	"crypto/ed25519"
	"crypto/rsa"
	"crypto/x509"
	"encoding/asn1"
	"encoding/hex"
	"fmt"
	"math/big"
	"strings"
	"time"

	protocommon "github.com/sigstore/protobuf-specs/gen/pb-go/common/v1"
	"github.com/sigstore/sigstore-go/pkg/root"
	"github.com/sigstore/sigstore/pkg/signature"
	"github.com/sigstore/sigstore/pkg/signature/options"

	"github.com/guided-traffic/quader/internal/signatures"
	"github.com/guided-traffic/quader/internal/signatures/anchors"
	"github.com/guided-traffic/quader/internal/signatures/scheme"
)

// The integrity check (R-SIG-006): the algorithms, the subject, the chain, the signature, the proofs of time, then the publisher
// statement (R-SIG-080).

// checkIntegrity runs the integrity check of o against the input; rd gains the key, the proofs and the evidence's parts.
func checkIntegrity(ctx context.Context, in scheme.Input, o *object, rd *reading) error {
	if err := checkContent(ctx, in, o); err != nil {
		return err
	}
	if err := checkSigned(in, o, rd); err != nil {
		return err
	}
	return checkPublisher(o, in.Publisher)
}

// checkContent is what the signature says of the subject: no weak algorithm, and it names the subject.
func checkContent(ctx context.Context, in scheme.Input, o *object) error {
	if err := checkAlgorithms(o, in.Limits); err != nil {
		return err
	}
	return checkSubject(ctx, o, in)
}

// checkSigned is who signed and when: the chain signs the leaf, the signature verifies, and every log entry and timestamp a trust root
// knows verifies against it.
func checkSigned(in scheme.Input, o *object, rd *reading) error {
	if err := checkChain(o); err != nil {
		return err
	}
	keys, err := checkSignature(o, in, rd)
	if err != nil {
		return err
	}
	return prove(o, rd, roots(in.Roots), keys)
}

// checkAlgorithms refuses a weak algorithm (unsupported, weak_algorithm: a hash below SHA-256, RSA below signatures' minimum) and an RSA key above the
// maximum (malformed, limits_exceeded), in every certificate the signature carries (R-SIG-013), and a leaf whose key the family verifies
// nothing with (unsupported, version_unsupported).
func checkAlgorithms(o *object, l scheme.Limits) error {
	for i, c := range o.certs {
		switch c.SignatureAlgorithm {
		case x509.SHA1WithRSA, x509.ECDSAWithSHA1, x509.DSAWithSHA1, x509.MD5WithRSA, x509.MD2WithRSA:
			return unsupported(signatures.ReasonWeakAlgorithm, "a certificate of the signature is signed with %s", c.SignatureAlgorithm)
		}
		var err error
		if _, isRSA := c.PublicKey.(*rsa.PublicKey); i == 0 || isRSA {
			err = checkKey(c.PublicKey, l)
		}
		if err != nil {
			return err
		}
	}
	return nil
}

// checkSubject checks that the signature names the subject and sets the artifact digest it is checked against: a message signature's
// digest is the subject's SHA-256, SHA-512 or SHA-384 (computed for the check, Q-SIG-8750) or, for cosign's simple signing, the payload's,
// whose docker-manifest-digest must be the subject; a statement must name the subject's SHA-256 or SHA-512 among its subjects (npm's
// provenance names the tarball by SHA-512).
func checkSubject(ctx context.Context, o *object, in scheme.Input) error {
	if o.legacy != nil {
		want := "sha256:" + hex.EncodeToString(in.Subject[:])
		if !strings.EqualFold(o.legacy.Critical.Image.DockerManifestDigest, want) {
			return invalid(signatures.ReasonSubjectMismatch, "the payload names the image %s, not %s", o.legacy.Critical.Image.DockerManifestDigest, want)
		}
		o.artifactAlg, o.artifactDigest = "sha256", o.digest
		return nil
	}
	if o.stmt != nil && in.Scheme == signatures.SchemePEP740 {
		return checkAttestationStatement(o, in)
	}
	if o.stmt != nil {
		return checkStatement(o, in)
	}
	var want []byte
	switch o.digestAlg {
	case protocommon.HashAlgorithm_SHA2_256:
		o.artifactAlg, want = "sha256", in.Subject[:]
	case protocommon.HashAlgorithm_SHA2_512:
		o.artifactAlg, want = "sha512", in.SubjectSHA512
	case protocommon.HashAlgorithm_SHA2_384:
		sum, err := subjectSHA384(ctx, in)
		if err != nil {
			return err
		}
		if sum == nil {
			return digestNotKept(o)
		}
		o.artifactAlg, want = "sha384", sum
	default:
		return digestNotKept(o)
	}
	if len(want) == 0 || !bytes.Equal(o.digest, want) {
		return invalid(signatures.ReasonDigestMismatch, "the signature's digest is not the digest of the content")
	}
	o.artifactDigest = want
	return nil
}

// digestNotKept is a message signature whose digest Quader cannot compare with the subject.
func digestNotKept(o *object) error {
	return unsupported(signatures.ReasonVersionUnsupported, "the message digest algorithm %s is not one Quader keeps of a subject", o.digestAlg)
}

// checkStatement looks for the subject among a statement's subjects, by SHA-256 first, then by SHA-512.
func checkStatement(o *object, in scheme.Input) error {
	want := map[string][]byte{"sha256": in.Subject[:]}
	if len(in.SubjectSHA512) > 0 {
		want["sha512"] = in.SubjectSHA512
	}
	for _, alg := range []string{"sha256", "sha512"} {
		w, ok := want[alg]
		if !ok {
			continue
		}
		for _, s := range o.stmt.Subject {
			if d, err := hex.DecodeString(s.Digest[alg]); err == nil && bytes.Equal(d, w) {
				o.artifactAlg, o.artifactDigest = alg, w
				return nil
			}
		}
	}
	return invalid(signatures.ReasonSubjectMismatch, "no subject of the statement is the content")
}

// checkChain checks that each certificate the signature carries is signed by the next: the chain signs the leaf (chain_broken). Whether
// the chain ends in a trusted root is the trust step's question (R-SIG-008).
func checkChain(o *object) error {
	for i := 0; i+1 < len(o.certs); i++ {
		if err := o.certs[i].CheckSignatureFrom(o.certs[i+1]); err != nil {
			return invalid(signatures.ReasonChainBroken, "the certificate %q is not signed by %q", signatures.NameText(o.certs[i].Subject), signatures.NameText(o.certs[i+1].Subject))
		}
	}
	return nil
}

// checkSignature verifies the signature with the leaf's key, or, for a bundle signed with a key, with a key of the input (the hint's key
// first). No key that verifies it: the signature is no_key and keeps what a key added later verifies it against (Q-SIG-23). It answers the
// trust material of the key the log entries are compared with.
func checkSignature(o *object, in scheme.Input, rd *reading) (root.TrustedMaterial, error) {
	if leaf := o.leaf(); leaf != nil {
		h, a := o.verifiedBy(leaf.PublicKey)
		if a != verifies {
			return nil, invalid(signatures.ReasonSignatureMismatch, "the signature does not verify with the certificate's key")
		}
		return nil, signedOver(o, rd, h)
	}
	rd.signedDigest = signedDigest(o)
	if o.stmt == nil {
		rd.digestAlg = o.artifactAlg
	}
	return checkKeySignature(o, in, rd)
}

// checkKeySignature verifies a key-signed bundle with the known keys: those its hint names first, then every other one. The hint is not
// signed, so it orders the keys and decides nothing: a key that verifies wins (Q-SIG-95520). Where none does, a named key Quader does not
// read makes the signature unsupported; else it is no_key, whose log entries are compared with the key the log recorded, and the reading
// says whether a named key was asked and refuted, which the trust step reads once it has asked the keys of every scope.
func checkKeySignature(o *object, in scheme.Input, rd *reading) (root.TrustedMaterial, error) {
	var named, others []anchors.ParsedKey
	for _, k := range in.Keys.Public {
		if HintNames(o.hint, k) {
			named = append(named, k)
		} else {
			others = append(others, k)
		}
	}
	var unread error
	refuted := false
	for i, k := range append(named, others...) {
		if err := checkKey(k.Key, in.Limits); err != nil {
			if i < len(named) {
				unread = err
			}
			continue
		}
		h, a := o.verifiedBy(k.Key)
		if a != verifies {
			refuted = refuted || (i < len(named) && a == refutes)
			continue
		}
		tm, err := keyMaterial(o, k.Key)
		if err != nil {
			return nil, err
		}
		keyFound(rd, k)
		return tm, signedOver(o, rd, h)
	}
	if unread != nil {
		return nil, unread
	}
	rd.noKey, rd.refuted, rd.laterDigests = true, refuted, o.laterDigests()
	detail := "no known key verifies this signature yet"
	if refuted {
		detail = "the signature does not verify with the key its hint names"
	}
	rd.signer.Detail = joinDetail(rd.signer.Detail, detail)
	return loggedKeyMaterial(o, in.Limits)
}

// keyFound records the key that verified a key-signed bundle.
func keyFound(rd *reading, k anchors.ParsedKey) {
	id := k.SHA256
	if id == "" {
		id = keyID(k.Key)
	}
	rd.key = k.Key
	rd.signer.KeyID, rd.signer.Algorithm = id, algorithmName(k.Key)
	rd.keyIDs = appendUnique(rd.keyIDs, id)
	if k.KeyID != "" {
		rd.keyIDs = appendUnique(rd.keyIDs, k.KeyID)
	}
}

// keyMaterial is trust material that holds one key under the bundle's hint, as sigstore-go asks for it to compare a log entry's key with.
// Only the key counts: one sigstore-go pairs with no hash of its own, an RSA key of an unusual size, is carried with SHA-256.
func keyMaterial(o *object, pub crypto.PublicKey) (root.TrustedMaterial, error) {
	var opts []signature.LoadOption
	if o.stmt == nil {
		opts = append(opts, options.WithED25519ph())
	}
	v, err := signature.LoadDefaultVerifier(pub, opts...)
	if err != nil {
		v, err = signature.LoadVerifier(pub, crypto.SHA256)
	}
	if err != nil {
		return nil, fmt.Errorf("sigstore: the key cannot verify: %w", err)
	}
	ek := root.NewExpiringKey(v, time.Time{}, time.Time{})
	return root.NewTrustedPublicKeyMaterialFromMapping(map[string]*root.ExpiringKey{o.hint: ek}), nil
}

// loggedKeyMaterial is the key a log entry of a no_key bundle recorded: the entry is checked for its own consistency with the bundle
// (its signature and digest), which proves when it was logged and nothing about who signed.
//
// The hash the logged key verifies over is the one the entry names, so a bundle converted from cosign's older layout takes it. A key the
// check takes no signature of is compared and not tried.
func loggedKeyMaterial(o *object, l scheme.Limits) (root.TrustedMaterial, error) {
	entries, err := o.b.TlogEntries()
	if err != nil || len(entries) == 0 {
		return nil, nil //nolint:nilerr // prove reports an entry that does not parse
	}
	pub, ok := entries[0].PublicKey().(crypto.PublicKey)
	if !ok || pub == nil {
		return nil, nil
	}
	if _, isCert := pub.(*x509.Certificate); isCert {
		return nil, nil
	}
	tm, err := keyMaterial(o, pub)
	if err != nil {
		return nil, nil //nolint:nilerr // a key sigstore-go does not load compares with nothing
	}
	if checkKey(pub, l) != nil {
		return tm, nil //nolint:nilerr // the refused key is only compared with the entry's
	}
	if h, a := o.verifiedBy(pub); a == verifies && h != 0 {
		return tm, o.nameHash(h)
	}
	return tm, nil
}

// signedDigest is what a key signature commits to (Q-SIG-23): a message signature's digest, or the SHA-256 of a DSSE envelope's
// pre-authentication encoding.
func signedDigest(o *object) []byte {
	if o.stmt == nil {
		return o.digest
	}
	return sha256Of(o.signedBytes())
}

// keyKind is the kind of a key signature for the evidence: by the key when one verified it, else by the signature's encoding (an ASN.1
// pair of integers is ECDSA, 64 bytes Ed25519, anything else RSA PKCS #1 v1.5, cosign's default).
func keyKind(sig []byte, pub crypto.PublicKey) string {
	switch pub.(type) {
	case *ecdsa.PublicKey:
		return "ecdsa"
	case *rsa.PublicKey:
		return "rsa-pkcs1v15"
	case ed25519.PublicKey:
		return "ed25519"
	}
	var rs struct{ R, S *big.Int }
	if rest, err := asn1.Unmarshal(sig, &rs); err == nil && len(rest) == 0 {
		return "ecdsa"
	}
	if len(sig) == ed25519.SignatureSize {
		return "ed25519"
	}
	return "rsa-pkcs1v15"
}

// roots parses the trust roots of the check; a root that does not parse knows nothing and is skipped (the anchor's save validated it).
func roots(in []scheme.SigstoreRoot) []*root.TrustedRoot {
	var out []*root.TrustedRoot
	for _, r := range in {
		if tr, err := parseRoot(r.TrustedRoot); err == nil {
			out = append(out, tr)
		}
	}
	return out
}

func appendUnique(s []string, v string) []string {
	for _, x := range s {
		if x == v {
			return s
		}
	}
	return append(s, v)
}

func joinDetail(a, b string) string {
	if a == "" {
		return b
	}
	return a + "; " + b
}
