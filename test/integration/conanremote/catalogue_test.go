//go:build integration

package conanremote

import (
	"context"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/auth/scope"
	"github.com/guided-traffic/quader/internal/formats/conan/conantest"
	"github.com/guided-traffic/quader/internal/jobs"
	"github.com/guided-traffic/quader/internal/mirror"
	"github.com/guided-traffic/quader/test/conanstub"
	"github.com/guided-traffic/quader/test/integration/testenv"
	"github.com/guided-traffic/quader/test/stubkit"
)

// The cases of R-CONAN-020 that only the stack shows, run in the installation of TestR_CONAN_017_… (remote_test.go) after the remote's
// own: a mirror pass of the name its include names, and the shadowing check of a local's first upload of a name a remote serves. The
// repositories are written before the replica starts (catalogueRepos); the stub's registry catalogue holds two versions of tiny, one of
// another name and one of the name the upload shadows, recipes of one header, each file below a kilobyte. The search, the lookup, the
// hint and the plan's reading are the unit tests' and the kit's (internal/formats/conan).

// catalogue is the stub's registry of these cases.
const catalogue = "catalogue"

// catalogueRepos writes the repositories of these cases: a mirror of tiny alone, whose first pass the test starts, and a local beside a
// remote of the stub in a virtual repository. The virtual's rows are written as data, before the replica starts: the shadowing check reads
// the stored members alone (R-REPO-048), and Conan's virtual class is not built yet. It returns the token of a user who may upload to the
// local.
func catalogueRepos(e *env, url string) (uploader string) {
	e.t.Helper()
	e.repo("conan-mirror", url)
	e.st.Exec(`UPDATE repositories SET config = jsonb_set(jsonb_set(config, '{remote,mode}', '"mirror"'), '{remote,mirror}',
		jsonb_build_object('concurrency', 1, 'include', jsonb_build_array('tiny'))) WHERE key = $1`, "conan-mirror")
	e.st.Exec(`INSERT INTO mirror_state (repo_id, next_pass_at) SELECT id, now() + interval '1 hour' FROM repositories WHERE key = $1`, "conan-mirror")
	e.st.Repository("conan-local", "local", "conan", "")
	e.repo("conan-shadow", url)
	e.st.Repository("conan-v", "virtual", "conan", "")
	for i, m := range []string{"conan-local", "conan-shadow"} {
		e.st.Exec(`INSERT INTO virtual_members (virtual_id, position, member_id)
			SELECT v.id, $2, m.id FROM repositories v, repositories m WHERE v.key = $1 AND m.key = $3`, "conan-v", i, m)
	}
	bob := e.st.User("bob")
	e.st.Policy("bob-uploads", []string{"read", "deploy"}, []string{"conan-local"}, bob)
	return e.st.Token(bob, scope.Default())
}

// upload puts the files of a revision to the local as conan does and returns the first answer that is not 201, else the last.
func (e *env) upload(token string, r conantest.Revision) testenv.Answer {
	e.t.Helper()
	var a testenv.Answer
	for _, f := range r.Files {
		a = e.st.Do(e.r, http.MethodPut, "/api/conan/"+project+"/conan-local/"+r.Path(f.Name), token, f.Data, "X-Checksum-Sha1", f.SHA1())
		if a.Status != http.StatusCreated {
			return a
		}
	}
	return a
}

// catalogueCases are the subtests of R-CONAN-020 over the repositories of catalogueRepos.
func catalogueCases(t *testing.T, e *env) {
	const at = "2026-12-01T10:00:00.250+0000"
	tiny := []conantest.Revision{conantest.Recipe("tiny/1.0.0", "one"), conantest.Recipe("tiny/1.1.0", "one")}
	for _, r := range append(tiny, conantest.Recipe("tinyx/1.0.0", "one"), conantest.Recipe("acme-served/1.0.0", "one")) {
		e.stub.Add(catalogue, conanstub.Revision{Revision: r, Time: at})
	}

	t.Run("R-CONAN-020 a mirror pass stores every recipe file of the name its include names and asks for no other name", func(t *testing.T) {
		e := e.at(t)
		id := e.repoID("conan-mirror")
		e.st.Exec(`UPDATE mirror_state SET next_pass_at = now() - interval '1 second' WHERE repo_id = $1`, id)
		if _, err := e.r.App.Queue().EnqueueNow(context.Background(), jobs.EnqueueSpec{Kind: mirror.KindDispatch}); err != nil {
			t.Fatal(err)
		}
		testenv.WaitFor(t, "the pass to end", 60*time.Second, func() bool {
			n, err := e.st.TryNumber(`SELECT count(*) FROM mirror_state WHERE repo_id = $1 AND last_pass->>'outcome' IS NOT NULL`, id)
			return err == nil && n == 1
		})
		if o := e.st.Text(`SELECT last_pass->>'outcome' FROM mirror_state WHERE repo_id = $1`, id); o != mirror.OutcomeComplete {
			t.Errorf("the pass ended %q (%s), want complete", o, e.st.Text(`SELECT last_pass::text FROM mirror_state WHERE repo_id = $1`, id))
		}
		for _, r := range tiny {
			for _, f := range r.Files {
				if n := e.st.Number(`SELECT count(*) FROM items WHERE repo_id = $1 AND path = $2 AND trashed_at IS NULL`, id, r.Stored(f.Name)); n != 1 {
					t.Errorf("%d items of %s %s, want it stored", n, r.Ref, f.Name)
				}
			}
		}
		if n := e.stub.Counts().Sum(func(en stubkit.Entry) bool {
			return strings.HasPrefix(en.Path, "/"+catalogue+"/") && en.Kind != conanstub.KindSearch && !strings.Contains(en.Path, "/v2/conans/tiny/")
		}); n != 0 {
			t.Errorf("the pass asked the stub %d times about another name", n)
		}
	})

	t.Run("R-CONAN-020 R-REPO-048 a first upload of a name a member serves is refused", func(t *testing.T) {
		e := e.at(t)
		searched := func() int { return e.stub.Counts().Requests(http.MethodGet, "/"+catalogue+"/v2/conans/search") }
		before := searched()
		if a := e.upload(e.uploader, conantest.Recipe("acme-served/0.1.0", "own")); a.Status != http.StatusForbidden ||
			!strings.Contains(string(a.Body), "shadows_remote_package") {
			t.Errorf("a first upload of a name the remote serves: %d %.300s, want 403 shadows_remote_package", a.Status, a.Body)
		}
		if n := searched() - before; n != 1 {
			t.Errorf("the stub's search was asked %d times, want once", n)
		}
		if a := e.upload(e.uploader, conantest.Recipe("acme-own/0.1.0", "own")); a.Status != http.StatusCreated {
			t.Errorf("a first upload of a name no remote serves: %d %.300s, want 201", a.Status, a.Body)
		}
	})
}
