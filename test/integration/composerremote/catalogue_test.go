//go:build integration

package composerremote

import (
	"context"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/auth/scope"
	"github.com/guided-traffic/quader/internal/formats/composer/composertest"
	"github.com/guided-traffic/quader/internal/jobs"
	"github.com/guided-traffic/quader/internal/mirror"
	"github.com/guided-traffic/quader/test/composerstub"
	"github.com/guided-traffic/quader/test/integration/testenv"
	"github.com/guided-traffic/quader/test/stubkit"
)

// The cases of R-COMPOSER-018 that only the stack shows, run in the installation of TestR_COMPOSER_014_… (remote_test.go): the search the
// upstream's packages.json names, asked through the management API, a mirror pass of the package its include names, and the shadowing
// check of a local's first upload over a package a remote serves. The repositories are written before the replica starts
// (catalogueRepos); the cases run after the remote's own (catalogueCases). Archives of a few hundred bytes, search pages of two hits.

const reposPath = "/api/v1/projects/" + project + "/repositories"

// catalogueRepos writes the stub's packages of these cases: a registry with a search and five packages, a mirror of acme/hello alone,
// whose first pass the test starts, and a local beside a remote of the stub in a virtual repository. The virtual's rows are written as
// data, before the replica starts: the shadowing check reads the stored members alone (R-REPO-048). It returns the token of a user who
// may upload to the local.
func catalogueRepos(e *tenv) (uploader string) {
	e.t.Helper()
	e.stub.SetRegistry("searching", composerstub.Registry{Search: true})
	for _, n := range []string{"acme/alpha", "acme/beta", "acme/gamma", "acme/delta", "other/thing"} {
		e.stub.SetPackage("searching", n, version(n, "1.0.0"))
	}
	e.repo("composer-search", "searching")
	e.stub.SetPackage("mirror", "acme/hello", version("acme/hello", "1.0.0"), version("acme/hello", "1.1.0"), version("acme/hello", "dev-main"))
	e.stub.SetPackage("mirror", "acme/other", version("acme/other", "1.0.0"))
	e.repo("composer-mirror", "mirror")
	e.st.Exec(`UPDATE repositories SET config = jsonb_set(jsonb_set(config, '{remote,mode}', '"mirror"'), '{remote,mirror}',
		jsonb_build_object('concurrency', 1, 'include', jsonb_build_array('acme/hello'))) WHERE key = $1`, "composer-mirror")
	e.st.Exec(`INSERT INTO mirror_state (repo_id, next_pass_at) SELECT id, now() + interval '1 hour' FROM repositories WHERE key = $1`, "composer-mirror")
	e.stub.SetPackage("shadow", "acme/core", version("acme/core", "1.0.0"))
	e.st.Repository("composer-local", "local", "composer", "")
	e.repo("composer-shadow", "shadow")
	e.st.Repository("composer-v", "virtual", "composer", "")
	for i, m := range []string{"composer-local", "composer-shadow"} {
		e.st.Exec(`INSERT INTO virtual_members (virtual_id, position, member_id)
			SELECT v.id, $2, m.id FROM repositories v, repositories m WHERE v.key = $1 AND m.key = $3`, "composer-v", i, m)
	}
	alice := e.st.User("alice")
	e.st.Policy("alice-uploads", []string{"read", "deploy"}, []string{"composer-local"}, alice)
	return e.st.Token(alice, scope.Default())
}

// hitNames are the names of a search page's hits, and its cursor.
func hitNames(t *testing.T, a testenv.Answer) (names []string, cursor string) {
	t.Helper()
	if a.Status != http.StatusOK {
		t.Fatalf("search: %d %.300s", a.Status, a.Body)
	}
	body := a.JSON(t)
	hits, _ := body["hits"].([]any)
	for _, h := range hits {
		names = append(names, h.(map[string]any)["name"].(string))
	}
	cursor, _ = body["nextCursor"].(string)
	return names, cursor
}

// catalogueCases are the subtests of R-COMPOSER-018 over the repositories of catalogueRepos.
func catalogueCases(t *testing.T, e *tenv, uploader string) {
	t.Run("R-COMPOSER-018 the search of packages.json pages through its next, and a package's name is found first", func(t *testing.T) {
		e := e.at(t)
		search := func(q, cursor string) testenv.Answer {
			p := reposPath + "/composer-search/upstream/search?limit=3&q=" + url.QueryEscape(q)
			if cursor != "" {
				p += "&cursor=" + url.QueryEscape(cursor)
			}
			return e.st.Do(e.r, http.MethodGet, p, e.admin, nil)
		}
		caps := e.st.Do(e.r, http.MethodGet, reposPath+"/composer-search/upstream", e.admin, nil).JSON(t)
		if caps["search"] != "upstream" || caps["searchHint"] != "composerSearch" {
			t.Errorf("the capabilities %v, want the upstream's search with the hint composerSearch", caps)
		}
		first, cursor := hitNames(t, search("acme", ""))
		rest, _ := hitNames(t, search("acme", cursor))
		if got := strings.Join(append(first, rest...), ","); got != "acme/alpha,acme/beta,acme/delta,acme/gamma" || cursor == "" {
			t.Errorf("the search of acme found %s over two pages (cursor %q), want the four acme packages", got, cursor)
		}
		// A package's full name is read from its documents and named first, whatever the upstream's search finds for it.
		if got, _ := hitNames(t, search("acme/gamma", "")); strings.Join(got, ",") != "acme/gamma" {
			t.Errorf("the search of acme/gamma found %v, want acme/gamma once", got)
		}
		if n := e.requests(composerstub.KindDocument, "/searching/p2/acme/gamma.json"); n != 1 {
			t.Errorf("the stub was asked for acme/gamma's document %d times, want once", n)
		}
		if n := e.requests(composerstub.KindSearch, "/search.json"); n < 3 {
			t.Errorf("the stub's search was asked %d times, want each page", n)
		}
	})

	t.Run("R-COMPOSER-018 a mirror pass stores each version of the package its include names and no other's", func(t *testing.T) {
		e := e.at(t)
		id := e.repoID("composer-mirror")
		e.st.Exec(`UPDATE mirror_state SET next_pass_at = now() - interval '1 second' WHERE repo_id = $1`, id)
		if _, err := e.r.App.Queue().EnqueueNow(context.Background(), jobs.EnqueueSpec{Kind: mirror.KindDispatch}); err != nil {
			t.Fatal(err)
		}
		testenv.WaitFor(t, "the pass to end", 60*time.Second, func() bool {
			n, err := e.st.TryNumber(`SELECT count(*) FROM mirror_state WHERE repo_id = $1 AND last_pass->>'outcome' IS NOT NULL`, id)
			return err == nil && n == 1
		})
		if o := e.st.Text(`SELECT last_pass->>'outcome' FROM mirror_state WHERE repo_id = $1`, id); o != mirror.OutcomeComplete {
			t.Errorf("the pass ended %q (%s), want complete", o, e.st.Text(`SELECT last_pass::text FROM mirror_state WHERE repo_id = $1`, id))
		}
		for _, v := range []string{"1.0.0", "1.1.0", "dev-main"} {
			if n := e.items("composer-mirror", dist(version("acme/hello", v))); n != 1 {
				t.Errorf("%d items of acme/hello %s, want the archive stored", n, v)
			}
		}
		if n := e.stub.Counts().Sum(func(en stubkit.Entry) bool {
			return strings.HasPrefix(en.Path, "/mirror/") && strings.Contains(en.Path, "acme/other")
		}); n != 0 {
			t.Errorf("the pass asked the stub %d times for another package's paths", n)
		}
	})

	t.Run("R-COMPOSER-018 R-REPO-048 a first upload of a package a member serves is refused", func(t *testing.T) {
		e := e.at(t)
		upload := func(name string) testenv.Answer {
			return e.st.Do(e.r, http.MethodPut, "/api/composer/"+project+"/composer-local/"+name+"/0.1.0.zip", uploader,
				composertest.Archive(composertest.Spec{Name: name, Version: "0.1.0"}), "Content-Type", "application/zip")
		}
		if a := upload("acme/core"); a.Status != http.StatusForbidden || !strings.Contains(string(a.Body), "shadows_remote_package") {
			t.Errorf("a first upload of a package the remote serves: %d %.300s, want 403 shadows_remote_package", a.Status, a.Body)
		}
		if n := e.requests(composerstub.KindDocument, "/shadow/p2/acme/core.json"); n != 1 {
			t.Errorf("the stub was asked for acme/core's document %d times, want once", n)
		}
		if a := upload("acme/own"); a.Status != http.StatusCreated {
			t.Errorf("a first upload of a package no remote serves: %d %.300s, want 201", a.Status, a.Body)
		}
	})
}
