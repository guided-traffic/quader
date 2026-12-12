package sigstore

import (
	"bytes"
	"encoding/hex"
	"encoding/json"
	"strings"

	protobundle "github.com/sigstore/protobuf-specs/gen/pb-go/bundle/v1"
	protocommon "github.com/sigstore/protobuf-specs/gen/pb-go/common/v1"
	protodsse "github.com/sigstore/protobuf-specs/gen/pb-go/dsse"
	protorekor "github.com/sigstore/protobuf-specs/gen/pb-go/rekor/v1"
	"google.golang.org/protobuf/encoding/protojson"

	"github.com/guided-traffic/quader/internal/formats/pypi/dist"
	"github.com/guided-traffic/quader/internal/signatures"
	"github.com/guided-traffic/quader/internal/signatures/scheme"
)

// PEP 740's attestation object (the scheme pep740, signatures.md R-SIG-080, Q-SIG-454): `{"version": 1, "verification_material":
// {"certificate", "transparency_entries"}, "envelope": {"statement", "signature"}}`, the certificate DER, the statement and the signature
// in base64, each transparency entry Rekor's TransparencyLogEntry in protobuf JSON. The check converts it into a Sigstore bundle of
// version 0.3 with its certificate, its first transparency entry and a DSSE envelope of the statement and the signature, as
// pypi-attestations' Attestation.to_bundle does, so that the verifier of sigstore-bundle checks it. Beside that check the statement holds
// exactly one subject, named as the distribution file of the row (compared as PyPI parses file names) with the file's SHA-256, and one of
// PEP 740's two predicate types.

// The predicate types of a PEP 740 attestation: PyPI's publish attestation and SLSA provenance.
const (
	predicatePyPIPublish = "https://docs.pypi.org/attestations/publish/v1"
	predicateSLSAv1      = "https://slsa.dev/provenance/v1"
)

// statementV1 is the in-toto statement type PEP 740 requires.
const statementV1 = "https://in-toto.io/Statement/v1"

// mediaPEP740Bundle is the media type of the bundle an attestation is converted into.
const mediaPEP740Bundle = "application/vnd.dev.sigstore.bundle.v0.3+json"

// attestationObject is PEP 740's attestation object as the check reads it.
type attestationObject struct {
	Version              *int `json:"version"`
	VerificationMaterial struct {
		Certificate         string            `json:"certificate"`
		TransparencyEntries []json.RawMessage `json:"transparency_entries"`
	} `json:"verification_material"`
	Envelope struct {
		Statement string `json:"statement"`
		Signature string `json:"signature"`
	} `json:"envelope"`
}

// fromAttestation converts a PEP 740 attestation object into a bundle and parses it as one. A version other than 1 is unsupported
// (version_unsupported); a missing or unreadable member is malformed.
func fromAttestation(data []byte, l scheme.Limits) (*object, error) {
	var a attestationObject
	if err := json.Unmarshal(data, &a); err != nil || a.Version == nil {
		return nil, malformed("the PEP 740 attestation does not parse")
	}
	if *a.Version != 1 {
		return nil, unsupported(signatures.ReasonVersionUnsupported, "the attestation's version %d is not one Quader reads", *a.Version)
	}
	vm := a.VerificationMaterial
	cert, ok := decodeBase64(vm.Certificate)
	if !ok || len(cert) == 0 {
		return nil, malformed("the attestation carries no certificate")
	}
	if len(vm.TransparencyEntries) == 0 {
		return nil, malformed("the attestation carries no transparency entry")
	}
	stmt, okS := decodeBase64(a.Envelope.Statement)
	sig, okG := decodeBase64(a.Envelope.Signature)
	if !okS || !okG || len(stmt) == 0 || len(sig) == 0 {
		return nil, malformed("the attestation's envelope lacks its statement or its signature")
	}
	tle := new(protorekor.TransparencyLogEntry)
	if err := (protojson.UnmarshalOptions{DiscardUnknown: true}).Unmarshal(vm.TransparencyEntries[0], tle); err != nil {
		return nil, malformed("the attestation's first transparency entry does not parse")
	}
	pb := &protobundle.Bundle{
		MediaType: mediaPEP740Bundle,
		VerificationMaterial: &protobundle.VerificationMaterial{
			Content:     &protobundle.VerificationMaterial_Certificate{Certificate: &protocommon.X509Certificate{RawBytes: cert}},
			TlogEntries: []*protorekor.TransparencyLogEntry{tle},
		},
		Content: &protobundle.Bundle_DsseEnvelope{DsseEnvelope: &protodsse.Envelope{
			Payload: stmt, PayloadType: payloadInToto, Signatures: []*protodsse.Signature{{Sig: sig}},
		}},
	}
	return fromProto(pb, nil, l)
}

// checkAttestationStatement is the subject step of a pep740 signature: one subject, the row's file by name and by SHA-256, and a
// predicate type of PEP 740 (pypi-attestations' Attestation.verify).
func checkAttestationStatement(o *object, in scheme.Input) error {
	st := o.stmt
	if st.Type != statementV1 || (st.PredicateType != predicatePyPIPublish && st.PredicateType != predicateSLSAv1) {
		return unsupported(signatures.ReasonVersionUnsupported, "the statement %q of predicate type %q is not one of PEP 740's", st.Type, st.PredicateType)
	}
	if len(st.Subject) != 1 {
		return invalid(signatures.ReasonSubjectMismatch, "the statement names %d subjects, not exactly one", len(st.Subject))
	}
	sub := st.Subject[0]
	if !sameDistribution(sub.Name, in.SubjectName) {
		return invalid(signatures.ReasonSubjectMismatch, "the statement names the file %q, not %q", sub.Name, in.SubjectName)
	}
	if d, err := hex.DecodeString(sub.Digest["sha256"]); err != nil || !bytes.Equal(d, in.Subject[:]) {
		return invalid(signatures.ReasonDigestMismatch, "the statement's SHA-256 of %q is not the SHA-256 of the file", sub.Name)
	}
	o.artifactAlg, o.artifactDigest = "sha256", in.Subject[:]
	return nil
}

// sameDistribution reports whether two file names name the same distribution as PyPI parses them (pypi-attestations compares the
// parses of packaging): the kind, the normalized project, the version by PEP 440, a wheel's build tag and its set of compatibility tags,
// case-insensitive. A name that is no distribution's names none.
func sameDistribution(a, b string) bool {
	fa, err := dist.Parse(a)
	if err != nil {
		return false
	}
	fb, err := dist.Parse(b)
	if err != nil {
		return false
	}
	if fa.Kind != fb.Kind || fa.Project != fb.Project || !fa.Version.Equal(fb.Version) {
		return false
	}
	if fa.Kind != dist.Wheel {
		return true
	}
	return dist.CompareBuild(fa.Build, fb.Build) == 0 && sameTags(fa, fb)
}

// sameTags compares the expanded compatibility tags of two wheels.
func sameTags(a, b dist.File) bool {
	set := func(f dist.File) map[string]bool {
		out := map[string]bool{}
		for _, t := range f.Tags() {
			out[strings.ToLower(t)] = true
		}
		return out
	}
	sa, sb := set(a), set(b)
	if len(sa) != len(sb) {
		return false
	}
	for t := range sa {
		if !sb[t] {
			return false
		}
	}
	return true
}
