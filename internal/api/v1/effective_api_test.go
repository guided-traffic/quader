package v1

import (
	"net/http/httptest"
	"testing"

	"github.com/guided-traffic/quader/internal/api/v1/gen"
	"github.com/guided-traffic/quader/internal/errs"
)

// TestR_AUTHZ_024_R_API_034_TheEffectiveReadTakesOneCoordinate: the parameters of GET /api/v1/authz/effective name a repository and at most
// one of a package, a path and a namespace; a repository that is no qualified name and two of the three answer 400, a path that is
// not canonical is refused as every path. Unit tier, no data, < 10 ms.
func TestR_AUTHZ_024_R_API_034_TheEffectiveReadTakesOneCoordinate(t *testing.T) {
	s := &Server{}
	req := httptest.NewRequest("GET", "/api/v1/authz/effective", nil)
	str := func(v string) *string { return &v }
	got, err := s.effectiveQuery(req, gen.GetAuthzEffectiveParams{Repository: "web/npm-internal", Namespace: str("@acme")})
	if err != nil || got.Repository.String() != "web/npm-internal" || got.Namespace != "@acme" || got.Package != "" {
		t.Fatalf("a namespace: %+v %v", got, err)
	}
	got, err = s.effectiveQuery(req, gen.GetAuthzEffectiveParams{Repository: "web/files", Path: str("team/a.txt")})
	if err != nil || got.Path != "team/a.txt" {
		t.Fatalf("a path: %+v %v", got, err)
	}
	for name, p := range map[string]gen.GetAuthzEffectiveParams{
		"no qualified name": {Repository: "npm-internal", Package: str("x")},
		"two coordinates":   {Repository: "web/npm-internal", Package: str("x"), Namespace: str("@acme")},
		"a path with ..":    {Repository: "web/files", Path: str("team/../a.txt")},
	} {
		if _, err := s.effectiveQuery(req, p); errs.KindOf(err) != errs.Invalid {
			t.Errorf("%s: %v", name, err)
		}
	}
}
