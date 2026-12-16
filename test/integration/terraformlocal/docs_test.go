//go:build integration

package terraformlocal

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"encoding/json"
	"fmt"
	"mime/multipart"
	"net/http"
	"net/textproto"
	"net/url"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/packages/view"
	"github.com/guided-traffic/quader/test/integration/testenv"
)

// docsArchive is a provider's docs/ folder as tfplugindocs lays it out, a few hundred bytes: the overview with a callout, a resource
// with a subcategory and a guide. link adds a symbolic link, which the reader refuses.
func docsArchive(t *testing.T, link bool) []byte {
	t.Helper()
	files := []struct{ name, body string }{
		{"docs/guides/getting-started.md", "---\npage_title: \"Getting started\"\n---\n\n# Getting started\n"},
		{"docs/index.md", "---\npage_title: \"Provider: Inventory\"\n---\n\n# Inventory Provider\n\n-> The provider reads `INVENTORY_TOKEN`.\n"},
		{"docs/resources/item.md", "---\npage_title: \"inventory_item Resource\"\nsubcategory: \"Items\"\ndescription: |-\n  Manages one item.\n---\n\n" +
			"# inventory_item (Resource)\n\nManages one item of the inventory.\n"},
	}
	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gz)
	for _, f := range files {
		if err := tw.WriteHeader(&tar.Header{Name: f.name, Mode: 0o644, Size: int64(len(f.body)), ModTime: time.Unix(0, 0)}); err != nil {
			t.Fatal(err)
		}
		if _, err := tw.Write([]byte(f.body)); err != nil {
			t.Fatal(err)
		}
	}
	if link {
		if err := tw.WriteHeader(&tar.Header{Name: "docs/resources/link.md", Typeflag: tar.TypeSymlink, Linkname: "../index.md", ModTime: time.Unix(0, 0)}); err != nil {
			t.Fatal(err)
		}
	}
	if err := tw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := gz.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

// publishProviderAt publishes acme/inventory at ver: the two fixture zips under the version's names, the manifest and, when docs is
// not nil, the archive of the documentation.
func (e *env) publishProviderAt(ver string, docs []byte) testenv.Answer {
	e.t.Helper()
	rel := "terraform-provider-inventory_" + ver + "_"
	var buf bytes.Buffer
	w := multipart.NewWriter(&buf)
	add := func(name string, body []byte) {
		h := textproto.MIMEHeader{}
		h.Set("Content-Disposition", fmt.Sprintf(`form-data; name="file"; filename=%q`, name))
		pw, err := w.CreatePart(h)
		if err == nil {
			_, err = pw.Write(body)
		}
		if err != nil {
			e.t.Fatal(err)
		}
	}
	for _, platform := range []string{"darwin_arm64", "linux_amd64"} {
		add(rel+platform+".zip", fixture(e.t, filepath.Join("provider", providerRel+platform+".zip")))
	}
	add(rel+"manifest.json", []byte(manifestJSON))
	if docs != nil {
		add(rel+"docs.tar.gz", docs)
	}
	if err := w.Close(); err != nil {
		e.t.Fatal(err)
	}
	return e.st.Do(e.r, http.MethodPut, providerBase+"upload/providers/"+providerName+"/"+ver, e.tokAdmin, buf.Bytes(),
		"Content-Type", w.FormDataContentType())
}

// TestR_TF_023_AProviderVersionShowsItsDocumentation: a publish with the archive of the documentation answers the index and a page on a
// replica of role api, the page rendered and tagged; a publish without it answers none; an archive with a link answers 422
// terraform_invalid_docs and stores nothing of the version. The documentation is wiki content: a caller who reads the version and not
// the wiki finds neither the operations nor the member of the version's details. The reindex rebuilds a lost set from the stored archive,
// and a delete removes it with the version (R-TF-023, R-TF-011, R-AUTHZ-034). The package search finds the provider by a resource's name
// only for a reader of its wiki (R-API-029, Q-TF-82).
//
// Integration, area terraformlocal: the two fixture zips of a few hundred bytes and three archives of under 1 KB, an RSA-3072 key
// generated at the creation, one reindex job; a few seconds with the two replicas' start, of which the search's five requests take
// milliseconds.
func TestR_TF_023_AProviderVersionShowsItsDocumentation(t *testing.T) {
	e := newEnv(t)
	mgmt := "/api/v1/projects/" + project + "/repositories/" + providerRepo
	if a := e.st.Do(e.r, http.MethodPost, "/api/v1/projects/"+project+"/repositories", e.tokAdmin,
		map[string]any{"key": providerRepo, "class": "local", "format": "terraform"}); a.Status != http.StatusCreated {
		t.Fatalf("the creation of the repository: %d %s", a.Status, a.Body)
	}
	// The artifacts are public and the wiki is private: an anonymous caller reads the version and not its documentation.
	e.st.Exec(`UPDATE repositories SET visibility_artifacts = 'public', visibility_wiki = 'private' WHERE key = $1`, providerRepo)
	// The replica of the role api starts after the repository exists, so its list of repositories holds it from the start: a replica
	// that runs already learns of a new repository a moment later, and a read in that moment does not find the version.
	api := e.st.Start(t, testenv.ReplicaOptions{Name: "api-a", Role: "api"})
	id := e.st.Number(`SELECT r.id FROM repositories r JOIN project p ON p.id = r.project_id WHERE p.key = $1 AND r.key = $2`, project, providerRepo)
	pkg := "/api/v1/packages/" + url.PathEscape(view.ID("terraform", providerName)) + "/versions/"

	if a := e.publishProviderAt("0.1.0", docsArchive(t, true)); a.Status != http.StatusUnprocessableEntity || a.Code(t) != "terraform_invalid_docs" {
		t.Errorf("an archive with a link: %d %s", a.Status, a.Body)
	}
	if n := e.st.Number(`SELECT (SELECT count(*) FROM tf_versions WHERE repo_id = $1) + (SELECT count(*) FROM tf_doc_sets WHERE repo_id = $1) +
		(SELECT count(*) FROM items WHERE repo_id = $1)`, id); n != 0 {
		t.Errorf("a refused publish stored %d rows", n)
	}
	if a := e.publishProviderAt("0.2.0", nil); a.Status != http.StatusCreated {
		t.Fatalf("the publish without documentation: %d %s", a.Status, a.Body)
	}
	if a := e.st.Do(api, http.MethodGet, pkg+"0.2.0/provider-docs", e.tokAdmin, nil); a.Status != http.StatusNotFound {
		t.Errorf("the index of a version without documentation: %d %s", a.Status, a.Body)
	}
	if a := e.publishProviderAt("0.3.0", docsArchive(t, false)); a.Status != http.StatusCreated {
		t.Fatalf("the publish with documentation: %d %s", a.Status, a.Body)
	}
	// The pages' Markdown counts into the repository's usage beside the files' bytes, so the quota measures it (R-STOR-049): the gross
	// figure, the folded row and the deltas, is the stored files' sizes and the pages' bodies, after every write of a set.
	usage := func(when string) {
		t.Helper()
		gross := e.st.Number(`SELECT COALESCE((SELECT logical_bytes FROM repository_usage WHERE repo_id = $1), 0)
			+ COALESCE((SELECT sum(logical_bytes) FROM storage_usage_deltas WHERE repo_id = $1), 0)`, id)
		want := e.st.Number(`SELECT COALESCE((SELECT sum(size) FROM items WHERE repo_id = $1 AND kind = 'file' AND trashed_at IS NULL), 0)
			+ COALESCE((SELECT sum(octet_length(body)) FROM tf_doc_pages WHERE repo_id = $1), 0)`, id)
		pages := e.st.Number(`SELECT COALESCE(sum(octet_length(body)), 0) FROM tf_doc_pages WHERE repo_id = $1`, id)
		if gross != want {
			t.Errorf("%s: the repository's usage is %d bytes, its files and its pages' %d bytes (%d of pages)", when, gross, want, pages)
		}
	}
	usage("after the publish with documentation")
	if n := e.st.Number(`SELECT COALESCE(sum(octet_length(body)), 0) FROM tf_doc_pages WHERE repo_id = $1`, id); n == 0 {
		t.Fatal("the publish stored no page")
	}

	type entry struct{ Slug, Title, Name string }
	type index struct {
		Repository, Source string
		Pages, Ignored     int
		Groups             []struct {
			Kind          string
			Count         int
			Subcategories []struct {
				Name    string
				Entries []entry
			}
		}
	}
	readIndex := func() index {
		t.Helper()
		a := e.st.Do(api, http.MethodGet, pkg+"0.3.0/provider-docs", e.tokAdmin, nil)
		var idx index
		if a.Status != http.StatusOK || json.Unmarshal(a.Body, &idx) != nil {
			t.Fatalf("the index on the api replica: %d %s", a.Status, a.Body)
		}
		return idx
	}
	idx := readIndex()
	kinds := []string{}
	for _, g := range idx.Groups {
		kinds = append(kinds, g.Kind)
	}
	if idx.Repository != project+"/"+providerRepo || idx.Source != "publish" || idx.Pages != 3 || strings.Join(kinds, ",") != "overview,guides,resources" ||
		idx.Groups[2].Subcategories[0].Name != "Items" || idx.Groups[2].Subcategories[0].Entries[0] != (entry{"item", "inventory_item Resource", "inventory_item"}) {
		t.Errorf("the index %+v", idx)
	}

	page := e.st.Do(api, http.MethodGet, pkg+"0.3.0/provider-docs/resources/item", e.tokAdmin, nil)
	var p struct{ Kind, Slug, Name, Subcategory, Description, HTML string }
	if page.Status != http.StatusOK || json.Unmarshal(page.Body, &p) != nil || p.Name != "inventory_item" || p.Description != "Manages one item." ||
		!strings.Contains(p.HTML, "Manages one item of the inventory.") || page.Header.Get("ETag") == "" {
		t.Errorf("the page on the api replica: %d %s", page.Status, page.Body)
	}
	if a := e.st.Do(api, http.MethodGet, pkg+"0.3.0/provider-docs/resources/item", e.tokAdmin, nil, "If-None-Match", page.Header.Get("ETag")); a.Status != http.StatusNotModified {
		t.Errorf("the page with its tag: %d", a.Status)
	}
	if a := e.st.Do(api, http.MethodGet, pkg+"0.3.0/provider-docs/overview/index", e.tokAdmin, nil); !strings.Contains(string(a.Body), `\u003cblockquote\u003e`) {
		t.Errorf("the overview's callout is no quote: %d %s", a.Status, a.Body)
	}
	if a := e.st.Do(api, http.MethodGet, pkg+"0.3.0/provider-docs/resources/nope", e.tokAdmin, nil); a.Status != http.StatusNotFound {
		t.Errorf("a page the set does not hold: %d", a.Status)
	}

	// Wiki content: the anonymous caller reads the version without the member and finds no documentation.
	if a := e.st.Do(api, http.MethodGet, pkg+"0.3.0", "", nil); a.Status != http.StatusOK || strings.Contains(string(a.Body), `"providerDocs"`) {
		t.Errorf("the anonymous version's details: %d %s", a.Status, a.Body)
	}
	if a := e.st.Do(api, http.MethodGet, pkg+"0.3.0", e.tokAdmin, nil); !strings.Contains(string(a.Body), `"providerDocs":{"listed":3,"pages":3,"source":"publish"}`) {
		t.Errorf("the administrator's version's details: %d %s", a.Status, a.Body)
	}
	for _, path := range []string{"0.3.0/provider-docs", "0.3.0/provider-docs/resources/item"} {
		if a := e.st.Do(api, http.MethodGet, pkg+path, "", nil); a.Status != http.StatusNotFound {
			t.Errorf("the anonymous %s: %d %s", path, a.Status, a.Body)
		}
	}

	// The package search and the suggestions find the provider by its resource's name, inventory_item, only for a caller who may read
	// its wiki (R-API-029, Q-TF-82): the administrator reads both, the anonymous caller the version alone and finds nothing by the name.
	t.Run("R-API-029 a provider is found by a resource's name only by a reader of its wiki", func(t *testing.T) {
		e := e.at(t)
		finds := func(token, path string) bool {
			t.Helper()
			a := e.st.Do(api, http.MethodGet, path, token, nil)
			if a.Status != http.StatusOK {
				t.Fatalf("%s: %d %s", path, a.Status, a.Body)
			}
			return strings.Contains(string(a.Body), `"name":"`+providerName+`"`)
		}
		for _, path := range []string{"/api/v1/packages?format=terraform&q=inventory_item&sort=relevance", "/api/v1/search/suggestions?q=inventory_item&kind=package"} {
			if !finds(e.tokAdmin, path) {
				t.Errorf("the administrator does not find the provider by its resource's name: %s", path)
			}
			if finds("", path) {
				t.Errorf("the anonymous caller, who may not read the wiki, finds the provider by its resource's name: %s", path)
			}
		}
		if !finds("", "/api/v1/packages?format=terraform&q=inventory") {
			t.Error("the anonymous caller does not find the provider by its name")
		}
	})

	// The reindex rebuilds a lost set from the stored archive.
	e.st.Exec(`DELETE FROM tf_doc_sets WHERE repo_id = $1`, id)
	usage("after the set's removal")
	if a := e.st.Do(e.r, http.MethodPost, mgmt+"/reindex", e.tokAdmin, nil); a.Status != http.StatusAccepted {
		t.Fatalf("reindex: %d %s", a.Status, a.Body)
	}
	waitFor(t, "the reindex job", 30*time.Second, func() bool {
		return e.st.Number(`SELECT count(*) FROM job WHERE kind = 'terraform-reindex' AND state = 'succeeded'`) == 1
	})
	if idx := readIndex(); idx.Pages != 3 || idx.Source != "publish" {
		t.Errorf("the index after the reindex %+v", idx)
	}
	usage("after the reindex")

	// A permanent delete removes the set with the version; the trash keeps both for the restore (storage.md R-STOR-022).
	e.st.Exec(`UPDATE storage_settings SET trash_enabled = false WHERE id = 1`)
	if a := e.st.Do(e.r, http.MethodDelete, mgmt+"/items?path="+url.QueryEscape("providers/"+providerName+"/0.3.0/"+providerRel+"linux_amd64.zip"), e.tokAdmin, nil); a.Status != http.StatusNoContent {
		t.Fatalf("the delete: %d %s", a.Status, a.Body)
	}
	if n := e.st.Number(`SELECT (SELECT count(*) FROM tf_doc_sets WHERE repo_id = $1) + (SELECT count(*) FROM tf_doc_pages WHERE repo_id = $1)`, id); n != 0 {
		t.Errorf("%d rows of the documentation after the delete", n)
	}
	usage("after the delete")
	if a := e.st.Do(api, http.MethodGet, pkg+"0.3.0/provider-docs", e.tokAdmin, nil); a.Status != http.StatusNotFound {
		t.Errorf("the index of a deleted version: %d", a.Status)
	}
}
