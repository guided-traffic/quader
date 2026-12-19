//go:build integration

package composerlocal

import (
	"fmt"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/auth/scope"
	"github.com/guided-traffic/quader/internal/formats/composer/composertest"
	"github.com/guided-traffic/quader/internal/packages/view"
	"github.com/guided-traffic/quader/test/integration/testenv"
)

// TestR_COMPOSER_025_To_R_COMPOSER_027_TheViewTheDependentsAndAnEndpoint: the version's page reads its entry (the dependencies with the
// platform packages marked, the PHP it needs) and the README out of the stored archive, which a reader of the wiki gets (R-COMPOSER-025);
// the search finds the package by its description; a package that requires another is its dependent, the range judged by composer's
// rule (R-COMPOSER-026); an endpoint whose rule admits >=1.1 lists 1.1.0 and not 1.0.0 and answers 404 for 1.0.0's archive, while the
// default endpoint lists both (R-COMPOSER-027). One installation, about a dozen requests with archives of 300 to 500 bytes.
func TestR_COMPOSER_025_To_R_COMPOSER_027_TheViewTheDependentsAndAnEndpoint(t *testing.T) {
	e := newEnv(t)
	core := composertest.Spec{
		Name: "acme/core", Description: "Parts for coyotes", Readme: "# Acme core\n\nParts for coyotes.\n",
		Members: []composertest.Member{{Key: "require", Value: `{"php": ">=8.1", "ext-json": "*"}`}},
	}
	app := composertest.Spec{
		Name: "acme/app", Description: "Catches roadrunners",
		Members: []composertest.Member{{Key: "require", Value: `{"php": "^8.2", "acme/core": "^1.0"}`}},
	}
	for _, u := range []struct {
		s composertest.Spec
		v string
	}{{core, "1.0.0"}, {core, "1.1.0"}, {app, "2.0.0"}} {
		status(t, e.put(e.tokA, composertest.Path(u.s.Name, u.v), composertest.Archive(u.s)), http.StatusCreated, "")
	}
	coreID := view.ID("composer", "acme/core")

	t.Run("R_COMPOSER_025_TheVersionsPageReadsItsEntryAndItsReadme", func(t *testing.T) {
		e := e.at(t)
		v := e.st.Do(e.r, http.MethodGet, "/api/v1/packages/"+coreID+"/versions/1.1.0", e.tokC, nil)
		body := string(v.Body)
		if v.Status != http.StatusOK || !strings.Contains(body, `"kind":"composer-package"`) || !strings.Contains(body, `"php":"\u003e=8.1"`) ||
			!strings.Contains(body, `{"name":"ext-json","constraint":"*","kind":"require","platform":true}`) ||
			!strings.Contains(body, `"hasReadme":true`) {
			t.Fatalf("version 1.1.0: %d %s", v.Status, v.Body)
		}
		r := e.st.Do(e.r, http.MethodGet, "/api/v1/packages/"+coreID+"/versions/1.1.0/readme", e.tokC, nil)
		if r.Status != http.StatusOK || !strings.Contains(string(r.Body), "Parts for coyotes.") {
			t.Fatalf("the README of 1.1.0: %d %s", r.Status, r.Body)
		}
		l := e.st.Do(e.r, http.MethodGet, "/api/v1/packages?format=composer&q=parts+for+coyotes", e.tokC, nil)
		if l.Status != http.StatusOK || !strings.Contains(string(l.Body), `"name":"acme/core"`) || strings.Contains(string(l.Body), `"name":"acme/app"`) {
			t.Errorf("the search by description: %d %s", l.Status, l.Body)
		}
	})

	t.Run("R_COMPOSER_026_APackageThatRequiresAVersionIsItsDependent", func(t *testing.T) {
		e := e.at(t)
		d := e.st.Do(e.r, http.MethodGet, "/api/v1/packages/"+coreID+"/versions/1.1.0/dependents", e.tokC, nil)
		if d.Status != http.StatusOK || !strings.Contains(string(d.Body), `"name":"acme/app"`) ||
			!strings.Contains(string(d.Body), `"version":"2.0.0"`) || !strings.Contains(string(d.Body), `"holds":"yes"`) {
			t.Fatalf("the dependents of acme/core 1.1.0: %d %s", d.Status, d.Body)
		}
	})

	t.Run("R_COMPOSER_027_AnEndpointServesOnlyTheVersionsItsRuleAdmits", func(t *testing.T) {
		e := e.at(t)
		acme := e.st.ServiceAccount("customer-acme")
		e.st.Policy("composer-customer", []string{"read"}, []string{repo}, acme)
		tok := e.st.Token(acme, scope.Scope{Inherit: true, Endpoints: []string{"customers"}})
		rule := fmt.Sprintf(`{"name":"core-1-1","repository":%q,"packages":{"include":["acme/core"],"exclude":[]},`+
			`"versions":{"include":[],"exclude":[],"range":">=1.1"},"prereleases":false}`, project+"/"+repo)
		a := e.st.Do(e.r, http.MethodPost, "/api/v1/endpoints/customers/exposure-rules", e.admin, rule)
		if a.Status != http.StatusCreated {
			t.Fatalf("create the rule: %d %s", a.Status, a.Body)
		}
		epoch := a.Header.Get("Quader-Authz-Epoch")
		customers := func(p string) testenv.Answer {
			t.Helper()
			return e.customers(tok, base+p, "Quader-Authz-Min-Epoch", epoch)
		}
		if vs, _ := document(t, customers("p2/acme/core.json"), "acme/core"); !slices.Equal(vs, []string{"1.1.0"}) {
			t.Fatalf("the document on customers lists %v, want 1.1.0 alone", vs)
		}
		status(t, customers("acme/core/1.0.0.zip"), http.StatusNotFound, "")
		status(t, customers("acme/core/1.1.0.zip"), http.StatusOK, "")
		status(t, customers("p2/acme/app.json"), http.StatusNotFound, "")
		if vs, _ := document(t, e.get(e.tokC, "p2/acme/core.json"), "acme/core"); len(vs) != 2 {
			t.Fatalf("the default endpoint lists %v, want both", vs)
		}
	})
}
