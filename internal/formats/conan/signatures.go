package conan

import (
	"context"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/conan/manifest"
	"github.com/guided-traffic/quader/internal/formats/conan/pkgsign"
)

// The signatures of Conan (R-CONAN-029, Q-CONAN-34, signatures.md R-SIG-002, R-SIG-044, R-SIG-063). No scheme Quader verifies: a package
// signing plugin's files are kept as metadata files, and its signatures file marks the revision with "Scheme not supported" and the
// plugin's method and provider (internal/signatures/scheme/conanplugin). Quader's receipt attestation is made of every file of a revision
// but those below metadata/, which a client may change.

// Signatures implements formats.Format.
func (f *Format) Signatures() formats.SignatureAdapter { return signatureAdapter{} }

type signatureAdapter struct{}

var _ formats.SignatureAdapter = signatureAdapter{}

// Declaration implements formats.SignatureAdapter: the row of Conan in R-SIG-002 and R-SIG-044.
func (signatureAdapter) Declaration() formats.SignatureDeclaration {
	return formats.SignatureDeclaration{
		Attests: "every file of a revision but its metadata/ files",
		Kinds: []formats.SignatureKind{{
			Name: "package signing plugin", Schemes: []string{formats.SignatureSchemeUnknown}, Role: formats.SignatureRolePublisher,
			Location: pkgsign.File + " of the revision", Covers: "a recipe revision or a package revision, by its " + manifest.FileName,
			Client: "the revision's metadata files, downloaded with it",
		}},
	}
}

// Detect implements formats.SignatureAdapter: the plugin's file signs the manifest of its revision. Either may be stored first (the client
// sends the manifest before it), so both commits name the pair and the core keeps it once both are stored.
func (signatureAdapter) Detect(_ context.Context, ev formats.SignatureEvent) ([]formats.SignatureCandidate, error) {
	l, ok := parseStored(ev.Path.Path)
	if !ok || ev.Item.ID == 0 || l.file != pkgsign.File && l.file != manifest.FileName {
		return nil, nil
	}
	return []formats.SignatureCandidate{{
		Object: formats.SignatureLocator{Path: l.stored(pkgsign.File), MediaType: pkgsign.MediaType}, SubjectPath: l.stored(manifest.FileName),
		Role: formats.SignatureRolePublisher, SchemeHint: formats.SignatureSchemeUnknown, Source: formats.SignatureSourceSibling,
		Location: l.stored(pkgsign.File),
	}}, nil
}

// Gate implements formats.SignatureAdapter (R-SIG-063): Quader verifies no signature of a Conan revision, so the gate judges nothing.
func (signatureAdapter) Gate(_ context.Context, _ formats.Host, _ formats.RepoRef, items []formats.GateItem) ([]formats.GateSubject, error) {
	return formats.GateNoneFor(items), nil
}

// AttestationSubjects implements formats.SignatureAdapter (R-SIG-044): a revision's files under the package and its version, the names of
// their path.
func (signatureAdapter) AttestationSubjects(_ context.Context, _ formats.Host, _ formats.RepoRef, items []formats.AttestationItem) ([]formats.AttestationSubject, error) {
	out := formats.AttestNoneFor(items)
	for i, it := range items {
		if l, ok := parseStored(it.Path); ok && !isMetadata(l.file) {
			out[i] = formats.AttestationSubject{Attested: true, Name: l.ref.Name, Version: l.ref.VersionText()}
		}
	}
	return out, nil
}
