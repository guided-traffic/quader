package rubygems

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"io"
	"strconv"
	"strings"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/rubygems/gemfile"
	"github.com/guided-traffic/quader/internal/formats/rubygems/names"
	"github.com/guided-traffic/quader/internal/formats/untrusted"
)

// The signatures of RubyGems (R-GEMS-027, signatures.md R-SIG-002, R-SIG-044, R-SIG-063): a signed .gem's <entry>.sig entries, checked as
// gem-x509 with the gem as the subject and its specification's cert_chain as the chain, and the Sigstore bundles of gem push
// --attestation, kept beside the .gem (R-GEMS-009) and read as provenance of it. Quader's receipt attestation is made of every .gem, never
// of the documents of an index or of a kept attestation.

// The kinds of signature of the format.
const (
	kindGemSignature = "gem signature"
	kindAttestation  = "provenance attestation"
)

// attests is what Quader's receipt attestation is about in a RubyGems repository (R-SIG-044).
const attests = "every .gem; never an index document, a specification's .rz or the attestations kept beside a .gem"

// Signatures implements formats.Format.
func (f *Format) Signatures() formats.SignatureAdapter { return signatureAdapter{} }

type signatureAdapter struct{}

var _ formats.SignatureAdapter = signatureAdapter{}

// Declaration implements formats.SignatureAdapter: the row of RubyGems in R-SIG-002 and R-SIG-044.
func (signatureAdapter) Declaration() formats.SignatureDeclaration {
	return formats.SignatureDeclaration{Attests: attests, ArtifactName: artifactName, Kinds: []formats.SignatureKind{
		{
			Name: kindGemSignature, Schemes: []string{formats.SignatureSchemeGemX509}, Role: formats.SignatureRolePublisher,
			Location: "inside the .gem: metadata.gz.sig, data.tar.gz.sig and checksums.yaml.gz.sig beside the entries they sign, the " +
				"certificates in the specification's cert_chain",
			Covers: "each entry by its SHA-256; the gem through metadata.gz and data.tar.gz, which must both be signed",
			Client: "gem install -P MediumSecurity or HighSecurity checks it against the certificates gem cert --add trusted; Bundler " +
				"does not",
		},
		{
			Name: kindAttestation, Schemes: []string{formats.SignatureSchemeSigstoreBundle}, Role: formats.SignatureRoleProvenance,
			Location: "the Sigstore bundles of gem push --attestation, kept as gems/<full>.gem.attestations.json beside the .gem",
			Covers:   "the .gem its in-toto statement names by its SHA-256",
			Client:   "no client of a RubyGems repository reads them; Quader shows them",
		},
	}}
}

// Detect implements formats.SignatureAdapter (R-GEMS-027): a committed .gem with <entry>.sig entries names one signature, by the bytes of
// data.tar.gz.sig (metadata.gz.sig for a gem that leaves its data unsigned, which the check refuses), with the gem as the subject; each
// bundle of a kept attestations file names one, a part of the file located by its JSON pointer, with the .gem beside it as the subject.
// Anything else names nothing.
func (signatureAdapter) Detect(ctx context.Context, ev formats.SignatureEvent) ([]formats.SignatureCandidate, error) {
	if gem, ok := strings.CutSuffix(ev.Path.Path, attestationsSuffix); ok && len(names.ParseGemPath(gem)) > 0 {
		return detectAttestations(ev, gem)
	}
	if ev.Item.ID == 0 || len(names.ParseGemPath(ev.Path.Path)) == 0 {
		return nil, nil
	}
	ra, err := ev.Content.ReaderAt()
	if err != nil {
		return nil, err
	}
	sigs, err := gemfile.ReadSignatures(ctx, io.NewSectionReader(ra, 0, ev.Content.Size()), untrusted.Limits{})
	if err != nil {
		// A stored .gem passed the read of its push; one the reader refuses now names nothing. A failure of the content's source is an
		// error.
		var e *errs.Error
		if errors.As(err, &e) || untrusted.IsTooLarge(err) {
			return nil, nil
		}
		return nil, err
	}
	var raw []byte
	for _, name := range []string{gemfile.Data, gemfile.Metadata, gemfile.Checksums} {
		if raw = sigs[name]; raw != nil {
			break
		}
	}
	if raw == nil {
		return nil, nil
	}
	return []formats.SignatureCandidate{{
		Object: formats.SignatureLocator{Raw: raw}, Subject: sum32(ev.Digests.SHA256), Role: formats.SignatureRolePublisher,
		SchemeHint: formats.SignatureSchemeGemX509, Source: formats.SignatureSourceEmbedded, Location: ev.Path.Path,
	}}, nil
}

// detectAttestations names each bundle of a kept attestations file (R-GEMS-009 keeps at most 16, each at most 64 KiB).
func detectAttestations(ev formats.SignatureEvent, gem string) ([]formats.SignatureCandidate, error) {
	data, err := ev.Content.Bytes(maxAttestations)
	if err != nil {
		return nil, err
	}
	var bundles []json.RawMessage
	if err := untrusted.UnmarshalJSON(data, untrusted.Limits{}, &bundles); err != nil {
		return nil, err
	}
	var out []formats.SignatureCandidate
	for i, b := range bundles {
		if i >= maxBundles {
			break
		}
		if len(b) == 0 || len(b) > formats.MaxSignatureRaw {
			continue
		}
		pointer := "#/" + strconv.Itoa(i)
		out = append(out, formats.SignatureCandidate{
			Object: formats.SignatureLocator{
				Path: ev.Path.Path, Locator: pointer, SHA256: sha256.Sum256(b), Size: int64(len(b)), MediaType: mediaAttestations,
			},
			SubjectPath: gem, Role: formats.SignatureRoleProvenance, SchemeHint: formats.SignatureSchemeSigstoreBundle,
			Source: formats.SignatureSourceSibling, Location: ev.Path.Path + pointer,
		})
	}
	return out, nil
}

// Gate implements formats.SignatureAdapter (R-SIG-063): a .gem is an artifact its own signature or a kept attestation passes; the
// attestations file is a signature file; the index documents and a specification's .rz are nothing of their own, rendered from the rows
// of the gems the gate judges when they are fetched.
func (signatureAdapter) Gate(_ context.Context, _ formats.Host, _ formats.RepoRef, items []formats.GateItem) ([]formats.GateSubject, error) {
	out := formats.GateNoneFor(items)
	for i, it := range items {
		switch {
		case len(names.ParseGemPath(it.Path)) > 0:
			out[i].Kind = formats.GateArtifact
		case isAttestations(it.Path):
			out[i].Kind = formats.GateSignatureFile
		}
	}
	return out, nil
}

// AttestationSubjects implements formats.SignatureAdapter (R-SIG-044): a .gem is attested under its gem's name and its version; of the
// readings of a full name that holds "-" more than once, the one the repository holds a file of. Nothing else is attested.
func (signatureAdapter) AttestationSubjects(ctx context.Context, h formats.Host, repo formats.RepoRef, items []formats.AttestationItem) ([]formats.AttestationSubject, error) {
	out := formats.AttestNoneFor(items)
	for i, it := range items {
		readings := names.ParseGemPath(it.Path)
		if len(readings) == 0 {
			continue
		}
		f, err := heldReading(ctx, h, repo, readings)
		if err != nil {
			return nil, err
		}
		out[i] = formats.AttestationSubject{Attested: true, Name: f.Name, Version: f.Version.String()}
	}
	return out, nil
}

// heldReading is the reading of a .gem's path the repository holds a live file of; the first (longest name) when the path has one
// reading or the repository holds none of them.
func heldReading(ctx context.Context, h formats.Host, repo formats.RepoRef, readings []names.Full) (names.Full, error) {
	st, err := hostPort(h)
	if len(readings) == 1 || err != nil {
		return readings[0], nil //nolint:nilerr // a host without the data port (a test's) attests under the first reading
	}
	for _, f := range readings {
		_, found, err := st.Spec(ctx, repo.ID, names.Fold(f.Name), f.Version.String(), f.Platform)
		if err != nil {
			return names.Full{}, err
		}
		if found {
			return f, nil
		}
	}
	return readings[0], nil
}

// artifactName names a .gem in RubyGems' words for the gate's answers: its full name, `rack-3.1.8` or `nokogiri-1.16.7-x86_64-linux`.
func artifactName(p string, _ formats.PathInfo) string {
	if len(names.ParseGemPath(p)) == 0 {
		return ""
	}
	return strings.TrimSuffix(strings.TrimPrefix(p, "gems/"), ".gem")
}

// isAttestations reports whether p is the attestations file kept beside a .gem.
func isAttestations(p string) bool {
	gem, ok := strings.CutSuffix(p, attestationsSuffix)
	return ok && len(names.ParseGemPath(gem)) > 0
}

func sum32(b []byte) [32]byte {
	var d [32]byte
	copy(d[:], b)
	return d
}
