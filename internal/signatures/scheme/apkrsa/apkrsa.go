// Package apkrsa verifies apk-rsa (signatures.md R-SIG-006, formats/alpine.md R-APK-024): the RSA PKCS #1 v1.5 signature of a v2 apk
// package, as abuild-sign writes it into a signature member .SIGN.<type>.<key file> ahead of the package's control member, with the
// standard library.
//
//	object   the signature member's compressed bytes as the package holds them; its type names the hash (RSA SHA-1, RSA256 SHA-256,
//	         RSA512 SHA-512; DSA is unsupported) and its key file name is a hint, never a proof
//	content  the package's control member, compressed (locator apk-control): the check reads the package, holds its data member to
//	         the SHA-256 the control member's datahash names and hashes the control member with the type's hash (signatures.md
//	         Q-SIG-512)
//	keys     every RSA key it is handed is tried; one that verifies makes the signature valid, none leaves it no_key with the digest it
//	         commits to, which the trust step verifies with an anchor's key ([rawkey.Verify])
package apkrsa

import (
	"context"
	"crypto"
	"crypto/rsa"
	"errors"
	"io"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats/apk/apkfile"
	"github.com/guided-traffic/quader/internal/formats/untrusted"
	"github.com/guided-traffic/quader/internal/signatures"
	"github.com/guided-traffic/quader/internal/signatures/anchors"
	"github.com/guided-traffic/quader/internal/signatures/scheme"
	"github.com/guided-traffic/quader/internal/signatures/scheme/rawkey"
	"github.com/guided-traffic/quader/internal/signatures/scheme/rawkey/pki"
)

// LocatorControl is the content of an apk-rsa signature: the control member of the package (formats.SignatureLocatorAPKControl).
const LocatorControl = "apk-control"

// maxSignature bounds the RSA signature: 1024 bytes for a key of 8192 bits, the most R-SIG-013 accepts.
const maxSignature = 1024

// Check reads and checks one apk-rsa signature. An error is a check that could not run (it wraps [scheme.ErrTransient]); every other
// outcome is the Output's Result.
func Check(ctx context.Context, in scheme.Input) (scheme.Output, error) {
	in.Limits = pki.Limits(in.Limits)
	rd := pki.NewReading(in)
	out, err := check(ctx, in, rd)
	if err != nil {
		return pki.Refused(in, rd, err)
	}
	return out, nil
}

func check(ctx context.Context, in scheme.Input, rd *pki.Reading) (scheme.Output, error) {
	obj, err := pki.Object(ctx, in)
	if err != nil {
		return scheme.Output{}, err
	}
	sig, err := apkfile.ParseSignatureMember(obj)
	if err != nil {
		if untrusted.IsTooLarge(err) {
			return scheme.Output{}, pki.TooLarge("the signature member is larger than apk reads")
		}
		return scheme.Output{}, pki.Malformed("the object is not a signature member of an apk package")
	}
	rd.Parts = 1
	rd.Signer.Algorithm = "RSA"
	rd.Detail("the package names the key file " + sig.KeyName)
	h, err := sig.Hash()
	if err != nil {
		return scheme.Output{}, pki.Unsupported(signatures.ReasonSchemeUnknown, "a %s signature, which Quader does not verify", sig.Type)
	}
	if len(sig.Value) == 0 || len(sig.Value) > maxSignature {
		return scheme.Output{}, pki.Malformed("the signature member holds no RSA signature")
	}
	if in.ContentLocator != LocatorControl {
		return scheme.Output{}, pki.Malformed("the content's locator %q is not the package's control member", in.ContentLocator)
	}
	sum, err := controlDigest(ctx, in, h)
	if err != nil {
		return scheme.Output{}, err
	}
	hashKey := pki.HashKey(h)
	rd.SignedDigest, rd.DigestAlg = sum, hashKey
	rd.Signer.HashAlgorithm = pki.HashName(h)
	ev := &scheme.Evidence{Key: &scheme.KeyEvidence{Kind: rawkey.KindRSAPKCS1v5, Signature: sig.Value, Hash: hashKey}}
	for _, k := range in.Keys.Public {
		if _, ok := k.Key.(*rsa.PublicKey); !ok || rawkey.Expired(k, in.ReceivedAt) || pki.CheckKey(k.Key, in.Limits) != nil {
			continue
		}
		if _, ok := rawkey.Verify(rawkey.KindRSAPKCS1v5, k.Key, hashKey, sum, sig.Value); ok {
			keyFound(rd, k)
			return pki.Answer(rd, signatures.StateValid, ev), nil
		}
	}
	rd.Detail("no known key verifies this signature yet")
	return pki.Answer(rd, signatures.StateNoKey, ev), nil
}

// controlDigest reads the package of the content and answers the digest of its compressed control member under h, after the read held
// the data member to the SHA-256 the control member's datahash names: the control member covers the data only through it (Q-SIG-512).
// A data member another than datahash names is digest_mismatch; a file that is no v2 package is malformed.
func controlDigest(ctx context.Context, in scheme.Input, h crypto.Hash) ([]byte, error) {
	blob := in.ContentBlob
	if blob == ([32]byte{}) {
		blob = in.Subject
	}
	c, err := pki.Open(ctx, in, blob)
	if err != nil {
		return nil, err
	}
	if c.Size() > in.Limits.MaxContentSize {
		return nil, pki.Unsupported(signatures.ReasonLimitsExceeded, "the package is %d bytes, more than signatures.max_content_size", c.Size())
	}
	r, err := c.Reader()
	if err != nil {
		return nil, pki.Transient(err)
	}
	defer r.Close()
	pkg, err := apkfile.Read(&ctxReader{ctx: ctx, r: r}, untrusted.Limits{})
	switch {
	case errors.Is(err, apkfile.ErrDataHash):
		return nil, pki.Invalid(signatures.ReasonDigestMismatch, "the data member is not the one the control member's datahash names")
	case untrusted.IsTooLarge(err):
		return nil, pki.Unsupported(signatures.ReasonLimitsExceeded, "the package is beyond the bounds of its reader")
	case errs.KindOf(err) == errs.Unprocessable:
		return nil, pki.Malformed("the content is no v2 apk package")
	case err != nil:
		if ctx.Err() != nil {
			return nil, pki.Transient(ctx.Err())
		}
		return nil, pki.Transient(err)
	}
	switch h {
	case crypto.SHA1:
		return pkg.Control.SHA1, nil
	case crypto.SHA256:
		return pkg.Control.SHA256, nil
	}
	return pkg.Control.SHA512, nil
}

// keyFound records the key that verified a signature: its SHA-256 and its algorithm.
func keyFound(rd *pki.Reading, k anchors.ParsedKey) {
	id := k.SHA256
	if id == "" {
		id = pki.KeyID(k.Key)
	}
	rd.Signer.KeyID, rd.Signer.Algorithm = id, pki.AlgorithmName(k.Key)
	rd.AddKeyID(id)
}

// ctxReader stops a read when the check's context ends.
type ctxReader struct {
	ctx context.Context
	r   io.Reader
}

func (c *ctxReader) Read(p []byte) (int, error) {
	if err := c.ctx.Err(); err != nil {
		return 0, err
	}
	return c.r.Read(p)
}
