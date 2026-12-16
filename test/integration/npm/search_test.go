//go:build integration

package npm

import (
	"context"
	"encoding/json"
	"maps"
	"net/url"
	"slices"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/audit"
	npmdata "github.com/guided-traffic/quader/internal/formatdata/npm"
	"github.com/guided-traffic/quader/internal/meta/postgres"
	"github.com/guided-traffic/quader/test/integration/testenv"
	"github.com/guided-traffic/quader/test/npmstub"
	"github.com/guided-traffic/quader/test/npmstub/corpus"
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
		r := r.at(t)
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
		r := r.at(t)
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
		r := r.at(t)
		// carol reads npm-all but not npm-local, its first member.
		if got, total := r.searchHits(rep, rAll, r.tokC, text("acme")); len(got) != 0 || total != 0 {
			t.Errorf("carol: %v of %d", got, total)
		}
		if got, _ := r.searchHits(rep, rAll, r.tokA, text("acme")); len(got) != 3 {
			t.Errorf("alice: %v", got)
		}
	})

	t.Run("a virtual repository lists a name once, from the first member that has it", func(t *testing.T) {
		r := r.at(t)
		r.publishTo(rep, rLocal2, r.tokA, pkg{Name: "dup-widget", Version: "2.0.0"})
		r.publishTo(rep, rLocal, r.tokA, pkg{Name: "dup-widget", Version: "1.0.0"})
		if got, total := r.searchHits(rep, rTwo, r.tokA, text("dup-widget")); !slices.Equal(got, []string{"dup-widget@1.0.0"}) || total != 1 {
			t.Errorf("npm-two: %v of %d", got, total)
		}
	})

	t.Run("a remote lists what it stores and never asks the upstream", func(t *testing.T) {
		r := r.at(t)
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

	t.Run("a package whose latest a rule hides is found by the newest version the caller may see", func(t *testing.T) {
		r := r.at(t)
		// Q-NPM-114: a block of the version latest names moves the hit to the version below it, as the rule moves latest in the
		// package's document (R-NPM-016); the package is not left out.
		p := hiddenLatestPackage(t, upstreamPackage(t, 2).Name)
		latest, below := p.Versions[len(p.Versions)-1].Version, p.Versions[len(p.Versions)-2].Version
		if a := r.view(rep, rRemote, p.Name, r.tokA); a.Status != 200 {
			t.Fatalf("document: %d", a.Status)
		}
		if got, _ := r.searchHits(rep, rRemote, r.tokA, text(p.Name)); len(got) == 0 || got[0] != p.Name+"@"+latest {
			t.Fatalf("before the rule: %v, want %s@%s first", got, p.Name, latest)
		}
		r.st.MustPutDeliveryRule(rep, r.opsPAT, rRemote, testenv.VersionRule(p.Name, latest, "block"))
		r.st.WaitDelivered(t, rep, r.opsPAT, rRemote, p.Name, latest, false)
		for _, repo := range []string{rRemote, rAll} {
			if got, _ := r.searchHits(rep, repo, r.tokA, text(p.Name)); len(got) == 0 || got[0] != p.Name+"@"+below {
				t.Errorf("%s after the block of %s: %v, want %s@%s first", repo, latest, got, p.Name, below)
			}
		}
	})
	t.Run("the visible candidates of a local package are its live versions with their own text", func(t *testing.T) {
		r := r.at(t)
		// Q-NPM-114: the read newestSeen makes of a local member, against PostgreSQL (the twin of the unit tests holds no SQL).
		r.publishTo(rep, rLocal, r.tokA, pkg{Name: "@acme/ui", Version: "1.1.0", Manifest: described("Tables and grids")})
		db, err := postgres.Open(context.Background(), r.st.DatabaseConfig(), "search-test", "web", testenv.Quiet())
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(db.Close)
		st, err := npmdata.New(npmdata.Options{DB: db, Recorder: audit.Nop{}})
		if err != nil {
			t.Fatal(err)
		}
		repoID := r.st.Number(`SELECT id FROM repositories WHERE key = $1`, rLocal)
		vs, err := st.SearchVersions(context.Background(), repoID, false, []string{"@acme/ui", "acme-cli"})
		if err != nil {
			t.Fatal(err)
		}
		got := map[string]string{}
		for _, v := range vs {
			got[v.Name+"@"+v.Version] = v.Description
			if v.Date.IsZero() || v.Publisher == "" {
				t.Errorf("%s@%s without its time or publisher: %+v", v.Name, v.Version, v)
			}
		}
		want := map[string]string{"@acme/ui@1.0.0": "Buttons and forms", "@acme/ui@1.1.0": "Tables and grids", "acme-cli@1.0.0": ""}
		if !maps.Equal(got, want) {
			t.Errorf("the versions %v, want %v", got, want)
		}
	})
	t.Run("a word the database's parser splits is found by itself and by a prefix, and only its last part is a prefix", func(t *testing.T) {
		r := r.at(t)
		// Q-NPM-115: the vector holds 00e3f8 as 00e3 and f8 (a number in scientific notation, then a word), so the question goes through
		// the same parser. The words of CI's run 49484564083, through the virtual repository. Q-NPM-124: the parts of a question's word
		// are a phrase whose last part alone is a prefix, so 1e5x (1e5 and x) finds 1e5xylo and not 1e55 xylophone.
		r.publishTo(rep, rLocal, r.tokA, pkg{Name: "e2e-npm12-00e3f8-plain"})
		r.publishTo(rep, rLocal, r.tokA, pkg{Name: "e2e-npm12-1e5xylo"})
		r.publishTo(rep, rLocal, r.tokA, pkg{Name: "e2e-npm12-1e55-xylophone"})
		for q, want := range map[string]string{
			"npm12-00e3f8": "e2e-npm12-00e3f8-plain@1.0.0", "00e3f8": "e2e-npm12-00e3f8-plain@1.0.0",
			"00e3f": "e2e-npm12-00e3f8-plain@1.0.0", "00e3": "e2e-npm12-00e3f8-plain@1.0.0", "00e": "e2e-npm12-00e3f8-plain@1.0.0",
			"npm12 00e3f8 plain": "e2e-npm12-00e3f8-plain@1.0.0", "1e5x": "e2e-npm12-1e5xylo@1.0.0",
		} {
			if got, _ := r.searchHits(rep, rAll, r.tokA, text(q)); !slices.Equal(got, []string{want}) {
				t.Errorf("%q through %s: %v, want %s", q, rAll, got, want)
			}
		}
	})
}

// hiddenLatestPackage is an unscoped package of the corpus other than skip whose latest tag names its highest version and whose two
// highest versions are no pre-release, so a block of latest moves it to the version below.
func hiddenLatestPackage(t *testing.T, skip string) *corpus.Package {
	t.Helper()
	for _, p := range corpus.Default().Packages {
		n := len(p.Versions)
		if p.Name == skip || strings.HasPrefix(p.Name, "@") || n < 3 || n >= 30 || p.DistTags["latest"] != p.Versions[n-1].Version {
			continue
		}
		if !strings.Contains(p.Versions[n-1].Version, "-") && !strings.Contains(p.Versions[n-2].Version, "-") {
			return p
		}
	}
	t.Fatal("the corpus has no such package")
	return nil
}
