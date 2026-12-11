package terraform

import (
	"context"
	"net/http"
	"testing"

	"github.com/guided-traffic/quader/internal/formats/formattest"
	"github.com/guided-traffic/quader/internal/formats/terraform/rows"
)

// TestR_TF_023_APublishCarriesItsDocumentation: the archive of the documentation is an optional part of the publish; its pages are
// written with the version, the same zips and the same archive again are the same version, another archive or none is another one, and
// an archive the reader refuses answers 422 terraform_invalid_docs and stores nothing of the version (R-TF-023). Milliseconds; the two
// fixture zips and archives of a few hundred bytes.
func TestR_TF_023_APublishCarriesItsDocumentation(t *testing.T) {
	mem := newMem()
	h := formattest.NewHost(Format{}, formattest.HostOptions{Data: mem, RepoKey: "tf-local", Resolver: noShadow{}})
	docs := docsArchive(nil)
	r, err := providerUpload{ver: "0.3.0", publisher: true, docs: docs}.send(h)
	if err != nil || r.Code != http.StatusCreated {
		t.Fatalf("publish: %v %d %s", err, r.Code, r.Body.String())
	}
	set, ok := docSetOf(mem, providerPkg, "0.3.0")
	if !ok || set.Source != rows.DocSourcePublish || len(set.Pages) != 3 || set.Ignored != 0 {
		t.Fatalf("the stored set %+v (found %v)", set, ok)
	}
	if p := set.Pages[1]; p.Kind != rows.DocGuides || set.Pages[0].Kind != rows.DocOverview || set.Pages[2].Kind != rows.DocResources ||
		set.Pages[2].Subcategory != "Items" || set.Pages[2].Description != docsSample {
		t.Errorf("the pages %+v", set.Pages)
	}

	if again, _ := (providerUpload{ver: "0.3.0", docs: docs}).send(h); again.Code != http.StatusOK {
		t.Errorf("the same zips and archive again: %d %s", again.Code, again.Body.String())
	}
	if none, _ := (providerUpload{ver: "0.3.0"}).send(h); none.Code != http.StatusConflict || problemCode(t, none) != CodeVersionExists {
		t.Errorf("the same zips without the archive: %d %s", none.Code, none.Body.String())
	}
	other := docsArchive(map[string]string{"docs/guides/more.md": "# More\n"})
	if o, _ := (providerUpload{ver: "0.3.0", docs: other}).send(h); o.Code != http.StatusConflict || problemCode(t, o) != CodeVersionExists {
		t.Errorf("another archive: %d %s", o.Code, o.Body.String())
	}

	for name, archive := range map[string][]byte{
		"a symbolic link": docsArchive(map[string]string{"docs/resources/link.md": "->"}),
		"a parent step":   docsArchive(map[string]string{"docs/../escape.md": "# Escape\n"}),
		"no archive":      []byte("not gzip"),
	} {
		bad, _ := providerUpload{ver: "0.4.0", publisher: true, docs: archive}.send(h)
		if bad.Code != http.StatusUnprocessableEntity || problemCode(t, bad) != CodeInvalidDocs {
			t.Errorf("%s: %d %s", name, bad.Code, bad.Body.String())
		}
	}
	if _, ok := docSetOf(mem, providerPkg, "0.4.0"); ok || versionOf(mem, providerPkg, "0.4.0") {
		t.Error("a refused archive stored the version or its documentation")
	}
	if r, _ := (providerUpload{ver: "0.4.0"}).send(h); r.Code != http.StatusCreated {
		t.Fatalf("a publish without the archive: %d %s", r.Code, r.Body.String())
	}
	if _, ok := docSetOf(mem, providerPkg, "0.4.0"); ok {
		t.Error("a publish without the archive has a documentation set")
	}
}

// TestR_TF_023_TheTrashKeepsTheDocumentation: a version moved to the trash keeps its set for the restore, the restore brings it back with
// it, and a delete removes it with the version's row (R-TF-023, R-TF-011). Milliseconds; the two fixture zips and an archive of a few
// hundred bytes.
func TestR_TF_023_TheTrashKeepsTheDocumentation(t *testing.T) {
	ctx := context.Background()
	mem := newMem()
	h := formattest.NewHost(Format{}, formattest.HostOptions{Data: mem, RepoKey: "tf-local", Resolver: noShadow{}})
	if err := publishProviderDocs("0.3.0")(h); err != nil {
		t.Fatal(err)
	}
	zip := ProviderFilePath(providerPkg, "0.3.0", "terraform-provider-inventory_0.3.0_linux_amd64.zip")
	rq, err := h.NewRequest(ctx, http.MethodGet, "v1/providers/acme/inventory/versions", nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := h.Remove(ctx, rq, "trash", zip); err != nil {
		t.Fatal(err)
	}
	if _, ok := docSetOf(mem, providerPkg, "0.3.0"); !ok {
		t.Error("the trash dropped the documentation")
	}
	if err := h.Restore(ctx, nil, zip); err != nil {
		t.Fatal(err)
	}
	if set, ok := docSetOf(mem, providerPkg, "0.3.0"); !ok || len(set.Pages) != 3 {
		t.Errorf("the restored set %+v (found %v)", set, ok)
	}

	mem = newMem()
	h = formattest.NewHost(Format{}, formattest.HostOptions{Data: mem, RepoKey: "tf-local", Resolver: noShadow{}})
	if err := publishProviderDocs("0.3.0")(h); err != nil {
		t.Fatal(err)
	}
	if rq, err = h.NewRequest(ctx, http.MethodGet, "v1/providers/acme/inventory/versions", nil); err != nil {
		t.Fatal(err)
	}
	if err := h.Remove(ctx, rq, "delete", zip); err != nil {
		t.Fatal(err)
	}
	if n := len(mem.docs); n != 0 {
		t.Errorf("%d sets after the delete", n)
	}
}

// docSetOf is the stored set of a version of any repository of the twin.
func docSetOf(m *memStore, name, ver string) (rows.DocSet, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for k, set := range m.docs {
		if v, ok := m.versions[k]; ok && v.Name == name && v.Version == ver {
			return set, true
		}
	}
	return rows.DocSet{}, false
}

// versionOf reports whether the twin holds a row of the version in any repository.
func versionOf(m *memStore, name, ver string) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, v := range m.versions {
		if v.Name == name && v.Version == ver {
			return true
		}
	}
	return false
}
