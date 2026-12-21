package vsx

import (
	"context"

	"github.com/guided-traffic/quader/internal/formats"
)

// The signatures of the format (R-VSX-015, signatures.md R-SIG-002, R-SIG-044): Open VSX's registry signature over the whole .vsix, which a
// remote checks at the fill and refuses a .vsix it does not verify (fill.go). The store keeps the .sigzip as the signature object of its
// .vsix; the scheme's check in the store is VSX-6's, so until then the store's verdict is unsupported and the fill's check is the one that
// counts (Q-VSX-45). The gate judges nothing. Quader's receipt attestation is made of every .vsix a repository receives, a remote's
// fill included.

// Signatures implements formats.Format.
func (f *Format) Signatures() formats.SignatureAdapter { return signatureAdapter{} }

type signatureAdapter struct{}

var _ formats.SignatureAdapter = signatureAdapter{}

// Declaration implements formats.SignatureAdapter: the row of the format in R-SIG-002 and R-SIG-044.
func (signatureAdapter) Declaration() formats.SignatureDeclaration {
	return formats.SignatureDeclaration{
		Kinds: []formats.SignatureKind{{
			Name: "Open VSX registry signature", Schemes: []string{formats.SignatureSchemeOpenVSXEd25519}, Role: formats.SignatureRoleRegistry,
			Location: "the version's .sigzip beside the .vsix: the 64 bytes of .signature.sig, with the key a PEM public key at " +
				"api/-/public-key/<id> of the registry",
			Covers: "the whole .vsix, by Ed25519",
			Client: "files.signature and files.publicKey of Open VSX's version document, which ovsx verify reads; the editors check none",
		}},
		Attests: "every .vsix",
	}
}

// Detect implements formats.SignatureAdapter: a version's .sigzip is the registry's signature of its .vsix (R-VSX-015), named from either
// side, as either is stored second: the .sigzip's document names its .vsix as the subject, the .vsix names its .sigzip as the object. The
// whole .sigzip is the object; its .signature.sig is the signature the scheme checks. The store attaches a candidate once both are stored.
func (signatureAdapter) Detect(_ context.Context, ev formats.SignatureEvent) ([]formats.SignatureCandidate, error) {
	l, ok := parseStored(ev.Path.Path)
	if !ok || ev.Path.Folder {
		return nil, nil
	}
	c := formats.SignatureCandidate{
		Role: formats.SignatureRoleRegistry, SchemeHint: formats.SignatureSchemeOpenVSXEd25519, Source: formats.SignatureSourceSibling,
		Location: l.as(fileSigzip).stored(),
	}
	switch l.kind {
	case fileSigzip:
		c.Object, c.SubjectPath = formats.SignatureLocator{Path: ev.Path.Path, MediaType: mediaZip}, l.as(fileVSIX).stored()
	case fileVSIX:
		if len(ev.Digests.SHA256) != 32 {
			return nil, nil
		}
		c.Object, c.Subject = formats.SignatureLocator{Path: c.Location, MediaType: mediaZip}, [32]byte(ev.Digests.SHA256)
	default:
		return nil, nil
	}
	return []formats.SignatureCandidate{c}, nil
}

// Gate implements formats.SignatureAdapter (R-SIG-063): the publishers of the format sign nothing, so the gate judges nothing.
func (signatureAdapter) Gate(_ context.Context, _ formats.Host, _ formats.RepoRef, items []formats.GateItem) ([]formats.GateSubject, error) {
	return formats.GateNoneFor(items), nil
}

// AttestationSubjects implements formats.SignatureAdapter (R-SIG-044): a .vsix is attested under its extension's ID and its version; a
// .sha256, a .sigzip, a key and a document are not.
func (signatureAdapter) AttestationSubjects(_ context.Context, _ formats.Host, _ formats.RepoRef, items []formats.AttestationItem) ([]formats.AttestationSubject, error) {
	out := formats.AttestNoneFor(items)
	for i, it := range items {
		if l, ok := parseStored(it.Path); ok && l.kind == fileVSIX {
			out[i] = formats.AttestationSubject{Attested: true, Name: l.ext.id(), Version: l.version}
		}
	}
	return out, nil
}
