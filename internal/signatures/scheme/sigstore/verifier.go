package sigstore

import (
	"context"
	"crypto"
	"crypto/ed25519"
	"crypto/rsa"
	"crypto/sha512"
	"errors"

	"github.com/secure-systems-lab/go-securesystemslib/dsse"
	protobundle "github.com/sigstore/protobuf-specs/gen/pb-go/bundle/v1"
	protocommon "github.com/sigstore/protobuf-specs/gen/pb-go/common/v1"
	"github.com/sigstore/sigstore-go/pkg/bundle"
	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/proto"

	"github.com/guided-traffic/quader/internal/signatures"
	"github.com/guided-traffic/quader/internal/signatures/scheme"
	"github.com/guided-traffic/quader/internal/signatures/scheme/rawkey"
	"github.com/guided-traffic/quader/internal/signatures/scheme/rawkey/pki"
)

// The signature step of the family (R-SIG-006, Q-SIG-8750). sigstore-go's default verifier pairs each curve with one hash, and signers do
// not all follow it: a message signature is verified over the digest its bundle names, an envelope and cosign's simple-signing payload,
// which name no hash, over the hashes a signer's key is used with (pki.SigningHashes). The trust step takes the same ones.

// verifiedBy verifies the signature of o with pub and answers the hash it is over: 0 for Ed25519 over the bytes themselves.
func (o *object) verifiedBy(pub crypto.PublicKey) (crypto.Hash, bool) {
	msg, named := o.signedBytes(), o.artifactAlg
	if k, ok := pub.(ed25519.PublicKey); ok {
		if msg != nil {
			return 0, ed25519.Verify(k, msg, o.sig)
		}
		// The pre-hashed form, the one Sigstore gives an Ed25519 message signature.
		ph := &ed25519.Options{Hash: crypto.SHA512}
		return crypto.SHA512, named == pki.HashKey(crypto.SHA512) && ed25519.VerifyWithOptions(k, o.artifactDigest, o.sig, ph) == nil
	}
	kind := keyKind(o.sig, pub)
	if msg == nil {
		_, ok := rawkey.Verify(kind, pub, named, o.artifactDigest, o.sig)
		return pki.HashOf(named), ok
	}
	for _, h := range pki.SigningHashes(pub) {
		if _, ok := rawkey.Verify(kind, pub, pki.HashKey(h), digestOf(h, msg), o.sig); ok {
			return h, true
		}
	}
	return 0, false
}

// signedBytes are the bytes a signature that names no hash is made over: an envelope's pre-authentication encoding or cosign's
// simple-signing payload; nil for a message signature, whose digest the bundle names.
func (o *object) signedBytes() []byte {
	switch {
	case o.stmt != nil:
		return dsse.PAE(o.payloadType, o.payload)
	case o.legacy != nil:
		return o.payload
	}
	return nil
}

func digestOf(h crypto.Hash, b []byte) []byte {
	w := h.New()
	w.Write(b)
	return w.Sum(nil)
}

// signedOver keeps the hash the signature verified over where the format names none: the signer's, the committed digest's and the one a
// bundle converted from cosign's older layout names.
func signedOver(o *object, rd *reading, h crypto.Hash) error {
	msg := o.signedBytes()
	if msg == nil || h == 0 {
		return nil
	}
	rd.signer.HashAlgorithm = pki.HashName(h)
	if o.leaf() == nil {
		rd.signedDigest, rd.digestAlg = digestOf(h, msg), pki.HashKey(h)
	}
	return o.nameHash(h)
}

// protoHash is the bundle's name of a hash a signature of the family is over.
func protoHash(h crypto.Hash) protocommon.HashAlgorithm {
	switch h {
	case crypto.SHA256:
		return protocommon.HashAlgorithm_SHA2_256
	case crypto.SHA384:
		return protocommon.HashAlgorithm_SHA2_384
	case crypto.SHA512:
		return protocommon.HashAlgorithm_SHA2_512
	}
	return protocommon.HashAlgorithm_HASH_ALGORITHM_UNSPECIFIED
}

// nameHash makes the bundle converted from cosign's older layout name the payload's digest by h: its log entry names the hash the signer
// used, and the trust step reads the digest from the bundle. The conversion names SHA-256, before any key is known.
func (o *object) nameHash(h crypto.Hash) error {
	if o.legacy == nil || o.digestAlg == protoHash(h) {
		return nil
	}
	pb, ok := proto.Clone(o.b.Bundle).(*protobundle.Bundle)
	if !ok || pb.GetMessageSignature() == nil {
		return malformed("the converted bundle holds no message signature")
	}
	digest := digestOf(h, o.payload)
	pb.GetMessageSignature().MessageDigest = &protocommon.HashOutput{Algorithm: protoHash(h), Digest: digest}
	b, err := bundle.NewBundle(pb)
	if err != nil {
		return malformed("the converted bundle is not valid: %s", err.Error())
	}
	data, err := protojson.Marshal(pb)
	if err != nil {
		return malformed("the converted bundle does not encode")
	}
	o.b, o.json, o.digest, o.digestAlg = b, data, digest, protoHash(h)
	o.artifactAlg, o.artifactDigest = pki.HashKey(h), digest
	return nil
}

// laterDigests are the digests of the signed bytes that a key added later may need beside their SHA-256 (scheme.KeyEvidence); nil for a
// message signature, whose one digest the bundle names.
func (o *object) laterDigests() map[string][]byte {
	msg := o.signedBytes()
	if msg == nil {
		return nil
	}
	out := map[string][]byte{}
	for _, h := range []crypto.Hash{crypto.SHA384, crypto.SHA512} {
		out[pki.HashKey(h)] = digestOf(h, msg)
	}
	return out
}

// checkKey refuses a key the family verifies nothing with: a key no scheme takes (pki.KeyRefusal), and an RSA key of a size Sigstore
// defines no signature for, which sigstore-go's checks of the log entry and of the trust step could not load.
func checkKey(pub crypto.PublicKey, l scheme.Limits) error {
	if err := boundKey(pub, l); err != nil {
		return err
	}
	if k, ok := pub.(*rsa.PublicKey); ok {
		switch bits := k.N.BitLen(); bits {
		case 2048, 3072, 4096:
		default:
			return unsupported(signatures.ReasonVersionUnsupported, "an RSA key of %d bits, which Quader does not read in a Sigstore signature", bits)
		}
	}
	return nil
}

// boundKey is pki.CheckKey as this scheme's refusal.
func boundKey(pub crypto.PublicKey, l scheme.Limits) error {
	switch reason, detail := pki.KeyRefusal(pub, l); reason {
	case "":
		return nil
	case signatures.ReasonLimitsExceeded:
		return tooLarge("%s", detail)
	default:
		return unsupported(reason, "%s", detail)
	}
}

// subjectSHA384 hashes the subject's stored content, which Quader keeps no SHA-384 of, within signatures.max_content_size; nil for a
// content past the bound or not stored.
func subjectSHA384(ctx context.Context, in scheme.Input) ([]byte, error) {
	h := sha512.New384()
	err := pki.Stream(ctx, in, in.Subject, h)
	switch {
	case errors.Is(err, scheme.ErrTransient):
		return nil, err
	case err != nil:
		return nil, nil //nolint:nilerr // nil is the answer: the caller names the hash as one it cannot compare
	}
	return h.Sum(nil), nil
}
