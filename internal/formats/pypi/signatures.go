package pypi

import (
	"context"

	"github.com/guided-traffic/quader/internal/formats"
)

// The signatures of PyPI (R-PYPI-024, signatures.md R-SIG-002, R-SIG-044): the format keeps none, since a publisher's PEP 740 attestation
// is read past at the upload (H-3251) and pip and uv check none; Quader's receipt attestation is made of every wheel and source
// distribution a repository receives, never of a wheel's core metadata, which is a part of its wheel.

// Signatures implements formats.Format.
func (f *Format) Signatures() formats.SignatureAdapter { return signatureAdapter{} }

type signatureAdapter struct{}

var _ formats.SignatureAdapter = signatureAdapter{}

// Declaration implements formats.SignatureAdapter: the row of PyPI in R-SIG-002 and R-SIG-044.
func (signatureAdapter) Declaration() formats.SignatureDeclaration {
	return formats.SignatureDeclaration{
		None:    "Quader reads no PEP 740 attestation yet (H-3251); pip and uv check none, and a page names each file by its SHA-256.",
		Attests: "every wheel and source distribution",
	}
}

// Detect implements formats.SignatureAdapter: nothing is a signature.
func (signatureAdapter) Detect(context.Context, formats.SignatureEvent) ([]formats.SignatureCandidate, error) {
	return nil, nil
}

// Gate implements formats.SignatureAdapter: no item carries a publisher signature the gate judges (R-SIG-063).
func (signatureAdapter) Gate(_ context.Context, _ formats.Host, _ formats.RepoRef, items []formats.GateItem) ([]formats.GateSubject, error) {
	return formats.GateNoneFor(items), nil
}

// AttestationSubjects implements formats.SignatureAdapter (R-SIG-044): a distribution file is attested under its project and its
// canonical version; a wheel's core metadata and any other item are not.
func (signatureAdapter) AttestationSubjects(_ context.Context, _ formats.Host, _ formats.RepoRef, items []formats.AttestationItem) ([]formats.AttestationSubject, error) {
	out := make([]formats.AttestationSubject, len(items))
	for i, it := range items {
		if d, ok := fileOf(it.Path); ok {
			out[i] = formats.AttestationSubject{Attested: true, Name: d.Project, Version: d.Version.Canonical()}
		}
	}
	return out, nil
}
