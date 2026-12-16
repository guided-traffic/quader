//go:build integration

package bastion

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/textproto"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/bastion/catalogue"
	"github.com/guided-traffic/quader/internal/bastion/iface"
	"github.com/guided-traffic/quader/internal/packages/view"
	"github.com/guided-traffic/quader/test/integration/testenv"
)

// tfProviders is a Terraform repository of the default project that holds a provider published with its documentation.
const tfProviders = testenv.DefaultProject + "/tf-providers"

// tfDocsArchive is a provider's docs/ folder as tfplugindocs lays it out: the overview and one resource, a few hundred bytes.
func tfDocsArchive(t *testing.T) []byte {
	t.Helper()
	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gz)
	for _, f := range []struct{ name, body string }{
		{"docs/index.md", "---\npage_title: \"Provider: Inventory\"\n---\n\n# Inventory Provider\n"},
		{"docs/resources/item.md", "---\npage_title: \"inventory_item Resource\"\nsubcategory: \"Items\"\n---\n\n# inventory_item (Resource)\n\nManages one item.\n"},
	} {
		if err := tw.WriteHeader(&tar.Header{Name: f.name, Mode: 0o644, Size: int64(len(f.body)), ModTime: time.Unix(0, 0)}); err != nil {
			t.Fatal(err)
		}
		if _, err := tw.Write([]byte(f.body)); err != nil {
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

// tfModule is the module publishTerraform publishes beside the provider: the format's fixture module-nested.tar.gz of bsdtar, a README at
// its root, the submodule modules/vpc and the example examples/basic, each with a README of its own (689 bytes).
const tfModule = "acme/network/aws"

// publishTerraform creates the public Terraform repository tf-providers, distributed by the Bastion partners, and publishes acme/inventory
// 0.3.0 into it with its documentation (the two fixture zips of the format's tests, the manifest and the archive of the documentation)
// and the module acme/network/aws 1.0.0: one run of the catalogue's builder renders both.
func (w *world) publishTerraform(t *testing.T) {
	t.Helper()
	w.mustAPI("POST", "/api/v1/projects/"+testenv.DefaultProject+"/repositories", 201, map[string]any{"key": "tf-providers", "class": "local", "format": "terraform"})
	w.mustAPI("PATCH", "/api/v1/projects/"+testenv.DefaultProject+"/repositories/tf-providers", 200,
		map[string]any{"visibility": map[string]any{"artifacts": "public", "wiki": "public"}, "bastions": []string{"partners"}},
		"If-Match", "*", "Content-Type", "application/merge-patch+json")
	const rel = "terraform-provider-inventory_0.3.0_"
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	add := func(name string, body []byte) {
		h := textproto.MIMEHeader{}
		h.Set("Content-Disposition", fmt.Sprintf(`form-data; name="file"; filename=%q`, name))
		pw, err := mw.CreatePart(h)
		if err == nil {
			_, err = pw.Write(body)
		}
		if err != nil {
			t.Fatal(err)
		}
	}
	for _, platform := range []string{"darwin_arm64", "linux_amd64"} {
		b, err := os.ReadFile(filepath.Join("..", "..", "..", "internal", "formats", "terraform", "testdata", "provider", rel+platform+".zip"))
		if err != nil {
			t.Fatal(err)
		}
		add(rel+platform+".zip", b)
	}
	add(rel+"manifest.json", []byte(`{"version":1,"metadata":{"protocol_versions":["6.0"]}}`))
	add(rel+"docs.tar.gz", tfDocsArchive(t))
	if err := mw.Close(); err != nil {
		t.Fatal(err)
	}
	w.mustAPI("PUT", "/api/terraform/"+tfProviders+"/upload/providers/acme/inventory/0.3.0", 201, buf.Bytes(), "Content-Type", mw.FormDataContentType())
	module, err := os.ReadFile(filepath.Join("..", "..", "..", "internal", "formats", "terraform", "testdata", "module-nested.tar.gz"))
	if err != nil {
		t.Fatal(err)
	}
	w.mustAPI("PUT", "/api/terraform/"+tfProviders+"/upload/modules/"+tfModule+"/1.0.0", 201, module)
}

// bastionGet reads a path of the Bastion's web interface on its host and fails the test unless it answers 200.
func bastionGet(t *testing.T, r *replica, p string) []byte {
	t.Helper()
	req, err := http.NewRequestWithContext(context.Background(), http.MethodGet, r.client+p, nil)
	if err != nil {
		t.Fatal(err)
	}
	req.Host = baseHost
	res, err := clientHTTP.Do(req)
	if err != nil {
		t.Fatalf("GET %s: %v", p, err)
	}
	body, _ := io.ReadAll(res.Body)
	_ = res.Body.Close()
	if res.StatusCode != http.StatusOK {
		t.Fatalf("GET %s = %d %s", p, res.StatusCode, body)
	}
	return body
}

// terraformDocumentation (R-BAS-124, R-BAS-125, Q-BAS-584, Q-BAS-585): a provider published with its documentation reaches the Bastion
// with its index and its pages, and the Bastion's package search finds it by the whole name of a resource its documentation holds, as
// the main installation's search does (R-API-029, Q-TF-82); the page is served from the catalogue. One provider of two fixture zips of a
// few hundred bytes and an archive of under 1 KB, and the module terraformModuleViews reads; the builder's debounce, a run and a poll.
func terraformDocumentation(t *testing.T, w *world, r *replica) {
	t.Helper()
	start := time.Now()
	w.publishTerraform(t)
	id := view.ID("terraform", "acme/inventory")
	found := func() bool {
		page, err := r.srv.Catalogue().Search(catalogue.Query{Q: "inventory_item"})
		return err == nil && len(page.Items) == 1 && page.Items[0].ID == id
	}
	for deadline := time.Now().Add(30 * time.Second); !found(); time.Sleep(50 * time.Millisecond) {
		if time.Now().After(deadline) {
			// What the main installation's catalogue holds of the provider, and what the Bastion's search finds by its name.
			var held []string
			for _, e := range w.changes(0).Entries {
				if strings.HasPrefix(e.Path, "packages/"+id) {
					held = append(held, e.Path)
				}
			}
			byName, err := r.srv.Catalogue().Search(catalogue.Query{Q: "acme/inventory"})
			t.Fatalf("the provider is not found by its resource's name at the Bastion within 30 s: the catalogue holds %v; by its name %+v %v",
				held, byName.Items, err)
		}
	}
	t.Logf("the provider's documentation reached the Bastion's search %s after the publish", time.Since(start).Round(100*time.Millisecond))
	if body := bastionGet(t, r, "/ui/data/v1/packages?q=inventory_item"); !strings.Contains(string(body), `"acme/inventory"`) {
		t.Errorf("the web interface's search by the resource's name: %s", body)
	}
	if body := bastionGet(t, r, "/ui/data/v1/packages/"+id+"/versions/0.3.0/provider-docs/resources/item"); !strings.Contains(string(body), "Manages one item.") {
		t.Errorf("the resource's page: %s", body)
	}
}

// terraformModuleViews (R-BAS-124, Q-BAS-584): the module terraformDocumentation published beside the provider announces its submodule
// and its example in its version's moduleDocs, and the Bastion's web interface reads each view's README from the catalogue, as the
// module's tabs Submodules and Examples read it (web/src/bastion/data/reads.ts). The builder's run that rendered the provider rendered the
// module; the case waits for nothing more than the catalogue holding the views.
func terraformModuleViews(t *testing.T, r *replica) {
	t.Helper()
	id := view.ID("terraform", tfModule)
	version := "/ui/data/v1/packages/" + id + "/versions/1.0.0"
	testenv.WaitFor(t, "the module's views at the Bastion", 30*time.Second, func() bool {
		_, ok, err := r.srv.Catalogue().Document(context.Background(), iface.CataloguePath{
			Kind: iface.CatalogueModuleView, Package: id, Version: "1.0.0", EntryType: "examples", EntryName: "basic",
		}.String())
		return err == nil && ok
	})
	if body := bastionGet(t, r, version); !strings.Contains(string(body), `"path":"examples/basic"`) || !strings.Contains(string(body), `"path":"modules/vpc"`) {
		t.Errorf("the module's version does not announce its submodule and its example: %s", body)
	}
	for _, c := range []struct{ kind, name, text string }{{"modules", "vpc", "The submodule of the VPC"}, {"examples", "basic", "The smallest use of the module"}} {
		if body := bastionGet(t, r, version+"/module-views/"+c.kind+"/"+c.name); !strings.Contains(string(body), c.text) || !strings.Contains(string(body), `"readmeFile":"README.md"`) {
			t.Errorf("the view %s/%s at the Bastion: %s", c.kind, c.name, body)
		}
	}
}
