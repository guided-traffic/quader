//go:build integration

package packages

import (
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/test/integration/testenv"
)

// guideSections returns the sections of a guide answer by id.
func guideSections(t testing.TB, a testenv.Answer) map[string]map[string]any {
	t.Helper()
	if a.Status != 200 {
		t.Fatalf("%d %s", a.Status, a.Body)
	}
	out := map[string]map[string]any{}
	for _, s := range a.JSON(t)["sections"].([]any) {
		m := s.(map[string]any)
		out[m["id"].(string)] = m
	}
	return out
}

// guideSnippets returns the snippets of a guide answer by id (R-API-070).
func guideSnippets(t testing.TB, a testenv.Answer) map[string]string {
	t.Helper()
	out := map[string]string{}
	for _, s := range a.JSON(t)["snippets"].([]any) {
		m := s.(map[string]any)
		out[m["id"].(string)] = m["content"].(string)
	}
	return out
}

// TestR_API_053_TheGuideThroughTheStack: the guide of a repository over the real chain
// shows the client setup's snippets for the same caller, follows the caller's rights, and
// names no token; the guide of a format answers every caller that may list the formats.
func TestR_API_053_TheGuideThroughTheStack(t *testing.T) {
	e := newEnv(t)
	shape := regexp.MustCompile(`qdr_(pat|sat|cit)_`)

	t.Run("the snippets are the client setup's with credentials=env", func(t *testing.T) {
		e := e.at(t)
		for _, client := range []string{"npm", "pnpm", "yarn", "yarn-classic"} {
			got := guideSnippets(t, e.get(e.tokA, "/api/v1/projects/it/repositories/npm-local/guide?client="+client))
			setup := snippets(t, e.setup(e.tokA, "npm-local", "client="+client+"&credentials=env"))
			if len(got) == 0 || len(got) != len(setup) {
				t.Fatalf("%s: guide %v, setup %v", client, got, setup)
			}
			for id, content := range got {
				if setup[id] != content {
					t.Errorf("%s %s: guide %q, setup %q", client, id, content, setup[id])
				}
			}
		}
	})
	t.Run("R-API-070 a caller who may deploy gets the target, one who may not gets no publishing", func(t *testing.T) {
		e := e.at(t)
		a := e.get(e.tokA, "/api/v1/projects/it/repositories/npm-local/guide?client=npm")
		if v := a.JSON(t); v["publishTarget"] != "it/npm-local" || v["credentials"] != "env" || v["registryUrl"] != "http://quader.test/api/npm/it/npm-local/" {
			t.Fatalf("%v", v)
		}
		b := e.get(e.tokB, "/api/v1/projects/it/repositories/npm-local/guide?client=npm")
		if b.JSON(t)["publishTarget"] != nil {
			t.Fatalf("%s", b.Body)
		}
		if g := guideSections(t, b); g["npm.publish"] != nil || g["npm.maintain"] != nil {
			t.Fatalf("%s", b.Body)
		}
	})
	t.Run("a caller who may not read the repository gets the 404 of a missing one", func(t *testing.T) {
		e := e.at(t)
		missing := e.get(e.tokD, "/api/v1/projects/it/repositories/npm-nowhere/guide?client=npm")
		hidden := e.get(e.tokD, "/api/v1/projects/it/repositories/npm-local/guide?client=npm")
		if missing.Status != 404 || hidden.Status != 404 || missing.Code(t) != hidden.Code(t) {
			t.Fatalf("missing %d %s, hidden %d %s", missing.Status, missing.Body, hidden.Status, hidden.Body)
		}
	})
	t.Run("the guide of a format answers every caller who may list the formats", func(t *testing.T) {
		e := e.at(t)
		for _, tok := range []string{e.tokA, e.tokD} {
			a := e.get(tok, "/api/v1/formats/npm/guide?class=virtual&client=yarn")
			g := guideSections(t, a)
			if v := a.JSON(t); v["repository"] != nil || v["registryUrl"] != "http://quader.test/api/npm/<project>/<repository>/" || g["npm.virtual.what"] == nil {
				t.Fatalf("%v", v)
			}
		}
		if a := e.get("", "/api/v1/formats/npm/guide?class=virtual&client=yarn"); a.Status != 401 {
			t.Fatalf("anonymous with anonymous access off: %d", a.Status)
		}
	})
	// Every format of the build is listed with the clients of its descriptor, a system-only one too (formats/clamav.md
	// R-CLAMAV-001: the list names it with systemOnly, and its guide serves the company's ClamAV installations). Which clients
	// each format names is TestR_API_053_EveryFormatNamesItsClients's (internal/formats/all, unit tier), so a new format
	// changes nothing here (Q-ARCH-701).
	t.Run("the formats list names the clients", func(t *testing.T) {
		e := e.at(t)
		want := map[string][]string{}
		for _, d := range formats.Descriptors() {
			for _, c := range d.Clients {
				want[string(d.ID)] = append(want[string(d.ID)], c.ID)
			}
		}
		listed := 0
		for _, f := range e.get(e.tokA, "/api/v1/formats").JSON(t)["formats"].([]any) {
			m := f.(map[string]any)
			var ids []string
			for _, c := range m["clients"].([]any) {
				ids = append(ids, c.(map[string]any)["id"].(string))
			}
			listed++
			if w := want[m["name"].(string)]; !slices.Equal(ids, w) {
				t.Errorf("%s: clients %v, its descriptor names %v", m["name"], ids, w)
			}
		}
		if listed != len(formats.Descriptors()) {
			t.Errorf("the list names %d formats, the build registers %d", listed, len(formats.Descriptors()))
		}
	})
	t.Run("no guide names a token", func(t *testing.T) {
		e := e.at(t)
		for _, tok := range []string{e.tokA, e.tokB, e.tokE} {
			for _, client := range []string{"npm", "pnpm", "yarn", "yarn-classic"} {
				for _, p := range []string{"/api/v1/projects/it/repositories/npm-local/guide?client=" + client, "/api/v1/formats/npm/guide?class=remote&client=" + client} {
					if a := e.get(tok, p); a.Status != 200 || shape.Match(a.Body) {
						t.Fatalf("%s: %d", p, a.Status)
					}
				}
			}
		}
	})
}

// TestR_API_053_TheGuideOnAnEndpointWithRules: on an endpoint with exposure rules the
// guide carries the endpoint note and the endpoint's own addresses.
func TestR_API_053_TheGuideOnAnEndpointWithRules(t *testing.T) {
	e := newEnv(t)
	e.st.Exec(`INSERT INTO endpoint_exposure_rule (id, endpoint, name, repo_id, packages, versions)
		SELECT gen_random_uuid(), 'partners', 'ui', id, '{"include":["@team-a/*"],"exclude":[]}', '{"include":[],"exclude":[],"range":">=1.4.0"}'
		  FROM repositories WHERE key = 'npm-local'`)
	endpoints := `{"partners":{"listen":"127.0.0.1:0","base_url":"https://partners.example.test","surface":["api","packages"]}}`
	r := e.st.Start(t, testenv.ReplicaOptions{Name: "web2", Endpoints: endpoints})
	a := e.st.DoAt(r.Addr("partners"), "partners.example.test", "GET", "/api/v1/projects/it/repositories/npm-local/guide?client=npm", e.tokBot, nil)
	g := guideSections(t, a)
	v := a.JSON(t)
	if v["exposureRules"] != true || v["registryUrl"] != "https://partners.example.test/api/npm/it/npm-local/" || g["npm.endpoint"] == nil {
		t.Fatalf("%v", v)
	}
	if html := g["npm.endpoint"]["html"].(string); !strings.Contains(html, "endpoint_read_only") {
		t.Fatalf("%s", html)
	}
	if g := guideSections(t, e.get(e.tokE, "/api/v1/projects/it/repositories/npm-local/guide?client=npm")); g["npm.endpoint"] != nil {
		t.Fatal("the default endpoint has no exposure rules and got the note")
	}
}
