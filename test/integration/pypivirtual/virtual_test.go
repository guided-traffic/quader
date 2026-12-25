//go:build integration

package pypivirtual

import (
	"bytes"
	"encoding/json"
	"maps"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/test/integration/testenv"
	"github.com/guided-traffic/quader/test/pypistub"
)

// Integration, area pypivirtual: one installation, a virtual repository over a local member and a remote member of the stub, the stub
// serving six 1.16 and 1.17 and acme-tools 99.0, files of about 300 bytes (R-PYPI-017, R-PYPI-018). The local member's six 1.17 is
// uploaded through the virtual repository, Twine's form for the wheel and /files/ for the sdist, and its acme-tools 1.0, a name it
// claims; the virtual repository's pages then merge the two members by file name, the claim keeps the stub's acme-tools away, and each
// file and its provenance (R-PYPI-029, a few dozen bytes) are served by the member that holds the file.
func TestR_PYPI_017_AVirtualRepositoryMergesItsMembers(t *testing.T) {
	e := newEnv(t)
	// The stub names a provenance for both wheels of six; the local member's 1.17 wheel, uploaded without attestations, has none.
	six := upstreamFiles(t, "six", "1.16.0", "1.17.0")
	prov := []byte(`{"version":1,"attestation_bundles":[]}`)
	six[0].Provenance, six[2].Provenance = prov, prov
	e.stub.SetProject("six", six...)
	e.stub.SetProject("acme-tools", upstreamFiles(t, "acme-tools", "99.0")...)
	accept := []string{"Accept", pypistub.MediaJSON}
	whl, tgz := wheel(t, "six", "1.17.0", "local"), sdist(t, "six", "1.17.0", "local")
	acme := sdist(t, "acme-tools", "1.0", "local")

	t.Run("R-PYPI-018 an upload through the virtual repository lands in its deploy target", func(t *testing.T) {
		e := e.at(t)
		if a := e.upload(all, "six", "1.17.0", "six-1.17.0-py3-none-any.whl", whl); a.Status != http.StatusOK {
			t.Fatalf("Twine's upload through the virtual repository: %d %s", a.Status, a.Body)
		}
		if a := e.st.Do(e.r, http.MethodPut, "/files/"+project+"/"+all+"/anything/six-1.17.0.tar.gz", e.admin, tgz); a.Status != http.StatusCreated {
			t.Fatalf("the deploy through /files/ of the virtual repository: %d %s", a.Status, a.Body)
		}
		if a := e.upload(all, "acme-tools", "1.0", "acme_tools-1.0.tar.gz", acme); a.Status != http.StatusOK {
			t.Fatalf("the upload of the claimed name: %d %s", a.Status, a.Body)
		}
		for _, p := range []string{"packages/six/six-1.17.0-py3-none-any.whl", "packages/six/six-1.17.0.tar.gz", "packages/acme-tools/acme_tools-1.0.tar.gz"} {
			if n := e.items(local, p); n != 1 {
				t.Errorf("the deploy target holds %d items at %s, want one", n, p)
			}
		}
		a := e.upload(readOnly, "six", "1.17.0", "six-1.17.0-py3-none-any.whl", whl)
		if a.Status != http.StatusMethodNotAllowed || !strings.HasPrefix(string(a.Body), "no_deploy_target: ") {
			t.Errorf("an upload to a virtual repository without a deploy target: %d %s, want 405 no_deploy_target", a.Status, a.Body)
		}
	})

	t.Run("R-PYPI-017 the page merges the members by file name, in both forms", func(t *testing.T) {
		e := e.at(t)
		files, versions := jsonFiles(t, e.get(e.admin, all, "simple/six/", accept...))
		up := upstreamFiles(t, "six", "1.16.0")
		want := map[string]string{
			"six-1.16.0-py3-none-any.whl": digest(up[0].Body), "six-1.16.0.tar.gz": digest(up[1].Body),
			"six-1.17.0-py3-none-any.whl": digest(whl), "six-1.17.0.tar.gz": digest(tgz),
		}
		for name, sum := range want {
			if files[name] != sum {
				t.Errorf("%s has the digest %q, want %q: 1.16 from the remote, 1.17 from the local member", name, files[name], sum)
			}
		}
		if len(files) != len(want) || !slices.Equal(versions, []string{"1.16.0", "1.17.0"}) {
			t.Errorf("the page lists %v with the versions %v", files, versions)
		}
		html := e.get(e.admin, all, "simple/six/")
		if html.Status != http.StatusOK || !strings.Contains(string(html.Body), `href="../../packages/six/six-1.17.0-py3-none-any.whl#sha256=`+digest(whl)+`"`) {
			t.Errorf("the HTML page: %d %.600s", html.Status, html.Body)
		}
	})

	t.Run("R-PYPI-017 a claimed project is served from its claiming member alone", func(t *testing.T) {
		e := e.at(t)
		files, _ := jsonFiles(t, e.get(e.admin, all, "simple/acme-tools/", accept...))
		if len(files) != 1 || files["acme_tools-1.0.tar.gz"] != digest(acme) {
			t.Errorf("the page of acme-tools lists %v, want the local member's 1.0 alone", files)
		}
		if n := e.requests(pypistub.KindPage, "/simple/acme-tools/"); n != 0 {
			t.Errorf("the stub was asked %d times for acme-tools, which the local member claims", n)
		}
	})

	t.Run("R-PYPI-017 a file is served by the member that holds it", func(t *testing.T) {
		e := e.at(t)
		if a := e.get(e.admin, all, "packages/six/six-1.17.0-py3-none-any.whl"); a.Status != http.StatusOK || !bytes.Equal(a.Body, whl) {
			t.Errorf("the local member's wheel: %d", a.Status)
		}
		up := upstreamFiles(t, "six", "1.16.0")
		if a := e.get(e.admin, all, "packages/six/"+up[0].Name); a.Status != http.StatusOK || !bytes.Equal(a.Body, up[0].Body) {
			t.Errorf("the remote member's wheel: %d %.200s", a.Status, a.Body)
		}
		if a := e.get(e.admin, all, "packages/six/"+up[0].Name+".metadata"); a.Status != http.StatusOK || !bytes.Equal(a.Body, up[0].CoreMetadata) {
			t.Errorf("the remote member's core metadata: %d %q", a.Status, a.Body)
		}
		if n := e.requests(pypistub.KindFile, "/six-1.17.0-py3-none-any.whl"); n != 0 {
			t.Errorf("the stub was asked %d times for the wheel the local member holds", n)
		}
	})

	t.Run("R-PYPI-029 a file's provenance is its member's, at the virtual repository's address", func(t *testing.T) {
		e := e.at(t)
		var doc struct {
			Files []struct {
				Filename   string  `json:"filename"`
				Provenance *string `json:"provenance"`
			} `json:"files"`
		}
		a := e.get(e.admin, all, "simple/six/", accept...)
		if a.Status != http.StatusOK || json.Unmarshal(a.Body, &doc) != nil {
			t.Fatalf("the page: %d %.300s", a.Status, a.Body)
		}
		got := map[string]string{}
		for _, f := range doc.Files {
			if f.Provenance != nil {
				got[f.Filename] = *f.Provenance
			}
		}
		want := map[string]string{six[0].Name: "http://" + testenv.DefaultHost + "/api/pypi/" + project + "/" + all + "/packages/six/" + six[0].Name + ".provenance"}
		if !maps.Equal(got, want) {
			t.Errorf("the page names the provenances %v, want %v: the remote's wheel at the virtual repository's address, none for the local member's", got, want)
		}
		if a := e.get(e.admin, all, "packages/six/"+six[0].Name+".provenance"); a.Status != http.StatusOK || !bytes.Equal(a.Body, prov) ||
			a.Header.Get("Content-Type") != pypistub.MediaProvenance {
			t.Errorf("the remote member's provenance: %d %s %q", a.Status, a.Header.Get("Content-Type"), a.Body)
		}
		if a := e.get(e.admin, all, "packages/six/six-1.17.0-py3-none-any.whl.provenance"); a.Status != http.StatusNotFound {
			t.Errorf("the provenance of the local member's wheel: %d, want 404 although the remote names one", a.Status)
		}
		if n := e.requests(pypistub.KindProvenance, "/six-1.17.0-py3-none-any.whl/provenance"); n != 0 {
			t.Errorf("the stub was asked %d times for the provenance of the wheel the local member serves", n)
		}
	})

	t.Run("R-PYPI-017 the project list is the union of the members'", func(t *testing.T) {
		e := e.at(t)
		a := e.get(e.admin, all, "simple/")
		for _, name := range []string{"acme-tools", "six"} {
			if a.Status != http.StatusOK || !strings.Contains(string(a.Body), `<a href="`+name+`/">`+name+`</a>`) {
				t.Errorf("the project list does not name %s: %d %.400s", name, a.Status, a.Body)
			}
		}
	})

	t.Run("R-PYPI-018 a file a grant hides in its member leaves the page", func(t *testing.T) {
		e := e.at(t)
		if a := e.get(e.carol, all, "simple/acme-tools/", accept...); a.Status != http.StatusNotFound {
			t.Errorf("carol, whose grant excludes packages/acme-tools/, reads its page: %d %.200s", a.Status, a.Body)
		}
		if files, _ := jsonFiles(t, e.get(e.carol, all, "simple/six/", accept...)); len(files) != 4 {
			t.Errorf("carol reads six with %v, want its four files", files)
		}
		if a := e.get(e.carol, all, "simple/"); strings.Contains(string(a.Body), "acme-tools") {
			t.Errorf("the project list names acme-tools to carol: %.400s", a.Body)
		}
	})
}

// TestR_REPO_048_AFileUploadedIntoACopiedReleaseMakesItTheRepositorysOwn: a release of a name a local repository holds only as a copy of
// what the remote beside it fetched takes an sdist from a manage holder as a first publish: the shadowing check decides, the name is
// claimed (R-REPO-023), and the release is an upstream's no longer, so its copy into a second local repository claims the name there
// too, which the copy out of the remote did not. One replica, three files of about 300 bytes, about 1 s past the stack.
func TestR_REPO_048_AFileUploadedIntoACopiedReleaseMakesItTheRepositorysOwn(t *testing.T) {
	e := newEnv(t)
	const name = "acme-joined"
	up := upstreamFiles(t, name, "1.2")
	e.stub.SetProject(name, up...)
	copyInto := func(from, to string) {
		t.Helper()
		a := e.st.Do(e.r, http.MethodPost, "/api/v1/projects/"+project+"/repositories/"+from+"/packages/"+name+"/versions/1.2/copy", e.admin,
			map[string]any{"target": project + "/" + to})
		if a.Status != http.StatusOK || strings.Contains(string(a.Body), `"level":"error"`) {
			t.Fatalf("the copy from %s into %s: %d %s", from, to, a.Status, a.Body)
		}
	}
	holds := func(repo string, upstreams, claims int64) {
		t.Helper()
		v := e.st.Number(`SELECT count(*) FROM package_versions v JOIN packages p ON p.id = v.package_id JOIN repositories r ON r.id = p.repo_id
			WHERE r.key = $1 AND p.name = $2 AND v.trashed_at IS NULL AND v.upstream`, repo, name)
		c := e.st.Number(`SELECT count(*) FROM namespace_claims c JOIN repositories r ON r.id = c.repo_id WHERE r.key = $1 AND c.pattern = $2`, repo, name)
		if v != upstreams || c != claims {
			t.Errorf("%s holds %d releases of an upstream and %d claims, want %d and %d", repo, v, c, upstreams, claims)
		}
	}
	if a := e.get(e.admin, remote, "packages/"+name+"/"+up[0].Name); a.Status != http.StatusOK {
		t.Fatalf("the remote's wheel: %d %s", a.Status, a.Body)
	}
	copyInto(remote, claiming)
	holds(claiming, 1, 0)
	shadowed := func() int64 {
		return e.st.Number(`SELECT count(*) FROM audit_event WHERE action = 'repository.remote_package_shadowed' AND repository = $1 AND path = $2`, project+"/"+claiming, name)
	}
	before := shadowed()
	if a := e.upload(claiming, name, "1.2", "acme_joined-1.2.tar.gz", sdist(t, name, "1.2", "local")); a.Status != http.StatusOK {
		t.Fatalf("the upload: %d %s", a.Status, a.Body)
	}
	holds(claiming, 0, 1)
	if n := shadowed() - before; n != 1 {
		t.Errorf("%d repository.remote_package_shadowed events of the upload, want one", n)
	}
	copyInto(claiming, second)
	holds(second, 0, 1)
}
