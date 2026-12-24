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
	"time"
)

// TestR_TF_004_AModuleIsPublishedAndReadByPath: a module archive uploaded with PUT is stored once and read back through the module
// registry protocol: the same bytes again answer 200, other bytes under the number 409 terraform_version_exists, an archive without a
// configuration file at its root 422 and stores nothing, a reader may not publish; the discovery document answers by path and at the
// root of the bound host and nowhere else, the version list, the download answer and the archive its X-Terraform-Get names answer as
// R-TF-002 and R-TF-005 say, the archive is fetched through that URL's grant without a credential until the token is revoked, an
// anonymous caller of the private repository is challenged, and once the repository is public an anonymous caller gets and reads the URL
// without a grant (R-TF-002 to R-TF-005, endpoints.md R-EP-006, R-EP-021).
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

	discovery := `{"modules.v1":"` + base + `v1/modules/","providers.v1":"` + base + `v1/providers/"}`
	// The default endpoint serves the API and takes personal access tokens, so its document announces the login (R-TF-002, Q-TF-91); the
	// endpoint "tf" serves packages alone and announces none.
	login := `"login.v1":{"client":"terraform-cli","grant_types":["authz_code"],"authz":"/api/v1/auth/code/authorize",` +
		`"token":"/api/v1/auth/code/token","ports":[10000,10010]}`
	if a := e.get(e.tokC, ".well-known/terraform.json"); a.Status != http.StatusOK || string(a.Body) != strings.TrimSuffix(discovery, "}")+","+login+"}" {
		t.Errorf("the discovery document by path: %d %s", a.Status, a.Body)
	}
	// terraform login asks at the root of the bound host and nowhere else: there an anonymous caller of the private repository gets
	// login.v1 alone, below the repository's path the challenge of every name (Q-TF-92).
	if a := e.st.DoAt(e.r.Addr("default"), loginHost, http.MethodGet, "/.well-known/terraform.json", "", nil); a.Status != http.StatusOK || string(a.Body) != "{"+login+"}" {
		t.Errorf("an anonymous discovery on the default endpoint's host bound to the private repository: %d %s, want login.v1 alone (Q-TF-92)", a.Status, a.Body)
	}
	for _, key := range []string{repo, "no-such-registry"} {
		if a := e.st.Do(e.r, http.MethodGet, "/api/terraform/"+project+"/"+key+"/.well-known/terraform.json", "", nil); a.Status != http.StatusUnauthorized {
			t.Errorf("an anonymous discovery by path of %s: %d %s, want the challenge (R-TF-002)", key, a.Status, a.Body)
		}
	}
	if a := e.bound(http.MethodGet, "/.well-known/terraform.json", e.tokC); a.Status != http.StatusOK || string(a.Body) != discovery {
		t.Errorf("the discovery document at the root of the bound host: %d %s", a.Status, a.Body)
	}
	if a := e.bound(http.MethodGet, "/.well-known/terraform.json", ""); a.Status != http.StatusUnauthorized {
		t.Errorf("an anonymous discovery on the bound host of the private repository: %d, want 401", a.Status)
	}
	if a := e.st.Do(e.r, http.MethodGet, "/.well-known/terraform.json", e.tokC, nil); a.Status != http.StatusNotFound {
		t.Errorf("the discovery document at the root of the unbound host: %d, want 404", a.Status)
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

	// The clients follow X-Terraform-Get without their credential: the URL is on the host the client asked and carries the grant.
	var granted string
	for _, c := range []struct {
		version, file string
		body          []byte
	}{{"1.0.0", "archive.tar.gz", tgz}, {"1.1.0", "archive.zip", zip}} {
		d := e.bound(http.MethodGet, base+"v1/modules/acme/network/aws/"+c.version+"/download", e.tokC)
		loc := d.Header.Get("X-Terraform-Get")
		u, err := url.Parse(loc)
		if d.Status != http.StatusNoContent || err != nil || !u.IsAbs() || u.Host != boundHost || u.Path != base+"v1/modules/"+module+"/"+c.version+"/"+c.file ||
			u.Query().Get("qdr_sig") == "" {
			t.Errorf("the download of %s: %d %q, want an absolute URL on %s with a grant", c.version, d.Status, loc, boundHost)
			continue
		}
		granted = u.RequestURI()
		if got := e.bound(http.MethodGet, granted, ""); got.Status != http.StatusOK || !bytes.Equal(got.Body, c.body) {
			t.Errorf("the archive of %s through its grant: %d, %d bytes, want the %d published", c.version, got.Status, len(got.Body), len(c.body))
		}
		if h := e.bound(http.MethodHead, granted, ""); h.Status != http.StatusOK || len(h.Body) != 0 {
			t.Errorf("HEAD of the archive of %s through its grant: %d with %d bytes", c.version, h.Status, len(h.Body))
		}
		if a := e.bound(http.MethodGet, u.Path, ""); a.Status != http.StatusUnauthorized {
			t.Errorf("the archive of %s without the grant: %d, want 401", c.version, a.Status)
		}
	}
	if a := e.get(e.tokC, "v1/modules/acme/network/aws/1.0.0/archive.zip"); a.Status != http.StatusNotFound {
		t.Errorf("the archive of the other type: %d, want 404", a.Status)
	}
	// A grant reads only while its token does: the revocation of carol's token ends it.
	if granted == "" {
		return
	}
	if a := e.st.Do(e.r, http.MethodPost, "/api/v1/tokens/revoke", "", map[string]string{"token": e.tokC}); a.Status != http.StatusAccepted {
		t.Fatalf("the revocation of carol's token: %d %s", a.Status, a.Body)
	}
	waitFor(t, "the refusal of the revoked token's grant", 10*time.Second, func() bool {
		return e.bound(http.MethodGet, granted, "").Status == http.StatusUnauthorized
	})
	// An anonymous caller of a public repository has no token to grant: it gets the URL without a grant, which it reads as it read the
	// answer.
	if a := e.st.Do(e.r, http.MethodPut, publicBase+"upload/modules/"+module+"/1.0.0", e.tokA, tgz); a.Status != http.StatusCreated {
		t.Fatalf("the publish to the public repository: %d %s", a.Status, a.Body)
	}
	d := e.st.Do(e.r, http.MethodGet, publicBase+"v1/modules/"+module+"/1.0.0/download", "", nil)
	loc, err := url.Parse(d.Header.Get("X-Terraform-Get"))
	if d.Status != http.StatusNoContent || err != nil || loc.RawQuery != "" || loc.Path != publicBase+"v1/modules/"+module+"/1.0.0/archive.tar.gz" {
		t.Fatalf("the anonymous download answer: %d %q, want the archive's URL without a grant", d.Status, d.Header.Get("X-Terraform-Get"))
	}
	if a := e.st.Do(e.r, http.MethodGet, loc.RequestURI(), "", nil); a.Status != http.StatusOK || !bytes.Equal(a.Body, tgz) {
		t.Errorf("the anonymous archive: %d, %d bytes", a.Status, len(a.Body))
	}
}

// TestR_TF_003_ADeletedVersionLeavesATombstone: a version deleted through the management API leaves the version list, its rows go and a
// tombstone keeps its number, so the same number is refused 409 terraform_version_deleted (R-TF-003, R-TF-011).
//
// Integration, area terraformlocal: two archives of about 300 bytes; a few seconds with the replica's start.
func TestR_TF_003_ADeletedVersionLeavesATombstone(t *testing.T) {
	e := newEnv(t)
	e.st.Exec(`UPDATE storage_settings SET trash_enabled = false WHERE id = 1`) // a tombstone is what a permanent removal leaves (storage.md R-STOR-022)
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
