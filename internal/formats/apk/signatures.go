package apk

import "github.com/guided-traffic/quader/internal/formats"

// Signatures implements formats.Format: until the scheme apk-rsa and its adapter (R-APK-024, package APK-7) nothing is detected, judged
// or attested. The row of signatures.md R-SIG-002 says so.
func (f *Format) Signatures() formats.SignatureAdapter {
	return formats.NoSignatures(
		"apk's package signatures are not read yet: the scheme apk-rsa comes with formats/alpine.md R-APK-024 (package APK-7).",
		"nothing until formats/alpine.md R-APK-024 (package APK-7)")
}
