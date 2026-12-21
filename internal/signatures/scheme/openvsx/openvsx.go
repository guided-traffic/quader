// Package openvsx verifies openvsx-ed25519 (signatures.md R-SIG-006, formats/vsx.md R-VSX-015): Open VSX's registry signature of a
// .vsix, pure Ed25519 (RFC 8032) over the whole file, with the leaf internal/formats/vsx/sigzip that a remote's fill checks it with.
//
//	object   the version's .sigzip as the remote stores it; only its member .signature.sig is read, 64 bytes
//	subject  the .vsix, read once and written through one verifier per key, since pure Ed25519 hashes the key into the digest of the
//	         message: no digest is kept that a key added later could verify (signatures.md R-SIG-006, Q-VSX-66)
//	keys     the Ed25519 keys it is handed: the key the remote stored for the version's publicKey (an upstream's announced key, which
//	         leaves the signature untrusted) and those of the anchors. One that verifies makes the signature valid; none leaves it
//	         no_key, as a public-key signature that names no key (Q-SIG-115)
package openvsx

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"io"

	"github.com/guided-traffic/quader/internal/formats/untrusted"
	"github.com/guided-traffic/quader/internal/formats/vsx/sigzip"
	"github.com/guided-traffic/quader/internal/signatures"
	"github.com/guided-traffic/quader/internal/signatures/anchors"
	"github.com/guided-traffic/quader/internal/signatures/scheme"
	"github.com/guided-traffic/quader/internal/signatures/scheme/rawkey"
	"github.com/guided-traffic/quader/internal/signatures/scheme/rawkey/pki"
)

// Check reads and checks one Open VSX signature. An error is a check that could not run (it wraps [scheme.ErrTransient]); every other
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

// candidate is a key the check tries, with the verifier the .vsix is written through.
type candidate struct {
	key anchors.ParsedKey
	v   *sigzip.Verifier
}

func check(ctx context.Context, in scheme.Input, rd *pki.Reading) (scheme.Output, error) {
	obj, err := pki.Object(ctx, in)
	if err != nil {
		return scheme.Output{}, err
	}
	sig, err := readSignature(ctx, obj)
	if err != nil {
		return scheme.Output{}, err
	}
	rd.Parts = 1
	rd.Signer.Algorithm = "Ed25519"
	var cands []candidate
	for _, k := range in.Keys.Public {
		pub, ok := k.Key.(ed25519.PublicKey)
		if !ok || rawkey.Expired(k, in.ReceivedAt) {
			continue
		}
		key, err := sigzip.KeyOf(pub)
		if err != nil {
			continue
		}
		v, err := sigzip.NewVerifier(key, sig)
		if err != nil {
			// A signature whose S is not canonical verifies with no key and no content.
			return scheme.Output{}, pki.Invalid(signatures.ReasonSignatureMismatch, "the signature is no Ed25519 signature any key verifies")
		}
		cands = append(cands, candidate{key: k, v: v})
	}
	if len(cands) == 0 {
		rd.Detail("no known Ed25519 key, so the signature is not checked yet")
		return pki.Answer(rd, signatures.StateNoKey, nil), nil
	}
	if err := stream(ctx, in, cands); err != nil {
		return scheme.Output{}, err
	}
	for _, c := range cands {
		if c.v.Verify() == nil {
			keyFound(rd, c.key)
			return pki.Answer(rd, signatures.StateValid, nil), nil
		}
	}
	rd.Detail("no known key verifies this signature")
	return pki.Answer(rd, signatures.StateNoKey, nil), nil
}

// readSignature reads the 64 bytes of .signature.sig: a .sigzip the zip reader refuses or without the member is malformed
// (content_unreadable), one beyond the bounds of sigzip malformed (limits_exceeded), a signature of another length malformed.
func readSignature(ctx context.Context, obj []byte) ([]byte, error) {
	sig, err := sigzip.Read(ctx, bytes.NewReader(obj), int64(len(obj)), untrusted.DefaultLimits())
	switch {
	case untrusted.IsTooLarge(err):
		return nil, pki.TooLarge("the .sigzip is beyond the bounds Quader reads it within")
	case err != nil && ctx.Err() != nil:
		return nil, pki.Transient(ctx.Err())
	case err != nil:
		return nil, pki.Malformed("the object is no .sigzip with a .signature.sig")
	case len(sig) != sigzip.SignatureSize:
		return nil, pki.Malformed("the .signature.sig is %d bytes, not an Ed25519 signature of 64", len(sig))
	}
	return sig, nil
}

// stream writes the subject, the .vsix, once through every candidate's verifier, bounded by signatures.max_content_size.
func stream(ctx context.Context, in scheme.Input, cands []candidate) error {
	c, err := pki.Open(ctx, in, in.Subject)
	if err != nil {
		return err
	}
	if c.Size() > in.Limits.MaxContentSize {
		return pki.Unsupported(signatures.ReasonLimitsExceeded, "the .vsix is %d bytes, more than signatures.max_content_size", c.Size())
	}
	r, err := c.Reader()
	if err != nil {
		return pki.Transient(err)
	}
	defer func() { _ = r.Close() }()
	ws := make([]io.Writer, len(cands))
	for i, c := range cands {
		ws[i] = c.v
	}
	if _, err := io.Copy(io.MultiWriter(ws...), &ctxReader{ctx: ctx, r: r}); err != nil {
		if ctx.Err() != nil {
			return pki.Transient(ctx.Err())
		}
		return pki.Transient(err)
	}
	return nil
}

// keyFound records the key that verified the signature: its fingerprint, the SHA-256 of its PKIX DER, and its ID as Open VSX names it
// in a version's publicKey where the store named one (the fingerprint otherwise).
func keyFound(rd *pki.Reading, k anchors.ParsedKey) {
	fp := k.SHA256
	if fp == "" {
		fp = pki.KeyID(k.Key)
	}
	rd.Signer.Fingerprint, rd.Signer.KeyID = fp, fp
	if k.KeyID != "" {
		rd.Signer.KeyID = k.KeyID
	}
	rd.AddKeyID(fp)
	rd.AddKeyID(k.KeyID)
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
