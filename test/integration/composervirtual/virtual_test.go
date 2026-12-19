//go:build integration

package composervirtual

import (
	"bytes"
	"crypto/sha1" //nolint:gosec // Composer's shasum is SHA-1
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/formats/composer/composertest"
	"github.com/guided-traffic/quader/test/composerstub"
)

// Integration, area composervirtual: one installation, two local members and a remote member of the stub in two virtual repositories, one
// with the first local member as its deploy target and the advisories on (R-COMPOSER-019, R-COMPOSER-020, R-COMPOSER-021, R-COMPOSER-022).
// Four package versions of a few hundred bytes on the stub and four uploaded in the test. The subtests run in order: the restricted caller
// reads what the first stored.
func TestR_COMPOSER_019_R_COMPOSER_020_AVirtualRepositoryMergesItsMembers(t *testing.T) {
	e := newEnv(t)
	// demo/hello 1.0.0 in both local members and the stub, with different bytes, and 1.5.0 in the second member. The administrator manages
	// the members, so the shadowing check lets these first uploads pass.
	first100 := composertest.Archive(composertest.Spec{Name: "demo/hello", Description: "first"})
	for _, u := range []struct {
		repo, v string
		body    []byte
	}{
		{first, "1.0.0", first100},
		{second, "1.0.0", composertest.Archive(composertest.Spec{Name: "demo/hello", Description: "second"})},
		{second, "1.5.0", composertest.Archive(composertest.Spec{Name: "demo/hello"})},
	} {
		if a := e.do(http.MethodPut, u.repo, "demo/hello/"+u.v+".zip", e.admin, u.body); a.Status != http.StatusCreated {
			t.Fatalf("the upload of demo/hello %s to %s: %d %.300s", u.v, u.repo, a.Status, a.Body)
		}
	}
	stub200 := version("demo/hello", "2.0.0")

	t.Run("R-COMPOSER-019 each version comes from the first member that has it, its archive from that member", func(t *testing.T) {
		e := e.at(t)
		doc, top := document(t, e.do(http.MethodGet, all, "p2/demo/hello.json", e.admin, nil), "demo/hello")
		if got := versions(doc); got != "1.0.0 1.5.0 2.0.0 3.0.0" {
			t.Fatalf("the merged document lists %s, want 1.0.0 1.5.0 2.0.0 3.0.0", got)
		}
		sum := sha1.Sum(first100) //nolint:gosec // Composer's shasum
		if d := doc["1.0.0"]; d.Shasum != hex.EncodeToString(sum[:]) || !strings.HasSuffix(d.URL, at(all, "demo/hello/1.0.0.zip")) {
			t.Errorf("1.0.0's dist %+v, want the first member's on the virtual repository's address", d)
		}
		if a := e.do(http.MethodGet, all, rel(t, doc["1.0.0"].URL), e.admin, nil); a.Status != http.StatusOK || !bytes.Equal(a.Body, first100) {
			t.Errorf("1.0.0's archive: %d, %d bytes, want the first member's", a.Status, len(a.Body))
		}
		if d := doc["2.0.0"]; !strings.HasSuffix(d.URL, at(all, "dist/demo/hello/2.0.0/"+stub200.Reference()+".zip")) {
			t.Errorf("2.0.0's dist %+v, want the remote member's address on the virtual repository's", d)
		}
		if a := e.do(http.MethodGet, all, rel(t, doc["2.0.0"].URL), e.admin, nil); a.Status != http.StatusOK || !bytes.Equal(a.Body, stub200.Body) {
			t.Errorf("2.0.0's archive: %d, %d bytes, want the stub's", a.Status, len(a.Body))
		}
		if n := e.requests(composerstub.KindZipball, version("demo/hello", "1.0.0").Reference()); n != 0 {
			t.Errorf("the stub was asked %d times for 1.0.0's archive, which a local member holds", n)
		}
		// R-COMPOSER-022: the remote member's entries are served, so its marks are.
		if !bytes.Contains(top["filter"], []byte(`"the stub's mark"`)) {
			t.Errorf("the merged document's filter %s, want the remote member's", top["filter"])
		}
	})

	t.Run("R-COMPOSER-019 a caller who may not fill the remote member sees what it stored", func(t *testing.T) {
		e := e.at(t)
		doc, _ := document(t, e.do(http.MethodGet, all, "p2/demo/hello.json", e.carol, nil), "demo/hello")
		if got := versions(doc); got != "1.0.0 1.5.0 2.0.0" {
			t.Errorf("carol's merged document lists %s, want the locals' 1.0.0 and 1.5.0 and the stored 2.0.0", got)
		}
	})

	t.Run("R-COMPOSER-020 an upload through the virtual repository lands in its deploy target", func(t *testing.T) {
		e := e.at(t)
		a := e.do(http.MethodPut, all, "acme/tools/1.0.0.zip", e.dave, composertest.Archive(composertest.Spec{Name: "acme/tools"}))
		var up struct{ Dist dist }
		if a.Status != http.StatusCreated || json.Unmarshal(a.Body, &up) != nil || !strings.HasSuffix(up.Dist.URL, at(all, "acme/tools/1.0.0.zip")) {
			t.Fatalf("the upload through the virtual repository: %d %.300s, want 201 with the dist on the virtual repository", a.Status, a.Body)
		}
		if got := versions(docOf(t, e, first, "acme/tools")); got != "1.0.0" {
			t.Errorf("the deploy target lists %s, want 1.0.0", got)
		}
		// The first member claims acme/*: the merge is its package alone, and the stub's 9.9.9 is never asked.
		if got := versions(docOf(t, e, all, "acme/tools")); got != "1.0.0" {
			t.Errorf("the merged document lists %s, want the uploaded 1.0.0 alone", got)
		}
		if n := e.requests(composerstub.KindDocument, "/acme/tools.json"); n != 0 {
			t.Errorf("the stub was asked %d times for acme/tools, which the first member claims", n)
		}
	})

	t.Run("R-COMPOSER-020 a virtual repository without a deploy target refuses an upload", func(t *testing.T) {
		e := e.at(t)
		a := e.do(http.MethodPut, readOnly, "acme/tools/1.1.0.zip", e.admin, composertest.Archive(composertest.Spec{Name: "acme/tools"}))
		if a.Status != http.StatusMethodNotAllowed {
			t.Errorf("an upload: %d %.300s, want 405", a.Status, a.Body)
		}
	})

	t.Run("R-COMPOSER-021 R-COMPOSER-022 packages.json names the members' lists and the virtual's advisories", func(t *testing.T) {
		e := e.at(t)
		a := e.do(http.MethodGet, all, "packages.json", e.admin, nil)
		var root struct {
			Filter struct {
				Metadata bool                       `json:"metadata"`
				Lists    map[string]json.RawMessage `json:"lists"`
			} `json:"filter"`
			Advisories struct {
				APIURL string `json:"api-url"`
			} `json:"security-advisories"`
		}
		if a.Status != http.StatusOK || json.Unmarshal(a.Body, &root) != nil {
			t.Fatalf("packages.json: %d %.300s", a.Status, a.Body)
		}
		if !root.Filter.Metadata || root.Filter.Lists["malware"] == nil || !strings.HasSuffix(root.Advisories.APIURL, at(all, "api/security-advisories")) {
			t.Errorf("packages.json: %s, want the remote member's malware list and the virtual repository's api-url", a.Body)
		}
	})

	t.Run("R-COMPOSER-021 the virtual repository answers the advisories and withholds the name its member claims", func(t *testing.T) {
		e := e.at(t)
		form := url.Values{"packages[0]": {"demo/hello"}, "packages[1]": {"acme/tools"}}.Encode()
		a := e.do(http.MethodPost, all, "api/security-advisories", e.admin, []byte(form), "Content-Type", "application/x-www-form-urlencoded")
		var got struct {
			Advisories map[string][]struct {
				AdvisoryID         string `json:"advisoryId"`
				ComposerRepository string `json:"composerRepository"`
			} `json:"advisories"`
		}
		if a.Status != http.StatusOK || json.Unmarshal(a.Body, &got) != nil {
			t.Fatalf("the advisories: %d %.300s", a.Status, a.Body)
		}
		h := got.Advisories["demo/hello"]
		if len(got.Advisories) != 1 || len(h) != 1 || h[0].AdvisoryID != "GHSA-aaaa-aaaa-0801" || !strings.HasSuffix(h[0].ComposerRepository, "/"+project+"/"+all) {
			t.Errorf("the advisories: %s, want demo/hello's alone, on the virtual repository", a.Body)
		}
	})
}

// docOf reads a repository's document of a package as the administrator.
func docOf(t *testing.T, e *tenv, repo, name string) map[string]dist {
	t.Helper()
	doc, _ := document(t, e.do(http.MethodGet, repo, "p2/"+name+".json", e.admin, nil), name)
	return doc
}

// rel is the path of a dist's URL below the repository's address.
func rel(t *testing.T, u string) string {
	t.Helper()
	i := strings.Index(u, at(all, ""))
	if i < 0 {
		t.Fatalf("the URL %s is not below the virtual repository", u)
	}
	return u[i+len(at(all, "")):]
}
