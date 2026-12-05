//go:build integration

package ansiblelocal

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/formats/ansible/docgen"
)

// docsSpecBytes is a collection with documentation: 8 modules (whose prose names another module and an option of its own), 8 filters,
// 16 module_utils files, a callback configured by ini and env whose prose names other collections, a README with a heading, a file of docs/
// and a role with a README (R-ANS-034 acceptance, R-ANS-048, R-ANS-049, H-2101).
func docsSpecBytes(version string) []byte {
	s := spec(version)
	for i := range 8 {
		s.Files[fmt.Sprintf("plugins/modules/mod_%d.py", i)] = fmt.Sprintf(
			"DOCUMENTATION = r'''\nmodule: mod_%[1]d\nshort_description: Module %[1]d checks a host\ndescription:\n  - C(host) is I(checked).\n  - See M(acme.tools.mod_%[2]d) and O(nested.leaf).\noptions:\n  host:\n    type: str\n    description: The host.\n    required: true\n  nested:\n    type: dict\n    description: Nested.\n    suboptions:\n      leaf:\n        type: int\n        default: 1000\n        description: A leaf.\n'''\nEXAMPLES = '''\n- mod_%[1]d:\n    host: a\n'''\nRETURN = '''\nok:\n  description: Whether it worked.\n  returned: always\n  type: bool\n''' \n", i, 0)
		s.Files[fmt.Sprintf("plugins/filter/f_%d.py", i)] = "x = 1\n"
	}
	s.Files["plugins/callback/timer.py"] = "DOCUMENTATION = r'''\nname: timer\nshort_description: Times tasks\nversion_added: '1.0.0'\n" +
		"description:\n  - Like M(acme.other.thing), P(ansible.builtin.env#lookup) and M(nobody.else.x).\noptions:\n  sort_order:\n    type: str\n    description: The order.\n    ini:\n      - section: callback_timer\n        key: sort_order\n    env:\n      - name: TIMER_SORT_ORDER\n'''\n"
	for i := range 16 {
		s.Files[fmt.Sprintf("plugins/module_utils/u_%d.py", i)] = "x = 1\n"
	}
	s.Files["docs/install.md"] = "# Install\n\nRun it.\n"
	s.Files["roles/web/README.md"] = "# web role\n"
	s.Files["roles/web/tasks/main.yml"] = "- debug: msg=x\n"
	return specBytes(s)
}

func (e *env) packageID() string {
	e.t.Helper()
	l := e.st.Do(e.r, "GET", "/api/v1/packages/lookup?format=ansible&name=acme.tools", e.tokC, nil)
	if l.Status != 200 {
		e.t.Fatalf("lookup: %d %s", l.Status, l.Body)
	}
	id, _ := l.JSON(e.t)["id"].(string)
	return id
}

// TestR_ANS_036_ThePublishedDocumentationIsServedByTheOperationsAndTheRoute: a publish stores the generated documentation with the version; the
// tree has the counts of its groups however one searches, the entry and the file are sanitized HTML, the details announce the documentation,
// and the protocol route serves the document with a validator.
func TestR_ANS_036_ThePublishedDocumentationIsServedByTheOperationsAndTheRoute(t *testing.T) {
	e := newEnv(t)
	other := spec("0.1.0")
	other.Name = "other"
	if a := e.publish(e.tokA, specBytes(other), true); a.Status != 202 {
		t.Fatalf("publish acme.other: %d %s", a.Status, a.Body)
	}
	a := e.publish(e.tokA, docsSpecBytes("1.0.0"), true)
	if a.Status != 202 {
		t.Fatalf("publish: %d %s", a.Status, a.Body)
	}
	if got := e.st.Number(`SELECT entry_count FROM ansible_version_docs WHERE repo_id = $1 AND version = '1.0.0'`, e.repoID()); got != 35 {
		t.Errorf("entry_count = %d, want 9 modules + 8 filters + 16 module_utils + 1 callback + 1 role", got)
	}
	id := e.packageID()
	p := "/api/v1/packages/" + id + "/versions/1.0.0"
	d := e.st.Do(e.r, "GET", p, e.tokC, nil)
	docs, _ := d.JSON(t)["metadata"].(map[string]any)["docs"].(map[string]any)
	if d.Status != 200 || docs["state"] != "available" || docs["source"] != "generated" {
		t.Fatalf("details: %d %s", d.Status, d.Body)
	}

	tree := e.st.Do(e.r, "GET", p+"/docs", e.tokC, nil)
	if tree.Status != 200 {
		t.Fatalf("tree: %d %s", tree.Status, tree.Body)
	}
	counts := func(a map[string]any) map[string]float64 {
		out := map[string]float64{}
		for _, g := range a["groups"].([]any) {
			gm := g.(map[string]any)
			out[gm["category"].(string)] = gm["count"].(float64)
		}
		return out
	}
	doc := tree.JSON(t)
	if c := counts(doc); c["module"] != 9 || c["plugin"] != 25 || c["role"] != 1 || doc["repository"] != project+"/"+repo || doc["state"] != "available" {
		t.Errorf("tree = %v", doc)
	}
	files := doc["files"].([]any)
	if len(files) != 2 || files[0].(map[string]any)["name"] != "README.md" || files[0].(map[string]any)["title"] != "acme.tools 1.0.0" {
		t.Errorf("files = %v", files)
	}
	q := e.st.Do(e.r, "GET", p+"/docs?q=mod_3", e.tokC, nil)
	qd := q.JSON(t)
	if c := counts(qd); q.Status != 200 || c["module"] != 9 || c["plugin"] != 25 || qd["matchCount"] != float64(1) {
		t.Errorf("search: %d %s", q.Status, q.Body)
	}
	if bad := e.st.Do(e.r, "GET", p+"/docs?q=a", e.tokC, nil); bad.Status != 422 || !strings.Contains(string(bad.Body), "invalid_query") {
		t.Errorf("q=a: %d %s", bad.Status, bad.Body)
	}

	entry := e.st.Do(e.r, "GET", p+"/docs/entries/module/mod_2", e.tokC, nil)
	ed := entry.JSON(t)
	opts, _ := ed["options"].([]any)
	if entry.Status != 200 || ed["fullName"] != "acme.tools.mod_2" || ed["hasDocs"] != true || len(opts) != 2 {
		t.Fatalf("entry: %d %s", entry.Status, entry.Body)
	}
	if desc, _ := ed["description"].([]any); len(desc) != 2 || !strings.Contains(desc[0].(string), "<code>host</code>") || !strings.Contains(desc[0].(string), "<em>checked</em>") {
		t.Errorf("description = %v", ed["description"])
	}
	// R-ANS-048: the prose links to the entry the tree holds and to the entry's own option, by addresses the server built.
	if desc, _ := ed["description"].([]any); len(desc) == 2 && (!strings.Contains(desc[1].(string), `<a href="?doc=module/mod_0"><code>acme.tools.mod_0</code></a>`) ||
		!strings.Contains(desc[1].(string), `<a href="#parameter-nested/leaf"><code>nested.leaf</code></a>`)) {
		t.Errorf("the links of the description = %v", desc[1])
	}
	// R-ANS-049: a callback's option answers its configuration, and a generated version_added counts in the collection.
	cb := e.st.Do(e.r, "GET", p+"/docs/entries/callback/timer", e.tokC, nil).JSON(t)
	cbOpt, _ := cb["options"].([]any)
	// H-2101: a collection the reader may read here links to its page, ansible.builtin to the public documentation, anything else is code.
	if desc := fmt.Sprint(cb["description"]); !strings.Contains(desc, `<a href="/projects/`+project+`/packages/ansible/acme.other?doc=module/thing"><code>acme.other.thing</code></a>`) ||
		!strings.Contains(desc, `<a href="`+docgen.BuiltinDocs+`env_lookup.html" rel="nofollow noopener noreferrer"><code>ansible.builtin.env</code></a>`) ||
		!strings.Contains(desc, "<code>nobody.else.x</code>") || strings.Count(desc, "<a ") != 2 {
		t.Errorf("the references to other collections = %s", desc)
	}
	if len(cbOpt) != 1 || cb["versionAddedCollection"] != "acme.tools" ||
		!strings.Contains(fmt.Sprint(cbOpt[0].(map[string]any)["configuration"]), "callback_timer") ||
		!strings.Contains(fmt.Sprint(cbOpt[0].(map[string]any)["configuration"]), "TIMER_SORT_ORDER") {
		t.Errorf("callback = %v", cb)
	}
	sub := opts[1].(map[string]any)["suboptions"].([]any)[0].(map[string]any)
	if sub["default"] != float64(1000) {
		t.Errorf("suboption = %v", sub)
	}
	if none := e.st.Do(e.r, "GET", p+"/docs/entries/module/nope", e.tokC, nil); none.Status != 404 {
		t.Errorf("a missing entry: %d", none.Status)
	}
	if bare := e.st.Do(e.r, "GET", p+"/docs/entries/filter/f_1", e.tokC, nil); bare.Status != 200 || bare.JSON(t)["hasDocs"] != false {
		t.Errorf("an entry without documentation: %d %s", bare.Status, bare.Body)
	}
	role := e.st.Do(e.r, "GET", p+"/docs/entries/role/web", e.tokC, nil)
	if role.Status != 200 || !strings.Contains(string(role.Body), "web role") {
		t.Errorf("role: %d %s", role.Status, role.Body)
	}

	file := e.st.Do(e.r, "GET", p+"/docs/files/README.md", e.tokC, nil)
	if file.Status != 200 || !strings.Contains(string(file.Body), "Tools for the tests") || file.Header.Get("ETag") == "" {
		t.Errorf("file: %d %s", file.Status, file.Body)
	}
	if cached := e.st.Do(e.r, "GET", p+"/docs/files/README.md", e.tokC, nil, "If-None-Match", file.Header.Get("ETag")); cached.Status != 304 {
		t.Errorf("a repeated file read: %d", cached.Status)
	}
	if other := e.st.Do(e.r, "GET", p+"/docs/files/other.md", e.tokC, nil); other.Status != 404 {
		t.Errorf("a file that is not listed: %d", other.Status)
	}

	blob := e.get(e.tokC, "v3/collections/acme/tools/versions/1.0.0/docs-blob/")
	if blob.Status != 200 || blob.Header.Get("ETag") == "" {
		t.Fatalf("docs-blob: %d %s", blob.Status, blob.Body)
	}
	for _, name := range []string{`"content_name":"mod_0"`, `"content_name":"web"`, `"collection_readme"`, `"install.md"`} {
		if !strings.Contains(string(blob.Body), name) {
			t.Errorf("docs-blob lacks %s", name)
		}
	}
	if cached := e.st.Do(e.r, "GET", base+"v3/collections/acme/tools/versions/1.0.0/docs-blob/", e.tokC, nil, "If-None-Match", blob.Header.Get("ETag")); cached.Status != 304 {
		t.Errorf("a repeated docs-blob read: %d", cached.Status)
	}
	if unknown := e.get(e.tokC, "v3/collections/acme/tools/versions/9.9.9/docs-blob/"); unknown.Status != 404 {
		t.Errorf("an unknown version: %d", unknown.Status)
	}

	// R-ANS-045: the generation of the publish, the reads of the route and of the three operations are counted by outcome, and no series
	// names the collection.
	m := e.r.Metrics(t)
	for _, series := range []string{
		`quader_ansible_docs_generated_total{outcome="completed"}`,
		`quader_ansible_docs_read_total{operation="docs_blob",outcome="ok"}`,
		`quader_ansible_docs_read_total{operation="docs_blob",outcome="not_found"}`,
		`quader_ansible_docs_read_total{operation="docs_tree",outcome="ok"}`,
		`quader_ansible_docs_read_total{operation="docs_entry",outcome="ok"}`,
		`quader_ansible_docs_read_total{operation="docs_entry",outcome="not_found"}`,
		`quader_ansible_docs_read_total{operation="docs_file",outcome="ok"}`,
		`quader_ansible_docs_read_total{operation="docs_file",outcome="not_found"}`,
	} {
		if !strings.Contains(m, series) {
			t.Errorf("the metrics lack %s", series)
		}
	}
	for _, l := range strings.Split(m, "\n") {
		if strings.HasPrefix(l, "quader_ansible_docs_") && (strings.Contains(l, "acme") || strings.Contains(l, "tools")) {
			t.Errorf("a series names the user's data: %s", l)
		}
	}
}

// TestR_ANS_033_R_ANS_044_ADeletedVersionLeavesNoDocumentationAndAReindexRebuildsIt: the removal of the version removes its rows; the reindex
// generates the rows of a version that has none from the archive and raises the revision; rows of an older generator are rebuilt once, and a
// second reindex rebuilds none (R-ANS-044).
func TestR_ANS_033_R_ANS_044_ADeletedVersionLeavesNoDocumentationAndAReindexRebuildsIt(t *testing.T) {
	e := newEnv(t)
	for _, v := range []string{"1.0.0", "1.1.0"} {
		if a := e.publish(e.tokA, docsSpecBytes(v), true); a.Status != 202 {
			t.Fatalf("publish %s: %d %s", v, a.Status, a.Body)
		}
	}
	id := e.repoID()
	rowsOf := func(table string) int64 {
		return e.st.Number(`SELECT count(*) FROM `+table+` WHERE repo_id = $1`, id)
	}
	if rowsOf("ansible_version_docs") != 2 {
		t.Fatalf("version rows = %d", rowsOf("ansible_version_docs"))
	}
	e.deleteVersion("1.0.0")
	if got := e.st.Number(`SELECT count(*) FROM ansible_version_docs WHERE repo_id = $1 AND version = '1.0.0'`, id); got != 0 {
		t.Errorf("a deleted version kept %d rows", got)
	}
	if rowsOf("ansible_doc_entries") == 0 || e.st.Number(`SELECT count(*) FROM ansible_doc_entries WHERE repo_id = $1 AND version = '1.0.0'`, id) != 0 {
		t.Errorf("entries after the deletion: %d", rowsOf("ansible_doc_entries"))
	}

	e.st.Exec(`DELETE FROM ansible_version_docs WHERE repo_id = $1`, id)
	before := e.st.Number(`SELECT rev_seq FROM packages WHERE repo_id = $1 AND name = 'acme.tools'`, id)
	reindex := func() {
		t.Helper()
		a := e.st.Do(e.r, "POST", "/api/v1/projects/"+project+"/repositories/"+repo+"/reindex", e.tokAdmin, nil)
		if a.Status != 202 {
			t.Fatalf("reindex: %d %s", a.Status, a.Body)
		}
		jobID, _ := a.JSON(t)["job"].(map[string]any)["id"].(string)
		waitFor(t, "the reindex job", 60*time.Second, func() bool {
			return e.st.Text(`SELECT state FROM job WHERE id = $1::uuid`, jobID) == "succeeded"
		})
	}
	reindex()
	if got := e.st.Number(`SELECT count(*) FROM ansible_version_docs WHERE repo_id = $1 AND version = '1.1.0' AND source = 'generated'`, id); got != 1 {
		t.Errorf("the reindex rebuilt %d rows of the version", got)
	}
	if got := e.st.Number(`SELECT rev_seq FROM packages WHERE repo_id = $1 AND name = 'acme.tools'`, id); got <= before {
		t.Errorf("rev_seq %d did not rise above %d", got, before)
	}
	if blob := e.get(e.tokC, "v3/collections/acme/tools/versions/1.1.0/docs-blob/"); blob.Status != 200 {
		t.Errorf("docs-blob after the reindex: %d", blob.Status)
	}

	// R-ANS-044: rows an older generator wrote are rebuilt by the next reindex, once; the one after rebuilds none.
	built := func() string {
		return e.st.Text(`SELECT generator || ' ' || built_at::text FROM ansible_version_docs WHERE repo_id = $1 AND version = '1.1.0'`, id)
	}
	e.st.Exec(`UPDATE ansible_version_docs SET generator = $2, built_at = built_at - interval '1 hour' WHERE repo_id = $1`, id, docgen.Version-1)
	older := built()
	reindex()
	rebuilt := built()
	if rebuilt == older || !strings.HasPrefix(rebuilt, fmt.Sprintf("%d ", docgen.Version)) {
		t.Errorf("rows of generator %d were not rebuilt by the reindex: %s, then %s", docgen.Version-1, older, rebuilt)
	}
	reindex()
	if again := built(); again != rebuilt {
		t.Errorf("a second reindex rebuilt the rows of the current generator: %s, then %s", rebuilt, again)
	}
}

// TestR_ANS_034_APublishWithAnUnterminatedLiteralIsAcceptedWithAWarning: the generator's bound never fails a publish; the warning is a message
// of the import task and of the tree for a caller who holds deploy.
func TestR_ANS_034_APublishWithAnUnterminatedLiteralIsAcceptedWithAWarning(t *testing.T) {
	e := newEnv(t)
	s := spec("1.0.0")
	s.Files["plugins/modules/open.py"] = "DOCUMENTATION = '''\nshort_description: x\n"
	a := e.publish(e.tokA, specBytes(s), true)
	if a.Status != 202 {
		t.Fatalf("publish: %d %s", a.Status, a.Body)
	}
	task := e.task(e.tokA, a)
	if !strings.Contains(fmt.Sprint(task["messages"]), "docs_literal_unterminated") {
		t.Errorf("the task = %v", task["messages"])
	}
	id := e.packageID()
	p := "/api/v1/packages/" + id + "/versions/1.0.0/docs"
	withDeploy := e.st.Do(e.r, "GET", p, e.tokA, nil)
	if !strings.Contains(string(withDeploy.Body), "docs_literal_unterminated") {
		t.Errorf("a deployer sees no warning: %s", withDeploy.Body)
	}
	if readOnly := e.st.Do(e.r, "GET", p, e.tokC, nil); strings.Contains(string(readOnly.Body), "docs_literal_unterminated") {
		t.Errorf("a reader sees the warnings: %s", readOnly.Body)
	}
}

// TestR_ANS_036_ImportTasksCanBeFilteredByCollectionAndVersion: Q-API-262.
func TestR_ANS_036_ImportTasksCanBeFilteredByCollectionAndVersion(t *testing.T) {
	e := newEnv(t)
	e.mustPublish("1.0.0")
	e.mustPublish("1.1.0")
	u := "/api/v1/projects/" + project + "/repositories/" + repo + "/ansible/imports"
	count := func(q string) int {
		a := e.st.Do(e.r, "GET", u+q, e.tokA, nil)
		if a.Status != 200 {
			t.Fatalf("%s: %d %s", q, a.Status, a.Body)
		}
		return len(a.JSON(t)["items"].([]any))
	}
	if count("") != 2 || count("?package=acme.tools") != 2 || count("?package=acme.tools&version=1.1.0") != 1 || count("?package=acme.other") != 0 || count("?version=9.9.9") != 0 {
		t.Error("the filters package and version do not narrow the list")
	}
}
