//go:build integration

package hexvirtual

import (
	"bytes"
	"crypto/sha256"
	"maps"
	"net/http"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/formats/hex/etf"
	"github.com/guided-traffic/quader/internal/formats/hex/hextest"
	"github.com/guided-traffic/quader/internal/formats/hex/registry"
	"github.com/guided-traffic/quader/test/hexstub"
	"github.com/guided-traffic/quader/test/integration/testenv"
)

// term decodes an answer below api/ as Mix does (R-HEX-008).
func term(t *testing.T, a testenv.Answer) etf.Map {
	t.Helper()
	v, err := etf.Decode(a.Body, etf.DefaultLimits())
	m, ok := v.(etf.Map)
	if err != nil || !ok {
		t.Fatalf("the answer is no map: %d %v %.300q", a.Status, err, a.Body)
	}
	return m
}

// Integration, area hexvirtual: one installation, three repositories, the stub with four releases, five tarballs beside them, about 5 KB
// each.
func TestR_HEX_019_And_R_HEX_020_OneRegistryOverALocalAndARemote(t *testing.T) {
	e := newEnv(t)
	docs := hextest.Docs([2]string{"index.html", "<h1>core</h1>"})
	ours, theirs, theirs11 := spec("acme_core", "1.0.0", "ours"), spec("acme_core", "1.0.0", "theirs"), spec("acme_core", "1.1.0", "theirs")
	core11 := hexstub.Release{Spec: theirs11, Docs: docs}
	e.stub.Add("main", hexstub.Release{Spec: theirs}, core11, hexstub.Release{Spec: spec("acme_tiny", "9.0.0", "theirs")},
		hexstub.Release{Spec: spec("acme_taken", "1.0.0", "theirs")})

	t.Run("a publish through the virtual is stored in the deploy target and served at once", func(t *testing.T) {
		e := e.at(t)
		// acme_taken is the upstream's: a writer who does not manage the member meets the shadowing check of its first publish.
		taken := e.do(http.MethodPost, all, "api/packages/acme_taken/releases", e.dev, hextest.Build(spec("acme_taken", "2.0.0", "ours")))
		if taken.Status != http.StatusForbidden {
			t.Errorf("a first publish of a name the remote serves: %d %.300q, want 403", taken.Status, taken.Body)
		}
		a := e.do(http.MethodPost, all, "api/packages/acme_core/releases", e.ops, hextest.Build(ours))
		if a.Status != http.StatusCreated {
			t.Fatalf("the publish: %d %.300q", a.Status, a.Body)
		}
		m := term(t, a)
		page, _ := m.Binary("html_url")
		address, _ := m.Binary("url")
		if !strings.Contains(page, "/packages/hex/acme_core") || !strings.HasSuffix(address, "/"+all+"/api/packages/acme_core/releases/1.0.0") {
			t.Errorf("html_url %q, url %q", page, address)
		}
		if a := e.do(http.MethodPost, all, "api/packages/acme_tiny/releases", e.dev, hextest.Build(spec("acme_tiny", "0.1.0", "ours"))); a.Status != http.StatusCreated {
			t.Fatalf("a developer's publish of the claimed name: %d %.300q", a.Status, a.Body)
		}
		if a := e.do(http.MethodPost, all, "api/packages/acme_tiny/releases", e.carol, hextest.Build(spec("acme_tiny", "0.2.0", "ours"))); a.Status/100 != 4 {
			t.Errorf("a reader's publish: %d", a.Status)
		}
		if n := e.st.Number(`SELECT count(*) FROM hex_releases h JOIN repositories r ON r.id = h.repo_id WHERE r.key = $1`, own); n != 2 {
			t.Errorf("the deploy target holds %d releases, want 2", n)
		}
	})

	t.Run("each release comes from one member and its tarball has the checksum the package names", func(t *testing.T) {
		e := e.at(t)
		p := e.pkg("acme_core", e.dev)
		for v, w := range map[string]struct {
			spec   hextest.Spec
			member string
		}{"1.0.0": {ours, own}, "1.1.0": {theirs11, hub}} {
			want := sha256.Sum256(hextest.Build(w.spec))
			a := e.get(all, tarball("acme_core", v), e.dev)
			if a.Status != http.StatusOK || !bytes.Equal(p[v].OuterChecksum, want[:]) || sha256.Sum256(a.Body) != want || from(a) != w.member {
				t.Errorf("%s: %d from %q, checksum %x; want %x of %s", v, a.Status, from(a), p[v].OuterChecksum, want, w.member)
			}
		}
		if len(p) != 2 {
			t.Errorf("the package lists %v", slices.Sorted(maps.Keys(p)))
		}
		if a := e.get(all, "docs/acme_core-1.1.0.tar.gz", e.dev); a.Status != http.StatusOK || !bytes.Equal(a.Body, docs) || from(a) != hub {
			t.Errorf("the documentation of the remote's release: %d from %q", a.Status, from(a))
		}
		if a := e.get(all, "docs/acme_core-1.0.0.tar.gz", e.dev); a.Status != http.StatusNotFound || e.asked("docs/acme_core-1.0.0.tar.gz") != 0 {
			t.Errorf("the documentation the local's release does not have: %d, want 404 and no request upstream", a.Status)
		}
		if n := e.asked(tarball("acme_core", "1.0.0")); n != 0 {
			t.Errorf("the upstream was asked %d times for a release the local holds", n)
		}
		if a := e.st.Do(e.r, http.MethodGet, "/files/"+project+"/"+all+"/"+tarball("acme_core", "1.0.0"), e.dev, nil); !bytes.Equal(a.Body, hextest.Build(ours)) {
			t.Errorf("the raw path: %d, %d bytes, want the tarball the package names", a.Status, len(a.Body))
		}
	})

	t.Run("a claimed name hides the remote's releases", func(t *testing.T) {
		e := e.at(t)
		if p := e.pkg("acme_tiny", e.dev); len(p) != 1 || p["0.1.0"].Version == "" {
			t.Errorf("the package lists %v", slices.Sorted(maps.Keys(p)))
		}
		if a := e.get(all, tarball("acme_tiny", "9.0.0"), e.dev); a.Status != http.StatusNotFound {
			t.Errorf("the remote's release of the claimed name: %d", a.Status)
		}
		if n := e.asked(tarball("acme_tiny", "9.0.0")); n != 0 {
			t.Errorf("the upstream was asked %d times for the claimed name's tarball", n)
		}
	})

	t.Run("names, versions and the information hold what the caller may read of the members", func(t *testing.T) {
		e := e.at(t)
		for who, c := range map[string]struct {
			token string
			want  map[string][]string
		}{
			"dev":   {e.dev, map[string][]string{"acme_core": {"1.0.0", "1.1.0"}, "acme_tiny": {"0.1.0"}}},
			"carol": {e.carol, map[string][]string{"acme_core": {"1.1.0"}}},
			"dave":  {e.dave, map[string][]string{"acme_core": {"1.0.0", "1.1.0"}}},
		} {
			if got := e.listed(c.token); !reflect.DeepEqual(got, c.want) {
				t.Errorf("%s reads %v, want %v", who, got, c.want)
			}
			releases, _ := term(t, e.get(all, "api/packages/acme_core", c.token)).Get("releases")
			if list, _ := releases.(etf.List); len(list) != len(c.want["acme_core"]) {
				t.Errorf("%s reads the information of %d releases, want %d", who, len(list), len(c.want["acme_core"]))
			}
		}
		if a := e.get(all, "packages/acme_tiny", e.dave); a.Status != http.StatusNotFound {
			t.Errorf("a name the permission leaves out: %d", a.Status)
		}
	})

	t.Run("a caller who may not read the local is served the remote's release and no claimed name", func(t *testing.T) {
		e := e.at(t)
		want := sha256.Sum256(hextest.Build(theirs))
		if p := e.pkg("acme_core", e.carol); !bytes.Equal(p["1.0.0"].OuterChecksum, want[:]) {
			t.Errorf("1.0.0 has the checksum %x, want the remote's %x", p["1.0.0"].OuterChecksum, want)
		}
		if a := e.get(all, tarball("acme_core", "1.0.0"), e.carol); sha256.Sum256(a.Body) != want || from(a) != hub {
			t.Errorf("the tarball: %d from %q", a.Status, from(a))
		}
		if a := e.get(all, "packages/acme_tiny", e.carol); a.Status != http.StatusNotFound || strings.Contains(string(a.Body), own) {
			t.Errorf("the claimed name: %d %.300q, want 404 that does not name the member", a.Status, a.Body)
		}
	})

	t.Run("a deploy by path, a documentation, a retirement and a revert act on the deploy target", func(t *testing.T) {
		e := e.at(t)
		b := hextest.Build(spec("acme_tiny", "0.3.0", "ours"))
		if a := e.st.Do(e.r, http.MethodPut, "/files/"+project+"/"+all+"/"+tarball("acme_tiny", "0.3.0"), e.dev, b); a.Status != http.StatusCreated {
			t.Fatalf("the deploy by path: %d %.300s", a.Status, a.Body)
		}
		release := "api/packages/acme_tiny/releases/0.3.0"
		if a := e.do(http.MethodPost, all, release+"/docs", e.dev, docs); a.Status != http.StatusCreated {
			t.Fatalf("the documentation: %d %.300q", a.Status, a.Body)
		}
		body, err := etf.Encode(etf.Map{{Key: "reason", Value: "deprecated"}, {Key: "message", Value: "use acme_core"}})
		if err != nil {
			t.Fatal(err)
		}
		if a := e.do(http.MethodPost, all, release+"/retire", e.dev, body); a.Status != http.StatusNoContent {
			t.Fatalf("the retirement: %d %.300q", a.Status, a.Body)
		}
		if r := e.pkg("acme_tiny", e.dev)["0.3.0"]; r.Retired == nil || r.Retired.Reason != registry.RetiredDeprecated {
			t.Errorf("the release is listed as %+v, want it retired", r)
		}
		if a := e.get(all, "docs/acme_tiny-0.3.0.tar.gz", e.dev); a.Status != http.StatusOK || !bytes.Equal(a.Body, docs) || from(a) != own {
			t.Errorf("the documentation read back: %d from %q", a.Status, from(a))
		}
		if a := e.do(http.MethodDelete, all, release, e.dev, nil); a.Status != http.StatusNoContent {
			t.Fatalf("the revert: %d %.300q", a.Status, a.Body)
		}
		if p := e.pkg("acme_tiny", e.dev); len(p) != 1 {
			t.Errorf("after the revert the package lists %v", slices.Sorted(maps.Keys(p)))
		}
		// 1.1.0 is the remote's alone: a write acts on the deploy target, which does not hold it.
		if a := e.do(http.MethodPost, all, "api/packages/acme_core/releases/1.1.0/retire", e.dev, body); a.Status != http.StatusNotFound {
			t.Errorf("a retirement of the remote's release: %d", a.Status)
		}
	})

	t.Run("a release found infected in its member is served from no other", func(t *testing.T) {
		e := e.at(t)
		sum := sha256.Sum256(hextest.Build(ours))
		e.st.Exec(`INSERT INTO malware_scan (sha256, state, signature, db_version, db_built_at, holder_repo_id, size, due, scanned_at, first_found_at)
			VALUES ($1, 'infected', 'Eicar-Test-Signature', 'main-62.daily-27841.bytecode-339', now(), 0, 1, false, now(), now())`, sum[:])
		if p := e.pkg("acme_core", e.dev); len(p) != 1 || p["1.1.0"].Version == "" {
			t.Errorf("the package lists %v, want the remote's 1.1.0 alone", slices.Sorted(maps.Keys(p)))
		}
		if got := e.listed(e.dev)["acme_core"]; !slices.Equal(got, []string{"1.1.0"}) {
			t.Errorf("versions lists %v", got)
		}
		if a := e.get(all, tarball("acme_core", "1.0.0"), e.dev); from(a) == hub {
			t.Error("the tarball of the infected release came from the remote")
		}
		e.st.Exec(`DELETE FROM malware_scan WHERE sha256 = $1`, sum[:])
	})

	t.Run("a remote that cannot be reached leaves what the members hold", func(t *testing.T) {
		e := e.at(t)
		e.stub.Fail("main", http.StatusInternalServerError)
		e.st.Exec(`UPDATE remote_cache_entries SET expires_at = now() - interval '1 hour', validated_at = now() - interval '2 hours' WHERE kind <> 'artifact'`)
		a := e.get(all, "packages/acme_core", e.dev)
		if a.Status != http.StatusOK || !strings.Contains(a.Header.Get("Cache-Status"), "partial") {
			t.Errorf("the package: %d, Cache-Status %q", a.Status, a.Header.Get("Cache-Status"))
		}
		if p := e.pkg("acme_core", e.dev); len(p) != 2 {
			t.Errorf("the package lists %v, want the local's release and the one the remote stores", slices.Sorted(maps.Keys(p)))
		}
		if a := e.get(all, "packages/acme_taken", e.dev); a.Status != http.StatusBadGateway {
			t.Errorf("a package only the failed remote could have: %d %.300s, want 502", a.Status, a.Body)
		}
	})
}
