//go:build integration

package golocal

import (
	"archive/zip"
	"bytes"
	"net/http"
	"strings"
	"testing"
	"time"
)

// TestR_GO_006_APublishByPUTOfAModuleZip: an anonymous request of a private repository is challenged and a reader's publish refused,
// each in one line of text; a zip as git archive writes it is stored without its folder entries, and its go.mod is the version's .mod
// byte for byte; a zip of another module's prefix and a go.mod that names another module answer 400; a .mod is not uploaded (405); a
// path that differs from a held module's only by case answers 409; /files/ takes the zip at its path and names the path a zip belongs
// at; any other path is 404 (R-GO-002, R-GO-003, R-GO-006); a module path of 512 bytes is stored with its claim (R-REPO-023). One
// installation, about sixteen requests of zips below 2 KiB.
func TestR_GO_006_APublishByPUTOfAModuleZip(t *testing.T) {
	e := newEnv(t)
	const lib = "git.example.com/acme/lib"
	zipped := module(t, lib, "v1.0.0", "a")

	t.Run("an anonymous read is challenged, a reader's publish refused", func(t *testing.T) {
		e := e.at(t)
		a := e.get("", lib+"/@v/list")
		want(t, a, http.StatusUnauthorized, "")
		if !strings.HasPrefix(a.Header.Get("WWW-Authenticate"), "Basic ") {
			t.Fatalf("the challenge is %q", a.Header.Get("WWW-Authenticate"))
		}
		want(t, e.put(e.tokC, lib, "v1.0.0", zipped), http.StatusForbidden, "")
		if n := e.versions(lib); n != 0 {
			t.Fatalf("a refused publish stored %d versions", n)
		}
	})

	t.Run("a zip as git archive writes it is published", func(t *testing.T) {
		e := e.at(t)
		a := e.put(e.tokA, lib, "v1.0.0", zipped)
		if a.Status != http.StatusCreated || string(a.Body) != lib+" v1.0.0 published\n" {
			t.Fatalf("the publish: %d %q", a.Status, a.Body)
		}
		mod := e.get(e.tokC, lib+"/@v/v1.0.0.mod")
		if mod.Status != http.StatusOK || string(mod.Body) != gomod(lib) {
			t.Fatalf("the .mod: %d %q", mod.Status, mod.Body)
		}
		z := e.get(e.tokC, lib+"/@v/v1.0.0.zip")
		if z.Status != http.StatusOK {
			t.Fatalf("the .zip: %d %s", z.Status, z.Body)
		}
		zr, err := zip.NewReader(bytes.NewReader(z.Body), int64(len(z.Body)))
		if err != nil {
			t.Fatal(err)
		}
		var names []string
		for _, f := range zr.File {
			names = append(names, f.Name)
		}
		if got := strings.Join(names, " "); got != lib+"@v1.0.0/README.md "+lib+"@v1.0.0/go.mod "+lib+"@v1.0.0/lib.go" {
			t.Fatalf("the stored zip holds %s", got)
		}
		if n := e.st.Number(`SELECT count(*) FROM audit_event WHERE action = 'package.published' AND auth_method = 'basic'`); n != 1 {
			t.Fatalf("%d events package.published by Basic credentials", n)
		}
	})

	t.Run("a zip of another module and a go.mod of another module are refused", func(t *testing.T) {
		e := e.at(t)
		want(t, e.put(e.tokA, lib, "v1.1.0", module(t, "git.example.com/acme/other", "v1.1.0", "b")), http.StatusBadRequest, "")
		bad := gitArchive(t, lib, "v1.1.0", time.Now(), file{"go.mod", gomod("git.example.com/acme/other")}, file{"lib.go", "package lib\n"})
		want(t, e.put(e.tokA, lib, "v1.1.0", bad), http.StatusBadRequest, "go.mod")
		want(t, e.put(e.tokA, lib, "v1.1", module(t, lib, "v1.1", "c")), http.StatusBadRequest, "canonical")
		if n := e.versions(lib); n != 1 {
			t.Fatalf("refused publishes left %d versions", n)
		}
	})

	t.Run("the routes answer their methods and paths", func(t *testing.T) {
		e := e.at(t)
		a := e.send(http.MethodPut, base+lib+"/@v/v1.0.0.mod", e.tokA, []byte(gomod(lib)))
		want(t, a, http.StatusMethodNotAllowed, "")
		if a.Header.Get("Allow") != "GET, HEAD" {
			t.Fatalf("Allow of a .mod: %q", a.Header.Get("Allow"))
		}
		want(t, e.get(e.tokA, "git.example.com/acme/lib/@v/"), http.StatusNotFound, "")
		want(t, e.get(e.tokA, "git.example.com/acme/none/@v/list"), http.StatusNotFound, "")
		want(t, e.get(e.tokA, lib+"/@v/v9.9.9.zip"), http.StatusNotFound, "")
	})

	t.Run("a path that differs from a held one only by case is refused", func(t *testing.T) {
		e := e.at(t)
		const azure = "github.com/Azure/sdk"
		if a := e.put(e.tokA, "github.com/!azure/sdk", "v0.1.0", module(t, azure, "v0.1.0", "d")); a.Status != http.StatusCreated {
			t.Fatalf("the publish of %s: %d %s", azure, a.Status, a.Body)
		}
		want(t, e.put(e.tokA, "github.com/azure/sdk", "v0.2.0", module(t, "github.com/azure/sdk", "v0.2.0", "e")), http.StatusConflict, azure)
	})

	t.Run("a reserved path in another spelling", func(t *testing.T) {
		e := e.at(t)
		e.st.Reserve(e.r, e.tokAdmin, repo, "corp.example/Team/*", "user:carol")
		const kit = "corp.example/team/kit"
		want(t, e.put(e.tokA, kit, "v1.0.0", module(t, kit, "v1.0.0", "k")), http.StatusForbidden, "the reservation corp.example/Team/*")
	})

	t.Run("R-GO-003 R-REPO-023 a module of the longest path is stored and claimed", func(t *testing.T) {
		e := e.at(t)
		path := "git.example.com/" + strings.Repeat(strings.Repeat("m", 30)+"/", 16) // 512 bytes
		if len(path) != 512 {
			t.Fatalf("the path has %d bytes", len(path))
		}
		path = path[:511] + "m"
		if a := e.put(e.tokA, path, "v1.0.0", module(t, path, "v1.0.0", "long")); a.Status != http.StatusCreated {
			t.Fatalf("the publish: %d %s", a.Status, a.Body)
		}
		if n := e.st.Number(`SELECT count(*) FROM namespace_claims WHERE pattern = $1 AND source = 'auto'`, path); n != 1 {
			t.Errorf("%d claims of the module, want 1", n)
		}
	})

	t.Run("a deploy through /files/", func(t *testing.T) {
		e := e.at(t)
		const tool = "git.example.com/acme/tool"
		z := module(t, tool, "v1.0.0", "f")
		// /files/ answers in the problem shape of its API, whatever the format.
		a := e.send(http.MethodPut, files+"tool.zip", e.tokA, z)
		if a.Status != http.StatusBadRequest || !strings.Contains(string(a.Body), "@v/") {
			t.Fatalf("a deploy at the repository's root: %d %s", a.Status, a.Body)
		}
		if a := e.send(http.MethodPut, files+tool+"/@v/v1.0.0.zip", e.tokA, z); a.Status != http.StatusCreated {
			t.Fatalf("a deploy at the zip's path: %d %s", a.Status, a.Body)
		}
		if n := e.versions(tool); n != 1 {
			t.Fatalf("%s has %d versions after its deploy", tool, n)
		}
		if a := e.get(e.tokC, tool+"/@v/v1.0.0.mod"); a.Status != http.StatusOK || string(a.Body) != gomod(tool) {
			t.Fatalf("the .mod of the deploy: %d %q", a.Status, a.Body)
		}
	})
}

// TestR_GO_007_AVersionIsPublishedOnce: the same files again answer 200 and change nothing, also in a zip of other timestamps; other
// files answer 409 for every caller, the administrator who holds overwrite included (R-GO-007). One installation, five requests of zips
// below 600 bytes.
func TestR_GO_007_AVersionIsPublishedOnce(t *testing.T) {
	e := newEnv(t)
	const lib = "git.example.com/acme/lib"
	first := module(t, lib, "v1.0.0", "one")
	if a := e.put(e.tokA, lib, "v1.0.0", first); a.Status != http.StatusCreated {
		t.Fatalf("the publish: %d %s", a.Status, a.Body)
	}
	before := e.get(e.tokA, lib+"/@v/v1.0.0.zip")
	same := func(a []byte) {
		t.Helper()
		r := e.put(e.tokA, lib, "v1.0.0", a)
		if r.Status != http.StatusOK || string(r.Body) != lib+" v1.0.0 is published with the same files\n" {
			t.Fatalf("a repeat: %d %q", r.Status, r.Body)
		}
	}
	same(first)
	same(gitArchive(t, lib, "v1.0.0", time.Date(2027, 1, 2, 3, 4, 5, 0, time.UTC),
		file{"go.mod", gomod(lib)}, file{"README.md", "# lib\n\nA library.\n"}, file{"lib.go", "// one\npackage lib\n"}))
	other := module(t, lib, "v1.0.0", "two")
	want(t, e.put(e.tokA, lib, "v1.0.0", other), http.StatusConflict, "never replaced")
	want(t, e.put(e.tokAdmin, lib, "v1.0.0", other), http.StatusConflict, "never replaced")
	after := e.get(e.tokA, lib+"/@v/v1.0.0.zip")
	if !bytes.Equal(before.Body, after.Body) || before.Header.Get("ETag") != after.Header.Get("ETag") {
		t.Fatal("a repeat or a refused publish changed the stored zip")
	}
	if n := e.versions(lib); n != 1 {
		t.Fatalf("%d versions after the repeats", n)
	}
}
