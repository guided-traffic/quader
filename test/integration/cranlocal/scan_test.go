//go:build integration

package cranlocal

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/auth/scope"
	"github.com/guided-traffic/quader/internal/formats/cran/crantest"
	"github.com/guided-traffic/quader/internal/packages/view"
	"github.com/guided-traffic/quader/test/integration/testenv"
	"github.com/guided-traffic/quader/test/osvstub"
)

// The second replica of the scanning's test: it starts after the seed, so that it reads the repository's configuration, the advisory
// data's state and the principals fresh, and serves the endpoint customers, which exposes a part of the private repository (R-EP-018).
const (
	customersHost     = "cran.acme.test"
	customersEndpoint = `{"customers":{"listen":"127.0.0.1:0","base_url":"https://` + customersHost + `","surface":["packages"]}}`
)

// onCustomers sends a GET to the endpoint customers of the replica r as R does, with the token as Basic credentials of any user, after the
// rules of the authorization epoch given.
func (e *env) onCustomers(r *testenv.Replica, token, epoch, p string) testenv.Answer {
	e.t.Helper()
	req, err := http.NewRequestWithContext(context.Background(), http.MethodGet, "http://"+r.Addr("customers")+base+p, nil)
	if err != nil {
		e.t.Fatal(err)
	}
	req.Host = customersHost
	req.SetBasicAuth("anyone", token)
	req.Header.Set("Quader-Authz-Min-Epoch", epoch)
	res, err := (&http.Client{Timeout: 10 * time.Second}).Do(req)
	if err != nil {
		e.t.Fatal(err)
	}
	defer res.Body.Close()
	b, _ := io.ReadAll(res.Body)
	return testenv.Answer{Status: res.StatusCode, Header: res.Header, Body: b}
}

// cranFindings lists the advisories of the findings of a version of the private repository, in order.
func (e *env) cranFindings(name, version string) string {
	e.t.Helper()
	return e.st.Text(`SELECT COALESCE(string_agg(f.advisory_id, ',' ORDER BY f.advisory_id), '') FROM vuln_finding f
		JOIN repositories r ON r.id = f.repo_id WHERE r.key = $1 AND f.ecosystem = 'CRAN' AND f.package_name = $2 AND f.version = $3`,
		repo, name, version)
}

// TestR_CRAN_025_R_CRAN_026_AdvisoriesFactsDependenciesAndAnEndpoint: the scanning's test source's copy of RSEC-2023-0 (test/osvstub),
// seeded into PostgreSQL with the ecosystem CRAN complete, and a private repository that declares public advisories to apply to its names
// (R-VULN-010). The commit of readxl 1.0.0 finds the advisory and 1.1.0's does not (R-CRAN-025). A version's page reads its DESCRIPTION's
// facts and its dependencies by kind, the search finds a version by its Title, and readxl lists acmeplot, which imports readxl
// (>= 1.1.0), as its user: in range for 1.1.0, out of it for 1.0.0 (R-API-086). The endpoint customers, under a rule of the range < 2.0
// on readxl alone, lists 1.1.0 as readxl's entry and not 2.0.0, answers 404 for 2.0.0's file and for 1.1.0 below Archive/, where the
// default endpoint, whose newest is 2.0.0, serves it (R-CRAN-026). Four source packages of about 500 bytes, bodies below 2 KB.
func TestR_CRAN_025_R_CRAN_026_AdvisoriesFactsDependenciesAndAnEndpoint(t *testing.T) {
	e := newEnv(t)
	ops, acme := e.st.User("ops"), e.st.ServiceAccount("customer-acme")
	e.st.Bind("admin", ops)
	admin := e.st.Token(ops, scope.Scope{Inherit: true, Admin: true})
	e.st.Policy("cran-customer", []string{"read"}, []string{repo}, acme)
	customer := e.st.Token(acme, scope.Scope{Inherit: true, Endpoints: []string{"customers"}})
	e.st.Exec(`UPDATE repositories SET config = config || '{"vulnerabilities":{"matchPublicAdvisories":"always"}}'::jsonb WHERE key = $1`, repo)
	e.st.Exec(`INSERT INTO vuln_advisory (ecosystem, id, canonical_id, modified, published, withdrawn, kind, aliases, summary, severity, severity_source, record_sha256)
		VALUES ('CRAN', $1, $1, '2025-05-19 19:43:47+00', '2023-07-13 02:22:58+00', NULL, 'vulnerability', '{}',
		        'Out-of-bounds write and stack based buffer overflow vulnerabilities', 'high', 'advisory', '\x00')`, osvstub.IDCRAN)
	e.st.Exec(`INSERT INTO vuln_affected (ecosystem, advisory_id, ord, name, ranges, versions, every_version)
		VALUES ('CRAN', $1, 0, $2, '[{"type":"ECOSYSTEM","events":[{"introduced":"0.1.0"},{"fixed":"1.1.0"}]}]'::jsonb,
		        '{0.1.0,0.1.1,1.0.0}', false)`, osvstub.IDCRAN, osvstub.CRANVuln)
	e.st.Exec(`INSERT INTO vuln_source_state (source, ecosystem, state, data_epoch, synced_at) VALUES ('osv', 'CRAN', 'complete', 1, now())
		ON CONFLICT (source, ecosystem) DO UPDATE SET state = 'complete', data_epoch = 1, synced_at = now()`)
	e.r = e.st.Start(t, testenv.ReplicaOptions{Name: "web-2", Role: "all", Endpoints: customersEndpoint})

	plot := crantest.Spec{Name: "acmeplot", Version: "1.0.0", Fields: "Depends: R (>= 4.1), stats\nImports: readxl (>= 1.1.0)\n"}
	for _, s := range []crantest.Spec{
		crantest.Source(osvstub.CRANVuln, "1.0.0"), crantest.Source(osvstub.CRANVuln, "1.1.0"), crantest.Source(osvstub.CRANVuln, "2.0.0"), plot,
	} {
		p := "src/contrib/" + crantest.SourceFile(s)
		uploaded(t, e.put(e.alice, p, crantest.Build(s)), s.Name+" "+s.Version+" is in "+repo+" at "+p+".")
	}

	t.Run("R_CRAN_025_ReadxlBeforeItsFixIsAffected", func(t *testing.T) {
		c := e.at(t)
		if got := c.cranFindings(osvstub.CRANVuln, "1.0.0"); got != osvstub.IDCRAN {
			t.Errorf("the findings of readxl 1.0.0: %q, want %s", got, osvstub.IDCRAN)
		}
		for _, v := range []string{"1.1.0", "2.0.0"} {
			if got := c.cranFindings(osvstub.CRANVuln, v); got != "" {
				t.Errorf("the findings of readxl %s: %q, want none", v, got)
			}
		}
	})

	t.Run("R_CRAN_025_TheVersionsPageTheSearchAndTheDependents", func(t *testing.T) {
		c := e.at(t)
		v := c.st.Do(c.r, http.MethodGet, "/api/v1/packages/"+view.ID("cran", "acmeplot")+"/versions/1.0.0", c.alice, nil)
		for _, want := range []string{
			`"title":"Says Hello"`, `"licenses":["MIT"]`, `"kind":"cran-package"`, `"maintainer":"Ada Example \u003cada@example.com\u003e"`,
			`"r":"\u003e= 4.1"`, `{"kind":"Depends","name":"stats","base":true}`,
			`{"kind":"Imports","name":"readxl","constraint":"\u003e= 1.1.0"}`, `"path":"src/contrib/acmeplot_1.0.0.tar.gz"`,
		} {
			if v.Status != http.StatusOK || !strings.Contains(string(v.Body), want) {
				t.Fatalf("version 1.0.0 of acmeplot lacks %s: %d %s", want, v.Status, v.Body)
			}
		}
		l := c.st.Do(c.r, http.MethodGet, "/api/v1/packages?format=cran&q=says+hello", c.alice, nil)
		if l.Status != http.StatusOK || !strings.Contains(string(l.Body), `"name":"acmeplot"`) {
			t.Errorf("the search by the Title: %d %s", l.Status, l.Body)
		}
		for v, holds := range map[string]string{"1.1.0": "yes", "1.0.0": "no"} {
			d := c.st.Do(c.r, http.MethodGet, "/api/v1/packages/"+view.ID("cran", osvstub.CRANVuln)+"/versions/"+v+"/dependents", c.alice, nil)
			if d.Status != http.StatusOK || !strings.Contains(string(d.Body), `"name":"acmeplot"`) ||
				!strings.Contains(string(d.Body), `"holds":"`+holds+`"`) {
				t.Errorf("the dependents of readxl %s: %d %s, want acmeplot holding %s", v, d.Status, d.Body, holds)
			}
		}
	})

	t.Run("R_CRAN_026_AnEndpointListsOnlyTheVersionsItsRangeAdmits", func(t *testing.T) {
		c := e.at(t)
		rule := fmt.Sprintf(`{"name":"readxl-1","repository":%q,"packages":{"include":[%q],"exclude":[]},`+
			`"versions":{"include":[],"exclude":[],"range":"< 2.0"},"prereleases":false}`, project+"/"+repo, osvstub.CRANVuln)
		a := c.st.Do(c.r, http.MethodPost, "/api/v1/endpoints/customers/exposure-rules", admin, rule)
		if a.Status != http.StatusCreated {
			t.Fatalf("create the rule: %d %s", a.Status, a.Body)
		}
		epoch := a.Header.Get("Quader-Authz-Epoch")
		index := c.onCustomers(c.r, customer, epoch, "src/contrib/PACKAGES")
		if body := string(index.Body); index.Status != http.StatusOK || !strings.Contains(body, "Package: readxl\nVersion: 1.1.0\n") ||
			strings.Contains(body, "2.0.0") || strings.Contains(body, "acmeplot") {
			t.Errorf("the index on customers: %d %s; want readxl 1.1.0 alone", index.Status, body)
		}
		for p, want := range map[string]int{
			"src/contrib/readxl_2.0.0.tar.gz":                http.StatusNotFound,
			"src/contrib/readxl_1.1.0.tar.gz":                http.StatusOK,
			"src/contrib/Archive/readxl/readxl_1.1.0.tar.gz": http.StatusNotFound,
			"src/contrib/Archive/readxl/readxl_1.0.0.tar.gz": http.StatusOK,
		} {
			if a := c.onCustomers(c.r, customer, epoch, p); a.Status != want {
				t.Errorf("%s on customers: %d %.200s, want %d", p, a.Status, a.Body, want)
			}
		}
		if a := c.get(c.alice, "src/contrib/PACKAGES"); a.Status != http.StatusOK || !strings.Contains(string(a.Body), "Package: readxl\nVersion: 2.0.0\n") {
			t.Errorf("the default endpoint's index: %d %s, want readxl 2.0.0", a.Status, a.Body)
		}
		if a := c.get(c.alice, "src/contrib/Archive/readxl/readxl_1.1.0.tar.gz"); a.Status != http.StatusOK ||
			!bytes.Equal(a.Body, crantest.Build(crantest.Source(osvstub.CRANVuln, "1.1.0"))) {
			t.Errorf("1.1.0 below Archive/ on the default endpoint: %d, want the file", a.Status)
		}
	})
}
