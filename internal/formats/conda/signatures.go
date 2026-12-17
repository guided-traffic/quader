package conda

import (
	"context"

	"github.com/guided-traffic/quader/internal/formats"
)

// The signatures of conda (R-CONDA-024, signatures.md R-SIG-002, R-SIG-044, R-SIG-063): no channel in use signs a file conda checks, so
// nothing is detected and the gate judges nothing (Q-CONDA-20); Quader's receipt attestation is made of every package file a repository
// receives, .conda and .tar.bz2, under the name and version of its file name, which the commit holds to its index.json's.

// Signatures implements formats.Format.
func (f *Format) Signatures() formats.SignatureAdapter { return signatureAdapter{} }

type signatureAdapter struct{}

var _ formats.SignatureAdapter = signatureAdapter{}

// Declaration implements formats.SignatureAdapter: the row of conda in R-SIG-002 and R-SIG-044.
func (signatureAdapter) Declaration() formats.SignatureDeclaration {
	return formats.SignatureDeclaration{
		None: "no channel in use publishes signatures of its files: CEP-27's attestations are named by a record and served beside a file, " +
			"and conda and mamba check none (formats/conda.md R-CONDA-024, Q-CONDA-20)",
		Attests: "every package file (.conda and .tar.bz2)",
	}
}

// Detect implements formats.SignatureAdapter: no item of a conda repository carries a signature.
func (signatureAdapter) Detect(context.Context, formats.SignatureEvent) ([]formats.SignatureCandidate, error) {
	return nil, nil
}

// Gate implements formats.SignatureAdapter (R-SIG-063): a format without publisher signatures holds nothing the gate judges.
func (signatureAdapter) Gate(_ context.Context, _ formats.Host, _ formats.RepoRef, items []formats.GateItem) ([]formats.GateSubject, error) {
	return formats.GateNoneFor(items), nil
}

// AttestationSubjects implements formats.SignatureAdapter (R-SIG-044): a package file is attested under the name and version of its file
// name, the package row's; an index, a shard and anything else are not.
func (signatureAdapter) AttestationSubjects(_ context.Context, _ formats.Host, _ formats.RepoRef, items []formats.AttestationItem) ([]formats.AttestationSubject, error) {
	out := formats.AttestNoneFor(items)
	for i, it := range items {
		if p, ok := parsePath(it.Path); ok && p.kind == kindFile {
			out[i] = formats.AttestationSubject{Attested: true, Name: p.file.Name, Version: p.file.Version}
		}
	}
	return out, nil
}
