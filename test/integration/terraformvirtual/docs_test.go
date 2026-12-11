//go:build integration

package terraformvirtual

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
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/packages/view"
)

// memberDocs: acme/inventory 0.4.0, published to tf-b alone with the archive of its documentation (one page of a few dozen bytes), is
// read through the virtual repository from the member that serves it, on the replica of role api (R-TF-023, R-TF-020).
func (e *venv) memberDocs(t *testing.T) {
	const ver, rel = "0.4.0", "terraform-provider-inventory_0.4.0_"
	var docs bytes.Buffer
	gz := gzip.NewWriter(&docs)
	tw := tar.NewWriter(gz)
	page := "# Inventory Provider\n"
	if err := tw.WriteHeader(&tar.Header{Name: "docs/index.md", Mode: 0o644, Size: int64(len(page)), ModTime: time.Unix(0, 0)}); err != nil {
		t.Fatal(err)
	}
	if _, err := tw.Write([]byte(page)); err != nil {
		t.Fatal(err)
	}
	if err := tw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := gz.Close(); err != nil {
		t.Fatal(err)
	}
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
			t.Fatal(err)
		}
	}
	for _, p := range []string{"darwin_arm64", "linux_amd64"} {
		add(rel+p+".zip", fixture(t, filepath.Join("provider", "terraform-provider-inventory_0.3.0_"+p+".zip")))
	}
	add(rel+"manifest.json", []byte(`{"version":1,"metadata":{"protocol_versions":["6.0"]}}`))
	add(rel+"docs.tar.gz", docs.Bytes())
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	if a := e.st.Do(e.r, http.MethodPut, base(rB)+"upload/providers/"+provider+"/"+ver, e.alice, buf.Bytes(), "Content-Type", w.FormDataContentType()); a.Status != http.StatusCreated {
		t.Fatalf("publish %s %s to %s: %d %s", provider, ver, rB, a.Status, a.Body)
	}
	path := "/api/v1/packages/" + url.PathEscape(view.ID("terraform", provider)) + "/versions/" + ver + "/provider-docs?repository=" +
		url.QueryEscape(project+"/"+rVirtual)
	a := e.st.Do(e.api, http.MethodGet, path, e.carol, nil)
	var idx struct {
		Repository string
		Pages      int
	}
	if a.Status != http.StatusOK || json.Unmarshal(a.Body, &idx) != nil || idx.Repository != project+"/"+rB || idx.Pages != 1 {
		t.Errorf("the index through the virtual repository: %d %s, want tf-b's", a.Status, a.Body)
	}
}
