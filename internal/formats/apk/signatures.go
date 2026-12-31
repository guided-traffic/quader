package apk

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"io"
	"strings"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/apk/adb"
	"github.com/guided-traffic/quader/internal/formats/apk/apkfile"
	"github.com/guided-traffic/quader/internal/formats/untrusted"
)

// The signatures of apk (formats/alpine.md R-APK-024, signatures.md R-SIG-002, R-SIG-044, R-SIG-063): a v2 package's signature members
// .SIGN.RSA*.<key file>, which abuild-sign writes ahead of the control member and which sign it, checked as apk-rsa with the package as
// the subject and its control member as the signed content (Q-SIG-512); a v3 package's signature blocks, recorded and read as a scheme
// Quader does not verify. The indexes of a local or virtual repository are signed with its own key, a remote's with its upstream's, and
// apk checks them; neither is detected. Quader's receipt attestation is made of every package, never of an index or a key file.

// kindPackageSignature is the one kind of signature of the format.
const kindPackageSignature = "package signature"

// attests is what Quader's receipt attestation is about in an apk repository (R-SIG-044).
const attests = "every package (.apk); never an index or a key file"

// Signatures implements formats.Format.
func (f *Format) Signatures() formats.SignatureAdapter { return signatureAdapter{f: f} }

type signatureAdapter struct{ f *Format }

var _ formats.SignatureAdapter = signatureAdapter{}

// Declaration implements formats.SignatureAdapter: the row of apk in R-SIG-002 and R-SIG-044.
func (signatureAdapter) Declaration() formats.SignatureDeclaration {
	return formats.SignatureDeclaration{Attests: attests, ArtifactName: artifactName, Kinds: []formats.SignatureKind{{
		Name: kindPackageSignature, Schemes: []string{formats.SignatureSchemeAPKRSA, formats.SignatureSchemeUnknown},
		Role: formats.SignatureRolePublisher,
		Location: "a v2 .apk's signature members .SIGN.RSA.<key>, .SIGN.RSA256.<key>, .SIGN.RSA512.<key> ahead of its control member, " +
			"as abuild-sign writes them; a v3 .apk's signature blocks, which Quader does not verify",
		Covers: "the package's control member, whose datahash names the SHA-256 of its data",
		Client: "inside the .apk; apk checks it with /etc/apk/keys only for a package added by its file name, a package of a repository by " +
			"the identity its signed index names",
	}}}
}

// Detect implements formats.SignatureAdapter: a committed package names each signature it starts with once, by its own bytes, with the
// package as the subject; a v2 member's signed content is the package's control member. It reads the signature members of a v2 package
// and the ADB and signature blocks of a v3 one, never the data; a file neither reader reads names nothing. The reading ends with ctx.
func (signatureAdapter) Detect(ctx context.Context, ev formats.SignatureEvent) ([]formats.SignatureCandidate, error) {
	if ev.Item.ID == 0 || !packagePath(ev.Path.Path) {
		return nil, nil
	}
	ra, err := ev.Content.ReaderAt()
	if err != nil {
		return nil, err
	}
	pkg := sum32(ev.Digests.SHA256)
	candidate := func(raw []byte, hint string, content formats.SignatureLocator) formats.SignatureCandidate {
		return formats.SignatureCandidate{
			Object: formats.SignatureLocator{Raw: raw}, Subject: pkg, Role: formats.SignatureRolePublisher, SchemeHint: hint,
			Source: formats.SignatureSourceEmbedded, Location: ev.Path.Path, SignedContent: content,
		}
	}
	br := bufio.NewReader(untrusted.WithContext(ctx, io.NewSectionReader(ra, 0, ev.Content.Size())))
	head, err := br.Peek(3)
	if err != nil && !errors.Is(err, io.EOF) {
		return nil, err
	}
	var out []formats.SignatureCandidate
	switch {
	case bytes.HasPrefix(head, []byte{0x1f, 0x8b}):
		sigs, err := apkfile.ReadSignatures(br)
		if err != nil {
			return refused(err)
		}
		control := formats.SignatureLocator{Blob: pkg, Locator: formats.SignatureLocatorAPKControl}
		for _, s := range sigs {
			raw := make([]byte, s.Size)
			if _, err := ra.ReadAt(raw, s.Offset); err != nil {
				return nil, err
			}
			out = append(out, candidate(raw, formats.SignatureSchemeAPKRSA, control))
		}
	case bytes.Equal(head, []byte("ADB")):
		sigs, err := adb.ReadPackageSignatures(br)
		if err != nil {
			return refused(err)
		}
		for _, s := range sigs {
			out = append(out, candidate(s.Block, formats.SignatureSchemeUnknown, formats.SignatureLocator{}))
		}
	}
	return out, nil
}

// refused is the answer of a stored file the readers refuse: nothing is named; a failure of the content's source is an error.
func refused(err error) ([]formats.SignatureCandidate, error) {
	var e *errs.Error
	if errors.As(err, &e) || untrusted.IsTooLarge(err) {
		return nil, nil
	}
	return nil, err
}

// Gate implements formats.SignatureAdapter (R-SIG-063): a package is an artifact its own signature passes; an index (generated in a
// local and a virtual repository, the upstream's in a remote) and a key file are nothing of their own.
func (signatureAdapter) Gate(_ context.Context, _ formats.Host, _ formats.RepoRef, items []formats.GateItem) ([]formats.GateSubject, error) {
	out := formats.GateNoneFor(items)
	for i, it := range items {
		if packagePath(it.Path) {
			out[i].Kind = formats.GateArtifact
		}
	}
	return out, nil
}

// AttestationSubjects implements formats.SignatureAdapter (R-SIG-044): a package is attested under the name and version its file name
// `<name>-<version>.apk` carries, which an upload holds to the package (R-APK-013); nothing else is.
func (signatureAdapter) AttestationSubjects(_ context.Context, _ formats.Host, _ formats.RepoRef, items []formats.AttestationItem) ([]formats.AttestationSubject, error) {
	out := formats.AttestNoneFor(items)
	for i, it := range items {
		ap, ok := parsePath(it.Path)
		if !ok || ap.kind != kindPackage {
			continue
		}
		name, version := ap.name, ap.version
		if name == "" {
			name = strings.TrimSuffix(ap.file, packageExt)
		}
		out[i] = formats.AttestationSubject{Attested: true, Name: name, Version: version}
	}
	return out, nil
}

// packagePath reports whether a stored path is a package file.
func packagePath(p string) bool {
	ap, ok := parsePath(p)
	return ok && ap.kind == kindPackage
}

// artifactName names a package in apk's words for the gate's answers: its file name without .apk, `libjpeg-9f-r0`.
func artifactName(p string, _ formats.PathInfo) string {
	ap, ok := parsePath(p)
	if !ok || ap.kind != kindPackage {
		return ""
	}
	return strings.TrimSuffix(ap.file, packageExt)
}

func sum32(b []byte) [32]byte {
	var d [32]byte
	copy(d[:], b)
	return d
}
