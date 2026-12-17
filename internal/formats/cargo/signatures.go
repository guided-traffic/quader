package cargo

import (
	"context"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/cargo/names"
)

// The signatures of Cargo (R-CARGO-026, signatures.md R-SIG-002, R-SIG-044, R-SIG-063): none of a crate, so nothing is detected and the
// gate judges nothing (Q-CARGO-22); Quader's receipt attestation is made of every .crate a repository receives.

// Signatures implements formats.Format.
func (f *Format) Signatures() formats.SignatureAdapter { return signatureAdapter{} }

type signatureAdapter struct{}

var _ formats.SignatureAdapter = signatureAdapter{}

// Declaration implements formats.SignatureAdapter: the row of Cargo in R-SIG-002 and R-SIG-044.
func (signatureAdapter) Declaration() formats.SignatureDeclaration {
	return formats.SignatureDeclaration{
		None: "neither crates.io nor Cargo signs a crate: Cargo checks a .crate against the cksum of its index line, which is no " +
			"signature (formats/cargo.md R-CARGO-026, Q-CARGO-22)",
		Attests: "every .crate",
	}
}

// Detect implements formats.SignatureAdapter: no item of a Cargo repository carries a signature.
func (signatureAdapter) Detect(context.Context, formats.SignatureEvent) ([]formats.SignatureCandidate, error) {
	return nil, nil
}

// Gate implements formats.SignatureAdapter (R-SIG-063): a format without publisher signatures holds nothing the gate judges.
func (signatureAdapter) Gate(_ context.Context, _ formats.Host, _ formats.RepoRef, items []formats.GateItem) ([]formats.GateSubject, error) {
	return formats.GateNoneFor(items), nil
}

// AttestationSubjects implements formats.SignatureAdapter (R-SIG-044): a .crate is attested under its crate's canonical name and its
// version as published, the package row's; anything else is not.
func (signatureAdapter) AttestationSubjects(_ context.Context, _ formats.Host, _ formats.RepoRef, items []formats.AttestationItem) ([]formats.AttestationSubject, error) {
	out := formats.AttestNoneFor(items)
	for i, it := range items {
		if name, v, ok := names.ParseCratePath(it.Path); ok {
			out[i] = formats.AttestationSubject{Attested: true, Name: names.Canonical(name), Version: v}
		}
	}
	return out, nil
}
