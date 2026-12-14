//go:build integration

package virtual

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"net/http"
	"testing"

	"github.com/guided-traffic/quader/internal/auth/scope"
	"github.com/guided-traffic/quader/test/integration/testenv"
)

// TestR_STOR_012_AFilesReadOfAPackageVirtualRepositoryServesItsMembersFile: GET /files/ of an npm and of a PyPI virtual repository
// serves the file its local member stores, named by Quader-Resolved-From, with the range and the conditional answer of any read; a
// caller who may read the virtual repository and not the member gets the 404 of a missing file (R-STOR-012, R-AUTHZ-009 rule 2).
// Integration tier: one replica of the whole server, two members with one file of a few hundred bytes each, about 3 s. What the walk
// does with several members, a remote member's stored file, a disabled member and a format's refusal is the unit test of
// internal/files.
func TestR_STOR_012_AFilesReadOfAPackageVirtualRepositoryServesItsMembersFile(t *testing.T) {
	st := testenv.NewStack(t, testenv.StackOptions{Name: "virtualfiles", Env: []string{
		"QUADER_VULNERABILITIES_SOURCES_OSV_MODE=off",
		"QUADER_API_RATE_LIMITS_ENABLED=false",
	}})
	for _, f := range []string{"npm", "pypi"} {
		// The local member claims no name by itself: the routing admits it as a member of no claim (R-REPO-023).
		st.Repository(f+"-local", "local", f, `{"local":{"autoClaim":false}}`)
		st.Repository(f+"-all", "virtual", f, "")
		st.Exec(`INSERT INTO virtual_members (virtual_id, position, member_id)
			SELECT v.id, 0, m.id FROM repositories v, repositories m WHERE v.key = $1 AND m.key = $2`, f+"-all", f+"-local")
	}
	ops, carol := st.User("ops"), st.User("carol")
	st.Bind("admin", ops)
	opsToken := st.Token(ops, scope.Scope{Inherit: true, Admin: true})
	st.Policy("carol-virtual", []string{"read"}, []string{"npm-all", "pypi-all"}, carol)
	carolToken := st.Token(carol, scope.Default())
	r := st.Start(t, testenv.ReplicaOptions{Name: "all-1", Role: "all"})

	files := func(token, method, repo, p string, body any, hdr ...string) testenv.Answer {
		t.Helper()
		return st.Do(r, method, "/files/"+testenv.DefaultProject+"/"+repo+"/"+p, token, body, hdr...)
	}
	npmFile := targz(t, map[string]string{"package/package.json": `{"name":"left-pad","version":"1.0.0"}`})
	pypiFile := targz(t, map[string]string{"tiny-1.0/PKG-INFO": "Metadata-Version: 2.1\nName: tiny\nVersion: 1.0\n"})
	// A deploy through /files/ into a repository of either format is that format's publish (R-NPM-036, R-PYPI-018).
	for _, up := range []struct {
		repo, path string
		body       []byte
	}{{"npm-local", "left-pad/-/left-pad-1.0.0.tgz", npmFile}, {"pypi-local", "tiny/tiny-1.0.tar.gz", pypiFile}} {
		if a := files(opsToken, http.MethodPut, up.repo, up.path, up.body); a.Status != http.StatusCreated {
			t.Fatalf("PUT %s/%s: %d %s", up.repo, up.path, a.Status, a.Body)
		}
	}

	for _, c := range []struct {
		virtual, member, path string
		body                  []byte
	}{
		{"npm-all", "npm-local", "left-pad/-/left-pad-1.0.0.tgz", npmFile},
		{"pypi-all", "pypi-local", "packages/tiny/tiny-1.0.tar.gz", pypiFile},
	} {
		t.Run("R-STOR-012 "+c.virtual+" serves its member's file", func(t *testing.T) {
			a := files(opsToken, http.MethodGet, c.virtual, c.path, nil)
			if a.Status != http.StatusOK || !bytes.Equal(a.Body, c.body) || a.Header.Get("Quader-Resolved-From") != c.member {
				t.Fatalf("GET: %d from %q, %d bytes; want 200 from %s with the %d bytes", a.Status, a.Header.Get("Quader-Resolved-From"), len(a.Body), c.member, len(c.body))
			}
			if part := files(opsToken, http.MethodGet, c.virtual, c.path, nil, "Range", "bytes=0-9"); part.Status != http.StatusPartialContent || !bytes.Equal(part.Body, c.body[:10]) {
				t.Errorf("a range: %d, %d bytes; want 206 with the first 10", part.Status, len(part.Body))
			}
			if again := files(opsToken, http.MethodGet, c.virtual, c.path, nil, "If-None-Match", a.Header.Get("ETag")); again.Status != http.StatusNotModified {
				t.Errorf("a conditional read with the ETag %q: %d, want 304", a.Header.Get("ETag"), again.Status)
			}
		})
		t.Run("R-AUTHZ-009 "+c.virtual+" is the 404 for a caller who may not read the member", func(t *testing.T) {
			if a := files(carolToken, http.MethodGet, c.virtual, c.path, nil); a.Status != http.StatusNotFound || len(a.Header.Get("Quader-Resolved-From")) != 0 {
				t.Fatalf("carol's GET: %d from %q %s, want the 404", a.Status, a.Header.Get("Quader-Resolved-From"), a.Body)
			}
		})
	}
}

// targz is a gzipped tar archive of a few hundred bytes with the given files.
func targz(t *testing.T, files map[string]string) []byte {
	t.Helper()
	var b bytes.Buffer
	gz := gzip.NewWriter(&b)
	tw := tar.NewWriter(gz)
	for name, body := range files {
		if err := tw.WriteHeader(&tar.Header{Name: name, Mode: 0o644, Size: int64(len(body)), Typeflag: tar.TypeReg}); err != nil {
			t.Fatal(err)
		}
		_, _ = tw.Write([]byte(body))
	}
	if err := tw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := gz.Close(); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}
