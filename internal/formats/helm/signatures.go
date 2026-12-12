package helm

import (
	"context"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/chartarchive"
	"github.com/guided-traffic/quader/internal/formats/untrusted"
)

// The signatures of Helm (R-HELM-023, signatures.md R-SIG-002, R-SIG-044, R-SIG-063): a chart's provenance file `<archive>.prov` is an
// OpenPGP cleartext-signed message whose text names the archive's SHA-256. The archive is its subject and the cleartext its signed
// content; the platform's OpenPGP verifier checks it against the keys the repository trusts. Quader's receipt attestation is made of every
// chart archive, never of a provenance file.

// attests is what Quader's receipt attestation is about in a Helm repository (R-SIG-044).
const attests = "every chart archive"

// kindProvenance is the one kind of signature of the format.
const kindProvenance = "provenance file"

// Signatures implements formats.Format.
func (f *Format) Signatures() formats.SignatureAdapter { return signatureAdapter{} }

type signatureAdapter struct{}

var _ formats.SignatureAdapter = signatureAdapter{}

// Declaration implements formats.SignatureAdapter: the row of Helm in R-SIG-002 and R-SIG-044.
func (signatureAdapter) Declaration() formats.SignatureDeclaration {
	return formats.SignatureDeclaration{Attests: attests, ArtifactName: artifactName, Kinds: []formats.SignatureKind{{
		Name: kindProvenance, Schemes: []string{formats.SignatureSchemeOpenPGP}, Role: formats.SignatureRolePublisher,
		Location: "charts/<name>/<name>-<version>.tgz.prov beside the archive, uploaded with it or after it",
		Covers:   "the chart's Chart.yaml and the archive's SHA-256, in the signed text",
		Client:   "charts/<name>/<archive>.prov, which helm install --verify and helm verify read",
	}}}
}

// Detect implements formats.SignatureAdapter: a provenance file names its signatures, one per packet, with the archive whose SHA-256 its
// signed text names as the subject and the cleartext as the signed content. The upload checked that the digest is the stored archive's
// (R-HELM-023); a file that no longer parses names nothing.
func (signatureAdapter) Detect(_ context.Context, ev formats.SignatureEvent) ([]formats.SignatureCandidate, error) {
	if ev.Item.ID == 0 {
		return nil, nil
	}
	if _, ok := provOf(ev.Path.Path); !ok || ev.Content.Size() > chartarchive.MaxProvenanceBytes {
		return nil, nil
	}
	data, err := ev.Content.Bytes(chartarchive.MaxProvenanceBytes)
	if err != nil {
		return nil, err
	}
	pf, err := chartarchive.ParseProvenance(data)
	if err != nil {
		return nil, nil //nolint:nilerr // a file the upload took parses; anything else is no signature of the format
	}
	n, err := untrusted.OpenPGPSignatures(data)
	if err != nil {
		return nil, err
	}
	self := formats.SignatureLocator{Blob: sum32(ev.Digests.SHA256), MediaType: ev.MediaType}
	out := make([]formats.SignatureCandidate, 0, min(n, chartarchive.MaxProvenanceSignatures))
	for i := range min(n, chartarchive.MaxProvenanceSignatures) {
		out = append(out, formats.SignatureCandidate{
			Object: self, Part: i, Subject: pf.Digest, Role: formats.SignatureRolePublisher, SchemeHint: formats.SignatureSchemeOpenPGP,
			Source: formats.SignatureSourceSibling, Location: ev.Path.Path,
			SignedContent: formats.SignatureLocator{Blob: self.Blob, Locator: formats.SignatureLocatorCleartext},
		})
	}
	return out, nil
}

// Gate implements formats.SignatureAdapter (R-SIG-063): a chart archive is an artifact its provenance file's passing signature passes; the
// provenance file is a signature file; the index and anything else is nothing of its own.
func (signatureAdapter) Gate(_ context.Context, _ formats.Host, _ formats.RepoRef, items []formats.GateItem) ([]formats.GateSubject, error) {
	out := formats.GateNoneFor(items)
	for i, it := range items {
		if _, ok := archiveOf(it.Path); ok {
			out[i] = formats.GateSubject{Kind: formats.GateArtifact}
		} else if _, ok := provOf(it.Path); ok {
			out[i] = formats.GateSubject{Kind: formats.GateSignatureFile}
		}
	}
	return out, nil
}

// AttestationSubjects implements formats.SignatureAdapter (R-SIG-044): a chart archive is attested under its chart's name and canonical
// version; a provenance file and anything else are not.
func (signatureAdapter) AttestationSubjects(_ context.Context, _ formats.Host, _ formats.RepoRef, items []formats.AttestationItem) ([]formats.AttestationSubject, error) {
	out := formats.AttestNoneFor(items)
	for i, it := range items {
		if a, ok := archiveOf(it.Path); ok {
			out[i] = formats.AttestationSubject{Attested: true, Name: a.name, Version: canonical(a.version)}
		}
	}
	return out, nil
}

// artifactName names an archive or a provenance file in Helm's words for the gate's answers: "ingress-gateway 1.4.0".
func artifactName(p string, _ formats.PathInfo) string {
	if a, ok := archiveOf(p); ok {
		return a.name + " " + a.version
	}
	if a, ok := provOf(p); ok {
		return a.name + " " + a.version
	}
	return ""
}
