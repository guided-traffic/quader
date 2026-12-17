package rpm

import "github.com/guided-traffic/quader/internal/formats"

// Signatures implements formats.Format: until the extractor of a package's own OpenPGP signatures and its adapter (R-RPM-030, package
// RPM-10) nothing is detected, judged or attested. The row of signatures.md R-SIG-002 says so.
func (f *Format) Signatures() formats.SignatureAdapter {
	return formats.NoSignatures(
		"the OpenPGP signatures of an RPM package's signature header are not read yet: they come with formats/rpm.md R-RPM-030 (package RPM-10).",
		"nothing until formats/rpm.md R-RPM-030 (package RPM-10)")
}
