package openpgp

import (
	"context"
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"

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
// or a package without SHA256, is digest_mismatch; a file that is no R package pkgfile reads is malformed. It returns the files of the
// package SHA256 leaves out, its hidden ones.
func rSHA256(ctx context.Context, in scheme.Input, w io.Writer) ([]string, error) {
	blob := in.ContentBlob
	if blob == ([32]byte{}) {
		blob = in.Subject
	}
	c, err := pki.Open(ctx, in, blob)
	if err != nil {
		return nil, err
	}
	size := c.Size()
	if size > in.Limits.MaxContentSize {
		return nil, pki.Unsupported(signatures.ReasonLimitsExceeded, "the package is %d bytes, more than signatures.max_content_size", size)
	}
	ra, err := c.ReaderAt()
	if err != nil {
		return nil, pki.Transient(err)
	}
	head := make([]byte, 6)
	n, err := ra.ReadAt(head, 0)
	if err != nil && !errors.Is(err, io.EOF) {
		return nil, transient(ctx, err)
	}
	archive, ok := pkgfile.Sniff(head[:n])
	if !ok {
		return nil, pki.Malformed("the content is no R package: it starts as no archive R reads")
	}
	pkg, err := pkgfile.Read(ctx, ra, size, archive, untrusted.DefaultLimits())
	var pe *pkgfile.Error
	switch {
	case errors.As(err, &pe) && pe.Rule == pkgfile.RuleSums:
		return nil, pki.Invalid(signatures.ReasonDigestMismatch, "a file of the package is not the one its SHA256 names: %v", err)
	case errors.As(err, &pe):
		return nil, pki.Malformed("the content is no R package: %v", err)
	case err != nil:
		return nil, transient(ctx, err)
	case pkg.SHA256 == nil:
		return nil, pki.Invalid(signatures.ReasonDigestMismatch, "the package holds no SHA256 its signature signs")
	}
	if _, err := w.Write(pkg.SHA256); err != nil {
		return nil, transient(ctx, err)
	}
	return pkg.Uncovered, nil
}

// The files a refusal names, and the bytes of each name.
const (
	uncoveredNamed = 3
	uncoveredBytes = 120
)

// uncoveredRefusal is the answer of a signature that holds for what it signs while the package has files it does not cover: unsupported,
// content_uncovered, with the first of them by name (formats/cran.md Q-CRAN-5270).
func uncoveredRefusal(files []string) error {
	names := make([]string, 0, uncoveredNamed)
	for _, f := range files[:min(len(files), uncoveredNamed)] {
		if len(f) > uncoveredBytes {
			f = f[:uncoveredBytes] + "..."
		}
		names = append(names, strconv.Quote(f))
	}
	more := ""
	if n := len(files) - len(names); n > 0 {
		more = fmt.Sprintf(" and %d more", n)
	}
	return pki.Unsupported(signatures.ReasonContentUncovered, "the package holds hidden files its SHA256 does not name, so the signature does not cover them: %s%s",
		strings.Join(names, ", "), more)
}
