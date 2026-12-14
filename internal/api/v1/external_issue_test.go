package v1

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/api/v1/gen"
	"github.com/guided-traffic/quader/internal/ci"
	"github.com/guided-traffic/quader/internal/config"
	"github.com/guided-traffic/quader/internal/errs"
	httpcaller "github.com/guided-traffic/quader/internal/httpserver/caller"
)

// unreachedMappings is a mapping service whose every method panics: an external caller's write must stop before it.
type unreachedMappings struct{ ci.Mappings }

type unreachedDelegations struct{ ci.Delegations }

// R-AUTHZ-026, Q-AUTHZ-428: an external caller writes no CI mapping in any tier (a project's, a delegation's, the system's, the
// every-job mapping) and issues no technical token, whatever role or delegation it holds; the refusal comes before the body is read
// or anything is looked up. A caller who is not external passes the check and reaches the body's decoding (400 for an empty one).
// Microseconds, no data.
func TestR_AUTHZ_026_AnExternalCallerWritesNoCiMappingAndIssuesNoTechnicalToken(t *testing.T) {
	s := &Server{}
	s.o.API.Config.MaxRequestBodyBytes = config.MiB
	s.o.CI.Mappings = unreachedMappings{}
	s.o.CI.Delegations = unreachedDelegations{}
	tier := gen.CiTier("delegation:0190f1d2-0000-7000-8000-000000000001")
	writes := map[string]func(http.ResponseWriter, *http.Request){
		"createProjectCiMapping": func(w http.ResponseWriter, r *http.Request) {
			s.CreateProjectCiMapping(w, r, "web", gen.CreateProjectCiMappingParams{})
		},
		"replaceProjectCiMapping": func(w http.ResponseWriter, r *http.Request) {
			s.ReplaceProjectCiMapping(w, r, "web", "gitlab", "release", gen.ReplaceProjectCiMappingParams{})
		},
		"createCiMapping delegation": func(w http.ResponseWriter, r *http.Request) {
			s.CreateCiMapping(w, r, "gitlab", gen.CreateCiMappingParams{Tier: &tier})
		},
		"replaceCiMapping delegation": func(w http.ResponseWriter, r *http.Request) {
			s.ReplaceCiMapping(w, r, "gitlab", "release", gen.ReplaceCiMappingParams{Tier: &tier})
		},
		"createCiMapping system": func(w http.ResponseWriter, r *http.Request) {
			s.CreateCiMapping(w, r, "gitlab", gen.CreateCiMappingParams{})
		},
		"replaceCiMapping system": func(w http.ResponseWriter, r *http.Request) {
			s.ReplaceCiMapping(w, r, "gitlab", "release", gen.ReplaceCiMappingParams{})
		},
		"putCiEveryJob": func(w http.ResponseWriter, r *http.Request) {
			s.PutCiEveryJob(w, r, "gitlab", gen.PutCiEveryJobParams{})
		},
		"putCiProvisioning": func(w http.ResponseWriter, r *http.Request) {
			s.PutCiProvisioning(w, r, "gitlab", "provision", gen.PutCiProvisioningParams{})
		},
		"putProjectCiProvisioning": func(w http.ResponseWriter, r *http.Request) {
			s.PutProjectCiProvisioning(w, r, "web", "gitlab", "provision", gen.PutProjectCiProvisioningParams{})
		},
	}
	call := func(h func(http.ResponseWriter, *http.Request), external bool) (int, string) {
		r := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(""))
		r.Header.Set("Content-Type", "application/json")
		r.Header.Set("If-Match", `"1"`)
		r = r.WithContext(httpcaller.WithPrincipal(r.Context(), httpcaller.Principal{Kind: httpcaller.KindUser, ID: "u1", Name: "erin", External: external}))
		w := httptest.NewRecorder()
		h(w, r)
		p := gateProblem(t, w)
		return w.Code, p.Code
	}
	for name, h := range writes {
		if status, code := call(h, true); status != http.StatusForbidden || code != errs.CodeExternalCannotIssue {
			t.Errorf("%s by an external caller: %d %s, want 403 %s", name, status, code, errs.CodeExternalCannotIssue)
		}
		if status, code := call(h, false); status != http.StatusBadRequest {
			t.Errorf("%s by a caller who is not external: %d %s, want the body's 400", name, status, code)
		}
	}

	ctx := httpcaller.WithPrincipal(context.Background(), httpcaller.Principal{Kind: httpcaller.KindUser, ID: "u1", Name: "erin", External: true})
	for _, a := range []accountRoute{instanceAccount("deploy"), projectAccount("web", "deploy"), repositoryAccount("web", "npm-local", "deploy")} {
		_, err := s.technicalIssuer(ctx, a)
		if e, ok := errs.As(err); !ok || e.Code != errs.CodeExternalCannotIssue || e.Kind != errs.Forbidden {
			t.Errorf("the issuer of a technical token of %s: %v, want 403 %s", a.level, err, errs.CodeExternalCannotIssue)
		}
	}
}
