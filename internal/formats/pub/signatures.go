package pub

import (
	"context"

	"github.com/guided-traffic/quader/internal/formats"
)

// The signatures of pub (R-PUB-023, signatures.md R-SIG-002, R-SIG-044, R-SIG-063): none of a package, so nothing is detected and the gate
// judges nothing; Quader's receipt attestation is made of every archive a repository receives, a remote's fill included.

// Signatures implements formats.Format.
func (f *Format) Signatures() formats.SignatureAdapter { return signatureAdapter{} }

type signatureAdapter struct{}

var _ formats.SignatureAdapter = signatureAdapter{}

// Declaration implements formats.SignatureAdapter: the row of pub in R-SIG-002 and R-SIG-044.
func (signatureAdapter) Declaration() formats.SignatureDeclaration {
	return formats.SignatureDeclaration{
		None: "neither pub.dev nor dart pub signs a package: the client checks the archive against the listing's archive_sha256, which is " +
			"no signature (formats/pub.md R-PUB-023, Q-PUB-31)",
		Attests: "every archive",
	}
}

// Detect implements formats.SignatureAdapter: no item of a pub repository carries a signature.
func (signatureAdapter) Detect(context.Context, formats.SignatureEvent) ([]formats.SignatureCandidate, error) {
	return nil, nil
}

// Gate implements formats.SignatureAdapter (R-SIG-063): a format without publisher signatures holds nothing the gate judges.
func (signatureAdapter) Gate(_ context.Context, _ formats.Host, _ formats.RepoRef, items []formats.GateItem) ([]formats.GateSubject, error) {
	return formats.GateNoneFor(items), nil
}

// AttestationSubjects implements formats.SignatureAdapter (R-SIG-044): an archive is attested under its package's name and its version as
// published, the names of its path; anything else is not.
func (signatureAdapter) AttestationSubjects(_ context.Context, _ formats.Host, _ formats.RepoRef, items []formats.AttestationItem) ([]formats.AttestationSubject, error) {
	out := formats.AttestNoneFor(items)
	for i, it := range items {
		if name, v, ok := parseArchivePath(it.Path); ok {
			out[i] = formats.AttestationSubject{Attested: true, Name: name, Version: v}
		}
	}
	return out, nil
}
