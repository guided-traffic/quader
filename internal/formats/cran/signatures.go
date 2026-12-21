package cran

import "github.com/guided-traffic/quader/internal/formats"

// Signatures implements formats.Format. R 4.6's package signature, SHA256.sig over the package's SHA256 file (scheme r-sha256), is
// checked against the publishers' keys an administrator trusts with package CRAN-6 (R-CRAN-027, Q-CRAN-34); until then the format
// declares none, as the row of signatures.md R-SIG-002 marks it, and pkgfile keeps the signature's bytes for that check.
func (f *Format) Signatures() formats.SignatureAdapter {
	return formats.NoSignatures(
		"R 4.6's SHA256.sig is checked with package CRAN-6 (formats/cran.md R-CRAN-027, Q-CRAN-34); until then no signature is detected",
		"nothing until R-SIG-044's row of formats/cran.md R-CRAN-027 (package CRAN-6)")
}
