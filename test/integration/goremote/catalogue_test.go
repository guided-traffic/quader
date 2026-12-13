//go:build integration

package goremote

import (
	"context"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/auth/scope"
	"github.com/guided-traffic/quader/internal/jobs"
	"github.com/guided-traffic/quader/internal/mirror"
	"github.com/guided-traffic/quader/test/gostub"
	"github.com/guided-traffic/quader/test/integration/testenv"
	"github.com/guided-traffic/quader/test/stubkit"
)

// The cases of R-GO-013 that only the stack shows, run in the installation of TestR_GO_010_… (remote_test.go): a mirror pass of the
// module its include names, and the shadowing check of a local's first publish over a remote's @v/list. The repositories are written
// before the replica starts (catalogueRepos); the cases run after the remote's own (catalogueCases). Modules of one file.

// catalogueRepos writes a mirror of Hello alone, whose first pass the test starts, and a local beside a remote of the stub in a virtual
// repository. The virtual's row is written as data: the class virtual of the format joins with R-GO-015 (package GO-8), and the shadowing
// check reads the stored members alone (R-REPO-048).
func catalogueRepos(e *tenv) (deployer string) {
	e.t.Helper()
	e.repo("go-mirror")
	e.st.Exec(`UPDATE repositories SET config = jsonb_set(jsonb_set(config, '{remote,mode}', '"mirror"'), '{remote,mirror}',
		jsonb_build_object('concurrency', 1, 'include', jsonb_build_array($2::text))) WHERE key = $1`, "go-mirror", gostub.Hello)
	e.st.Exec(`INSERT INTO mirror_state (repo_id, next_pass_at) SELECT id, now() + interval '1 hour' FROM repositories WHERE key = $1`, "go-mirror")

	e.st.Repository("go-local", "local", "go", "")
	e.repo("go-shadow")
	e.st.Repository("go-v", "virtual", "go", "")
	for i, m := range []string{"go-local", "go-shadow"} {
		e.st.Exec(`INSERT INTO virtual_members (virtual_id, position, member_id)
			SELECT v.id, $2, m.id FROM repositories v, repositories m WHERE v.key = $1 AND m.key = $3`, "go-v", i, m)
	}
	alice := e.st.User("alice")
	e.st.Policy("alice-deploys", []string{"read", "deploy"}, []string{"go-local"}, alice)
	return e.st.Token(alice, scope.Default())
}

// catalogueCases are the subtests of R-GO-013 over the repositories of catalogueRepos.
func catalogueCases(t *testing.T, e *tenv, deployer string) {
	t.Run("R-GO-013 a mirror pass stores the versions of the module its include names and no other's", func(t *testing.T) {
		e.stub.Reset()
		id := e.st.Number(`SELECT id FROM repositories WHERE key = $1`, "go-mirror")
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
		// The listed releases, each with its .mod and zip; never the pseudo-version no list names.
		if v := e.versions("go-mirror", gostub.Hello); v != "v1.0.0 v1.1.0" {
			t.Errorf("the mirror's versions of %s: %q, want the two listed releases", gostub.Hello, v)
		}
		if n := e.st.Number(`SELECT count(*) FROM items i JOIN repositories r ON r.id = i.repo_id WHERE r.key = $1 AND i.trashed_at IS NULL
			AND (i.path LIKE '%.zip' OR i.path LIKE '%.mod')`, "go-mirror"); n != 4 {
			t.Errorf("the mirror holds %d .mod and .zip files, want the two versions' four", n)
		}
		for _, v := range []string{"v1.0.0", "v1.1.0"} {
			if n := e.requests(gostub.KindZip, gostub.Hello+"/@v/"+v+".zip"); n != 1 {
				t.Errorf("the stub was asked for %s's zip of %s %d times, want once", gostub.Hello, v, n)
			}
		}
		if n := e.requests(gostub.KindZip, gostub.Pseudo+".zip"); n != 0 {
			t.Errorf("the pseudo-version's zip was fetched %d times", n)
		}
		if n := e.stub.Counts().Sum(func(en stubkit.Entry) bool {
			return !strings.HasPrefix(strings.TrimPrefix(en.Path, "/"), gostub.Hello+"/")
		}); n != 0 {
			t.Errorf("the pass asked the stub %d times for another module's paths", n)
		}
	})

	t.Run("R-GO-013 R-REPO-048 a first publish to a local whose virtual's remote serves the module is refused", func(t *testing.T) {
		e.stub.Reset()
		put := func(module, v string) testenv.Answer {
			return e.st.Do(e.r, http.MethodPut, "/api/go/"+project+"/go-local/"+module+"/@v/"+v+".zip", deployer, gostub.Zip(module, v, false))
		}
		want(t, put(gostub.Hello, "v1.2.0"), http.StatusForbidden, "shadows_remote_package")
		if n := e.requests(gostub.KindList, gostub.Hello+"/@v/list"); n != 1 {
			t.Errorf("the remote's list of %s was asked %d times, want once", gostub.Hello, n)
		}
		if v := e.versions("go-local", gostub.Hello); v != "" {
			t.Errorf("the local holds %q of %s, want nothing", v, gostub.Hello)
		}
		const own = "gostub.example/acme/own"
		if a := put(own, "v1.0.0"); a.Status != http.StatusCreated {
			t.Errorf("a first publish of a module no remote serves: %d %q, want 201", a.Status, a.Body)
		}
	})
}
