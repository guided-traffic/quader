//go:build integration

package rubygemsremote

import (
	"bytes"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/auth/scope"
	"github.com/guided-traffic/quader/internal/formats/rubygems/gemtest"
	"github.com/guided-traffic/quader/internal/packages/view"
	"github.com/guided-traffic/quader/test/integration/testenv"
	"github.com/guided-traffic/quader/test/rubygemsstub"
)

// TestR_GEMS_015_ARemoteOfRubygemsOrg: one installation, the stub as rubygems.org and two remotes of it, one with delivery rules. The
// subtests run in order on the same stub, each building on what the one before stored.
func TestR_GEMS_015_ARemoteOfRubygemsOrg(t *testing.T) {
	e := newEnv(t)
	const remote, ruled = "gems-remote", "gems-ruled"
	e.repo(remote)
	e.repo(ruled)
	// R-CUR-001: a rule that refuses the gem blocked, and one that refuses acme 1.1.0, in the format's canon (R-CUR-006).
	e.st.DeliveryRule(ruled, testenv.PackageRule("blocked", "block"))
	e.st.DeliveryRule(ruled, testenv.VersionRule("acme", "1.1.0", "block"))
	v100, v110 := version("acme", "1.0.0"), version("acme", "1.1.0")
	e.stub.Publish("acme", v100, v110)
	e.stub.Publish("blocked", version("blocked", "1.0.0"))
	lost := version("lost", "1.0.0")
	lost.Missing = true
	e.stub.Publish("lost", lost)
	tampered := version("tampered", "1.0.0")
	tampered.Tampered = true
	e.stub.Publish("tampered", tampered)
	e.stub.Publish("broken", version("broken", "1.0.0"))
	e.stub.Fail("broken", http.StatusInternalServerError)
	pusher := catalogueRepos(e)
	unreadRepos(e)
	reader := e.st.User("narrow")
	e.st.Policy("gems-narrow", []string{"read"}, []string{remote}, reader)
	e.st.Exec(`INSERT INTO authz_policy_pattern (policy_id, dimension, mode, pattern)
		SELECT id, 'package', 'include', 'acme' FROM authz_policy WHERE name = 'gems-narrow'`)
	narrow := e.st.Token(reader, scope.Default())
	e.start()

	// R-GEMS-015, Q-GEMS-17: versions, info and names are read from index.rubygems.org, an info file twice with one request; a path of
	// the index asked of the files host would be counted as other.
	t.Run("the index is read from the index host once per period", func(t *testing.T) {
		e := e.at(t)
		for range 2 {
			a := e.get(remote, "info/acme")
			status(t, a, http.StatusOK, "info/acme")
			if !bytes.Equal(a.Body, e.stub.Info("acme")) {
				t.Fatalf("info/acme %q, want the upstream's %q", a.Body, e.stub.Info("acme"))
			}
		}
		if n := e.requests(rubygemsstub.KindInfo, "info/acme"); n != 1 {
			t.Errorf("two reads of info/acme asked the upstream %d times, want 1", n)
		}
		a := e.get(remote, "names")
		status(t, a, http.StatusOK, "names")
		if string(a.Body) != "---\nacme\nblocked\nbroken\nlost\ntampered\n" {
			t.Errorf("names %q", a.Body)
		}
		if n := e.stub.Counts().OfKind("other", ""); n != 0 {
			t.Errorf("%d requests to a path of the wrong host: %+v", n, e.stub.Counts().Entries)
		}
	})

	// R-GEMS-015, R-GEMS-017: a .gem and its .rz are fetched once, the .gem held to its line's checksum.
	t.Run("a .gem and its .rz are fetched once", func(t *testing.T) {
		e := e.at(t)
		for range 2 {
			a := e.get(remote, gemPath("acme", "1.0.0"))
			status(t, a, http.StatusOK, "the .gem")
			if !bytes.Equal(a.Body, v100.Body) {
				t.Fatalf("the .gem differs from the upstream's")
			}
			status(t, e.get(remote, "quick/Marshal.4.8/acme-1.0.0.gemspec.rz"), http.StatusOK, "the .rz")
		}
		if g, rz := e.requests(rubygemsstub.KindGem, "acme-1.0.0.gem"), e.requests(rubygemsstub.KindRZ, "acme-1.0.0.gemspec.rz"); g != 1 || rz != 1 {
			t.Errorf("the .gem asked %d times and the .rz %d times, want once each", g, rz)
		}
		// Q-GEMS-55: the check the engine made reaches the format's commit, which records the .gem as checked.
		if n := e.st.Number(`SELECT count(*) FROM item_properties p JOIN items i ON i.id = p.item_id JOIN repositories r ON r.id = i.repo_id
		                      WHERE r.key = $1 AND i.path = $2 AND p.key = 'gem.unchecked'`, remote, gemPath("acme", "1.0.0")); n != 0 {
			t.Errorf("the .gem held to its line carries gem.unchecked")
		}
		e.st.CopiedOut(e.r, e.admin, "rubygems", remote, "acme", "1.0.0")
	})

	// R-GEMS-025: a .gem's fill writes what its version declares as a push does, from the specification the fill read: the rows of
	// its runtime dependency and its Ruby, and the version's page names the dependency. One gem of a few kilobytes, no request beyond
	// its info and its .gem.
	t.Run("a .gem's fill writes its version's dependencies and Ruby", func(t *testing.T) {
		e := e.at(t)
		e.stub.Publish("linked", rubygemsstub.Version{Version: "1.0.0", Body: gemtest.Gem(gemtest.Spec{
			Name: "linked", Version: "1.0.0", RequiredRuby: []string{">= 3.2"}, Deps: []gemtest.Dep{{Name: "rack", Req: []string{"~> 3.0"}}},
		})})
		status(t, e.get(remote, gemPath("linked", "1.0.0")), http.StatusOK, "the .gem of linked")
		of := func(table, cols string) string {
			return e.st.Text(`SELECT coalesce(string_agg(`+cols+`, '; '), '') FROM `+table+` x JOIN package_versions pv ON pv.id = x.version_id
				JOIN packages p ON p.id = pv.package_id WHERE p.repo_id = $1 AND p.name = 'linked'`, e.repoID(remote))
		}
		if got := of("package_dependencies", `x.name || ' ' || x.kind || ' ' || x.range`); got != "rack runtime ~> 3.0" {
			t.Errorf("the dependencies of linked 1.0.0: %q", got)
		}
		if got := of("package_runtimes", `x.product || ' ' || x.declared`); got != "ruby >= 3.2" {
			t.Errorf("the runtimes of linked 1.0.0: %q", got)
		}
		a := e.st.Do(e.r, http.MethodGet, "/api/v1/packages/"+url.PathEscape(view.ID("rubygems", "linked"))+"/versions/1.0.0", e.admin, nil)
		status(t, a, http.StatusOK, "the page of linked 1.0.0")
		if want := `"dependencies":[{"name":"rack","requirement":"~\u003e 3.0","type":"runtime"}]`; !strings.Contains(string(a.Body), want) {
			t.Errorf("the page of linked 1.0.0 lacks %s: %.600s", want, a.Body)
		}
	})

	// R-GEMS-003, R-GEMS-004, R-GEMS-015: a file is served under the name the upstream lists, its content address or the gem's own spelling
	// of its platform, and its row keeps that name; today's spelling is no file of the upstream's, 404 without a request, and a file at an
	// address that is not its bytes' is 502. The version's page names the platforms and no address, and that file by its label
	// (R-GEMS-024). Four gems of 4 KB.
	t.Run("a .gem at a content address and one under the gem's own spelling", func(t *testing.T) {
		e := e.at(t)
		file := func(platform string, ruby ...string) rubygemsstub.Version {
			return rubygemsstub.Version{Version: "1.0.0", Body: gemtest.Gem(gemtest.Spec{Name: "native", Version: "1.0.0", Platform: platform, RequiredRuby: ruby})}
		}
		darwin, old, stray := file("arm64-darwin", "~> 4.0.0"), file("mswin32"), file("x86_64-linux")
		sum := sha256.Sum256(darwin.Body)
		darwin.Part, darwin.BuiltFor = hex.EncodeToString(sum[:4]), "arm64-darwin"
		old.Part = "mswin32"
		stray.Part, stray.BuiltFor = "0123abcd", "x86_64-linux"
		e.stub.Publish("native", darwin, old, stray)
		for _, v := range []rubygemsstub.Version{darwin, old} {
			a := e.get(remote, gemPath("native", "1.0.0-"+v.Part))
			if status(t, a, http.StatusOK, "native at "+v.Part); !bytes.Equal(a.Body, v.Body) {
				t.Errorf("native at %s differs from the upstream's", v.Part)
			}
		}
		status(t, e.get(remote, gemPath("native", "1.0.0-x86-mswin32")), http.StatusNotFound, "native under today's spelling")
		if n := e.requests(rubygemsstub.KindGem, "native-1.0.0-x86-mswin32.gem"); n != 0 {
			t.Errorf("a name info does not list was asked %d times", n)
		}
		status(t, e.get(remote, gemPath("native", "1.0.0-0123abcd")), http.StatusBadGateway, "native at the address of other bytes")
		if got, want := e.st.Text(`SELECT string_agg(platform, ' ' ORDER BY platform = 'mswin32') FROM rubygems_files WHERE repo_id = $1 AND name_fold = 'native'`,
			e.repoID(remote)), darwin.Part+" mswin32"; got != want {
			t.Errorf("the rows of native name %q, want %q", got, want)
		}
		if a := e.get(remote, "info/native"); !bytes.Equal(a.Body, e.stub.Info("native")) {
			t.Errorf("info/native %q, want the upstream's %q", a.Body, e.stub.Info("native"))
		}
		a := e.st.Do(e.r, http.MethodGet, "/api/v1/packages/"+url.PathEscape(view.ID("rubygems", "native"))+"/versions?include=platforms", e.admin, nil)
		if status(t, a, http.StatusOK, "the versions of native"); !strings.Contains(string(a.Body), `"platforms":["arm64-darwin","mswin32"]`) {
			t.Errorf("the versions of native name other platforms: %.600s", a.Body)
		}
		// The page's files and the folder name the file at an address by what it is built for, the other by its path alone (Q-UI-2625).
		for what, path := range map[string]string{
			"the page of native 1.0.0": "/api/v1/packages/" + url.PathEscape(view.ID("rubygems", "native")) + "/versions/1.0.0",
			"the folder gems":          reposPath + "/" + remote + "/children?path=gems",
		} {
			a := e.st.Do(e.r, http.MethodGet, path, e.admin, nil)
			status(t, a, http.StatusOK, what)
			if n := strings.Count(string(a.Body), `"label":`); n != 1 || !strings.Contains(string(a.Body), `"label":"arm64-darwin, Ruby 4.0"`) {
				t.Errorf("%s has %d labels, want the one of the file at an address: %.900s", what, n, a.Body)
			}
		}

		// Another gem of the same name in another spelling (R-GEMS-003): its row, its page and its delete are its own.
		jruby := rubygemsstub.Version{Version: "1.0.0", Body: gemtest.Gem(gemtest.Spec{Name: "Native", Version: "1.0.0", Platform: "java", RequiredRuby: []string{"~> 3.4.0"}})}
		sum = sha256.Sum256(jruby.Body)
		jruby.Part, jruby.BuiltFor = hex.EncodeToString(sum[:4]), "java"
		e.stub.Publish("Native", jruby)
		p := gemPath("Native", "1.0.0-"+jruby.Part)
		status(t, e.get(remote, p), http.StatusOK, "the .gem of Native")
		a = e.st.Do(e.r, http.MethodGet, "/api/v1/packages/"+url.PathEscape(view.ID("rubygems", "Native"))+"/versions/1.0.0", e.admin, nil)
		if status(t, a, http.StatusOK, "the page of Native 1.0.0"); !strings.Contains(string(a.Body), `"label":"java, Ruby 3.4"`) ||
			!strings.Contains(string(a.Body), `"platform":"java"`) || strings.Contains(string(a.Body), "darwin") {
			t.Errorf("the page of Native 1.0.0: %.900s", a.Body)
		}
		status(t, e.st.Do(e.r, http.MethodDelete, reposPath+"/"+remote+"/items?path="+url.QueryEscape(p), e.admin, nil), http.StatusNoContent, "the delete of Native")
		if got, want := e.st.Text(`SELECT string_agg(g.name || ' ' || f.state, ', ' ORDER BY g.name COLLATE "C", f.platform) || '; ' ||
				(SELECT string_agg(p.name, ', ') FROM package_versions v JOIN packages p ON p.id = v.package_id WHERE p.repo_id = $1 AND lower(p.name) = 'native')
			FROM rubygems_files f JOIN rubygems_gems g USING (repo_id, name_fold) WHERE f.repo_id = $1 AND lower(g.name) = 'native'`,
			e.repoID(remote)), "Native deleted, native live, native live; native"; got != want {
			t.Errorf("after the delete of Native the rows and the versions are %q, want %q", got, want)
		}
	})

	// R-GEMS-003, R-GEMS-004, Q-GEMS-52540: a version the gem writes with a hyphen is listed as the version before it and the rest as the last
	// part, and its file is stored so beside the release's: two rows and one version of two files, whose properties name that version, and
	// info lists each once. Two gems of 4 KB.
	t.Run("a .gem whose version is written with a hyphen", func(t *testing.T) {
		e := e.at(t)
		release := version("hyphen", "1.0.0")
		beta := rubygemsstub.Version{Version: "1.0.0", Part: "beta.1", Body: gemtest.Gem(gemtest.Spec{Name: "hyphen", Version: "1.0.0-beta.1"})}
		e.stub.Publish("hyphen", beta, release)
		for p, want := range map[string][]byte{gemPath("hyphen", "1.0.0-beta.1"): beta.Body, gemPath("hyphen", "1.0.0"): release.Body} {
			for range 2 {
				if a := e.get(remote, p); a.Status != http.StatusOK || !bytes.Equal(a.Body, want) {
					t.Fatalf("%s: %d %.300s", p, a.Status, a.Body)
				}
			}
		}
		if n := e.requests(rubygemsstub.KindGem, "hyphen-1.0.0-beta.1.gem"); n != 1 {
			t.Errorf("the .gem was asked %d times, want once", n)
		}
		if got := e.st.Text(`SELECT string_agg(version || ' ' || platform, ', ' ORDER BY platform) FROM rubygems_files WHERE repo_id = $1 AND name_fold = 'hyphen'`,
			e.repoID(remote)); got != "1.0.0 beta.1, 1.0.0 ruby" {
			t.Errorf("the rows are %q", got)
		}
		if got := e.st.Text(`SELECT string_agg(v.version || ' ' || i.path || ' ' || pr.value, ', ' ORDER BY i.path) FROM items i JOIN package_versions v ON v.id = i.version_id
				JOIN item_properties pr ON pr.item_id = i.id AND pr.key = 'gem.version' WHERE i.repo_id = $1 AND i.path LIKE 'gems/hyphen-%'`,
			e.repoID(remote)); got != "1.0.0 gems/hyphen-1.0.0-beta.1.gem 1.0.0, 1.0.0 gems/hyphen-1.0.0.gem 1.0.0" {
			t.Errorf("the versions and properties are %q", got)
		}
		if a := e.get(remote, "info/hyphen"); !bytes.Equal(a.Body, e.stub.Info("hyphen")) {
			t.Errorf("info/hyphen %q, want the upstream's %q", a.Body, e.stub.Info("hyphen"))
		}
	})

	// R-GEMS-017, Q-GEMS-20: a .gem whose bytes differ from its line is 502 and stored nowhere; the next read asks again.
	t.Run("a .gem that differs from its line is refused", func(t *testing.T) {
		e := e.at(t)
		p := gemPath("tampered", "1.0.0")
		for range 2 {
			status(t, e.get(remote, p), http.StatusBadGateway, "the tampered .gem")
		}
		if n := e.items(remote, p); n != 0 {
			t.Errorf("the tampered .gem is stored as %d items", n)
		}
		if n := e.requests(rubygemsstub.KindGem, "tampered-1.0.0.gem"); n != 2 {
			t.Errorf("the tampered .gem asked %d times, want 2: a refused file is not remembered as present", n)
		}
	})

	// R-GEMS-015, Q-GEMS-41: the store's 403 of a .gem or a .rz is the file's absence, a 404 remembered for the negative period; a .gem
	// its gem's info does not list is 404 without a request for it.
	t.Run("the store's 403 is an absence", func(t *testing.T) {
		e := e.at(t)
		for range 2 {
			status(t, e.get(remote, gemPath("lost", "1.0.0")), http.StatusNotFound, "the lost .gem")
			status(t, e.get(remote, "quick/Marshal.4.8/acme-9.9.9.gemspec.rz"), http.StatusNotFound, "an unknown .rz")
			status(t, e.get(remote, gemPath("acme", "9.9.9")), http.StatusNotFound, "a .gem info does not list")
		}
		if g, rz := e.requests(rubygemsstub.KindGem, "lost-1.0.0.gem"), e.requests(rubygemsstub.KindRZ, "acme-9.9.9.gemspec.rz"); g != 1 || rz != 1 {
			t.Errorf("the absent .gem asked %d times and the .rz %d times, want once each", g, rz)
		}
		if n := e.requests(rubygemsstub.KindGem, "acme-9.9.9.gem"); n != 0 {
			t.Errorf("a .gem info does not list was asked %d times", n)
		}
	})

	// An upstream's 500 of an info file the remote never stored is the gateway's failure; an unknown gem's 404 is remembered.
	t.Run("an upstream's failure and an unknown gem", func(t *testing.T) {
		e := e.at(t)
		status(t, e.get(remote, "info/broken"), http.StatusBadGateway, "info/broken")
		for range 2 {
			status(t, e.get(remote, "info/nothing"), http.StatusNotFound, "info/nothing")
		}
		if n := e.requests(rubygemsstub.KindInfo, "info/nothing"); n != 1 {
			t.Errorf("an unknown gem asked %d times, want 1", n)
		}
	})

	// R-GEMS-016, Q-GEMS-18, Q-GEMS-44: versions grows by its tail, the stored file is served to a client by a Range with its own
	// Repr-Digest, and after the upstream rewrote it the refresh fetches it whole.
	t.Run("versions grows by its tail and is fetched whole after a rewrite", func(t *testing.T) {
		e := e.at(t)
		a := e.get(remote, "versions")
		status(t, a, http.StatusOK, "versions")
		if !bytes.Equal(a.Body, e.stub.Versions()) {
			t.Fatalf("versions %q, want the upstream's %q", a.Body, e.stub.Versions())
		}
		// narrow, who reads acme alone, is served versions filtered and kept, and later the tail it lacks of it (Q-GEMS-28260).
		ofNarrow := func(want int, hdr ...string) testenv.Answer {
			t.Helper()
			a := e.st.Do(e.r, http.MethodGet, "/api/rubygems/"+project+"/"+remote+"/versions", narrow, nil, hdr...)
			status(t, a, want, "narrow's versions")
			return a
		}
		own := ofNarrow(http.StatusOK)
		if etag := own.Header.Get("ETag"); etag == "" || etag == a.Header.Get("ETag") || !strings.Contains(string(own.Body), "\nacme 1.0.0,1.1.0 ") ||
			strings.Count(string(own.Body), "\n") != 3 {
			t.Errorf("narrow's versions: %v\n%s", own.Header, own.Body)
		}
		ofNarrow(http.StatusNotModified, "If-None-Match", own.Header.Get("ETag"))
		status(t, e.get(remote, "versions", "If-None-Match", own.Header.Get("ETag")), http.StatusOK, "versions with narrow's ETag")
		e.stub.Publish("acme", version("acme", "1.2.0"))
		e.expire(remote)
		a = e.get(remote, "versions")
		status(t, a, http.StatusOK, "versions after the append")
		if !bytes.Equal(a.Body, e.stub.Versions()) {
			t.Fatalf("versions after the append %q, want %q", a.Body, e.stub.Versions())
		}
		if n := e.answered(rubygemsstub.KindVersions, http.StatusPartialContent); n != 1 {
			t.Errorf("the upstream answered %d tails, want 1", n)
		}
		sum := sha256.Sum256(a.Body)
		if got, want := a.Header.Get("Repr-Digest"), "sha-256=:"+base64.StdEncoding.EncodeToString(sum[:])+":"; got != want {
			t.Errorf("Repr-Digest %q, want %q", got, want)
		}
		tail := e.get(remote, "versions", "Range", "bytes="+strconv.Itoa(len(a.Body)-20)+"-")
		status(t, tail, http.StatusPartialContent, "a client's tail")
		if !bytes.Equal(tail.Body, a.Body[len(a.Body)-20:]) || tail.Header.Get("Repr-Digest") != a.Header.Get("Repr-Digest") {
			t.Errorf("the tail %q %v", tail.Body, tail.Header)
		}
		status(t, e.get(remote, "versions", "If-None-Match", a.Header.Get("ETag")), http.StatusNotModified, "versions with its ETag")
		rest := ofNarrow(http.StatusPartialContent, "Range", "bytes="+strconv.Itoa(len(own.Body)-1)+"-", "If-None-Match", own.Header.Get("ETag"))
		if got := string(own.Body[:len(own.Body)-1]) + string(rest.Body); got != string(ofNarrow(http.StatusOK).Body) || !strings.Contains(got, "\nacme 1.2.0 ") {
			t.Errorf("narrow's copy with the tail of the grown versions:\n%s", got)
		}

		whole := e.answered(rubygemsstub.KindVersions, http.StatusOK)
		e.stub.Rewrite(time.Date(2027, 1, 1, 0, 0, 0, 0, time.UTC))
		e.expire(remote)
		a = e.get(remote, "versions")
		status(t, a, http.StatusOK, "versions after the rewrite")
		if !bytes.Equal(a.Body, e.stub.Versions()) {
			t.Fatalf("versions after the rewrite %q, want %q", a.Body, e.stub.Versions())
		}
		if n := e.answered(rubygemsstub.KindVersions, http.StatusOK) - whole; n != 1 {
			t.Errorf("the rewritten versions was fetched whole %d times, want 1", n)
		}
	})

	// R-GEMS-016, Q-GEMS-21: a version the upstream drops stays in info while the remote holds its .gem, in its stored line's form.
	t.Run("info keeps the line of a stored version the upstream dropped", func(t *testing.T) {
		e := e.at(t)
		e.stub.Remove("acme", "1.0.0")
		e.expire(remote)
		a := e.get(remote, "info/acme")
		status(t, a, http.StatusOK, "info/acme")
		if want := string(e.stub.Info("acme")) + rubygemsstub.Line(v100) + "\n"; string(a.Body) != want {
			t.Errorf("info/acme %q, want %q", a.Body, want)
		}
	})

	// R-CUR-001, Q-GEMS-43: a remote whose rule refuses a gem serves versions and names without it, and neither its info nor its .gem;
	// a refused version leaves its gem's info and its .gem is not fetched. A refusal is 403 not_allowed_in_repository with where to ask.
	t.Run("a delivery rule", func(t *testing.T) {
		e := e.at(t)
		a := e.get(ruled, "versions")
		status(t, a, http.StatusOK, "versions")
		if bytes.Contains(a.Body, []byte("\nblocked ")) || !bytes.Contains(a.Body, []byte("\nacme ")) {
			t.Errorf("versions of the ruled remote %q", a.Body)
		}
		a = e.get(ruled, "names")
		status(t, a, http.StatusOK, "names")
		if strings.Contains(string(a.Body), "blocked") {
			t.Errorf("names of the ruled remote %q", a.Body)
		}
		gems := e.requests(rubygemsstub.KindGem, ".gem")
		refused(t, e.get(ruled, "info/blocked"), "info/blocked")
		refused(t, e.get(ruled, gemPath("blocked", "1.0.0")), "the blocked .gem")
		a = e.get(ruled, "info/acme")
		status(t, a, http.StatusOK, "info/acme")
		if strings.Contains(string(a.Body), "\n1.1.0 ") || !strings.Contains(string(a.Body), "\n1.2.0 ") {
			t.Errorf("info/acme of the ruled remote %q", a.Body)
		}
		refused(t, e.get(ruled, gemPath("acme", "1.1.0")), "the refused version's .gem")
		if n := e.requests(rubygemsstub.KindGem, ".gem") - gems; n != 0 {
			t.Errorf("a refused .gem was asked %d times", n)
		}
	})

	catalogueCases(t, e, pusher)
	unreadCases(t, e)
}

// refused checks a delivery rule's refusal: 403 with the code not_allowed_in_repository first, as gem prints it (R-GEMS-007).
func refused(t *testing.T, a testenv.Answer, what string) {
	t.Helper()
	if a.Status != http.StatusForbidden || !strings.HasPrefix(string(a.Body), "not_allowed_in_repository: ") {
		t.Errorf("%s: %d %.200s, want 403 not_allowed_in_repository", what, a.Status, a.Body)
	}
}
