package v1

import (
	"net/http/httptest"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/api/v1/gen"
	"github.com/guided-traffic/quader/internal/authz"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/qname"
)

// TestR_AUTHZ_024_R_API_034_TheExplanationTakesOneQuestion: the body of POST /api/v1/authz/explain names a repository and at most one of a
// package and a path; a repository that is no qualified name and both answer 400, a path that is not canonical is refused as every
// path, and a token is read by its ID. The answer shows a hidden owner list as null and a step's action, level and sources as the
// document says. Unit tier, no data, < 10 ms.
func TestR_AUTHZ_024_R_API_034_TheExplanationTakesOneQuestion(t *testing.T) {
	s := &Server{}
	req := httptest.NewRequest("POST", "/api/v1/authz/explain", nil)
	str := func(v string) *string { return &v }
	tok := parseUUID("0192f0c4-7a7e-7b51-9b1e-2f0d6c9e1a10")
	got, err := s.explainQuery(req, gen.PermissionExplainRequest{
		Repository: "web/npm-internal", Package: str("@acme/ui"), Token: &tok,
		Actions: []gen.PermissionExplainRequestActions{"read", "deploy"}, Endpoint: str("customers"),
	})
	if err != nil || got.Repository.String() != "web/npm-internal" || got.Package != "@acme/ui" || got.TokenID != tok.String() ||
		len(got.Actions) != 2 || got.Actions[1] != authz.Deploy || got.Endpoint != "customers" {
		t.Fatalf("a question: %+v %v", got, err)
	}
	for name, in := range map[string]gen.PermissionExplainRequest{
		"no qualified name":      {Repository: "npm-internal", Actions: []gen.PermissionExplainRequestActions{"read"}},
		"a package and a path":   {Repository: "web/files", Package: str("x"), Path: str("x/a.txt"), Actions: []gen.PermissionExplainRequestActions{"read"}},
		"a path that is not one": {Repository: "web/files", Path: str("team/../a.txt"), Actions: []gen.PermissionExplainRequestActions{"read"}},
	} {
		if _, err := s.explainQuery(req, in); errs.KindOf(err) != errs.Invalid {
			t.Errorf("%s: %v", name, err)
		}
	}

	ordinal := 1
	at := time.Date(2026, 12, 6, 9, 0, 0, 0, time.UTC)
	rep := explanationRep(authz.Explanation{
		Decision: authz.Decision{Outcome: authz.DenyVisible, Reason: authz.ReasonOwnership}, Status: 403, Epoch: 7,
		Subject:    authz.ExplainSubject{Principal: "user:alice", Kind: "user", Principals: []string{"user:alice"}, Internal: true},
		Coordinate: authz.ExplainCoordinate{Repository: qname.Repo{Project: "web", Key: "npm-internal"}, Known: true, Class: "local", Format: "npm", Actions: []authz.Action{authz.Deploy}},
		Steps: []authz.ExplainStep{
			{Check: authz.CheckGrant, Action: authz.Deploy, Result: authz.ResultAllow, Sources: []authz.ExplainSource{{Kind: authz.SourceKindCIInline, Ordinal: &ordinal, Ownership: "bind_project"}}},
			{
				Check: authz.CheckOwnership, Action: authz.Deploy, Result: authz.ResultDeny, Decides: true, Reason: authz.ReasonOwnership,
				Ownership: &authz.ExplainOwnership{
					State: authz.StateClaimed, Verdict: authz.PublishNotOwner, OwnersHidden: true,
					Reservation: &authz.EffectiveReservation{Pattern: "@acme/*", Owners: []authz.Owner{{Owner: "group:team-web", AddedAt: at}}},
				},
			},
		},
	})
	if rep.Decision != gen.PermissionExplanationDecisionDeny || rep.Status != 403 || *rep.Coordinate.Class != "local" || rep.Coordinate.Package != nil {
		t.Fatalf("answer %+v", rep)
	}
	if src := rep.Steps[0].Sources[0]; *src.Ordinal != 1 || *src.Ownership != "bind_project" || src.Name != nil || *rep.Steps[0].Action != "deploy" {
		t.Fatalf("source %+v", src)
	}
	if own := rep.Steps[1].Ownership; own.Owners != nil || own.Reservation.Owners != nil || own.Reservation.Pattern != "@acme/*" || !rep.Steps[1].Decides {
		t.Fatalf("ownership %+v", own)
	}
}
