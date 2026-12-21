package openpgp

import (
	"context"
	"errors"
	"io"

	"github.com/guided-traffic/quader/internal/formats/cran/pkgfile"
	"github.com/guided-traffic/quader/internal/formats/untrusted"
	"github.com/guided-traffic/quader/internal/signatures"
	"github.com/guided-traffic/quader/internal/signatures/scheme"
	"github.com/guided-traffic/quader/internal/signatures/scheme/rawkey/pki"
)

// locatorRSHA256 is the content of an R package's signature: its SHA256 file (formats/cran.md R-CRAN-027, Q-CRAN-61).
const locatorRSHA256 = "r-sha256"

// rSHA256 writes the SHA256 file of an R package into w, the bytes SHA256.sig signs, after it held every other file of the package to
// the sums SHA256 names: the signature covers the files only through them (R-CRAN-027). A file of another size or sum than SHA256 names,
// or a package without SHA256, is digest_mismatch; a file that is no R package pkgfile reads is malformed.
func rSHA256(ctx context.Context, in scheme.Input, w io.Writer) error {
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
	head := make([]byte, 6)
	n, err := ra.ReadAt(head, 0)
	if err != nil && !errors.Is(err, io.EOF) {
		return transient(ctx, err)
	}
	archive, ok := pkgfile.Sniff(head[:n])
	if !ok {
		return pki.Malformed("the content is no R package: it starts as no archive R reads")
	}
	pkg, err := pkgfile.Read(ctx, ra, size, archive, untrusted.DefaultLimits())
	var pe *pkgfile.Error
	switch {
	case errors.As(err, &pe) && pe.Rule == pkgfile.RuleSums:
		return pki.Invalid(signatures.ReasonDigestMismatch, "a file of the package is not the one its SHA256 names: %v", err)
	case errors.As(err, &pe):
		return pki.Malformed("the content is no R package: %v", err)
	case err != nil:
		return transient(ctx, err)
	case pkg.SHA256 == nil:
		return pki.Invalid(signatures.ReasonDigestMismatch, "the package holds no SHA256 its signature signs")
	}
	if _, err := w.Write(pkg.SHA256); err != nil {
		return transient(ctx, err)
	}
	return nil
}
