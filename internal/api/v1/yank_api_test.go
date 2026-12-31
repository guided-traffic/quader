package v1

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/api/v1/gen"
	"github.com/guided-traffic/quader/internal/authz"
	"github.com/guided-traffic/quader/internal/config"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/packages/view"
	"github.com/guided-traffic/quader/internal/qname"
	"github.com/guided-traffic/quader/internal/repository"
)

// yankDecider is a decision point that answers deploy on every repository with outcome; the forms the operation does not ask panic.
type yankDecider struct {
	authz.Decider
	outcome authz.Outcome
	asked   []authz.Coordinate
}

func (d *yankDecider) Begin(context.Context, authz.Subject, ...qname.Repo) (*authz.Index, error) {
	return authz.BuildIndex(&authz.Snapshot{}, nil, nil), nil
}

func (d *yankDecider) Know(_ context.Context, idx *authz.Index, _ authz.Subject, _ qname.Repo) (*authz.Index, error) {
	return idx, nil
}

func (d *yankDecider) DecideOn(_ context.Context, _ *authz.Index, _ authz.Subject, c authz.Coordinate) authz.Decision {
	d.asked = append(d.asked, c)
	return authz.Decision{Outcome: d.outcome}
}

// yankRepos holds one repository of each class of the format "yanking", and a local one of "plain", whose versions are never yanked.
type yankRepos struct {
	repository.Reader
	looked int
}

func (r *yankRepos) ByName(_ context.Context, name qname.Repo) (repository.Repository, error) {
	r.looked++
	class, format := map[string]repository.Class{"py-local": repository.Local, "py-remote": repository.Remote, "py-all": repository.Virtual, "plain-local": repository.Local}[name.Key], "yanking"
	if name.Key == "plain-local" {
		format = "plain"
	}
	if class == "" {
		return repository.Repository{}, errs.E(errs.NotFound, errs.CodeRepositoryNotFound, "no such repository")
	}
	return repository.Repository{ID: "7", Name: name, Class: class, Format: format}, nil
}

// memYanker is the format's side: it holds the yank of each version of the package "six" (1.16.0 is stored, nothing else) and records
// every change it is handed, with the route of the request the operation built.
type memYanker struct {
	held    map[string]string
	changes []formats.YankChange
	routes  []string
}

func (m *memYanker) Yank(_ context.Context, rq *formats.Request, c formats.YankChange) (*formats.Yank, bool, error) {
	m.changes, m.routes = append(m.changes, c), append(m.routes, rq.Route.Name+" "+string(rq.Route.Action))
	if c.Package != "six" || c.Version != "1.16.0" {
		return nil, false, errs.E(errs.NotFound, errs.CodeNotFound, "The repository holds no such version.")
	}
	was, had := m.held[c.Version]
	if c.Yank == nil {
		delete(m.held, c.Version)
		return nil, had, nil
	}
	m.held[c.Version] = c.Yank.Reason
	return &formats.Yank{Reason: c.Yank.Reason}, !had || was != c.Yank.Reason, nil
}

// beginHost is the format host of the operation: it is only begun, since the test's Yanker writes nothing through it.
type beginHost struct{ formats.Host }

func (beginHost) Begin(*formats.Request) func() { return func() {} }

type yankFixture struct {
	s      *Server
	yanker *memYanker
	d      *yankDecider
	repos  *yankRepos
}

func newYankFixture(outcome authz.Outcome) *yankFixture {
	fx := &yankFixture{yanker: &memYanker{held: map[string]string{}}, d: &yankDecider{outcome: outcome}, repos: &yankRepos{}}
	o := Options{}
	o.Repositories.Reader = fx.repos
	o.Repositories.Authz = fx.d
	o.API.Config = config.API{MaxRequestBodyBytes: 1 << 20}
	o.PackageState = PackageStateServices{
		Host: func() formats.Host { return beginHost{} },
		Capabilities: func(id formats.ID) formats.Capabilities {
			if id == "yanking" {
				return formats.Capabilities{Yanker: fx.yanker}
			}
			return formats.Capabilities{}
		},
	}
	fx.s = New(o)
	return fx
}

func (fx *yankFixture) put(repo, body string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodPut, "/x", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	fx.s.SetPackageYank(w, req, "p", repo, "six")
	return w
}

func (fx *yankFixture) del(repo, version string) *httptest.ResponseRecorder {
	w := httptest.NewRecorder()
	fx.s.ClearPackageYank(w, httptest.NewRequest(http.MethodDelete, "/x", nil), "p", repo, "six", gen.ClearPackageYankParams{Version: version})
	return w
}

// TestR_API_085_AVersionIsYankedItsReasonChangedAndUnyankedThroughTheFormat: PUT …/yank hands the format's Yanker the package, the
// version and the trimmed reason on a request of the operation's route that decides deploy, and answers the yank the version holds;
// a second PUT changes the reason; DELETE unyanks and answers 204, also for a version that is not yanked.
func TestR_API_085_AVersionIsYankedItsReasonChangedAndUnyankedThroughTheFormat(t *testing.T) {
	fx := newYankFixture(authz.Allow)
	w := fx.put("py-local", `{"version": "1.16.0", "reason": "  Broken wheel for Python 3.13. "}`)
	if w.Code != http.StatusOK || strings.TrimSpace(w.Body.String()) != `{"reason":"Broken wheel for Python 3.13."}` {
		t.Fatalf("yank = %d %s", w.Code, w.Body)
	}
	if w = fx.put("py-local", `{"version": "1.16.0"}`); w.Code != http.StatusOK || strings.TrimSpace(w.Body.String()) != `{"reason":""}` {
		t.Fatalf("a yank without a reason = %d %s", w.Code, w.Body)
	}
	if w = fx.del("py-local", "1.16.0"); w.Code != http.StatusNoContent {
		t.Fatalf("unyank = %d %s", w.Code, w.Body)
	}
	if w = fx.del("py-local", "1.16.0"); w.Code != http.StatusNoContent {
		t.Fatalf("a repeated unyank = %d %s", w.Code, w.Body)
	}
	got := fx.yanker.changes
	if len(got) != 4 || got[0].Package != "six" || got[0].Version != "1.16.0" || got[0].Yank == nil || got[0].Yank.Reason != "Broken wheel for Python 3.13." ||
		got[1].Yank == nil || got[1].Yank.Reason != "" || got[2].Yank != nil || got[3].Yank != nil {
		t.Errorf("the format got %+v", got)
	}
	for _, r := range fx.yanker.routes {
		if r != "api.package.yank "+string(authz.Deploy) {
			t.Errorf("the format's request is on %q", r)
		}
	}
	for _, c := range fx.d.asked {
		if c.Repository != (qname.Repo{Project: "p", Key: "py-local"}) || len(c.Actions) != 1 || c.Actions[0] != authz.Deploy {
			t.Errorf("the operation decided %+v, want deploy on p/py-local", c)
		}
	}
}

// TestR_API_085_TheYankRefusesWhatItCannotCarry: a missing version and a reason over 512 characters answer 422 and an unknown member
// 400 before the format is asked; a remote, a virtual repository and a format whose versions are never yanked answer 422
// not_applicable; an unknown repository 404; a version the format does not hold its 404; a caller who may not deploy 403 before the
// repository is looked up; and without the format host 503.
func TestR_API_085_TheYankRefusesWhatItCannotCarry(t *testing.T) {
	fx := newYankFixture(authz.Allow)
	for name, c := range map[string]struct {
		repo, body string
		status     int
		code       string
	}{
		"no version":              {"py-local", `{"reason": "x"}`, 422, errs.CodeValidation},
		"an empty version":        {"py-local", `{"version": " "}`, 422, errs.CodeValidation},
		"a reason of 513":         {"py-local", `{"version": "1.16.0", "reason": "` + strings.Repeat("é", 513) + `"}`, 422, errs.CodeValidation},
		"an unknown member":       {"py-local", `{"version": "1.16.0", "deprecated": true}`, 400, ""},
		"a remote repository":     {"py-remote", `{"version": "1.16.0"}`, 422, errs.CodeNotApplicable},
		"a virtual repository":    {"py-all", `{"version": "1.16.0"}`, 422, errs.CodeNotApplicable},
		"a format without a yank": {"plain-local", `{"version": "1.16.0"}`, 422, errs.CodeNotApplicable},
		"an unknown repository":   {"nope", `{"version": "1.16.0"}`, 404, errs.CodeRepositoryNotFound},
		"a version not stored":    {"py-local", `{"version": "9.9.9"}`, 404, errs.CodeNotFound},
	} {
		w := fx.put(c.repo, c.body)
		if w.Code != c.status || !strings.Contains(w.Body.String(), c.code) {
			t.Errorf("%s = %d %s", name, w.Code, w.Body)
		}
	}
	if w := fx.del("py-remote", "1.16.0"); w.Code != 422 {
		t.Errorf("an unyank on a remote = %d %s", w.Code, w.Body)
	}
	if w := fx.del("py-local", ""); w.Code != 422 {
		t.Errorf("an unyank without a version = %d %s", w.Code, w.Body)
	}
	if n := len(fx.yanker.changes); n != 1 || fx.yanker.changes[0].Version != "9.9.9" {
		t.Errorf("the format was asked %+v; only the version it does not hold reaches it", fx.yanker.changes)
	}
	denied := newYankFixture(authz.DenyVisible)
	if w := denied.put("py-local", `{"version": "1.16.0"}`); w.Code != 403 || denied.repos.looked != 0 || len(denied.yanker.changes) != 0 {
		t.Errorf("a caller who may not deploy = %d %s, repositories looked up %d", w.Code, w.Body, denied.repos.looked)
	}
	unwired := newYankFixture(authz.Allow)
	unwired.s.o.PackageState.Host = nil
	if w := unwired.put("py-local", `{"version": "1.16.0"}`); w.Code != 503 {
		t.Errorf("without the format host = %d %s", w.Code, w.Body)
	}
}

// TestR_API_085_AYankedVersionCarriesItsYankInTheListAndTheDetails: the member yanked of an entry of the version list and of a version's
// details is the summary's yank, its reason possibly empty, and absent for a version that is not yanked.
func TestR_API_085_AYankedVersionCarriesItsYankInTheListAndTheDetails(t *testing.T) {
	at := time.Date(2026, 12, 12, 0, 0, 0, 0, time.UTC)
	entry := func(v view.VersionSummary) string {
		b, _ := json.Marshal(versionSummaryOf(v, nil))
		return string(b)
	}
	if got := entry(view.VersionSummary{Version: "1.16.0", PublishedAt: at, Yanked: &view.Yank{}}); !strings.Contains(got, `"yanked":{"reason":""}`) {
		t.Errorf("a yanked entry without a reason = %s", got)
	}
	if got := entry(view.VersionSummary{Version: "1.17.0", PublishedAt: at}); strings.Contains(got, "yanked") {
		t.Errorf("an entry that is not yanked = %s", got)
	}
	b, _ := json.Marshal(versionOf(oneBase(""), view.VersionDetail{Version: "1.16.0", PublishedAt: at, Yanked: &view.Yank{Reason: "broken"}}))
	if !strings.Contains(string(b), `"yanked":{"reason":"broken"}`) {
		t.Errorf("the details = %s", b)
	}
}

// TestR_API_085_TheFormatListSaysWhichFormatsYank: the member yanks of every format of the list is whether the format has a Yanker, so a
// version's page offers the act only where the operation is not refused as not applicable.
func TestR_API_085_TheFormatListSaysWhichFormatsYank(t *testing.T) {
	val := newValidator(t)
	s := newSetup(t, func(o *Options) { o.Access = allowAll{} }, authed)
	s.handler = val.Handler(t, s.handler)
	w := s.get("/api/v1/formats")
	if w.Code != 200 {
		t.Fatalf("%d %s", w.Code, w.Body)
	}
	var body struct {
		Formats []struct {
			Name  string `json:"name"`
			Yanks *bool  `json:"yanks"`
		} `json:"formats"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if len(body.Formats) == 0 {
		t.Fatal("no formats")
	}
	for _, f := range body.Formats {
		format, ok := formats.Lookup(f.Name)
		if !ok {
			t.Errorf("%s is listed and not registered", f.Name)
			continue
		}
		if want := formats.CapabilitiesOf(format).Yanker != nil; f.Yanks == nil || *f.Yanks != want {
			t.Errorf("%s: yanks = %v, want %v", f.Name, f.Yanks, want)
		}
	}
}
