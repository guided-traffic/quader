//go:build integration

package terraformlocal

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"net/url"
	"strings"
	"testing"
)

// TestR_TF_004_AModuleIsPublishedAndReadByPath: a module archive uploaded with PUT is stored once and read back through the module
// registry protocol by path: the same bytes again answer 200, other bytes under the number 409 terraform_version_exists, an archive
// without a configuration file at its root 422 and stores nothing, a reader may not publish; the discovery document, the version list,
// the download answer and the archive its X-Terraform-Get names answer as R-TF-002 and R-TF-005 say, and an anonymous caller of the
// private repository is challenged (R-TF-003, R-TF-004, R-TF-005).
//
// Integration, area terraformlocal: archives of 271 to 337 bytes; a few seconds with the replica's start.
func TestR_TF_004_AModuleIsPublishedAndReadByPath(t *testing.T) {
	e := newEnv(t)
	tgz, zip := fixture(t, "module.tar.gz"), fixture(t, "module.zip")

	a := e.publish(e.tokA, "v1.0.0", tgz)
	sum := sha256.Sum256(tgz)
	want := `{"namespace":"acme","name":"network","system":"aws","version":"1.0.0","sha256":"` + hex.EncodeToString(sum[:]) + `","archive":"tar.gz"}`
	if a.Status != http.StatusCreated || strings.TrimSpace(string(a.Body)) != want {
		t.Fatalf("the publish: %d %s, want 201 %s", a.Status, a.Body, want)
	}
	if a := e.publish(e.tokA, "1.0.0", tgz); a.Status != http.StatusOK {
		t.Errorf("the same bytes again: %d %s, want 200", a.Status, a.Body)
	}
	if a := e.publish(e.tokA, "1.0.0", zip); a.Status != http.StatusConflict || a.Code(t) != "terraform_version_exists" {
		t.Errorf("other bytes under the number: %d %s", a.Status, a.Body)
	}
	if a := e.publish(e.tokA, "1.1.0", fixture(t, "no-root-config.tar.gz")); a.Status != http.StatusUnprocessableEntity || a.Code(t) != "terraform_invalid_archive" {
		t.Errorf("an archive without a configuration file at its root: %d %s", a.Status, a.Body)
	}
	if a := e.publish(e.tokC, "1.1.0", zip); a.Status != http.StatusForbidden {
		t.Errorf("a reader's publish: %d %s", a.Status, a.Body)
	}
	if n := e.st.Number(`SELECT count(*) FROM items WHERE repo_id = $1 AND kind = 'file'`, e.repoID()); n != 1 {
		t.Errorf("%d stored files, want the one archive", n)
	}
	e.mustPublish("1.1.0", zip)

	if a := e.get(e.tokC, ".well-known/terraform.json"); a.Status != http.StatusOK || string(a.Body) != `{"modules.v1":"`+base+`v1/modules/"}` {
		t.Errorf("the discovery document by path: %d %s", a.Status, a.Body)
	}
	list := e.get(e.tokC, "v1/modules/Acme/Network/aws/versions")
	if list.Status != http.StatusOK || string(list.Body) != `{"modules":[{"versions":[{"version":"1.1.0"},{"version":"1.0.0"}]}]}` {
		t.Errorf("the version list: %d %s", list.Status, list.Body)
	}
	if got := list.Header.Get("Cache-Control"); got != "no-cache" {
		t.Errorf("the version list's Cache-Control: %q", got)
	}
	if a := e.get("", "v1/modules/acme/network/aws/versions"); a.Status != http.StatusUnauthorized {
		t.Errorf("an anonymous caller of the private repository: %d, want 401", a.Status)
	}

	for _, c := range []struct {
		version, file string
		body          []byte
	}{{"1.0.0", "archive.tar.gz", tgz}, {"1.1.0", "archive.zip", zip}} {
		d := e.get(e.tokC, "v1/modules/acme/network/aws/"+c.version+"/download")
		loc := d.Header.Get("X-Terraform-Get")
		if d.Status != http.StatusNoContent || !strings.HasSuffix(loc, base+"v1/modules/"+module+"/"+c.version+"/"+c.file) {
			t.Errorf("the download of %s: %d %q", c.version, d.Status, loc)
			continue
		}
		u, err := url.Parse(loc)
		if err != nil || !u.IsAbs() {
			t.Errorf("X-Terraform-Get %q is not absolute", loc)
			continue
		}
		got := e.st.Do(e.r, http.MethodGet, u.Path, e.tokC, nil)
		if got.Status != http.StatusOK || !bytes.Equal(got.Body, c.body) {
			t.Errorf("the archive of %s: %d, %d bytes, want the %d published", c.version, got.Status, len(got.Body), len(c.body))
		}
		if h := e.st.Do(e.r, http.MethodHead, u.Path, e.tokC, nil); h.Status != http.StatusOK || len(h.Body) != 0 {
			t.Errorf("HEAD of the archive of %s: %d with %d bytes", c.version, h.Status, len(h.Body))
		}
	}
	if a := e.get(e.tokC, "v1/modules/acme/network/aws/1.0.0/archive.zip"); a.Status != http.StatusNotFound {
		t.Errorf("the archive of the other type: %d, want 404", a.Status)
	}
}

// TestR_TF_003_ADeletedVersionLeavesATombstone: a version deleted through the management API leaves the version list, its rows go and a
// tombstone keeps its number, so the same number is refused 409 terraform_version_deleted (R-TF-003, R-TF-011).
//
// Integration, area terraformlocal: two archives of about 300 bytes; a few seconds with the replica's start.
func TestR_TF_003_ADeletedVersionLeavesATombstone(t *testing.T) {
	e := newEnv(t)
	tgz := fixture(t, "module.tar.gz")
	e.mustPublish("1.0.0", tgz)
	e.mustPublish("1.1.0", fixture(t, "module.zip"))

	del := e.st.Do(e.r, http.MethodDelete, "/api/v1/projects/"+project+"/repositories/"+repo+"/items?path="+url.QueryEscape("modules/"+module+"/1.0.0"), e.tokA, nil)
	if del.Status != http.StatusNoContent {
		t.Fatalf("the delete: %d %s", del.Status, del.Body)
	}
	if a := e.get(e.tokC, "v1/modules/acme/network/aws/versions"); string(a.Body) != `{"modules":[{"versions":[{"version":"1.1.0"}]}]}` {
		t.Errorf("the version list after the delete: %d %s", a.Status, a.Body)
	}
	if a := e.get(e.tokC, "v1/modules/acme/network/aws/1.0.0/download"); a.Status != http.StatusNotFound {
		t.Errorf("the download of the deleted version: %d", a.Status)
	}
	id := e.repoID()
	if n := e.st.Number(`SELECT count(*) FROM tf_versions WHERE repo_id = $1`, id); n != 1 {
		t.Errorf("%d version rows, want 1", n)
	}
	if n := e.st.Number(`SELECT count(*) FROM tf_tombstones WHERE repo_id = $1 AND name = $2 AND version = '1.0.0'`, id, module); n != 1 {
		t.Errorf("%d tombstones of 1.0.0, want 1", n)
	}
	if a := e.publish(e.tokA, "1.0.0", tgz); a.Status != http.StatusConflict || a.Code(t) != "terraform_version_deleted" {
		t.Errorf("a publish of the deleted number: %d %s", a.Status, a.Body)
	}
}
