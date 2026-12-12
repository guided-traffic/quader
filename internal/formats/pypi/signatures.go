package pypi

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"strconv"
	"strings"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/untrusted"
)

// The signatures of PyPI (R-PYPI-024, R-PYPI-027, signatures.md R-SIG-002, R-SIG-044): a publisher's PEP 740 attestations, kept in the
// provenance object beside the file they cover, each a signature of the scheme pep740 held to the publisher statement of its bundle;
// Quader's receipt attestation is made of every wheel and source distribution a repository receives, never of a companion (a wheel's
// core metadata, a provenance).

// predicateSLSA is the predicate type of a PEP 740 attestation of SLSA provenance; every other one is read as PyPI's publish
// attestation, whose predicate the verifier checks (signatures.md R-SIG-080).
const predicateSLSA = "https://slsa.dev/provenance/v1"

// maxDetected bounds the attestations of one provenance a detector names (signatures.md R-SIG-013): an upload stores at most
// maxAttestations, a remote's upstream may hold more.
const maxDetected = 32

// Signatures implements formats.Format.
func (f *Format) Signatures() formats.SignatureAdapter { return signatureAdapter{} }

type signatureAdapter struct{}

var _ formats.SignatureAdapter = signatureAdapter{}

// Declaration implements formats.SignatureAdapter: the row of PyPI in R-SIG-002 and R-SIG-044.
func (signatureAdapter) Declaration() formats.SignatureDeclaration {
	const (
		location = "the provenance <file>.provenance beside the file"
		covers   = "the wheel or source distribution the statement names by its file name and SHA-256"
		client   = "the provenance at the file's URL with .provenance appended"
	)
	return formats.SignatureDeclaration{
		Kinds: []formats.SignatureKind{
			{
				Name: "publish attestation", Schemes: []string{formats.SignatureSchemePEP740}, Role: formats.SignatureRolePublisher,
				Location: location, Covers: covers, Client: client,
			},
			{
				Name: "provenance attestation", Schemes: []string{formats.SignatureSchemePEP740}, Role: formats.SignatureRoleProvenance,
				Location: location, Covers: covers, Client: client,
			},
		},
		Attests: "every wheel and source distribution",
	}
}

// provenanceObject is PEP 740's provenance object as the detector reads it.
type provenanceObject struct {
	Bundles []struct {
		Publisher    json.RawMessage   `json:"publisher"`
		Attestations []json.RawMessage `json:"attestations"`
	} `json:"attestation_bundles"`
}

// Detect implements formats.SignatureAdapter (R-PYPI-027): each attestation of a stored provenance is a signature of the file beside it,
// a part of the provenance located by its JSON pointer, held to its bundle's publisher statement. Anything else names nothing.
func (signatureAdapter) Detect(_ context.Context, ev formats.SignatureEvent) ([]formats.SignatureCandidate, error) {
	if _, ok := provenanceOf(ev.Path.Path); !ok {
		return nil, nil
	}
	data, err := ev.Content.Bytes(untrusted.DefaultLimits().Bound())
	if err != nil {
		return nil, err
	}
	var doc provenanceObject
	if err := untrusted.UnmarshalJSON(data, untrusted.Limits{}, &doc); err != nil {
		return nil, err
	}
	file := strings.TrimSuffix(ev.Path.Path, suffixProvenance)
	var out []formats.SignatureCandidate
	for b, bundle := range doc.Bundles {
		for a, att := range bundle.Attestations {
			if len(out) >= maxDetected {
				return out, nil
			}
			if len(att) == 0 || len(att) > formats.MaxSignatureRaw {
				continue
			}
			pointer := "#/attestation_bundles/" + strconv.Itoa(b) + "/attestations/" + strconv.Itoa(a)
			out = append(out, formats.SignatureCandidate{
				Object: formats.SignatureLocator{
					Path: ev.Path.Path, Locator: pointer, SHA256: sha256.Sum256(att), Size: int64(len(att)), MediaType: "application/json",
				},
				SubjectPath: file, SubjectName: pathBase(file), Role: attestationRole(att), SchemeHint: formats.SignatureSchemePEP740,
				Source: formats.SignatureSourceSibling, Location: ev.Path.Path + pointer, Publisher: compactJSON(bundle.Publisher),
			})
		}
	}
	return out, nil
}

// attestationRole reads an attestation's predicate type from its statement: SLSA provenance is the role provenance, every other one
// publisher. A statement that does not read is the publisher's too; the verifier says what is wrong with it.
func attestationRole(att []byte) string {
	var a struct {
		Envelope struct {
			Statement string `json:"statement"`
		} `json:"envelope"`
	}
	if json.Unmarshal(att, &a) != nil {
		return formats.SignatureRolePublisher
	}
	stmt, err := base64.StdEncoding.DecodeString(a.Envelope.Statement)
	if err != nil {
		return formats.SignatureRolePublisher
	}
	var st struct {
		PredicateType string `json:"predicateType"`
	}
	if json.Unmarshal(stmt, &st) == nil && st.PredicateType == predicateSLSA {
		return formats.SignatureRoleProvenance
	}
	return formats.SignatureRolePublisher
}

// compactJSON is a bundle's publisher statement compact, nil for none; the core drops a candidate whose statement is no object or too
// large (signatures.md R-SIG-080).
func compactJSON(raw json.RawMessage) []byte {
	if len(raw) == 0 || string(raw) == "null" {
		return nil
	}
	var b bytes.Buffer
	if json.Compact(&b, raw) != nil {
		return raw
	}
	return b.Bytes()
}

// Gate implements formats.SignatureAdapter (R-SIG-063, Q-PYPI-47): a wheel and a source distribution are artifacts, a provenance a
// signature file the core passes while the verifier read it as a signature of a stored file, and a wheel's core metadata nothing of its
// own: resolvers read it of many candidates they never install, and the chosen file is judged when it is fetched.
func (signatureAdapter) Gate(_ context.Context, _ formats.Host, _ formats.RepoRef, items []formats.GateItem) ([]formats.GateSubject, error) {
	out := make([]formats.GateSubject, len(items))
	for i, it := range items {
		if _, ok := fileOf(it.Path); ok {
			out[i].Kind = formats.GateArtifact
		} else if _, ok := provenanceOf(it.Path); ok {
			out[i].Kind = formats.GateSignatureFile
		}
	}
	return out, nil
}

// AttestationSubjects implements formats.SignatureAdapter (R-SIG-044): a distribution file is attested under its project and its
// canonical version; a companion and any other item are not.
func (signatureAdapter) AttestationSubjects(_ context.Context, _ formats.Host, _ formats.RepoRef, items []formats.AttestationItem) ([]formats.AttestationSubject, error) {
	out := make([]formats.AttestationSubject, len(items))
	for i, it := range items {
		if d, ok := fileOf(it.Path); ok {
			out[i] = formats.AttestationSubject{Attested: true, Name: d.Project, Version: d.Version.Canonical()}
		}
	}
	return out, nil
}
