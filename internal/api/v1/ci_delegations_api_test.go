package v1

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/api/v1/gen"
	"github.com/guided-traffic/quader/internal/config"
	"github.com/guided-traffic/quader/internal/errs"
)

// The tier of the issuer's mapping routes (R-CI-019, R-CI-023): the system tier by default, a delegation's by its ID, and
// nothing else. A project's tier has its own routes.
func TestR_CI_023_TheTierParameter(t *testing.T) {
	tier := func(s string) *gen.CiTier { return &s }
	for _, tc := range []struct {
		in   *gen.CiTier
		want string
		bad  bool
	}{
		{nil, "", false},
		{tier("system"), "", false},
		{tier("delegation:0190f1d2-0000-7000-8000-000000000001"), "0190f1d2-0000-7000-8000-000000000001", false},
		{tier("delegation:"), "", true},
		{tier("project:web"), "", true},
		{tier("every-job"), "", true},
	} {
		got, err := tierParam(tc.in)
		if (err != nil) != tc.bad || got != tc.want {
			t.Errorf("tierParam(%v) = %q, %v", tc.in, got, err)
		}
		if tc.bad && errs.KindOf(err) != errs.Invalid {
			t.Errorf("tierParam(%v) refuses with %v, want 400", tc.in, err)
		}
	}
}

// R-CI-024 is not built at the exchange and the evaluator: the model knows its grant kinds, and the decoder of a mapping's
// body refuses each of them (400 at its member) instead of storing it, so nobody can take a narrowing it would give for one in
// force. Each body is a valid mapping without the member. Microseconds.
func TestR_CI_024_TheDerivedGrantKindsAreRefusedUntilBuilt(t *testing.T) {
	s := &Server{}
	s.o.API.Config.MaxRequestBodyBytes = config.MiB
	decode := func(grants string) error {
		body := `{"name": "m", "priority": 1, "match": {"claim": "project_id", "equals": "1"}, "grants": {"policies": ["p"]` + grants + `}}`
		r := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(body))
		r.Header.Set("Content-Type", "application/json")
		_, err := s.decodeMapping(httptest.NewRecorder(), r)
		return err
	}
	if err := decode(""); err != nil {
		t.Fatalf("the mapping without a derived kind: %v", err)
	}
	for member, value := range map[string]string{
		"serviceAccounts": `["deploy-bot"]`,
		"groupsFromClaim": `{"claim": "groups_direct", "template": "gitlab-{{ value | slug }}", "allowed": ["gitlab-*"]}`,
		"triggeringUser":  `{"loginProvider": "gitlab"}`,
	} {
		err := decode(`, "` + member + `": ` + value)
		var e *errs.Error
		if !errors.As(err, &e) || e.Status() != 400 || len(e.Fields) != 1 || e.Fields[0].Pointer != "/grants/"+member || e.Fields[0].Code != "unknown" {
			t.Errorf("grants.%s: %v, want 400 unknown at its member", member, err)
		}
	}
}
