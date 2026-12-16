//go:build integration

package pypilocal

import (
	"bytes"
	"net/http"
	"strings"
	"testing"
)

// TestR_PYPI_009_TheUploadAPI: Twine's form through the stack: a wheel and an sdist are stored, at the repository URL with and without
// its slash (R-PYPI-002); a wrong digest, no digest and another action are refused and store nothing; an anonymous upload is challenged,
// a reader's is forbidden. One installation, eight requests of files below 600 bytes.
func TestR_PYPI_009_TheUploadAPI(t *testing.T) {
	e := newEnv(t)
	whl, tgz := wheel(t, "six", "1.17.0", "a"), sdist(t, "six", "1.17.0")
	const whlName, tgzName = "six-1.17.0-py3-none-any.whl", "six-1.17.0.tar.gz"

	t.Run("refused forms store nothing", func(t *testing.T) {
		e := e.at(t)
		f := twine("six", "1.17.0", whlName, whl)
		for _, c := range []struct {
			form   form
			status int
			code   string
		}{
			{f.with("sha256_digest", strings.Repeat("ab", 32)), 400, "digest_mismatch"},
			{f.with("md5_digest", strings.Repeat("ab", 16)), 400, "digest_mismatch"},
			{f.with("sha256_digest", "-").with("md5_digest", "-"), 400, "digest_required"},
			{f.with(":action", "submit"), 400, "malformed_request"},
		} {
			wantLine(t, e.upload(e.tokA, base, c.form), c.status, c.code)
		}
		if n := e.items("packages/six/" + whlName); n != 0 {
			t.Fatalf("a refused upload stored %d items", n)
		}
	})

	t.Run("an anonymous upload is challenged, a reader's forbidden", func(t *testing.T) {
		e := e.at(t)
		a := e.upload("", base, twine("six", "1.17.0", whlName, whl))
		if a.Status != http.StatusUnauthorized || !strings.HasPrefix(a.Header.Get("WWW-Authenticate"), "Basic ") {
			t.Fatalf("anonymous: %d %q %s", a.Status, a.Header.Get("WWW-Authenticate"), a.Body)
		}
		if a := e.upload(e.tokC, base, twine("six", "1.17.0", whlName, whl)); a.Status != http.StatusForbidden {
			t.Fatalf("a reader's upload: %d %s", a.Status, a.Body)
		}
	})

	t.Run("a wheel and an sdist are stored, with and without the slash", func(t *testing.T) {
		e := e.at(t)
		if a := e.upload(e.tokA, base, twine("six", "1.17.0", whlName, whl)); a.Status != http.StatusOK || string(a.Body) != "OK" {
			t.Fatalf("the wheel: %d %s", a.Status, a.Body)
		}
		if a := e.upload(e.tokA, strings.TrimSuffix(base, "/"), twine("six", "1.17.0", tgzName, tgz)); a.Status != http.StatusOK {
			t.Fatalf("the sdist without the slash: %d %s", a.Status, a.Body)
		}
		if got := e.get(e.tokC, "packages/six/"+tgzName); got.Status != http.StatusOK || !bytes.Equal(got.Body, tgz) {
			t.Fatalf("the sdist reads back %d, %d bytes", got.Status, len(got.Body))
		}
		if n := e.versions("six"); n != 1 {
			t.Fatalf("six has %d versions, want one for both files", n)
		}
		if n := e.st.Number(`SELECT count(*) FROM audit_event WHERE action = 'package.published' AND auth_method = 'basic'`); n != 2 {
			t.Fatalf("%d events package.published by Basic credentials, want one per file", n)
		}
	})
}

// TestR_PYPI_010_AFileNameIsPublishedOnce: the same upload twice is 200 twice with one item; other bytes are 409 for the administrator,
// who holds overwrite; after a delete through /files/ other bytes are 409 and the same bytes 200 (R-PYPI-010, Q-PYPI-5).
func TestR_PYPI_010_AFileNameIsPublishedOnce(t *testing.T) {
	e := newEnv(t)
	const name = "six-1.17.0-py3-none-any.whl"
	one, other := wheel(t, "six", "1.17.0", "one"), wheel(t, "six", "1.17.0", "other")
	for range 2 {
		if a := e.upload(e.tokA, base, twine("six", "1.17.0", name, one)); a.Status != http.StatusOK {
			t.Fatalf("the same bytes: %d %s", a.Status, a.Body)
		}
	}
	if n := e.items("packages/six/" + name); n != 1 {
		t.Fatalf("%d items after the same upload twice", n)
	}
	wantLine(t, e.upload(e.tokAdmin, base, twine("six", "1.17.0", name, other)), http.StatusConflict, "pypi_file_exists")
	if a := e.st.Do(e.r, http.MethodDelete, "/files/"+project+"/"+repo+"/packages/six/"+name, e.tokA, nil); a.Status != http.StatusNoContent {
		t.Fatalf("delete: %d %s", a.Status, a.Body)
	}
	if n := e.versions("six"); n != 0 {
		t.Fatalf("the version of the deleted file stays: %d", n)
	}
	wantLine(t, e.upload(e.tokAdmin, base, twine("six", "1.17.0", name, other)), http.StatusConflict, "pypi_file_exists")
	if a := e.upload(e.tokA, base, twine("six", "1.17.0", name, one)); a.Status != http.StatusOK {
		t.Fatalf("the same bytes after the delete: %d %s", a.Status, a.Body)
	}
}

// TestR_PYPI_003_OneProjectPerNormalizedName: two spellings are one project with two versions, shown by the first file's spelling; a
// page's other spelling is redirected relative to its own path (R-PYPI-002).
func TestR_PYPI_003_OneProjectPerNormalizedName(t *testing.T) {
	e := newEnv(t)
	if a := e.upload(e.tokA, base, twine("Foo.Bar", "1.0", "foo_bar-1.0.tar.gz", sdist(t, "Foo.Bar", "1.0"))); a.Status != http.StatusOK {
		t.Fatalf("Foo.Bar 1.0: %d %s", a.Status, a.Body)
	}
	if a := e.upload(e.tokA, base, twine("foo_bar", "1.1", "foo_bar-1.1-py3-none-any.whl", wheel(t, "foo_bar", "1.1", "x"))); a.Status != http.StatusOK {
		t.Fatalf("foo_bar 1.1: %d %s", a.Status, a.Body)
	}
	if n := e.versions("foo-bar"); n != 2 {
		t.Fatalf("foo-bar has %d versions, want 2", n)
	}
	if got := e.st.Text(`SELECT p.display_name FROM packages p JOIN repositories r ON r.id = p.repo_id WHERE r.key = $1 AND p.name = 'foo-bar'`, repo); got != "Foo.Bar" {
		t.Fatalf("the display name is %q, want Foo.Bar", got)
	}
	if status, loc := e.redirect(e.tokC, "simple/Zope.Interface/"); status != http.StatusMovedPermanently || loc != "../zope-interface/" {
		t.Fatalf("simple/Zope.Interface/: %d %q", status, loc)
	}
}

// TestR_PYPI_008_AWheelsCoreMetadataBesideIt: a wheel's .metadata answers its METADATA byte for byte, an sdist's is 404, and a delete
// of the wheel takes both.
func TestR_PYPI_008_AWheelsCoreMetadataBesideIt(t *testing.T) {
	e := newEnv(t)
	const whl, tgz = "six-1.17.0-py3-none-any.whl", "six-1.17.0.tar.gz"
	for _, f := range []form{twine("six", "1.17.0", whl, wheel(t, "six", "1.17.0", "a")), twine("six", "1.17.0", tgz, sdist(t, "six", "1.17.0"))} {
		if a := e.upload(e.tokA, base, f); a.Status != http.StatusOK {
			t.Fatalf("%s: %d %s", f.filename, a.Status, a.Body)
		}
	}
	if a := e.get(e.tokC, "packages/six/"+whl+".metadata"); a.Status != http.StatusOK || string(a.Body) != metadata("six", "1.17.0") {
		t.Fatalf("the core metadata: %d %q", a.Status, a.Body)
	}
	if a := e.get(e.tokC, "packages/six/"+tgz+".metadata"); a.Status != http.StatusNotFound {
		t.Fatalf("an sdist's core metadata: %d", a.Status)
	}
	if a := e.st.Do(e.r, http.MethodDelete, "/files/"+project+"/"+repo+"/packages/six/"+whl, e.tokA, nil); a.Status != http.StatusNoContent {
		t.Fatalf("delete: %d %s", a.Status, a.Body)
	}
	if n := e.items("packages/six/" + whl + ".metadata"); n != 0 {
		t.Fatal("the core metadata outlived its wheel")
	}
}

// TestR_PYPI_011_ADeployThroughFiles: a PUT through /files/ of a wheel at another path stores it at its canonical path with its version;
// another file name is 400 invalid_filename.
func TestR_PYPI_011_ADeployThroughFiles(t *testing.T) {
	e := newEnv(t)
	const name = "six-1.17.0-py3-none-any.whl"
	a := e.st.Do(e.r, http.MethodPut, "/files/"+project+"/"+repo+"/anything/"+name, e.tokA, wheel(t, "six", "1.17.0", "a"))
	if a.Status != http.StatusCreated || !strings.HasSuffix(a.Header.Get("Location"), "/packages/six/"+name) {
		t.Fatalf("deploy: %d %q %s", a.Status, a.Header.Get("Location"), a.Body)
	}
	if n := e.items("packages/six/" + name); n != 1 || e.versions("six") != 1 {
		t.Fatalf("%d items, %d versions after the deploy", n, e.versions("six"))
	}
	if a := e.st.Do(e.r, http.MethodPut, "/files/"+project+"/"+repo+"/docs/readme.md", e.tokA, []byte("x")); a.Status != http.StatusBadRequest {
		t.Fatalf("another name: %d %s", a.Status, a.Body)
	}
}
