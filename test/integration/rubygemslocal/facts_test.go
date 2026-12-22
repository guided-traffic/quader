//go:build integration

package rubygemslocal

import (
	"encoding/json"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/packages/view"
	"github.com/guided-traffic/quader/test/integration/testenv"
)

// versionFacts: a push writes the rows the platform reads of a gem version, its Ruby (package_runtimes) and its runtime dependencies
// (package_dependencies), and the version's page and the package search read the kept specifications through the store's SQL
// (R-GEMS-024, R-GEMS-025, R-VULN-038, R-API-086). The unit tests run the same through the twin; this runs the statements. It runs on
// the gems the subtests before it pushed: acme-core 1.0.0 (Ruby >= 3.2, rack ~> 3.0) and 1.1.0.rc1, acme-native 2.0.0 for ruby and
// x86_64-linux, zeta 0.1.0 and 0.2.0.
func (e *env) versionFacts(t *testing.T) {
	if got := e.st.Text(`SELECT string_agg(rt.product || ' ' || rt.declared, '; ') FROM package_runtimes rt
		JOIN package_versions pv ON pv.id = rt.version_id JOIN packages p ON p.id = pv.package_id WHERE p.name = 'acme-core'`); got != "ruby >= 3.2" {
		t.Errorf("the runtimes of acme-core: %q", got)
	}
	if got := e.st.Text(`SELECT string_agg(d.name || ' ' || d.kind || ' ' || d.range, '; ') FROM package_dependencies d
		JOIN package_versions pv ON pv.id = d.version_id JOIN packages p ON p.id = pv.package_id WHERE p.name = 'acme-core'`); got != "rack runtime ~> 3.0" {
		t.Errorf("the dependencies of acme-core: %q", got)
	}
	page := func(name, version string) map[string]any {
		t.Helper()
		a := e.st.Do(e.r, http.MethodGet, "/api/v1/packages/"+url.PathEscape(view.ID("rubygems", name))+"/versions/"+version, e.tokC, nil)
		if a.Status != http.StatusOK {
			t.Fatalf("the page of %s %s: %d %s", name, version, a.Status, a.Body)
		}
		return a.JSON(t)
	}
	core := page("acme-core", "1.0.0")
	md, _ := core["metadata"].(map[string]any)
	b, _ := json.Marshal(md)
	for _, want := range []string{
		`"kind":"rubygems-gem"`, `"requiredRuby":"\u003e= 3.2"`, `"rubygemsVersion":"4.0.20"`,
		`"dependencies":[{"name":"rack","requirement":"~\u003e 3.0","type":"runtime"}]`, `"platform":"ruby"`,
	} {
		if !strings.Contains(string(b), want) {
			t.Errorf("the page of acme-core 1.0.0 lacks %s: %s", want, b)
		}
	}
	native, _ := page("acme-native", "2.0.0")["metadata"].(map[string]any)
	if ps, _ := native["platforms"].([]any); len(ps) != 2 {
		t.Errorf("the platforms of acme-native 2.0.0: %v", native["platforms"])
	}
	l := e.st.Do(e.r, http.MethodGet, "/api/v1/packages?format=rubygems&q=tests", e.tokC, nil)
	for _, want := range []string{`"name":"acme-core"`, `"name":"acme-native"`, `"name":"zeta"`, "The gem acme-core of Quader's tests"} {
		if !strings.Contains(string(l.Body), want) {
			t.Errorf("the search by summary lacks %s: %d %s", want, l.Status, l.Body)
		}
	}
}

// exposure: the private repository on the endpoint customers under a rule that exposes acme-* in the range ~> 1.0 without
// pre-releases (R-GEMS-026, R-EP-018): a range RubyGems does not read is refused, the dry run judges versions in RubyGems' order, and
// versions, names, info and the .gem name and serve only the exposed acme-core 1.0.0. About fifteen requests on the gems already pushed.
func (e *env) exposure(t *testing.T) {
	rule := func(rng string) testenv.Answer {
		return e.st.Do(e.r, http.MethodPost, "/api/v1/endpoints/customers/exposure-rules", e.admin, []byte(`{"name":"acme","repository":"`+
			project+`/`+repo+`","packages":{"include":["acme-*"]},"versions":{"range":"`+rng+`"},"prereleases":false}`))
	}
	if a := rule(">= 1.0,"); a.Status != http.StatusUnprocessableEntity || !strings.Contains(string(a.Body), `"reason":"version_range"`) {
		t.Fatalf("a range RubyGems does not read: %d %s", a.Status, a.Body)
	}
	a := rule("~> 1.0")
	if a.Status != http.StatusCreated {
		t.Fatalf("the rule: %d %s", a.Status, a.Body)
	}
	epoch := a.Header.Get("Quader-Authz-Epoch")

	check := e.st.Do(e.r, http.MethodPost, "/api/v1/endpoints/customers/check-exposure", e.admin,
		[]byte(`{"repository":"`+project+`/`+repo+`","package":"acme-core","versions":["0.9","1.0.0","1.1.0.rc1","1.10","2.0"]}`))
	var res struct {
		Versions []struct{ Version, Reason string } `json:"versions"`
	}
	if check.Status != http.StatusOK || json.Unmarshal(check.Body, &res) != nil || len(res.Versions) != 5 {
		t.Fatalf("the dry run: %d %s", check.Status, check.Body)
	}
	want := map[string]string{"0.9": "out_of_range", "1.0.0": "exposed", "1.1.0.rc1": "prerelease", "1.10": "exposed", "2.0": "out_of_range"}
	for _, v := range res.Versions {
		if want[v.Version] != v.Reason {
			t.Errorf("the dry run of %s: %s, want %s", v.Version, v.Reason, want[v.Version])
		}
	}

	get := func(p string) testenv.Answer {
		t.Helper()
		return e.st.DoAt(e.r.Addr("customers"), customersHost, http.MethodGet, base+p, e.acme, nil, "Quader-Authz-Min-Epoch", epoch)
	}
	if a := get("names"); a.Status != http.StatusOK || string(a.Body) != "---\nacme-core\n" {
		t.Fatalf("names on customers: %d %q", a.Status, a.Body)
	}
	info := get("info/acme-core")
	if lines := strings.Split(strings.TrimSuffix(string(info.Body), "\n"), "\n"); info.Status != http.StatusOK || len(lines) != 2 ||
		!strings.HasPrefix(lines[1], "1.0.0 rack:~> 3.0|") {
		t.Fatalf("info/acme-core on customers: %d %q", info.Status, info.Body)
	}
	versions := get("versions")
	if body := string(versions.Body); !strings.HasSuffix(body, "---\nacme-core 1.0.0 "+md5sum(info.Body)+"\n") {
		t.Fatalf("versions on customers: %d %q", versions.Status, body)
	}
	if a := get("gems/acme-core-1.0.0.gem"); a.Status != http.StatusOK {
		t.Errorf("the exposed .gem: %d %s", a.Status, a.Body)
	}
	for _, p := range []string{"gems/acme-core-1.1.0.rc1.gem", "gems/acme-native-2.0.0.gem", "info/acme-native", "info/zeta"} {
		if a := get(p); a.Status != http.StatusNotFound {
			t.Errorf("%s on customers: %d %s", p, a.Status, a.Body)
		}
	}
}
