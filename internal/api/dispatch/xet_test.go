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

// TestR_HF_029_TheXetRoutesTakeTheXetToken is the seam of the Xet token (ADR-486): the authentication stage learns from the dispatcher
// that a request reaches a Xet read route (R-HF-034) or a CAS write route (R-HF-030), and no other route of the format or of another; a
// Xet token's grant is the ceiling of such a request, its repository and its model with pull for a read and push for a write, and a model
// outside it answers 404, the dataset of the model's ID among them, read and written through the dataset's twins (R-HF-045); a CAS write
// without a Xet token answers 404 too (R-HF-029, Q-HF-69). Unit tier, milliseconds; no data.
func TestR_HF_029_TheXetRoutesTakeTheXetToken(t *testing.T) {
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
			want := strings.HasPrefix(ex, "api/xet/read/") || strings.HasPrefix(ex, "api/xet/write/")
			if want {
				xet++
			}
			if len(asked) != 1 || asked[0] != want {
				t.Errorf("%s %s: XetTokenRoute %v, want %v", r.Method, ex, asked, want)
			}
		}
	}
	if xet != 10 {
		t.Errorf("%d Xet examples, want 3 reads and 2 writes of a model and of a dataset", xet)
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
	// The dataset of the token's model ID, as the dataset's twins of the Xet routes read its package from their paths.
	hf := huggingface.New()
	pusherCtx := caller.WithPrincipal(context.Background(), caller.Principal{Credential: caller.Credential{Registry: &caller.RegistryGrant{
		Entries: []caller.RegistryEntry{{Repo: qr("hf"), Name: "acme/tiny", Pull: true, Push: true}},
	}}})
	for _, c := range []struct{ method, path string }{
		{http.MethodGet, "api/xet/read/acme/tiny/" + strings.Repeat("a", 40) + "/v1/reconstructions/" + strings.Repeat("b", 64)},
		{http.MethodPost, "api/xet/write/acme/tiny/" + strings.Repeat("c", 64) + "/v1/xorbs/default/" + strings.Repeat("b", 64)},
	} {
		rt, p, err := hf.Match(c.method, c.path)
		if err != nil {
			t.Fatalf("%s %s: %v", c.method, c.path, err)
		}
		if err := xetCeiling(pusherCtx, rt, p, qr("hf")); err != nil {
			t.Errorf("the model's own %s: %v", rt.Name, err)
		}
		rt, p, err = hf.Match(c.method, strings.Replace(strings.Replace(c.path, "/read/", "/read/datasets/", 1), "/write/", "/write/datasets/", 1))
		if err != nil || !strings.Contains(rt.Name, "dataset") {
			t.Fatalf("the dataset's twin of %s: %v %v", c.path, rt, err)
		}
		if err := xetCeiling(pusherCtx, rt, p, qr("hf")); errs.KindOf(err) != errs.NotFound {
			t.Errorf("the model's Xet token on the dataset of its ID, %s: %v, want 404", rt.Name, err)
		}
	}

	if err := xetCeiling(ctx, &formats.Route{PackageParam: "model"}, formats.Params{"model": "acme/other"}, qr("hf")); err != nil {
		t.Errorf("a route without the Xet token: %v", err)
	}
	if err := xetCeiling(context.Background(), recon, formats.Params{"model": "acme/other"}, qr("hf")); err != nil {
		t.Errorf("a request without a registry grant: %v", err)
	}

	shard := &formats.Route{XetToken: true, PackageParam: "model", Action: formats.ActionDeploy}
	pusher := &caller.RegistryGrant{Entries: []caller.RegistryEntry{{Repo: qr("hf"), Name: "acme/tiny", Push: true}}}
	if err := xetCeiling(caller.WithPrincipal(context.Background(), caller.Principal{Credential: caller.Credential{Registry: pusher}}), shard,
		params, qr("hf")); err != nil {
		t.Errorf("an upload's token on its model: %v", err)
	}
	pat := caller.Principal{Kind: caller.KindUser, ID: "u1", Credential: caller.Credential{Method: caller.MethodBearer, TokenID: "t1"}}
	for name, ctx := range map[string]context.Context{
		"a read's token":       ctx,
		"the writer's own PAT": caller.WithPrincipal(context.Background(), pat),
		"no credential at all": context.Background(),
	} {
		if err := xetCeiling(ctx, shard, params, qr("hf")); errs.KindOf(err) != errs.NotFound {
			t.Errorf("a CAS write with %s: %v, want 404", name, err)
		}
	}
}
