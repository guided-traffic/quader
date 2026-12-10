package terraform

import (
	"context"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/untrusted"
)

// The signatures of the Terraform format (signatures.md R-SIG-002, Q-SIG-440). A module carries none: no registry protocol has one, and
// Terraform and OpenTofu record no hash of a module. A provider version is covered by an OpenPGP signature over its SHA256SUMS, which
// names the SHA-256 of every zip. A local repository serves the SHA256SUMS Quader rendered and signed with the repository's own key
// (R-TF-008), and Quader checks no signature it made itself (Q-SIG-31); the publisher's own SHA256SUMS and signature, when uploaded, are
// kept below publisher/ and are the signature the layer detects, of the role publisher.

// maxSumsSignatures bounds the signature packets of one uploaded SHA256SUMS.sig a detector names (R-SIG-013).
const maxSumsSignatures = 16

// attests is what Quader's receipt attestation is about (signatures.md R-SIG-044): the archives and zips a client fetches.
const attests = "every module archive and every provider zip"

// Signatures declares the publisher's signature of a provider version (R-SIG-002) and attests every module archive and provider zip
// (R-SIG-044).
func (Format) Signatures() formats.SignatureAdapter { return signatures{} }

type signatures struct{}

// The kind of the publisher's signature.
const kindPublisherSums = "publisher SHA256SUMS signature"

func (signatures) Declaration() formats.SignatureDeclaration {
	return formats.SignatureDeclaration{Attests: attests, ArtifactName: artifactName, Kinds: []formats.SignatureKind{{
		Name: kindPublisherSums, Schemes: []string{formats.SignatureSchemeOpenPGP}, Role: formats.SignatureRolePublisher,
		Location: "terraform-provider-<type>_<version>_SHA256SUMS.sig uploaded with the version, kept below publisher/ of its folder",
		Covers:   "the uploaded SHA256SUMS, which names the SHA-256 of every zip of the version",
		Client:   "not served by the protocol: the clients verify Quader's signature; the publisher's is shown with the version",
	}}}
}

// Detect names the OpenPGP signatures of a publisher's SHA256SUMS.sig, one per packet, with the publisher's SHA256SUMS beside it as the
// subject (Q-SIG-440). From the SHA256SUMS' side it names the signature file's first packet, so that the order of the two commits does
// not matter (R-SIG-005). Quader's own SHA256SUMS and signature are not detected (Q-SIG-31).
func (signatures) Detect(_ context.Context, ev formats.SignatureEvent) ([]formats.SignatureCandidate, error) {
	s, ok := ParseProviderPath(ev.Path.Path)
	if !ok || !s.Publisher {
		return nil, nil
	}
	pr, _ := SplitProvider(s.Package)
	rel := pr.Release(s.Version)
	dir := ProviderFilePath(s.Package, s.Version, dirPublisher+"/")
	switch s.Kind {
	case providerFileSumsSig:
		data, err := ev.Content.Bytes(untrusted.MaxOpenPGPInput)
		if err != nil {
			return nil, err
		}
		n, err := untrusted.OpenPGPSignatures(data)
		if err != nil {
			return nil, err
		}
		out := make([]formats.SignatureCandidate, 0, min(n, maxSumsSignatures))
		for i := range min(n, maxSumsSignatures) {
			out = append(out, formats.SignatureCandidate{
				Object: formats.SignatureLocator{Blob: sum32(ev.Digests.SHA256), MediaType: ev.MediaType}, Part: i,
				SubjectPath: dir + rel.SumsName(), Role: formats.SignatureRolePublisher, SchemeHint: formats.SignatureSchemeOpenPGP,
				Source: formats.SignatureSourceRelease, Location: ev.Path.Path,
			})
		}
		return out, nil
	case providerFileSums:
		return []formats.SignatureCandidate{{
			Object: formats.SignatureLocator{Path: dir + rel.SumsSigName()}, Subject: sum32(ev.Digests.SHA256),
			Role: formats.SignatureRolePublisher, SchemeHint: formats.SignatureSchemeOpenPGP, Source: formats.SignatureSourceRelease,
			Location: dir + rel.SumsSigName(),
		}}, nil
	}
	return nil, nil
}

// Gate names what the signature gate judges (R-SIG-063, Q-SIG-440): a module archive is an artifact, which no signature can pass; a
// provider zip is an artifact covered by the publisher's SHA256SUMS of its version, which passes it when the publisher's signature
// passes (the upload checked that the SHA256SUMS names the zip's SHA-256, Q-TF-28); the publisher's SHA256SUMS is that artifact itself,
// its signature a signature file. Quader's own SHA256SUMS and signature are generated items the gate never asks about; the manifest
// and anything else is nothing of its own.
func (signatures) Gate(ctx context.Context, h formats.Host, repo formats.RepoRef, items []formats.GateItem) ([]formats.GateSubject, error) {
	out := formats.GateNoneFor(items)
	for i, it := range items {
		if s, ok := ParsePath(it.Path); ok && s.Archive != "" {
			out[i] = formats.GateSubject{Kind: formats.GateArtifact}
			continue
		}
		s, ok := ParseProviderPath(it.Path)
		if !ok || s.File == "" {
			continue
		}
		pr, _ := SplitProvider(s.Package)
		rel := pr.Release(s.Version)
		switch {
		case s.Publisher && s.Kind == providerFileSums:
			out[i] = formats.GateSubject{Kind: formats.GateArtifact}
		case s.Publisher && s.Kind == providerFileSumsSig:
			out[i] = formats.GateSubject{Kind: formats.GateSignatureFile}
		case !s.Publisher && s.Kind == providerFileZip:
			sub := formats.GateSubject{Kind: formats.GateArtifact}
			sums, found, err := h.Items().Stat(ctx, repo, formats.Path{Path: ProviderFilePath(s.Package, s.Version, dirPublisher+"/"+rel.SumsName())})
			if err != nil {
				return nil, err
			}
			if found && !sums.Folder {
				sub.Covering = [][32]byte{sum32(sums.Digests.SHA256)}
			}
			out[i] = sub
		}
	}
	return out, nil
}

// AttestationSubjects attests a module's archive and a provider's zip at their canonical paths and nothing else (R-SIG-044).
func (signatures) AttestationSubjects(_ context.Context, _ formats.Host, _ formats.RepoRef, items []formats.AttestationItem) ([]formats.AttestationSubject, error) {
	out := formats.AttestNoneFor(items)
	for i, it := range items {
		if s, ok := ParsePath(it.Path); ok && s.Archive != "" {
			out[i] = formats.AttestationSubject{Attested: true, Name: s.Package, Version: s.Version}
		} else if p, ok := ParseProviderPath(it.Path); ok && !p.Publisher && p.Kind == providerFileZip {
			out[i] = formats.AttestationSubject{Attested: true, Name: p.Package, Version: p.Version}
		}
	}
	return out, nil
}

// artifactName names an archive or a zip in its client's words for the gate's answers: "acme/network/aws 1.2.0",
// "acme/inventory 0.3.0 linux_amd64".
func artifactName(path string, _ formats.PathInfo) string {
	if s, ok := ParsePath(path); ok && s.Archive != "" {
		return s.Package + " " + s.Version
	}
	if p, ok := ParseProviderPath(path); ok && p.File != "" {
		if p.Kind == providerFileZip && !p.Publisher {
			return p.Package + " " + p.Version + " " + p.OS + "_" + p.Arch
		}
		return p.Package + " " + p.Version
	}
	return ""
}
