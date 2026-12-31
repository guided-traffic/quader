//go:build integration

package genericremote

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/auth/scope"
	"github.com/guided-traffic/quader/internal/formats/generic"
	"github.com/guided-traffic/quader/test/integration/testenv"
)

// storageHost is the host of the preset flutter-sdk; the replica reaches the stub under it (tenv.dial).
const storageHost = "storage.googleapis.com"

// Integration, area genericremote: the preset flutter-sdk against the stub at the preset's own address (R-GENERIC-026, R-GENERIC-031,
// Q-GENERIC-11750). The connection test asks the preset's probe, a file of the storage is fetched once for two downloads, one of them
// anonymous, and the client setup names the repository's address once anonymous callers read it; that of a virtual repository over a remote
// with a rule for the SDK's folder names its own (Q-GENERIC-41860). The remote delivers the SDK's folders and
// nothing else of the storage (Q-GENERIC-31150). One replica, five files of at most 64 bytes.
func TestR_GENERIC_026_TheFlutterPreset(t *testing.T) {
	e := newEnv(t)
	e.start()
	const releases, engine = "flutter_infra_release/releases/releases_linux.json", "flutter_infra_release/flutter/0a1b2c/linux-x64/artifacts.zip"
	body := bytesOf("engine ", 64)
	e.stub.set(storageHost, "/"+releases, answer{status: http.StatusOK, ctype: "application/json", body: []byte(`{"releases":[]}`)})
	e.stub.set(storageHost, "/"+engine, answer{status: http.StatusOK, ctype: "application/zip", body: body})
	const repos = "/api/v1/projects/" + project + "/repositories"
	remote := map[string]any{"url": generic.FlutterStorageURL}
	api := func(status int, method, path string, body any, header ...string) testenv.Answer {
		t.Helper()
		a := e.st.Do(e.r, method, path, e.admin, body, header...)
		if a.Status != status {
			t.Fatalf("%s %s = %d %.500s, want %d", method, path, a.Status, a.Body, status)
		}
		return a
	}

	tested := api(http.StatusOK, http.MethodPost, "/api/v1/projects/"+project+"/upstream-tests", map[string]any{"format": "generic", "remote": remote})
	_, done, _ := strings.Cut(string(tested.Body), "event: done\ndata: ")
	var res struct{ Passed bool }
	if err := json.Unmarshal([]byte(strings.SplitN(done, "\n", 2)[0]), &res); err != nil || !res.Passed || e.stub.counts.Snapshot().Requests(http.MethodGet, "/"+releases) != 1 {
		t.Errorf("the connection test of the preset: %v %.500s, want it passed after one GET of %s", err, tested.Body, releases)
	}

	api(http.StatusCreated, http.MethodPost, repos, map[string]any{"key": "flutter", "class": "remote", "format": "generic", "remote": remote})
	served(t, "the first GET", e.get("flutter", engine), body)
	e.at(t).deliversTheSDKsFolders()
	t.Run("R-REPO-062 what a create says of the delivery", func(t *testing.T) {
		e := e.at(t)
		e.createsWithSections()
	})

	const setup = repos + "/flutter/client-setup?client=curl&credentials="
	const line = "export FLUTTER_STORAGE_BASE_URL=http://quader.test/files/" + project + "/flutter\n"
	if a := api(http.StatusOK, http.MethodGet, setup+"env", nil); strings.Contains(string(a.Body), "FLUTTER_STORAGE_BASE_URL") {
		t.Errorf("the setup of a repository that asks for a token has the line the SDK cannot use: %s", a.Body)
	}
	api(http.StatusOK, http.MethodPut, "/api/v1/projects/"+project+"/visibility", map[string]any{"level": "public"}, "If-Match", "*")
	api(http.StatusOK, http.MethodPatch, repos+"/flutter", map[string]any{"visibility": map[string]any{"artifacts": "public"}},
		"Content-Type", "application/merge-patch+json", "If-Match", "*")
	anonymous := func() testenv.Answer {
		return e.st.Do(e.r, http.MethodGet, "/files/"+project+"/flutter/"+engine, "", nil)
	}
	testenv.WaitFor(t, "an anonymous caller to read the repository", 10*time.Second, func() bool { return anonymous().Status == http.StatusOK })
	served(t, "the SDK's GET without a token", anonymous(), body)
	if n := e.stub.counts.Snapshot().Requests(http.MethodGet, "/"+engine); n != 1 {
		t.Errorf("the stub was asked for the file %d times, want once", n)
	}
	lineOf := func(a testenv.Answer) string {
		t.Helper()
		var got struct {
			Snippets []struct{ ID, Content string }
		}
		if err := json.Unmarshal(a.Body, &got); err != nil || a.Status != http.StatusOK {
			t.Fatalf("the client setup: %d %v %.500s", a.Status, err, a.Body)
		}
		for _, s := range got.Snippets {
			if s.ID == "curl.configure.flutter" {
				return s.Content
			}
		}
		return ""
	}
	for _, credentials := range []string{"env", "none"} {
		if found := lineOf(api(http.StatusOK, http.MethodGet, setup+credentials, nil)); found != line {
			t.Errorf("credentials=%s: the line is %q, want %q", credentials, found, line)
		}
	}

	// A public virtual repository over a private remote of another address, whose rules allow the SDK's folder: the guide names the SDK to
	// who may read that remote and to nobody else; the setup has the line once the remote is public too (Q-GENERIC-41860, R-AUTHZ-009).
	api(http.StatusCreated, http.MethodPost, repos, map[string]any{
		"key": "folders", "class": "remote", "format": "generic", "visibility": map[string]any{"artifacts": "private"},
		"remote": map[string]any{"url": e.stub.url(filesHost, "/"), "delivery": map[string]any{"mode": "onlyAllowed", "allowSections": []string{"flutter_infra_release/**"}}},
	})
	api(http.StatusCreated, http.MethodPost, repos, map[string]any{
		"key": "sdk", "class": "virtual", "format": "generic", "virtual": map[string]any{"members": []string{"folders"}}, "visibility": map[string]any{"artifacts": "public"},
	})
	guideNames := func(token string) (ok, sdk bool) {
		a := e.st.Do(e.r, http.MethodGet, repos+"/sdk/guide?client=curl", token, nil)
		return a.Status == http.StatusOK, strings.Contains(string(a.Body), "FLUTTER_STORAGE_BASE_URL")
	}
	reader := e.st.Token(e.st.User("reader"), scope.Scope{Inherit: true})
	testenv.WaitFor(t, "the guide to name the SDK to who may read the member", 10*time.Second, func() bool { _, sdk := guideNames(e.admin); return sdk })
	if ok, sdk := guideNames(reader); !ok || sdk {
		t.Errorf("the guide for a caller who may not read the member: answered %t, names the SDK %t, want it without", ok, sdk)
	}
	api(http.StatusOK, http.MethodPatch, repos+"/folders", map[string]any{"visibility": map[string]any{"artifacts": "public"}},
		"Content-Type", "application/merge-patch+json", "If-Match", "*")
	testenv.WaitFor(t, "the virtual repository's setup to have the line", 10*time.Second, func() bool {
		return lineOf(api(http.StatusOK, http.MethodGet, repos+"/sdk/client-setup?client=curl&credentials=none", nil)) == strings.ReplaceAll(line, "/flutter\n", "/sdk\n")
	})
}

// deliversTheSDKsFolders holds the remote flutter, created from the preset's address alone, to the folders the preset names: a file below
// each is served, and another path of the storage is refused before the upstream is asked; a delivered file that redirects to such a path
// is refused too, and nothing of it is stored. The repository's own address answers a HEAD as that of a remote without rules does, which is
// how the SDK checks its hosts.
func (e *tenv) deliversTheSDKsFolders() {
	e.t.Helper()
	const android, moved = "download.flutter.io/io/flutter/engine.pom", "flutter_infra_release/moved.zip"
	const other, nested = "other-bucket/file.bin", "nested/flutter_infra_release/file.bin"
	pom := bytesOf("pom ", 64)
	for _, p := range []string{android, other, nested} {
		e.stub.set(storageHost, "/"+p, answer{status: http.StatusOK, ctype: "application/octet-stream", body: pom})
	}
	e.stub.set(storageHost, "/"+moved, answer{status: http.StatusFound, location: "/" + other})
	served(e.t, "a file below the second folder", e.get("flutter", android), pom)
	for _, p := range []string{other, nested, moved} {
		if a := e.get("flutter", p); a.Status != http.StatusForbidden || a.Code(e.t) != "not_allowed_in_repository" {
			e.t.Errorf("GET %s = %d %q, want 403 not_allowed_in_repository", p, a.Status, snippet(a.Body))
		}
		if p != moved && e.stored("flutter", p) != 0 {
			e.t.Errorf("%s is stored", p)
		}
	}
	if n := e.stub.counts.Snapshot().Requests(http.MethodGet, "/"+nested); n != 0 {
		e.t.Errorf("the stub was asked %d times for the refused path %s, want never", n, nested)
	}
	open := e.create("open", generic.FlutterStorageURL, map[string]any{"mode": "allExceptBlocked"})
	if open.Status != http.StatusCreated || e.rules("open") != "" {
		e.t.Fatalf("a create that names the mode: %d with the rules %q, want 201 and none", open.Status, e.rules("open"))
	}
	testenv.WaitFor(e.t, "the remote without rules to be served", 10*time.Second, func() bool { return e.get("open", other).Status == http.StatusOK })
	if a, b := e.do(http.MethodHead, "flutter", "", nil), e.do(http.MethodHead, "open", "", nil); a.Status != b.Status {
		e.t.Errorf("HEAD of the repository's own address = %d, that of a remote without rules %d", a.Status, b.Status)
	}
}

// createsWithSections holds the management API to what a create may say of the sections a remote delivers: its own stand in place of the
// preset's, another address of the storage brings none, a refused one leaves no repository, and an update takes none.
func (e *tenv) createsWithSections() {
	e.t.Helper()
	const repos, preset = "/api/v1/projects/" + project + "/repositories/", "allow download.flutter.io/**, allow flutter_infra_release/**"
	if got := e.rules("flutter"); got != preset {
		e.t.Errorf("the rules of the preset's remote are %q, want %q", got, preset)
	}
	if n := e.st.Number(`SELECT count(*) FROM audit_event WHERE action = 'remote.rule.created' AND repository = $1`, project+"/flutter"); n != 2 {
		e.t.Errorf("%d events of rules, want one per folder", n)
	}
	if a := e.create("own", generic.FlutterStorageURL, map[string]any{"mode": "onlyAllowed", "allowSections": []string{"fonts/**"}}); a.Status != http.StatusCreated || e.rules("own") != "allow fonts/**" {
		e.t.Errorf("a create with a section of its own: %d with the rules %q", a.Status, e.rules("own"))
	}
	if a := e.create("bucket", generic.FlutterStorageURL+"some-bucket/", nil); a.Status != http.StatusCreated || e.rules("bucket") != "" || !strings.Contains(string(a.Body), `"mode":"allExceptBlocked"`) {
		e.t.Errorf("a create at another address of the storage: %d with the rules %q", a.Status, e.rules("bucket"))
	}
	refused := e.create("refused", generic.FlutterStorageURL, map[string]any{"mode": "onlyAllowed", "allowSections": []string{"fonts/**", "a//b"}})
	if n := e.st.Number(`SELECT count(*) FROM repositories WHERE key = 'refused'`); refused.Status != http.StatusUnprocessableEntity || n != 0 ||
		!strings.Contains(string(refused.Body), `"/remote/delivery/allowSections/1"`) {
		e.t.Errorf("a create with a refused section: %d %s and %d repositories, want 422 at the section and none", refused.Status, snippet(refused.Body), n)
	}

	read := e.st.Do(e.r, http.MethodGet, repos+"flutter", e.admin, nil)
	var doc map[string]any
	if err := json.Unmarshal(read.Body, &doc); err != nil || strings.Contains(string(read.Body), "allowSections") {
		e.t.Fatalf("the document read back: %v %.500s", err, read.Body)
	}
	if a := e.st.Do(e.r, http.MethodPut, repos+"flutter", e.admin, doc, "If-Match", read.Header.Get("ETag")); a.Status != http.StatusOK || e.rules("flutter") != preset {
		e.t.Errorf("the document written back: %d %.500s with the rules %q", a.Status, a.Body, e.rules("flutter"))
	}
	patch := map[string]any{"remote": map[string]any{"delivery": map[string]any{"allowSections": []string{"fonts/**"}}}}
	a := e.st.Do(e.r, http.MethodPatch, repos+"flutter", e.admin, patch, "Content-Type", "application/merge-patch+json", "If-Match", "*")
	if a.Status != http.StatusUnprocessableEntity || !strings.Contains(string(a.Body), `"/remote/delivery/allowSections"`) || e.rules("flutter") != preset {
		e.t.Errorf("a patch that names sections: %d %.500s, want 422 at the member", a.Status, a.Body)
	}
}

// create creates the remote repository key of the preset's format through the management API; delivery nil leaves the member out.
func (e *tenv) create(key, url string, delivery map[string]any) testenv.Answer {
	e.t.Helper()
	remote := map[string]any{"url": url}
	if delivery != nil {
		remote["delivery"] = delivery
	}
	return e.st.Do(e.r, http.MethodPost, "/api/v1/projects/"+project+"/repositories", e.admin,
		map[string]any{"key": key, "class": "remote", "format": "generic", "remote": remote})
}

// rules are the section rules of the remote repository key, in the order of their patterns.
func (e *tenv) rules(key string) string {
	e.t.Helper()
	return e.st.Text(`SELECT coalesce(string_agg(d.effect || ' ' || d.pattern, ', ' ORDER BY d.pattern COLLATE "C"), '') FROM remote_delivery_rules d
		JOIN repositories r ON r.id = d.repo_id JOIN project p ON p.id = r.project_id WHERE p.key = $1 AND r.key = $2`, project, key)
}
