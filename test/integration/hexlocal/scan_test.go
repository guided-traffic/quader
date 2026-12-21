//go:build integration

package hexlocal

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/auth/scope"
	"github.com/guided-traffic/quader/internal/formats/hex/hextest"
	"github.com/guided-traffic/quader/internal/formats/hex/registry"
	"github.com/guided-traffic/quader/internal/packages/view"
	"github.com/guided-traffic/quader/test/integration/testenv"
	"github.com/guided-traffic/quader/test/osvstub"
)

// The replica of the scanning's test: it starts after the seed, so that it reads the repositories' configuration and the advisory data's
// state fresh, answers from Quader's data (its OSV source is not off) and serves the endpoint customers, which exposes a part of the
// private repository (R-EP-018).
const (
	customersHost     = "hex.acme.test"
	customersEndpoint = `{"customers":{"listen":"127.0.0.1:0","base_url":"https://` + customersHost + `","surface":["packages"]}}`
)

// onCustomers sends a GET to the endpoint customers of the replica r as Mix does, after the rules of the authorization epoch given.
func (e *env) onCustomers(r *testenv.Replica, token, epoch, p string) testenv.Answer {
	e.t.Helper()
	req, err := http.NewRequestWithContext(context.Background(), http.MethodGet, "http://"+r.Addr("customers")+base+p, nil)
	if err != nil {
		e.t.Fatal(err)
	}
	req.Host = customersHost
	req.Header.Set("Authorization", token)
	req.Header.Set("Quader-Authz-Min-Epoch", epoch)
	res, err := (&http.Client{Timeout: 10 * time.Second}).Do(req)
	if err != nil {
		e.t.Fatal(err)
	}
	defer res.Body.Close()
	b, _ := io.ReadAll(res.Body)
	return testenv.Answer{Status: res.StatusCode, Header: res.Header, Body: b}
}

// seedAdvisory stores one record of the ecosystem Hex as the OSV import does, of the alias group osvstub.IDHex, for osvstub.HexVuln before
// 1.0.1.
func seedAdvisory(st *testenv.Stack, id string, aliases ...string) {
	st.Exec(`INSERT INTO vuln_advisory (ecosystem, id, canonical_id, modified, published, withdrawn, kind, aliases, summary, severity, severity_source,
			cvss_version, cvss_vector, cvss_score, record_sha256)
		VALUES ('Hex', $1, $2, now(), now(), NULL, 'vulnerability', string_to_array($3::text, ','), 'quader_test_hexvuln before 1.0.1', 'high', 'cvss',
		        '3.1', 'CVSS:3.1/AV:N/AC:L/PR:N/UI:N/S:U/C:N/I:N/A:H', 7.5, '\x00')`, id, osvstub.IDHex, strings.Join(aliases, ","))
	st.Exec(`INSERT INTO vuln_affected (ecosystem, advisory_id, ord, name, ranges, versions, every_version)
		VALUES ('Hex', $1, 0, $2, '[{"type":"SEMVER","events":[{"introduced":"0"},{"fixed":"1.0.1"}]}]'::jsonb, '{}', false)`, id, osvstub.HexVuln)
}

// TestR_HEX_024_R_HEX_025_AdvisoriesFactsDependentsAndAnEndpoint: two records of one vulnerability of the ecosystem Hex (test/osvstub),
// seeded into PostgreSQL with the ecosystem complete, and a repository that declares public advisories to apply to its names (R-VULN-010).
// The publish of 1.0.0 finds the vulnerability once and 1.0.1's does not; the package's Package names it once and 1.0.0's index of it on
// a replica that answers from Quader's data, and nothing on one whose OSV source is off (H-4464). A version's page reads its row's facts,
// the search finds a version by its description, and the package lists the release that requires it as its user, in range for 1.0.1 and
// 1.1.0-rc.1, out of it for 1.0.0 (R-API-086). The endpoint customers, under a rule of the requirement ~> 1.1 on acme_core alone, lists
// 1.1.0 and not 1.0.0 nor, by the rule's prereleases, 1.2.0-rc.1, which it lists once the rule takes pre-releases (Q-HEX-80), and refuses
// the tarball outside it. Eight tarballs of about 5 KB; the replica starts after the seed.
func TestR_HEX_024_R_HEX_025_AdvisoriesFactsDependentsAndAnEndpoint(t *testing.T) {
	e := newEnv(t)
	e.st.Exec(`UPDATE repositories SET config = config || '{"vulnerabilities":{"matchPublicAdvisories":"always"}}'::jsonb WHERE key = $1`, repo)
	seedAdvisory(e.st, osvstub.IDHex, osvstub.IDHexCVE, osvstub.IDHexEEF)
	seedAdvisory(e.st, osvstub.IDHexEEF, osvstub.IDHexCVE, osvstub.IDHex)
	e.st.Exec(`INSERT INTO vuln_source_state (source, ecosystem, state, data_epoch, synced_at) VALUES ('osv', 'Hex', 'complete', 1, now())
		ON CONFLICT (source, ecosystem) DO UPDATE SET state = 'complete', data_epoch = 1, synced_at = now()`)
	acme := e.st.ServiceAccount("customer-acme")
	e.st.Policy("hex-customer", []string{"read"}, []string{repo}, acme)
	customer := e.st.Token(acme, scope.Scope{Inherit: true, Endpoints: []string{"customers"}})
	off := e.r
	e.r = e.st.Start(t, testenv.ReplicaOptions{
		Name: "web-2", Role: "all", Endpoints: customersEndpoint, Env: []string{"QUADER_VULNERABILITIES_SOURCES_OSV_MODE=online"},
	})
	pub := e.publicKey(repo)
	for _, s := range []hextest.Spec{
		{Name: osvstub.HexVuln, Version: "1.0.0"},
		{Name: osvstub.HexVuln, Version: "1.0.1"},
		{Name: osvstub.HexVuln, Version: "1.1.0-rc.1"},
		{Name: "acme_app", Version: "1.0.0", Description: "Catches roadrunners.", Requirements: []string{osvstub.HexVuln + " ~> 1.0 and > 1.0.0", "acme_core ~> 1.0 optional"}},
		{Name: "acme_core", Version: "1.0.0"},
		{Name: "acme_core", Version: "1.1.0"},
		{Name: "acme_core", Version: "1.2.0-rc.1"},
		{Name: "acme_core", Version: "2.0.0"},
	} {
		if a := e.publish(e.alice, s.Name, hextest.Build(s), ""); a.Status != http.StatusCreated {
			t.Fatalf("publish %s %s: %d %v", s.Name, s.Version, a.Status, term(t, a))
		}
	}
	pkgOf := func(t *testing.T, a testenv.Answer) *registry.Package {
		t.Helper()
		p, err := registry.DecodePackage(open(t, a, pub), registry.DefaultLimits())
		if err != nil {
			t.Fatal(err)
		}
		return p
	}

	t.Run("R_HEX_024_TheAffectedReleaseHasTheAdvisoryInTheRegistryAndAFinding", func(t *testing.T) {
		c := e.at(t)
		for v, want := range map[string]string{"1.0.0": osvstub.IDHex, "1.0.1": ""} {
			got := c.st.Text(`SELECT COALESCE(string_agg(f.advisory_id, ',' ORDER BY f.advisory_id), '') FROM vuln_finding f
				JOIN repositories r ON r.id = f.repo_id WHERE r.key = $1 AND f.ecosystem = 'Hex' AND f.package_name = $2 AND f.version = $3`,
				repo, osvstub.HexVuln, v)
			if got != want {
				t.Errorf("the findings of %s: %q, want %q", v, got, want)
			}
		}
		p := pkgOf(t, c.get(repo, c.carol, "packages/"+osvstub.HexVuln))
		if len(p.Advisories) != 1 || p.Advisories[0].ID != osvstub.IDHex || !slices.Equal(p.Advisories[0].Aliases, []string{osvstub.IDHexCVE, osvstub.IDHexEEF}) ||
			p.Advisories[0].CVSSScore == nil || *p.Advisories[0].CVSSScore != 7.5 {
			t.Fatalf("the advisories %+v, want one of both records", p.Advisories)
		}
		for i, want := range [][]uint32{{0}, nil, nil} {
			if !slices.Equal(p.Releases[i].AdvisoryIndexes, want) {
				t.Errorf("%s names the advisories %v, want %v", p.Releases[i].Version, p.Releases[i].AdvisoryIndexes, want)
			}
		}
		c.r = off
		if p := pkgOf(t, c.get(repo, c.carol, "packages/"+osvstub.HexVuln)); len(p.Advisories) != 0 || len(p.Releases) != 3 {
			t.Errorf("with the OSV source off: %d advisories, %d releases; want none and 3", len(p.Advisories), len(p.Releases))
		}
	})

	t.Run("R_HEX_024_TheVersionsPageTheSearchAndTheDependents", func(t *testing.T) {
		c := e.at(t)
		v := c.st.Do(c.r, http.MethodGet, "/api/v1/packages/"+view.ID("hex", "acme_app")+"/versions/1.0.0", c.alice, nil)
		for _, want := range []string{
			`"kind":"hex-package"`, `"description":"Catches roadrunners."`, `{"name":"acme_core","requirement":"~\u003e 1.0","optional":true}`,
			`"documentation":false`,
		} {
			if v.Status != http.StatusOK || !strings.Contains(string(v.Body), want) {
				t.Fatalf("version 1.0.0 of acme_app lacks %s: %d %s", want, v.Status, v.Body)
			}
		}
		l := c.st.Do(c.r, http.MethodGet, "/api/v1/packages?format=hex&q=ROADrunners", c.alice, nil)
		if l.Status != http.StatusOK || !strings.Contains(string(l.Body), `"name":"acme_app"`) || strings.Contains(string(l.Body), `"name":"acme_core"`) {
			t.Errorf("the search by the description: %d %s", l.Status, l.Body)
		}
		for v, holds := range map[string]string{"1.0.1": "yes", "1.1.0-rc.1": "yes", "1.0.0": "no"} {
			d := c.st.Do(c.r, http.MethodGet, "/api/v1/packages/"+view.ID("hex", osvstub.HexVuln)+"/versions/"+v+"/dependents", c.alice, nil)
			if d.Status != http.StatusOK || !strings.Contains(string(d.Body), `"name":"acme_app"`) || !strings.Contains(string(d.Body), `"holds":"`+holds+`"`) {
				t.Errorf("the dependents of %s: %d %s, want acme_app holding %s", v, d.Status, d.Body, holds)
			}
		}
	})

	t.Run("R_HEX_025_AnEndpointListsOnlyTheReleasesItsRequirementAdmits", func(t *testing.T) {
		c := e.at(t)
		rule := func(pre bool) string {
			return fmt.Sprintf(`{"name":"core-1","repository":%q,"packages":{"include":["acme_core"],"exclude":[]},`+
				`"versions":{"include":[],"exclude":[],"range":"~> 1.1"},"prereleases":%t}`, project+"/"+repo, pre)
		}
		a := c.st.Do(c.r, http.MethodPost, "/api/v1/endpoints/customers/exposure-rules", c.admin, rule(false))
		if a.Status != http.StatusCreated {
			t.Fatalf("create the rule: %d %s", a.Status, a.Body)
		}
		epoch, etag := a.Header.Get("Quader-Authz-Epoch"), a.Header.Get("ETag")
		listed := func() []string {
			t.Helper()
			var out []string
			for _, r := range pkgOf(t, c.onCustomers(c.r, customer, epoch, "packages/acme_core")).Releases {
				out = append(out, r.Version)
			}
			return out
		}
		if got := listed(); !slices.Equal(got, []string{"1.1.0"}) {
			t.Errorf("customers lists %v, want 1.1.0", got)
		}
		for p, want := range map[string]int{
			"tarballs/acme_core-1.1.0.tar": http.StatusOK, "tarballs/acme_core-1.0.0.tar": http.StatusNotFound,
			"tarballs/acme_core-1.2.0-rc.1.tar": http.StatusNotFound, "packages/acme_app": http.StatusNotFound,
			"api/packages/acme_core/releases/1.0.0": http.StatusNotFound, "api/packages/acme_core/releases/1.1.0": http.StatusOK,
		} {
			if a := c.onCustomers(c.r, customer, epoch, p); a.Status != want {
				t.Errorf("%s on customers: %d %.200q, want %d", p, a.Status, a.Body, want)
			}
		}
		names, err := registry.DecodeNames(open(t, c.onCustomers(c.r, customer, epoch, "names"), pub), registry.DefaultLimits())
		if err != nil || len(names.Packages) != 1 || names.Packages[0].Name != "acme_core" {
			t.Errorf("names on customers: %+v %v, want acme_core alone", names, err)
		}
		a = c.send(http.MethodPut, "/api/v1/endpoints/customers/exposure-rules/core-1", "Bearer "+c.admin, []byte(rule(true)),
			"Content-Type", "application/json", "If-Match", etag)
		if a.Status != http.StatusOK {
			t.Fatalf("change the rule: %d %s", a.Status, a.Body)
		}
		epoch = a.Header.Get("Quader-Authz-Epoch")
		if got := listed(); !slices.Equal(got, []string{"1.1.0", "1.2.0-rc.1"}) {
			t.Errorf("customers lists %v with pre-releases, want 1.1.0 and 1.2.0-rc.1", got)
		}
	})
}
