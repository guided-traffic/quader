package terraform

import (
	"context"

	"github.com/guided-traffic/quader/internal/formats"
)

// noSignatureReason is what the details of a module version say (signatures.md R-SIG-002): no registry protocol carries a signature of
// a module, and Terraform and OpenTofu record no hash of one.
const noSignatureReason = "A Terraform module has no signature: the registry protocols carry none, and Terraform and OpenTofu record no hash of a module."

// attests is what Quader's receipt attestation is about (signatures.md R-SIG-044): the archive a client fetches.
const attests = "every module archive"

// Signatures declares none for a module (R-SIG-002) and attests every stored archive (R-SIG-044).
func (Format) Signatures() formats.SignatureAdapter { return signatures{} }

type signatures struct{}

func (signatures) Declaration() formats.SignatureDeclaration {
	return formats.SignatureDeclaration{None: noSignatureReason, Attests: attests, ArtifactName: artifactName}
}

func (signatures) Detect(context.Context, formats.SignatureEvent) ([]formats.SignatureCandidate, error) {
	return nil, nil
}

// Gate answers GateNone for every item, as the contract asks of a format that declares no signatures (R-SIG-063, kit check 18): while
// modules are all the format stores, the signature gate of a Terraform repository passes them (docs/security/terraform.md H-3006).
func (signatures) Gate(_ context.Context, _ formats.Host, _ formats.RepoRef, items []formats.GateItem) ([]formats.GateSubject, error) {
	return formats.GateNoneFor(items), nil
}

// AttestationSubjects attests the archive of a module version at its canonical path and nothing else (R-SIG-044).
func (signatures) AttestationSubjects(_ context.Context, _ formats.Host, _ formats.RepoRef, items []formats.AttestationItem) ([]formats.AttestationSubject, error) {
	out := formats.AttestNoneFor(items)
	for i, it := range items {
		if s, ok := ParsePath(it.Path); ok && s.Archive != "" {
			out[i] = formats.AttestationSubject{Attested: true, Name: s.Package, Version: s.Version}
		}
	}
	return out, nil
}

// artifactName names an archive in its client's words for the gate's answers: "acme/network/aws 1.2.0".
func artifactName(path string, _ formats.PathInfo) string {
	if s, ok := ParsePath(path); ok && s.Archive != "" {
		return s.Package + " " + s.Version
	}
	return ""
}
