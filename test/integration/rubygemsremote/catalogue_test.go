//go:build integration

package rubygemsremote

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/auth/scope"
	rubygemsdata "github.com/guided-traffic/quader/internal/formatdata/rubygems"
	"github.com/guided-traffic/quader/internal/formats/rubygems/gemtest"
	"github.com/guided-traffic/quader/internal/jobs"
	"github.com/guided-traffic/quader/internal/mirror"
	"github.com/guided-traffic/quader/test/integration/testenv"
	"github.com/guided-traffic/quader/test/rubygemsstub"
	"github.com/guided-traffic/quader/test/stubkit"
)

// The cases of R-GEMS-018 that only the stack shows, run in the installation of TestR_GEMS_015_… (remote_test.go): the search through the
// source's search API, asked through the management API; a mirror pass of the gem its include names; the shadowing check of a local's
// first push of a gem a remote serves; and the connection test of the stub as a source and of an address without a compact index. The
// repositories are written before the replica starts (catalogueRepos); the cases run after the remote's own (catalogueCases). Gems of a
// few kilobytes, a search page of three hits.

const reposPath = "/api/v1/projects/" + project + "/repositories"

// catalogueRepos writes the repositories of these cases: a remote that searches, a mirror of rails alone,
// whose first pass the test starts, and a local beside a remote of the stub in a virtual repository. The virtual's rows are written as
// data, before the replica starts: the shadowing check reads the stored members alone (R-REPO-048). It returns the token of a user who
// may push to the local.
func catalogueRepos(e *tenv) (pusher string) {
	e.t.Helper()
	e.repo("gems-search")
	e.repo("gems-mirror")
	e.st.Exec(`UPDATE repositories SET config = jsonb_set(jsonb_set(config, '{remote,mode}', '"mirror"'), '{remote,mirror}',
		jsonb_build_object('concurrency', 1, 'include', jsonb_build_array('rails'))) WHERE key = $1`, "gems-mirror")
	e.st.Exec(`INSERT INTO mirror_state (repo_id, next_pass_at) SELECT id, now() + interval '1 hour' FROM repositories WHERE key = $1`, "gems-mirror")
	e.st.Repository("gems-local", "local", "rubygems", "")
	e.repo("gems-shadow")
	e.st.Repository("gems-v", "virtual", "rubygems", "")
	for i, m := range []string{"gems-local", "gems-shadow"} {
		e.st.Exec(`INSERT INTO virtual_members (virtual_id, position, member_id)
			SELECT v.id, $2, m.id FROM repositories v, repositories m WHERE v.key = $1 AND m.key = $3`, "gems-v", i, m)
	}
	alice := e.st.User("alice")
	e.st.Policy("alice-pushes", []string{"read", "deploy"}, []string{"gems-local"}, alice)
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

// stage is a stage of a connection test's result.
type stage struct {
	Name   string `json:"name"`
	State  string `json:"state"`
	Reason string `json:"reason"`
	Facts  []struct {
		Name  string `json:"name"`
		Value string `json:"value"`
	} `json:"facts"`
}

// fact is the value of a fact of the stage, "" without it.
func (s stage) fact(name string) string {
	for _, f := range s.Facts {
		if f.Name == name {
			return f.Value
		}
	}
	return ""
}

// testStages reads the stages of a connection test's stream by their names; its event done carries the whole result (R-UI-288).
func testStages(t *testing.T, a testenv.Answer) map[string]stage {
	t.Helper()
	_, done, ok := strings.Cut(string(a.Body), "event: done\ndata: ")
	var res struct{ Stages []stage }
	if a.Status != http.StatusOK || !ok || json.Unmarshal([]byte(strings.SplitN(done, "\n", 2)[0]), &res) != nil {
		t.Fatalf("the connection test: %d %s", a.Status, a.Body)
	}
	out := make(map[string]stage, len(res.Stages))
	for _, s := range res.Stages {
		out[s.Name] = s
	}
	return out
}

// catalogueCases are the subtests of R-GEMS-018 over the repositories of catalogueRepos. Their gems are published here, after the remote's
// own cases read names.
func catalogueCases(t *testing.T, e *tenv, pusher string) {
	e.stub.Publish("nokogiri", version("nokogiri", "1.19.6"), version("nokogiri", "1.19.7"))
	e.stub.Publish("nokogiri-diff", version("nokogiri-diff", "0.3.0"))
	e.stub.Publish("rails", version("rails", "7.2.3"), version("rails", "8.1.1"))
	t.Run("R-GEMS-018 the search reads the search API, a gem's exact name first", func(t *testing.T) {
		e := e.at(t)
		search := func(q, cursor string) testenv.Answer {
			p := reposPath + "/gems-search/upstream/search?limit=1&q=" + url.QueryEscape(q)
			if cursor != "" {
				p += "&cursor=" + url.QueryEscape(cursor)
			}
			return e.st.Do(e.r, http.MethodGet, p, e.admin, nil)
		}
		caps := e.st.Do(e.r, http.MethodGet, reposPath+"/gems-search/upstream", e.admin, nil).JSON(t)
		if caps["search"] != "upstream" || caps["searchHint"] != "rubygemsSearch" || caps["sites"] != nil && len(caps["sites"].([]any)) > 0 {
			t.Errorf("the capabilities %v, want the source's search with the hint rubygemsSearch and no site", caps)
		}
		before := e.requests(rubygemsstub.KindSearch, "api/v1/search.json")
		first, cursor := hitNames(t, search("nokogiri", ""))
		rest, _ := hitNames(t, search("nokogiri", cursor))
		if got := strings.Join(append(first, rest...), ","); got != "nokogiri,nokogiri-diff" || cursor == "" {
			t.Errorf("the search of nokogiri found %s (cursor %q), want nokogiri first, then nokogiri-diff", got, cursor)
		}
		if n := e.requests(rubygemsstub.KindSearch, "api/v1/search.json") - before; n < 1 {
			t.Errorf("the stub's search was asked %d times", n)
		}
		if n := e.requests(rubygemsstub.KindInfo, "info/nokogiri"); n != 0 {
			t.Errorf("the search read info/nokogiri %d times: the page names the gem", n)
		}
	})

	t.Run("R-GEMS-018 a mirror pass stores each .gem of the gem its include names and no other's", func(t *testing.T) {
		e := e.at(t)
		id := e.repoID("gems-mirror")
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
		for _, v := range []string{"7.2.3", "8.1.1"} {
			if n := e.items("gems-mirror", gemPath("rails", v)); n != 1 {
				t.Errorf("%d items of rails %s, want the .gem stored", n, v)
			}
		}
		if n := e.stub.Counts().Sum(func(en stubkit.Entry) bool {
			return en.Kind == rubygemsstub.KindGem && strings.Contains(en.Path, "nokogiri")
		}); n != 0 {
			t.Errorf("the pass asked the stub %d times for another gem's .gem", n)
		}
	})

	t.Run("R-GEMS-018 R-REPO-048 a first push of a gem a member serves is refused", func(t *testing.T) {
		e := e.at(t)
		push := func(name string) testenv.Answer {
			return e.st.Do(e.r, http.MethodPost, "/api/rubygems/"+project+"/gems-local/api/v1/gems", "",
				gemtest.Gem(gemtest.Spec{Name: name, Version: "0.1.0"}), "Authorization", pusher, "Content-Type", "application/octet-stream")
		}
		before := e.requests(rubygemsstub.KindInfo, "info/rails")
		if a := push("rails"); a.Status != http.StatusForbidden || !strings.Contains(string(a.Body), "shadows_remote_package") {
			t.Errorf("a first push of a gem the remote serves: %d %.300s, want 403 shadows_remote_package", a.Status, a.Body)
		}
		if n := e.requests(rubygemsstub.KindInfo, "info/rails") - before; n != 1 {
			t.Errorf("the stub was asked for info/rails %d times, want once", n)
		}
		if a := push("acme-own"); a.Status != http.StatusOK {
			t.Errorf("a first push of a gem no remote serves: %d %.300s, want 200", a.Status, a.Body)
		}
	})

	t.Run("R-GEMS-018 R-UI-288 the connection test asks the source and the index host", func(t *testing.T) {
		e := e.at(t)
		// The push of the case before queued the build of gems-v's index, which fetches the versions gems-shadow has not stored yet from the
		// index host once (R-GEMS-020). It has run before the index host's requests are counted.
		e.st.WaitJobsOfKind(t, rubygemsdata.IndexJobKind)
		test := func(u string, further ...any) map[string]stage {
			return testStages(t, e.st.Do(e.r, http.MethodPost, "/api/v1/projects/"+project+"/upstream-tests", e.admin, map[string]any{
				"format": "rubygems", "remote": map[string]any{"url": u, "extraHosts": append([]any{}, further...)},
			}))
		}
		asked := func() [2]int {
			return [2]int{e.requests(rubygemsstub.KindSourceVersions, "versions"), e.requests(rubygemsstub.KindVersions, "versions")}
		}
		indexURL, before := "https://"+e.run.HostPort(rubygemsstub.IndexHost)+"/", asked()
		s := test(e.run.URL(), map[string]any{"pattern": rubygemsstub.IndexHost, "sendCredentials": false})
		if f := s["format"]; f.State != "passed" || f.fact("searchUrl") != e.run.URL()+"api/v1/search.json" {
			t.Errorf("the source: %+v", f)
		}
		if i := s["index"]; i.State != "passed" || i.fact("indexUrl") != indexURL || i.fact("request") != "GET "+indexURL+"versions" ||
			i.fact("created") != "2027-01-01T00:00:00Z" {
			t.Errorf("the index host: %+v", i)
		}
		if n := asked(); n != [2]int{before[0] + 1, before[1] + 1} {
			t.Errorf("versions of the source and the index host were asked %v times after %v, want each once more", n, before)
		}
		if s := test(e.run.URL()); s["format"].State != "passed" || s["index"].State != "failed" || s["index"].Reason != "foreign_host_denied" {
			t.Errorf("an index host that is none of the further hosts: %+v", s)
		}
		if n := asked(); n[1] != before[1]+1 {
			t.Errorf("the index host the repository may not reach was asked")
		}
		if s := test(indexURL + "nothing/"); s["format"].Reason != "rubygems_no_compact_index" || s["index"].State != "not_reached" {
			t.Errorf("an address without a compact index: %+v", s)
		}
	})
}
