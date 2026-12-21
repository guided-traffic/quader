package cran

import (
	"context"
	"errors"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/cran/pkgfile"
	"github.com/guided-traffic/quader/internal/formats/untrusted"
)

// The signatures of CRAN (formats/cran.md R-CRAN-027, signatures.md R-SIG-002, R-SIG-044, R-SIG-063): R 4.6's SHA256.sig, a detached
// OpenPGP signature of the package's SHA256 file, which names the SHA-256 and the size of every other file. The package is its subject and
// its SHA256 file its signed content: the platform's OpenPGP check reads the package and holds every file to the sums SHA256 names
// (content locator r-sha256, Q-CRAN-61). An index's MD5sum is no signature. Quader's receipt attestation is made of every package file,
// never of an index.

// kindPackageSignature is the one kind of signature of the format.
const kindPackageSignature = "package signature"

// attests is what Quader's receipt attestation is about in a CRAN repository (R-SIG-044).
const attests = "every package file (a source package or a binary); never an index or Meta/archive.rds"

// signatureMediaType is the media type of SHA256.sig as the detector hands it.
const signatureMediaType = "application/pgp-signature"

// Signatures implements formats.Format.
func (f *Format) Signatures() formats.SignatureAdapter { return signatureAdapter{f: f} }

type signatureAdapter struct{ f *Format }

var _ formats.SignatureAdapter = signatureAdapter{}

// Declaration implements formats.SignatureAdapter: the row of CRAN in R-SIG-002 and R-SIG-044. A package is named by its path in the
// gate's answers: the path tells a source package from each binary of one version.
func (signatureAdapter) Declaration() formats.SignatureDeclaration {
	return formats.SignatureDeclaration{Attests: attests, Kinds: []formats.SignatureKind{{
		Name: kindPackageSignature, Schemes: []string{formats.SignatureSchemeOpenPGP}, Role: formats.SignatureRolePublisher,
		Location: "inside the package, <pkg>/SHA256.sig, as R CMD build and R CMD INSTALL --build write it on request",
		Covers:   "the package's SHA256 file, which names the SHA-256 and the size of every other file",
		Client:   "inside the package; R checks it at the install against R_HOME/etc/keyrings and ~/.R/keyrings",
	}}}
}

// Detect implements formats.SignatureAdapter: a committed package file that holds SHA256.sig names it once, by its bytes, with the package
// as the subject and its SHA256 file as the signed content. It reads the package as the upload did (R-CRAN-004); a file pkgfile does not
// read, and a package without SHA256.sig, names nothing.
func (a signatureAdapter) Detect(ctx context.Context, ev formats.SignatureEvent) ([]formats.SignatureCandidate, error) {
	if ev.Item.ID == 0 {
		return nil, nil
	}
	archive, ok := packageArchive(ev.Path.Path)
	if !ok {
		return nil, nil
	}
	ra, err := ev.Content.ReaderAt()
	if err != nil {
		return nil, err
	}
	p, err := pkgfile.Read(ctx, ra, ev.Content.Size(), archive, untrusted.DefaultLimits().Tighten(a.f.Descriptor().Limits))
	var pe *pkgfile.Error
	switch {
	case errors.As(err, &pe):
		return nil, nil
	case err != nil:
		return nil, err
	case p.Signature == nil:
		return nil, nil
	}
	pkg := sum32(ev.Digests.SHA256)
	return []formats.SignatureCandidate{{
		Object: formats.SignatureLocator{Raw: p.Signature, MediaType: signatureMediaType}, Subject: pkg, Role: formats.SignatureRolePublisher,
		SchemeHint: formats.SignatureSchemeOpenPGP, Source: formats.SignatureSourceEmbedded, Location: ev.Path.Path,
		SignedContent: formats.SignatureLocator{Blob: pkg, Locator: formats.SignatureLocatorRSHA256},
	}}, nil
}

// Gate implements formats.SignatureAdapter (R-SIG-063): a package file is an artifact its own signature passes; an index and
// Meta/archive.rds are nothing of their own.
func (signatureAdapter) Gate(_ context.Context, _ formats.Host, _ formats.RepoRef, items []formats.GateItem) ([]formats.GateSubject, error) {
	out := formats.GateNoneFor(items)
	for i, it := range items {
		if _, ok := packageArchive(it.Path); ok {
			out[i].Kind = formats.GateArtifact
		}
	}
	return out, nil
}

// AttestationSubjects implements formats.SignatureAdapter (R-SIG-044): a package file is attested under its name and version as its file
// name says them, which the upload held to its DESCRIPTION (R-CRAN-010); nothing else is.
func (a signatureAdapter) AttestationSubjects(_ context.Context, _ formats.Host, _ formats.RepoRef, items []formats.AttestationItem) ([]formats.AttestationSubject, error) {
	out := formats.AttestNoneFor(items)
	for i, it := range items {
		if _, ok := packageArchive(it.Path); !ok {
			continue
		}
		info := a.f.Classify(formats.Path{Path: it.Path})
		out[i] = formats.AttestationSubject{Attested: true, Name: info.Package, Version: info.Version}
	}
	return out, nil
}

// packageArchive is the archive of a stored package file, a file of a contrib directory or a remote's nested file whose name names a
// package version; ok is false for every other path.
func packageArchive(p string) (pkgfile.Archive, bool) {
	l, ok := parsePath(p)
	if !ok || (l.kind != kindFile && l.kind != kindNested) || l.name == "" {
		return 0, false
	}
	_, _, a, ok := splitExt(l.file)
	return a, ok
}

func sum32(b []byte) [32]byte {
	var d [32]byte
	copy(d[:], b)
	return d
}
