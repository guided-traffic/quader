//go:build integration

package ansiblelocal

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/formats/ansible/collection/collectiontest"
	"github.com/guided-traffic/quader/internal/formats/ansible/docgen"
	"github.com/guided-traffic/quader/test/integration/testenv"
)

// contentSpec is a collection of about two kilobytes with what the documentation site shows beyond a plugin's own documentation: a
// module that extends a fragment of the collection and one of ansible.builtin, a role with two entry points, one whose argument specs are no YAML, and a changelog.yaml.
func contentSpec(version string) collectiontest.Spec {
	s := spec(version)
	s.Files["plugins/doc_fragments/conn.py"] = "class ModuleDocFragment(object):\n    DOCUMENTATION = r'''\noptions:\n  api_url:\n" +
		"    type: str\n    required: true\n    description: The API.\nnotes:\n  - From the fragment.\n'''\n"
	s.Files["plugins/modules/ping.py"] = "DOCUMENTATION = r'''\nmodule: ping\nshort_description: Pings\n" +
		"extends_documentation_fragment: [acme.tools.conn, ansible.builtin.files]\noptions:\n  host: {type: str, description: The host.}\n'''\n"
	s.Files["roles/web/meta/argument_specs.yml"] = "argument_specs:\n  main:\n    short_description: Installs\n" +
		"    description: [Set O(tls.cert).]\n    options:\n      tls:\n        type: dict\n        description: TLS.\n" +
		"        options:\n          cert: {type: path, required: true, description: The certificate.}\n" +
		"  reload:\n    short_description: Reloads\n    options:\n      graceful: {type: bool, default: true, description: Waits.}\n"
	s.Files["roles/broker/meta/argument_specs.yml"] = "argument_specs: [\n"
	s.Files["changelogs/changelog.yaml"] = "releases:\n  1.0.0:\n    changes:\n      release_summary: First.\n" +
		"  1.1.0:\n    changes:\n      bugfixes:\n      - ping - a <b>tag</b> stays text.\n"
	return s
}

// TestR_ANS_051_R_ANS_052_R_ANS_053_TheFragmentsTheEntryPointsAndTheChangelogAreServed: the operations answer the merged option and the
// fragment that was not merged, the role's entry points with the anchor of an entry point's option, and the changelog in the tree and as
// a file, rendered with its tag as text; the task describe, which a starting worker queues, has the reindex rebuild a changelog an
// older generator recorded (Q-ANS-99).
// Integration, about 3 s (one stack, a second replica started), archives of about 2 KiB.
func TestR_ANS_051_R_ANS_052_R_ANS_053_TheFragmentsTheEntryPointsAndTheChangelogAreServed(t *testing.T) {
	e := newEnv(t)
	if a := e.publish(e.tokA, collectiontest.Build(contentSpec("1.1.0")), true); a.Status != 202 {
		t.Fatalf("publish: %d %s", a.Status, a.Body)
	}
	p := "/api/v1/packages/" + e.packageID() + "/versions/1.1.0"
	// The management API's requests go to a replica of the role api, which serves no package protocol and builds no format host
	// (R-ARCH-001, Q-ARCH-1070).
	apiRep := e.st.Start(t, testenv.ReplicaOptions{Name: "api-a", Role: "api"})

	ping := e.st.Do(apiRep, "GET", p+"/docs/entries/module/ping", e.tokC, nil).JSON(t)
	opts := fmt.Sprint(ping["options"])
	if !strings.Contains(opts, "api_url") || fmt.Sprint(ping["extendsFragments"]) != "[ansible.builtin.files]" ||
		!strings.Contains(fmt.Sprint(ping["notes"]), "From the fragment") {
		t.Errorf("module = %v", ping)
	}

	web := e.st.Do(apiRep, "GET", p+"/docs/entries/role/web", e.tokC, nil).JSON(t)
	eps, _ := web["entryPoints"].([]any)
	if len(eps) != 2 || web["shortDescription"] != "Installs" {
		t.Fatalf("role = %v", web)
	}
	main := eps[0].(map[string]any)
	if main["name"] != "main" || !strings.Contains(fmt.Sprint(main["description"]), `href="#parameter-main--tls/cert"`) ||
		!strings.Contains(fmt.Sprint(main["options"]), "cert") {
		t.Errorf("main = %v", main)
	}

	// Who only reads the collection learns that the options of a role are missing, by the code alone.
	if a := e.st.Do(apiRep, "GET", p+"/docs/entries/role/broker", e.tokC, nil); a.Status != 200 || a.JSON(t)["optionsRefused"] != "docs_yaml_refused" {
		t.Errorf("the role whose argument specs are no YAML: %d %s", a.Status, a.Body)
	}

	tree := e.st.Do(apiRep, "GET", p+"/docs", e.tokC, nil).JSON(t)
	cl, _ := tree["changelog"].(map[string]any)
	if cl["name"] != "changelog" || cl["source"] != "changelogs/changelog.yaml" || cl["format"] != "markdown" || cl["truncated"] != false {
		t.Errorf("tree's changelog = %v", tree["changelog"])
	}
	file := e.st.Do(apiRep, "GET", p+"/docs/files/changelog", e.tokC, nil)
	f := file.JSON(t)
	html, _ := f["html"].(string)
	if file.Status != 200 || f["contentType"] != "text/markdown" || strings.Index(html, "v1.1.0") > strings.Index(html, "v1.0.0") ||
		!strings.Contains(html, "&lt;b&gt;tag&lt;/b&gt;") || strings.Contains(html, "<b>") {
		t.Errorf("changelog: %d %s", file.Status, file.Body)
	}

	// R-UI-060: the details announce the changelog in every state of the documentation, the state none included (its rows gone, as a
	// remote's with the fetch off), and the file operation still answers it.
	id := e.repoID()
	announced := func() map[string]any {
		m, _ := e.st.Do(apiRep, "GET", p, e.tokC, nil).JSON(t)["metadata"].(map[string]any)
		docs, _ := m["docs"].(map[string]any)
		return docs
	}
	if d := announced(); d["state"] != "available" || d["changelog"] != true {
		t.Errorf("metadata.docs = %v", d)
	}
	e.st.Exec(`DELETE FROM ansible_version_docs WHERE repo_id = $1`, id)
	if d := announced(); d["state"] != "none" || d["changelog"] != true {
		t.Errorf("metadata.docs without the documentation = %v", d)
	}
	if f := e.st.Do(apiRep, "GET", p+"/docs/files/changelog", e.tokC, nil); f.Status != 200 {
		t.Errorf("the changelog in the state none: %d %s", f.Status, f.Body)
	}

	// A changelog an older generator recorded, and the fragments it did not keep (R-ANS-063), are read again by the reindex the task describe queues; a starting worker queues the task.
	stale := func() {
		e.st.Exec(`UPDATE ansible_changelogs SET generator = $2, body = 'old' WHERE repo_id = $1`, id, docgen.Version-1)
		e.st.Exec(`DELETE FROM ansible_doc_fragments WHERE repo_id = $1`, id)
	}
	current := func() bool {
		return e.st.Number(`SELECT count(*) FROM ansible_changelogs WHERE repo_id = $1 AND generator = $2 AND body <> 'old'`, id, docgen.Version) == 1 &&
			e.st.Number(`SELECT count(*) FROM ansible_doc_fragments WHERE repo_id = $1 AND fragment = 'conn'`, id) == 1
	}
	stale()
	e.st.Start(t, testenv.ReplicaOptions{Name: "web-late", Role: "all"})
	waitFor(t, "the reindex the task describe queued", 60*time.Second, current)
}

// TestR_ARCH_028_ACollectionWhoseTextHoldsWhatTheDatabaseRefusesIsPublished: PostgreSQL takes the rows of a collection whose metadata,
// README, file, role, module and changelog hold U+0000, as a byte and as an escape, and the documentation shows U+FFFD in its place; what
// becomes of each text is the unit tests'. Integration, about 1 s with its stack, an archive of about 1 KiB.
func TestR_ARCH_028_ACollectionWhoseTextHoldsWhatTheDatabaseRefusesIsPublished(t *testing.T) {
	e := newEnv(t)
	s := spec("1.0.0")
	s.Info = map[string]any{"description": "to\x00ols"}
	s.Files["README.md"] = "# to\x00ols\n"
	s.Files["docs/guide.md"] = "gui\x00de\n"
	s.Files["roles/web/README.md"] = "ro\x00le\n"
	s.Files["plugins/modules/ping.py"] = "DOCUMENTATION = r'''\nmodule: ping\nshort_description: Pings\ndescription: \"pro\\0be\"\n'''\n"
	s.Files["changelogs/changelog.yaml"] = "releases:\n  1.0.0:\n    changes:\n      release_summary: \"fir\\0st\"\n"
	if a := e.publish(e.tokA, collectiontest.Build(s), true); a.Status != 202 {
		t.Fatalf("publish: %d %s", a.Status, a.Body)
	}
	if got := e.st.Text(`SELECT collection_info->>'description' FROM ansible_collection_versions WHERE repo_id = $1`, e.repoID()); got != "to\uFFFDols" {
		t.Errorf("the stored description = %q", got)
	}
	p := "/api/v1/packages/" + e.packageID() + "/versions/1.0.0"
	for path, want := range map[string]string{
		"/docs/entries/module/ping": "pro\uFFFDbe", "/docs/files/changelog": "fir\uFFFDst", "/docs/files/guide.md": "gui\uFFFDde",
	} {
		if a := e.st.Do(e.r, "GET", p+path, e.tokC, nil); a.Status != 200 || !strings.Contains(fmt.Sprint(a.JSON(t)), want) {
			t.Errorf("GET %s: %d %s, want %q", path, a.Status, a.Body, want)
		}
	}
}
