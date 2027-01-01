package upstream

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats/catalog"
	"github.com/guided-traffic/quader/internal/outbound"
	"github.com/guided-traffic/quader/internal/repository"
	"github.com/guided-traffic/quader/internal/workmem"
)

// signedBodyBytes is the bound of the test format signedfmt: more than the 64 KiB every other stage reads.
const signedBodyBytes = 2 * maxProbeBody

// verifyByKey is the verifier of the test format signedfmt: the answer is "signed" when it ends in the member's key.
func verifyByKey(a catalog.ProbeAnswer, settings json.RawMessage) catalog.ProbeVerdict {
	var m struct {
		Key string `json:"key"`
	}
	if json.Unmarshal(settings, &m) != nil || m.Key == "" {
		return catalog.ProbeVerdict{Code: "signedfmt_no_keys", Message: "the remote has no keys"}
	}
	if err := a.Charge(int64(len(a.Body))); err != nil {
		return catalog.ProbeVerdict{Code: "signedfmt_unread", Message: err.Error()}
	}
	if !bytes.HasSuffix(a.Body, []byte(m.Key)) {
		return catalog.ProbeVerdict{Code: "signedfmt_unsigned", Message: a.Address + " is not signed by the key"}
	}
	return catalog.ProbeVerdict{Facts: []catalog.ProbeFact{{Name: "signedBy", Value: m.Key}, {Name: "read", Value: strconv.Itoa(len(a.Body))}}}
}

// TestR_REPO_024_AFormatsSignatureStageVerifiesTheWholeAnswer: a format with a verifier gets the stage Signature after Format
// (Q-ARCH-1335), which reads the answer up to the format's bound, beyond the 64 KiB of the other stages, with the format's member of
// the saved document or of the unsaved section; the format's verdict passes it or fails it with the format's code, and an answer over
// the bound fails it. A format without a verifier has no such stage.
func TestR_REPO_024_AFormatsSignatureStageVerifiesTheWholeAnswer(t *testing.T) {
	body := append(bytes.Repeat([]byte("x"), maxProbeBody+100), "key-a"...)
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/big/" {
			_, _ = w.Write(bytes.Repeat([]byte("x"), signedBodyBytes+1))
			return
		}
		_, _ = w.Write(body)
	}))
	t.Cleanup(srv.Close)
	f := newFixture(t, fixtureOpts{servers: []*httptest.Server{srv}})
	saved := func(id int64, path, member string) (*recorded, bool, map[string]string, string) {
		r := repo(id, "r"+strconv.FormatInt(id, 10), 1)
		r.Format = "signedfmt"
		r.Config = []byte(`{"signedfmt":` + member + `}`)
		rec := &recorded{}
		res := f.clients.TestSaved(t.Context(), r, settings(srv.URL+path, repository.AuthNone), "", rec)
		st := res.Stages[len(res.Stages)-1]
		facts := map[string]string{}
		for _, x := range st.Facts {
			facts[x.Name] = x.Value
		}
		if st.Name != StageSignature {
			t.Fatalf("the last stage is %q: %+v", st.Name, res.Stages)
		}
		return rec, res.Passed, facts, st.Reason
	}

	rec, passed, facts, _ := saved(401, "/", `{"key":"key-a"}`)
	if !passed || facts["signedBy"] != "key-a" || facts["read"] != strconv.Itoa(len(body)) ||
		!slices.Equal(rec.planned[len(rec.planned)-2:], []string{StageFormat, StageSignature}) {
		t.Fatalf("the right key: passed %v, facts %v, planned %v", passed, facts, rec.planned)
	}
	if _, passed, _, reason := saved(402, "/", `{"key":"key-b"}`); passed || reason != "signedfmt_unsigned" {
		t.Fatalf("another key: passed %v, reason %q", passed, reason)
	}
	if _, passed, _, reason := saved(403, "/big/", `{"key":"key-a"}`); passed || reason != ReasonResponseTooLarge {
		t.Fatalf("an answer over the bound: passed %v, reason %q", passed, reason)
	}

	unsaved := func(member string) repository.UnsavedProbe {
		return repository.UnsavedProbe{Format: "signedfmt", Settings: settings(srv.URL+"/", repository.AuthNone), FormatSettings: json.RawMessage(member)}
	}
	wantPassed(t, f.clients.TestUnsaved(t.Context(), unsaved(`{"key":"key-a"}`), nil))
	wantFailure(t, f.clients.TestUnsaved(t.Context(), unsaved(``), nil), StageSignature, "signedfmt_no_keys")

	rec = &recorded{}
	other := repo(404, "r404", 1)
	other.Format = "indexfmt"
	wantPassed(t, f.clients.TestSaved(t.Context(), other, settings(srv.URL+"/", repository.AuthNone), "", rec))
	if slices.Contains(rec.planned, StageSignature) {
		t.Fatalf("a format without a verifier plans %v", rec.planned)
	}
}

// roomFor is the memory guard's ticket of a test's request with room for limit bytes; most is the most it held at once.
type roomFor struct {
	mu                sync.Mutex
	limit, held, most int64
}

func (g *roomFor) ChargeWork(_ context.Context, n int64) (func(), error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.held+n > g.limit {
		return nil, errs.E(errs.Unavailable, errs.CodeServerBusy, "no room")
	}
	g.held += n
	g.most = max(g.most, g.held)
	return func() {
		g.mu.Lock()
		defer g.mu.Unlock()
		g.held -= n
	}, nil
}

// TestR_REPO_024_AConnectionTestIsChargedToTheReplicasMemory: what a test holds of an answer above the 64 KiB every test reads, and what
// the format's verifier or its own stage says it builds, is charged to the memory guard and given back when the test ends (ADR-939). A replica without
// room for it fails the stage that needed it as Quader's own refusal, server_busy, never as a verdict on the upstream; a small answer
// charges nothing for its body. Unit tier, answers of 64 KiB.
func TestR_REPO_024_AConnectionTestIsChargedToTheReplicasMemory(t *testing.T) {
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/large/") {
			_, _ = w.Write(bytes.Repeat([]byte("x"), maxProbeBody))
		}
		_, _ = w.Write([]byte("key-a"))
	}))
	t.Cleanup(srv.Close)
	f := newFixture(t, fixtureOpts{servers: []*httptest.Server{srv}})
	for i, c := range []struct {
		name, path  string
		format      string
		limit, most int64
		stage       string // that fails for want of room, "" for a test that passes
	}{
		{"room for all of it", "/large/", "signedfmt", 1 << 20, 2 * probeWorkStep, ""},
		{"no room for the body", "/large/", "signedfmt", probeWorkStep - 1, 0, StageHTTP},
		{"room for the body alone", "/large/", "signedfmt", 2*probeWorkStep - 1, probeWorkStep, StageSignature},
		{"room for the body alone, a stage of the format's own", "/large/", "stagedfmt", probeWorkStep, probeWorkStep, "count"},
		{"a small answer, room for what is built of it", "/small/", "signedfmt", probeWorkStep, probeWorkStep, ""},
	} {
		r := repo(int64(421+i), "r"+strconv.Itoa(421+i), 1)
		r.Format, r.Config = c.format, []byte(`{"signedfmt":{"key":"key-a"}}`)
		guard := &roomFor{limit: c.limit}
		res := f.clients.TestSaved(workmem.With(t.Context(), guard), r, settings(srv.URL+c.path, repository.AuthNone), "", nil)
		if c.stage == "" && !res.Passed {
			t.Errorf("%s: %+v", c.name, res.Stages)
		}
		if c.stage != "" {
			wantFailure(t, res, c.stage, ReasonServerBusy)
		}
		if guard.held != 0 || guard.most != c.most {
			t.Errorf("%s: %d bytes held at most, %d after the test; want %d and none", c.name, guard.most, guard.held, c.most)
		}
	}
}

// verifyDetached is the verifier of the test format detachedfmt: the file beside the probe's, its address with ".sig", is "signed"
// when it holds the probe's body reversed.
func verifyDetached(a catalog.ProbeAnswer, _ json.RawMessage) catalog.ProbeVerdict {
	if a.Signature == nil || a.Signature.Status != http.StatusOK {
		return catalog.ProbeVerdict{Code: "detachedfmt_unsigned", Message: a.Address + " has no signature beside it"}
	}
	want := slices.Clone(a.Body)
	slices.Reverse(want)
	if !bytes.Equal(a.Signature.Body, want) || a.Signature.Address != a.Address+".sig" {
		return catalog.ProbeVerdict{Code: "detachedfmt_forged", Message: a.Signature.Address + " does not sign " + a.Address}
	}
	return catalog.ProbeVerdict{Facts: []catalog.ProbeFact{{Name: "signedBy", Value: "reversal"}}}
}

// TestR_REPO_024_AFormatsSignatureStageReadsTheSignatureBesideTheProbe: a verifier whose entry names a signature suffix is handed the
// answer at the probe's address with it, whatever its status (Q-ARCH-1339); the stage says that request and its status, and a failure
// shows it as the stage's exchange. Milliseconds; answers of a few bytes.
func TestR_REPO_024_AFormatsSignatureStageReadsTheSignatureBesideTheProbe(t *testing.T) {
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/signed/file", "/unsigned/file", "/forged/file":
			_, _ = w.Write([]byte("abc"))
		case "/signed/file.sig":
			_, _ = w.Write([]byte("cba"))
		case "/forged/file.sig":
			_, _ = w.Write([]byte("abc"))
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(srv.Close)
	f := newFixture(t, fixtureOpts{servers: []*httptest.Server{srv}})
	test := func(id int64, dir string) outbound.TestResult {
		r := repo(id, "r"+strconv.FormatInt(id, 10), 1)
		r.Format = "detachedfmt"
		return f.clients.TestSaved(t.Context(), r, settings(srv.URL+"/"+dir+"/", repository.AuthNone), "", nil)
	}

	res := test(411, "signed")
	wantPassed(t, res)
	st := res.Stages[len(res.Stages)-1]
	facts := map[string]string{}
	for _, x := range st.Facts {
		facts[x.Name] = x.Value
	}
	if st.Name != StageSignature || facts["request"] != "GET "+srv.URL+"/signed/file.sig" || facts["status"] != "200 OK" || facts["signedBy"] != "reversal" {
		t.Fatalf("the signed file: %+v", st)
	}
	failed := wantFailure(t, test(412, "unsigned"), StageSignature, "detachedfmt_unsigned")
	if failed.Exchange == nil || failed.Exchange.Status != http.StatusNotFound || !strings.HasSuffix(failed.Exchange.URL, "/unsigned/file.sig") {
		t.Fatalf("the failure shows %+v, want the signature's request and its 404", failed.Exchange)
	}
	wantFailure(t, test(413, "forged"), StageSignature, "detachedfmt_forged")
}

// wantsKeyFile is the wish of the test format keyfilefmt: the key file is asked for a member without a key.
func wantsKeyFile(_ catalog.ProbeAnswer, settings json.RawMessage) bool {
	var m struct {
		Key string `json:"key"`
	}
	return json.Unmarshal(settings, &m) != nil || m.Key == ""
}

// verifyKeyFile is the verifier of the test format keyfilefmt: without a key of the member it fails and offers the key file's body for
// the setting the body names after "for ", its own /keyfilefmt/key by default; facts say whether the key file was asked and cut.
func verifyKeyFile(a catalog.ProbeAnswer, settings json.RawMessage) catalog.ProbeVerdict {
	facts := []catalog.ProbeFact{{Name: "keyAsked", Value: strconv.FormatBool(a.Key != nil)}}
	if !wantsKeyFile(a, settings) {
		return catalog.ProbeVerdict{Facts: facts}
	}
	v := catalog.ProbeVerdict{Facts: facts, Code: "keyfilefmt_keys_missing", Message: "the upstream signs and the remote has no key"}
	if k := a.Key; k != nil && k.Status == http.StatusOK {
		v.Facts = append(v.Facts, catalog.ProbeFact{Name: "keyCut", Value: strconv.FormatBool(k.Cut)})
		value, setting, _ := strings.Cut(string(k.Body), " for ")
		if setting == "" {
			setting = "/keyfilefmt/key"
		}
		v.Offer = &catalog.ProbeOffer{Setting: setting, Value: value, Facts: []catalog.ProbeFact{{Name: "fingerprint", Value: "F1"}}}
	}
	return v
}

// TestR_REPO_024_AFormatsSignatureStageOffersTheKeyBesideTheSignature: a verifier whose entry names a key suffix is handed the key file
// beside the probe's file where its wish says so, after the signature, bounded as every answer of the test (Q-REPO-678): the stage
// names that request, carries the verifier's offer for a setting of the format's own member, and drops an offer for another member's.
// A member that needs no key asks no key file. Milliseconds; answers of a few bytes and one of 64 KiB.
func TestR_REPO_024_AFormatsSignatureStageOffersTheKeyBesideTheSignature(t *testing.T) {
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		dir, file, _ := strings.Cut(strings.TrimPrefix(r.URL.Path, "/"), "/")
		switch {
		case file == "file":
			_, _ = w.Write([]byte("abc"))
		case file == "file.sig":
			_, _ = w.Write([]byte("cba"))
		case file == "file.key" && dir == "keyed":
			_, _ = w.Write([]byte("KEY"))
		case file == "file.key" && dir == "big":
			_, _ = w.Write(bytes.Repeat([]byte("k"), maxProbeBody+1))
		case file == "file.key" && dir == "foreign":
			_, _ = w.Write([]byte("KEY for /otherfmt/key"))
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(srv.Close)
	f := newFixture(t, fixtureOpts{servers: []*httptest.Server{srv}})
	test := func(dir, member string) outbound.Stage {
		res := f.clients.TestUnsaved(t.Context(), repository.UnsavedProbe{
			Format: "keyfilefmt", Settings: settings(srv.URL+"/"+dir+"/", repository.AuthNone), FormatSettings: json.RawMessage(member),
		}, nil)
		return res.Stages[len(res.Stages)-1]
	}
	factsOf := func(st outbound.Stage) map[string][]string {
		m := map[string][]string{}
		for _, x := range st.Facts {
			m[x.Name] = append(m[x.Name], x.Value)
		}
		return m
	}

	st := test("keyed", ``)
	facts := factsOf(st)
	if st.Name != StageSignature || st.State != outbound.StageFailed || st.Reason != "keyfilefmt_keys_missing" ||
		!slices.Equal(facts["request"], []string{"GET " + srv.URL + "/keyed/file.sig", "GET " + srv.URL + "/keyed/file.key"}) ||
		st.Offer == nil || st.Offer.Setting != "/keyfilefmt/key" || st.Offer.Value != "KEY" || len(st.Offer.Facts) != 1 {
		t.Fatalf("the key beside the signature: %+v, offer %+v", st, st.Offer)
	}
	if st := test("big", ``); st.Offer == nil || factsOf(st)["keyCut"][0] != "true" || len(st.Offer.Value) != maxProbeBody {
		t.Fatalf("a key file over 64 KiB is cut: facts %v", factsOf(st))
	}
	if st := test("foreign", ``); st.Reason != "keyfilefmt_keys_missing" || st.Offer != nil {
		t.Fatalf("an offer for another format's member: %+v", st.Offer)
	}
	if st := test("keyed", `{"key":"k"}`); st.State != outbound.StagePassed || factsOf(st)["keyAsked"][0] != "false" ||
		len(factsOf(st)["request"]) != 1 || st.Offer != nil {
		t.Fatalf("a member with a key asks the key file: %+v", st)
	}
}

// TestR_UI_288_AFormatsSignatureStageWithNothingToCheckIsSkipped: where the format's upstream signs a file beside it and the test asked
// the upstream's address itself, no signature is asked: the verifier judges the settings alone, whatever the size of that answer; its
// refusal fails the stage, and a stage it passes is skipped with why, never passed (Q-DEB-1321). A file the settings or the person names is
// asked with its signature, and the stage checks it (Q-DEB-76160). Milliseconds; an answer of 128 KiB.
func TestR_UI_288_AFormatsSignatureStageWithNothingToCheckIsSkipped(t *testing.T) {
	var asked []string
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		asked = append(asked, r.URL.Path)
		if strings.HasPrefix(r.URL.Path, "/dists/") {
			_, _ = w.Write([]byte("release of k"))
			return
		}
		_, _ = w.Write(bytes.Repeat([]byte("x"), signedBodyBytes+1))
	}))
	t.Cleanup(srv.Close)
	f := newFixture(t, fixtureOpts{servers: []*httptest.Server{srv}})
	testAt := func(member, path string) outbound.TestResult {
		return f.clients.TestUnsaved(t.Context(), repository.UnsavedProbe{
			Format: "rootfmt", Settings: settings(srv.URL+"/", repository.AuthNone), FormatSettings: json.RawMessage(member), Path: path,
		}, nil)
	}
	test := func(member string) outbound.TestResult { return testAt(member, "") }
	res := test(`{"key":"k"}`)
	st := res.Stages[len(res.Stages)-1]
	if !res.Passed || st.Name != StageSignature || st.State != outbound.StageSkipped || st.Reason != ReasonNothingSigned || st.Detail == "" ||
		!slices.Equal(asked, []string{"/"}) {
		t.Fatalf("nothing to check: passed %v, %+v, asked %v", res.Passed, st, asked)
	}
	wantFailure(t, test(``), StageSignature, "signedfmt_no_keys")

	// A file the settings name is asked in place of the address, and a file the person names in place of both, each with its signature.
	for path, want := range map[string]string{"": "/dists/a/Release", "dists/b/Release": "/dists/b/Release"} {
		asked = nil
		res := testAt(`{"key":"k","file":"dists/a/Release"}`, path)
		wantSigned(t, res)
		if !slices.Equal(asked, []string{want, want + ".sig"}) {
			t.Errorf("path %q: asked %v, want %s and its signature", path, asked, want)
		}
	}
	// The same where neither the settings nor the format name a file.
	asked = nil
	wantSigned(t, testAt(`{"key":"k"}`, "dists/b/Release"))
	if !slices.Equal(asked, []string{"/dists/b/Release", "/dists/b/Release.sig"}) {
		t.Errorf("asked %v, want the named file and its signature", asked)
	}
}

// wantSigned fails the test unless the result passed with a stage Signature that names a signer.
func wantSigned(t *testing.T, res outbound.TestResult) {
	t.Helper()
	wantPassed(t, res)
	st := res.Stages[len(res.Stages)-1]
	if st.Name != StageSignature || st.State != outbound.StagePassed || !slices.Contains(st.Facts, outbound.Fact{Name: "signedBy", Value: "k"}) {
		t.Errorf("the stage Signature: %+v, want it passed by the key", st)
	}
}

// TestR_REPO_024_AFormatsSignatureStageReadsTheFileThatCarriesItsSignature: where the probe's file answers 404 and the format names a file
// beside it that carries its signature within, the test asks that one, names it and hands the verifier its body without asking a detached
// signature; where both are missing the stage Format says what has nothing (Q-DEB-76160). Milliseconds; answers of a few bytes.
func TestR_REPO_024_AFormatsSignatureStageReadsTheFileThatCarriesItsSignature(t *testing.T) {
	var asked []string
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		asked = append(asked, r.URL.Path)
		if r.URL.Path != "/dists/a/InRelease" {
			http.NotFound(w, r)
			return
		}
		_, _ = w.Write([]byte("release of k"))
	}))
	t.Cleanup(srv.Close)
	f := newFixture(t, fixtureOpts{servers: []*httptest.Server{srv}})
	test := func(member, path string) outbound.TestResult {
		asked = nil
		return f.clients.TestUnsaved(t.Context(), repository.UnsavedProbe{
			Format: "rootfmt", Settings: settings(srv.URL+"/", repository.AuthNone), FormatSettings: json.RawMessage(member), Path: path,
		}, nil)
	}
	for _, c := range []struct{ member, path, fact string }{
		{`{"key":"k","file":"dists/a/Release"}`, "", "probePath"},
		{`{"key":"k"}`, "dists/a/Release", "file"},
	} {
		res := test(c.member, c.path)
		wantSigned(t, res)
		if !slices.Equal(asked, []string{"/dists/a/Release", "/dists/a/InRelease"}) {
			t.Errorf("%s: asked %v, want the file, then the one that carries its signature", c.fact, asked)
		}
		format := res.Stages[slices.IndexFunc(res.Stages, func(s outbound.Stage) bool { return s.Name == StageFormat })]
		if !slices.Contains(format.Facts, outbound.Fact{Name: c.fact, Value: "dists/a/InRelease"}) {
			t.Errorf("the stage Format names %+v, want %s of the file that answered", format.Facts, c.fact)
		}
	}
	if st := wantFailure(t, test(`{"key":"k"}`, "dists/b/Release"), StageFormat, ReasonProbeNotFound); !strings.Contains(st.Detail, "/dists/b/InRelease") {
		t.Errorf("neither file: %q", st.Detail)
	}
	// The address itself has no file beside it.
	test(`{"key":"k"}`, "")
	if !slices.Equal(asked, []string{"/"}) {
		t.Errorf("the address alone: asked %v", asked)
	}
}

// TestR_REPO_024_AFileWithoutItsSignatureBesideItIsVerifiedByTheOneThatCarriesIt: where the file the probe asks is there and its detached
// signature is missing, the stage Signature verifies the file beside it that carries its signature, as a fetch does; where that one is
// missing too the format judges the missing signature, and one past the format's bound fails the stage. Unit tier, answers of a few bytes
// and one of 128 KiB.
func TestR_REPO_024_AFileWithoutItsSignatureBesideItIsVerifiedByTheOneThatCarriesIt(t *testing.T) {
	var asked []string
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		asked = append(asked, r.URL.Path)
		switch r.URL.Path {
		case "/dists/a/Release", "/dists/none/Release", "/dists/big/Release":
			_, _ = w.Write([]byte("unsigned"))
		case "/dists/a/InRelease":
			_, _ = w.Write([]byte("signed by k"))
		case "/dists/big/InRelease":
			_, _ = w.Write(bytes.Repeat([]byte("k"), signedBodyBytes+1))
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(srv.Close)
	f := newFixture(t, fixtureOpts{servers: []*httptest.Server{srv}})
	test := func(path string) outbound.TestResult {
		asked = nil
		return f.clients.TestUnsaved(t.Context(), repository.UnsavedProbe{
			Format: "rootfmt", Settings: settings(srv.URL+"/", repository.AuthNone), FormatSettings: json.RawMessage(`{"key":"k"}`), Path: path,
		}, nil)
	}
	res := test("dists/a/Release")
	wantSigned(t, res)
	if want := []string{"/dists/a/Release", "/dists/a/Release.sig", "/dists/a/InRelease"}; !slices.Equal(asked, want) {
		t.Errorf("asked %v, want %v", asked, want)
	}
	if facts := res.Stages[len(res.Stages)-1].Facts; !slices.Contains(facts, outbound.Fact{Name: "request", Value: "GET " + srv.URL + "/dists/a/InRelease"}) {
		t.Errorf("the stage names %+v, want the request for the file that carries its signature", facts)
	}
	wantFailure(t, test("dists/none/Release"), StageSignature, "signedfmt_unsigned")
	wantFailure(t, test("dists/big/Release"), StageSignature, ReasonResponseTooLarge)
}

// fileOfSettings is the probe's file the settings of the test format rootfmt name.
func fileOfSettings(settings json.RawMessage) string {
	var m struct {
		File string `json:"file"`
	}
	_ = json.Unmarshal(settings, &m)
	return m.File
}

// verifyRoot is the verifier of the test format rootfmt, whose test asks the upstream's address: with a key it passes what holds neither a
// body nor a signature.
func verifyRoot(a catalog.ProbeAnswer, settings json.RawMessage) catalog.ProbeVerdict {
	if v := verifyByKey(a, settings); v.Code == "signedfmt_no_keys" || a.Signature != nil || a.Body != nil {
		return v
	}
	return catalog.ProbeVerdict{}
}
