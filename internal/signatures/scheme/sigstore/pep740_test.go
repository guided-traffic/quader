package sigstore

import (
	"bytes"
	"crypto/sha256"
	"crypto/sha512"
	"encoding/json"
	"os"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/signatures"
	"github.com/guided-traffic/quader/internal/signatures/scheme"
	"github.com/guided-traffic/quader/internal/signatures/scheme/sigstore/sigstoretest"
	"github.com/guided-traffic/quader/internal/signatures/shipped"
)

// The publisher statement and the scheme pep740 (R-SIG-080): sampleproject 4.0.0's wheel and its provenance as pypi.org served them on
// 2026-12-12 (testdata/pep740, 4,661 and 9,060 bytes), checked under the release's public root, and attestations and bundles of a virtual
// Sigstore made in the test (a few kilobytes each) for every kind of statement. No request leaves the process.

const (
	sampleWheel      = "sampleproject-4.0.0-py3-none-any.whl"
	sampleProvenance = "testdata/pep740/" + sampleWheel + ".provenance"
	sampleIdentity   = "https://github.com/pypa/sampleproject/.github/workflows/release.yml@refs/heads/main"
	sampleLocator    = "#/attestation_bundles/0/attestations/0"
)

// sampleInput is the check of sampleproject's wheel attestation as the worker hands it, with publisher as its statement.
func sampleInput(t *testing.T, publisher []byte) scheme.Input {
	t.Helper()
	wheel, err := os.ReadFile("testdata/pep740/" + sampleWheel)
	if err != nil {
		t.Fatal(err)
	}
	prov, err := os.ReadFile(sampleProvenance)
	if err != nil {
		t.Fatal(err)
	}
	return scheme.Input{
		Scheme: signatures.SchemePEP740, Role: signatures.RolePublisher, Raw: prov, Locator: sampleLocator, ObjectSize: int64(len(prov)),
		Subject: sha256.Sum256(wheel), SubjectName: sampleWheel, Publisher: publisher,
		Roots: []scheme.SigstoreRoot{{TrustedRoot: shipped.Release().TrustedRoot}}, Now: time.Now(),
	}
}

// samplePublisher is the provenance's own bundle publisher.
func samplePublisher(t *testing.T) []byte {
	t.Helper()
	prov, err := os.ReadFile(sampleProvenance)
	if err != nil {
		t.Fatal(err)
	}
	var doc struct {
		Bundles []struct {
			Publisher json.RawMessage `json:"publisher"`
		} `json:"attestation_bundles"`
	}
	if err := json.Unmarshal(prov, &doc); err != nil || len(doc.Bundles) != 1 {
		t.Fatalf("the provenance does not parse: %v", err)
	}
	return doc.Bundles[0].Publisher
}

func TestR_SIG_080_SampleprojectsProvenanceIsValidUnderThePublicRootAtItsLogTime(t *testing.T) {
	pub := samplePublisher(t)
	out := check(t, sampleInput(t, pub))
	wantState(t, out, signatures.StateValid, "")
	r := out.Result
	if r.Role != signatures.RolePublisher || r.PredicateType != predicatePyPIPublish {
		t.Fatalf("role %s, predicate %s", r.Role, r.PredicateType)
	}
	if want := time.Unix(1730932628, 0).UTC(); r.TimeProof != "log" || !r.ProvenAt.Equal(want) {
		t.Fatalf("proven %v by %q, want %v by the log", r.ProvenAt, r.TimeProof, want)
	}
	var s signatures.Signer
	if err := json.Unmarshal(r.Signer, &s); err != nil {
		t.Fatal(err)
	}
	if s.Identity != sampleIdentity || !bytes.Equal(s.Publisher, pub) {
		t.Fatalf("identity %q, publisher %s", s.Identity, s.Publisher)
	}
	if out.Evidence == nil || out.Evidence.Sigstore == nil || len(out.Evidence.Sigstore.Bundle) == 0 {
		t.Fatal("no bundle in the evidence for the trust step")
	}
	t.Run("the trust step judges the converted bundle under the public root", func(t *testing.T) {
		j, err := Judge(out.Evidence.Sigstore, mustRoot(t, shipped.Release().TrustedRoot), Identity{Identity: sampleIdentity})
		if err != nil || !j.Known || j.Proof != "log" {
			t.Fatalf("judgement %+v, %v", j, err)
		}
	})
	t.Run("held to another repository it is invalid", func(t *testing.T) {
		other := bytes.Replace(pub, []byte("pypa/sampleproject"), []byte("pypa/other"), 1)
		wantState(t, check(t, sampleInput(t, other)), signatures.StateInvalid, signatures.ReasonPublisherMismatch)
	})
	t.Run("without a statement it is checked as before", func(t *testing.T) {
		wantState(t, check(t, sampleInput(t, nil)), signatures.StateValid, "")
	})
	t.Run("for another file it is invalid", func(t *testing.T) {
		in := sampleInput(t, pub)
		in.SubjectName = "sampleproject-4.0.1-py3-none-any.whl"
		wantState(t, check(t, in), signatures.StateInvalid, signatures.ReasonSubjectMismatch)
	})
}

// virtual is the virtual Sigstore of the statement tests, its root handed as an anchor's.
type virtual struct {
	vs    *sigstoretest.Sigstore
	roots []scheme.SigstoreRoot
	at    time.Time
}

func newVirtual(t *testing.T) *virtual {
	t.Helper()
	vs, err := sigstoretest.New()
	if err != nil {
		t.Fatal(err)
	}
	tr, err := vs.TrustedRoot()
	if err != nil {
		t.Fatal(err)
	}
	return &virtual{vs: vs, roots: []scheme.SigstoreRoot{{AnchorID: 9, TrustedRoot: tr}}, at: time.Date(2026, 3, 1, 12, 0, 0, 0, time.UTC)}
}

const toolsWheel = "acme_tools-1.0-py3-none-any.whl"

var toolsBytes = []byte("PK\x03\x04 a wheel of acme-tools")

// attestation is a pep740 check of toolsWheel attested by id, with statement as the statement's bytes when not nil.
func (v *virtual) attestation(t *testing.T, id sigstoretest.Identity, stmt []byte, publisher string) scheme.Input {
	t.Helper()
	sum := sha256.Sum256(toolsBytes)
	if stmt == nil {
		stmt = sigstoretest.Statement(sigstoretest.PredicatePublish, toolsWheel, "sha256", sum[:])
	}
	sg, err := v.vs.Sign(id, stmt, v.at)
	if err != nil {
		t.Fatal(err)
	}
	obj, err := sg.Attestation()
	if err != nil {
		t.Fatal(err)
	}
	return scheme.Input{
		Scheme: signatures.SchemePEP740, Role: signatures.RolePublisher, Raw: obj, ObjectSize: int64(len(obj)), Subject: sum,
		SubjectName: toolsWheel, Publisher: []byte(publisher), Roots: v.roots, Now: time.Now(),
	}
}

func TestR_SIG_080_ThePublisherStatementHoldsTheCertificateToItsPublisher(t *testing.T) {
	v := newVirtual(t)
	const (
		gh     = `{"kind":"GitHub","repository":"acme/tools","workflow":"release.yml","environment":"","claims":null}`
		gl     = `{"kind":"GitLab","repository":"group/tools","workflow_filepath":".gitlab-ci.yml","environment":"","claims":{}}`
		google = `{"kind":"Google","email":"release@acme.example","sub":"1234"}`
		circle = `{"kind":"CircleCI","project_id":"p-1","pipeline_definition_id":"d-1","vcs_origin":"github.com/acme/tools","vcs_ref":"refs/heads/main"}`
	)
	cases := []struct {
		name      string
		id        sigstoretest.Identity
		publisher string
		state     signatures.State
		reason    string
	}{
		{"GitHub's workflow it names", sigstoretest.GitHub("acme/tools", "release.yml", "push"), gh, signatures.StateValid, ""},
		{"GitHub, another repository", sigstoretest.GitHub("acme/other", "release.yml", "push"), gh, signatures.StateInvalid, signatures.ReasonPublisherMismatch},
		{"GitHub, another workflow file", sigstoretest.GitHub("acme/tools", "nightly.yml", "push"), gh, signatures.StateInvalid, signatures.ReasonPublisherMismatch},
		{"GitHub, the trigger pull_request_target", sigstoretest.GitHub("acme/tools", "release.yml", "pull_request_target"), gh, signatures.StateInvalid, signatures.ReasonPublisherMismatch},
		{"GitLab's pipeline it names", sigstoretest.GitLab("group/tools", ".gitlab-ci.yml"), gl, signatures.StateValid, ""},
		{"GitLab, another configuration path", sigstoretest.GitLab("group/tools", "ci/release.yml"), gl, signatures.StateInvalid, signatures.ReasonPublisherMismatch},
		{"Google's account it names", sigstoretest.Google("release@acme.example"), google, signatures.StateValid, ""},
		{"Google, another e-mail", sigstoretest.Google("someone@acme.example"), google, signatures.StateInvalid, signatures.ReasonPublisherMismatch},
		{"CircleCI's pipeline it names", sigstoretest.CircleCI("p-1", "d-1", "github.com/acme/tools"), circle, signatures.StateValid, ""},
		{"CircleCI, another origin", sigstoretest.CircleCI("p-1", "d-1", "github.com/acme/other"), circle, signatures.StateInvalid, signatures.ReasonPublisherMismatch},
		{"GitHub's workflow under a GitLab statement", sigstoretest.GitHub("group/tools", ".gitlab-ci.yml", "push"), gl, signatures.StateInvalid, signatures.ReasonPublisherMismatch},
		{"a kind Quader does not compare", sigstoretest.GitHub("acme/tools", "release.yml", "push"), `{"kind":"ActiveState","organization":"acme"}`, signatures.StateUnsupported, signatures.ReasonPublisherUnknown},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			wantState(t, check(t, v.attestation(t, c.id, nil, c.publisher)), c.state, c.reason)
		})
	}
	t.Run("an identity anchor that holds the virtual root knows the signer", func(t *testing.T) {
		out := check(t, v.attestation(t, sigstoretest.GitHub("acme/tools", "release.yml", "push"), nil, gh))
		id := Identity{Identity: "https://github.com/acme/tools/.github/workflows/release.yml@refs/heads/main"}
		j, err := Judge(out.Evidence.Sigstore, mustRoot(t, v.roots[0].TrustedRoot), id)
		if err != nil || !j.Known || j.Proof != "log" {
			t.Fatalf("judgement %+v, %v", j, err)
		}
	})
	t.Run("npm's repository, and in another case", func(t *testing.T) {
		tarball := []byte("a tarball of @acme/tools")
		sum := sha512.Sum512(tarball)
		stmt := sigstoretest.Statement(sigstoretest.PredicateSLSA, "pkg:npm/%40acme/tools@1.0.0", "sha512", sum[:])
		sg, err := v.vs.Sign(sigstoretest.GitHub("acme/tools", "release.yml", "push"), stmt, v.at)
		if err != nil {
			t.Fatal(err)
		}
		b, err := sg.Bundle()
		if err != nil {
			t.Fatal(err)
		}
		in := scheme.Input{
			Scheme: signatures.SchemeSigstoreBundle, Role: signatures.RoleProvenance, Raw: b, ObjectSize: int64(len(b)),
			Subject: sha256.Sum256(tarball), SubjectSHA512: sum[:], Roots: v.roots, Now: time.Now(),
		}
		in.Publisher = []byte(`{"kind":"npm","repository":"https://github.com/acme/tools"}`)
		wantState(t, check(t, in), signatures.StateValid, "")
		in.Publisher = []byte(`{"kind":"npm","repository":"https://github.com/acme/Tools"}`)
		out := check(t, in)
		wantState(t, out, signatures.StateInvalid, signatures.ReasonPublisherMismatch)
		// R-SIG-084: the Sigstore steps passed before the publisher's, so the evidence the job judges against the public root is kept.
		if out.Evidence == nil || out.Evidence.Sigstore == nil || len(out.Evidence.Sigstore.Digest) == 0 {
			t.Fatalf("a publisher's mismatch keeps no evidence: %+v", out.Evidence)
		}
	})
}

func TestR_SIG_080_APEP740StatementNamesItsFileOnceAndIsSigned(t *testing.T) {
	v := newVirtual(t)
	id := sigstoretest.GitHub("acme/tools", "release.yml", "push")
	gh := `{"kind":"GitHub","repository":"acme/tools","workflow":"release.yml","environment":"","claims":{}}`
	sum := sha256.Sum256(toolsBytes)
	t.Run("the same file spelled as the wheel's name allows", func(t *testing.T) {
		stmt := sigstoretest.Statement(sigstoretest.PredicatePublish, "Acme.Tools-1.0.0-py3-none-any.whl", "sha256", sum[:])
		wantState(t, check(t, v.attestation(t, id, stmt, gh)), signatures.StateValid, "")
	})
	t.Run("another file", func(t *testing.T) {
		stmt := sigstoretest.Statement(sigstoretest.PredicatePublish, "acme_tools-1.1-py3-none-any.whl", "sha256", sum[:])
		wantState(t, check(t, v.attestation(t, id, stmt, gh)), signatures.StateInvalid, signatures.ReasonSubjectMismatch)
	})
	t.Run("another SHA-256", func(t *testing.T) {
		other := sha256.Sum256([]byte("other bytes"))
		stmt := sigstoretest.Statement(sigstoretest.PredicatePublish, toolsWheel, "sha256", other[:])
		wantState(t, check(t, v.attestation(t, id, stmt, gh)), signatures.StateInvalid, signatures.ReasonDigestMismatch)
	})
	t.Run("a predicate type PEP 740 does not name", func(t *testing.T) {
		stmt := sigstoretest.Statement("https://example.com/predicate/v1", toolsWheel, "sha256", sum[:])
		wantState(t, check(t, v.attestation(t, id, stmt, gh)), signatures.StateUnsupported, signatures.ReasonVersionUnsupported)
	})
	t.Run("a tampered statement", func(t *testing.T) {
		in := v.attestation(t, id, nil, gh)
		var obj map[string]any
		if err := json.Unmarshal(in.Raw, &obj); err != nil {
			t.Fatal(err)
		}
		tampered := sigstoretest.Statement(sigstoretest.PredicatePublish, toolsWheel, "sha256", sum[:])
		tampered = bytes.Replace(tampered, []byte(`"predicate":null`), []byte(`"predicate":{}`), 1)
		obj["envelope"].(map[string]any)["statement"] = tampered // encoding/json writes []byte as base64
		in.Raw, _ = json.Marshal(obj)
		wantState(t, check(t, in), signatures.StateInvalid, signatures.ReasonSignatureMismatch)
	})
	t.Run("an object of another version or without its log entry", func(t *testing.T) {
		in := v.attestation(t, id, nil, gh)
		var obj map[string]any
		if err := json.Unmarshal(in.Raw, &obj); err != nil {
			t.Fatal(err)
		}
		obj["version"] = 2
		in.Raw, _ = json.Marshal(obj)
		wantState(t, check(t, in), signatures.StateUnsupported, signatures.ReasonVersionUnsupported)
		obj["version"] = 1
		obj["verification_material"].(map[string]any)["transparency_entries"] = []any{}
		in.Raw, _ = json.Marshal(obj)
		wantState(t, check(t, in), signatures.StateMalformed, signatures.ReasonContentUnreadable)
	})
}
