// Package sigstoretest is a virtual Sigstore for tests and the fixtures of tests (signatures.md R-SIG-080): a Fulcio authority of its own
// (a root and an intermediate) that issues ten-minute certificates carrying a CI job's Fulcio extensions, the transparency log of
// sigstore-go's VirtualSigstore (an entry with its inclusion promise and proof), the trusted root that knows both, and what they sign: a
// PEP 740 attestation object, a Sigstore bundle of version 0.3, and a PEP 740 provenance object of bundles.
//
// It is test code: the unit tests of internal/signatures import it, and internal/tools/sigstorefixtures writes with it the fixtures that
// integration areas commit so that they import no Sigstore package. No shipped binary links it. Its trusted root has no end of validity
// and its authorities are valid from 2020 to 2100, so a fixture written once verifies at its own log time for good.
package sigstoretest

import (
	"crypto"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/asn1"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"math/big"
	"net/url"
	"time"

	"github.com/secure-systems-lab/go-securesystemslib/dsse"
	protobundle "github.com/sigstore/protobuf-specs/gen/pb-go/bundle/v1"
	protocommon "github.com/sigstore/protobuf-specs/gen/pb-go/common/v1"
	protodsse "github.com/sigstore/protobuf-specs/gen/pb-go/dsse"
	protorekor "github.com/sigstore/protobuf-specs/gen/pb-go/rekor/v1"
	"github.com/sigstore/sigstore-go/pkg/root"
	"github.com/sigstore/sigstore-go/pkg/testing/ca"
	"github.com/sigstore/sigstore-go/pkg/tlog"
	"google.golang.org/protobuf/encoding/protojson"
)

// The predicate types of PEP 740 and the payload type of an in-toto statement.
const (
	PredicatePublish = "https://docs.pypi.org/attestations/publish/v1"
	PredicateSLSA    = "https://slsa.dev/provenance/v1"
	payloadInToto    = "application/vnd.in-toto+json"
	mediaBundleV03   = "application/vnd.dev.sigstore.bundle.v0.3+json"
)

// The validity of the authorities and of the log.
var (
	validFrom  = time.Date(2020, 1, 1, 0, 0, 0, 0, time.UTC)
	validUntil = time.Date(2100, 1, 1, 0, 0, 0, 0, time.UTC)
)

// Sigstore is one virtual Sigstore.
type Sigstore struct {
	vs       *ca.VirtualSigstore
	root     *x509.Certificate
	inter    *x509.Certificate
	interKey *ecdsa.PrivateKey
	logID    []byte
}

// New makes a virtual Sigstore with fresh keys.
func New() (*Sigstore, error) {
	vs, err := ca.NewVirtualSigstore()
	if err != nil {
		return nil, err
	}
	rootKey, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return nil, err
	}
	interKey, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return nil, err
	}
	s := &Sigstore{vs: vs, interKey: interKey}
	if s.root, err = issue(authority("Virtual Fulcio Root", 1), nil, rootKey.Public(), rootKey); err != nil {
		return nil, err
	}
	if s.inter, err = issue(authority("Virtual Fulcio Intermediate", 2), s.root, interKey.Public(), rootKey); err != nil {
		return nil, err
	}
	id, err := vs.RekorLogID()
	if err != nil {
		return nil, err
	}
	if s.logID, err = hex.DecodeString(id); err != nil {
		return nil, err
	}
	return s, nil
}

// TrustedRoot is the trusted_root.json that knows the authority and the log, valid from 2020 without an end.
func (s *Sigstore) TrustedRoot() ([]byte, error) { return s.trustedRoot(true) }

// AuthorityRoot is a trusted_root.json that knows the authority and not the log: no entry of this Sigstore proves a time under it.
func (s *Sigstore) AuthorityRoot() ([]byte, error) { return s.trustedRoot(false) }

func (s *Sigstore) trustedRoot(withLog bool) ([]byte, error) {
	fca := &root.FulcioCertificateAuthority{
		Root: s.root, Intermediates: []*x509.Certificate{s.inter}, ValidityPeriodStart: validFrom, URI: "https://fulcio.virtual.example",
	}
	logs := map[string]*root.TransparencyLog{}
	for id, tl := range s.vs.RekorLogs() {
		if !withLog {
			break
		}
		raw, err := hex.DecodeString(id)
		if err != nil {
			return nil, err
		}
		logs[id] = &root.TransparencyLog{
			BaseURL: tl.BaseURL, ID: raw, ValidityPeriodStart: validFrom, HashFunc: crypto.SHA256, PublicKey: tl.PublicKey,
			SignatureHashFunc: crypto.SHA256,
		}
	}
	tr, err := root.NewTrustedRoot(root.TrustedRootMediaType01, []root.CertificateAuthority{fca}, map[string]*root.TransparencyLog{}, nil, logs)
	if err != nil {
		return nil, err
	}
	return tr.MarshalJSON()
}

// Identity is what a certificate names: its alternative name (a URI or an e-mail), its OIDC issuer, and Fulcio's extensions 1.9 to 1.22
// by the last arc of their OID (https://github.com/sigstore/fulcio/blob/main/docs/oid-info.md).
type Identity struct {
	SAN    string
	Issuer string
	Ext    map[int]string
}

// GitHub is a GitHub Actions job of repository ("acme/tools") running workflow ("release.yml") on trigger ("push") at refs/heads/main.
func GitHub(repository, workflow, trigger string) Identity {
	repo := "https://github.com/" + repository
	cfg := repo + "/.github/workflows/" + workflow + "@refs/heads/main"
	return Identity{SAN: cfg, Issuer: "https://token.actions.githubusercontent.com", Ext: map[int]string{
		9: cfg, 10: "0123456789abcdef0123456789abcdef01234567", 11: "github-hosted", 12: repo,
		13: "0123456789abcdef0123456789abcdef01234567", 14: "refs/heads/main", 18: cfg,
		19: "0123456789abcdef0123456789abcdef01234567", 20: trigger, 21: repo + "/actions/runs/1/attempts/1",
	}}
}

// GitLab is a GitLab CI/CD job of project ("group/tools") with the configuration at filepath (".gitlab-ci.yml") on gitlab.com.
func GitLab(project, filepath string) Identity {
	repo := "https://gitlab.com/" + project
	cfg := repo + "//" + filepath + "@refs/heads/main"
	return Identity{SAN: cfg, Issuer: "https://gitlab.com", Ext: map[int]string{
		9: cfg, 10: "89abcdef0123456789abcdef0123456789abcdef", 11: "gitlab-hosted", 12: repo,
		13: "89abcdef0123456789abcdef0123456789abcdef", 14: "refs/heads/main", 18: cfg, 20: "push", 21: repo + "/-/jobs/1",
	}}
}

// Google is a Google Cloud service account.
func Google(email string) Identity {
	return Identity{SAN: email, Issuer: "https://accounts.google.com"}
}

// CircleCI is a CircleCI pipeline of a project and a pipeline definition, from origin ("github.com/acme/tools") at refs/heads/main.
func CircleCI(projectID, pipelineDefinitionID, origin string) Identity {
	signer := "https://circleci.com/api/v2/projects/" + projectID + "/pipeline-definitions/" + pipelineDefinitionID
	return Identity{SAN: signer, Issuer: "https://oidc.circleci.com", Ext: map[int]string{9: signer, 12: origin, 14: "refs/heads/main"}}
}

// Signed is one statement signed by a certificate of the virtual Sigstore and logged.
type Signed struct {
	Certificate []byte // the leaf, DER
	Statement   []byte
	Signature   []byte
	Entry       *protorekor.TransparencyLogEntry
}

// Sign issues a ten-minute certificate of id from at, signs statement as a DSSE envelope with it, and logs it a minute later with an
// inclusion promise and proof.
func (s *Sigstore) Sign(id Identity, statement []byte, at time.Time) (*Signed, error) {
	return s.SignLoggedAt(id, statement, at, at.Add(time.Minute))
}

// SignLoggedAt is [Sigstore.Sign] logged at logged: a time outside the certificate's ten minutes makes an entry that proves nothing.
func (s *Sigstore) SignLoggedAt(id Identity, statement []byte, at, logged time.Time) (*Signed, error) {
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return nil, err
	}
	leaf, err := s.leaf(id, key, at)
	if err != nil {
		return nil, err
	}
	digest := sha256.Sum256(dsse.PAE(payloadInToto, statement))
	sig, err := ecdsa.SignASN1(rand.Reader, key, digest[:])
	if err != nil {
		return nil, err
	}
	env := &dsse.Envelope{PayloadType: payloadInToto, Payload: base64.StdEncoding.EncodeToString(statement), Signatures: []dsse.Signature{
		{Sig: base64.StdEncoding.EncodeToString(sig)},
	}}
	entry, err := s.vs.GenerateTlogEntry(leaf, env, sig, logged.Unix(), true)
	if err != nil {
		return nil, err
	}
	tle := entry.TransparencyLogEntry()
	if err := s.promise(tle, logged); err != nil {
		return nil, err
	}
	return &Signed{Certificate: leaf.Raw, Statement: statement, Signature: sig, Entry: tle}, nil
}

// promise sets the entry's kind and its signed entry timestamp, which the VirtualSigstore keeps to itself.
func (s *Sigstore) promise(tle *protorekor.TransparencyLogEntry, at time.Time) error {
	set, err := s.vs.RekorSignPayload(tlog.RekorPayload{
		Body: base64.StdEncoding.EncodeToString(tle.CanonicalizedBody), IntegratedTime: at.Unix(), LogIndex: tle.LogIndex,
		LogID: hex.EncodeToString(s.logID),
	})
	if err != nil {
		return err
	}
	var kv struct {
		Kind       string `json:"kind"`
		APIVersion string `json:"apiVersion"`
	}
	if err := json.Unmarshal(tle.CanonicalizedBody, &kv); err != nil {
		return err
	}
	tle.KindVersion = &protorekor.KindVersion{Kind: kv.Kind, Version: kv.APIVersion}
	tle.InclusionPromise = &protorekor.InclusionPromise{SignedEntryTimestamp: set}
	return nil
}

// leaf issues the certificate of id from at, valid ten minutes.
func (s *Sigstore) leaf(id Identity, key *ecdsa.PrivateKey, at time.Time) (*x509.Certificate, error) {
	serial, err := rand.Int(rand.Reader, big.NewInt(1<<62))
	if err != nil {
		return nil, err
	}
	tmpl := &x509.Certificate{
		SerialNumber: serial, NotBefore: at, NotAfter: at.Add(10 * time.Minute), KeyUsage: x509.KeyUsageDigitalSignature,
		ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageCodeSigning},
	}
	if u, err := url.Parse(id.SAN); err == nil && u.Scheme != "" {
		tmpl.URIs = []*url.URL{u}
	} else {
		tmpl.EmailAddresses = []string{id.SAN}
	}
	exts, err := extensions(id)
	if err != nil {
		return nil, err
	}
	tmpl.ExtraExtensions = exts
	return issue(tmpl, s.inter, key.Public(), s.interKey)
}

// extensions are Fulcio's extensions of id: 1.1 raw, 1.8 and later DER UTF8Strings.
func extensions(id Identity) ([]pkix.Extension, error) {
	oid := func(n int) asn1.ObjectIdentifier { return asn1.ObjectIdentifier{1, 3, 6, 1, 4, 1, 57264, 1, n} }
	out := []pkix.Extension{{Id: oid(1), Value: []byte(id.Issuer)}}
	values := map[int]string{8: id.Issuer}
	for n, v := range id.Ext {
		values[n] = v
	}
	for n := 8; n <= 22; n++ {
		v, ok := values[n]
		if !ok {
			continue
		}
		der, err := asn1.MarshalWithParams(v, "utf8")
		if err != nil {
			return nil, err
		}
		out = append(out, pkix.Extension{Id: oid(n), Value: der})
	}
	return out, nil
}

// Attestation is the PEP 740 attestation object of sg.
func (sg *Signed) Attestation() ([]byte, error) {
	entry, err := protojson.Marshal(sg.Entry)
	if err != nil {
		return nil, err
	}
	return json.Marshal(map[string]any{
		"version": 1,
		"verification_material": map[string]any{
			"certificate": base64.StdEncoding.EncodeToString(sg.Certificate), "transparency_entries": []json.RawMessage{entry},
		},
		"envelope": map[string]any{
			"statement": base64.StdEncoding.EncodeToString(sg.Statement), "signature": base64.StdEncoding.EncodeToString(sg.Signature),
		},
	})
}

// Bundle is the Sigstore bundle of version 0.3 of sg.
func (sg *Signed) Bundle() ([]byte, error) {
	return protojson.Marshal(&protobundle.Bundle{
		MediaType: mediaBundleV03,
		VerificationMaterial: &protobundle.VerificationMaterial{
			Content:     &protobundle.VerificationMaterial_Certificate{Certificate: &protocommon.X509Certificate{RawBytes: sg.Certificate}},
			TlogEntries: []*protorekor.TransparencyLogEntry{sg.Entry},
		},
		Content: &protobundle.Bundle_DsseEnvelope{DsseEnvelope: &protodsse.Envelope{
			Payload: sg.Statement, PayloadType: payloadInToto, Signatures: []*protodsse.Signature{{Sig: sg.Signature}},
		}},
	})
}

// Statement is an in-toto v1 statement of one subject: its name and its digest by alg ("sha256", "sha512").
func Statement(predicateType, name, alg string, digest []byte) []byte {
	return fmt.Appendf(nil, `{"_type":"https://in-toto.io/Statement/v1","subject":[{"name":%q,"digest":{%q:%q}}],"predicateType":%q,"predicate":null}`,
		name, alg, hex.EncodeToString(digest), predicateType)
}

// ProvenanceBundle is one bundle of a provenance object: a publisher statement and its attestations.
type ProvenanceBundle struct {
	Publisher    json.RawMessage   `json:"publisher"`
	Attestations []json.RawMessage `json:"attestations"`
}

// Provenance is a PEP 740 provenance object of bundles.
func Provenance(bundles ...ProvenanceBundle) ([]byte, error) {
	return json.Marshal(map[string]any{"version": 1, "attestation_bundles": bundles})
}

func authority(cn string, serial int64) *x509.Certificate {
	return &x509.Certificate{
		SerialNumber: big.NewInt(serial), Subject: pkix.Name{CommonName: cn, Organization: []string{"Virtual Sigstore"}},
		NotBefore: validFrom, NotAfter: validUntil, KeyUsage: x509.KeyUsageCertSign | x509.KeyUsageCRLSign, BasicConstraintsValid: true,
		IsCA: true,
	}
}

// issue signs tmpl with signer under parent; a nil parent makes it self-signed.
func issue(tmpl, parent *x509.Certificate, pub crypto.PublicKey, signer crypto.Signer) (*x509.Certificate, error) {
	if parent == nil {
		parent = tmpl
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, parent, pub, signer)
	if err != nil {
		return nil, err
	}
	return x509.ParseCertificate(der)
}
