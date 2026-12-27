package terraform

import (
	"bytes"
	"context"
	"crypto/sha256"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/untrusted"
)

// The signatures of the Terraform format (signatures.md R-SIG-002, Q-SIG-440). A module carries none: no registry protocol has one, and
// Terraform and OpenTofu record no hash of a module. A provider version is covered by an OpenPGP signature over its SHA256SUMS, which
// names the SHA-256 of every zip. A local repository serves the SHA256SUMS Quader rendered and signed with the repository's own key
// (R-TF-008), and Quader checks no signature it made itself (Q-SIG-31); the publisher's own SHA256SUMS and signature, when uploaded, are
// kept below publisher/ and are the signature the layer detects, of the role publisher. A remote keeps its upstream's SHA256SUMS and
// signature as documents below mirror/, as they came (R-TF-016): that signature is the upstream's, of the role registry (Q-SIG-499), and
// covers each zip the SHA256SUMS names, which the details list as the zip's covering document (Covering).

// maxSumsSignatures bounds the signature packets of one uploaded SHA256SUMS.sig a detector names (R-SIG-013).
const maxSumsSignatures = 16

// attests is what Quader's receipt attestation is about (signatures.md R-SIG-044): the archives and zips a client fetches.
const attests = "every module archive and every provider zip"

// Signatures declares the publisher's signature of a provider version (R-SIG-002) and attests every module archive and provider zip
// (R-SIG-044).
func (Format) Signatures() formats.SignatureAdapter { return signatures{} }

type signatures struct{}

// The kinds of the publisher's and of a remote's upstream signature.
const (
	kindPublisherSums = "publisher SHA256SUMS signature"
	kindRegistrySums  = "registry SHA256SUMS signature"
)

func (signatures) Declaration() formats.SignatureDeclaration {
	return formats.SignatureDeclaration{Attests: attests, ArtifactName: artifactName, Kinds: []formats.SignatureKind{{
		Name: kindPublisherSums, Schemes: []string{formats.SignatureSchemeOpenPGP}, Role: formats.SignatureRolePublisher,
		Location: "terraform-provider-<type>_<version>_SHA256SUMS.sig uploaded with the version, kept below publisher/ of its folder",
		Covers:   "the uploaded SHA256SUMS, which names the SHA-256 of every zip of the version",
		Client:   "not served by the protocol: the clients verify Quader's signature; the publisher's is shown with the version",
	}, {
		Name: kindRegistrySums, Schemes: []string{formats.SignatureSchemeOpenPGP}, Role: formats.SignatureRoleRegistry,
		Location: "the SHA256SUMS.sig a remote fetched from the address its upstream's download answer names, kept as a document below mirror/",
		Covers:   "the upstream's SHA256SUMS, which names the SHA-256 of every zip of the version",
		Client:   "not served by the network mirror, whose version document names the zips' hashes; the upstream signs it for the clients that install from it directly",
	}}}
}

// Detect names the OpenPGP signatures of a publisher's SHA256SUMS.sig, role publisher (Q-SIG-440), and of a remote's stored upstream
// SHA256SUMS.sig, role registry (Q-SIG-499), with the SHA256SUMS beside it as the subject (sumsCandidates). Quader's own SHA256SUMS and
// signature are not detected (Q-SIG-31).
func (signatures) Detect(_ context.Context, ev formats.SignatureEvent) ([]formats.SignatureCandidate, error) {
	if s, ok := ParseProviderPath(ev.Path.Path); ok && s.Publisher {
		pr, _ := SplitProvider(s.Package)
		rel := pr.Release(s.Version)
		dir := ProviderFilePath(s.Package, s.Version, dirPublisher+"/")
		return sumsCandidates(ev, s.Kind, dir+rel.SumsName(), dir+rel.SumsSigName(), formats.SignatureRolePublisher)
	}
	if s, ok := ParseMirrorPath(ev.Path.Path); ok && ev.Repo.Class == formats.Remote && s.Document == "" {
		// A remote's upstream SHA256SUMS and its signature, stored as documents of the fill (R-TF-016, Q-SIG-499).
		rel := s.Provider.Release(s.Version)
		return sumsCandidates(ev, s.Kind, MirrorFilePath(s.Package, s.Version, rel.SumsName()),
			MirrorFilePath(s.Package, s.Version, rel.SumsSigName()), formats.SignatureRoleRegistry)
	}
	return nil, nil
}

// sumsCandidates names the OpenPGP signatures of a SHA256SUMS.sig at sigPath, one per packet, with the SHA256SUMS at sumsPath as their
// subject; from the SHA256SUMS' side the signature file's first packet, so that the order of the two stores does not matter (R-SIG-005).
func sumsCandidates(ev formats.SignatureEvent, kind providerFileKind, sumsPath, sigPath, role string) ([]formats.SignatureCandidate, error) {
	switch kind {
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
				SubjectPath: sumsPath, Role: role, SchemeHint: formats.SignatureSchemeOpenPGP,
				Source: formats.SignatureSourceRelease, Location: ev.Path.Path,
			})
		}
		return out, nil
	case providerFileSums:
		return []formats.SignatureCandidate{{
			Object: formats.SignatureLocator{Path: sigPath}, Subject: sum32(ev.Digests.SHA256),
			Role: role, SchemeHint: formats.SignatureSchemeOpenPGP, Source: formats.SignatureSourceRelease, Location: sigPath,
		}}, nil
	}
	return nil, nil
}

// Gate names what the signature gate judges (R-SIG-063, Q-SIG-440): a module archive is an artifact, which no signature can pass; a
// provider zip is an artifact covered by the publisher's SHA256SUMS of its version, which passes it when the publisher's signature
// passes (the upload checked that the SHA256SUMS names the zip's SHA-256, Q-TF-28); the publisher's SHA256SUMS is that artifact itself,
// its signature a signature file. A remote's zip is an artifact as well: its upstream's signature is of the role registry, which passes
// nothing alone (R-SIG-062, Q-SIG-499), and its SHA256SUMS and signature are documents, no items the gate is asked about. Quader's own
// SHA256SUMS and signature are generated items the gate never asks about; the manifest and anything else is nothing of its own.
func (signatures) Gate(ctx context.Context, h formats.Host, repo formats.RepoRef, items []formats.GateItem) ([]formats.GateSubject, error) {
	out := formats.GateNoneFor(items)
	for i, it := range items {
		if s, ok := ParsePath(it.Path); ok && s.Archive != "" {
			out[i] = formats.GateSubject{Kind: formats.GateArtifact}
			continue
		}
		if m, ok := ParseMirrorPath(it.Path); ok && m.Kind == providerFileZip && m.File != "" {
			sub, err := remoteZipSubject(ctx, h, repo, m)
			if err != nil {
				return nil, err
			}
			out[i] = sub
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

// remoteZipSubject is a remote's zip for the gate: an artifact covered by the upstream's SHA256SUMS of its version once the remote stored
// it, so that the gate reads the upstream's signature beside the zip's own and, of the role registry, passes nothing by it (R-SIG-062).
// The document's lines are not read here: it can pass no zip, whether it names it or not (Q-TF-15420).
func remoteZipSubject(ctx context.Context, h formats.Host, repo formats.RepoRef, m MirrorStored) (formats.GateSubject, error) {
	sub := formats.GateSubject{Kind: formats.GateArtifact}
	if repo.Class != formats.Remote {
		return sub, nil
	}
	st, err := hostPort(h)
	if err != nil {
		return sub, err
	}
	got, found, err := st.RemoteSums(ctx, repo.ID, m.Package, m.Version, MirrorFilePath(m.Package, m.Version, m.Provider.Release(m.Version).SumsName()))
	if err != nil || !found {
		return sub, err
	}
	sub.Covering = [][32]byte{got.SHA256}
	return sub, nil
}

// AttestationSubjects attests a module's archive, a local provider's zip and a remote's provider zip below mirror/ at their canonical
// paths, and nothing else (R-SIG-044): never a SHA256SUMS, its signature, a publisher's file or a document.
func (signatures) AttestationSubjects(_ context.Context, _ formats.Host, _ formats.RepoRef, items []formats.AttestationItem) ([]formats.AttestationSubject, error) {
	out := formats.AttestNoneFor(items)
	for i, it := range items {
		if s, ok := ParsePath(it.Path); ok && s.Archive != "" {
			out[i] = formats.AttestationSubject{Attested: true, Name: s.Package, Version: s.Version}
		} else if p, ok := ParseProviderPath(it.Path); ok && !p.Publisher && p.Kind == providerFileZip {
			out[i] = formats.AttestationSubject{Attested: true, Name: p.Package, Version: p.Version}
		} else if m, ok := ParseMirrorPath(it.Path); ok && m.File != "" && m.Kind == providerFileZip {
			out[i] = formats.AttestationSubject{Attested: true, Name: m.Package, Version: m.Version}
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
	if m, ok := ParseMirrorPath(path); ok && m.Kind == providerFileZip && m.File != "" {
		return m.Package + " " + m.Version + " " + m.OS + "_" + m.Arch
	}
	return ""
}

var _ formats.SignatureCoverage = Format{}

// Covering implements [formats.SignatureCoverage] (signatures.md R-SIG-030, Q-SIG-499): a remote's zip is covered by the upstream's
// SHA256SUMS of its version, which the remote stores as it came and which the fill held the zip to (its line and the download answer's
// shasum, R-TF-016); the details of the zip and of its version list that document with the upstream's signatures. The remote keeps the
// newest SHA256SUMS of a version, so one that no longer names the zip by its SHA-256 covers nothing (Q-TF-15420). A local repository's
// zip is covered by the publisher's SHA256SUMS, an item of the version whose signature the details list directly; a virtual repository
// holds nothing.
func (Format) Covering(ctx context.Context, data any, repo formats.RepoRef, path string, zip [32]byte) ([]formats.CoveringDocument, error) {
	s, ok := ParseMirrorPath(path)
	if repo.Class != formats.Remote || !ok || s.Kind != providerFileZip || s.File == "" {
		return nil, nil
	}
	st, err := portOf(data)
	if err != nil {
		return nil, err
	}
	rel := s.Provider.Release(s.Version)
	sums := MirrorFilePath(s.Package, s.Version, rel.SumsName())
	got, found, err := st.RemoteSums(ctx, repo.ID, s.Package, s.Version, sums)
	if err != nil || !found {
		return nil, err
	}
	doc, found, err := st.StoredDocument(ctx, repo.ID, sums, maxUpstreamDocument)
	if errs.ContentLost(err) {
		return nil, nil // a document that cannot be read names no zip, and the version's other signatures are still listed
	}
	if err != nil || !found {
		return nil, err
	}
	lines, err := parseSums(doc)
	if err != nil || !bytes.Equal(lines[s.File], zip[:]) {
		return nil, nil //nolint:nilerr // a document that is no SHA256SUMS names no zip
	}
	// The digest is of the bytes read here: a newer document may have been stored since RemoteSums.
	return []formats.CoveringDocument{{Path: sums, SHA256: sha256.Sum256(doc), Name: rel.SumsName(), Verifier: got.SignedBy}}, nil
}
