package rpm

import (
	"context"
	"encoding/hex"
	"errors"
	"io"
	"slices"
	"strings"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/rpm/rpmfile"
	"github.com/guided-traffic/quader/internal/formats/untrusted"
)

// The signatures of RPM (formats/rpm.md R-RPM-030, signatures.md R-SIG-002, R-SIG-044, R-SIG-063): the OpenPGP signatures of a package's
// header that `rpmsign --addsign` writes into its signature header (RSAHEADER, DSAHEADER, rpm 6's OPENPGP). The package is their subject
// and its header their signed content: the platform's OpenPGP check reads the header and holds the payload to the digests the header names
// (signatures.md Q-SIG-510). The repomd.xml.asc of a root is Quader's own (local, virtual) or the upstream's, checked by the remote
// (R-RPM-017); neither is detected. Quader's receipt attestation is made of every package, never of a root's metadata or a key file.

// kindPackageSignature is the one kind of signature of the format.
const kindPackageSignature = "package signature"

// attests is what Quader's receipt attestation is about in an RPM repository (R-SIG-044).
const attests = "every package (.rpm); never a root's metadata, a key file or another file beside the packages"

// maxPackageSignatures bounds the signatures of one package a detector names (R-SIG-013): the signature header holds at most 64 KiB.
const maxPackageSignatures = 16

// signatureMediaType is the media type of a signature packet as the detector hands it.
const signatureMediaType = "application/pgp-signature"

// Signatures implements formats.Format.
func (f *Format) Signatures() formats.SignatureAdapter { return signatureAdapter{f: f} }

type signatureAdapter struct{ f *Format }

var _ formats.SignatureAdapter = signatureAdapter{}

// Declaration implements formats.SignatureAdapter: the row of RPM in R-SIG-002 and R-SIG-044.
func (signatureAdapter) Declaration() formats.SignatureDeclaration {
	return formats.SignatureDeclaration{Attests: attests, ArtifactName: artifactName, Kinds: []formats.SignatureKind{{
		Name: kindPackageSignature, Schemes: []string{formats.SignatureSchemeOpenPGP}, Role: formats.SignatureRolePublisher,
		Location: "the signature header of the .rpm: RSAHEADER, DSAHEADER and rpm 6's OPENPGP, as rpmsign --addsign writes them",
		Covers:   "the package's header, which names the digest of its payload",
		Client:   "inside the .rpm; rpm checks it with the keys of its database when gpgcheck=1",
	}}}
}

// Detect implements formats.SignatureAdapter: a committed package names each OpenPGP signature of its signature header once, by its
// packet's bytes, with the package as the subject and its header as the signed content. It reads the lead and the signature header only
// (at most 64 KiB); a file rpmfile does not read names nothing.
func (signatureAdapter) Detect(_ context.Context, ev formats.SignatureEvent) ([]formats.SignatureCandidate, error) {
	if ev.Item.ID == 0 {
		return nil, nil
	}
	if rp, ok := parsePath(ev.Path.Path); !ok || rp.kind != kindPackage {
		return nil, nil
	}
	ra, err := ev.Content.ReaderAt()
	if err != nil {
		return nil, err
	}
	sigs, err := rpmfile.ReadSignatures(io.NewSectionReader(ra, 0, ev.Content.Size()))
	if errors.Is(err, rpmfile.ErrMalformed) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	packets := sigs.HeaderSignatures()
	pkg := sum32(ev.Digests.SHA256)
	out := make([]formats.SignatureCandidate, 0, min(len(packets), maxPackageSignatures))
	for _, p := range packets[:min(len(packets), maxPackageSignatures)] {
		out = append(out, formats.SignatureCandidate{
			Object: formats.SignatureLocator{Raw: p, MediaType: signatureMediaType}, Subject: pkg, Role: formats.SignatureRolePublisher,
			SchemeHint: formats.SignatureSchemeOpenPGP, Source: formats.SignatureSourceEmbedded, Location: ev.Path.Path,
			SignedContent: formats.SignatureLocator{Blob: pkg, Locator: formats.SignatureLocatorRPMHeader},
		})
	}
	return out, nil
}

// Gate implements formats.SignatureAdapter (R-SIG-063): a package is an artifact its own signature passes; a root's metadata, the key
// files and any other file of a remote's tree are nothing of their own.
func (signatureAdapter) Gate(_ context.Context, _ formats.Host, _ formats.RepoRef, items []formats.GateItem) ([]formats.GateSubject, error) {
	out := formats.GateNoneFor(items)
	for i, it := range items {
		if packagePath(it.Path) {
			out[i].Kind = formats.GateArtifact
		}
	}
	return out, nil
}

// AttestationSubjects implements formats.SignatureAdapter (R-SIG-044): a package is attested under its name and <EVR>, read from its row
// where the repository holds one, else from its file name; nothing else is.
func (a signatureAdapter) AttestationSubjects(ctx context.Context, h formats.Host, repo formats.RepoRef, items []formats.AttestationItem) ([]formats.AttestationSubject, error) {
	out := formats.AttestNoneFor(items)
	for i, it := range items {
		if !packagePath(it.Path) {
			continue
		}
		info := a.f.Classify(formats.Path{Path: it.Path})
		name, version := info.Package, info.Version
		if st, err := hostPort(h); err == nil {
			row, found, err := st.Package(ctx, nil, repo.ID, it.Path)
			if err != nil {
				return nil, err
			}
			if found {
				name, version = row.Name, row.EVR
			}
		}
		if name == "" {
			name = artifactName(it.Path, info)
		}
		out[i] = formats.AttestationSubject{Attested: true, Name: name, Version: version}
	}
	return out, nil
}

// signatureKeys is the property rpm.signatureKey of a package (R-RPM-030, Q-RPM-53): the issuer fingerprint each header signature names,
// or the key ID where a packet names no fingerprint, the fingerprint's last 16 digits (Q-RPM-90), in lower-case hex as rpm -K prints
// it, joined by commas, in the order of HeaderSignatures; "" for a package without one. It is what the packets claim, read without a
// key: whether a key verifies a signature is the signature's verdict, never this property.
func signatureKeys(s rpmfile.Signatures) string {
	var out []string
	packets := s.HeaderSignatures()
	for _, p := range packets[:min(len(packets), maxPackageSignatures)] {
		facts, err := untrusted.OpenPGPSignatureFacts(p)
		if err != nil {
			continue
		}
		for _, f := range facts {
			named := f.Fingerprint
			if len(named) == 0 {
				named = f.KeyID
			}
			if fp := hex.EncodeToString(named); fp != "" && !slices.Contains(out, fp) {
				out = append(out, fp)
			}
		}
	}
	return strings.Join(out, ",")
}

// packagePath reports whether a stored path is a package file.
func packagePath(p string) bool {
	rp, ok := parsePath(p)
	return ok && rp.kind == kindPackage
}

// artifactName names a package in rpm's words for the gate's answers: its file name without .rpm, `quader-hello-1.0-1.noarch`.
func artifactName(p string, _ formats.PathInfo) string {
	if !packagePath(p) {
		return ""
	}
	return strings.TrimSuffix(p[strings.LastIndexByte(p, '/')+1:], packageExt)
}

func sum32(b []byte) [32]byte {
	var d [32]byte
	copy(d[:], b)
	return d
}
