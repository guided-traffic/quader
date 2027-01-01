//go:build integration

package conanremote

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/backup/fixup"
	"github.com/guided-traffic/quader/internal/config"
	"github.com/guided-traffic/quader/internal/formats/conan/conantest"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres"
	"github.com/guided-traffic/quader/internal/packages/view"
	"github.com/guided-traffic/quader/test/conanstub"
	"github.com/guided-traffic/quader/test/integration/testenv"
)

// Integration, area conanremote: one installation, two remotes over the stub and a local repository, recipes of one header and one binary of one file. The stub's
// counts show what the remote asked, the rows what it stored.
func TestR_CONAN_017_To_R_CONAN_020_ARemoteReadsAConanRepository(t *testing.T) {
	const (
		before, after         = "2026-12-01T10:00:00.250+0000", "2026-12-02T10:00:00.500+0000"
		beforeText, afterText = "2026-12-01T10:00:00.250000Z", "2026-12-02T10:00:00.500000Z"
		ref                   = "v2/conans/acme-core/1.0.0/_/_"
	)
	e := newEnv(t)
	dated := func(rev, at string) string { return `{"revision":"` + rev + `","time":"` + at + `"}` }
	core := conantest.Recipe("acme-core/1.0.0", "one").With("metadata/build.log", []byte("built once\n"))
	binary := conantest.Binary(core, "Linux", "one")
	bad, misstated := conantest.Recipe("acme-bad/1.0.0", "one"), conantest.Recipe("acme-misstated/1.0.0", "one")
	for _, r := range []conantest.Revision{
		core, binary, conantest.Recipe("acme-core/1.1.0", "one"), bad.With("conanfile.py", []byte("import os\n")), misstated,
	} {
		e.stub.Add("hub", conanstub.Revision{Revision: r, Time: before})
	}
	e.stub.State("hub", misstated.Path("conanmanifest.txt"), strings.Repeat("0", 64))
	e.stub.Fail("denied", http.StatusUnauthorized)

	t.Run("an answer is fetched once within its period and rendered anew, and a 404 is remembered", func(t *testing.T) {
		e := e.at(t)
		for range 2 {
			e.want(remote, ref+"/latest", http.StatusOK, dated(core.RRev, beforeText))
			e.want(remote, core.Dir()+"/search", http.StatusOK, `{"`+binary.PkgID+`":{"content":"[settings]\narch=x86_64\nos=Linux\n"}}`)
			e.refused(remote, "v2/conans/acme-none/1.0.0/_/_/latest", http.StatusNotFound, "not_found")
		}
		for _, p := range []string{ref + "/latest", core.Dir() + "/search", "v2/conans/acme-none/1.0.0/_/_/latest"} {
			if n := e.asked(p); n != 1 {
				t.Errorf("%s was asked %d times, want once within its period", p, n)
			}
		}
	})

	t.Run("a file is fetched once after its revision's manifest, and the files make the version", func(t *testing.T) {
		e := e.at(t)
		for _, r := range []conantest.Revision{core, binary} {
			for _, f := range r.Without("metadata/build.log").Files {
				for range 2 {
					e.want(remote, r.Path(f.Name), http.StatusOK, string(f.Data))
				}
				if n := e.asked(r.Path(f.Name)); n != 1 {
					t.Errorf("%s was asked %d times, want once", f.Name, n)
				}
			}
		}
		if n := e.st.Number(`SELECT count(*) FROM conan_revisions WHERE repo_id = $1 AND state = 'complete' AND revised_at = $2::timestamptz`,
			e.repoID(remote), beforeText); n != 2 {
			t.Errorf("%d complete revisions at the upstream's time, want the recipe's and the binary's", n)
		}
		if n := e.st.Number(`SELECT count(*) FROM package_versions v JOIN packages p ON p.id = v.package_id JOIN items i ON i.id = v.lead_item_id
			WHERE p.repo_id = $1 AND p.name = 'acme-core' AND v.version = '1.0.0' AND i.path = $2`, e.repoID(remote), core.Stored("conanfile.py")); n != 1 {
			t.Errorf("%d versions with conanfile.py as their lead, want one", n)
		}
	})

	t.Run("a file that is not its revision's, or not the one its answer states, is 502 and not stored, as a 401 of the upstream is", func(t *testing.T) {
		e := e.at(t)
		e.refused(remote, bad.Path("conanfile.py"), http.StatusBadGateway, "upstream_integrity_mismatch")
		e.refused(remote, misstated.Path("conanmanifest.txt"), http.StatusBadGateway, "upstream_integrity_mismatch")
		if a, b := e.items(bad.Stored("conanfile.py")), e.items(misstated.Stored("conanmanifest.txt")); a != 0 || b != 0 {
			t.Errorf("%d and %d items of the refused files, want none", a, b)
		}
		e.refused(denied, ref+"/latest", http.StatusBadGateway, "upstream_auth_failed")
		e.refused(denied, "v2/conans/search?q=acme-core/*", http.StatusBadGateway, "upstream_auth_failed")
	})

	t.Run("a file below metadata/ is read again after the period", func(t *testing.T) {
		e := e.at(t)
		p := core.Path("metadata/build.log")
		for range 2 {
			e.want(remote, p, http.StatusOK, "built once\n")
		}
		if n := e.asked(p); n != 1 {
			t.Errorf("the log was asked %d times, want once within its period", n)
		}
		e.stub.Add("hub", conanstub.Revision{Revision: core.With("metadata/build.log", []byte("built twice\n")), Time: before})
		e.expire()
		e.want(remote, p, http.StatusOK, "built twice\n")
	})

	t.Run("the search is kept for a minute, and the held references answer for an upstream that cannot", func(t *testing.T) {
		e := e.at(t)
		const p = "v2/conans/search?q=acme-core/*"
		for range 2 {
			e.want(remote, p, http.StatusOK, `{"results":["acme-core/1.0.0","acme-core/1.1.0"]}`)
		}
		if n := e.stub.Counts().OfKind(conanstub.KindSearch, "") - e.stub.Counts().Requests(http.MethodGet, "/denied/v2/conans/search"); n != 1 {
			t.Errorf("the search was asked %d times, want once within its minute", n)
		}
		e.stub.Fail("hub", http.StatusServiceUnavailable)
		e.expire()
		if a := e.get(remote, "v2/conans/search?q=acme*"); a.Status != http.StatusOK || string(a.Body) != `{"results":["acme-core/1.0.0"]}` ||
			!strings.Contains(a.Header.Get("Cache-Status"), "detail=partial") {
			t.Errorf("the search without the upstream: %d %s %v", a.Status, a.Body, a.Header)
		}
		e.stub.Fail("hub", 0)
	})

	t.Run("a copy into a local repository fetches what the remote lacks, and refuses a revision it cannot have whole", func(t *testing.T) {
		e := e.at(t)
		// The upstream's archives are compressed as its clients chose, and a build log lies beside the recipe: no client asked for either.
		const log = "metadata/logs/build.log"
		whole, part := conantest.Recipe("acme-whole/1.0.0", "one").Zstd("conan_sources"), conantest.Recipe("acme-part/1.0.0", "one")
		installed := conantest.Binary(whole, "Linux", "one").Zstd("conan_package")
		whole = whole.With(log, []byte("built once\n"))
		for _, r := range []conantest.Revision{whole, installed, part} {
			e.stub.Add("hub", conanstub.Revision{Revision: r, Time: before})
		}
		for _, r := range []conantest.Revision{whole, part} { // without the sources, as an install
			e.want(remote, r.Path("conanfile.py"), http.StatusOK, string(r.File("conanfile.py").Data))
		}
		e.want(remote, installed.Path("conaninfo.txt"), http.StatusOK, string(installed.File("conaninfo.txt").Data))
		copied := func(r conantest.Revision) testenv.Answer {
			dir := r.Ref.String() + "/_/_"
			return e.st.Do(e.r, http.MethodPost, "/api/v1/content/copy", e.alice, map[string]any{
				"source": map[string]string{"repository": project + "/" + remote, "path": dir},
				"target": map[string]string{"repository": project + "/" + promoted, "path": dir},
			})
		}
		if a := copied(whole); a.Status != http.StatusOK || !strings.Contains(string(a.Body), `"files":7`) {
			t.Errorf("the copy: %d %s, want the seven files of the recipe and its binary", a.Status, a.Body)
		}
		for _, r := range []conantest.Revision{whole, installed} {
			for _, f := range r.Files {
				e.want(promoted, r.Path(f.Name), http.StatusOK, string(f.Data))
			}
		}
		for path, want := range map[string]int64{
			whole.Path("conan_sources.tzst"): 1, whole.Path(log): 1, whole.Dir() + "/files": 1, // by the copy
			whole.Path("conan_sources.tgz"): 0, whole.Path("conan_export.tgz"): 0, installed.Path("conan_package.tgz"): 0, // the upstream lists none
		} {
			if n := e.asked(path); int64(n) != want {
				t.Errorf("%s was asked %d times, want %d", path, n, want)
			}
		}
		if n := e.st.Number(`SELECT count(*) FROM conan_files f JOIN conan_revisions r ON r.id = f.revision_id JOIN items i ON i.id = f.item_id
			WHERE r.repo_id = $1 AND f.path = $2 AND i.version_id IS NOT NULL`, e.repoID(promoted), log); n != 1 {
			t.Errorf("%d rows of the copied log at its revision and its version, want one", n)
		}
		// The build log is a document the remote stores and a file of the copy: whether every reader may be told its address goes from the
		// document's entry to the file, as it goes from file to file (remote-curation.md Q-CUR-93310). The stub is no preset, so the entry is set.
		public := conantest.Recipe("acme-public/1.0.0", "one").With(log, []byte("built in public\n"))
		e.stub.Add("hub", conanstub.Revision{Revision: public, Time: before})
		e.want(remote, public.Path("conanfile.py"), http.StatusOK, string(public.File("conanfile.py").Data))
		e.want(remote, public.Path(log), http.StatusOK, "built in public\n")
		e.st.Exec(`UPDATE remote_cache_entries SET upstream_public = true WHERE repo_id = $1 AND kind = 'metadata' AND blob_sha256 = sha256(convert_to('built in public'||chr(10), 'UTF8'))`, e.repoID(remote))
		if a := copied(public); a.Status != http.StatusOK || strings.Contains(string(a.Body), `"files":0,`) {
			t.Errorf("the copy of the public recipe: %d %s", a.Status, a.Body)
		}
		if got := e.st.Text(`SELECT string_agg(DISTINCT (i.blob_sha256 = sha256(convert_to('built in public'||chr(10), 'UTF8')))::text || ' ' || i.upstream_public::text, ', ')
			FROM items i JOIN package_versions v ON v.id = i.version_id JOIN packages p ON p.id = v.package_id
			WHERE i.repo_id = $1 AND p.name = 'acme-public' AND i.upstream_url <> ''`, e.repoID(promoted)); got != "false false, true true" {
			t.Errorf("the copied files, true for the log, with whether their address is public: %q", got)
		}
		// R-UI-299: a fetch the upstream fails says whose failure it was, and it is a row of the remote's tab Downloads, where its stages stand.
		e.stub.Fail("hub", http.StatusServiceUnavailable)
		if a := copied(part); a.Status != http.StatusOK || !strings.Contains(string(a.Body), `"files":0,`) || !strings.Contains(string(a.Body), `"side":"upstream"`) {
			t.Errorf("the copy while the upstream fails: %d %s", a.Status, a.Body)
		}
		rows := "/api/v1/projects/" + project + "/repositories/" + remote + "/downloads?origin=client&name=acme-part"
		testenv.WaitFor(t, "the copy's failed fetch is a row of the remote's downloads", 10*time.Second, func() bool {
			items, _ := e.st.Do(e.r, http.MethodGet, rows, e.alice, nil).JSON(t)["items"].([]any)
			if len(items) != 1 {
				return false
			}
			row, _ := items[0].(map[string]any)
			return row["state"] == "failed"
		})
		e.stub.Fail("hub", 0)
		e.expire()
		e.stub.Drop("hub", part)
		// A refused unit is a message of the copy's answer, each of its files with the code.
		if a := copied(part); a.Status != http.StatusOK || !strings.Contains(string(a.Body), `"files":0,`) ||
			!strings.Contains(string(a.Body), `"code":"conan_not_cached"`) || !strings.Contains(string(a.Body), "without its conan_sources.tgz") {
			t.Errorf("the copy of a recipe whose sources the upstream no longer has: %d %s", a.Status, a.Body)
		}
		e.refused(promoted, "v2/conans/acme-part/1.0.0/_/_/latest", http.StatusNotFound, "not_found")
	})

	t.Run("a revision the upstream dropped stays listed and served", func(t *testing.T) {
		e := e.at(t)
		next := conantest.Recipe("acme-core/1.0.0", "two")
		e.stub.Drop("hub", core)
		e.stub.Add("hub", conanstub.Revision{Revision: next, Time: after})
		e.expire()
		e.want(remote, ref+"/latest", http.StatusOK, dated(next.RRev, afterText))
		e.want(remote, ref+"/revisions", http.StatusOK, `{"revisions":[`+dated(next.RRev, afterText)+`,`+dated(core.RRev, beforeText)+`]}`)
		e.want(remote, core.Dir()+"/files", http.StatusOK, `{"files":{"conan_sources.tgz":{},"conanfile.py":{},"conanmanifest.txt":{}}}`)
		e.want(remote, binary.Path("conan_package.tgz"), http.StatusOK, string(binary.File("conan_package.tgz").Data))

		gone := func() int64 {
			return e.st.Number(`SELECT count(*) FROM version_upstream_gone g JOIN packages p ON p.id = g.package_id WHERE p.repo_id = $1 AND p.name = 'acme-core'`,
				e.repoID(remote))
		}
		if n := gone(); n != 0 {
			t.Errorf("%d versions marked while the upstream has the reference", n)
		}
		e.stub.Drop("hub", next)
		e.expire()
		e.want(remote, ref+"/latest", http.StatusOK, dated(core.RRev, beforeText))
		if n := gone(); n != 1 {
			t.Errorf("%d versions marked as gone from the upstream, want 1.0.0", n)
		}
	})

	t.Run("R_REPO_079 a held revision the upstream no longer lists carries the fact until it is listed again", func(t *testing.T) {
		e := e.at(t)
		const pair = "v2/conans/acme-pair/1.0.0/_/_"
		one, two := conantest.Recipe("acme-pair/1.0.0", "one"), conantest.Recipe("acme-pair/1.0.0", "two")
		e.stub.Add("hub", conanstub.Revision{Revision: one, Time: before}, conanstub.Revision{Revision: two, Time: after})
		for _, r := range []conantest.Revision{one, two} {
			e.want(remote, r.Path("conanfile.py"), http.StatusOK, string(r.File("conanfile.py").Data))
		}
		gone := func() map[string]bool {
			t.Helper()
			a := e.st.Do(e.r, http.MethodGet, "/api/v1/packages/"+view.ID("conan", "acme-pair")+"/versions/1.0.0", e.alice, nil)
			var v struct {
				UpstreamGone *struct{ At string } `json:"upstreamGone"`
				Metadata     struct {
					Revisions []struct {
						Revision     string
						UpstreamGone *struct{ At string } `json:"upstreamGone"`
					}
				}
			}
			if a.Status != http.StatusOK || json.Unmarshal(a.Body, &v) != nil || len(v.Metadata.Revisions) != 2 {
				t.Fatalf("the version: %d %.600s", a.Status, a.Body)
			}
			if v.UpstreamGone != nil {
				t.Errorf("the version is marked while its upstream lists a revision of it")
			}
			out := map[string]bool{}
			for _, r := range v.Metadata.Revisions {
				out[r.Revision] = r.UpstreamGone != nil && r.UpstreamGone.At != ""
			}
			return out
		}
		if g := gone(); g[one.RRev] || g[two.RRev] {
			t.Fatalf("marked while the upstream lists both: %v", g)
		}
		// The revisions a client lists after the period: the dropped one stays listed and is marked, with no request of Quader's own.
		e.stub.Drop("hub", one)
		e.expire()
		asked := e.stub.Counts().Total()
		e.want(remote, pair+"/revisions", http.StatusOK, `{"revisions":[`+dated(two.RRev, afterText)+`,`+dated(one.RRev, beforeText)+`]}`)
		if n := e.stub.Counts().Total() - asked; n != 1 {
			t.Errorf("the stub was asked %d times, want the revisions alone", n)
		}
		if g := gone(); !g[one.RRev] || g[two.RRev] {
			t.Errorf("after the upstream dropped one: %v, want it alone marked", g)
		}
		e.stub.Add("hub", conanstub.Revision{Revision: one, Time: before})
		e.expire()
		e.get(remote, pair+"/revisions")
		if g := gone(); g[one.RRev] || g[two.RRev] {
			t.Errorf("listed again: %v, want no mark", g)
		}
		// The 404 of a revision's files, which an install of that revision reads, takes it alone.
		e.stub.Drop("hub", one)
		e.expire()
		e.get(remote, one.Dir()+"/files")
		if g := gone(); !g[one.RRev] || g[two.RRev] {
			t.Errorf("after the 404 of its files: %v, want it alone marked", g)
		}
	})

	t.Run("the purge of a restore leaves nothing", func(t *testing.T) {
		e := e.at(t)
		tables := []string{"remote_cache_entries", "conan_revisions"}
		for _, tb := range tables {
			if e.count(tb) == 0 {
				t.Fatalf("no rows of %s before the purge", tb)
			}
		}
		loaded, err := config.Load(config.Options{Environ: e.st.Environ(), Command: config.CommandAdmin})
		if err != nil {
			t.Fatal(err)
		}
		db, err := postgres.Open(context.Background(), loaded.Config.Database, "conan-purge", meta.RoleWeb, testenv.Quiet())
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(db.Close)
		for _, p := range fixup.Purgers() {
			if p.Name == "conan-remote" {
				if err := p.Purge(context.Background(), db, fixup.Env{ExcludeRemoteCaches: true, Items: e.r.App.Items()}); err != nil {
					t.Fatalf("purge: %v", err)
				}
			}
		}
		for _, tb := range tables {
			if n := e.count(tb); n != 0 {
				t.Errorf("%d rows of %s left after the purge", n, tb)
			}
		}
		if n := e.items(core.Stored("conanfile.py")); n != 0 {
			t.Errorf("%d items of the recipe left after the purge", n)
		}
		e.refused(remote, ref+"/latest", http.StatusNotFound, "not_found")
	})

	catalogueCases(t, e)
}
