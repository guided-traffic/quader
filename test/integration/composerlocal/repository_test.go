//go:build integration

package composerlocal

import (
	"bytes"
	"compress/gzip"
	"crypto/sha1"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"maps"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/formats/composer/composertest"
	"github.com/guided-traffic/quader/test/integration/testenv"
)

// dist is what a test reads of a version's dist.
type dist struct {
	Type, URL, Reference, Shasum string
}

// document reads a package's metadata document: the minified marker and each listed version's version and dist, which differ from one
// version to the next and so stand in every entry of the minified list.
func document(t *testing.T, a testenv.Answer, name string) (versions []string, dists []dist) {
	t.Helper()
	if a.Status != http.StatusOK || a.Header.Get("Content-Type") != "application/json" {
		t.Fatalf("the document of %s: %d %s (%s)", name, a.Status, a.Body, a.Header.Get("Content-Type"))
	}
	var doc struct {
		Minified string                                  `json:"minified"`
		Packages map[string][]map[string]json.RawMessage `json:"packages"`
	}
	if err := json.Unmarshal(a.Body, &doc); err != nil || doc.Minified != "composer/2.0" || len(doc.Packages) != 1 {
		t.Fatalf("the document of %s: %v %s", name, err, a.Body)
	}
	entries, ok := doc.Packages[name]
	if !ok {
		t.Fatalf("the document lists no %s: %s", name, a.Body)
	}
	for _, en := range entries {
		var v string
		var d dist
		if json.Unmarshal(en["version"], &v) != nil || json.Unmarshal(en["dist"], &d) != nil {
			t.Fatalf("an entry without its version or dist: %s", a.Body)
		}
		versions, dists = append(versions, v), append(dists, d)
	}
	return versions, dists
}

// sha1Of is the SHA-1 of b in hexadecimal, a local dist's reference and shasum (R-COMPOSER-006).
func sha1Of(b []byte) string {
	s := sha1.Sum(b)
	return hex.EncodeToString(s[:])
}

// TestR_COMPOSER_002_To_R_COMPOSER_011_ALocalRepository: packages.json names the repository's own metadata-url and no other member, and
// the paths p2/acme/dist.json, acme/dist/1.0.0.zip and dist/acme/dist/1.0.0/1.0.0.zip reach three handlers (R-COMPOSER-002); an unknown name
// 404 without a body for both documents, a held name with tagged versions alone an empty ~dev, gzip where it is asked, 304 at the date
// and 200 with a later date after an upload (R-COMPOSER-005); the dist names the archive's address with its SHA-1 and the archive answers
// its bytes (R-COMPOSER-006); no credential 401 with the Basic challenge, Basic with any user and Bearer 200, a wrong token 401, a public
// repository read without a credential and its upload 401 (R-COMPOSER-007); a refused upload's detail in the first 200 bytes Composer
// prints (R-COMPOSER-008); an upload 201, the raw path the same, another name, another version and a dev version 422, no deploy 403
// (R-COMPOSER-009); the same bytes again 200, other bytes 409, v1.0.0 after 1.0.0 one version with it (R-COMPOSER-011). One installation,
// about forty requests with archives of 300 to 400 bytes.
func TestR_COMPOSER_002_To_R_COMPOSER_011_ALocalRepository(t *testing.T) {
	e := newEnv(t)
	hello := composertest.Spec{Name: "acme/hello", Description: "Says hello."}
	helloZip := composertest.Archive(hello)
	var first dist
	var dated string

	t.Run("packages.json and the routes", func(t *testing.T) {
		e := e.at(t)
		a := e.get(e.tokC, "packages.json")
		status(t, a, http.StatusOK, "")
		var root map[string]json.RawMessage
		if err := json.Unmarshal(a.Body, &root); err != nil {
			t.Fatal(err)
		}
		var url string
		_ = json.Unmarshal(root["metadata-url"], &url)
		if !slices.Equal(slices.Sorted(maps.Keys(root)), []string{"metadata-url", "packages"}) || string(root["packages"]) != "[]" ||
			!strings.HasPrefix(url, "http") || !strings.HasSuffix(url, base+"p2/%package%.json") {
			t.Fatalf("packages.json: %s", a.Body)
		}
		// The raw path serves stored files only: packages.json there is no Composer document (R-COMPOSER-002).
		status(t, e.send(http.MethodGet, files+"packages.json", e.tokC, basic, nil), http.StatusNotFound, "")
	})

	t.Run("an upload and the documents", func(t *testing.T) {
		e := e.at(t)
		for _, p := range []string{"p2/acme/hello.json", "p2/acme/hello~dev.json"} {
			a := e.get(e.tokC, p)
			if a.Status != http.StatusNotFound || len(a.Body) != 0 {
				t.Fatalf("%s of an unknown name: %d %q", p, a.Status, a.Body)
			}
		}
		status(t, e.put(e.tokC, "acme/hello/1.0.0.zip", helloZip), http.StatusForbidden, "")
		a := e.put(e.tokA, "acme/hello/1.0.0.zip", helloZip)
		status(t, a, http.StatusCreated, "")
		var up struct {
			Name, Version string
			Dist          dist
		}
		if err := json.Unmarshal(a.Body, &up); err != nil || up.Name != "acme/hello" || up.Version != "1.0.0" {
			t.Fatalf("the upload answered %s", a.Body)
		}
		sum := sha1Of(helloZip)
		first = up.Dist
		if first.Type != "zip" || !strings.HasSuffix(first.URL, base+"acme/hello/1.0.0.zip") || first.Reference != sum || first.Shasum != sum {
			t.Fatalf("the dist of the upload: %+v, the archive's SHA-1 %s", first, sum)
		}
		a = e.get(e.tokC, "p2/acme/hello.json")
		vs, ds := document(t, a, "acme/hello")
		if !slices.Equal(vs, []string{"1.0.0"}) || ds[0] != first {
			t.Fatalf("the document lists %v %+v", vs, ds)
		}
		dated = a.Header.Get("Last-Modified")
		if vs, _ := document(t, e.get(e.tokC, "p2/acme/hello~dev.json"), "acme/hello"); len(vs) != 0 {
			t.Fatalf("~dev of a name with tagged versions alone lists %v", vs)
		}
		z := e.get(e.tokC, "p2/acme/hello.json", "Accept-Encoding", "gzip")
		if z.Status != http.StatusOK || z.Header.Get("Content-Encoding") != "gzip" {
			t.Fatalf("gzip: %d %q", z.Status, z.Header.Get("Content-Encoding"))
		}
		zr, err := gzip.NewReader(bytes.NewReader(z.Body))
		if err != nil {
			t.Fatal(err)
		}
		plain, err := io.ReadAll(zr)
		if err != nil || !bytes.Equal(plain, a.Body) {
			t.Fatalf("the gzip answer holds %v %s, the plain one %s", err, plain, a.Body)
		}
		status(t, e.get(e.tokC, "p2/acme/hello.json", "If-Modified-Since", dated), http.StatusNotModified, "")

		a = e.get(e.tokC, "acme/hello/1.0.0.zip")
		etag := sha256.Sum256(helloZip)
		if a.Status != http.StatusOK || !bytes.Equal(a.Body, helloZip) || a.Header.Get("Content-Type") != "application/zip" ||
			a.Header.Get("ETag") != `"`+hex.EncodeToString(etag[:])+`"` || a.Header.Get("Cache-Control") != "private, max-age=31536000, immutable" {
			t.Fatalf("the archive: %d %v, %d bytes", a.Status, a.Header, len(a.Body))
		}

		// Three paths of one package told apart by their shape alone: its document, its archive, and a remote's archive address,
		// which a local answers 404 (R-COMPOSER-002).
		distZip := composertest.Archive(composertest.Spec{Name: "acme/dist"})
		status(t, e.put(e.tokA, "acme/dist/1.0.0.zip", distZip), http.StatusCreated, "")
		if vs, _ := document(t, e.get(e.tokC, "p2/acme/dist.json"), "acme/dist"); !slices.Equal(vs, []string{"1.0.0"}) {
			t.Fatalf("p2/acme/dist.json lists %v", vs)
		}
		if a := e.get(e.tokC, "acme/dist/1.0.0.zip"); a.Status != http.StatusOK || !bytes.Equal(a.Body, distZip) {
			t.Fatalf("acme/dist/1.0.0.zip: %d, %d bytes", a.Status, len(a.Body))
		}
		status(t, e.get(e.tokC, "dist/acme/dist/1.0.0/1.0.0.zip"), http.StatusNotFound, "not_found")
	})

	t.Run("the raw path, the refusals and a version once", func(t *testing.T) {
		e := e.at(t)
		// The date is the table's, not this replica's (Q-COMPOSER-15390): moved an hour ahead there, it is the answer's.
		e.st.Exec(`UPDATE document_stamps SET dated_at = dated_at + interval '1 hour'`)
		before, _ := time.Parse(http.TimeFormat, dated)
		before = before.Add(time.Hour)
		dated := before.Format(http.TimeFormat)
		if a := e.get(e.tokC, "p2/acme/hello.json", "If-Modified-Since", dated); a.Status != http.StatusNotModified || a.Header.Get("Last-Modified") != dated {
			t.Fatalf("a document the table dates %q: %d dated %q", dated, a.Status, a.Header.Get("Last-Modified"))
		}
		// A new date deletes the dates older than 30 days.
		for age, days := range map[string]int{"00": 31, "01": 29} {
			e.st.Exec(`INSERT INTO document_stamps (document, content, dated_at)
				VALUES (decode(repeat($1, 32), 'hex'), decode(repeat($1, 32), 'hex'), now() - make_interval(days => $2))`, age, days)
		}
		next := composertest.Spec{Name: "acme/hello", Version: "v1.1.0", Description: "Says hello again."}
		a := e.send(http.MethodPut, files+"acme/hello/1.1.0.zip", e.tokA, basic, composertest.Archive(next))
		status(t, a, http.StatusCreated, "")
		// A change dates the document after the date before, by a second where the clock is behind it (R-COMPOSER-005, Q-COMPOSER-4).
		a = e.get(e.tokC, "p2/acme/hello.json", "If-Modified-Since", dated)
		vs, _ := document(t, a, "acme/hello")
		if !slices.Equal(vs, []string{"1.1.0", "1.0.0"}) {
			t.Fatalf("the document lists %v", vs)
		}
		if got, want := a.Header.Get("Last-Modified"), before.Add(time.Second).Format(http.TimeFormat); got != want {
			t.Fatalf("Last-Modified %q after an upload, %q before, want %q", got, dated, want)
		}
		if n := e.st.Number(`SELECT count(*) FROM document_stamps WHERE document = decode(repeat('00', 32), 'hex')`); n != 0 {
			t.Error("a date of 31 days ago is still there after a new one")
		}
		if n := e.st.Number(`SELECT count(*) FROM document_stamps WHERE document = decode(repeat('01', 32), 'hex')`); n != 1 {
			t.Error("a date of 29 days ago is gone")
		}

		other := composertest.Spec{Name: "acme/other"}
		a = e.put(e.tokA, "acme/hello/1.2.0.zip", composertest.Archive(other))
		status(t, a, http.StatusUnprocessableEntity, "composer_archive_mismatch")
		// Composer prints the status line and the body's first 200 bytes (R-COMPOSER-008).
		if shown := a.Body[:min(len(a.Body), 200)]; !bytes.Contains(shown, []byte("acme/other")) {
			t.Fatalf("Composer shows %s", shown)
		}
		status(t, e.put(e.tokA, "acme/hello/1.2.0.zip", composertest.Archive(composertest.Spec{Name: "acme/hello", Version: "2.0.0"})),
			http.StatusUnprocessableEntity, "composer_archive_mismatch")
		status(t, e.put(e.tokA, "acme/hello/dev-main.zip", helloZip), http.StatusUnprocessableEntity, "composer_invalid_version")
		// Through /files/ at a path that is no archive's, the refusal names the path the archive's composer.json gives.
		a = e.send(http.MethodPut, files+"hello.zip", e.tokA, basic, composertest.Archive(composertest.Spec{Name: "acme/hello", Version: "1.2.0"}))
		if a.Status != http.StatusUnprocessableEntity || !bytes.Contains(a.Body, []byte("acme/hello/1.2.0.zip")) {
			t.Fatalf("a misplaced raw deploy: %d %s", a.Status, a.Body)
		}

		a = e.put(e.tokA, "acme/hello/1.0.0.zip", helloZip)
		status(t, a, http.StatusOK, "")
		var up struct{ Dist dist }
		if err := json.Unmarshal(a.Body, &up); err != nil || up.Dist != first {
			t.Fatalf("the repeat answered %s, the first upload %+v", a.Body, first)
		}
		changed := hello
		changed.Data = "<?php\n// other bytes\n"
		status(t, e.put(e.tokA, "acme/hello/1.0.0.zip", composertest.Archive(changed)), http.StatusConflict, "composer_version_exists")
		// 1.0.0 and v1.0.0 are one version: other bytes 409, the same bytes the stored version, and nothing stored at the other path.
		status(t, e.put(e.tokA, "acme/hello/v1.0.0.zip", composertest.Archive(changed)), http.StatusConflict, "composer_version_exists")
		a = e.put(e.tokA, "acme/hello/v1.0.0.zip", helloZip)
		status(t, a, http.StatusOK, "")
		if err := json.Unmarshal(a.Body, &up); err != nil || up.Dist != first {
			t.Fatalf("v1.0.0 with the same bytes answered %s, the first upload %+v", a.Body, first)
		}
		n := e.st.Number(`SELECT count(*) FROM composer_versions v JOIN repositories r ON r.id = v.repo_id WHERE r.key = $1 AND v.name = $2`,
			repo, "acme/hello")
		items := e.st.Number(`SELECT count(*) FROM items i JOIN repositories r ON r.id = i.repo_id WHERE r.key = $1 AND i.path = $2`,
			repo, "acme/hello/v1.0.0.zip")
		if n != 2 || items != 0 {
			t.Fatalf("acme/hello holds %d versions and %d items at v1.0.0.zip, want 2 and 0", n, items)
		}
	})

	t.Run("credentials and the public repository", func(t *testing.T) {
		e := e.at(t)
		a := e.get("", "p2/acme/hello.json")
		status(t, a, http.StatusUnauthorized, "")
		if a.Header.Get("WWW-Authenticate") != `Basic realm="quader"` {
			t.Fatalf("the challenge: %q", a.Header.Get("WWW-Authenticate"))
		}
		var p struct{ Error, Code string }
		if json.Unmarshal(a.Body, &p) != nil || p.Error == "" || p.Code == "" {
			t.Fatalf("the 401's body: %s", a.Body)
		}
		status(t, e.get(e.tokC, "p2/acme/hello.json"), http.StatusOK, "")
		status(t, e.send(http.MethodGet, base+"acme/hello/1.0.0.zip", e.tokC, bearer, nil), http.StatusOK, "")
		status(t, e.get(e.tokC+"x", "packages.json"), http.StatusUnauthorized, "")

		pub := "/api/composer/" + project + "/" + public + "/"
		status(t, e.send(http.MethodPut, pub+"acme/hello/1.0.0.zip", "", basic, helloZip), http.StatusUnauthorized, "")
		status(t, e.send(http.MethodPut, pub+"acme/hello/1.0.0.zip", e.tokA, bearer, helloZip), http.StatusCreated, "")
		for _, p := range []string{"packages.json", "p2/acme/hello.json", "acme/hello/1.0.0.zip"} {
			status(t, e.send(http.MethodGet, pub+p, "", basic, nil), http.StatusOK, "")
		}
	})
}
