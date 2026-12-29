package upload

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/prometheus/client_golang/prometheus"

	"github.com/guided-traffic/quader/internal/audit"
	"github.com/guided-traffic/quader/internal/ci/claims"
	"github.com/guided-traffic/quader/internal/ci/profile"
	"github.com/guided-traffic/quader/internal/qname"
	"github.com/guided-traffic/quader/internal/signatures"
	"github.com/guided-traffic/quader/internal/signatures/anchors"
	"github.com/guided-traffic/quader/internal/signatures/scheme/sigstore/sigstoretest"
	"github.com/guided-traffic/quader/internal/signatures/shipped"
	"github.com/guided-traffic/quader/internal/signatures/store"
)

// The upload's check of attestations (R-SIG-081 to R-SIG-083), offline: attestations of a virtual Sigstore made in the test (a few
// kilobytes each, its root an anchor's) and sampleproject 4.0.0's provenance as pypi.org served it (PY-P4's fixture, 9,060 bytes), checked
// under the release's public root. The store is a fake; no request leaves the process.

const (
	wheel      = "acme_tools-1.0-py3-none-any.whl"
	project    = "0b9c3c4e-0000-4000-8000-000000000001"
	other      = "0b9c3c4e-0000-4000-8000-000000000002"
	ciToken    = "5f1d7a52-0000-4000-8000-0000000000aa"
	sampleFile = "sampleproject-4.0.0-py3-none-any.whl"
	sampleDir  = "../scheme/sigstore/testdata/pep740/"
)

var (
	signedAt   = time.Date(2026, 6, 1, 12, 0, 0, 0, time.UTC)
	wheelBytes = []byte("a wheel of a few bytes")
	repo       = qname.Repo{Project: "acme", Key: "pypi"}
)

// githubJob is the uploading job of acme/tools' release.yml, as its issuance record names it.
func githubJob(repository string) store.UploadJob {
	return store.UploadJob{
		IssuerKind: "github", Issuer: sigstoretest.GitHub("x/y", "z", "push").Issuer, Repository: repository,
		Workflow: repository + "/.github/workflows/release.yml@refs/heads/main",
	}
}

// fakeSource is the store's reads: the epoch, the material and the CI jobs of tokens.
type fakeSource struct {
	mu        sync.Mutex
	epoch     int64
	material  store.TrustMaterial
	jobs      map[string]store.UploadJob
	materials int
}

func (f *fakeSource) Epoch(context.Context) (int64, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.epoch, nil
}

func (f *fakeSource) TrustMaterial(context.Context) (store.TrustMaterial, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.materials++
	m := f.material
	m.Epoch = f.epoch
	return m, nil
}

func (f *fakeSource) UploadJob(_ context.Context, token string) (store.UploadJob, bool, error) {
	j, ok := f.jobs[token]
	return j, ok, nil
}

// anchor is an enabled Sigstore identity anchor with its own root, of the installation ("" project) or of a project.
func anchor(id int64, projectID string, root []byte) store.ScopedAnchor {
	scope := anchors.ScopeInstallation
	if projectID != "" {
		scope = anchors.ScopeProject
	}
	return store.ScopedAnchor{
		Project: projectID,
		Anchor: anchors.Anchor{
			ID: id, Scope: scope, ProjectID: projectID, Kind: "sigstore", Enabled: true,
			Parsed: &anchors.Parsed{Sigstore: &anchors.ParsedSigstore{Issuer: "https://token.actions.githubusercontent.com", TrustedRoot: root}},
		},
	}
}

// recorder keeps the asynchronous events.
type recorder struct {
	audit.Nop
	mu     sync.Mutex
	events []audit.Event
}

func (r *recorder) Record(_ context.Context, ev audit.Event) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.events = append(r.events, ev)
}

var _ audit.Recorder = (*recorder)(nil)

// fixture is a virtual Sigstore whose root an installation anchor holds, a checker over it, and the uploading job of acme/tools.
type fixture struct {
	t       *testing.T
	vs      *sigstoretest.Sigstore
	src     *fakeSource
	rec     *recorder
	reg     *prometheus.Registry
	checker *Checker
}

func newFixture(t *testing.T) *fixture {
	t.Helper()
	vs, err := sigstoretest.New()
	if err != nil {
		t.Fatal(err)
	}
	root, err := vs.TrustedRoot()
	if err != nil {
		t.Fatal(err)
	}
	f := &fixture{t: t, vs: vs, rec: &recorder{}, reg: prometheus.NewRegistry(), src: &fakeSource{
		epoch: 1, jobs: map[string]store.UploadJob{ciToken: githubJob("acme/tools")},
		material: store.TrustMaterial{PublicRoot: shipped.Release().TrustedRoot, Anchors: []store.ScopedAnchor{anchor(7, "", root)}},
	}}
	m, err := NewMetrics(f.reg)
	if err != nil {
		t.Fatal(err)
	}
	if f.checker, err = New(Options{Source: f.src, Audit: f.rec, Metrics: m}); err != nil {
		t.Fatal(err)
	}
	return f
}

// attestation signs a publish statement of name and digest as id at signedAt, logged a minute later.
func (f *fixture) attestation(id sigstoretest.Identity, name string, digest []byte) []byte {
	f.t.Helper()
	return f.attestationLoggedAt(id, name, digest, signedAt.Add(time.Minute))
}

func (f *fixture) attestationLoggedAt(id sigstoretest.Identity, name string, digest []byte, logged time.Time) []byte {
	f.t.Helper()
	sg, err := f.vs.SignLoggedAt(id, sigstoretest.Statement(sigstoretest.PredicatePublish, name, "sha256", digest), signedAt, logged)
	if err != nil {
		f.t.Fatal(err)
	}
	a, err := sg.Attestation()
	if err != nil {
		f.t.Fatal(err)
	}
	return a
}

// request is an upload of the wheel by the CI token into acme/pypi.
func request(atts ...[]byte) Request {
	return Request{
		Format: "pypi", Repository: repo, ProjectID: project, Path: "packages/acme-tools/" + wheel, SubjectName: wheel,
		Subject: sha256.Sum256(wheelBytes), Attestations: atts, CIToken: ciToken,
	}
}

func (f *fixture) check(r Request) Answer {
	f.t.Helper()
	ans, err := f.checker.Check(context.Background(), r)
	if err != nil {
		f.t.Fatal(err)
	}
	return ans
}

func wantVerdict(t *testing.T, ans Answer, i int, reason string) {
	t.Helper()
	if len(ans.Verdicts) <= i {
		t.Fatalf("%d verdicts, want attestation %d", len(ans.Verdicts), i+1)
	}
	if got := ans.Verdicts[i]; got.Reason != reason {
		t.Fatalf("attestation %d: reason %q (%s), want %q", i+1, got.Reason, got.Detail, reason)
	}
}

func TestR_SIG_081_AnAttestationPassesUnderTheRootOfAnAnchorOfTheScope(t *testing.T) {
	f := newFixture(t)
	digest := sha256.Sum256(wheelBytes)
	ans := f.check(request(f.attestation(sigstoretest.GitHub("acme/tools", "release.yml", "push"), wheel, digest[:])))
	wantVerdict(t, ans, 0, "")
	if _, refused := ans.Refused(); refused {
		t.Fatal("refused")
	}
	want := `{"kind":"GitHub","repository":"acme/tools","workflow":"release.yml","environment":"","claims":{}}`
	if string(ans.Publisher) != want {
		t.Fatalf("publisher %s, want %s", ans.Publisher, want)
	}
	if got := ans.Verdicts[0].Identity; got != "https://github.com/acme/tools/.github/workflows/release.yml@refs/heads/main" {
		t.Fatalf("identity %q", got)
	}
	if len(f.rec.events) != 0 {
		t.Fatalf("a pass recorded %v", f.rec.events)
	}
	if n := f.sample("quader_signatures_upload_checks_total", "valid"); n != 1 {
		t.Fatalf("valid checks %v", n)
	}
	t.Run("a statement that names the file in another spelling passes", func(t *testing.T) {
		ans := f.check(request(f.attestation(sigstoretest.GitHub("acme/tools", "release.yml", "push"), "Acme_Tools-1.0-py3-none-any.whl", digest[:])))
		wantVerdict(t, ans, 0, "")
	})
}

func TestR_SIG_081_SampleprojectsAttestationPassesUnderThePublicRoot(t *testing.T) {
	f := newFixture(t)
	f.src.jobs[ciToken] = store.UploadJob{
		IssuerKind: "github", Issuer: "https://token.actions.githubusercontent.com", Repository: "pypa/sampleproject",
		Workflow: "pypa/sampleproject/.github/workflows/release.yml@refs/heads/main",
	}
	whl, err := os.ReadFile(sampleDir + sampleFile)
	if err != nil {
		t.Fatal(err)
	}
	prov, err := os.ReadFile(sampleDir + sampleFile + ".provenance")
	if err != nil {
		t.Fatal(err)
	}
	var doc struct {
		Bundles []struct {
			Attestations []json.RawMessage `json:"attestations"`
		} `json:"attestation_bundles"`
	}
	if err := json.Unmarshal(prov, &doc); err != nil || len(doc.Bundles) != 1 || len(doc.Bundles[0].Attestations) != 1 {
		t.Fatalf("the provenance does not parse: %v", err)
	}
	r := request(doc.Bundles[0].Attestations[0])
	r.SubjectName, r.Subject = sampleFile, sha256.Sum256(whl)
	wantVerdict(t, f.check(r), 0, "")
	t.Run("uploaded by another repository's job it is refused", func(t *testing.T) {
		f.src.jobs[ciToken] = githubJob("pypa/other")
		wantVerdict(t, f.check(r), 0, signatures.ReasonPublisherMismatch)
	})
}

func TestR_SIG_081_EachStepRefusesWithItsReason(t *testing.T) {
	f := newFixture(t)
	digest := sha256.Sum256(wheelBytes)
	good := sigstoretest.GitHub("acme/tools", "release.yml", "push")
	valid := f.attestation(good, wheel, digest[:])

	// A second virtual Sigstore whose root only an anchor of another project holds, and a third whose root an installation anchor holds
	// without its log.
	foreign, err := sigstoretest.New()
	if err != nil {
		t.Fatal(err)
	}
	foreignRoot, err := foreign.TrustedRoot()
	if err != nil {
		t.Fatal(err)
	}
	unlogged, err := sigstoretest.New()
	if err != nil {
		t.Fatal(err)
	}
	authorityOnly, err := unlogged.AuthorityRoot()
	if err != nil {
		t.Fatal(err)
	}
	f.src.material.ProjectAnchors = true
	f.src.material.Anchors = append(f.src.material.Anchors, anchor(8, other, foreignRoot), anchor(9, "", authorityOnly))
	sign := func(vs *sigstoretest.Sigstore) []byte {
		sg, err := vs.Sign(good, sigstoretest.Statement(sigstoretest.PredicatePublish, wheel, "sha256", digest[:]), signedAt)
		if err != nil {
			t.Fatal(err)
		}
		a, err := sg.Attestation()
		if err != nil {
			t.Fatal(err)
		}
		return a
	}
	tampered := mutate(t, valid, func(m map[string]any) {
		env := m["envelope"].(map[string]any)
		sig, _ := base64.StdEncoding.DecodeString(env["signature"].(string))
		sig[len(sig)-1] ^= 1
		env["signature"] = base64.StdEncoding.EncodeToString(sig)
	})
	noEntry := mutate(t, valid, func(m map[string]any) {
		m["verification_material"].(map[string]any)["transparency_entries"] = []any{}
	})

	for _, c := range []struct {
		name   string
		r      Request
		reason string
	}{
		{"an object that is no attestation", request([]byte(`{"version": 1}`)), signatures.ReasonContentUnreadable},
		{"an attestation without its log entry", request(noEntry), signatures.ReasonContentUnreadable},
		{"a statement of another file", request(f.attestation(good, "acme_tools-1.1-py3-none-any.whl", digest[:])), signatures.ReasonSubjectMismatch},
		{"a statement of other content", request(f.attestation(good, wheel, make([]byte, 32))), signatures.ReasonDigestMismatch},
		{"an upload of a user's token", func() Request { r := request(valid); r.CIToken = ""; return r }(), signatures.ReasonPublisherUnknown},
		{"an unreadable object of a user's token, refused unread", func() Request { r := request([]byte(`{"version": 1}`)); r.CIToken = ""; return r }(), signatures.ReasonPublisherUnknown},
		{"a signature that does not verify", request(tampered), signatures.ReasonSignatureMismatch},
		{"a root only another project's anchor holds", request(sign(foreign)), signatures.ReasonChainBroken},
		{"a root that does not know the log", request(sign(unlogged)), signatures.ReasonLogEntryInvalid},
		{"a certificate outside its log time", request(f.attestationLoggedAt(good, wheel, digest[:], signedAt.Add(time.Hour))), signatures.ReasonLogEntryInvalid},
		{"the job of another workflow", request(f.attestation(sigstoretest.GitHub("acme/tools", "nightly.yml", "push"), wheel, digest[:])), signatures.ReasonPublisherMismatch},
		{"nine attestations", request(valid, valid, valid, valid, valid, valid, valid, valid, valid), signatures.ReasonLimitsExceeded},
	} {
		t.Run(c.name, func(t *testing.T) {
			ans := f.check(c.r)
			wantVerdict(t, ans, 0, c.reason)
			if ans.Verdicts[0].Detail == "" {
				t.Fatal("a refusal without a detail")
			}
		})
	}
	t.Run("the same root through an anchor of the upload's own project passes", func(t *testing.T) {
		r := request(sign(foreign))
		r.ProjectID = other
		wantVerdict(t, f.check(r), 0, "")
	})
	t.Run("the first refused attestation decides, the others keep their verdicts", func(t *testing.T) {
		ans := f.check(request(valid, tampered, valid))
		if i, refused := ans.Refused(); !refused || i != 1 {
			t.Fatalf("refused %v at %d", refused, i)
		}
		wantVerdict(t, ans, 2, "")
	})
}

func TestR_SIG_081_TheCheckAsksNothingOfTheNetwork(t *testing.T) {
	var requests atomic.Int64
	saved := http.DefaultTransport
	http.DefaultTransport = failing{&requests}
	t.Cleanup(func() { http.DefaultTransport = saved })
	f := newFixture(t)
	digest := sha256.Sum256(wheelBytes)
	wantVerdict(t, f.check(request(f.attestation(sigstoretest.GitHub("acme/tools", "release.yml", "push"), wheel, digest[:]))), 0, "")
	if n := requests.Load(); n != 0 {
		t.Fatalf("the check made %d requests", n)
	}
}

// failing is a transport that fails every request and counts it.
type failing struct{ n *atomic.Int64 }

func (f failing) RoundTrip(*http.Request) (*http.Response, error) {
	f.n.Add(1)
	return nil, errors.New("no request may leave the check")
}

func TestR_SIG_081_TheRootsAreReadAgainWhenTheAnchorEpochMoves(t *testing.T) {
	f := newFixture(t)
	digest := sha256.Sum256(wheelBytes)
	att := f.attestation(sigstoretest.GitHub("acme/tools", "release.yml", "push"), wheel, digest[:])
	f.check(request(att))
	f.check(request(att))
	if f.src.materials != 1 {
		t.Fatalf("the material was read %d times under one epoch", f.src.materials)
	}
	f.src.mu.Lock()
	f.src.epoch, f.src.material.Anchors = 2, nil // the anchor was removed
	f.src.mu.Unlock()
	wantVerdict(t, f.check(request(att)), 0, signatures.ReasonChainBroken)
	if f.src.materials != 2 {
		t.Fatalf("the material was read %d times after the epoch moved", f.src.materials)
	}
}

func TestR_SIG_041_ARefusalSaysThatThePublicRootIsOutOfUse(t *testing.T) {
	f := newFixture(t)
	digest := sha256.Sum256(wheelBytes)
	good := f.attestation(sigstoretest.GitHub("acme/tools", "release.yml", "push"), wheel, digest[:])
	foreign := newFixture(t).attestation(sigstoretest.GitHub("acme/tools", "release.yml", "push"), wheel, digest[:])
	f.src.material.PublicRoot, f.src.material.PublicRootHeld = nil, true
	ans := f.check(request(good, foreign))
	wantVerdict(t, ans, 0, "") // the root of an own anchor stays in use
	wantVerdict(t, ans, 1, signatures.ReasonChainBroken)
	if !strings.Contains(ans.Verdicts[1].Detail, "; the public Sigstore root is out of use in this installation until its refresh succeeds, ") {
		t.Fatalf("detail %q", ans.Verdicts[1].Detail)
	}
}

func TestR_SIG_082_TheStatementsOfTheGitHubAndGitLabTokens(t *testing.T) {
	job := func(id string) store.UploadJob {
		p, ok := profile.ByID(id)
		if !ok {
			t.Fatalf("no profile %s", id)
		}
		c := claims.Claims(p.Fixture.Claims)
		ident := p.Roles.Of(c)
		iss, _ := p.Fixture.Claims["iss"].(string)
		return store.UploadJob{IssuerKind: p.Kind, Issuer: iss, Repository: ident.RepositoryPath, Workflow: ident.Workflow, Environment: ident.Environment}
	}
	for _, c := range []struct {
		profile, want string
	}{
		{"github", `{"kind":"GitHub","repository":"octo-org/octo-repo","workflow":"publish.yml","environment":"prod","claims":{}}`},
		{"gitlab", `{"kind":"GitLab","repository":"quader-oidc-validation/billing/invoice-api","workflow_filepath":".gitlab-ci.yml",` +
			`"environment":"production","claims":{"issuer":"https://gitlab.example.com"}}`},
		{"bitbucket", ""},
	} {
		t.Run(c.profile, func(t *testing.T) {
			if got := Statement(job(c.profile)); string(got) != c.want {
				t.Fatalf("statement %s, want %s", got, c.want)
			}
		})
	}
	t.Run("a GitLab job on gitlab.com names no issuer", func(t *testing.T) {
		j := store.UploadJob{IssuerKind: "gitlab", Issuer: "https://gitlab.com", Repository: "group/tools", Workflow: "gitlab.com/group/tools//ci/release.yml@refs/heads/main"}
		want := `{"kind":"GitLab","repository":"group/tools","workflow_filepath":"ci/release.yml","environment":"","claims":{}}`
		if got := Statement(j); string(got) != want {
			t.Fatalf("statement %s", got)
		}
	})
	t.Run("a workflow reference it cannot read names none", func(t *testing.T) {
		if got := Statement(store.UploadJob{IssuerKind: "github", Repository: "acme/tools", Workflow: "release"}); got != nil {
			t.Fatalf("statement %s", got)
		}
	})
}

func TestR_SIG_083_ARefusedUploadRecordsItsEventAndCountsByReason(t *testing.T) {
	f := newFixture(t)
	digest := sha256.Sum256(wheelBytes)
	r := request(f.attestation(sigstoretest.GitHub("acme/tools", "release.yml", "push"), wheel, digest[:]),
		f.attestation(sigstoretest.GitHub("acme/other", "release.yml", "push"), wheel, digest[:]))
	r.Actor = audit.Actor{Kind: "ci", ID: "mapping", Name: "ci:github/acme"}
	f.check(r)
	if len(f.rec.events) != 1 {
		t.Fatalf("%d events", len(f.rec.events))
	}
	ev := f.rec.events[0]
	if ev.Type != audit.EventSignatureAttestationRefused || ev.Outcome != audit.Denied || ev.Reason != signatures.ReasonPublisherMismatch ||
		ev.Repository != "acme/pypi" || ev.Project != "acme" || ev.Path != r.Path || ev.Actor.Name != "ci:github/acme" {
		t.Fatalf("event %+v", ev)
	}
	var d map[string]any
	if err := json.Unmarshal(ev.Details, &d); err != nil {
		t.Fatal(err)
	}
	for _, k := range []string{"repository", "path", "attestation", "reason", "publisher", "identity"} {
		if _, ok := d[k]; !ok {
			t.Fatalf("details %s lack %s", ev.Details, k)
		}
	}
	if d["attestation"] != float64(2) || d["identity"] != "https://github.com/acme/other/.github/workflows/release.yml@refs/heads/main" {
		t.Fatalf("details %s", ev.Details)
	}
	if n := f.sample("quader_signatures_upload_checks_total", signatures.ReasonPublisherMismatch); n != 1 {
		t.Fatalf("refused checks %v", n)
	}
	if n := f.sample("quader_signatures_upload_check_duration_seconds", ""); n != 1 {
		t.Fatalf("%v durations observed", n)
	}
}

// mutate decodes an attestation, changes it and encodes it again.
func mutate(t *testing.T, att []byte, change func(map[string]any)) []byte {
	t.Helper()
	var m map[string]any
	if err := json.Unmarshal(att, &m); err != nil {
		t.Fatal(err)
	}
	change(m)
	out, err := json.Marshal(m)
	if err != nil {
		t.Fatal(err)
	}
	return out
}

// sample answers the counter of a family's series of format pypi and result (any result for ""), or a histogram's sample count.
func (f *fixture) sample(name, result string) float64 {
	f.t.Helper()
	families, err := f.reg.Gather()
	if err != nil {
		f.t.Fatal(err)
	}
	for _, fam := range families {
		if fam.GetName() != name {
			continue
		}
		for _, s := range fam.GetMetric() {
			labels := map[string]string{}
			for _, l := range s.GetLabel() {
				labels[l.GetName()] = l.GetValue()
			}
			if labels["format"] != "pypi" || (result != "" && labels["result"] != result) {
				continue
			}
			if h := s.GetHistogram(); h != nil {
				return float64(h.GetSampleCount())
			}
			return s.GetCounter().GetValue()
		}
	}
	return 0
}
