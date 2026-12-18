package rubygems

import "github.com/guided-traffic/quader/internal/formats"

// Signatures implements formats.Format. A gem's X.509 signatures (gem-x509, the role publisher) and the push's Sigstore bundles (the
// role provenance), which the push keeps beside the .gem (R-GEMS-009), are detected and judged with package GEMS-5 (R-GEMS-027); so is
// Quader's receipt attestation of each stored .gem (signatures.md R-SIG-044).
func (f *Format) Signatures() formats.SignatureAdapter {
	return formats.NoSignatures(
		"nothing is detected yet: a gem's X.509 signatures and the bundles of a push come with package GEMS-5 (formats/rubygems.md R-GEMS-027)",
		"nothing until R-SIG-044's row of formats/rubygems.md R-GEMS-027 (package GEMS-5)")
}
