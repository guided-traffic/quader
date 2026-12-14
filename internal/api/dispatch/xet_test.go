package dispatch

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/huggingface"
	"github.com/guided-traffic/quader/internal/httpserver"
	"github.com/guided-traffic/quader/internal/httpserver/caller"
	"github.com/guided-traffic/quader/internal/qname"
	"github.com/guided-traffic/quader/internal/repository"
)

// TestR_HF_029_TheXetReadRoutesTakeTheXetToken is the seam of the Xet token (ADR-486): the authentication stage learns from the dispatcher
// that a request reaches a Xet read route (R-HF-034), and no other route of the format or of another; a Xet token's grant is the ceiling
// of such a request, its repository and its model with pull, and a model outside it answers 404 (R-HF-029, Q-HF-69). Unit tier,
// milliseconds; no data.
func TestR_HF_029_TheXetReadRoutesTakeTheXetToken(t *testing.T) {
	repos := &fakeRepos{byKey: map[qname.Repo]repository.Repository{
		qr("hf"): {ID: "1", Name: qr("hf"), Class: repository.Remote, Format: string(huggingface.ID)},
	}}
	d, err := New(Options{
		Host: fakeHost{}, Decider: &fakeDecider{}, Repos: repos,
		Formats: func() []formats.Format { return []formats.Format{huggingface.New(), galaxy{}} },
	})
	if err != nil {
		t.Fatal(err)
	}
	router := httpserver.NewClientRouter()
	d.Register(router)
	var asked []bool
	chain := httpserver.Chain{Router: router, Authenticate: caller.Stage(func(r *http.Request) (caller.Principal, error) {
		asked = append(asked, d.XetTokenRoute(r))
		return caller.AnonymousPrincipal(), nil
	})}.Handler()
	xet := 0
	for _, r := range huggingface.New().Routes() {
		for _, ex := range r.Examples {
			asked = nil
			chain.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(r.Method, "/api/huggingface/it/hf/"+ex, nil))
			want := strings.HasPrefix(ex, "api/xet/read/")
			if want {
				xet++
			}
			if len(asked) != 1 || asked[0] != want {
				t.Errorf("%s %s: XetTokenRoute %v, want %v", r.Method, ex, asked, want)
			}
		}
	}
	if xet != 3 {
		t.Errorf("%d Xet read examples, want 3", xet)
	}

	recon := &formats.Route{XetToken: true, PackageParam: "model", Action: formats.ActionRead}
	params := formats.Params{"model": "acme/tiny"}
	grant := &caller.RegistryGrant{Entries: []caller.RegistryEntry{{Repo: qr("hf"), Name: "acme/tiny", Pull: true}}}
	ctx := caller.WithPrincipal(context.Background(), caller.Principal{Credential: caller.Credential{Registry: grant}})
	if err := xetCeiling(ctx, recon, params, qr("hf")); err != nil {
		t.Errorf("the token's own model: %v", err)
	}
	for name, c := range map[string]struct {
		params formats.Params
		repo   qname.Repo
		action formats.Action
	}{
		"another model":      {formats.Params{"model": "acme/other"}, qr("hf"), formats.ActionRead},
		"another repository": {params, qr("other"), formats.ActionRead},
		"a write":            {params, qr("hf"), formats.ActionDeploy},
	} {
		rt := *recon
		rt.Action = c.action
		if err := xetCeiling(ctx, &rt, c.params, c.repo); errs.KindOf(err) != errs.NotFound {
			t.Errorf("%s: %v", name, err)
		}
	}
	if err := xetCeiling(ctx, &formats.Route{PackageParam: "model"}, formats.Params{"model": "acme/other"}, qr("hf")); err != nil {
		t.Errorf("a route without the Xet token: %v", err)
	}
	if err := xetCeiling(context.Background(), recon, formats.Params{"model": "acme/other"}, qr("hf")); err != nil {
		t.Errorf("a request without a registry grant: %v", err)
	}
}
