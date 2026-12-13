package gomod

import (
	"context"

	"github.com/guided-traffic/quader/internal/formats"
)

// The signatures of Go (R-GO-022, signatures.md R-SIG-002, R-SIG-044, R-SIG-063): none of a module, so nothing is detected and the gate
// judges nothing (Q-GO-18); Quader's receipt attestation is made of every module zip a repository receives, never of its .mod, which
// Quader derives from the zip.

// Signatures implements formats.Format.
func (f *Format) Signatures() formats.SignatureAdapter { return signatureAdapter{} }

type signatureAdapter struct{}

var _ formats.SignatureAdapter = signatureAdapter{}

// Declaration implements formats.SignatureAdapter: the row of Go in R-SIG-002 and R-SIG-044.
func (signatureAdapter) Declaration() formats.SignatureDeclaration {
	return formats.SignatureDeclaration{
		None: "Go has no signature of a module: the go command checks a module's h1: hashes against go.sum and the checksum database, " +
			"a log its operator signs (formats/go.md Q-GO-18).",
		Attests: "every module zip",
	}
}

// Detect implements formats.SignatureAdapter: no item of a Go repository carries a signature.
func (signatureAdapter) Detect(context.Context, formats.SignatureEvent) ([]formats.SignatureCandidate, error) {
	return nil, nil
}

// Gate implements formats.SignatureAdapter (R-SIG-063): a format without publisher signatures holds nothing the gate judges.
func (signatureAdapter) Gate(_ context.Context, _ formats.Host, _ formats.RepoRef, items []formats.GateItem) ([]formats.GateSubject, error) {
	return formats.GateNoneFor(items), nil
}

// AttestationSubjects implements formats.SignatureAdapter (R-SIG-044): a module zip is attested under its module path and canonical
// version; a .mod and anything else are not.
func (signatureAdapter) AttestationSubjects(_ context.Context, _ formats.Host, _ formats.RepoRef, items []formats.AttestationItem) ([]formats.AttestationSubject, error) {
	out := formats.AttestNoneFor(items)
	for i, it := range items {
		if c, ok := parse(it.Path); ok && c.kind == kindZip && c.canonical() {
			out[i] = formats.AttestationSubject{Attested: true, Name: c.module, Version: c.version}
		}
	}
	return out, nil
}
