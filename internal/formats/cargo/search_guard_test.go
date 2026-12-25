package cargo

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/cargo/names"
	"github.com/guided-traffic/quader/internal/formats/cargo/rows"
	"github.com/guided-traffic/quader/internal/formats/formattest"
	"github.com/guided-traffic/quader/internal/repository"
)

// guard is the resolver of a remote, or of a virtual repository over one, that keeps the crate acme-core away from the remote.
type guard struct{ formattest.Resolver }

func (guard) Plan(context.Context, *formats.Request, formats.Path, formats.PathInfo) (*formats.VirtualPlan, error) {
	return &formats.VirtualPlan{Admitted: true, Members: []formats.PlannedMember{{Member: vRemote, Tier: formats.TierRemote, MayFill: true}}}, nil
}

func (guard) KeepsAway(_ context.Context, _ *formats.Request, _ formats.RepoRef, term string) (bool, error) {
	return names.Canonical(term) == names.Canonical("acme-core"), nil
}

// TestR_CARGO_014_ASearchForAProtectedCrateStaysHere: a search with a word the configuration keeps away from the remote sends its upstream
// nothing and answers from the rows, on the remote and through a virtual repository, wherever in the query the word stands; so does a
// query of more words than the guard reads. Any other search is sent. Unit, one row of the protected crate.
func TestR_CARGO_014_ASearchForAProtectedCrateStaysHere(t *testing.T) {
	for _, c := range []struct {
		q    string
		asks bool
	}{
		{"http", true},
		{"http client", true},
		{strings.Repeat("http ", 17), true},
		{"acme_core", false},
		{"ACME-core", false},
		{"acme_core http", false},
		{"acme_core+http", false},
		{`"-acme-core-"`, false},
		{"a b c d e f g h i j k l m n o p q", false},
	} {
		for _, class := range []formats.Class{formats.Remote, formats.Virtual} {
			up := &formattest.MemRemote{Queries: func(context.Context, *formats.Request, formats.Query) (*formats.QueryResult, error) {
				return &formats.QueryResult{Body: []byte(`{"crates":[{"name":"found","max_version":"1.0.0"}],"meta":{"total":1}}`)}, nil
			}}
			o := hostOptions()
			o.Class, o.RemoteURL, o.Remote, o.Resolver = class, kitUpstream, up, guard{}
			if class == formats.Virtual {
				o.RemoteURL, o.Members = "", []repository.Repository{vrepo(vRemote)}
			}
			h := formattest.NewHost(New(), o)
			if err := twinOf(t, h).PutVersion(t.Context(), nil, rows.Version{
				RepoID: h.Ref().ID, Canonical: names.Canonical("acme-core"), Name: "acme-core", VersionCanon: "0.9.0", Version: "0.9.0", Facts: []byte(`{}`), State: rows.StateLive,
			}); err != nil {
				t.Fatal(err)
			}
			res, err := send(h, http.MethodGet, pathCrates+"?q="+url.QueryEscape(c.q), nil)
			if err != nil || res.Code != http.StatusOK {
				t.Fatalf("%s, %q: %v %d %s", class, c.q, err, res.Code, res.Body)
			}
			var a searchAnswer
			if err := json.Unmarshal(res.Body.Bytes(), &a); err != nil {
				t.Fatal(err)
			}
			asked := slices.Contains(up.Asked(), "query "+pathCrates)
			if asked != c.asks || c.asks && (len(a.Crates) != 1 || a.Crates[0].Name != "found") {
				t.Errorf("%s, %q: asked the upstream %v, want %v; %s", class, c.q, asked, c.asks, res.Body)
			}
			if class == formats.Remote && c.q == "acme_core" && (len(a.Crates) != 1 || a.Crates[0].MaxVersion != "0.9.0") {
				t.Errorf("%s: the kept search does not answer the stored crate: %s", class, res.Body)
			}
		}
	}
}
