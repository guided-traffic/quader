//go:build integration

package cargolocal

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/auth/scope"
	"github.com/guided-traffic/quader/internal/formats/cargo/cargotest"
	"github.com/guided-traffic/quader/internal/formats/cargo/index"
	"github.com/guided-traffic/quader/internal/packages/view"
	"github.com/guided-traffic/quader/test/integration/testenv"
)

// lines reads an index file: one JSON line per version.
func lines(t *testing.T, body []byte) []index.Line {
	t.Helper()
	var out []index.Line
	for l := range bytes.SplitSeq(bytes.TrimSuffix(body, []byte("\n")), []byte("\n")) {
		if len(l) == 0 {
			continue
		}
		ln, err := index.ParseLine(l)
		if err != nil {
			t.Fatalf("an index line does not read: %v: %s", err, l)
		}
		out = append(out, ln)
	}
	return out
}

// search is what a test reads of a search's answer.
type search struct {
	Crates []struct {
		Name        string  `json:"name"`
		MaxVersion  string  `json:"max_version"`
		Description *string `json:"description"`
	} `json:"crates"`
	Meta struct {
		Total int `json:"total"`
	} `json:"meta"`
}

// TestR_CARGO_002_To_R_CARGO_012_R_CARGO_014_ARegistryOfOneRepository: the routes of an empty registry and the paths that are none;
// config.json of a private and a public repository; the token as Cargo, curl and a pipeline send it, and the anonymous caller challenged
// twice; a publish listed by the next index file at once with its checksum, a renamed dependency and the repository's own index on two endpoints dropped;
// the publish's refusals with nothing stored; the same .crate again 200 with a warning, another 409, another spelling of the name 409;
// the index revalidated with 304 and a new ETag after a change; yank and unyank with the .crate still served; search, filtered for a
// caller who reads acme_* alone; owners 403 for every method; /me 303 (R-CARGO-002 to R-CARGO-012, R-CARGO-014); an endpoint whose rule
// admits >=1.1 of acme_core (R-CARGO-025); the version's view and the search by description (R-CARGO-023), and a crate's dependent
// (R-CARGO-024). One installation, about sixty requests with publish bodies of 600 to 900 bytes.
func TestR_CARGO_002_To_R_CARGO_012_R_CARGO_014_ARegistryOfOneRepository(t *testing.T) {
	e := newEnv(t)
	core := cargotest.Spec{Name: "acme_core", Version: "1.0.0", Description: "The core of acme."}
	core2 := cargotest.Spec{Name: "acme_core", Version: "1.1.0", Description: "The core of acme, again."}
	other := cargotest.Spec{Name: "zeta-log", Version: "0.1.0"}
	var api string

	t.Run("an empty registry and the paths that are no route", func(t *testing.T) {
		e := e.at(t)
		status(t, e.get(e.tokC, "ac/me/acme_core"), http.StatusNotFound, "not_found")
		// An index file's name is lower case and in its own directory (R-CARGO-002). A path that is no route takes no bare token, so these
		// are read with Bearer; Cargo asks no such path.
		for _, p := range []string{"3/L/Log", "ab/cd/xyz", "ac/me/Acme_core"} {
			status(t, e.send(http.MethodGet, base+p, e.tokC, bearer, nil), http.StatusNotFound, "")
		}
		status(t, e.get(e.tokC, "crates/acme_core/acme_core-1.0.0.crate"), http.StatusNotFound, "")
		a := e.send(http.MethodPut, base+"config.json", e.tokA, bearer, []byte("{}"))
		status(t, a, http.StatusMethodNotAllowed, "method_not_allowed")
		if !strings.Contains(a.Header.Get("Allow"), http.MethodGet) {
			t.Fatalf("Allow of config.json: %q", a.Header.Get("Allow"))
		}
		var s search
		a = e.get(e.tokC, "api/v1/crates?q=acme")
		status(t, a, http.StatusOK, "")
		if err := json.Unmarshal(a.Body, &s); err != nil || len(s.Crates) != 0 || s.Meta.Total != 0 {
			t.Fatalf("the search of an empty registry: %s", a.Body)
		}
	})

	t.Run("config.json and the three credentials", func(t *testing.T) {
		e := e.at(t)
		var cfg struct {
			DL           string `json:"dl"`
			API          string `json:"api"`
			AuthRequired bool   `json:"auth-required"`
		}
		for _, c := range []cred{bare, bearer, basic} {
			a := e.send(http.MethodGet, base+"config.json", e.tokC, c, nil)
			status(t, a, http.StatusOK, "")
			if err := json.Unmarshal(a.Body, &cfg); err != nil || !cfg.AuthRequired || !strings.HasSuffix(cfg.API, base[:len(base)-1]) ||
				cfg.DL != cfg.API+"/crates/{crate}/{crate}-{version}.crate" {
				t.Fatalf("config.json with credential %d: %s", c, a.Body)
			}
		}
		api = cfg.API
		a := e.send(http.MethodHead, base+"config.json", e.tokC, bare, nil)
		status(t, a, http.StatusOK, "")
		if len(a.Body) != 0 || a.Header.Get("ETag") == "" {
			t.Fatalf("HEAD of config.json: %v %q", a.Header, a.Body)
		}
		a = e.send(http.MethodGet, base+"config.json", "", bare, nil)
		status(t, a, http.StatusUnauthorized, "unauthenticated")
		ch := a.Header.Values("WWW-Authenticate")
		if !slices.Contains(ch, `Basic realm="quader"`) || !slices.Contains(ch, `Cargo login_url="`+api+`/me"`) {
			t.Fatalf("the challenges of a 401: %q", ch)
		}
		a = e.send(http.MethodGet, "/api/cargo/"+project+"/"+public+"/config.json", "", bare, nil)
		status(t, a, http.StatusOK, "")
		if err := json.Unmarshal(a.Body, &cfg); err != nil || cfg.AuthRequired {
			t.Fatalf("config.json of a public repository, read anonymously: %s", a.Body)
		}
	})

	t.Run("a publish is listed at once", func(t *testing.T) {
		e := e.at(t)
		// The repository's index on the endpoint of the publish and on another one is this registry; Cargo.toml names what the JSON leaves
		// out as this registry by its address (Q-CARGO-5751).
		core.Index = "sparse+" + api + "/"
		core.Deps = []cargotest.Dep{
			{Name: "zeta-log", Req: "^0.1", Rename: "log"},
			{Name: "acme_macros", Req: "=1.0.0", Kind: "dev", Registry: "sparse+" + api + "/"},
			{Name: "acme_derive", Req: "^1", Registry: "sparse+https://" + customersHost + base},
		}
		a := e.publish(e.tokA, cargotest.Publish(core))
		status(t, a, http.StatusOK, "")
		if !bytes.Contains(a.Body, []byte(`"other":[]`)) {
			t.Fatalf("the answer of a publish: %s", a.Body)
		}
		for _, c := range []cred{bearer, basic} {
			status(t, e.send(http.MethodGet, base+"ac/me/acme_core", e.tokC, c, nil), http.StatusOK, "")
		}
		a = e.get(e.tokC, "ac/me/acme_core")
		status(t, a, http.StatusOK, "")
		ls := lines(t, a.Body)
		sum := sha256.Sum256(cargotest.Crate(core))
		if len(ls) != 1 || ls[0].Vers != "1.0.0" || ls[0].Cksum != hex.EncodeToString(sum[:]) || len(ls[0].Deps) != 3 ||
			ls[0].Deps[0].Name != "log" || ls[0].Deps[0].Package != "zeta-log" || ls[0].Deps[1].Registry != "" || ls[0].Deps[2].Registry != "" ||
			a.Header.Get("Content-Type") != "text/plain; charset=utf-8" {
			t.Fatalf("the index file after a publish: %s %s", a.Header.Get("Content-Type"), a.Body)
		}
		a = e.get(e.tokC, "crates/acme_core/acme_core-1.0.0.crate")
		status(t, a, http.StatusOK, "")
		if !bytes.Equal(a.Body, cargotest.Crate(core)) {
			t.Fatal("the .crate served is not the one published")
		}
	})

	t.Run("the publish's refusals store nothing", func(t *testing.T) {
		e := e.at(t)
		bad := cargotest.Spec{Name: "acme_bad", Version: "1.0.0"}
		body := cargotest.Publish(bad)
		status(t, e.publish(e.tokA, body[:len(body)-1]), http.StatusBadRequest, "cargo_invalid_publish")
		wrong := bad
		wrong.Manifest = cargotest.Manifest(cargotest.Spec{Name: "acme_bad", Version: "1.0.1"})
		status(t, e.publish(e.tokA, cargotest.Publish(wrong)), http.StatusBadRequest, "cargo_manifest_mismatch")
		art := bad
		art.Deps = []cargotest.Dep{{Name: "acme_bin", Req: "^1", Artifact: []string{"bin"}}}
		status(t, e.publish(e.tokA, cargotest.Publish(art)), http.StatusBadRequest, "cargo_unsupported_dependency")
		status(t, e.publish(e.tokC, body), http.StatusForbidden, "forbidden")
		status(t, e.get(e.tokC, "ac/me/acme_bad"), http.StatusNotFound, "")
	})

	t.Run("a version is published once, in one spelling", func(t *testing.T) {
		e := e.at(t)
		a := e.publish(e.tokA, cargotest.Publish(core))
		status(t, a, http.StatusOK, "")
		if !bytes.Contains(a.Body, []byte("acme_core@1.0.0 is published with the same file")) {
			t.Fatalf("the answer of a repeat: %s", a.Body)
		}
		changed := core
		changed.Data = "//! another file\n"
		status(t, e.publish(e.tokA, cargotest.Publish(changed)), http.StatusConflict, "cargo_version_exists")
		build := core
		build.Version = "1.0.0+other"
		status(t, e.publish(e.tokA, cargotest.Publish(build)), http.StatusConflict, "cargo_version_exists")
		status(t, e.publish(e.tokA, cargotest.Publish(cargotest.Spec{Name: "Acme-Core", Version: "2.0.0"})), http.StatusConflict,
			"cargo_name_taken")
		status(t, e.get(e.tokC, "ac/me/acme-core"), http.StatusNotFound, "")
	})

	t.Run("the index revalidates and changes with a publish", func(t *testing.T) {
		e := e.at(t)
		a := e.get(e.tokC, "ac/me/acme_core")
		tag := a.Header.Get("ETag")
		if tag == "" || a.Header.Get("Cache-Control") != "no-cache" {
			t.Fatalf("the index file's validators: %v", a.Header)
		}
		status(t, e.get(e.tokC, "ac/me/acme_core", "If-None-Match", tag), http.StatusNotModified, "")
		status(t, e.publish(e.tokA, cargotest.Publish(core2)), http.StatusOK, "")
		a = e.get(e.tokC, "ac/me/acme_core", "If-None-Match", tag)
		status(t, a, http.StatusOK, "")
		if a.Header.Get("ETag") == tag || len(lines(t, a.Body)) != 2 {
			t.Fatalf("the index file after a second version: %s", a.Body)
		}
	})

	t.Run("yank and unyank", func(t *testing.T) {
		e := e.at(t)
		yank := base + "api/v1/crates/acme_core/1.0.0/yank"
		unyank := base + "api/v1/crates/acme_core/1.0.0/unyank"
		status(t, e.send(http.MethodDelete, yank, e.tokC, bare, nil), http.StatusForbidden, "forbidden")
		a := e.send(http.MethodDelete, yank, e.tokA, bare, nil)
		status(t, a, http.StatusOK, "")
		if string(a.Body) != `{"ok":true}` {
			t.Fatalf("the answer of a yank: %s", a.Body)
		}
		ls := lines(t, e.get(e.tokC, "ac/me/acme_core").Body)
		if len(ls) != 2 || !ls[0].Yanked || ls[1].Yanked {
			t.Fatalf("the lines after a yank: %+v", ls)
		}
		// The version's page shows the yank as the list does: the core names the version's repository to Describe, which reads the
		// yank by it (R-CARGO-012, R-API-085).
		v := e.st.Do(e.r, http.MethodGet, "/api/v1/packages/"+view.ID("cargo", "acme_core")+"/versions/1.0.0", e.tokC, nil)
		if v.Status != http.StatusOK || !strings.Contains(string(v.Body), `"yanked":{`) {
			t.Fatalf("the page of the yanked version: %d %s", v.Status, v.Body)
		}
		// A yanked version stays fetchable: a lock file that names it still builds (R-CARGO-012).
		status(t, e.get(e.tokC, "crates/acme_core/acme_core-1.0.0.crate"), http.StatusOK, "")
		status(t, e.send(http.MethodDelete, yank, e.tokA, bare, nil), http.StatusOK, "")
		status(t, e.send(http.MethodPut, unyank, e.tokA, bare, nil), http.StatusOK, "")
		if ls := lines(t, e.get(e.tokC, "ac/me/acme_core").Body); ls[0].Yanked {
			t.Fatalf("the lines after an unyank: %+v", ls)
		}
		status(t, e.send(http.MethodDelete, base+"api/v1/crates/acme_core/9.9.9/yank", e.tokA, bare, nil), http.StatusNotFound, "")
	})

	t.Run("search, owners and /me", func(t *testing.T) {
		e := e.at(t)
		status(t, e.publish(e.tokA, cargotest.Publish(other)), http.StatusOK, "")
		var s search
		a := e.get(e.tokC, "api/v1/crates?q=acme&per_page=1")
		status(t, a, http.StatusOK, "")
		if err := json.Unmarshal(a.Body, &s); err != nil || s.Meta.Total != 1 || len(s.Crates) != 1 || s.Crates[0].Name != "acme_core" ||
			s.Crates[0].MaxVersion != "1.1.0" || s.Crates[0].Description == nil || *s.Crates[0].Description != core2.Description {
			t.Fatalf("the search for acme: %s", a.Body)
		}
		a = e.get(e.tokC, "api/v1/crates?q=e&per_page=1")
		if err := json.Unmarshal(a.Body, &s); err != nil || s.Meta.Total != 2 || len(s.Crates) != 1 {
			t.Fatalf("a search of two crates, one per page: %s", a.Body)
		}
		// dave reads acme_* alone: the other crate is neither found nor counted, and its index file is not his (R-CARGO-014).
		a = e.get(e.tokD, "api/v1/crates?q=e")
		if err := json.Unmarshal(a.Body, &s); err != nil || s.Meta.Total != 1 || len(s.Crates) != 1 || s.Crates[0].Name != "acme_core" {
			t.Fatalf("the search of a caller who reads acme_*: %s", a.Body)
		}
		status(t, e.get(e.tokD, "ze/ta/zeta-log"), http.StatusNotFound, "")
		status(t, e.get(e.tokC, "ze/ta/zeta-log"), http.StatusOK, "")
		for _, m := range []string{http.MethodGet, http.MethodPut, http.MethodDelete} {
			a := e.send(m, base+"api/v1/crates/acme_core/owners", e.tokA, bare, []byte(`{"users":["carol"]}`))
			status(t, a, http.StatusForbidden, "forbidden")
			if !bytes.Contains(a.Body, []byte("no crate owners")) {
				t.Fatalf("%s owners: %s", m, a.Body)
			}
		}
		// The page cargo login prints is the same for every name: this private repository's, one no one has and one of a project no one has.
		for _, at := range []string{base, "/api/cargo/" + project + "/no-such-repository/", "/api/cargo/no-such-project/cargo-local/"} {
			a = e.send(http.MethodGet, at+"me", "", bare, nil)
			if a.Status != http.StatusSeeOther || !strings.HasSuffix(a.Header.Get("Location"), "/ui/user-settings/tokens") {
				t.Fatalf("%sme: %d %v", at, a.Status, a.Header)
			}
		}
	})

	t.Run("R_CARGO_025_AnEndpointServesOnlyTheVersionsItsRuleAdmits", func(t *testing.T) {
		e := e.at(t)
		acme := e.st.ServiceAccount("customer-acme")
		e.st.Policy("cargo-customer", []string{"read"}, []string{repo}, acme)
		tok := e.st.Token(acme, scope.Scope{Inherit: true, Endpoints: []string{"customers"}})
		rule := fmt.Sprintf(`{"name":"core-1-1","repository":%q,"packages":{"include":["acme_core"],"exclude":[]},`+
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
		a = customers("ac/me/acme_core")
		status(t, a, http.StatusOK, "")
		if ls := lines(t, a.Body); len(ls) != 1 || ls[0].Vers != "1.1.0" {
			t.Fatalf("the index file on customers: %s, want 1.1.0 alone", a.Body)
		}
		status(t, customers("crates/acme_core/acme_core-1.0.0.crate"), http.StatusNotFound, "")
		status(t, customers("crates/acme_core/acme_core-1.1.0.crate"), http.StatusOK, "")
		status(t, customers("ze/ta/zeta-log"), http.StatusNotFound, "")
		var s search
		if a := customers("api/v1/crates?q=e"); json.Unmarshal(a.Body, &s) != nil || s.Meta.Total != 1 || s.Crates[0].MaxVersion != "1.1.0" {
			t.Fatalf("the search on customers: %d %s", a.Status, a.Body)
		}
		if ls := lines(t, e.get(e.tokC, "ac/me/acme_core").Body); len(ls) != 2 {
			t.Fatalf("the default endpoint lists %d versions, want both", len(ls))
		}
	})

	t.Run("R_CARGO_023_TheViewReadsTheCrateItsDependenciesAndItsDescription", func(t *testing.T) {
		e := e.at(t)
		v := e.st.Do(e.r, http.MethodGet, "/api/v1/packages/"+view.ID("cargo", "acme_core")+"/versions/1.0.0", e.tokC, nil)
		if v.Status != http.StatusOK || !strings.Contains(string(v.Body), `"name":"log","package":"zeta-log","req":"^0.1","kind":"normal"`) ||
			!strings.Contains(string(v.Body), `"kind":"dev"`) || !strings.Contains(string(v.Body), `"checksum":"`) {
			t.Fatalf("version 1.0.0: %d %s", v.Status, v.Body)
		}
		l := e.st.Do(e.r, http.MethodGet, "/api/v1/packages?format=cargo&q=core+of+acme", e.tokC, nil)
		if !strings.Contains(string(l.Body), `"name":"acme_core"`) {
			t.Errorf("the search by description: %d %s", l.Status, l.Body)
		}
	})

	t.Run("R_CARGO_024_ACrateThatRequiresAVersionIsItsDependent", func(t *testing.T) {
		e := e.at(t)
		d := e.st.Do(e.r, http.MethodGet, "/api/v1/packages/"+view.ID("cargo", "zeta_log")+"/versions/0.1.0/dependents", e.tokC, nil)
		if d.Status != http.StatusOK || !strings.Contains(string(d.Body), `"name":"acme_core"`) ||
			!strings.Contains(string(d.Body), `"version":"1.0.0"`) || !strings.Contains(string(d.Body), `"holds":"yes"`) {
			t.Fatalf("the dependents of zeta_log 0.1.0: %d %s", d.Status, d.Body)
		}
	})
}
