package composer

import (
	"context"

	"github.com/guided-traffic/quader/internal/formats"
)

// The signatures of Composer (R-COMPOSER-028, signatures.md R-SIG-002, R-SIG-044, R-SIG-063): none of a package, so nothing is detected
// and the gate judges nothing; Quader's receipt attestation is made of every archive a local repository receives.

// Signatures implements formats.Format.
func (f *Format) Signatures() formats.SignatureAdapter { return signatureAdapter{} }

type signatureAdapter struct{}

var _ formats.SignatureAdapter = signatureAdapter{}

// Declaration implements formats.SignatureAdapter: the row of Composer in R-SIG-002 and R-SIG-044.
func (signatureAdapter) Declaration() formats.SignatureDeclaration {
	return formats.SignatureDeclaration{
		None: "neither Packagist nor Composer signs a package: Composer checks an archive against the shasum of its dist entry, which is " +
			"no signature (formats/composer.md R-COMPOSER-028)",
		Attests: "every archive",
	}
}

// Detect implements formats.SignatureAdapter: no item of a Composer repository carries a signature.
func (signatureAdapter) Detect(context.Context, formats.SignatureEvent) ([]formats.SignatureCandidate, error) {
	return nil, nil
}

// Gate implements formats.SignatureAdapter (R-SIG-063): a format without publisher signatures holds nothing the gate judges.
func (signatureAdapter) Gate(_ context.Context, _ formats.Host, _ formats.RepoRef, items []formats.GateItem) ([]formats.GateSubject, error) {
	return formats.GateNoneFor(items), nil
}

// AttestationSubjects implements formats.SignatureAdapter (R-SIG-044): an archive is attested under its package's name and its version as
// uploaded, the package row's; anything else is not.
func (signatureAdapter) AttestationSubjects(_ context.Context, _ formats.Host, _ formats.RepoRef, items []formats.AttestationItem) ([]formats.AttestationSubject, error) {
	out := formats.AttestNoneFor(items)
	for i, it := range items {
		if name, v, ok := parseArchivePath(it.Path); ok {
			out[i] = formats.AttestationSubject{Attested: true, Name: name, Version: v}
		}
	}
	return out, nil
}
