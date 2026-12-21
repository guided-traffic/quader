//go:build integration

package conanvirtual

import (
	"encoding/json"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/formats/conan/conantest"
	"github.com/guided-traffic/quader/test/conanstub"
	"github.com/guided-traffic/quader/test/stubkit"
)

// Integration, area conanvirtual: one installation, a virtual repository over a local member and a remote member over the stub, recipes
// of one header and one binary of one file. The stub's counts show what the remote member asked, the rows what each member stored.
func TestR_CONAN_021_To_R_CONAN_024_AVirtualRepositoryServesConan(t *testing.T) {
	const before = "2026-12-01T10:00:00.250+0000"
	e := newEnv(t)
	center := conantest.Recipe("zlib/1.3.1", "center")
	built := conantest.Binary(center, "Linux", "center")
	bzip := conantest.Recipe("bzip2/1.0.8", "center")
	theirs := conantest.Recipe("acme-core/1.0.0", "center")
	for _, r := range []conantest.Revision{center, built, bzip, theirs} {
		e.stub.Add("hub", conanstub.Revision{Revision: r, Time: before})
	}
	mine, ours := conantest.Recipe("zlib/1.3.1", "local"), conantest.Recipe("acme-core/1.0.0", "local")
	// alice holds manage of the local member: the first upload of zlib, which the remote member serves, is hers to decide
	// (repositories-and-proxy.md R-REPO-048), and it goes on.
	e.upload(all, mine)
	e.upload(all, ours)

	t.Run("an upload through the virtual repository lands in its deploy target", func(t *testing.T) {
		e := e.at(t)
		if a, b := e.revisions(local, "zlib"), e.revisions(local, "acme-core"); a != 1 || b != 1 {
			t.Errorf("%d and %d complete revisions of zlib and acme-core in the local member, want one each", a, b)
		}
		if n := e.revisions(remote, "zlib") + e.revisions(remote, "acme-core"); n != 0 {
			t.Errorf("%d revisions in the remote member, want none", n)
		}
	})

	t.Run("the revisions are merged, the latest is the first member's, and a name only the upstream has is the remote's", func(t *testing.T) {
		e := e.at(t)
		if got := e.revisionIDs(all, mine.Ref.String()); !slices.Equal(got, []string{mine.RRev, center.RRev}) {
			t.Errorf("revisions of zlib: %v, want the local's then the upstream's", got)
		}
		e.wantRevision(all, "v2/conans/zlib/1.3.1/_/_/latest", mine.RRev)
		e.wantRevision(all, "v2/conans/bzip2/1.0.8/_/_/latest", bzip.RRev)
	})

	t.Run("a file of the remote member is fetched through it, and a binary of its revision is listed", func(t *testing.T) {
		e := e.at(t)
		for _, r := range []conantest.Revision{center, built} {
			for _, f := range r.Without("conan_sources.tgz").Files {
				e.want(all, r.Path(f.Name), http.StatusOK, string(f.Data))
			}
		}
		if n := e.asked(center.Path("conanfile.py")); n != 1 {
			t.Errorf("the upstream's conanfile.py was asked %d times, want once", n)
		}
		if a := e.get(all, center.Dir()+"/search"); a.Status != http.StatusOK || !strings.Contains(string(a.Body), built.PkgID) {
			t.Errorf("the binaries of the upstream's revision: %d %s", a.Status, a.Body)
		}
		e.want(all, mine.Path("conanfile.py"), http.StatusOK, string(mine.File("conanfile.py").Data))
	})

	t.Run("a name the local member claims is served from it alone and never asked of the upstream", func(t *testing.T) {
		e := e.at(t)
		e.wantRevision(all, "v2/conans/acme-core/1.0.0/_/_/latest", ours.RRev)
		if got := e.revisionIDs(all, ours.Ref.String()); !slices.Equal(got, []string{ours.RRev}) {
			t.Errorf("revisions of acme-core: %v, want the local's alone", got)
		}
		e.refused(e.get(all, theirs.Path("conanfile.py")), http.StatusNotFound, "not_found")
		e.want(all, "v2/conans/search?q=acme-core/*", http.StatusOK, `{"results":["acme-core/1.0.0"]}`)
		if n := e.stub.Counts().Sum(func(x stubkit.Entry) bool {
			return strings.Contains(x.Path, "acme-core") || strings.Contains(x.Query, "acme-core")
		}); n != 0 {
			t.Errorf("the upstream was asked %d times for the claimed name, want never", n)
		}
	})

	t.Run("the search names each reference of both members once", func(t *testing.T) {
		e := e.at(t)
		e.want(all, "v2/conans/search?q=*", http.StatusOK, `{"results":["acme-core/1.0.0","bzip2/1.0.8","zlib/1.3.1"]}`)
	})

	t.Run("an upload drops the merged answer, and a delete reaches the deploy target and nothing else", func(t *testing.T) {
		e := e.at(t)
		next := conantest.Recipe("zlib/1.3.1", "local again")
		e.upload(all, next)
		got := e.revisionIDs(all, mine.Ref.String())
		if len(got) != 3 || got[2] != center.RRev || !slices.Contains(got, next.RRev) {
			t.Errorf("revisions of zlib after the upload: %v, want the two local ones and the upstream's", got)
		}
		if a := e.send(http.MethodDelete, all, next.Dir(), nil); a.Status != http.StatusOK {
			t.Errorf("the delete through the virtual repository: %d %s", a.Status, a.Body)
		}
		if got := e.revisionIDs(all, mine.Ref.String()); !slices.Equal(got, []string{mine.RRev, center.RRev}) {
			t.Errorf("revisions of zlib after the delete: %v", got)
		}
		e.refused(e.send(http.MethodDelete, all, center.Dir(), nil), http.StatusNotFound, "not_found")
		if n := e.revisions(remote, "zlib"); n == 0 {
			t.Error("the delete of the upstream's revision through the virtual repository reached the remote member")
		}
	})

	t.Run("a deployer without manage is refused the first upload of a name the remote member serves", func(t *testing.T) {
		// R-CONAN-022, R-REPO-048: the upload reaches the deploy target with its shadowing check; bzip2 is the upstream's, and bob may
		// deploy but not manage, so the check refuses at the revision's first file and nothing is stored.
		e := e.at(t)
		mineToo := conantest.Recipe("bzip2/1.0.8", "local")
		f := mineToo.File("conanfile.py")
		a := e.st.Do(e.r, http.MethodPut, "/api/conan/"+project+"/"+all+"/"+mineToo.Path(f.Name), e.bob, f.Data,
			"Content-Type", "application/octet-stream", "X-Checksum-Sha1", f.SHA1())
		e.refused(a, http.StatusForbidden, "shadows_remote_package")
		if n := e.st.Number(`SELECT count(*) FROM conan_revisions c JOIN repositories r ON r.id = c.repo_id
			WHERE r.key = $1 AND c.name = 'bzip2'`, local); n != 0 {
			t.Errorf("%d revisions of bzip2 in the local member after the refusal, want none", n)
		}
	})

	t.Run("a virtual repository without a deploy target refuses an upload and a delete", func(t *testing.T) {
		e := e.at(t)
		e.refused(e.put(readOnly, mine, mine.File("conanfile.py")), http.StatusMethodNotAllowed, "no_deploy_target")
		e.refused(e.send(http.MethodDelete, readOnly, mine.Dir(), nil), http.StatusMethodNotAllowed, "no_deploy_target")
		e.wantRevision(readOnly, "v2/conans/zlib/1.3.1/_/_/latest", mine.RRev)
	})
}

// revisionIDs is the revisions answer of a reference through a repository, its IDs in order.
func (e *env) revisionIDs(repo, ref string) []string {
	e.t.Helper()
	a := e.get(repo, "v2/conans/"+ref+"/_/_/revisions")
	var doc struct {
		Revisions []struct {
			Revision string `json:"revision"`
		} `json:"revisions"`
	}
	if a.Status != http.StatusOK || json.Unmarshal(a.Body, &doc) != nil {
		e.t.Fatalf("revisions of %s: %d %.400s", ref, a.Status, a.Body)
	}
	out := make([]string, len(doc.Revisions))
	for i, r := range doc.Revisions {
		out[i] = r.Revision
	}
	return out
}

// wantRevision checks that a latest answer names the revision.
func (e *env) wantRevision(repo, p, rev string) {
	e.t.Helper()
	a := e.get(repo, p)
	var doc struct {
		Revision string `json:"revision"`
	}
	if a.Status != http.StatusOK || json.Unmarshal(a.Body, &doc) != nil || doc.Revision != rev {
		e.t.Errorf("%s %s: %d %.400s, want the revision %s", repo, p, a.Status, a.Body, rev)
	}
}
