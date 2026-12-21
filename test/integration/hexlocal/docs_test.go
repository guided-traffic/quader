//go:build integration

package hexlocal

import (
	"bytes"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/formats/hex/etf"
	"github.com/guided-traffic/quader/internal/formats/hex/hextest"
	"github.com/guided-traffic/quader/test/integration/testenv"
)

// api sends a request below hex-local's api/ as Mix sends it, a term as its body.
func (e *env) api(method, token, p string, body []byte) testenv.Answer {
	e.t.Helper()
	return e.send(method, base+"api/"+p, token, body, "Content-Type", etf.ContentType, "Accept", etf.ContentType)
}

// put publishes a release of one module and fails the test when it is not stored.
func (e *env) put(name, version string) []byte {
	e.t.Helper()
	tb := hextest.Build(hextest.Spec{Name: name, Version: version})
	if a := e.publish(e.alice, name, tb, ""); a.Status != http.StatusCreated {
		e.t.Fatalf("publish %s %s: %d %s", name, version, a.Status, a.Body)
	}
	return tb
}

// restoreLast restores the newest entry of hex-local's trash can.
func (e *env) restoreLast() testenv.Answer {
	e.t.Helper()
	op := e.st.Text(`SELECT t.id::text FROM trash_operations t JOIN repositories r ON r.id = t.repo_id WHERE r.key = $1
		ORDER BY t.trashed_at DESC LIMIT 1`, repo)
	return e.st.Do(e.r, http.MethodPost, "/api/v1/trash-can/restorations", e.admin, map[string]any{"operationId": op})
}

// hasDocs reads has_docs of a release from the package's information.
func (e *env) hasDocs(name, version string) bool {
	e.t.Helper()
	v, _ := term(e.t, e.api(http.MethodGet, e.carol, "packages/"+name+"/releases/"+version, nil)).Get("has_docs")
	return v == etf.Atom("true")
}

// TestR_HEX_013_ADocumentationIsPublishedServedReplacedAndDeleted: the documentation as Mix sends it answers 201 with its address and is
// read with its ETag, a second one replaces it for a caller without overwrite, a reader is refused 403 and a release that is not there
// 404; a delete puts it into the trash and leaves the release, a restore brings it back; one restored beside a release in the trash is
// refused; the screen's delete of its file is the same delete. One installation, about thirty requests of files under 6 KB.
func TestR_HEX_013_ADocumentationIsPublishedServedReplacedAndDeleted(t *testing.T) {
	e := newEnv(t)
	e.put("acme_docs", "0.1.0")
	const api, file = "packages/acme_docs/releases/0.1.0/docs", "docs/acme_docs-0.1.0.tar.gz"
	one := hextest.Docs([2]string{"index.html", "<h1>one</h1>"}, [2]string{"api.html", "<h1>api</h1>"})
	two := hextest.Docs([2]string{"index.html", "<h1>two</h1>"}, [2]string{"api.html", "<h1>api</h1>"})
	served := func(e *env, want []byte) string {
		e.t.Helper()
		a := e.get(repo, e.carol, file)
		if a.Status != http.StatusOK || !bytes.Equal(a.Body, want) || a.Header.Get("Content-Type") != "application/gzip" ||
			a.Header.Get("Cache-Control") != "private, no-cache" {
			e.t.Fatalf("the documentation: %d, %d bytes, %v", a.Status, len(a.Body), a.Header)
		}
		return a.Header.Get("ETag")
	}

	t.Run("published, read and replaced", func(t *testing.T) {
		e := e.at(t)
		if e.hasDocs("acme_docs", "0.1.0") || e.get(repo, e.carol, file).Status != http.StatusNotFound {
			t.Fatal("a release has documentation before its publish")
		}
		a := e.api(http.MethodPost, e.alice, api, one)
		if u, _ := term(t, a).Binary("url"); a.Status != http.StatusCreated || !strings.HasSuffix(u, base+file) ||
			!strings.Contains(a.Header.Get("Location"), "/packages/hex/acme_docs@0.1.0") {
			t.Fatalf("the publish: %d %q, Location %q", a.Status, u, a.Header.Get("Location"))
		}
		tag := served(e, one)
		if c := e.send(http.MethodGet, base+file, e.carol, nil, "If-None-Match", tag); c.Status != http.StatusNotModified {
			t.Fatalf("the conditional read: %d", c.Status)
		}
		if !e.hasDocs("acme_docs", "0.1.0") {
			t.Fatal("has_docs is false after the publish")
		}
		for _, body := range [][]byte{two, two} { // the second time the same bytes
			if a := e.api(http.MethodPost, e.alice, api, body); a.Status != http.StatusCreated {
				t.Fatalf("the second publish: %d %s", a.Status, a.Body)
			}
		}
		if served(e, two) == tag {
			t.Fatal("other bytes with the same ETag")
		}
		if n := e.st.Number(`SELECT count(*) FROM items i JOIN package_versions v ON v.id = i.version_id JOIN repositories r ON r.id = i.repo_id
			WHERE r.key = $1 AND i.path = $2 AND v.version = '0.1.0' AND v.lead_item_id <> i.id`, repo, file); n != 1 {
			t.Fatalf("%d items of the version are its documentation", n)
		}
		if a := e.api(http.MethodPost, e.carol, api, one); a.Status != http.StatusForbidden {
			t.Fatalf("a reader's publish: %d", a.Status)
		}
		if a := e.api(http.MethodPost, e.alice, "packages/acme_docs/releases/9.0.0/docs", one); a.Status != http.StatusNotFound {
			t.Fatalf("documentation of a release that is not there: %d", a.Status)
		}
	})

	t.Run("deleted and restored alone", func(t *testing.T) {
		e := e.at(t)
		if a := e.api(http.MethodDelete, e.alice, api, nil); a.Status != http.StatusNoContent {
			t.Fatalf("the delete: %d %s", a.Status, a.Body)
		}
		if a := e.api(http.MethodDelete, e.alice, api, nil); a.Status != http.StatusNotFound {
			t.Fatalf("the delete again: %d", a.Status)
		}
		if e.hasDocs("acme_docs", "0.1.0") || e.get(repo, e.carol, file).Status != http.StatusNotFound ||
			e.get(repo, e.carol, "tarballs/acme_docs-0.1.0.tar").Status != http.StatusOK {
			t.Fatal("after the delete the documentation is there or the release is gone")
		}
		if a := e.restoreLast(); a.Status != http.StatusOK || !bytes.Contains(a.Body, []byte(`"restored":1`)) {
			t.Fatalf("the restore: %d %s", a.Status, a.Body)
		}
		served(e, two)
		if !e.hasDocs("acme_docs", "0.1.0") {
			t.Fatal("has_docs is false after the restore")
		}
	})

	t.Run("a documentation is not restored beside a trashed release", func(t *testing.T) {
		e := e.at(t)
		items := "/api/v1/projects/" + project + "/repositories/" + repo + "/items?path="
		if a := e.st.Do(e.r, http.MethodDelete, items+url.QueryEscape(file), e.alice, nil); a.Status != http.StatusNoContent {
			t.Fatalf("the delete of the file: %d %s", a.Status, a.Body)
		}
		docs := e.st.Text(`SELECT i.trash_operation::text FROM items i JOIN repositories r ON r.id = i.repo_id
			WHERE r.key = $1 AND i.path = $2 AND i.trashed_at IS NOT NULL`, repo, file)
		if a := e.api(http.MethodDelete, e.alice, "packages/acme_docs/releases/0.1.0", nil); a.Status != http.StatusNoContent {
			t.Fatalf("the revert: %d %s", a.Status, a.Body)
		}
		a := e.st.Do(e.r, http.MethodPost, "/api/v1/trash-can/restorations", e.admin, map[string]any{"operationId": docs})
		if bytes.Contains(a.Body, []byte(`"restored":1`)) || !bytes.Contains(a.Body, []byte("restore the release")) ||
			e.get(repo, e.carol, file).Status != http.StatusNotFound {
			t.Fatalf("the restore beside a trashed release: %d %s", a.Status, a.Body)
		}
	})
}
