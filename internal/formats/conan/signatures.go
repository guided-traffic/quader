package conan

import "github.com/guided-traffic/quader/internal/formats"

// Signatures implements formats.Format. Conan has no signature Quader verifies (R-CONAN-029, Q-CONAN-34): the files a package signing
// plugin writes are kept as metadata files; their mark on the screens and Quader's receipt attestation of each file (signatures.md
// R-SIG-044) come with package CONAN-5.
func (f *Format) Signatures() formats.SignatureAdapter {
	return formats.NoSignatures(
		"a Conan remote serves no signature the client checks by itself; what a package signing plugin writes into metadata/sign/ is the "+
			"plugin's own scheme (formats/conan.md R-CONAN-029, Q-CONAN-34)",
		"nothing until R-SIG-044's row of formats/conan.md R-CONAN-029 (package CONAN-5)")
}
