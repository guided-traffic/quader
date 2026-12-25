//go:build integration

package goremote

import (
	"bytes"
	"net/http"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/test/gostub"
	"github.com/guided-traffic/quader/test/integration/testenv"
	"github.com/guided-traffic/quader/test/stubkit"
)

// want checks an answer's status and its one line of text/plain with the words of its detail (formats/go.md Q-GO-8).
func want(t *testing.T, a testenv.Answer, status int, words string) {
	t.Helper()
	body := string(a.Body)
	if a.Status != status || !strings.HasPrefix(a.Header.Get("Content-Type"), "text/plain") || strings.Count(strings.TrimSuffix(body, "\n"), "\n") > 0 ||
		!strings.Contains(body, words) {
		t.Fatalf("got %d %q (%s), want %d with %q", a.Status, body, a.Header.Get("Content-Type"), status, words)
	}
}

// Integration, area goremote: one installation, two remotes over the stub (one whose rule holds a version back), five modules of one file
// and one of 10,001 (R-GO-010, R-GO-011). The stub's counts show a list asked once per freshness period, a zip once, an absence once per negative period and
// a query once; the rows show the versions a fill gave rows. R-GO-013's cases run in the same installation (catalogue_test.go).
func TestR_GO_010_ARemoteSpeaksTheModuleProxyProtocolToItsUpstream(t *testing.T) {
	e := newEnv(t)
	e.repo("go-remote")
	e.repo("go-ruled")
	e.st.DeliveryRule("go-ruled", testenv.VersionRule(gostub.Hello, "v1.1.0", "block"))
	catalogueRepos(e)
	e.start()

	t.Run("R-GO-011 the list twice is asked once", func(t *testing.T) {
		e := e.at(t)
		for range 2 {
			if a := e.get("go-remote", gostub.Hello+"/@v/list"); a.Status != http.StatusOK || string(a.Body) != "v1.0.0\nv1.1.0\n" {
				t.Fatalf("the list: %d %q", a.Status, a.Body)
			}
		}
		if n := e.requests(gostub.KindList, gostub.Hello+"/@v/list"); n != 1 {
			t.Errorf("the stub was asked for the list %d times, want once within its 600 s", n)
		}
	})

	t.Run("a zip is fetched once, also from the storage host a redirect names", func(t *testing.T) {
		e := e.at(t)
		for _, m := range []string{gostub.Hello, gostub.Big} {
			for range 2 {
				if a := e.get("go-remote", m+"/@v/v1.0.0.zip"); a.Status != http.StatusOK || !bytes.Equal(a.Body, gostub.Zip(m, "v1.0.0", false)) {
					t.Fatalf("%s's zip: %d %.200q", m, a.Status, a.Body)
				}
			}
			if n := e.stub.Counts().Sum(func(en stubkit.Entry) bool {
				return stubkit.HostName(en.Host) == gostub.ProxyHost && en.Kind == gostub.KindZip && strings.HasSuffix(en.Path, m+"/@v/v1.0.0.zip")
			}); n != 1 {
				t.Errorf("the proxy was asked for %s's zip %d times, want once", m, n)
			}
		}
		if n := e.stub.Counts().OnHost(gostub.StorageHost); n != 1 {
			t.Errorf("the storage host was asked %d times, want once, after the proxy's redirect", n)
		}
		if v := e.versions("go-remote", gostub.Hello); v != "v1.0.0" {
			t.Errorf("the versions of %s: %q, want the fetched zip's", gostub.Hello, v)
		}
		if n := e.st.Number(`SELECT count(*) FROM gomod_versions WHERE module = $1 AND zip_hash LIKE 'h1:%' AND mod_hash LIKE 'h1:%'`, gostub.Hello); n != 1 {
			t.Errorf("%d rows of %s's hashes, want the zip's one", n, gostub.Hello)
		}
	})

	t.Run("a .mod fetched alone gives its version a row and fetches no zip", func(t *testing.T) {
		e := e.at(t)
		if a := e.get("go-remote", gostub.Hello+"/@v/v1.1.0.mod"); a.Status != http.StatusOK || !bytes.Equal(a.Body, gostub.Mod(gostub.Hello)) {
			t.Fatalf("the .mod: %d %q", a.Status, a.Body)
		}
		if v := e.versions("go-remote", gostub.Hello); v != "v1.0.0 v1.1.0" {
			t.Errorf("the versions of %s: %q, want the .mod's too", gostub.Hello, v)
		}
		if n := e.requests(gostub.KindZip, gostub.Hello+"/@v/v1.1.0.zip"); n != 0 {
			t.Errorf("the stub was asked for the zip of v1.1.0 %d times, want never", n)
		}
	})

	t.Run("R-GO-011 an absence is remembered, a 410 is one and a 500 is none", func(t *testing.T) {
		e := e.at(t)
		const absent = "gostub.example/pub/absent"
		for range 2 {
			want(t, e.get("go-remote", absent+"/@v/list"), http.StatusNotFound, "not_found")
		}
		if n := e.requests(gostub.KindList, absent+"/@v/list"); n != 1 {
			t.Errorf("the stub was asked for the absent module %d times, want once within the 600 s of an absence", n)
		}
		want(t, e.get("go-remote", gostub.Gone+"/@v/list"), http.StatusNotFound, "not_found")
		want(t, e.get("go-remote", gostub.Broken+"/@v/list"), http.StatusBadGateway, "upstream")
	})

	t.Run("R-GO-011 the .info of a query is passed through and kept", func(t *testing.T) {
		e := e.at(t)
		for range 2 {
			if a := e.get("go-remote", gostub.Hello+"/@v/master.info"); a.Status != http.StatusOK || !strings.Contains(string(a.Body), `"Version":"v1.0.0"`) {
				t.Fatalf("master.info: %d %q", a.Status, a.Body)
			}
		}
		if n := e.requests(gostub.KindInfo, "/@v/master.info"); n != 1 {
			t.Errorf("the stub was asked for master.info %d times, want once within the metadata period", n)
		}
	})

	t.Run("R-GO-011 a rule that holds v1.1.0 back leaves it out of the list and of @latest", func(t *testing.T) {
		e := e.at(t)
		if a := e.get("go-ruled", gostub.Hello+"/@v/list"); a.Status != http.StatusOK || string(a.Body) != "v1.0.0\n" {
			t.Errorf("the list: %d %q, want v1.0.0 alone", a.Status, a.Body)
		}
		if a := e.get("go-ruled", gostub.Hello+"/@latest"); a.Status != http.StatusOK || !strings.Contains(string(a.Body), `"Version":"v1.0.0"`) {
			t.Errorf("@latest: %d %q, want v1.0.0", a.Status, a.Body)
		}
		if a := e.get("go-ruled", gostub.Hello+"/@v/v1.1.0.zip"); a.Status != http.StatusForbidden {
			t.Errorf("the held-back zip: %d %q, want the rule's refusal", a.Status, a.Body)
		}
	})

	t.Run("R-GO-005 a zip of more than 10,000 files is fetched and stored", func(t *testing.T) {
		e := e.at(t)
		const many = "gostub.example/pub/many"
		v := gostub.Version{Version: "v1.0.0", Files: 10_000} // and its go.mod; 1.4 MB, the count is what is tested
		e.stub.Set(gostub.Module{Path: many, Versions: []gostub.Version{v}})
		if a := e.get("go-remote", many+"/@v/v1.0.0.zip"); a.Status != http.StatusOK || !bytes.Equal(a.Body, gostub.ZipOf(many, v)) {
			t.Fatalf("the zip: %d, %d bytes, %.200q", a.Status, len(a.Body), a.Body)
		}
		if v := e.versions("go-remote", many); v != "v1.0.0" {
			t.Errorf("the versions of %s: %q, want the fetched zip's", many, v)
		}
	})

	t.Run("a zip the go command would write anew is refused, not stored", func(t *testing.T) {
		e := e.at(t)
		want(t, e.get("go-remote", gostub.Folders+"/@v/v1.0.0.zip"), http.StatusBadGateway, "leaves out of a module zip")
		if v := e.versions("go-remote", gostub.Folders); v != "" {
			t.Errorf("the versions of %s: %q, want none", gostub.Folders, v)
		}
	})

	catalogueCases(t, e)

	// Last: the purge empties every Go remote of the installation.
	t.Run("a restore's purge empties the cache and the next fetch asks again", func(t *testing.T) {
		e := e.at(t)
		purgeAndRefetch(t, e, "go-remote")
	})
}
