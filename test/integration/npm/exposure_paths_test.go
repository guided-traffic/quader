//go:build integration

package npm

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/test/integration/testenv"
)

// TestR_EP_018_PathRulesDecideAnNPMPackageOnItsDocumentPath: an exposure rule's path patterns on an npm repository are
// matched against the package document's path `<name>` by the format's view and by check-exposure, as the ceiling
// matches them against the path a protocol request states (R-EP-012, R-AUTHZ-005, Q-AUTHZ-251). An include of a
// package's folder exposes that package on the endpoint and nothing else; an exclude hides it, and check-exposure says so.
func TestR_EP_018_PathRulesDecideAnNPMPackageOnItsDocumentPath(t *testing.T) {
	x := newExposureEnv(t, 1)
	st := x.st
	st.Repository("npm-pinc", "local", "npm", `{"local":{"packageOwnership":"off"}}`)
	st.Repository("npm-pexc", "local", "npm", `{"local":{"packageOwnership":"off"}}`)
	// The fixture's policies cover the two repositories as well: the service account of the endpoint reads, the
	// publisher deploys.
	for _, policy := range []string{"customers-read", "customers-publish"} {
		st.Exec(`INSERT INTO authz_policy_selector (policy_id, ordinal, kind, repository_id)
			SELECT p.id, 10 + row_number() OVER (), 'key', r.id FROM authz_policy p, repositories r WHERE p.name = $1 AND r.key IN ('npm-pinc','npm-pexc')`, policy)
	}
	r := st.Start(t, testenv.ReplicaOptions{Name: "web-paths", Endpoints: customersEndpoint})
	for _, repo := range []string{"npm-pinc", "npm-pexc"} {
		x.mustPublish(r, repo, x.tokA, pkg{Name: "open-pkg", Version: "1.0.0"})
		x.mustPublish(r, repo, x.tokA, pkg{Name: "secret-pkg", Version: "1.0.0"})
	}
	for _, rule := range []string{
		`{"name":"pinc","repository":"it/npm-pinc","enabled":true,"paths":{"include":["open-pkg/**"],"exclude":[]}}`,
		`{"name":"pexc","repository":"it/npm-pexc","enabled":true,"paths":{"include":[],"exclude":["secret-pkg/**"]}}`,
	} {
		a := st.Do(r, "POST", "/api/v1/endpoints/customers/exposure-rules", x.opsPAT, []byte(rule))
		if a.Status != http.StatusCreated {
			t.Fatalf("rule: %d %s", a.Status, a.Body)
		}
		x.epoch = a.Header.Get("Quader-Authz-Epoch")
	}
	on := func(repo, path string) testenv.Answer {
		return st.DoAt(r.Addr("customers"), customersHost, "GET", "/api/npm/it/"+repo+"/"+path, x.acmeSAT, nil, "Quader-Authz-Min-Epoch", x.epoch)
	}
	reads := func(name string) []string {
		return []string{name, name + "/1.0.0", name + "/-/" + name + "-1.0.0.tgz", "-/package/" + name + "/dist-tags"}
	}
	for _, c := range []struct {
		repo, name string
		status     int
	}{
		{"npm-pinc", "open-pkg", http.StatusOK},
		{"npm-pinc", "secret-pkg", http.StatusNotFound},
		{"npm-pexc", "open-pkg", http.StatusOK},
		{"npm-pexc", "secret-pkg", http.StatusNotFound},
	} {
		for _, p := range reads(c.name) {
			if a := on(c.repo, p); a.Status != c.status {
				t.Errorf("customers %s %s: %d, want %d", c.repo, p, a.Status, c.status)
			}
		}
	}
	for _, c := range []struct {
		repo, name string
		exposed    bool
	}{
		{"it/npm-pinc", "open-pkg", true},
		{"it/npm-pinc", "secret-pkg", false},
		{"it/npm-pexc", "open-pkg", true},
		{"it/npm-pexc", "secret-pkg", false},
	} {
		a := st.Do(r, "POST", "/api/v1/endpoints/customers/check-exposure", x.opsPAT, map[string]any{"repository": c.repo, "package": c.name})
		if a.Status != http.StatusOK {
			t.Fatalf("check-exposure %s %s: %d %s", c.repo, c.name, a.Status, a.Body)
		}
		var res struct {
			PackageExposed bool `json:"packageExposed"`
			Versions       []struct {
				Version string `json:"version"`
				Exposed bool   `json:"exposed"`
			} `json:"versions"`
		}
		if err := json.Unmarshal(a.Body, &res); err != nil {
			t.Fatalf("%v: %s", err, a.Body)
		}
		if res.PackageExposed != c.exposed {
			t.Errorf("check-exposure %s %s: packageExposed %v, want %v", c.repo, c.name, res.PackageExposed, c.exposed)
		}
		for _, v := range res.Versions {
			if v.Exposed != c.exposed {
				t.Errorf("check-exposure %s %s@%s: exposed %v, want %v", c.repo, c.name, v.Version, v.Exposed, c.exposed)
			}
		}
	}
}

// TestR_EP_012_AnExposureRuleWhosePathPatternNamesAVersionIsRefused: path patterns name packages and folders, never a version or a
// file of one (R-AUTHZ-005, Q-AUTHZ-255), so an exposure rule whose path pattern names one version's tarball of an npm repository is
// refused at the save with 422 invalid_pattern at the pattern and a sentence that names the package's path, and nothing is stored.
func TestR_EP_012_AnExposureRuleWhosePathPatternNamesAVersionIsRefused(t *testing.T) {
	x := newExposureEnv(t, 1)
	st := x.st
	st.Repository("npm-pver", "local", "npm", `{"local":{"packageOwnership":"off"}}`)
	r := st.Start(t, testenv.ReplicaOptions{Name: "web-pver", Endpoints: customersEndpoint})
	a := st.Do(r, "POST", "/api/v1/endpoints/customers/exposure-rules", x.opsPAT,
		[]byte(`{"name":"pver","repository":"it/npm-pver","enabled":true,"paths":{"include":["tool"],"exclude":["tool/-/tool-2.0.0.tgz"]}}`))
	var problem struct {
		Errors []struct {
			Pointer string `json:"pointer"`
			Code    string `json:"code"`
			Detail  string `json:"detail"`
		} `json:"errors"`
	}
	if a.Status != http.StatusUnprocessableEntity || json.Unmarshal(a.Body, &problem) != nil {
		t.Fatalf("rule: %d %s, want 422", a.Status, a.Body)
	}
	if len(problem.Errors) != 1 || problem.Errors[0].Pointer != "/paths/exclude/0" || problem.Errors[0].Code != "invalid_pattern" ||
		!strings.Contains(problem.Errors[0].Detail, `its path "tool"`) {
		t.Errorf("rule: %s, want invalid_pattern at /paths/exclude/0 naming the package's path", a.Body)
	}
	if n := st.Text(`SELECT count(*) FROM endpoint_exposure_rule WHERE name = 'pver'`); n != "0" {
		t.Errorf("the refused rule is stored (%s rows)", n)
	}
}
