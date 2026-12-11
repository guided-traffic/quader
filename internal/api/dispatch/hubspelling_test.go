package dispatch

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/huggingface"
	"github.com/guided-traffic/quader/internal/httpserver"
	"github.com/guided-traffic/quader/internal/httpserver/caller"
	"github.com/guided-traffic/quader/internal/qname"
	"github.com/guided-traffic/quader/internal/repository"
)

// TestR_HF_009_EveryRouteOfTheFormatReadsTheHubSpelling is the seam of ADR-368: the authentication stage learns from the dispatcher
// whether a request reaches a route that reads a token in the Hub's spelling. Every route of the format huggingface does, the routes of
// another format do not, and neither does a path the dispatcher refuses before the match.
func TestR_HF_009_EveryRouteOfTheFormatReadsTheHubSpelling(t *testing.T) {
	repos := &fakeRepos{byKey: map[qname.Repo]repository.Repository{
		qr("hf"):    {ID: "1", Name: qr("hf"), Class: repository.Remote, Format: string(huggingface.ID)},
		qr("local"): {ID: "2", Name: qr("local"), Class: repository.Local, Format: "galaxy"},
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
		asked = append(asked, d.HubTokenSpellingRoute(r))
		return caller.AnonymousPrincipal(), nil
	})}.Handler()
	type req struct {
		method, path string
		want         bool
	}
	var cases []req
	for _, r := range huggingface.New().Routes() {
		for _, ex := range r.Examples {
			cases = append(cases, req{r.Method, "/api/huggingface/it/hf/" + ex, true})
		}
	}
	cases = append(cases,
		req{"HEAD", "/api/huggingface/it/hf/api/models/gpt2", true},
		req{"PUT", "/api/huggingface/it/hf/api/models/gpt2", false},
		req{"GET", "/api/huggingface/it/hf//api/models/gpt2", false},
		req{"GET", "/api/galaxy/it/local/v3/a", false},
		req{"GET", "/files/hf/api/models/gpt2", false},
		req{"GET", "/api/v1/tokens", false},
	)
	for _, c := range cases {
		asked = nil
		chain.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(c.method, c.path, nil))
		if len(asked) != 1 || asked[0] != c.want {
			t.Errorf("%s %s: HubTokenSpellingRoute %v, want %v", c.method, c.path, asked, c.want)
		}
	}
}
