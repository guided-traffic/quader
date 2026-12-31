//go:build integration

package publocal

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
	"github.com/guided-traffic/quader/internal/formats/pub/pubtest"
	"github.com/guided-traffic/quader/internal/packages/view"
	"github.com/guided-traffic/quader/test/integration/testenv"
	"github.com/guided-traffic/quader/test/osvstub"
)

// The second replica of the advisories' test: it answers from Quader's advisory data (its OSV source is not off) and serves the endpoint
// customers, which exposes a part of the private repository (R-EP-018) and accepts the tokens bound to it (R-EP-010).
const (
	customersHost     = "pub.acme.test"
	customersEndpoint = `{"customers":{"listen":"127.0.0.1:0","base_url":"https://` + customersHost + `","surface":["packages"]}}`

	// claimed is a name the private repository claims by publishing it (R-REPO-023), with a record of its own: internal for an audit
	// through it (R-VULN-010).
	claimed = "acme_internal"
)

// advisoryListing is what the tests read of a listing: the advisories' time and the versions with latest.
type advisoryListing struct {
	Name              string  `json:"name"`
	AdvisoriesUpdated *string `json:"advisoriesUpdated"`
	Latest            struct {
		Version string `json:"version"`
	} `json:"latest"`
	Versions []struct {
		Version string `json:"version"`
	} `json:"versions"`
}

// readListing reads an answer as the listing of name.
func readListing(t *testing.T, a testenv.Answer, name string) advisoryListing {
	t.Helper()
	var l advisoryListing
	if a.Status != http.StatusOK || jsonUnmarshal(a.Body, &l) != nil || l.Name != name {
		t.Fatalf("the listing of %s: %d %.300s", name, a.Status, a.Body)
	}
	return l
}

// listedVersions are the versions a listing names, in its order.
func (l advisoryListing) listedVersions() []string {
	out := make([]string, len(l.Versions))
	for i, v := range l.Versions {
		out[i] = v.Version
	}
	return out
}

// advisoriesAnswer is the answer of api/packages/<name>/advisories as dart pub reads it.
type advisoriesAnswer struct {
	Advisories []struct {
		ID       string   `json:"id"`
		Summary  string   `json:"summary"`
		Aliases  []string `json:"aliases"`
		Affected []struct {
			Package struct {
				Ecosystem string `json:"ecosystem"`
				Name      string `json:"name"`
			} `json:"package"`
			Versions []string `json:"versions"`
		} `json:"affected"`
		DatabaseSpecific struct {
			PubDisplayURL string `json:"pub_display_url"`
		} `json:"database_specific"`
	} `json:"advisories"`
	AdvisoriesUpdated string `json:"advisoriesUpdated"`
}

// seedAdvisory stores one record of the ecosystem Pub as the OSV import does, with one affected entry of the name: the ranges as JSON
// and the versions separated by commas.
func seedAdvisory(st *testenv.Stack, id, name, modified, summary, ranges, versions string) {
	st.Exec(`INSERT INTO vuln_advisory (ecosystem, id, canonical_id, modified, published, withdrawn, kind, aliases, summary, severity, severity_source, record_sha256)
		VALUES ('Pub', $1, $1, $2::timestamptz, '2026-09-01 12:30:00+00', NULL, 'vulnerability', '{}', $3, 'high', 'advisory', '\x00')`, id, modified, summary)
	st.Exec(`INSERT INTO vuln_affected (ecosystem, advisory_id, ord, name, ranges, versions, every_version)
		VALUES ('Pub', $1, 0, $2, $3::text::jsonb, string_to_array($4::text, ','), false)`, id, name, ranges, versions)
}

// onCustomers sends a GET to the endpoint customers of the replica r as dart pub does, with the token as Bearer and the headers of hdr
// in pairs.
func (e *env) onCustomers(r *testenv.Replica, token, p string, hdr ...string) testenv.Answer {
	e.t.Helper()
	req, err := http.NewRequestWithContext(context.Background(), http.MethodGet, "http://"+r.Addr("customers")+p, nil)
	if err != nil {
		e.t.Fatal(err)
	}
	req.Host = customersHost
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Accept", media)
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

// TestR_PUB_020_To_R_PUB_022_AdvisoriesAndAnEndpointOfALocal: the scanning's test source's two records of the ecosystem Pub (test/osvstub:
// one of ranges alone, one of versions alone), a withdrawn record beside the first and a record of a claimed name, seeded into PostgreSQL with the ecosystem complete. A
// local repository claims every name published to it, so the public one, which holds the affected names, sets matchPublicAdvisories
// always and declares them public packages (R-VULN-010). A replica that answers from Quader's data names advisoriesUpdated in the
// listing of an affected name, the time of the withdrawal where that is the later one, and the advisories' answer joins the served versions with each record (formats/pub.md R-PUB-020); the
// name the private repository claims has none; a replica whose OSV source is off names none and answers 404. A version's page reads its
// row's pubspec with the four kinds of dependency and its README, the search finds it by its description and its topic, and the package
// it depends on lists it as a dependent (R-PUB-021). The endpoint customers lists acme_core under a rule of the range ^1.0.0 with only
// those versions and latest among them, and refuses the archive outside it (R-PUB-022, R-EP-018). Eight archives of about a kilobyte,
// bodies below two kilobytes; the two replicas start after the seed so that they read the repositories and the data's state fresh.
func TestR_PUB_020_To_R_PUB_022_AdvisoriesAndAnEndpointOfALocal(t *testing.T) {
	e := newEnv(t)
	app := pubtest.Spec{Name: "acme_app", Version: "1.0.0", Readme: "# acme_app\n\nCatches roadrunners.\n", Pubspec: []string{
		"topics:", "  - roadrunner", "dependencies:", "  acme_core: ^1.0.0", "  flutter:", "    sdk: flutter", "dev_dependencies:", "  test: ^1.25.0",
	}, Extra: map[string]string{"hook/build.dart": "void main() {}\n"}}
	for _, p := range []struct {
		key string
		s   pubtest.Spec
	}{
		{public, pubtest.Spec{Name: osvstub.PubVuln, Version: "1.0.0"}},
		{public, pubtest.Spec{Name: osvstub.PubVuln, Version: "1.0.1"}},
		{public, pubtest.Spec{Name: osvstub.PubListed, Version: "1.0.0"}},
		{repo, pubtest.Spec{Name: claimed, Version: "1.0.0"}},
		{repo, pubtest.Spec{Name: "acme_core", Version: "1.0.0"}},
		{repo, pubtest.Spec{Name: "acme_core", Version: "1.2.0"}},
		{repo, pubtest.Spec{Name: "acme_core", Version: "2.0.0"}},
		{repo, app},
	} {
		e.mustPublish(p.key, e.tokA, p.s)
	}
	e.st.Exec(`UPDATE repositories SET config = '{"vulnerabilities":{"matchPublicAdvisories":"always"}}'::jsonb WHERE key = $1`, public)
	ecosystemRange := `[{"type":"ECOSYSTEM","events":[{"introduced":"0"},{"fixed":"1.0.1"}]}]`
	seedAdvisory(e.st, osvstub.IDPub, osvstub.PubVuln, "2026-12-01 10:00:00+00", osvstub.PubVuln+" before 1.0.1", ecosystemRange, "")
	// A second record of the name, withdrawn after the first one last changed: it is not answered, and its going dates the answer.
	seedAdvisory(e.st, "GHSA-aaaa-aaaa-0804", osvstub.PubVuln, "2026-11-30 10:00:00+00", "a withdrawn advisory", ecosystemRange, "")
	e.st.Exec(`UPDATE vuln_advisory SET withdrawn = '2026-12-04 09:00:00+00' WHERE ecosystem = 'Pub' AND id = 'GHSA-aaaa-aaaa-0804'`)
	seedAdvisory(e.st, osvstub.IDPubListed, osvstub.PubListed, "2026-12-02 10:00:00+00", osvstub.PubListed+" 1.0.0", "[]", "1.0.0")
	seedAdvisory(e.st, "GHSA-aaaa-aaaa-0803", claimed, "2026-12-03 10:00:00+00", "an advisory of a name the repository claims", ecosystemRange, "")
	e.st.Exec(`INSERT INTO vuln_source_state (source, ecosystem, state, data_epoch, synced_at) VALUES ('osv', 'Pub', 'complete', 1, now())
		ON CONFLICT (source, ecosystem) DO UPDATE SET state = 'complete', data_epoch = 1, synced_at = now()`)
	answering := e.st.Start(t, testenv.ReplicaOptions{
		Name: "web-2", Role: "web", Endpoints: customersEndpoint,
		Env: []string{"QUADER_VULNERABILITIES_SOURCES_OSV_MODE=online"},
	})
	off := e.st.Start(t, testenv.ReplicaOptions{Name: "web-3", Role: "web"})
	publicGet := func(c *env, p string) testenv.Answer {
		c.t.Helper()
		return c.send(http.MethodGet, "/api/pub/"+project+"/"+public+"/"+p, c.tokE, nil)
	}

	t.Run("R_PUB_020_AnAffectedNamesListingNamesTheTimeAndTheAnswerJoinsTheServedVersions", func(t *testing.T) {
		c := e.at(t)
		c.r = answering
		for _, x := range []struct{ name, id, updated string }{
			{osvstub.PubVuln, osvstub.IDPub, "2026-12-04T09:00:00Z"}, {osvstub.PubListed, osvstub.IDPubListed, "2026-12-02T10:00:00Z"},
		} {
			l := readListing(t, publicGet(c, "api/packages/"+x.name), x.name)
			if l.AdvisoriesUpdated == nil || *l.AdvisoriesUpdated != x.updated {
				t.Errorf("the listing of %s names advisoriesUpdated %v, want %s", x.name, l.AdvisoriesUpdated, x.updated)
			}
			a := publicGet(c, "api/packages/"+x.name+"/advisories")
			var got advisoriesAnswer
			if a.Status != http.StatusOK || jsonUnmarshal(a.Body, &got) != nil || len(got.Advisories) != 1 || got.AdvisoriesUpdated != x.updated {
				t.Fatalf("the advisories of %s: %d %.600s", x.name, a.Status, a.Body)
			}
			adv := got.Advisories[0]
			if adv.ID != x.id || adv.DatabaseSpecific.PubDisplayURL != "https://github.com/advisories/"+x.id || len(adv.Affected) != 1 ||
				adv.Affected[0].Package.Ecosystem != "Pub" || adv.Affected[0].Package.Name != x.name ||
				!slices.Equal(adv.Affected[0].Versions, []string{"1.0.0"}) {
				t.Errorf("the advisory of %s: %.600s, want %s affecting 1.0.0 alone", x.name, a.Body, x.id)
			}
		}
	})

	t.Run("R_PUB_020_AClaimedNameHasNone", func(t *testing.T) {
		c := e.at(t)
		c.r = answering
		if l := readListing(t, c.get(c.tokC, "api/packages/"+claimed), claimed); l.AdvisoriesUpdated != nil {
			t.Errorf("the listing of the claimed %s names advisoriesUpdated %s", claimed, *l.AdvisoriesUpdated)
		}
		refused(t, c.get(c.tokC, "api/packages/"+claimed+"/advisories"), http.StatusNotFound, "not_found")
	})

	t.Run("R_PUB_020_WithTheDataOffNoneAnd404", func(t *testing.T) {
		c := e.at(t)
		c.r = off
		if l := readListing(t, publicGet(c, "api/packages/"+osvstub.PubVuln), osvstub.PubVuln); l.AdvisoriesUpdated != nil {
			t.Errorf("with the OSV source off the listing names advisoriesUpdated %s", *l.AdvisoriesUpdated)
		}
		refused(t, publicGet(c, "api/packages/"+osvstub.PubVuln+"/advisories"), http.StatusNotFound, "not_found")
	})

	t.Run("R_PUB_021_TheVersionsPageTheSearchAndTheDependentsReadTheRows", func(t *testing.T) {
		c := e.at(t)
		appID, coreID := view.ID("pub", "acme_app"), view.ID("pub", "acme_core")
		v := c.st.Do(c.r, http.MethodGet, "/api/v1/packages/"+appID+"/versions/1.0.0", c.tokC, nil)
		body := string(v.Body)
		for _, want := range []string{
			`"kind":"pub-package"`, `"hasReadme":true`, `"runs":[{"kind":"build-hook","names":["hook/build.dart"]}]`, `"keywords":["roadrunner"]`,
			`{"name":"acme_core","kind":"dependencies","source":"hosted","constraint":"^1.0.0"}`,
			`{"name":"flutter","kind":"dependencies","source":"sdk","sdk":"flutter"}`,
			`{"name":"test","kind":"dev_dependencies","source":"hosted","constraint":"^1.25.0"}`,
		} {
			if v.Status != http.StatusOK || !strings.Contains(body, want) {
				t.Fatalf("version 1.0.0 of acme_app lacks %s: %d %s", want, v.Status, v.Body)
			}
		}
		if r := c.st.Do(c.r, http.MethodGet, "/api/v1/packages/"+appID+"/versions/1.0.0/readme", c.tokC, nil); r.Status != http.StatusOK ||
			!strings.Contains(string(r.Body), "Catches roadrunners.") {
			t.Errorf("the README of acme_app 1.0.0: %d %s", r.Status, r.Body)
		}
		for _, q := range []string{"q=package+acme_app+of+the", "keyword=roadrunner"} {
			l := c.st.Do(c.r, http.MethodGet, "/api/v1/packages?format=pub&"+q, c.tokC, nil)
			if l.Status != http.StatusOK || !strings.Contains(string(l.Body), `"name":"acme_app"`) || strings.Contains(string(l.Body), `"name":"acme_core"`) {
				t.Errorf("the search %s: %d %s", q, l.Status, l.Body)
			}
		}
		d := c.st.Do(c.r, http.MethodGet, "/api/v1/packages/"+coreID+"/versions/1.2.0/dependents", c.tokC, nil)
		if d.Status != http.StatusOK || !strings.Contains(string(d.Body), `"name":"acme_app"`) || !strings.Contains(string(d.Body), `"holds":"yes"`) {
			t.Errorf("the dependents of acme_core 1.2.0: %d %s", d.Status, d.Body)
		}
	})

	t.Run("R_PUB_022_AnEndpointListsOnlyTheVersionsItsRangeAdmits", func(t *testing.T) {
		c := e.at(t)
		acme := c.st.ServiceAccount("customer-acme")
		c.st.Policy("pub-customer", []string{"read"}, []string{repo}, acme)
		tok := c.st.Token(acme, scope.Scope{Inherit: true, Endpoints: []string{"customers"}})
		rule := fmt.Sprintf(`{"name":"core-1","repository":%q,"packages":{"include":["acme_core"],"exclude":[]},`+
			`"versions":{"include":[],"exclude":[],"range":"^1.0.0"},"prereleases":false}`, project+"/"+repo)
		a := c.st.Do(answering, http.MethodPost, "/api/v1/endpoints/customers/exposure-rules", c.admin, rule)
		if a.Status != http.StatusCreated {
			t.Fatalf("create the rule: %d %s", a.Status, a.Body)
		}
		epoch := a.Header.Get("Quader-Authz-Epoch")
		customers := func(p string) testenv.Answer {
			t.Helper()
			return c.onCustomers(answering, tok, base+p, "Quader-Authz-Min-Epoch", epoch)
		}
		l := readListing(t, customers("api/packages/acme_core"), "acme_core")
		if !slices.Equal(l.listedVersions(), []string{"1.0.0", "1.2.0"}) || l.Latest.Version != "1.2.0" {
			t.Fatalf("customers lists %v, latest %s; want 1.0.0 and 1.2.0, latest 1.2.0", l.listedVersions(), l.Latest.Version)
		}
		if a := customers(pubtest.Path(pubtest.Spec{Name: "acme_core", Version: "2.0.0"})); a.Status != http.StatusNotFound {
			t.Errorf("the archive of 2.0.0 on customers: %d, want 404", a.Status)
		}
		if a := customers(pubtest.Path(pubtest.Spec{Name: "acme_core", Version: "1.2.0"})); a.Status != http.StatusOK {
			t.Errorf("the archive of 1.2.0 on customers: %d %.200s, want 200", a.Status, a.Body)
		}
		if a := customers("api/packages/" + claimed); a.Status != http.StatusNotFound {
			t.Errorf("a package the rule does not expose on customers: %d, want 404", a.Status)
		}
		c.r = answering
		if l := readListing(t, c.get(c.tokC, "api/packages/acme_core"), "acme_core"); len(l.Versions) != 3 || l.Latest.Version != "2.0.0" {
			t.Errorf("the default endpoint lists %v, latest %s; want all three", l.listedVersions(), l.Latest.Version)
		}
	})
}
