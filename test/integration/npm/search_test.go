//go:build integration

package npm

import (
	"encoding/json"
	"net/url"
	"slices"
	"testing"

	"github.com/guided-traffic/quader/test/integration/testenv"
	"github.com/guided-traffic/quader/test/npmstub"
)

// searchHits sends a search to a repository and returns name@version of every hit in order and the total.
func (r *renv) searchHits(rep *testenv.Replica, repo, token string, query url.Values) ([]string, int) {
	r.t.Helper()
	a := r.get(rep, repo, "-/v1/search?"+query.Encode(), token)
	if a.Status != 200 {
		r.t.Fatalf("search %s %s: %d %s", repo, query.Encode(), a.Status, a.Body)
	}
	var d struct {
		Objects []struct {
			Package struct {
				Name    string `json:"name"`
				Version string `json:"version"`
			} `json:"package"`
		} `json:"objects"`
		Total int `json:"total"`
	}
	if err := json.Unmarshal(a.Body, &d); err != nil {
		r.t.Fatalf("%s: %v", a.Body, err)
	}
	out := make([]string, 0, len(d.Objects))
	for _, o := range d.Objects {
		out = append(out, o.Package.Name+"@"+o.Package.Version)
	}
	return out, d.Total
}

// upstreamSearches is the number of search requests the test upstream saw.
func (r *renv) upstreamSearches() int {
	n := 0
	for _, e := range r.stub.Counts().Entries {
		if e.Kind == npmstub.KindSearch {
			n += e.Count
		}
	}
	return n
}

func TestR_NPM_037_TheSearchFindsWhatTheRepositoryKeepsAndWhatTheCallerMayRead(t *testing.T) {
	r := newRemoteEnv(t, remoteOptions{})
	rep := r.start(1)[0]
	text := func(s string) url.Values { return url.Values{"text": {s}} }
	described := func(desc string) func(map[string]any) {
		return func(m map[string]any) { m["description"] = desc; m["keywords"] = []string{"widgets"} }
	}

	r.publishTo(rep, rLocal, r.tokA, pkg{Name: "@acme/ui", Manifest: described("Buttons and forms")})
	r.publishTo(rep, rLocal, r.tokA, pkg{Name: "@acme/icons"})
	r.publishTo(rep, rLocal, r.tokA, pkg{Name: "acme-cli"})

	t.Run("a package is found right after its publish", func(t *testing.T) {
		got, total := r.searchHits(rep, rLocal, r.tokA, text("acme"))
		if total != 3 || len(got) != 3 {
			t.Fatalf("acme: %v of %d", got, total)
		}
		if got, _ := r.searchHits(rep, rLocal, r.tokA, text("butt")); !slices.Equal(got, []string{"@acme/ui@1.0.0"}) {
			t.Errorf("a word of the description: %v", got)
		}
		if got, _ := r.searchHits(rep, rLocal, r.tokA, url.Values{"text": {"keywords:widgets"}}); !slices.Equal(got, []string{"@acme/ui@1.0.0"}) {
			t.Errorf("keywords:widgets: %v", got)
		}
		// The exact name ranks first.
		if got, _ := r.searchHits(rep, rAll, r.tokA, text("acme-cli")); len(got) == 0 || got[0] != "acme-cli@1.0.0" {
			t.Errorf("acme-cli through npm-all: %v", got)
		}
	})

	t.Run("scope: lists only the scope's packages", func(t *testing.T) {
		got, _ := r.searchHits(rep, rLocal, r.tokA, text("scope:acme"))
		slices.Sort(got)
		if !slices.Equal(got, []string{"@acme/icons@1.0.0", "@acme/ui@1.0.0"}) {
			t.Errorf("scope:acme: %v", got)
		}
		if got, total := r.searchHits(rep, rLocal, r.tokA, url.Values{"text": {"scope:acme"}, "size": {"1"}, "from": {"1"}}); len(got) != 1 || total != 2 {
			t.Errorf("the second page of one: %v of %d", got, total)
		}
	})

	t.Run("a caller without read on a member gets no hit from it", func(t *testing.T) {
		// carol reads npm-all but not npm-local, its first member.
		if got, total := r.searchHits(rep, rAll, r.tokC, text("acme")); len(got) != 0 || total != 0 {
			t.Errorf("carol: %v of %d", got, total)
		}
		if got, _ := r.searchHits(rep, rAll, r.tokA, text("acme")); len(got) != 3 {
			t.Errorf("alice: %v", got)
		}
	})

	t.Run("a virtual repository lists a name once, from the first member that has it", func(t *testing.T) {
		r.publishTo(rep, rLocal2, r.tokA, pkg{Name: "dup-widget", Version: "2.0.0"})
		r.publishTo(rep, rLocal, r.tokA, pkg{Name: "dup-widget", Version: "1.0.0"})
		if got, total := r.searchHits(rep, rTwo, r.tokA, text("dup-widget")); !slices.Equal(got, []string{"dup-widget@1.0.0"}) || total != 1 {
			t.Errorf("npm-two: %v of %d", got, total)
		}
	})

	t.Run("a remote lists what it stores and never asks the upstream", func(t *testing.T) {
		p := upstreamPackage(t, 2)
		if got, total := r.searchHits(rep, rRemote, r.tokA, text(p.Name)); len(got) != 0 || total != 0 {
			t.Fatalf("before the document was fetched: %v of %d", got, total)
		}
		if a := r.view(rep, rRemote, p.Name, r.tokA); a.Status != 200 {
			t.Fatalf("document: %d", a.Status)
		}
		want := p.Name + "@" + p.DistTags["latest"]
		if got, _ := r.searchHits(rep, rRemote, r.tokA, text(p.Name)); len(got) == 0 || got[0] != want {
			t.Errorf("after the document was fetched: %v, want %s first", got, want)
		}
		if got, _ := r.searchHits(rep, rAll, r.tokA, text(p.Name)); len(got) == 0 || got[0] != want {
			t.Errorf("through npm-all: %v, want %s first", got, want)
		}
		if n := r.upstreamSearches(); n != 0 {
			t.Errorf("the upstream saw %d search requests", n)
		}
	})
}
