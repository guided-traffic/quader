//go:build integration

package cranlocal

import (
	"bytes"
	"net/http"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/formats/cran/crantest"
)

// TestR_CRAN_002_R_CRAN_006_To_R_CRAN_012_ALocalRepository: Basic with any user and Bearer read the private repository, an anonymous
// caller hears the challenge on an index and on a file, the public repository is read without a credential, an upload needs deploy
// (R-CRAN-006); a source package, a Windows zip, a macOS tgz and an R 4.6 .tar.xz are taken by PUT and the source through /files/, each
// with its row and its Built, and read back at their paths (R-CRAN-010, R-CRAN-011); each refusal in its line of text with nothing
// stored: a wrong version with the right path, Archive/, a source package below bin/, a binary for R 4.5 below 4.6, a name in another
// spelling, a file that is no package, a length above the bound (R-CRAN-007); the repeat, other bytes, 1.0-2 after 1.0.2 and one version
// for 4.5 and 4.6 (R-CRAN-012); the paths that are no route, a DELETE and the reindex (R-CRAN-002). The reads are
// TestR_CRAN_005_R_CRAN_008_R_CRAN_009_TheLocalsReads's. One installation, about forty requests of packages below 1 KB.
func TestR_CRAN_002_R_CRAN_006_To_R_CRAN_012_ALocalRepository(t *testing.T) {
	e := newEnv(t)
	src := crantest.Source("acmehello", "1.0.0")
	srcPath := "src/contrib/acmehello_1.0.0.tar.gz"

	t.Run("credentials and the challenge", func(t *testing.T) {
		e := e.at(t)
		for _, p := range []string{"src/contrib/PACKAGES.rds", srcPath} {
			a := e.get("", p)
			if a.Status != http.StatusUnauthorized || a.Header.Get("WWW-Authenticate") != `Basic realm="quader"` {
				t.Fatalf("an anonymous GET of %s: %d, challenge %q", p, a.Status, a.Header.Get("WWW-Authenticate"))
			}
		}
		refused(t, e.put("", srcPath, crantest.Build(src)), http.StatusUnauthorized, "unauthenticated", "")
		refused(t, e.put(e.carol, srcPath, crantest.Build(src)), http.StatusForbidden, "forbidden", "")
		// Basic with any user name and Bearer pass the read check.
		if a := e.get(e.carol, "src/contrib/PACKAGES.rds"); a.Status != http.StatusOK {
			t.Fatalf("PACKAGES.rds with Basic: %d %s", a.Status, a.Body)
		}
		if a := e.send(http.MethodGet, base+"src/contrib/PACKAGES.gz", e.carol, true, nil, 0); a.Status != http.StatusOK {
			t.Fatalf("PACKAGES.gz with Bearer: %d %s", a.Status, a.Body)
		}
		// The public repository: an upload with deploy, a read without a credential.
		pub := "/api/cran/" + project + "/" + public + "/" + srcPath
		uploaded(t, e.send(http.MethodPut, pub, e.alice, false, crantest.Build(src), 0),
			"acmehello 1.0.0 is in "+public+" at "+srcPath+".")
		if a := e.send(http.MethodGet, pub, "", false, nil, 0); a.Status != http.StatusOK || !bytes.Equal(a.Body, crantest.Build(src)) {
			t.Fatalf("an anonymous read of the public repository: %d", a.Status)
		}
	})

	t.Run("a source package and each kind of binary", func(t *testing.T) {
		e := e.at(t)
		uploaded(t, e.put(e.alice, srcPath, crantest.Build(src)), "acmehello 1.0.0 is in "+repo+" at "+srcPath+".")
		bins := map[string]crantest.Spec{
			"bin/windows/contrib/4.6/":              crantest.Windows("acmehello", "1.0.0", "4.6.2"),
			"bin/macosx/big-sur-arm64/contrib/4.6/": crantest.MacOS("acmehello", "1.0.0", "4.6.2"),
			"bin/linux/noble-x86_64/contrib/4.6/":   crantest.Linux("acmehello", "1.0.0", "4.6.2"),
		}
		for dir, s := range bins {
			p := dir + crantest.File(s)
			uploaded(t, e.put(e.alice, p, crantest.Build(s)), "acmehello 1.0.0 is in "+repo+" at "+p+".")
			if a := e.get(e.carol, p); a.Status != http.StatusOK || !bytes.Equal(a.Body, crantest.Build(s)) {
				t.Fatalf("GET %s: %d", p, a.Status)
			}
			built := e.st.Text(`SELECT c.built FROM cran_files c JOIN repositories r ON r.id = c.repo_id WHERE r.key = $1 AND c.dir || '/' || c.file = $2`, repo, p)
			if !strings.HasPrefix(built, "R 4.6.2; "+s.Platform+"; ") || !strings.HasSuffix(built, "; "+s.OSType) {
				t.Fatalf("%s: Built %q", p, built)
			}
		}
		if a := e.get(e.carol, srcPath); a.Status != http.StatusOK || !bytes.Equal(a.Body, crantest.Build(src)) || a.Header.Get("ETag") == "" {
			t.Fatalf("GET of the source package: %d %s", a.Status, a.Header.Get("ETag"))
		}
		// One version holds the source package and its binaries; the row keeps the DESCRIPTION's fields and the properties the directory.
		if n := e.st.Number(`SELECT count(*) FROM package_versions v JOIN packages p ON p.id = v.package_id JOIN repositories r ON r.id = p.repo_id
			WHERE r.key = $1 AND p.name = 'acmehello'`, repo); n != 1 {
			t.Fatalf("acmehello has %d versions, want 1", n)
		}
		if n := e.count(`name = 'acmehello' AND version_canon = '1' AND built = '' AND convert_from(description, 'UTF8') LIKE '%["Title","Says Hello"]%'`); n != 1 {
			t.Fatalf("the source package's row: %d", n)
		}
		props := e.st.Text(`SELECT string_agg(p.key || '=' || p.value, ',' ORDER BY p.key) FROM item_properties p JOIN items i ON i.id = p.item_id
			JOIN repositories r ON r.id = i.repo_id WHERE r.key = $1 AND i.path = $2`, repo, srcPath)
		if props != "cran.dir=src/contrib" {
			t.Fatalf("the properties are %s", props)
		}
		// The raw deploy through /files/ is the same upload.
		next := crantest.Source("acmehello", "1.1.0")
		a := e.send(http.MethodPut, files+"src/contrib/"+crantest.File(next), e.alice, false, crantest.Build(next), 0)
		if a.Status != http.StatusCreated || e.count("version = '1.1.0'") != 1 {
			t.Fatalf("the raw deploy: %d %s", a.Status, a.Body)
		}
		// /files/ is Quader's own address and answers in its problem details.
		a = e.send(http.MethodPut, files+"src/contrib/notes.txt", e.alice, false, []byte("x"), 0)
		if a.Status != http.StatusUnprocessableEntity || !strings.Contains(string(a.Body), `"code":"cran_wrong_path"`) {
			t.Fatalf("a raw deploy of no package file: %d %s", a.Status, a.Body)
		}
	})

	t.Run("each refusal, with nothing stored", func(t *testing.T) {
		e := e.at(t)
		before := e.count("true")
		refused(t, e.put(e.alice, "src/contrib/acmehello_1.2.1.tar.gz", crantest.Build(crantest.Source("acmehello", "1.2.0"))),
			http.StatusUnprocessableEntity, "cran_wrong_path", "upload it to src/contrib/acmehello_1.2.0.tar.gz.")
		refused(t, e.put(e.alice, "src/contrib/Archive/acmehello/acmehello_1.2.0.tar.gz", crantest.Build(crantest.Source("acmehello", "1.2.0"))),
			http.StatusUnprocessableEntity, "cran_wrong_path", "belongs at src/contrib/acmehello_1.2.0.tar.gz")
		refused(t, e.put(e.alice, "bin/linux/noble-x86_64/contrib/4.6/acmehello_1.2.0.tar.gz", crantest.Build(crantest.Source("acmehello", "1.2.0"))),
			http.StatusUnprocessableEntity, "cran_wrong_path", "is a source package")
		refused(t, e.put(e.alice, "bin/windows/contrib/4.6/acmehello_1.2.0.zip", crantest.Build(crantest.Windows("acmehello", "1.2.0", "4.5.3"))),
			http.StatusUnprocessableEntity, "cran_wrong_path", "was built for R 4.5; upload it below bin/windows/contrib/4.5/.")
		refused(t, e.put(e.alice, "src/contrib/AcmeHello_2.0.tar.gz", crantest.Build(crantest.Source("AcmeHello", "2.0"))),
			http.StatusConflict, "cran_name_taken", "AcmeHello is in "+repo+" as acmehello; upload it under that name.")
		refused(t, e.put(e.alice, "src/contrib/acmehello_1.2.0.tar.gz", []byte("not an R package")),
			http.StatusUnprocessableEntity, "cran_invalid_package", "acmehello_1.2.0.tar.gz is no R package Quader reads")
		refused(t, e.send(http.MethodPut, base+"src/contrib/acmehello_1.2.0.tar.gz", e.alice, false, nil, bound+1),
			http.StatusRequestEntityTooLarge, "payload_too_large", "")
		if after := e.count("true"); after != before {
			t.Fatalf("the refusals stored %d rows", after-before)
		}
	})

	t.Run("a reserved name in another spelling", func(t *testing.T) {
		e := e.at(t)
		e.st.Reserve(e.r, e.alice, public, "AcmeKit", "user:carol")
		refused(t, e.send(http.MethodPut, "/api/cran/"+project+"/"+public+"/src/contrib/acmekit_1.0.0.tar.gz", e.dave, false,
			crantest.Build(crantest.Source("acmekit", "1.0.0")), 0), http.StatusForbidden, "name_reserved", "the reservation AcmeKit")
	})

	t.Run("a version is uploaded once", func(t *testing.T) {
		e := e.at(t)
		uploaded(t, e.put(e.alice, srcPath, crantest.Build(src)), "acmehello 1.0.0 is in "+repo+" at "+srcPath+".")
		other := src
		other.Note = "other bytes"
		refused(t, e.put(e.alice, srcPath, crantest.Build(other)), http.StatusConflict, "cran_version_exists",
			"acmehello 1.0.0 is already in "+repo+" with other content; upload a new version.")
		uploaded(t, e.put(e.alice, "src/contrib/acmehello_1.0.2.tar.gz", crantest.Build(crantest.Source("acmehello", "1.0.2"))),
			"acmehello 1.0.2 is in "+repo+" at src/contrib/acmehello_1.0.2.tar.gz.")
		refused(t, e.put(e.alice, "src/contrib/acmehello_1.0-2.tar.gz", crantest.Build(crantest.Source("acmehello", "1.0-2"))),
			http.StatusConflict, "cran_version_exists", "acmehello 1.0-2 is already in "+repo+" as 1.0.2, which R holds equal")
		uploaded(t, e.put(e.alice, "bin/windows/contrib/4.5/acmehello_1.0.0.zip", crantest.Build(crantest.Windows("acmehello", "1.0.0", "4.5.3"))),
			"acmehello 1.0.0 is in "+repo+" at bin/windows/contrib/4.5/acmehello_1.0.0.zip.")
		if n := e.count("name = 'acmehello' AND version = '1.0.0'"); n != 5 {
			t.Fatalf("acmehello 1.0.0 has %d files, want the source and four binaries", n)
		}
	})

	t.Run("the paths that are no route, a DELETE and the reindex", func(t *testing.T) {
		e := e.at(t)
		for _, p := range []string{"src/contrib/Meta/current.rds", "bin/windows/contrib/4/acmehello_1.0.0.zip", "PACKAGES"} {
			refused(t, e.get(e.carol, p), http.StatusNotFound, "not_found", "")
		}
		a := e.send(http.MethodDelete, base+srcPath, e.alice, false, nil, 0)
		if a.Status != http.StatusMethodNotAllowed || a.Header.Get("Allow") != "GET, HEAD, PUT" {
			t.Fatalf("DELETE of a file: %d, Allow %q", a.Status, a.Header.Get("Allow"))
		}
		if a := e.st.Do(e.r, http.MethodPost, "/api/v1/projects/"+project+"/repositories/"+repo+"/reindex", e.alice, nil); a.Status != http.StatusUnprocessableEntity {
			t.Fatalf("the reindex: %d %s", a.Status, a.Body)
		}
	})
}
