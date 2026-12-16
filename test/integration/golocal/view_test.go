//go:build integration

package golocal

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/auth/scope"
	"github.com/guided-traffic/quader/internal/packages/view"
	"github.com/guided-traffic/quader/test/integration/testenv"
)

// The endpoint with exposure rules of R-GO-021: customers, with a listener and a host of its own, which accepts the tokens bound to it
// (R-EP-010).
const (
	customersHost     = "go.acme.test"
	customersEndpoint = `{"customers":{"listen":"127.0.0.1:0","base_url":"https://` + customersHost + `","surface":["packages"]}}`
)

// TestR_GO_021_AnEndpointServesOnlyTheVersionsItsRuleAdmits: a rule on customers that admits >=v1.1.0 of a module lists v1.1.0 and not
// v1.0.0, answers @latest with v1.1.0 and 404 for v1.0.0's zip, .mod and .info and for a module no rule names, while the default
// endpoint serves both (R-GO-021, R-EP-018). On the same installation the package API reads the marks and the dependencies the publish
// stored (R-GO-009, R-GO-020). One installation, about twenty requests of three zips below 700 bytes.
func TestR_GO_021_AnEndpointServesOnlyTheVersionsItsRuleAdmits(t *testing.T) {
	e := newEnvOn(t, customersEndpoint)
	const lib, core = "git.example.com/acme/lib", "git.example.com/acme/core"
	at := time.Date(2026, 12, 13, 10, 15, 0, 0, time.UTC)
	newest := "// Deprecated: use git.example.com/acme/next instead.\nmodule " + lib + "\n\ngo 1.24\n\n" +
		"retract v1.0.0 // A data race in the cache.\n\nrequire (\n\t" + core + " v1.0.0\n\tgolang.org/x/text v0.21.0 // indirect\n)\n"
	for _, p := range []struct {
		module, version string
		zip             []byte
	}{
		{core, "v1.0.0", module(t, core, "v1.0.0", "core")},
		{lib, "v1.0.0", module(t, lib, "v1.0.0", "one")},
		{lib, "v1.1.0", gitArchive(t, lib, "v1.1.0", at, file{"go.mod", newest}, file{"lib.go", "package lib\n"})},
	} {
		if a := e.put(e.tokA, p.module, p.version, p.zip); a.Status != http.StatusCreated {
			t.Fatalf("the publish of %s@%s: %d %s", p.module, p.version, a.Status, a.Body)
		}
	}

	acme := e.st.ServiceAccount("customer-acme")
	e.st.Policy("go-customer", []string{"read"}, []string{repo}, acme)
	tok := e.st.Token(acme, scope.Scope{Inherit: true, Endpoints: []string{"customers"}})
	rule := fmt.Sprintf(`{"name":"lib-1-1","repository":%q,"packages":{"include":[%q],"exclude":[]},`+
		`"versions":{"include":[],"exclude":[],"range":">=v1.1.0"},"prereleases":false}`, project+"/"+repo, lib)
	a := e.st.Do(e.r, http.MethodPost, "/api/v1/endpoints/customers/exposure-rules", e.tokAdmin, rule)
	if a.Status != http.StatusCreated {
		t.Fatalf("create the rule: %d %s", a.Status, a.Body)
	}
	epoch := a.Header.Get("Quader-Authz-Epoch")
	customers := func(p string) testenv.Answer {
		t.Helper()
		return e.customers(tok, base+p, "Quader-Authz-Min-Epoch", epoch)
	}

	if a := customers(lib + "/@v/list"); a.Status != http.StatusOK || string(a.Body) != "v1.1.0\n" {
		t.Fatalf("the list on customers: %d %q, want v1.1.0 alone", a.Status, a.Body)
	}
	if a := customers(lib + "/@latest"); a.Status != http.StatusOK || !strings.Contains(string(a.Body), `"v1.1.0"`) {
		t.Fatalf("@latest on customers: %d %s", a.Status, a.Body)
	}
	for _, p := range []string{"v1.0.0.zip", "v1.0.0.mod", "v1.0.0.info"} {
		if a := customers(lib + "/@v/" + p); a.Status != http.StatusNotFound {
			t.Errorf("%s on customers: %d, want 404", p, a.Status)
		}
	}
	if a := customers(lib + "/@v/v1.1.0.zip"); a.Status != http.StatusOK {
		t.Errorf("v1.1.0.zip on customers: %d", a.Status)
	}
	if a := customers(core + "/@v/list"); a.Status != http.StatusNotFound {
		t.Errorf("a module no rule admits, on customers: %d %q", a.Status, a.Body)
	}
	if a := e.get(e.tokC, lib+"/@v/list"); a.Status != http.StatusOK || string(a.Body) != "v1.0.0\nv1.1.0\n" {
		t.Errorf("the list on the default endpoint: %d %q", a.Status, a.Body)
	}

	t.Run("R_GO_009_TheNewestVersionMarksTheRetractedVersionAndTheModule", func(t *testing.T) {
		e := e.at(t)
		v := e.st.Do(e.r, http.MethodGet, "/api/v1/packages/"+view.ID("go", lib)+"/versions/v1.0.0", e.tokC, nil)
		if v.Status != http.StatusOK {
			t.Fatalf("version v1.0.0: %d %s", v.Status, v.Body)
		}
		body := v.JSON(t)
		yank, _ := body["yanked"].(map[string]any)
		dep, _ := body["deprecation"].(map[string]any)
		if yank["reason"] != "A data race in the cache." || dep["scope"] != "package" || dep["message"] != "use git.example.com/acme/next instead." {
			t.Fatalf("the marks of v1.0.0: yanked %v, deprecation %v", body["yanked"], body["deprecation"])
		}
	})
	t.Run("R_GO_020_AModuleThatRequiresAVersionIsItsDependent", func(t *testing.T) {
		e := e.at(t)
		d := e.st.Do(e.r, http.MethodGet, "/api/v1/packages/"+view.ID("go", core)+"/versions/v1.0.0/dependents", e.tokC, nil)
		if d.Status != http.StatusOK || !strings.Contains(string(d.Body), `"name":"`+lib+`"`) ||
			!strings.Contains(string(d.Body), `"version":"v1.1.0"`) || !strings.Contains(string(d.Body), `"holds":"yes"`) {
			t.Fatalf("the dependents of %s v1.0.0: %d %s", core, d.Status, d.Body)
		}
	})
}

// customers sends a GET to the customers endpoint with a token as the password of a Basic header and the headers of hdr in pairs.
func (e *env) customers(token, p string, hdr ...string) testenv.Answer {
	e.t.Helper()
	req, err := http.NewRequestWithContext(context.Background(), http.MethodGet, "http://"+e.r.Addr("customers")+p, nil)
	if err != nil {
		e.t.Fatal(err)
	}
	req.Host = customersHost
	req.SetBasicAuth("quader", token)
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
