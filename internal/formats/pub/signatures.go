package pub

import "github.com/guided-traffic/quader/internal/formats"

// Signatures implements formats.Format. Neither pub.dev nor dart pub knows a signature of a package (R-PUB-023, Q-PUB-31); Quader's
// receipt attestation of each stored archive (signatures.md R-SIG-044) comes with package PUB-5.
func (f *Format) Signatures() formats.SignatureAdapter {
	return formats.NoSignatures(
		"neither pub.dev nor dart pub signs a package: the client checks the archive against the listing's archive_sha256, which is "+
			"no signature (formats/pub.md R-PUB-023, Q-PUB-31)",
		"nothing until R-SIG-044's row of formats/pub.md R-PUB-023 (package PUB-5)")
}
