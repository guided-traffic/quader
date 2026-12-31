//go:build integration

package pubremote

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/auth/scope"
	"github.com/guided-traffic/quader/internal/formats/pub/pubspec"
	"github.com/guided-traffic/quader/internal/formats/pub/pubtest"
	"github.com/guided-traffic/quader/internal/jobs"
	"github.com/guided-traffic/quader/internal/mirror"
	"github.com/guided-traffic/quader/internal/packages/view"
	"github.com/guided-traffic/quader/test/integration/testenv"
	"github.com/guided-traffic/quader/test/pubstub"
	"github.com/guided-traffic/quader/test/stubkit"
)

// The cases of R-PUB-017 that only the stack shows, run in the installation of TestR_PUB_014_… (remote_test.go): the search through the
// upstream's api/search, asked through the management API; a mirror pass of the package its include names; the shadowing check of a
// local's first publish of a package a remote serves; the connection test of the stub's registry, of one whose archives are on a host the
// remote may not reach and of one without the package meta; the minimal row of an archive whose pubspec Quader does not read, held when the
// upstream drops its version; and the version without a row of one whose listing drops it during the fetch. The repositories are written before the replica starts (catalogueRepos); the cases run after the
// remote's own (catalogueCases), in the stub's registry catalogue. Archives of a few hundred bytes, a search page of two names.

const (
	reposPath = "/api/v1/projects/" + project + "/repositories"
	// catalogue is the stub's registry of these cases.
	catalogue = "catalogue"
)

// catalogueRepos writes the repositories of these cases: a remote that searches, a mirror of http alone, whose first pass the test
// starts, a remote that fetches the archive whose pubspec Quader does not read, and a local beside a remote of the stub in a virtual
// repository. The virtual's rows are written as data, before the replica starts: the shadowing check reads the stored members alone
// (R-REPO-048), and pub's virtual class is not built yet. It returns the token of a user who may publish to the local.
func catalogueRepos(e *tenv) (pusher string) {
	e.t.Helper()
	e.repo("pub-search", catalogue)
	e.repo("pub-mirror", catalogue)
	e.st.Exec(`UPDATE repositories SET config = jsonb_set(jsonb_set(config, '{remote,mode}', '"mirror"'), '{remote,mirror}',
		jsonb_build_object('concurrency', 1, 'include', jsonb_build_array('http'))) WHERE key = $1`, "pub-mirror")
	e.st.Exec(`INSERT INTO mirror_state (repo_id, next_pass_at) SELECT id, now() + interval '1 hour' FROM repositories WHERE key = $1`, "pub-mirror")
	e.repo("pub-odd", catalogue)
	e.st.Repository("pub-local", "local", "pub", "")
	e.repo("pub-shadow", catalogue)
	e.st.Repository("pub-v", "virtual", "pub", "")
	for i, m := range []string{"pub-local", "pub-shadow"} {
		e.st.Exec(`INSERT INTO virtual_members (virtual_id, position, member_id)
			SELECT v.id, $2, m.id FROM repositories v, repositories m WHERE v.key = $1 AND m.key = $3`, "pub-v", i, m)
	}
	alice := e.st.User("alice")
	e.st.Policy("alice-publishes", []string{"read", "deploy"}, []string{"pub-local"}, alice)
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

// formatStage reads the stage Format of a connection test's stream, whose event done carries the whole result (R-UI-288).
func formatStage(t *testing.T, a testenv.Answer) stage {
	t.Helper()
	_, done, ok := strings.Cut(string(a.Body), "event: done\ndata: ")
	var res struct{ Stages []stage }
	if a.Status != http.StatusOK || !ok || json.Unmarshal([]byte(strings.SplitN(done, "\n", 2)[0]), &res) != nil {
		t.Fatalf("the connection test: %d %s", a.Status, a.Body)
	}
	for _, s := range res.Stages {
		if s.Name == "format" {
			return s
		}
	}
	t.Fatalf("no stage format: %s", a.Body)
	return stage{}
}

// publish runs dart pub publish's requests against a local with the token: versions/new, the form to the address it names, the finalize
// the upload's Location names. It returns the first answer that is not the step's success, else the finalize's.
func (e *tenv) publish(key, token string, s pubtest.Spec) testenv.Answer {
	e.t.Helper()
	send := func(method, p string, body []byte, hdr ...string) testenv.Answer {
		return e.st.Do(e.r, method, p, token, body, append([]string{"Accept", pubstub.MediaAPI}, hdr...)...)
	}
	path := func(abs string) string {
		u, err := url.Parse(abs)
		if err != nil {
			e.t.Fatal(err)
		}
		return u.Path
	}
	n := send(http.MethodGet, "/api/pub/"+project+"/"+key+"/api/packages/versions/new", nil)
	var doc struct {
		URL string `json:"url"`
	}
	if n.Status != http.StatusOK || json.Unmarshal(n.Body, &doc) != nil {
		return n
	}
	body, ct := pubtest.Form(pubtest.Archive(s))
	up := send(http.MethodPost, path(doc.URL), body, "Content-Type", ct)
	if up.Status != http.StatusNoContent {
		return up
	}
	return send(http.MethodGet, path(up.Header.Get("Location")), nil)
}

// catalogueCases are the subtests of R-PUB-017 over the repositories of catalogueRepos. The registry's packages are set here, after the
// remote's own cases read names.
func catalogueCases(t *testing.T, e *tenv, pusher string) {
	h100, h110 := version("http", "1.0.0"), version("http", "1.1.0")
	e.stub.SetPackage(catalogue, pubstub.Package{Name: "http", Versions: []pubstub.Version{h100, h110}})
	e.stub.SetPackage(catalogue, pubstub.Package{Name: "http_parser", Versions: []pubstub.Version{version("http_parser", "4.1.2")}})
	e.stub.SetPackage(catalogue, pubstub.Package{Name: "meta", Versions: []pubstub.Version{version("meta", "1.16.0"), version("meta", "1.17.0")}})
	deep := "deep: " + strings.Repeat("[", pubspec.MaxDepth) + strings.Repeat("]", pubspec.MaxDepth) // a pubspec dart pub reads and Quader does not
	odd := pubtest.Spec{Name: "acme_odd", Version: "1.0.0", Pubspec: []string{deep}}
	o100, o110 := pubstub.Version{Version: "1.0.0", Body: pubtest.Archive(odd), Pubspec: json.RawMessage(pubtest.JSON(odd))}, version("acme_odd", "1.1.0")
	e.stub.SetPackage(catalogue, pubstub.Package{Name: "acme_odd", Versions: []pubstub.Version{o100, o110}})

	t.Run("R-PUB-017 the search reads the upstream's api/search, a package's exact name first", func(t *testing.T) {
		e := e.at(t)
		search := func(q, cursor string) testenv.Answer {
			p := reposPath + "/pub-search/upstream/search?limit=1&q=" + url.QueryEscape(q)
			if cursor != "" {
				p += "&cursor=" + url.QueryEscape(cursor)
			}
			return e.st.Do(e.r, http.MethodGet, p, e.admin, nil)
		}
		caps := e.st.Do(e.r, http.MethodGet, reposPath+"/pub-search/upstream", e.admin, nil).JSON(t)
		if caps["search"] != "upstream" || caps["searchHint"] != "pubSearch" {
			t.Errorf("the capabilities %v, want the upstream's search with the hint pubSearch", caps)
		}
		first, cursor := hitNames(t, search("http", ""))
		rest, _ := hitNames(t, search("http", cursor))
		if got := strings.Join(append(first, rest...), ","); got != "http,http_parser" || cursor == "" {
			t.Errorf("the search of http found %s (cursor %q), want http first, then http_parser", got, cursor)
		}
		if n := e.requests(pubstub.KindSearch, "/api/search"); n < 1 {
			t.Errorf("the stub's search was asked %d times", n)
		}
		if n := e.requests(pubstub.KindListing, "/"+catalogue+"/api/packages/http"); n != 0 {
			t.Errorf("the search read the listing of http %d times: the page names the package", n)
		}
	})

	t.Run("R-PUB-017 a mirror pass stores each archive of the package its include names and no other's", func(t *testing.T) {
		e := e.at(t)
		id := e.repoID("pub-mirror")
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
		for _, v := range []string{"1.0.0", "1.1.0"} {
			if n := e.items("pub-mirror", archive("http", v)); n != 1 {
				t.Errorf("%d items of http %s, want the archive stored", n, v)
			}
		}
		if n := e.stub.Counts().Sum(func(en stubkit.Entry) bool {
			return en.Kind == pubstub.KindArchive && !strings.Contains(en.Path, "/http-")
		}); n != 0 {
			t.Errorf("the pass asked the stub %d times for another package's archive", n)
		}
	})

	t.Run("R-PUB-017 R-REPO-048 a first publish of a package a member serves is refused", func(t *testing.T) {
		e := e.at(t)
		listing := "/" + catalogue + "/api/packages/http_parser"
		before := e.requests(pubstub.KindListing, listing)
		if a := e.publish("pub-local", pusher, pubtest.Spec{Name: "http_parser", Version: "0.1.0"}); a.Status != http.StatusForbidden ||
			!strings.Contains(string(a.Body), "shadows_remote_package") {
			t.Errorf("a first publish of a package the remote serves: %d %.300s, want 403 shadows_remote_package", a.Status, a.Body)
		}
		if n := e.requests(pubstub.KindListing, listing) - before; n != 1 {
			t.Errorf("the stub was asked for the listing of http_parser %d times, want once", n)
		}
		if a := e.publish("pub-local", pusher, pubtest.Spec{Name: "acme_own", Version: "0.1.0"}); a.Status != http.StatusOK {
			t.Errorf("a first publish of a package no remote serves: %d %.300s, want 200", a.Status, a.Body)
		}
	})

	t.Run("R-PUB-017 R-UI-288 the connection test reads meta's listing and checks the host of its archives", func(t *testing.T) {
		e := e.at(t)
		test := func(reg string, extra ...string) stage {
			hosts := []any{}
			for _, h := range extra {
				hosts = append(hosts, map[string]any{"pattern": h, "sendCredentials": false})
			}
			return formatStage(t, e.st.Do(e.r, http.MethodPost, "/api/v1/projects/"+project+"/upstream-tests", e.admin, map[string]any{
				"format": "pub", "remote": map[string]any{"url": e.run.URL(reg), "extraHosts": hosts},
			}))
		}
		listing := "/" + catalogue + "/api/packages/meta"
		before := e.requests(pubstub.KindListing, listing)
		if s := test(catalogue, pubstub.ArchiveHost); s.State != "passed" || s.fact("probePath") != "api/packages/meta" ||
			s.fact("latest") != "1.17.0" || s.fact("versions") != "2" || s.fact("archiveHost") != pubstub.ArchiveHost {
			t.Errorf("the registry with its archive host: %+v", s)
		}
		if n := e.requests(pubstub.KindListing, listing) - before; n != 1 {
			t.Errorf("the test asked meta's listing %d times, want once", n)
		}
		if s := test(catalogue); s.State != "failed" || s.Reason != "pub_archive_host_not_allowed" {
			t.Errorf("the registry without its archive host: %+v", s)
		}
		if s := test("hosted"); s.State != "failed" || s.Reason != "pub_probe_package_absent" {
			t.Errorf("a registry without meta: %+v", s)
		}
	})

	t.Run("R-PUB-016 R-PUB-017 an archive whose pubspec Quader does not read gets its listing's row and is held when the upstream drops it", func(t *testing.T) {
		e := e.at(t)
		p := archive("acme_odd", "1.0.0")
		if a := e.get("pub-odd", p); a.Status != http.StatusOK || !bytes.Equal(a.Body, o100.Body) {
			t.Fatalf("the archive whose pubspec Quader does not read: %d %.200s", a.Status, a.Body)
		}
		if n := e.property("pub-odd", p, "pub.unread"); n != 1 {
			t.Errorf("pub.unread on the archive %d times, want once", n)
		}
		if n := e.st.Number(`SELECT count(*) FROM pub_versions WHERE repo_id = $1 AND version = '1.0.0' AND state = 'live'`, e.repoID("pub-odd")); n != 1 {
			t.Errorf("%d version rows of acme_odd 1.0.0, want the listing's", n)
		}
		e.stub.SetPackage(catalogue, pubstub.Package{Name: "acme_odd", Versions: []pubstub.Version{o110}})
		e.expire("pub-odd")
		l := read(t, e.get("pub-odd", "api/packages/acme_odd"), "acme_odd")
		if v, ok := l.version("1.0.0"); !ok || v.ArchiveSHA256 == nil || *v.ArchiveSHA256 != sha(o100.Body) {
			t.Errorf("the dropped version 1.0.0 is listed %v as %+v, want it with the stored archive's SHA-256", ok, v)
		}
		if n := e.st.Number(`SELECT count(*) FROM version_upstream_gone g JOIN packages p ON p.id = g.package_id
			WHERE p.repo_id = $1 AND p.name = 'acme_odd'`, e.repoID("pub-odd")); n != 1 {
			t.Errorf("%d versions of acme_odd marked as gone from the upstream, want the stored 1.0.0", n)
		}
	})

	t.Run("R-PUB-016 an archive whose pubspec Quader does not read is the version of its path when the listing drops it during the fetch", func(t *testing.T) {
		e := e.at(t)
		late := pubtest.Spec{Name: "acme_late", Version: "1.0.0", Pubspec: []string{deep}}
		l100, l110 := pubstub.Version{Version: "1.0.0", Body: pubtest.Archive(late), Pubspec: json.RawMessage(pubtest.JSON(late))}, version("acme_late", "1.1.0")
		e.stub.SetPackage(catalogue, pubstub.Package{Name: "acme_late", Versions: []pubstub.Version{l100, l110}})
		arrived, answer := make(chan struct{}), make(chan struct{})
		// The archive is answered whatever becomes of the case; the listing of the moment before names it still.
		release := sync.OnceFunc(func() { close(answer) })
		defer release()
		e.stub.BeforeArchive(catalogue, "acme_late", "1.0.0", func() { close(arrived); <-answer })
		p, got := archive("acme_late", "1.0.0"), make(chan testenv.Answer, 1)
		go func() { got <- e.get("pub-odd", p) }()
		select {
		case <-arrived:
		case a := <-got:
			t.Fatalf("the archive was answered before its upstream was asked: %d %.200s", a.Status, a.Body)
		}
		// The upstream keeps the archive and drops the version, and another request reads the listing again.
		l100.Dropped = true
		e.stub.SetPackage(catalogue, pubstub.Package{Name: "acme_late", Versions: []pubstub.Version{l100, l110}})
		e.expire("pub-odd")
		if _, ok := read(t, e.get("pub-odd", "api/packages/acme_late"), "acme_late").version("1.0.0"); ok {
			t.Fatal("the listing read again names 1.0.0")
		}
		release()
		if a := <-got; a.Status != http.StatusOK || !bytes.Equal(a.Body, l100.Body) {
			t.Fatalf("the archive: %d %.200s", a.Status, a.Body)
		}
		state := func() string {
			return e.st.Text(`SELECT
				(SELECT count(*) FROM package_versions v JOIN packages p ON p.id = v.package_id JOIN items i ON i.id = v.lead_item_id AND i.version_id = v.id
				  WHERE p.repo_id = $1 AND p.name = 'acme_late' AND v.version = '1.0.0' AND v.trashed_at IS NULL) || ' version, ' ||
				(SELECT count(*) FROM pub_versions WHERE repo_id = $1 AND name_fold = 'acme_late') || ' rows, ' ||
				(SELECT count(*) FROM item_properties ip JOIN items i ON i.id = ip.item_id WHERE i.repo_id = $1 AND i.path = $2 AND ip.key = 'pub.unread') || ' marks'`,
				e.repoID("pub-odd"), p)
		}
		if s := state(); s != "1 version, 0 rows, 1 marks" {
			t.Errorf("after the fetch: %s", s)
		}
		if _, ok := read(t, e.get("pub-odd", "api/packages/acme_late"), "acme_late").version("1.0.0"); ok {
			t.Error("a listing states a pubspec nobody read")
		}
		page := "/api/v1/packages/" + view.ID("pub", "acme_late") + "/versions/1.0.0"
		if a := e.st.Do(e.r, http.MethodGet, page, e.admin, nil); a.Status != http.StatusOK || strings.Contains(string(a.Body), `"pub-package"`) {
			t.Errorf("the version's page: %d %.500s, want it without a fact of a pubspec", a.Status, a.Body)
		}
		if a := e.st.Do(e.r, http.MethodDelete, reposPath+"/pub-odd/items?path="+url.QueryEscape(p), e.admin, nil); a.Status != http.StatusNoContent {
			t.Fatalf("the delete: %d %.300s", a.Status, a.Body)
		}
		if s := state(); s != "0 version, 0 rows, 0 marks" {
			t.Errorf("after the delete: %s", s)
		}
	})
}
