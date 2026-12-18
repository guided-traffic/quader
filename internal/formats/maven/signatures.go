package maven

import (
	"context"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/maven2/layout"
	"github.com/guided-traffic/quader/internal/formats/maven2/version"
	"github.com/guided-traffic/quader/internal/formats/untrusted"
)

// The signatures of Maven (R-MVN-022, signatures.md R-SIG-002, R-SIG-044, R-SIG-063): a file's `<file>.asc`, a detached OpenPGP
// signature of the file beside it, deployed with it, which `gpg --verify` and Maven's signature-checking plugins read (Q-MVN-19). Either
// order works: an `.asc` names the file it signs, and a file names the `.asc` beside it; what is not stored yet is named when it is.
// Quader's receipt attestation is made of every file of a version, never of an `.asc`; a checksum file is no item.

// kindSignature is the one kind of signature of the format.
const kindSignature = "signature file"

// maxSignatures bounds the OpenPGP signatures of one `.asc` a detector names (signatures.md R-SIG-013).
const maxSignatures = 16

type signatureAdapter struct{}

var _ formats.SignatureAdapter = signatureAdapter{}

// Signatures implements formats.Format.
func (f *Format) Signatures() formats.SignatureAdapter { return signatureAdapter{} }

// Declaration implements formats.SignatureAdapter: the row of Maven in R-SIG-002 and R-SIG-044.
func (signatureAdapter) Declaration() formats.SignatureDeclaration {
	return formats.SignatureDeclaration{
		Attests: "every file of a version, but its .asc", ArtifactName: artifactName,
		Kinds: []formats.SignatureKind{{
			Name: kindSignature, Schemes: []string{formats.SignatureSchemeOpenPGP}, Role: formats.SignatureRolePublisher,
			Location: "<file>.asc beside the file in its version folder, deployed with it",
			Covers:   "the file beside it",
			Client:   "<file URL>.asc, which gpg --verify and Maven's signature-checking plugins read",
		}},
	}
}

// fileOf reads a stored path of the layout: a file, or the `.asc` beside one, by an sbt plugin's legacy name too (R-MVN-029); ok is false
// for anything else.
func fileOf(p string) (layout.Path, bool) {
	lp, err := layout.Parse(p)
	return lp, err == nil && versionFile(lp) && lp.Checksum == ""
}

// Detect implements formats.SignatureAdapter: an `.asc` names one signature per OpenPGP packet, its file the subject by path; a file
// names the `.asc` that may stand beside it, which the core keeps when it is stored. An `.asc` that is no OpenPGP signature names one
// signature of the scheme unknown, which the verifier records as such.
func (signatureAdapter) Detect(_ context.Context, ev formats.SignatureEvent) ([]formats.SignatureCandidate, error) {
	lp, ok := fileOf(ev.Path.Path)
	if ev.Item.ID == 0 || !ok {
		return nil, nil
	}
	p, self := ev.Path.Path, sum32(ev.Digests.SHA256)
	if !lp.Signature {
		return []formats.SignatureCandidate{{
			Object: formats.SignatureLocator{Path: p + ".asc"}, Subject: self, Role: formats.SignatureRolePublisher,
			Source: formats.SignatureSourceSibling, Location: p + ".asc",
		}}, nil
	}
	scheme, parts := formats.SignatureSchemeUnknown, 1
	if b, err := ev.Content.Bytes(formats.MaxSignatureRaw); err == nil && (untrusted.OpenPGPArmored(b) || untrusted.OpenPGPBinary(b)) {
		scheme = formats.SignatureSchemeOpenPGP
		if n, err := untrusted.OpenPGPSignatures(b); err == nil && n > 0 {
			parts = min(n, maxSignatures)
		}
	}
	out := make([]formats.SignatureCandidate, parts)
	for i := range out {
		out[i] = formats.SignatureCandidate{
			Object: formats.SignatureLocator{Blob: self, MediaType: ev.MediaType}, Part: i, SubjectPath: lp.File.Path(),
			Role: formats.SignatureRolePublisher, SchemeHint: scheme, Source: formats.SignatureSourceSibling, Location: p,
		}
	}
	return out, nil
}

// Gate implements formats.SignatureAdapter (R-SIG-063): every file of a version is an artifact its `.asc`'s passing signature passes; an
// `.asc` is a signature file.
func (signatureAdapter) Gate(_ context.Context, _ formats.Host, _ formats.RepoRef, items []formats.GateItem) ([]formats.GateSubject, error) {
	out := formats.GateNoneFor(items)
	for i, it := range items {
		if lp, ok := fileOf(it.Path); ok {
			out[i].Kind = formats.GateArtifact
			if lp.Signature {
				out[i].Kind = formats.GateSignatureFile
			}
		}
	}
	return out, nil
}

// AttestationSubjects implements formats.SignatureAdapter (R-SIG-044): a file of a version is attested under its package and the version
// a client resolves it by, a snapshot build's by its build's version (`4.3-20261213.101500-7`); an `.asc` is not.
func (signatureAdapter) AttestationSubjects(_ context.Context, _ formats.Host, _ formats.RepoRef, items []formats.AttestationItem) ([]formats.AttestationSubject, error) {
	out := formats.AttestNoneFor(items)
	for i, it := range items {
		if lp, ok := fileOf(it.Path); ok && !lp.Signature {
			out[i] = formats.AttestationSubject{Attested: true, Name: lp.File.Package(), Version: resolved(lp.File)}
		}
	}
	return out, nil
}

// artifactName names a file in Maven's coordinates for the gate's answers: `org.acme:lib:jar:sources:1.0`, its `.asc` with the extension
// `jar.asc` (R-SIG-068).
func artifactName(p string, _ formats.PathInfo) string {
	lp, ok := fileOf(p)
	if !ok {
		return ""
	}
	f := lp.File
	ext := f.Extension
	if lp.Signature {
		ext += ".asc"
	}
	name := f.Package() + ":" + ext
	if f.Classifier != "" {
		name += ":" + f.Classifier
	}
	return name + ":" + resolved(f)
}

// resolved is the version a client resolves a file by: a snapshot build's version, `4.3-20261213.101500-7`, for a build's file.
func resolved(f layout.File) string {
	if base, ok := version.Base(f.Version); ok && !f.Build.IsZero() {
		return base + "-" + f.Build.String()
	}
	return f.Version
}
