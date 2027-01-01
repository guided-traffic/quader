//go:build integration

package helmlocal

import (
	"bytes"
	"encoding/json"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/errs"
)

// TestR_HELM_009_TheChartRepositoryAPI: the push plugin's request (multipart, chunked, Basic with any user name), curl's raw body and
// curl's form each store an archive, which reads back with its caching; an anonymous upload is challenged and a reader's refused in
// the error shape, both storing nothing; the routes answer their methods, and a reader's delete is refused and an unknown version's 404
// (R-HELM-002, R-HELM-008, R-HELM-009, R-HELM-012). One installation, about fifteen requests of archives below 600 bytes.
func TestR_HELM_009_TheChartRepositoryAPI(t *testing.T) {
	e := newEnv(t)
	nginx := chart(t, "nginx", "1.0.0", "a")

	t.Run("an anonymous upload is challenged, a reader's refused", func(t *testing.T) {
		e := e.at(t)
		a := e.push("", "", "nginx-1.0.0.tgz", nginx)
		if a.Status != http.StatusUnauthorized || !strings.HasPrefix(a.Header.Get("WWW-Authenticate"), "Basic ") {
			t.Fatalf("anonymous: %d %q %s", a.Status, a.Header.Get("WWW-Authenticate"), a.Body)
		}
		wantError(t, e.push(e.tokC, "", "nginx-1.0.0.tgz", nginx), http.StatusForbidden, "")
		if n := e.versions("nginx"); n != 0 {
			t.Fatalf("a refused upload stored %d versions", n)
		}
	})

	t.Run("the plugin's request, a raw body and curl's form are stored", func(t *testing.T) {
		e := e.at(t)
		wantSaved(t, e.push(e.tokA, "", "nginx-1.0.0.tgz", nginx))
		wantSaved(t, e.send(http.MethodPost, base+"api/charts", e.tokA, "application/octet-stream", chart(t, "redis", "0.1.0", "b"), false))
		ct, body := form(t, "chart", "app-v2.1.tgz", chart(t, "app", "v2.1", "c"))
		wantSaved(t, e.send(http.MethodPost, base+"api/charts", e.tokA, ct, body, false))
		a := e.send(http.MethodGet, base+"charts/nginx/nginx-1.0.0.tgz", e.tokC, "", nil, false)
		if a.Status != http.StatusOK || !bytes.Equal(a.Body, nginx) || a.Header.Get("Cache-Control") != "private, max-age=31536000, immutable" {
			t.Fatalf("the archive reads back %d, %d bytes, %q", a.Status, len(a.Body), a.Header.Get("Cache-Control"))
		}
		if n := e.versions("app"); n != 1 || e.row("app", "2.1.0") != "live" {
			t.Fatalf("app has %d versions and the row %q", n, e.row("app", "2.1.0"))
		}
		if r := e.revision(); r < 3 {
			t.Fatalf("the repository's revision is %d after three uploads", r)
		}
		if n := e.st.Number(`SELECT count(*) FROM audit_event WHERE action = 'package.published' AND auth_method = 'basic'`); n != 3 {
			t.Fatalf("%d events package.published by Basic credentials, want one per upload", n)
		}
	})

	t.Run("R-HELM-002 the routes answer their methods", func(t *testing.T) {
		e := e.at(t)
		a := e.send(http.MethodPut, base+"api/charts", e.tokA, "application/octet-stream", nginx, false)
		if a.Status != http.StatusMethodNotAllowed || a.Header.Get("Allow") != "POST" {
			t.Fatalf("PUT api/charts: %d, Allow %q", a.Status, a.Header.Get("Allow"))
		}
		if a := e.send(http.MethodGet, base+"api/charts/nginx", e.tokA, "", nil, false); a.Status != http.StatusNotFound {
			t.Fatalf("ChartMuseum's read API: %d", a.Status)
		}
		wantError(t, e.send(http.MethodDelete, base+"api/charts/nginx/1.0.0", e.tokC, "", nil, false), http.StatusForbidden, "")
		wantError(t, e.send(http.MethodDelete, base+"api/charts/nginx/9.9.9", e.tokA, "", nil, false), http.StatusNotFound, errs.DetailNotFound)
	})
}

// TestR_HELM_010_AVersionIsPublishedOnce: a second upload of a version answers 409 with other bytes, with ?force and for the
// administrator, who holds overwrite, and so does the version's other spelling; a version that differs in build metadata is stored; after
// a delete through /files/ the row is the version's tombstone, other bytes answer 409 and the same bytes are stored again. A PUT through
// /files/ at the canonical path is the upload, at the repository's root 400 naming the path (R-HELM-010, R-HELM-011); with matrix parameters
// after the repository's key the chart is stored at the path without them and carries them as its properties (R-STOR-009): Helm stands for
// every format whose own address takes none, since the format host reads them in one place. One installation, about fifteen requests of
// archives below 600 bytes.
func TestR_HELM_010_AVersionIsPublishedOnce(t *testing.T) {
	e := newEnv(t)
	e.st.Exec(`UPDATE storage_settings SET trash_enabled = false WHERE id = 1`) // a tombstone is what a permanent removal leaves; the trash keeps the version (storage.md R-STOR-022)
	one, other := chart(t, "nginx", "1.0.0", "one"), chart(t, "nginx", "1.0.0", "other")
	wantSaved(t, e.push(e.tokA, "", "nginx-1.0.0.tgz", one))
	wantError(t, e.push(e.tokAdmin, "?force=true", "nginx-1.0.0.tgz", other), http.StatusConflict, "nginx 1.0.0 is published")
	wantError(t, e.push(e.tokA, "", "nginx-v1.0.0.tgz", chart(t, "nginx", "v1.0.0", "v")), http.StatusConflict, "is published")
	wantSaved(t, e.push(e.tokA, "", "nginx-1.0.0+a.tgz", chart(t, "nginx", "1.0.0+a", "a")))
	wantSaved(t, e.push(e.tokA, "", "nginx-1.0.0+b.tgz", chart(t, "nginx", "1.0.0+b", "b")))

	if a := e.send(http.MethodDelete, files+"charts/nginx/nginx-1.0.0.tgz", e.tokA, "", nil, false); a.Status != http.StatusNoContent {
		t.Fatalf("delete: %d %s", a.Status, a.Body)
	}
	if n, state := e.versions("nginx"), e.row("nginx", "1.0.0"); n != 2 || state != "deleted" {
		t.Fatalf("after the delete nginx has %d versions and 1.0.0 the row %q", n, state)
	}
	wantError(t, e.push(e.tokAdmin, "", "nginx-1.0.0.tgz", other), http.StatusConflict, "deleted")
	wantSaved(t, e.push(e.tokA, "", "nginx-1.0.0.tgz", one))

	t.Run("a reserved name in another spelling", func(t *testing.T) {
		e := e.at(t)
		e.st.Reserve(e.r, e.tokAdmin, repo, "AcmeKit", "user:carol")
		wantError(t, e.push(e.tokA, "", "acmekit-1.0.0.tgz", chart(t, "acmekit", "1.0.0", "k")), http.StatusForbidden, "the reservation AcmeKit")
	})

	t.Run("a deploy through /files/", func(t *testing.T) {
		e := e.at(t)
		redis := chart(t, "redis", "7.0.0", "r")
		// /files/ answers in the problem shape of its API, whatever the format.
		a := e.send(http.MethodPut, files+"redis-7.0.0.tgz", e.tokA, "", redis, false)
		if a.Status != http.StatusBadRequest || !strings.Contains(string(a.Body), "belongs at charts/redis/redis-7.0.0.tgz") {
			t.Fatalf("a deploy at the repository's root: %d %s", a.Status, a.Body)
		}
		if a := e.send(http.MethodPut, files+"charts/redis/redis-7.0.0.tgz", e.tokA, "", redis, false); a.Status != http.StatusCreated {
			t.Fatalf("a deploy at the canonical path: %d %s", a.Status, a.Body)
		}
		if n := e.versions("redis"); n != 1 {
			t.Fatalf("redis has %d versions after its deploy", n)
		}
	})

	t.Run("R-STOR-009 a deploy through /files/ with matrix parameters", func(t *testing.T) {
		e := e.at(t)
		const path = "charts/redis/redis-7.1.0.tgz"
		archive := chart(t, "redis", "7.1.0", "m")
		tagged := strings.TrimSuffix(files, "/") + ";build.number=17;targets=linux,darwin/"
		// alice deploys and may not annotate: the properties refuse the whole deploy.
		if a := e.send(http.MethodPut, tagged+path, e.tokA, "", archive, false); a.Status != http.StatusForbidden || e.versions("redis") != 1 {
			t.Fatalf("properties without the right to annotate: %d %s, %d versions", a.Status, a.Body, e.versions("redis"))
		}
		if a := e.send(http.MethodPut, tagged+path, e.tokAdmin, "", archive, false); a.Status != http.StatusCreated {
			t.Fatalf("a deploy with matrix parameters: %d %s", a.Status, a.Body)
		}
		stored := e.st.Text(`SELECT string_agg(i.path, ' ') FROM items i JOIN repositories r ON r.id = i.repo_id
			WHERE r.key = $1 AND i.kind = 'file' AND i.path LIKE '%7.1.0%'`, repo)
		if stored != path {
			t.Errorf("the chart is stored at %q, want %s", stored, path)
		}
		a := e.send(http.MethodGet, "/api/v1/projects/"+project+"/repositories/"+repo+"/properties?path="+path, e.tokC, "", nil, false)
		var got struct{ Properties map[string][]string }
		if a.Status != http.StatusOK || json.Unmarshal(a.Body, &got) != nil || !slices.Equal(got.Properties["build.number"], []string{"17"}) ||
			!slices.Equal(got.Properties["targets"], []string{"darwin", "linux"}) || !slices.Equal(got.Properties["helm.version"], []string{"7.1.0"}) {
			t.Errorf("the chart's properties: %d %s, want build.number 17 and targets darwin and linux beside the format's own", a.Status, a.Body)
		}
	})
}
