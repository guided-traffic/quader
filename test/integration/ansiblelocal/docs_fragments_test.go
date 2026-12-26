//go:build integration

package ansiblelocal

import (
	"fmt"
	"net/http"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/formats/ansible/collection/collectiontest"
	"github.com/guided-traffic/quader/internal/packages/view"
	"github.com/guided-traffic/quader/test/integration/testenv"
)

// baseSpec is acme.base, whose fragment conn has one option, named after the version so that a page shows which one it took over.
func baseSpec(version string) collectiontest.Spec {
	return collectiontest.Spec{Namespace: "acme", Name: "base", Version: version, Files: map[string]string{
		"README.md": "# acme.base\n",
		"plugins/doc_fragments/conn.py": "class ModuleDocFragment(object):\n    DOCUMENTATION = r'''\noptions:\n  url_of_" +
			strings.ReplaceAll(version, ".", "_") + ": {type: str, version_added: 0.9.0, description: The address.}\nnotes: [From acme.base.]\n'''\n",
	}}
}

// TestR_ANS_063_AModuleTakesTheOptionsOfAFragmentOfAnotherCollectionOver: the page of a module names its fragments of other collections in
// its rows and merges them at the read. A reader gets the fragment of a collection another repository holds, in the newest version the
// module's collection admits, with the place it came from; one who may not read that repository gets its name alone. The collection's own
// repository goes first, a version uploaded later shows at the next read and a deleted one is gone from it, and docs-blob/ takes over what
// the same address serves. Integration, about 2 s with its stack, archives of about 1 KiB.
func TestR_ANS_063_AModuleTakesTheOptionsOfAFragmentOfAnotherCollectionOver(t *testing.T) {
	const other = "ansible-other"
	e := newEnvOpts(t, envOpts{seed: func(e *env) {
		e.st.Repository(other, "local", "ansible", `{"local":{"packageOwnership":"off"}}`)
		e.st.Policy("ansible-other-writers", []string{"read", "deploy", "delete"}, []string{other}, e.alice)
	}})
	put := func(repo string, s collectiontest.Spec) {
		t.Helper()
		body, ct := form(collectiontest.Build(s), true, "")
		a := e.st.Do(e.r, "POST", "/api/ansible/"+project+"/"+repo+"/v3/artifacts/collections/", e.tokA, body, "Content-Type", ct)
		if a.Status != http.StatusAccepted {
			t.Fatalf("publish %s.%s %s: %d %s", s.Namespace, s.Name, s.Version, a.Status, a.Body)
		}
	}
	tools := spec("1.0.0")
	tools.Dependencies = map[string]string{"acme.base": ">=1.0.0,<2.0.0"}
	tools.Files["plugins/modules/ping.py"] = "DOCUMENTATION = r'''\nmodule: ping\nshort_description: Pings\n" +
		"extends_documentation_fragment: [acme.base.conn, ansible.builtin.files, nobody.holds.it]\noptions:\n  host: {type: str, description: The host.}\n'''\n"
	put(repo, tools)
	for _, v := range []string{"1.0.0", "1.1.0", "2.0.0"} {
		put(other, baseSpec(v))
	}

	page := func(token string) (doc map[string]any, options string) {
		t.Helper()
		a := e.st.Do(e.r, "GET", "/api/v1/packages/"+view.ID("ansible", "acme.tools")+"/versions/1.0.0/docs/entries/module/ping", token, nil)
		if a.Status != http.StatusOK {
			t.Fatalf("the entry: %d %s", a.Status, a.Body)
		}
		doc = a.JSON(t)
		var names []string
		for _, o := range doc["options"].([]any) {
			names = append(names, fmt.Sprint(o.(map[string]any)["name"]))
		}
		return doc, strings.Join(names, " ")
	}
	blob := func() testenv.Answer {
		t.Helper()
		return e.get(e.tokC, "v3/collections/acme/tools/versions/1.0.0/docs-blob/")
	}
	const rest = "[ansible.builtin.files nobody.holds.it]"

	doc, options := page(e.tokA)
	merged := fmt.Sprint(doc["mergedFragments"])
	if options != "host url_of_1_1_0" || fmt.Sprint(doc["extendsFragments"]) != rest || !strings.Contains(fmt.Sprint(doc["notes"]), "From acme.base.") {
		t.Errorf("a reader of both repositories: options %q, %v", options, doc)
	}
	if merged != "[map[collection:acme.base name:acme.base.conn repository:it/ansible-other version:1.1.0]]" {
		t.Errorf("the merged fragments = %s", merged)
	}
	if doc, options := page(e.tokC); options != "host" || fmt.Sprint(doc["extendsFragments"]) != "[acme.base.conn ansible.builtin.files nobody.holds.it]" ||
		doc["mergedFragments"] != nil || strings.Contains(fmt.Sprint(doc), "ansible-other") {
		t.Errorf("a reader of the module's repository alone: options %q, %v", options, doc)
	}
	named := blob()
	if named.Status != http.StatusOK || strings.Contains(string(named.Body), "url_of_") {
		t.Errorf("docs-blob/ of a repository without the collection: %d %s", named.Status, named.Body)
	}

	put(repo, baseSpec("1.0.0"))
	for who, token := range map[string]string{"alice": e.tokA, "carol": e.tokC} {
		if doc, options := page(token); options != "host url_of_1_0_0" || !strings.Contains(fmt.Sprint(doc["mergedFragments"]), "it/"+repo) {
			t.Errorf("%s once the module's own repository holds the collection: options %q, %v", who, options, doc)
		}
	}
	if a := blob(); !strings.Contains(string(a.Body), "url_of_1_0_0") || a.Header.Get("ETag") == named.Header.Get("ETag") {
		t.Errorf("docs-blob/ once the same repository holds the collection: %s %s", a.Header.Get("ETag"), a.Body)
	}

	if err := e.st.RemoveAsCleanup(e.r, repo, e.st.VersionFiles(repo, "acme.base", "1.0.0")); err != nil {
		t.Fatalf("the removal of acme.base: %v", err)
	}
	if _, options := page(e.tokC); options != "host" {
		t.Errorf("after the collection is deleted: options %q", options)
	}
	if n := e.st.Number(`SELECT count(*) FROM ansible_doc_fragments WHERE repo_id = $1 AND name = 'acme.base'`, e.repoID()); n != 0 {
		t.Errorf("%d fragments of a deleted version are left", n)
	}
}
