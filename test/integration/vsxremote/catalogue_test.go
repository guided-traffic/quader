//go:build integration

package vsxremote

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/formats/vsx/vsxtest"
	"github.com/guided-traffic/quader/internal/jobs"
	"github.com/guided-traffic/quader/internal/mirror"
	"github.com/guided-traffic/quader/internal/packages/view"
	"github.com/guided-traffic/quader/test/integration/testenv"
	"github.com/guided-traffic/quader/test/stubkit"
	"github.com/guided-traffic/quader/test/vsxstub"
)

// The cases of R-VSX-017 and R-VSX-018 that only the stack shows, run in the installation of TestR_VSX_012_… (remote_test.go) before its
// last case: the connection test's stages registry and extension against the stub, the catalogue's search and lookup through the
// management API, and one mirror pass over two extensions, one named literally and one by a pattern the upstream's search expands. The
// repositories are written before the replica starts (catalogueRepos). The hints, the stages' verdicts, the search's pinning, the names'
// pages and the plan's choice are the unit tests' (internal/formats/vsx). Extensions of one script, a few hundred bytes each.

const (
	// catalogue is the stub's registry of these cases; empty one without redhat.vscode-yaml.
	catalogue = "catalogue"
	empty     = "empty"
	reposPath = "/api/v1/projects/" + project + "/repositories"
)

// The extensions of the registry catalogue.
var (
	yaml   = vsxtest.Spec{Namespace: "redhat", Name: "vscode-yaml", Version: "1.15.0"}
	one10  = vsxtest.Spec{Namespace: "acme", Name: "one", Version: "1.0.0"}
	one11  = vsxtest.Spec{Namespace: "acme", Name: "one", Version: "1.1.0"}
	one11L = vsxtest.Spec{Namespace: "acme", Name: "one", Version: "1.1.0", Platform: "linux-x64"}
	two    = vsxtest.Spec{Namespace: "acme", Name: "two", Version: "2.0.0"}
	three  = vsxtest.Spec{Namespace: "acme", Name: "three", Version: "0.3.0"}
	// stable and flagged are one extension's versions, the newer one on Open VSX's pre-release channel by its data, not by its number.
	stable  = vsxtest.Spec{Namespace: "beta", Name: "channel", Version: "1.4.0"}
	flagged = vsxtest.Spec{Namespace: "beta", Name: "channel", Version: "1.5.1", PreRelease: true}
)

// catalogueRepos writes the repositories of these cases: a remote that searches, and a mirror of acme.one and of acme.tw*, without a
// release age, whose first pass the test starts.
func catalogueRepos(e *env) {
	e.t.Helper()
	e.repo("vsx-search", e.run.URL(catalogue))
	e.repo("vsx-mirror", e.run.URL(catalogue), map[string]any{"minimumReleaseAge": 0})
	e.st.Exec(`UPDATE repositories SET config = jsonb_set(jsonb_set(config, '{remote,mode}', '"mirror"'), '{remote,mirror}',
		jsonb_build_object('concurrency', 1, 'include', jsonb_build_array('acme.one', 'acme.tw*'))) WHERE key = $1`, "vsx-mirror")
	e.st.Exec(`INSERT INTO mirror_state (repo_id, next_pass_at) SELECT id, now() + interval '1 hour' FROM repositories WHERE key = $1`, "vsx-mirror")
}

// stage is a stage of a connection test's result.
type stage struct {
	Name   string `json:"name"`
	State  string `json:"state"`
	Reason string `json:"reason"`
	Facts  []struct {
		Name  string `json:"name"`
		Value string `json:"value"`
	} `json:"facts"`
}

// fact is the value of a fact of the stage, "" without it.
func (s stage) fact(name string) string {
	for _, f := range s.Facts {
		if f.Name == name {
			return f.Value
		}
	}
	return ""
}

// connectionTest runs the unsaved connection test of a remote of a registry and returns its stages by name, read from the event done of
// its stream, which carries the whole result (R-UI-288).
func (e *env) connectionTest(reg string) map[string]stage {
	e.t.Helper()
	return e.connectionTestOf(map[string]any{"url": e.run.URL(reg)})
}

// connectionTestOf runs the unsaved connection test of a remote with these settings and returns its stages by name.
func (e *env) connectionTestOf(remote map[string]any) map[string]stage {
	e.t.Helper()
	b, err := json.Marshal(map[string]any{"format": "vsx", "remote": remote})
	if err != nil {
		e.t.Fatal(err)
	}
	a := e.st.Do(e.r, http.MethodPost, "/api/v1/projects/"+project+"/upstream-tests", e.admin, b, "Content-Type", "application/json")
	_, done, ok := strings.Cut(string(a.Body), "event: done\ndata: ")
	var res struct{ Stages []stage }
	if a.Status != http.StatusOK || !ok || json.Unmarshal([]byte(strings.SplitN(done, "\n", 2)[0]), &res) != nil {
		e.t.Fatalf("the connection test of %v: %d %.500s", remote, a.Status, a.Body)
	}
	out := map[string]stage{}
	for _, s := range res.Stages {
		out[s.Name] = s
	}
	return out
}

// catalogueCases are the subtests of R-VSX-017 and R-VSX-018 over the repositories of catalogueRepos.
func catalogueCases(t *testing.T, e *env) {
	for _, s := range []vsxtest.Spec{yaml, one10, one11, one11L, two, three, stable, flagged} {
		e.stub.Add(catalogue, vsxstub.Version{Spec: s, Key: &e.key, Published: published})
	}
	e.stub.Add(empty)

	t.Run("R-VSX-017 R-UI-288 the connection test reads the registry's version and one extension's document", func(t *testing.T) {
		e := e.at(t)
		got := e.connectionTest(catalogue)
		for _, name := range []string{"http", "format", "registry", "extension", "signingKey"} {
			if got[name].State != "passed" {
				t.Errorf("the stage %s: %+v, want passed", name, got[name])
			}
		}
		if s := got["registry"]; s.fact("registryVersion") != "0.29.0" || s.fact("extensionsListed") != "5" {
			t.Errorf("the stage registry names the version %q and %q extensions, want 0.29.0 and the stub's 5",
				s.fact("registryVersion"), s.fact("extensionsListed"))
		}
		if s := got["extension"]; s.fact("held") != "yes" || s.fact("latest") != yaml.Version || s.fact("extensionAsked") != "redhat.vscode-yaml" {
			t.Errorf("the stage extension: %+v, want redhat.vscode-yaml held at %s", s, yaml.Version)
		}
		if s := e.connectionTest(empty)["extension"]; s.State != "passed" || s.fact("held") != "no" {
			t.Errorf("the stage extension of a registry without the extension: %+v, want passed, not held", s)
		}
	})

	t.Run("R-VSX-018 R-CUR-023 the search reads the upstream's api/-/search, an exact ID first, and the lookup its versions", func(t *testing.T) {
		e := e.at(t)
		caps := e.st.Do(e.r, http.MethodGet, reposPath+"/vsx-search/upstream", e.admin, nil).JSON(t)
		if caps["search"] != "upstream" || caps["searchHint"] != "vsxSearch" {
			t.Errorf("the capabilities %v, want the upstream's search with the hint vsxSearch", caps)
		}
		search := func(q, cursor string) (names []string, next string) {
			p := reposPath + "/vsx-search/upstream/search?limit=2&q=" + url.QueryEscape(q)
			if cursor != "" {
				p += "&cursor=" + url.QueryEscape(cursor)
			}
			a := e.st.Do(e.r, http.MethodGet, p, e.admin, nil)
			if a.Status != http.StatusOK {
				t.Fatalf("search %q: %d %.300s", q, a.Status, a.Body)
			}
			body := a.JSON(t)
			hits, _ := body["hits"].([]any)
			for _, h := range hits {
				names = append(names, h.(map[string]any)["name"].(string))
			}
			next, _ = body["nextCursor"].(string)
			return names, next
		}
		first, _ := search("acme.two", "")
		if len(first) == 0 || first[0] != "acme.two" {
			t.Errorf("the search of acme.two answers %v first, want acme.two", first)
		}
		page1, cursor := search("acme", "")
		page2, _ := search("acme", cursor)
		if got := strings.Join(append(page1, page2...), ","); got != "acme.three,acme.two,acme.one" || cursor == "" {
			t.Errorf("the search of acme found %s over two pages (cursor %q), want the stub's three, newest first", got, cursor)
		}
		a := e.st.Do(e.r, http.MethodGet, reposPath+"/vsx-search/upstream/package?name=acme.one", e.admin, nil)
		body := a.JSON(t)
		versions, _ := body["versions"].([]any)
		if a.Status != http.StatusOK || len(versions) != 2 || versions[0].(map[string]any)["version"] != "1.1.0" {
			t.Errorf("the lookup of acme.one: %d %.400s, want 1.1.0 and 1.0.0", a.Status, a.Body)
		}
	})

	t.Run("R-VSX-018 a mirror pass stores the newest version of every platform of a literal ID and of a pattern's", func(t *testing.T) {
		e := e.at(t)
		id := e.repoID("vsx-mirror")
		e.st.Exec(`UPDATE mirror_state SET next_pass_at = now() - interval '1 second' WHERE repo_id = $1`, id)
		if _, err := e.r.App.Queue().EnqueueNow(context.Background(), jobs.EnqueueSpec{Kind: mirror.KindDispatch}); err != nil {
			t.Fatal(err)
		}
		testenv.WaitFor(t, "the pass to end", 60*time.Second, func() bool {
			n, err := e.st.TryNumber(`SELECT count(*) FROM mirror_state WHERE repo_id = $1 AND last_pass->>'outcome' IS NOT NULL`, id)
			return err == nil && n == 1
		})
		if o := e.st.Text(`SELECT last_pass->>'outcome' FROM mirror_state WHERE repo_id = $1`, id); o != mirror.OutcomeComplete {
			t.Errorf("the pass ended %q (%s), want complete", o, e.st.Text(`SELECT last_pass::text FROM mirror_state WHERE repo_id = $1`, id))
		}
		const want = "acme.one 1.1.0 linux-x64,acme.one 1.1.0 universal,acme.two 2.0.0 universal"
		if got := e.st.Text(`SELECT coalesce(string_agg(folded || ' ' || version || ' ' || platform, ',' ORDER BY folded, version, platform), '')
		                       FROM vsx_files WHERE repo_id = $1`, id); got != want {
			t.Errorf("the mirror stored %q, want %q", got, want)
		}
		if n := e.stub.Counts().Sum(func(en stubkit.Entry) bool {
			return en.Method == http.MethodGet && strings.HasPrefix(en.Path, "/"+catalogue+"/") && strings.HasSuffix(en.Path, ".vsix") &&
				(strings.Contains(en.Path, "/three/") || strings.Contains(en.Path, "/1.0.0/"))
		}); n != 0 {
			t.Errorf("the pass fetched %d .vsix files of another extension or an older version", n)
		}
	})

	t.Run("R-VSX-025 R-CUR-010 a version the upstream flags a pre-release is one in the lists and is left out of a download without pre-releases", func(t *testing.T) {
		e := e.at(t)
		for _, s := range []vsxtest.Spec{stable, flagged} {
			if a := e.get("vsx-search", s.VSIXPath(), e.admin); a.Status != http.StatusOK {
				t.Fatalf("the .vsix of %s: %d %.200s", s.Version, a.Status, a.Body)
			}
		}
		if got := e.st.Text(`SELECT string_agg(pv.version || ' ' || pv.prerelease, ',' ORDER BY pv.version) FROM package_versions pv
		                       JOIN packages p ON p.id = pv.package_id WHERE p.repo_id = $1 AND p.name = 'beta.channel'`, e.repoID("vsx-search")); got != "1.4.0 false,1.5.1 true" {
			t.Errorf("the stored versions %q, want 1.5.1 stored as a pre-release", got)
		}
		pkg := "/api/v1/packages/" + view.ID("vsx", "beta.channel")
		if p := e.st.Do(e.r, http.MethodGet, pkg, e.admin, nil).JSON(t); p["latestVersion"] != stable.Version {
			t.Errorf("the package's latestVersion %v, want the stable %s", p["latestVersion"], stable.Version)
		}
		listed := func(q string) map[string]any {
			a := e.st.Do(e.r, http.MethodGet, pkg+"/versions"+q, e.admin, nil)
			items, _ := a.JSON(t)["items"].([]any)
			out := map[string]any{}
			for _, it := range items {
				m := it.(map[string]any)
				out[m["version"].(string)] = m["prerelease"]
			}
			return out
		}
		if got := listed(""); got["1.5.1"] != true || got["1.4.0"] != false {
			t.Errorf("the list %v, want 1.5.1 a pre-release and 1.4.0 not", got)
		}
		if got := listed("?prerelease=false"); len(got) != 1 || got["1.4.0"] != false {
			t.Errorf("the stable versions %v, want 1.4.0 alone", got)
		}
		if v := e.st.Do(e.r, http.MethodGet, pkg+"/versions/1.5.1", e.admin, nil).JSON(t); v["prerelease"] != true {
			t.Errorf("the version's page %v, want a pre-release", v["prerelease"])
		}
		a := e.st.Do(e.r, http.MethodPost, reposPath+"/vsx-search/downloads/preview", e.admin,
			map[string]any{"level": "package", "name": "beta.channel", "maxVersions": 5, "maxBytes": 1 << 20, "includePrereleases": false})
		if out := a.JSON(t); a.Status != http.StatusOK || out["versions"] != float64(1) || out["prereleases"] != float64(1) {
			t.Errorf("the preview without pre-releases: %d %.400s, want 1.4.0 alone and 1.5.1 left out as a pre-release", a.Status, a.Body)
		}
	})
}
