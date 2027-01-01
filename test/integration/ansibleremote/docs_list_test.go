//go:build integration

package ansibleremote

import (
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/formats/ansible"
	"github.com/guided-traffic/quader/test/integration/testenv"
)

func listOf(v any) []any { l, _ := v.([]any); return l }

// TestR_ANS_026_ACollectionInstalledThroughARemoteIsListedAndItsDocumentationIsShown: the archive a client installs through a remote makes
// the package, the version and the files appear in the package API, the details announce the documentation the job fetched, and the three
// documentation operations answer for the cached version, a role's entry with the entry points of the archive (R-ANS-052) whichever of the
// archive and the documentation arrived first.
func TestR_ANS_026_ACollectionInstalledThroughARemoteIsListedAndItsDocumentationIsShown(t *testing.T) {
	e := newEnv(t, options{})
	r := e.jobsReplica()
	repo := e.fresh()
	if a := e.get(r, repo, "v3/collections/acme/tools/versions/2.0.0/"); a.Status != http.StatusOK {
		t.Fatalf("version document: %d %s", a.Status, a.Body)
	}
	eventually(t, 30*time.Second, "the documentation job", func() bool { return e.docsState(repo) == "available" })
	if a := e.get(r, repo, "v3/artifacts/collections/acme-tools-2.0.0.tar.gz"); a.Status != http.StatusOK {
		t.Fatalf("archive: %d", a.Status)
	}
	// The management API's requests go to a replica of the role api, which serves no package protocol and builds no format host
	// (R-ARCH-001, Q-ARCH-1070).
	apiRep := e.st.Start(t, testenv.ReplicaOptions{Name: "api-a", Role: "api"})

	list := e.st.Do(apiRep, http.MethodGet, "/api/v1/packages?format=ansible", e.admin, nil)
	items := listOf(list.JSON(t)["items"])
	if list.Status != http.StatusOK || len(items) != 1 || obj(items[0])["name"] != "acme.tools" {
		t.Fatalf("list: %d %s", list.Status, list.Body)
	}
	lookup := e.st.Do(apiRep, http.MethodGet, "/api/v1/packages/lookup?format=ansible&name=acme.tools", e.admin, nil)
	id, _ := lookup.JSON(t)["id"].(string)
	if lookup.Status != http.StatusOK || id == "" {
		t.Fatalf("lookup: %d %s", lookup.Status, lookup.Body)
	}
	p := "/api/v1/packages/" + id + "/versions/2.0.0"
	d := e.st.Do(apiRep, http.MethodGet, p, e.admin, nil)
	md := obj(d.JSON(t)["metadata"])
	if d.Status != http.StatusOK || obj(md["docs"])["state"] != "available" || obj(md["docs"])["source"] != "upstream" {
		t.Fatalf("details: %d %s", d.Status, d.Body)
	}
	detail := d.JSON(t)
	deps, _ := md["dependencies"].(map[string]any)
	if detail["licenses"].([]any)[0] != "GPL-3.0-or-later" || md["requiresAnsible"] != ">=2.15.0" || deps["acme.base"] != ">=1.0.0" || md["authors"] == nil {
		t.Errorf("the page shows %v", detail)
	}
	if items[0].(map[string]any)["description"] != "quader test collection acme.tools" {
		t.Errorf("the list shows %v", items[0])
	}
	if files := listOf(detail["files"]); len(files) != 1 {
		t.Errorf("files = %v", files)
	}
	tree := e.st.Do(apiRep, http.MethodGet, p+"/docs", e.admin, nil)
	td := tree.JSON(t)
	if tree.Status != http.StatusOK || td["state"] != "available" || td["repository"] != project+"/"+repo || len(listOf(td["groups"])) != 3 {
		t.Fatalf("tree: %d %s", tree.Status, tree.Body)
	}
	entry := e.st.Do(apiRep, http.MethodGet, p+"/docs/entries/module/ping_host", e.admin, nil)
	if entry.Status != http.StatusOK || strings.Contains(string(entry.Body), "<script") || !strings.Contains(string(entry.Body), `"hasDocs":true`) {
		t.Errorf("entry: %d %s", entry.Status, entry.Body)
	}
	// R-ANS-049: the upstream's configuration of a callback's option and its version_added_collection reach the page.
	cb := e.st.Do(apiRep, http.MethodGet, p+"/docs/entries/callback/timer", e.admin, nil)
	for _, want := range []string{`"section":"callback_timer"`, `"name":"TIMER_SORT_ORDER"`, `"versionAddedCollection":"acme.tools"`} {
		if cb.Status != http.StatusOK || !strings.Contains(string(cb.Body), want) {
			t.Errorf("callback lacks %s: %d %s", want, cb.Status, cb.Body)
		}
	}
	// R-ANS-052: the entry points of the role are those of the cached archive's argument specs, in the tree, the entry and the searches; a
	// role whose argument specs could not be read says so, and is found by its name.
	rolesDocs := func(when string) {
		t.Helper()
		for path, wants := range map[string][]string{
			p + "/docs?q=listen":                              {`"name":"webserver"`, `"hasDocs":true`, `"shortDescription":"Run a web server"`, `"matchCount":1`},
			p + "/docs?q=listen_port":                         {`"name":"webserver"`, `"matchCount":1`},
			p + "/docs/entries/role/broker":                   {`"hasDocs":false`, `"optionsRefused":"docs_yaml_refused"`},
			p + "/docs?q=broker":                              {`"name":"broker"`, `"matchCount":1`},
			p + "/docs/entries/role/webserver":                {`"entryPoints":[{`, `"name":"listen_port"`, `"default":8080`, `"readmeHtml":"`, `"source":"upstream"`},
			"/api/v1/search/documentation?q=listen_port":      {`"name":"webserver"`, `"shortDescription":"Run a web server"`},
			"/api/v1/search/documentation?q=webserver+listen": {`"name":"webserver"`},
		} {
			a := e.st.Do(apiRep, http.MethodGet, path, e.admin, nil)
			for _, want := range wants {
				if a.Status != http.StatusOK || !strings.Contains(string(a.Body), want) {
					t.Errorf("%s: %s lacks %s: %d %s", when, path, want, a.Status, a.Body)
				}
			}
		}
	}
	rolesDocs("the documentation first, then the archive")
	file := e.st.Do(apiRep, http.MethodGet, p+"/docs/files/README.md", e.admin, nil)
	if file.Status != http.StatusOK || strings.Contains(string(file.Body), "<script") || strings.Contains(string(file.Body), "onerror") {
		t.Errorf("file: %d %s", file.Status, file.Body)
	}

	// R-ANS-053: the fill read the cached archive's changelog, which the upstream's docs-blob does not carry; the newest version first.
	if cl := obj(td["changelog"]); cl["name"] != "changelog" || cl["source"] != "changelogs/changelog.yaml" {
		t.Errorf("the tree's changelog = %v", td["changelog"])
	}
	cl := e.st.Do(apiRep, http.MethodGet, p+"/docs/files/changelog", e.admin, nil)
	html, _ := cl.JSON(t)["html"].(string)
	if cl.Status != http.StatusOK || !strings.Contains(html, "v2.0.0") || strings.Index(html, "v2.0.0") > strings.Index(html, "v1.0.0") {
		t.Errorf("changelog: %d %s", cl.Status, cl.Body)
	}
	// R-ANS-063: and its documentation fragments, which the entries of other collections take over.
	rid := e.repoID(repo)
	fragments := func() int64 {
		return e.st.Number(`SELECT count(*) FROM ansible_doc_fragments WHERE repo_id = $1 AND fragment = 'conn' AND doc->'options'->0->>'name' = 'url'`, rid)
	}
	if n := fragments(); n != 1 {
		t.Errorf("%d fragments of the cached archive, want 1", n)
	}
	specs := func() int64 { return e.st.Number(`SELECT count(*) FROM ansible_role_specs WHERE repo_id = $1`, rid) }
	// The documentation fetched again replaces its own rows alone, and the document a client gets stays the upstream's.
	e.st.Exec(`DELETE FROM ansible_version_docs WHERE repo_id = $1`, rid)
	e.st.Exec(`DELETE FROM remote_cache_entries WHERE repo_id = $1 AND path = $2`, rid, ansible.DocsDocumentPath("acme", "tools", "2.0.0"))
	if a := e.get(r, repo, "v3/collections/acme/tools/versions/2.0.0/docs-blob/"); a.Status != http.StatusOK || strings.Contains(string(a.Body), "listen_port") {
		t.Fatalf("the upstream's document: %d %s", a.Status, a.Body)
	}
	eventually(t, 10*time.Second, "the rows of the document", func() bool { return e.docsState(repo) == "available" })
	rolesDocs("the archive first, then the documentation")
	// All of them, where an older generator recorded them, are read again from the archive by the reindex the task describe queues, which a
	// starting worker queues itself (Q-ANS-99); the upstream is not asked.
	e.st.Exec(`DELETE FROM ansible_changelogs WHERE repo_id = $1`, rid)
	e.st.Exec(`DELETE FROM ansible_doc_fragments WHERE repo_id = $1`, rid)
	e.st.Exec(`DELETE FROM ansible_role_specs WHERE repo_id = $1`, rid)
	e.st.Start(t, testenv.ReplicaOptions{Name: "all-late", Role: "all", DialOverride: e.dial})
	eventually(t, 60*time.Second, "the changelog, the fragments and the argument specs read again", func() bool {
		return e.st.Number(`SELECT count(*) FROM ansible_changelogs WHERE repo_id = $1 AND format = 'markdown'`, rid) == 1 && fragments() == 1 && specs() == 2
	})
	if a := e.st.Do(r, http.MethodDelete, "/files/"+project+"/"+repo+"/collections/acme/tools/acme-tools-2.0.0.tar.gz", e.admin, nil); a.Status/100 != 2 {
		t.Fatalf("the removal of the archive: %d %s", a.Status, a.Body)
	}
	if n := specs(); n != 0 {
		t.Errorf("%d argument specs after the version went, want none", n)
	}
}
