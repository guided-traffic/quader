package composer

import "github.com/guided-traffic/quader/internal/formats"

// Signatures implements formats.Format: neither Packagist nor Composer knows a signature of a package; Composer checks a dist against its
// shasum, which is no signature (R-COMPOSER-028). Quader's receipt attestation of each stored archive is R-SIG-044's row, which comes
// with package COMPOSER-3.
func (f *Format) Signatures() formats.SignatureAdapter {
	return formats.NoSignatures(
		"neither Packagist nor Composer signs a package: Composer checks an archive against the shasum of its dist entry, which is no "+
			"signature (formats/composer.md R-COMPOSER-028)",
		"nothing until R-SIG-044's row of formats/composer.md R-COMPOSER-028 (package COMPOSER-3)")
}
