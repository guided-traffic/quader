package openpgp

import (
	"context"
	"crypto/sha256"
	"crypto/sha3"
	"crypto/sha512"
	"encoding/hex"
	"errors"
	"hash"
	"io"

	"github.com/guided-traffic/quader/internal/formats/rpm/rpmfile"
	"github.com/guided-traffic/quader/internal/signatures"
	"github.com/guided-traffic/quader/internal/signatures/scheme"
	"github.com/guided-traffic/quader/internal/signatures/scheme/rawkey/pki"
)

// locatorRPMHeader is the content of an RPM package's header signature (signatures.md Q-SIG-510, formats/rpm.md R-RPM-030).
const locatorRPMHeader = "rpm-header"

// rpmHeader writes the header of an RPM package into w, the bytes rpm's header signatures sign (RSAHEADER, DSAHEADER, OPENPGP), after it
// held the rest of the file, the payload as stored, to every payload digest the header names: the header covers the payload only through
// them (signatures.md Q-SIG-510). A package whose header names no digest Quader computes is unsupported (version_unsupported, rpm before
// 4.14), a payload another digest than the header's is digest_mismatch, a file that is no package rpmfile reads is malformed.
func rpmHeader(ctx context.Context, in scheme.Input, w io.Writer) error {
	blob := in.ContentBlob
	if blob == ([32]byte{}) {
		blob = in.Subject
	}
	c, err := pki.Open(ctx, in, blob)
	if err != nil {
		return err
	}
	size := c.Size()
	if size > in.Limits.MaxContentSize {
		return pki.Unsupported(signatures.ReasonLimitsExceeded, "the package is %d bytes, more than signatures.max_content_size", size)
	}
	ra, err := c.ReaderAt()
	if err != nil {
		return pki.Transient(err)
	}
	pkg, err := rpmfile.Read(&ctxReader{ctx: ctx, r: io.NewSectionReader(ra, 0, size)})
	switch {
	case errors.Is(err, rpmfile.ErrMalformed):
		return pki.Malformed("the content is no RPM package: %v", err)
	case err != nil:
		return transient(ctx, err)
	}
	if err := checkPayload(ctx, pkg, io.NewSectionReader(ra, pkg.HeaderEnd, size-pkg.HeaderEnd)); err != nil {
		return err
	}
	if _, err := io.Copy(w, &ctxReader{ctx: ctx, r: io.NewSectionReader(ra, pkg.HeaderStart, pkg.HeaderEnd-pkg.HeaderStart)}); err != nil {
		return transient(ctx, err)
	}
	return nil
}

// checkPayload hashes the payload once with every algorithm of the header's payload digests and compares each.
func checkPayload(ctx context.Context, pkg *rpmfile.Package, payload io.Reader) error {
	sums := map[string]hash.Hash{}
	for _, d := range pkg.PayloadDigests {
		switch d.Algorithm {
		case rpmfile.DigestSHA256:
			sums[d.Algorithm] = sha256.New()
		case rpmfile.DigestSHA512:
			sums[d.Algorithm] = sha512.New()
		case rpmfile.DigestSHA3256:
			sums[d.Algorithm] = sha3.New256()
		}
	}
	if len(sums) == 0 {
		return pki.Unsupported(signatures.ReasonVersionUnsupported,
			"the package's header names no digest of its payload that Quader computes (a package of rpm before 4.14): its signature does not cover the payload")
	}
	writers := make([]io.Writer, 0, len(sums))
	for _, h := range sums {
		writers = append(writers, h)
	}
	if _, err := io.Copy(io.MultiWriter(writers...), &ctxReader{ctx: ctx, r: payload}); err != nil {
		return transient(ctx, err)
	}
	for _, d := range pkg.PayloadDigests {
		h, ok := sums[d.Algorithm]
		if ok && hex.EncodeToString(h.Sum(nil)) != d.Hex {
			return pki.Invalid(signatures.ReasonDigestMismatch, "the payload is not the one the package's header names by its %s digest", d.Algorithm)
		}
	}
	return nil
}

// transient is a read of the blob that failed: the check's own end, or an error of the object store.
func transient(ctx context.Context, err error) error {
	if ctx.Err() != nil {
		return pki.Transient(ctx.Err())
	}
	return pki.Transient(err)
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
