package hex

import "github.com/guided-traffic/quader/internal/formats"

// Signatures implements formats.Format (R-HEX-026, R-SIG-022): a Hex package carries no signature of its own; the registry is signed by
// the repository with its own key (R-HEX-006), which R-SIG-002's row states. Quader's receipt attestation covers every tarball and
// documentation (R-SIG-044's row).
func (f *Format) Signatures() formats.SignatureAdapter {
	return formats.NoSignatures(
		"a Hex package carries no signature: the registry resources are signed by the repository's own key (formats/hex.md R-HEX-006, R-HEX-026)",
		"every tarball and documentation")
}
