// Package gemx509 verifies gem-x509 (signatures.md R-SIG-006, formats/rubygems.md R-GEMS-027): the signatures a signed .gem carries
// beside its entries, as `gem build` writes them with the key of `gem cert`, with the standard library.
//
//	object   one <entry>.sig of the gem as the gem holds it (the detector names data.tar.gz.sig); the check reads them all
//	subject  the .gem: the check reads it with the reader of a push (gemfile.Read), which holds every entry to the digests
//	         checksums.yaml.gz names
//	chain    the specification's cert_chain, PEM, root first and signer last: the signer's key verifies each <entry>.sig over the
//	         SHA-256 digest of its entry, hashed with SHA-256 again as RubyGems' Gem::Security::Signer#sign hands the digest to
//	         OpenSSL::PKey#sign; metadata.gz and data.tar.gz must be signed
//	trust    by a public-key anchor holding the signer's key (the evidence's key): a gem's certificate carries no extended key use, so no
//	         CA anchor knows it (signatures.md Q-SIG-117); the chain and its validity are shown, not judged (formats/rubygems.md H-4233)
package gemx509

import (
	"bytes"
	"context"
	"crypto"
	"crypto/ecdsa"
	"crypto/ed25519"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/hex"
	"encoding/pem"
	"errors"
	"io"
	"sort"
	"strconv"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats/rubygems/gemfile"
	"github.com/guided-traffic/quader/internal/formats/untrusted"
	"github.com/guided-traffic/quader/internal/signatures"
	"github.com/guided-traffic/quader/internal/signatures/scheme"
	"github.com/guided-traffic/quader/internal/signatures/scheme/rawkey"
	"github.com/guided-traffic/quader/internal/signatures/scheme/rawkey/pki"
)

// Check reads and checks the signatures of one signed gem. An error is a check that could not run (it wraps [scheme.ErrTransient]);
// every other outcome is the Output's Result.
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
	g, err := readGem(ctx, in)
	if err != nil {
		return scheme.Output{}, err
	}
	if err := signedAsRubyGems(g, obj); err != nil {
		return scheme.Output{}, err
	}
	rd.Parts = 1
	chain, err := signerChain(g.Spec.CertChain, in.Limits, rd)
	if err != nil {
		return scheme.Output{}, err
	}
	pki.ChainSigner(chain, &rd.Signer)
	for _, id := range pki.CertificateKeyIDs(chain) {
		rd.AddKeyID(id)
	}
	leaf := chain[0]
	kind, err := keyKind(leaf.PublicKey)
	if err != nil {
		return scheme.Output{}, err
	}
	keyID := pki.KeyID(leaf.PublicKey)
	rd.Signer.KeyID, rd.Signer.HashAlgorithm = keyID, pki.HashName(crypto.SHA256)
	rd.AddKeyID(keyID)
	shown(chain, in, rd)
	for _, name := range signedEntries(g) {
		if _, ok := rawkey.Verify(kind, leaf.PublicKey, "sha256", signedDigest(g, name), g.Signatures[name]); !ok {
			return scheme.Output{}, pki.Invalid(signatures.ReasonSignatureMismatch, "the signer's key does not verify %s.sig", name)
		}
	}
	rd.SignedDigest, rd.DigestAlg = signedDigest(g, gemfile.Data), "sha256"
	ev := &scheme.Evidence{
		Chain: pki.DERs(chain),
		Key:   &scheme.KeyEvidence{Kind: kind, Signature: g.Signatures[gemfile.Data], KeyID: keyID, Hash: "sha256"},
	}
	return pki.Answer(rd, signatures.StateValid, ev), nil
}

// readGem reads the subject as a push reads a .gem: an entry whose digest is not the one checksums.yaml.gz names is digest_mismatch, a
// file the reader refuses is malformed, a gem beyond signatures.max_content_size or the reader's bounds is not read.
func readGem(ctx context.Context, in scheme.Input) (gemfile.Gem, error) {
	blob := in.ContentBlob
	if blob == ([32]byte{}) {
		blob = in.Subject
	}
	c, err := pki.Open(ctx, in, blob)
	if err != nil {
		return gemfile.Gem{}, err
	}
	if c.Size() > in.Limits.MaxContentSize {
		return gemfile.Gem{}, pki.Unsupported(signatures.ReasonLimitsExceeded, "the gem is %d bytes, more than signatures.max_content_size", c.Size())
	}
	r, err := c.Reader()
	if err != nil {
		return gemfile.Gem{}, pki.Transient(err)
	}
	defer r.Close()
	g, err := gemfile.Read(ctx, &ctxReader{ctx: ctx, r: r}, untrusted.Limits{})
	switch {
	case errors.Is(err, gemfile.ErrChecksum):
		return gemfile.Gem{}, pki.Invalid(signatures.ReasonDigestMismatch, "an entry of the gem is not the one checksums.yaml.gz names")
	case untrusted.IsTooLarge(err):
		return gemfile.Gem{}, pki.Unsupported(signatures.ReasonLimitsExceeded, "the gem is beyond the bounds of its reader")
	case errs.KindOf(err) == errs.Unprocessable:
		return gemfile.Gem{}, pki.Malformed("the subject is no .gem RubyGems reads")
	case err != nil:
		if ctx.Err() != nil {
			return gemfile.Gem{}, pki.Transient(ctx.Err())
		}
		return gemfile.Gem{}, pki.Transient(err)
	}
	return g, nil
}

// signedAsRubyGems refuses a gem RubyGems would not take as signed: the object must be one of its signatures, and metadata.gz and
// data.tar.gz must carry one (Gem::Package#verify asks for both under a policy that verifies data).
func signedAsRubyGems(g gemfile.Gem, obj []byte) error {
	found := false
	for _, sig := range g.Signatures {
		found = found || bytes.Equal(sig, obj)
	}
	if !found {
		return pki.Malformed("the object is none of the gem's signatures")
	}
	for _, name := range []string{gemfile.Metadata, gemfile.Data} {
		if len(g.Signatures[name]) == 0 {
			return pki.Malformed("the gem signs some entries and not %s", name)
		}
	}
	return nil
}

// signerChain parses cert_chain (root first, signer last) into a chain leaf first. A chain longer than signatures.max_chain is cut to the
// certificates nearest the signer, and the cut is said; a PEM block that is no certificate is malformed.
func signerChain(pems []string, l scheme.Limits, rd *pki.Reading) ([]*x509.Certificate, error) {
	if len(pems) == 0 {
		return nil, pki.Malformed("the gem carries signatures and its specification's cert_chain is empty")
	}
	if len(pems) > l.MaxChain {
		rd.Detail("cert_chain holds " + strconv.Itoa(len(pems)) + " certificates; the " + strconv.Itoa(l.MaxChain) + " nearest the signer are read")
		pems = pems[len(pems)-l.MaxChain:]
	}
	ders := make([][]byte, 0, len(pems))
	for i := len(pems) - 1; i >= 0; i-- {
		b, _ := pem.Decode([]byte(pems[i]))
		if b == nil || b.Type != "CERTIFICATE" {
			return nil, pki.Malformed("an entry of cert_chain is no PEM certificate")
		}
		ders = append(ders, b.Bytes)
	}
	return pki.ParseChain(ders, l)
}

// keyKind is the kind of signature a signer's key makes as RubyGems signs: RSA PKCS #1 v1.5 or ECDSA. RubyGems hands OpenSSL a digest to
// sign, which an Ed25519 key refuses.
func keyKind(pub crypto.PublicKey) (string, error) {
	switch pub.(type) {
	case *rsa.PublicKey:
		return rawkey.KindRSAPKCS1v5, nil
	case *ecdsa.PublicKey:
		return rawkey.KindECDSA, nil
	case ed25519.PublicKey:
		return "", pki.Unsupported(signatures.ReasonVersionUnsupported, "an Ed25519 signer, which RubyGems does not sign with")
	}
	return "", pki.Unsupported(signatures.ReasonWeakAlgorithm, "a signer's key of a kind Quader does not accept (%T)", pub)
}

// shown says what the trust step does not judge of the chain (H-4233): whether each certificate is issued by the next, and whether the
// signer's certificate was valid when the gem was received.
func shown(chain []*x509.Certificate, in scheme.Input, rd *pki.Reading) {
	if err := pki.ChainSigns(chain); err != nil {
		rd.Detail("the chain does not sign itself: " + refusalDetail(err))
	}
	leaf := chain[0]
	if !in.ReceivedAt.IsZero() && (in.ReceivedAt.Before(leaf.NotBefore) || in.ReceivedAt.After(leaf.NotAfter)) {
		rd.Detail("the signer's certificate was not valid when the gem was received")
	}
}

// signedEntries are the entries the gem signs, in a fixed order.
func signedEntries(g gemfile.Gem) []string {
	out := make([]string, 0, len(g.Signatures))
	for name := range g.Signatures {
		out = append(out, name)
	}
	sort.Strings(out)
	return out
}

// signedDigest is the digest a signer's key signs for an entry: the SHA-256 of the entry's SHA-256 digest, as OpenSSL::PKey#sign hashes
// the digest RubyGems hands it.
func signedDigest(g gemfile.Gem, name string) []byte {
	for _, e := range g.Entries {
		if e.Name != name {
			continue
		}
		d, err := hex.DecodeString(e.Digests[gemfile.SHA256])
		if err != nil {
			return nil
		}
		s := sha256.Sum256(d)
		return s[:]
	}
	return nil
}

func refusalDetail(err error) string {
	var r *pki.Refusal
	if errors.As(err, &r) {
		return r.Detail
	}
	return err.Error()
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
