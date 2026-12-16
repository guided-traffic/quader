//go:build integration

package goremote

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/jobs"
	"github.com/guided-traffic/quader/internal/mirror"
	"github.com/guided-traffic/quader/test/gostub"
	"github.com/guided-traffic/quader/test/integration/testenv"
	"github.com/guided-traffic/quader/test/stubkit"
)

// The case of R-GO-013 that only the stack shows, run in the installation of TestR_GO_010_… (remote_test.go): a mirror pass of the
// module its include names. The repository is written before the replica starts (catalogueRepos); the case runs after the remote's own
// (catalogueCases). Modules of one file. The shadowing check of a local's first publish over a virtual's remote member is govirtual's.

// catalogueRepos writes a mirror of Hello alone, whose first pass the test starts.
func catalogueRepos(e *tenv) {
	e.t.Helper()
	e.repo("go-mirror")
	e.st.Exec(`UPDATE repositories SET config = jsonb_set(jsonb_set(config, '{remote,mode}', '"mirror"'), '{remote,mirror}',
		jsonb_build_object('concurrency', 1, 'include', jsonb_build_array($2::text))) WHERE key = $1`, "go-mirror", gostub.Hello)
	e.st.Exec(`INSERT INTO mirror_state (repo_id, next_pass_at) SELECT id, now() + interval '1 hour' FROM repositories WHERE key = $1`, "go-mirror")
}

// catalogueCases are the subtests of R-GO-013 over the repository of catalogueRepos.
func catalogueCases(t *testing.T, e *tenv) {
	t.Run("R-GO-013 a mirror pass stores the versions of the module its include names and no other's", func(t *testing.T) {
		e := e.at(t)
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
}
