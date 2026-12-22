package v1

import (
	"context"
	"testing"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/limits"
	"github.com/guided-traffic/quader/internal/limits/store"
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
