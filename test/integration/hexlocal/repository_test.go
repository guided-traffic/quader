//go:build integration

package hexlocal

import (
	"bytes"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/formats/hex/etf"
	"github.com/guided-traffic/quader/internal/formats/hex/hextest"
	"github.com/guided-traffic/quader/internal/formats/hex/registry"
	"github.com/guided-traffic/quader/test/integration/testenv"
)

// TestR_HEX_006_To_R_HEX_012_ALocalRepository: the publish as Mix 2.8.0 sends it answers 201 with its term, lists the release with both
// checksums and keeps a row; the same bytes again 201, other bytes 422 with replace=true too, a one-letter name 422 with its field, a
// reader 403 (R-HEX-008, R-HEX-010); a deploy by path lists the release, one to packages/x or to the installs file 422 hex_wrong_path
// (R-HEX-011); the
// token without a scheme, Bearer and Basic read the same caller, an empty Authorization and no credential are anonymous and hear the
// challenge for a name that exists and one that does not (R-HEX-007); each registry resource verifies with the repository's public_key
// and not with another repository's, answers 304 to its ETag (R-HEX-006, R-HEX-012); three releases with one in the trash list two, and a
// caller whose permission excludes the name gets 404 for it, its tarball and its documentation, and names and versions without it
// (R-HEX-012, R-HEX-025); the installs file is the same empty 200 to a reader, to an anonymous caller of the private repository and of a
// name that does not exist, and to a token that is no token, while the anonymous caller's next request hears the challenge (R-HEX-009,
// Q-HEX-113, Q-ARCH-1500); two reads of a package sign it once, a retirement between them makes the next read sign again, and a caller
// whose permission excludes the name never gets it (Q-HEX-117); a tarball answers with its ETag and 304 (R-HEX-004); paths that are no
// route answer 404 and the reindex 422 not_applicable (R-HEX-002). One installation, about fifty requests of tarballs of about 5 KB.
func TestR_HEX_006_To_R_HEX_012_ALocalRepository(t *testing.T) {
	e := newEnv(t)
	tiny := hextest.Spec{Name: "acme_tiny", Version: "0.1.0", Requirements: []string{"acme_base ~> 1.0 optional"}}
	tb := hextest.Build(tiny)

	t.Run("the publish as Mix sends it and each refusal", func(t *testing.T) {
		e := e.at(t)
		a := e.publish(e.alice, "acme_tiny", tb, "")
		m := term(t, a)
		if a.Status != http.StatusCreated {
			t.Fatalf("the publish: %d %v", a.Status, m)
		}
		if v, _ := m.Binary("version"); v != "0.1.0" {
			t.Fatalf("version %q", v)
		}
		if u, _ := m.Binary("url"); !strings.HasSuffix(u, base+"api/packages/acme_tiny/releases/0.1.0") {
			t.Fatalf("url %q", u)
		}
		if u, _ := m.Binary("html_url"); !strings.Contains(u, "acme_tiny") {
			t.Fatalf("html_url %q", u)
		}
		if n := e.releases("name = 'acme_tiny' AND version = '0.1.0' AND requirements::text LIKE '%acme_base%'"); n != 1 {
			t.Fatalf("the release row: %d", n)
		}
		// The same bytes again change nothing; other bytes of the version are refused, also with replace=true (Q-HEX-12).
		if a := e.publish(e.alice, "acme_tiny", tb, ""); a.Status != http.StatusCreated {
			t.Fatalf("the same bytes again: %d %v", a.Status, term(t, a))
		}
		changed := tiny
		changed.Note = "other bytes"
		for _, q := range []string{"replace=false", "replace=true"} {
			a := e.publish(e.alice, "acme_tiny", hextest.Build(changed), q)
			m := term(t, a)
			if msg, _ := m.Binary("message"); a.Status != http.StatusUnprocessableEntity || !strings.Contains(msg, "never replaced") {
				t.Fatalf("other bytes with %s: %d %v", q, a.Status, m)
			}
		}
		one := hextest.Build(hextest.Spec{Name: "a", Version: "1.0.0"})
		a = e.publish(e.alice, "a", one, "")
		m = term(t, a)
		fields, _ := m.Get("errors")
		fm, _ := fields.(etf.Map)
		if s, _ := fm.Binary("name"); a.Status != http.StatusUnprocessableEntity || s == "" {
			t.Fatalf("a name of one letter: %d %v", a.Status, m)
		}
		a = e.publish(e.carol, "acme_tiny", hextest.Build(hextest.Spec{Name: "acme_tiny", Version: "0.2.0"}), "")
		if st, _ := term(t, a).Get("status"); a.Status != http.StatusForbidden || st != int64(http.StatusForbidden) {
			t.Fatalf("a reader's publish: %d", a.Status)
		}
		if n := e.releases("true"); n != 1 {
			t.Fatalf("the refusals left %d rows, want 1", n)
		}
	})

	t.Run("a deploy by path", func(t *testing.T) {
		e := e.at(t)
		next := hextest.Build(hextest.Spec{Name: "acme_tiny", Version: "0.2.0"})
		if a := e.send(http.MethodPut, files+"tarballs/acme_tiny-0.2.0.tar", basic(e.alice), next); a.Status != http.StatusCreated {
			t.Fatalf("the deploy: %d %s", a.Status, a.Body)
		}
		for _, p := range []string{"packages/x", "installs/hex-1.x.csv"} {
			a := e.send(http.MethodPut, files+p, basic(e.alice), next)
			if a.Status != http.StatusUnprocessableEntity || !strings.Contains(string(a.Body), `"code":"hex_wrong_path"`) {
				t.Fatalf("a deploy to %s: %d %s", p, a.Status, a.Body)
			}
		}
	})

	t.Run("credentials and the challenge", func(t *testing.T) {
		e := e.at(t)
		var first []byte
		for _, auth := range []string{e.carol, "Bearer " + e.carol, basic(e.carol)} {
			a := e.send(http.MethodGet, base+"packages/acme_tiny", auth, nil)
			if a.Status != http.StatusOK || (first != nil && !bytes.Equal(a.Body, first)) {
				t.Fatalf("%s: %d, the same bytes %v", strings.SplitN(auth, " ", 2)[0], a.Status, first == nil || bytes.Equal(a.Body, first))
			}
			first = a.Body
		}
		for _, p := range []string{"packages/acme_tiny", "packages/acme_none", "names"} {
			for _, auth := range []string{"", " "} {
				a := e.send(http.MethodGet, base+p, auth, nil)
				if a.Status != http.StatusUnauthorized || a.Header.Get("WWW-Authenticate") != `Basic realm="quader"` {
					t.Fatalf("an anonymous GET of %s with %q: %d, challenge %q", p, auth, a.Status, a.Header.Get("WWW-Authenticate"))
				}
			}
		}
	})

	t.Run("the registry is signed with the repository's own key", func(t *testing.T) {
		e := e.at(t)
		pub, foreign := e.publicKey(repo), e.publicKey(other)
		a := e.get(repo, e.carol, "packages/acme_tiny")
		if _, err := registry.OpenRSA(a.Body, foreign, registry.DefaultLimits()); err == nil {
			t.Fatal("hex-local's packages/acme_tiny verifies with hex-other's key")
		}
		pkg, err := registry.DecodePackage(open(t, a, pub), registry.DefaultLimits())
		if err != nil {
			t.Fatal(err)
		}
		var versions []string
		for _, r := range pkg.Releases {
			versions = append(versions, r.Version)
			if len(r.OuterChecksum) != 32 || len(r.InnerChecksum) != 32 {
				t.Fatalf("%s: checksums of %d and %d bytes", r.Version, len(r.OuterChecksum), len(r.InnerChecksum))
			}
		}
		if pkg.Name != "acme_tiny" || pkg.Repository != "hexpm" || !slices.Equal(versions, []string{"0.1.0", "0.2.0"}) {
			t.Fatalf("packages/acme_tiny: %s of %s with %v", pkg.Name, pkg.Repository, versions)
		}
		if c := e.send(http.MethodGet, base+"packages/acme_tiny", e.carol, nil, "If-None-Match", a.Header.Get("ETag")); c.Status != http.StatusNotModified {
			t.Fatalf("the conditional read: %d", c.Status)
		}
		if names, err := registry.DecodeNames(open(t, e.get(repo, e.carol, "names"), pub), registry.DefaultLimits()); err != nil ||
			len(names.Packages) != 1 || names.Packages[0].Name != "acme_tiny" {
			t.Fatalf("names: %+v %v", names, err)
		}
	})

	t.Run("three releases, one in the trash, and a caller who reads one name", func(t *testing.T) {
		e := e.at(t)
		for _, v := range []string{"1.0.0", "1.1.0", "1.2.0"} {
			if a := e.publish(e.alice, "acme_trash", hextest.Build(hextest.Spec{Name: "acme_trash", Version: v}), ""); a.Status != http.StatusCreated {
				t.Fatalf("publish %s: %d %v", v, a.Status, term(t, a))
			}
		}
		items := "/api/v1/projects/" + project + "/repositories/" + repo + "/items?path=" + url.QueryEscape("tarballs/acme_trash-1.1.0.tar")
		if a := e.st.Do(e.r, http.MethodDelete, items, e.alice, nil); a.Status >= 300 {
			t.Fatalf("the delete: %d %s", a.Status, a.Body)
		}
		pub := e.publicKey(repo)
		pkg, err := registry.DecodePackage(open(t, e.get(repo, e.carol, "packages/acme_trash"), pub), registry.DefaultLimits())
		if err != nil {
			t.Fatal(err)
		}
		if len(pkg.Releases) != 2 || pkg.Releases[0].Version != "1.0.0" || pkg.Releases[1].Version != "1.2.0" {
			t.Fatalf("packages/acme_trash lists %+v", pkg.Releases)
		}
		vs, err := registry.DecodeVersions(open(t, e.get(repo, e.carol, "versions"), pub), registry.DefaultLimits())
		if err != nil {
			t.Fatal(err)
		}
		for _, p := range vs.Packages {
			if p.Name == "acme_trash" && !slices.Equal(p.Versions, []string{"1.0.0", "1.2.0"}) {
				t.Fatalf("versions names %v of acme_trash", p.Versions)
			}
		}
		// A version in the trash counts as held: its bytes again are refused while it lies there (Q-HEX-12).
		if a := e.publish(e.alice, "acme_trash", hextest.Build(hextest.Spec{Name: "acme_trash", Version: "1.1.0"}), ""); a.Status != http.StatusUnprocessableEntity {
			t.Fatalf("a publish of the trashed version: %d %v", a.Status, term(t, a))
		}
		// A permission of one name hides every other from all five resources (R-HEX-025).
		if a := e.api(http.MethodPost, e.alice, "packages/acme_trash/releases/1.0.0/docs", hextest.Docs([2]string{"index.html", "<h1>one</h1>"})); a.Status != http.StatusCreated {
			t.Fatalf("the documentation: %d %s", a.Status, a.Body)
		}
		for _, p := range []string{"packages/acme_trash", "tarballs/acme_trash-1.0.0.tar", "docs/acme_trash-1.0.0.tar.gz"} {
			if r, h := e.get(repo, e.carol, p).Status, e.get(repo, e.dave, p).Status; r != http.StatusOK || h != http.StatusNotFound {
				t.Fatalf("%s: %d to a reader of the repository, %d to one of acme_tiny alone; want 200 and 404", p, r, h)
			}
		}
		if vs, err = registry.DecodeVersions(open(t, e.get(repo, e.dave, "versions"), pub), registry.DefaultLimits()); err != nil ||
			len(vs.Packages) != 1 || vs.Packages[0].Name != "acme_tiny" {
			t.Fatalf("dave's versions: %+v %v", vs, err)
		}
		names, err := registry.DecodeNames(open(t, e.get(repo, e.dave, "names"), pub), registry.DefaultLimits())
		if err != nil || len(names.Packages) != 1 || names.Packages[0].Name != "acme_tiny" {
			t.Fatalf("dave's names: %+v %v", names, err)
		}
	})

	t.Run("a resource is signed once per input", func(t *testing.T) {
		e := e.at(t)
		e.put("acme_once", "0.1.0")
		e.put("acme_once", "0.2.0")
		// Every signature is a miss of the replica's rendition cache, which no other format uses here (Q-HEX-117).
		signs := func() float64 {
			return testenv.MetricValue(e.r.Metrics(t), `quader_cache_requests_total{cache="format_renditions",result="miss"}`)
		}
		before := signs()
		first := e.get(repo, e.carol, "packages/acme_once")
		second := e.get(repo, e.carol, "packages/acme_once")
		if n := signs() - before; first.Status != http.StatusOK || n != 1 || !bytes.Equal(first.Body, second.Body) ||
			second.Header.Get("ETag") != first.Header.Get("ETag") {
			t.Fatalf("two reads: %d, %v signatures, the same bytes %v", first.Status, n, bytes.Equal(first.Body, second.Body))
		}
		if a := e.api(http.MethodPost, e.alice, "packages/acme_once/releases/0.1.0/retire", retirement(t, "deprecated", "use 0.2.0")); a.Status != http.StatusNoContent {
			t.Fatalf("the retirement: %d %s", a.Status, a.Body)
		}
		before = signs()
		a := e.send(http.MethodGet, base+"packages/acme_once", e.carol, nil, "If-None-Match", first.Header.Get("ETag"))
		if n := signs() - before; a.Status != http.StatusOK || n != 1 || a.Header.Get("ETag") == first.Header.Get("ETag") {
			t.Fatalf("the read after the retirement: %d, %v signatures", a.Status, n)
		}
		pkg, err := registry.DecodePackage(open(t, a, e.publicKey(repo)), registry.DefaultLimits())
		if err != nil || len(pkg.Releases) != 2 || pkg.Releases[0].Retired == nil {
			t.Fatalf("the Package after the retirement: %+v %v", pkg.Releases, err)
		}
		// dave reads acme_tiny alone: neither the cached resource nor its ETag gives him acme_once.
		for _, etag := range []string{"", a.Header.Get("ETag")} {
			if d := e.send(http.MethodGet, base+"packages/acme_once", e.dave, nil, "If-None-Match", etag); d.Status != http.StatusNotFound {
				t.Fatalf("a caller whose permission excludes the name, If-None-Match %q: %d", etag, d.Status)
			}
		}
		if names, err := registry.DecodeNames(open(t, e.get(repo, e.dave, "names"), e.publicKey(repo)), registry.DefaultLimits()); err != nil ||
			slices.ContainsFunc(names.Packages, func(p registry.NamesPackage) bool { return p.Name == "acme_once" }) {
			t.Fatalf("dave's names: %+v %v", names, err)
		}
	})

	t.Run("the installs file and the paths that are no route", func(t *testing.T) {
		e := e.at(t)
		a := e.get(repo, e.carol, "installs/hex-1.x.csv")
		if a.Status != http.StatusOK || len(a.Body) != 0 || !strings.HasPrefix(a.Header.Get("Content-Type"), "text/csv") || a.Header.Get("ETag") == "" {
			t.Fatalf("the installs file: %d %q %s", a.Status, a.Body, a.Header.Get("Content-Type"))
		}
		// Mix reads it without a credential: the private repository, a name that does not exist and a token that is no token get the
		// reader's answer, given before the repository is looked up and without reading the credential (Q-HEX-113, Q-ARCH-1500).
		for _, c := range []struct{ key, auth string }{{repo, ""}, {"hex-none", ""}, {repo, "qdr_pat_" + "notatoken"}} {
			b := e.get(c.key, c.auth, "installs/hex-1.x.csv")
			if b.Status != a.Status || len(b.Body) != 0 || b.Header.Get("Content-Type") != a.Header.Get("Content-Type") || b.Header.Get("ETag") != a.Header.Get("ETag") {
				t.Fatalf("the installs file of %s with %q: %d %q %v", c.key, c.auth, b.Status, b.Body, b.Header)
			}
		}
		// The anonymous caller's next request of the same repository still hears the challenge (R-HEX-007).
		if b := e.get(repo, "", "names"); b.Status != http.StatusUnauthorized || b.Header.Get("WWW-Authenticate") != `Basic realm="quader"` {
			t.Fatalf("an anonymous names after the installs file: %d, challenge %q", b.Status, b.Header.Get("WWW-Authenticate"))
		}
		// A path that is no route declares no scheme, so the token is sent as Bearer: without a scheme it is no credential there, and the
		// caller hears the challenge (the dispatcher's rule for every format of the bare token, R-AUTH-001).
		for _, p := range []string{"tarballs/acme_tiny-0.1.0.tgz", "keys/intermediate", "repos/acme/packages/x", "api/oauth/token"} {
			if a := e.send(http.MethodGet, base+p, "Bearer "+e.carol, nil); a.Status != http.StatusNotFound {
				t.Fatalf("%s: %d", p, a.Status)
			}
		}
		a = e.get(repo, e.carol, "tarballs/acme_tiny-0.1.0.tar")
		if a.Status != http.StatusOK || !bytes.Equal(a.Body, tb) || a.Header.Get("ETag") == "" {
			t.Fatalf("the tarball: %d, ETag %q", a.Status, a.Header.Get("ETag"))
		}
		// rebar3 keeps a tarball by its ETag (R-HEX-004).
		if c := e.send(http.MethodGet, base+"tarballs/acme_tiny-0.1.0.tar", e.carol, nil, "If-None-Match", a.Header.Get("ETag")); c.Status != http.StatusNotModified {
			t.Fatalf("the tarball's conditional read: %d", c.Status)
		}
		if a := e.st.Do(e.r, http.MethodPost, "/api/v1/projects/"+project+"/repositories/"+repo+"/reindex", e.admin, nil); a.Status != http.StatusUnprocessableEntity {
			t.Fatalf("the reindex: %d %s", a.Status, a.Body)
		}
	})
}
