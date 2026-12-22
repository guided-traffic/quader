package v1

import (
	"context"
	"testing"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/limits"
	"github.com/guided-traffic/quader/internal/limits/store"
	"github.com/guided-traffic/quader/internal/proxy/invalidation"
	"github.com/guided-traffic/quader/internal/qname"
	"github.com/guided-traffic/quader/internal/repository"
	"github.com/guided-traffic/quader/internal/wellknown"
)

// wantRefusal fails unless err is the refusal of code with status.
func wantRefusal(t *testing.T, err error, status int, code string) {
	t.Helper()
	e, ok := errs.As(err)
	if !ok || e.Status() != status || e.Code != code {
		t.Fatalf("got %v, want %d %s", err, status, code)
	}
}

// R-SIG-061: the gate of a Debian repository and of a system repository of upstream is refused 422 not_applicable, as the
// description of previewRepositorySignatureGate and signatures.md name it; a local npm repository has one. Unit, microseconds.
func TestR_SIG_061_ARepositoryWithoutAGateIsRefused422(t *testing.T) {
	sv := SignatureServices{Repos: fakeReader{map[string]repository.Repository{
		"deb-local": {Format: "deb", Class: repository.Local},
		"trivy":     {Format: "oci", Class: repository.Remote, Upstream: &repository.UpstreamFacts{Kind: wellknown.KindSystem}},
		"npm-local": {Format: "npm", Class: repository.Local},
	}}}
	for _, key := range []string{"deb-local", "trivy"} {
		_, err := gateRepository(context.Background(), sv, qname.Repo{Project: "it", Key: key})
		wantRefusal(t, err, 422, errs.CodeNotApplicable)
	}
	if _, err := gateRepository(context.Background(), sv, qname.Repo{Project: "it", Key: "npm-local"}); err != nil {
		t.Fatalf("a local npm repository has a gate: %v", err)
	}
}

// R-LIM-015: the ceilings of a repository that is not remote are refused 422 not_applicable before the limits are read, as
// usage-and-limits.md and getLimitCeilings name it. Unit, microseconds: the store is never asked.
func TestR_LIM_015_ARepositoryThatIsNotRemoteHasNoCeilings(t *testing.T) {
	s := &Server{}
	s.o.Limits = LimitsServices{Store: &store.Store{}, Engine: &limits.Engine{}, Repos: fakeReader{map[string]repository.Repository{
		"npm-local": {ID: "7", Format: "npm", Class: repository.Local},
	}}}
	_, _, _, err := s.ceilingsOf(context.Background(), "it", "npm-local")
	wantRefusal(t, err, 422, errs.CodeNotApplicable)
}

// R-LIM-032: a rule whose overrides break a figure's rule with its profile's figures is refused 422 invalid_figure with the entry at
// the override, as usage-and-limits.md names it for a rule's create; a burst below the rate is out of order. Unit, microseconds.
func TestR_LIM_032_ARulesOverridesThatBreakAFigureAre422(t *testing.T) {
	var figures limits.Figures
	figures[limits.RequestsPerSecond], figures[limits.RequestsBurst] = 10, 20
	snap := limits.Snapshot{Profiles: []limits.Profile{{Key: "team", Figures: figures}}}
	rule := limits.Rule{Profile: "team"}
	rule.Overrides.Set[limits.RequestsBurst], rule.Overrides.Values[limits.RequestsBurst] = true, 5
	err := (&Server{}).checkRule(context.Background(), LimitsServices{}, snap, limits.NewIndex(snap), &rule)
	wantRefusal(t, err, 422, errs.CodeInvalidFigure)
	if e, _ := errs.As(err); len(e.Fields) != 1 || e.Fields[0].Pointer != "/overrides/requestsBurst" || e.Fields[0].Reason != errs.ReasonOrder {
		t.Fatalf("fields %+v, want the order of /overrides/requestsBurst", e.Fields)
	}
}

// R-API-009, Q-ARCH-1518, Q-ARCH-1519: what an operation of the management API answers for each kind of refusal, at its handler and in
// the shape the document declares. What cannot be read is 400 malformed_request; what is read and refused is 422 validation_failed
// with the entry that names it; an operation the repository's class does not have is 422 not_applicable; a dependency that is away is
// 503 with Retry-After. Unit with fakes, about 0.1 s after the shared document, no data.
func TestR_API_009_EachKindOfRefusalHasItsStatusAtTheHandler(t *testing.T) {
	val := newValidator(t)
	svc, err := invalidation.NewService(invalidation.ServiceOptions{Runner: noRunner{}, Notifier: noNotifier{}})
	if err != nil {
		t.Fatal(err)
	}
	for name, tc := range map[string]struct {
		method, path, body string
		class              repository.Class
		away               bool
		status             int
		code, pointer      string
	}{
		"a body that is not JSON":              {method: "POST", path: invalidatePath, body: `{"path":`, status: 400, code: errs.CodeInvalid},
		"a member the document does not have":  {method: "POST", path: invalidatePath, body: `{"nope":1}`, status: 400, code: errs.CodeInvalid},
		"a member of another type":             {method: "POST", path: invalidatePath, body: `{"path":5}`, status: 400, code: errs.CodeInvalid},
		"a parameter the operation lacks":      {method: "GET", path: entriesPath + "?nope=1", status: 400, code: errs.CodeInvalid},
		"a parameter of another type":          {method: "GET", path: entriesPath + "?limit=many", status: 400, code: errs.CodeInvalid},
		"a member outside its values":          {method: "POST", path: invalidatePath, body: `{"scope":"everything"}`, status: 422, code: errs.CodeValidation, pointer: "/scope"},
		"a parameter outside its bounds":       {method: "GET", path: entriesPath + "?limit=0", status: 422, code: errs.CodeValidation, pointer: "limit"},
		"a parameter outside its values":       {method: "GET", path: entriesPath + "?kind=nope", status: 422, code: errs.CodeValidation, pointer: "kind"},
		"an operation the class does not have": {method: "POST", path: invalidatePath, body: `{"path":"@acme"}`, class: repository.Local, status: 422, code: errs.CodeNotApplicable},
		"a dependency that is away":            {method: "POST", path: invalidatePath, body: `{"path":"@acme"}`, away: true, status: 503, code: errs.CodeUnavailable},
	} {
		t.Run(name, func(t *testing.T) {
			class := tc.class
			if class == "" {
				class = repository.Remote
			}
			s := cacheSetup(t, val, &fakeCache{repos: map[string]repository.Stored{"npm-remote": storedRepo("7", "npm-remote", class)}, inner: svc}, &actionAccess{}, cacheDecider{manage: true})
			if tc.away {
				s = newSetup(t, nil, authed)
				s.handler = val.Handler(t, s.handler)
			}
			w := s.do(tc.method, tc.path, tc.body, nil)
			m := problem(t, w, tc.status, tc.code)
			if (w.Header().Get("Retry-After") != "") != (tc.status == 503) {
				t.Errorf("Retry-After %q on %d", w.Header().Get("Retry-After"), tc.status)
			}
			fields, _ := m["errors"].([]any)
			if tc.pointer == "" {
				return
			}
			if len(fields) != 1 || fields[0].(map[string]any)["pointer"] != tc.pointer {
				t.Errorf("errors = %v, want one entry at %q", fields, tc.pointer)
			}
		})
	}
}
