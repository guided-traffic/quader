//go:build integration

package cargovirtual

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/formats/cargo/cargotest"
	"github.com/guided-traffic/quader/internal/formats/cargo/names"
	"github.com/guided-traffic/quader/test/cargostub"
	"github.com/guided-traffic/quader/test/integration/testenv"
)

// Integration, area cargovirtual: one installation, two local members and a remote member of the stub in two virtual repositories, one
// with the first local member as its deploy target, the other public (R-CARGO-019, R-CARGO-020, the search of R-CARGO-014, auth-required
// of R-CARGO-003). Seven crate versions of about 300 bytes on the stub and four published in the test. The subtests run in order: the
// restricted caller reads what the first stored.
func TestR_CARGO_019_R_CARGO_020_AVirtualRegistryMergesItsMembers(t *testing.T) {
	e := newEnv(t)
	// hello 1.0.0 in both local members and the stub, with different bytes; dual-name in the second member, which the stub serves as
	// dual_name. The administrator manages the members, so the shadowing check lets these first publishes pass.
	first100 := cargotest.Spec{Name: "hello", Version: "1.0.0", Data: "first"}
	for _, p := range []struct {
		repo string
		spec cargotest.Spec
	}{
		{first, first100},
		{second, cargotest.Spec{Name: "hello", Version: "1.0.0", Data: "second"}},
		{second, cargotest.Spec{Name: "dual-name", Version: "1.0.0"}},
	} {
		if a := e.publish(p.repo, e.admin, p.spec); a.Status != http.StatusOK {
			t.Fatalf("the publish of %s %s to %s: %d %.300s", p.spec.Name, p.spec.Version, p.repo, a.Status, a.Body)
		}
	}

	t.Run("R-CARGO-019 each version comes from the first member that has it, its .crate from that member", func(t *testing.T) {
		e := e.at(t)
		idx := index(t, e.do(http.MethodGet, all, names.IndexPath("hello"), e.admin, nil))
		if got := versions(idx); got != "1.0.0 2.0.0 3.0.0" {
			t.Fatalf("the merged index file lists %s, want 1.0.0 2.0.0 3.0.0", got)
		}
		sum := sha256.Sum256(cargotest.Crate(first100))
		if got := idx["1.0.0"].Cksum; got != hex.EncodeToString(sum[:]) {
			t.Errorf("1.0.0's cksum is %s, want the first member's", got)
		}
		if a := e.do(http.MethodGet, all, names.CratePath("hello", "1.0.0"), e.admin, nil); a.Status != http.StatusOK ||
			!bytes.Equal(a.Body, cargotest.Crate(first100)) {
			t.Errorf("1.0.0's .crate: %d, %d bytes, want the first member's", a.Status, len(a.Body))
		}
		if a := e.do(http.MethodGet, all, names.CratePath("hello", "2.0.0"), e.admin, nil); a.Status != http.StatusOK ||
			!bytes.Equal(a.Body, crate("hello", "2.0.0").Body) {
			t.Errorf("2.0.0's .crate: %d, %d bytes, want the stub's", a.Status, len(a.Body))
		}
		if n := e.requests(cargostub.KindCrate, "hello-1.0.0.crate"); n != 0 {
			t.Errorf("the stub was asked %d times for 1.0.0's .crate, which a local member holds", n)
		}
	})

	t.Run("R-CARGO-019 a caller who may not fill the remote member sees what it stored", func(t *testing.T) {
		e := e.at(t)
		if got := versions(index(t, e.do(http.MethodGet, all, names.IndexPath("hello"), e.carol, nil))); got != "1.0.0 2.0.0" {
			t.Errorf("carol's merged index file lists %s, want the locals' 1.0.0 and the stored 2.0.0", got)
		}
	})

	t.Run("R-CARGO-019 the first member's spelling is the crate's", func(t *testing.T) {
		e := e.at(t)
		if a := e.do(http.MethodGet, all, names.IndexPath("dual_name"), e.admin, nil); a.Status != http.StatusNotFound {
			t.Errorf("the stub's spelling dual_name, which the second member holds as dual-name: %d %.300s, want 404", a.Status, a.Body)
		}
		if got := versions(index(t, e.do(http.MethodGet, all, names.IndexPath("dual-name"), e.admin, nil))); got != "1.0.0" {
			t.Errorf("dual-name lists %s, want the second member's 1.0.0 alone", got)
		}
	})

	t.Run("R-CARGO-020 a publish through the virtual repository lands in its deploy target", func(t *testing.T) {
		e := e.at(t)
		// A dependency that names the virtual repository's index is one of the same registry: its line names no registry.
		api := e.config(all)
		spec := cargotest.Spec{Name: "acme_tools", Version: "1.0.0", Deps: []cargotest.Dep{{Name: "hello", Req: "^1", Kind: "normal", Registry: "sparse+" + api + "/"}}}
		if a := e.publish(all, e.dave, spec); a.Status != http.StatusOK {
			t.Fatalf("the publish through the virtual repository: %d %.300s", a.Status, a.Body)
		}
		idx := index(t, e.do(http.MethodGet, first, names.IndexPath("acme_tools"), e.admin, nil))
		if l := idx["1.0.0"]; len(l.Deps) != 1 || l.Deps[0].Registry != "" {
			t.Errorf("the target's line has the dependencies %+v, want hello of the same registry", l.Deps)
		}
		// The first member claims acme_*: the merge is its crate alone, and the stub's 9.9.9 is never asked.
		if got := versions(index(t, e.do(http.MethodGet, all, names.IndexPath("acme_tools"), e.admin, nil))); got != "1.0.0" {
			t.Errorf("the merged index file lists %s, want the published 1.0.0 alone", got)
		}
		if n := e.requests(cargostub.KindIndex, "/acme_tools"); n != 0 {
			t.Errorf("the stub was asked %d times for acme_tools, which the first member claims", n)
		}
	})

	t.Run("R-CARGO-020 a yank and an unyank through the virtual repository change the deploy target", func(t *testing.T) {
		e := e.at(t)
		for _, c := range []struct {
			method, verb string
			yanked       bool
		}{{http.MethodDelete, "yank", true}, {http.MethodPut, "unyank", false}} {
			if a := e.do(c.method, all, "api/v1/crates/acme_tools/1.0.0/"+c.verb, e.dave, nil); a.Status != http.StatusOK {
				t.Fatalf("the %s: %d %.300s", c.verb, a.Status, a.Body)
			}
			if got := index(t, e.do(http.MethodGet, all, names.IndexPath("acme_tools"), e.admin, nil))["1.0.0"].Yanked; got != c.yanked {
				t.Errorf("after the %s the merged line says yanked %v", c.verb, got)
			}
		}
	})

	t.Run("R-CARGO-020 a virtual repository without a deploy target refuses a write", func(t *testing.T) {
		e := e.at(t)
		if a := e.publish(readOnly, e.admin, cargotest.Spec{Name: "acme_tools", Version: "1.1.0"}); a.Status != http.StatusMethodNotAllowed {
			t.Errorf("a publish: %d %.300s, want 405", a.Status, a.Body)
		}
		if a := e.do(http.MethodDelete, readOnly, "api/v1/crates/acme_tools/1.0.0/yank", e.admin, nil); a.Status != http.StatusMethodNotAllowed {
			t.Errorf("a yank: %d %.300s, want 405", a.Status, a.Body)
		}
	})

	t.Run("R-CARGO-020 R-REPO-048 a first publish through the virtual repository meets the shadowing check over both spellings", func(t *testing.T) {
		e := e.at(t)
		a := e.publish(all, e.dave, cargotest.Spec{Name: "core_kit", Version: "0.1.0"})
		if a.Status != http.StatusForbidden || code(a) != "shadows_remote_package" {
			t.Errorf("a first publish of a crate the remote member serves as core-kit: %d %.300s, want 403 shadows_remote_package", a.Status, a.Body)
		}
	})

	t.Run("R-CARGO-014 the search names each crate once, the first member's, and nothing a claim keeps away", func(t *testing.T) {
		e := e.at(t)
		got := search(t, e.do(http.MethodGet, all, "api/v1/crates?q=acme", e.admin, nil))
		if got.names != "acme_tools" || got.total != 1 {
			t.Errorf("the search for acme: %+v, want acme_tools alone and counted alone: acme_extra is the claim's", got)
		}
		got = search(t, e.do(http.MethodGet, all, "api/v1/crates?q=hello", e.admin, nil))
		if got.names != "hello" || got.max != "1.0.0" || got.total != 1 {
			t.Errorf("the search for hello: %+v, want hello once with the first member's 1.0.0, counted once though three members hold it", got)
		}
		// The first member's version as a copy of an upstream's: the crate is shown as the remote member's upstream names it.
		mark := func(upstream bool) {
			e.st.Exec(`UPDATE package_versions v SET upstream = $2 FROM packages p JOIN repositories r ON r.id = p.repo_id
				WHERE v.package_id = p.id AND r.key = $1 AND p.name = 'hello'`, first, upstream)
		}
		mark(true)
		defer mark(false)
		got = search(t, e.do(http.MethodGet, all, "api/v1/crates?q=hello", e.admin, nil))
		if got.names != "hello" || got.max != "3.0.0" || got.total != 1 {
			t.Errorf("the search for hello, the first member's a copy: %+v, want hello once with the stub's 3.0.0", got)
		}
	})

	t.Run("R-CARGO-014 a caller who reads some crates of the members searches them through the virtual repository", func(t *testing.T) {
		e := e.at(t)
		if got := search(t, e.do(http.MethodGet, all, "api/v1/crates?q=hello", e.narrow, nil)); got.names != "hello" || got.max != "1.0.0" {
			t.Errorf("narrow's search for hello: %+v, want hello with the first member's 1.0.0", got)
		}
		if got := search(t, e.do(http.MethodGet, all, "api/v1/crates?q=dual", e.narrow, nil)); got.names != "" {
			t.Errorf("narrow's search for dual names %q, want nothing: narrow may not read dual-name", got.names)
		}
	})

	t.Run("R-CARGO-003 a public virtual repository over members that are not public says auth-required", func(t *testing.T) {
		e := e.at(t)
		if a := e.do(http.MethodGet, readOnly, "config.json", "", nil); a.Status != http.StatusUnauthorized {
			t.Fatalf("config.json read anonymously: %d %.300s, want 401, since no member is public", a.Status, a.Body)
		}
		a := e.do(http.MethodGet, readOnly, "config.json", e.carol, nil)
		var c struct {
			AuthRequired bool `json:"auth-required"`
		}
		if a.Status != http.StatusOK || json.Unmarshal(a.Body, &c) != nil || !c.AuthRequired {
			t.Errorf("config.json with a token: %d %.300s, want auth-required, so that Cargo sends the token on every read", a.Status, a.Body)
		}
	})
}

// config is the api of a repository's config.json.
func (e *tenv) config(repo string) string {
	e.t.Helper()
	a := e.do(http.MethodGet, repo, "config.json", e.admin, nil)
	var c struct{ API string }
	if a.Status != http.StatusOK || json.Unmarshal(a.Body, &c) != nil || c.API == "" {
		e.t.Fatalf("config.json: %d %.300s", a.Status, a.Body)
	}
	return c.API
}

// hits is a search answer as the tests read it: the names in order, the first crate's max_version and the total.
type hits struct {
	names, max string
	total      int
}

func search(t *testing.T, a testenv.Answer) hits {
	t.Helper()
	var p struct {
		Crates []struct {
			Name       string `json:"name"`
			MaxVersion string `json:"max_version"`
		} `json:"crates"`
		Meta struct {
			Total int `json:"total"`
		} `json:"meta"`
	}
	if a.Status != http.StatusOK || json.Unmarshal(a.Body, &p) != nil {
		t.Fatalf("the search: %d %.300s", a.Status, a.Body)
	}
	var out hits
	var ns []string
	for _, c := range p.Crates {
		ns = append(ns, c.Name)
	}
	out.names, out.total = strings.Join(ns, " "), p.Meta.Total
	if len(p.Crates) > 0 {
		out.max = p.Crates[0].MaxVersion
	}
	return out
}
