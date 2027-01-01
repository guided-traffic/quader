//go:build integration

package conanlocal

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/auth/scope"
	"github.com/guided-traffic/quader/internal/formats/conan/conantest"
	"github.com/guided-traffic/quader/internal/packages/view"
	"github.com/guided-traffic/quader/test/integration/testenv"
)

// onCustomers sends a GET to the endpoint customers as conan does, with the token as Bearer.
func (e *env) onCustomers(token, p string, hdr ...string) testenv.Answer {
	e.t.Helper()
	req, err := http.NewRequestWithContext(context.Background(), http.MethodGet, "http://"+e.r.Addr("customers")+base+p, nil)
	if err != nil {
		e.t.Fatal(err)
	}
	req.Host = customersHost
	req.Header.Set("Authorization", "Bearer "+token)
	for i := 0; i+1 < len(hdr); i += 2 {
		req.Header.Set(hdr[i], hdr[i+1])
	}
	res, err := (&http.Client{Timeout: 10 * time.Second}).Do(req)
	if err != nil {
		e.t.Fatal(err)
	}
	defer res.Body.Close()
	b, _ := io.ReadAll(res.Body)
	return testenv.Answer{Status: res.StatusCode, Header: res.Header, Body: b}
}

// zipRecipe is a recipe that requires a range of acme-range, with a description and a topic the search finds.
const zipRecipe = `from conan import ConanFile


class ZipConan(ConanFile):
    name = "acme-zip"
    version = "1.0.0"
    description = "Compression for the roadrunner tests."
    topics = ("roadrunner",)
    deprecated = "acme-zip-ng"
    requires = "acme-range/[>=1.0 <2]"
    exports_sources = "include/*"
`

// TestR_CONAN_027_To_R_CONAN_028_TheFactsOfARecipeAndAnEndpoint: a version's page reads its newest recipe's facts, its dependencies and
// its deprecation, the search finds it by its description and its topic, a version it requires lists it as a dependent, and its downloads
// are those of the conanfile.py of every recipe revision (R-CONAN-027, R-API-079, Q-ARCH-1407). The endpoint customers lists acme-range
// under a rule of the range >=1.1 with only 1.1.0 in the search, and answers 404 for 1.0.0's latest (R-CONAN-028). Recipes of a few
// hundred bytes built in the test.
func TestR_CONAN_027_To_R_CONAN_028_TheFactsOfARecipeAndAnEndpoint(t *testing.T) {
	e := newEnv(t)
	old, newer := conantest.Recipe("acme-range/1.0.0", "one"), conantest.Recipe("acme-range/1.1.0", "one")
	zip := conantest.RecipeOf("acme-zip/1.0.0", zipRecipe, "one")
	zip2 := conantest.RecipeOf("acme-zip/1.0.0", zipRecipe, "two")
	for _, r := range []conantest.Revision{old, newer, zip, zip2} {
		e.upload(r)
	}
	// A binary of the newer revision whose upload stopped before its manifest: the version's page names it as unfinished (R-CONAN-026).
	unfinished := conantest.Binary(zip2, "Linux", "zip")
	for _, f := range unfinished.Without("conanmanifest.txt").Files {
		if a := e.put(e.alice, unfinished, f); a.Status != http.StatusCreated {
			t.Fatalf("the unfinished binary's %s: %d %s", f.Name, a.Status, a.Body)
		}
	}

	t.Run("R_CONAN_027_TheVersionsPageTheSearchAndTheDependentsReadTheRecipe", func(t *testing.T) {
		c := e.at(t)
		zipID, rangeID := view.ID("conan", "acme-zip"), view.ID("conan", "acme-range")
		v := c.st.Do(c.r, http.MethodGet, "/api/v1/packages/"+zipID+"/versions/1.0.0", c.alice, nil)
		for _, want := range []string{
			`"kind":"conan-recipe"`, `"keywords":["roadrunner"]`, `"alternatePackage":{"name":"acme-zip-ng"}`,
			`"name":"acme-range","range":"[\u003e=1.0 \u003c2]"`, `"count":2`, // JSON as Go writes it, "<" and ">" escaped
			// The two recipe revisions, the newer first, and the binary whose upload has not finished (R-CONAN-014, R-CONAN-026).
			`"revisions":[{"revision":"` + zip2.RRev + `"`, `{"revision":"` + zip.RRev + `"`,
			`"pending":[{"revision":"` + zip2.RRev + `","packageId":"` + unfinished.PkgID + `"`,
		} {
			if v.Status != http.StatusOK || !strings.Contains(string(v.Body), want) {
				t.Fatalf("acme-zip 1.0.0 lacks %s: %d %s", want, v.Status, v.Body)
			}
		}
		if p := c.st.Do(c.r, http.MethodGet, "/api/v1/packages/"+zipID, c.alice, nil); p.Status != http.StatusOK ||
			!strings.Contains(string(p.Body), `"description":"Compression for the roadrunner tests."`) {
			t.Fatalf("the package acme-zip: %d %s", p.Status, p.Body)
		}
		for _, q := range []string{"q=roadrunner+tests", "keyword=roadrunner", "deprecated=true"} {
			l := c.st.Do(c.r, http.MethodGet, "/api/v1/packages?format=conan&"+q, c.alice, nil)
			if l.Status != http.StatusOK || !strings.Contains(string(l.Body), `"name":"acme-zip"`) || strings.Contains(string(l.Body), `"name":"acme-range"`) {
				t.Errorf("the search %s: %d %s", q, l.Status, l.Body)
			}
		}
		d := c.st.Do(c.r, http.MethodGet, "/api/v1/packages/"+rangeID+"/versions/1.1.0/dependents", c.alice, nil)
		if d.Status != http.StatusOK || !strings.Contains(string(d.Body), `"name":"acme-zip"`) || !strings.Contains(string(d.Body), `"holds":"yes"`) {
			t.Errorf("the dependents of acme-range 1.1.0: %d %s", d.Status, d.Body)
		}
		// Two downloads of the first revision's recipe, one of the second's and one of its manifest: the version counts the three of
		// conanfile.py, whatever revision a client installed.
		c.st.Exec(`INSERT INTO item_download_stats (item_id, downloads, last_download_at)
			SELECT i.id, CASE WHEN i.path = $1 THEN 2 ELSE 1 END, now() FROM items i
			 WHERE i.path IN ($1, $2, $3) AND i.trashed_at IS NULL`,
			zip.Stored("conanfile.py"), zip2.Stored("conanfile.py"), zip2.Stored("conanmanifest.txt"))
		var got struct {
			Downloads int64 `json:"downloadCount"`
		}
		v = c.st.Do(c.r, http.MethodGet, "/api/v1/packages/"+zipID+"/versions/1.0.0", c.alice, nil)
		if err := json.Unmarshal(v.Body, &got); err != nil || got.Downloads != 3 {
			t.Errorf("the downloads of acme-zip 1.0.0: %d (%v), want 3", got.Downloads, err)
		}
	})

	t.Run("R_CONAN_027_TheFolderOfARevisionAndOfAPackageCarryWhatNamesThem", func(t *testing.T) {
		c := e.at(t)
		type entry struct {
			Path      string     `json:"path"`
			Label     string     `json:"label"`
			RevisedAt *time.Time `json:"revisedAt"`
		}
		read := func(what, path, query string, out any) {
			t.Helper()
			a := c.st.Do(c.r, http.MethodGet, "/api/v1/projects/"+project+"/repositories/"+repo+"/"+what+"?path="+path+query, c.alice, nil)
			if a.Status != http.StatusOK {
				t.Fatalf("%s of %s: %d %s", what, path, a.Status, a.Body)
			}
			if err := json.Unmarshal(a.Body, out); err != nil {
				t.Fatal(err)
			}
		}
		children := func(path string) map[string]entry {
			t.Helper()
			var l struct {
				Items []entry `json:"items"`
			}
			read("children", path, "&folders=true", &l)
			out := map[string]entry{}
			for _, e := range l.Items {
				out[e.Path] = e
			}
			return out
		}
		linux, windows := conantest.Binary(zip, "Linux", "zip"), conantest.Binary(zip, "Windows", "zip")
		c.upload(linux)
		c.upload(windows)
		root := "acme-zip/1.0.0/_/_"
		revs := children(root)
		first, second := revs[zip.RRev].RevisedAt, revs[zip2.RRev].RevisedAt
		if len(revs) != 2 || first == nil || second == nil || !first.Before(*second) || revs[zip.RRev].Label != "" {
			t.Fatalf("the recipe revisions = %+v", revs)
		}
		pkgs := children(root + "/" + zip.RRev + "/package")
		if l, w := pkgs[linux.PkgID], pkgs[windows.PkgID]; len(pkgs) != 2 || l.RevisedAt == nil || !strings.HasPrefix(l.Label, "Linux") || !strings.HasPrefix(w.Label, "Windows") {
			t.Fatalf("the packages = %+v", pkgs)
		}
		// The binary without its manifest holds no finished revision: neither its folder nor its package revision's says more than its name.
		if p := children(root + "/" + zip2.RRev + "/package")[unfinished.PkgID]; p.Path == "" || p.Label != "" || p.RevisedAt != nil {
			t.Errorf("the unfinished package = %+v", p)
		}
		var it struct {
			PathNames []entry `json:"pathNames"`
		}
		file := linux.Stored("conan_package.tgz")
		read("items", file, "", &it)
		dir := strings.TrimSuffix(file, "/conan_package.tgz")
		want := []string{root + "/" + zip.RRev, strings.TrimSuffix(dir, "/"+linux.PRev), dir}
		if len(it.PathNames) != 3 || it.PathNames[0].Path != want[0] || !it.PathNames[0].RevisedAt.Equal(*first) || it.PathNames[1].Path != want[1] ||
			it.PathNames[1].Label != pkgs[linux.PkgID].Label || it.PathNames[2].Path != want[2] || it.PathNames[2].RevisedAt == nil {
			t.Errorf("the names on the path of %s = %+v", file, it.PathNames)
		}
	})

	t.Run("R_CONAN_028_AnEndpointListsOnlyTheVersionsItsRangeAdmits", func(t *testing.T) {
		c := e.at(t)
		acme := c.st.ServiceAccount("customer-acme")
		c.st.Policy("conan-customer", []string{"read"}, []string{repo}, acme)
		tok := c.st.Token(acme, scope.Scope{Inherit: true, Endpoints: []string{"customers"}})
		rule := fmt.Sprintf(`{"name":"range-1-1","repository":%q,"packages":{"include":["acme-range"],"exclude":[]},`+
			`"versions":{"include":[],"exclude":[],"range":">=1.1"},"prereleases":false}`, project+"/"+repo)
		a := c.st.Do(c.r, http.MethodPost, "/api/v1/endpoints/customers/exposure-rules", c.admin, rule)
		if a.Status != http.StatusCreated {
			t.Fatalf("create the rule: %d %s", a.Status, a.Body)
		}
		epoch := a.Header.Get("Quader-Authz-Epoch")
		customers := func(p string) testenv.Answer {
			t.Helper()
			return c.onCustomers(tok, p, "Quader-Authz-Min-Epoch", epoch)
		}
		if a := customers("v2/conans/search?q=acme-*"); a.Status != http.StatusOK || string(a.Body) != `{"results":["acme-range/1.1.0"]}` {
			t.Errorf("the search on customers: %d %s, want acme-range/1.1.0 alone", a.Status, a.Body)
		}
		if a := customers("v2/conans/acme-range/1.0.0/_/_/latest"); a.Status != http.StatusNotFound {
			t.Errorf("the latest of 1.0.0 on customers: %d %s, want 404", a.Status, a.Body)
		}
		if a := customers("v2/conans/acme-range/1.1.0/_/_/latest"); a.Status != http.StatusOK {
			t.Errorf("the latest of 1.1.0 on customers: %d %s, want 200", a.Status, a.Body)
		}
		if a := customers(old.Path("conanfile.py")); a.Status != http.StatusNotFound {
			t.Errorf("a file of 1.0.0 on customers: %d, want 404", a.Status)
		}
		if a := c.get(c.carol, "v2/conans/acme-range/1.0.0/_/_/latest"); a.Status != http.StatusOK {
			t.Errorf("the default endpoint's latest of 1.0.0: %d %s", a.Status, a.Body)
		}
	})
}
