//go:build integration

package mavenremote

import (
	"context"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/auth/scope"
	"github.com/guided-traffic/quader/internal/jobs"
	"github.com/guided-traffic/quader/internal/mirror"
	"github.com/guided-traffic/quader/test/integration/testenv"
	"github.com/guided-traffic/quader/test/mavenstub"
	"github.com/guided-traffic/quader/test/stubkit"
)

// The cases of R-MVN-015 that only the stack shows, run in the installation of TestR_MVN_014_… (remote_test.go): a mirror pass of the
// artifact its include names, and the shadowing check of a local's first deploy over a remote's artifact document. The repositories are
// written before the replica starts (catalogueRepos); the cases run after the remote's own (catalogueCases). Files of a few hundred bytes.

// catalogueRepos writes a mirror of lib alone, whose first pass the test starts, and a local beside a remote of the stub in a virtual
// repository. The virtual's row is written as data: the class virtual of the format joins with R-MVN-016 (package MVN-6), and the
// shadowing check reads the stored members alone (R-REPO-048). It returns the token of a user who may deploy to the local.
func catalogueRepos(e *tenv) (deployer string) {
	e.t.Helper()
	e.repo("maven-mirror", 600)
	e.st.Exec(`UPDATE repositories SET config = jsonb_set(jsonb_set(config, '{remote,mode}', '"mirror"'), '{remote,mirror}',
		jsonb_build_object('concurrency', 1, 'include', jsonb_build_array($2::text))) WHERE key = $1`, "maven-mirror", lib)
	e.st.Exec(`INSERT INTO mirror_state (repo_id, next_pass_at) SELECT id, now() + interval '1 hour' FROM repositories WHERE key = $1`, "maven-mirror")
	e.st.Repository("maven-local", "local", "maven", "")
	e.repo("maven-shadow", 600)
	e.st.Repository("maven-v", "virtual", "maven", "")
	for i, m := range []string{"maven-local", "maven-shadow"} {
		e.st.Exec(`INSERT INTO virtual_members (virtual_id, position, member_id)
			SELECT v.id, $2, m.id FROM repositories v, repositories m WHERE v.key = $1 AND m.key = $3`, "maven-v", i, m)
	}
	alice := e.st.User("alice")
	e.st.Policy("alice-deploys", []string{"read", "deploy"}, []string{"maven-local"}, alice)
	return e.st.Token(alice, scope.Default())
}

// catalogueCases are the subtests of R-MVN-015 over the repositories of catalogueRepos.
func catalogueCases(t *testing.T, e *tenv, deployer string) {
	t.Run("R-MVN-015 a mirror pass stores each version's POM and main file of the artifact its include names and no other's", func(t *testing.T) {
		e.stub.Reset()
		id := e.st.Number(`SELECT id FROM repositories WHERE key = $1`, "maven-mirror")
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
		// The release and the snapshot's newest build, each its POM and its JAR, as a download ahead stores them (Q-MVN-34).
		build := "2.0-" + stamp + "-3"
		want := []string{
			mavenstub.Path(group, "lib", "1.0", "1.0", "jar"), mavenstub.Path(group, "lib", "1.0", "1.0", "pom"),
			mavenstub.Path(group, "lib", snapshot, build, "jar"), mavenstub.Path(group, "lib", snapshot, build, "pom"),
		}
		if f := e.files("maven-mirror"); f != strings.Join(want, " ") {
			t.Errorf("the mirror's files %q, want %q", f, strings.Join(want, " "))
		}
		if v := e.versions("maven-mirror", lib); v != "1.0 "+snapshot {
			t.Errorf("the mirror's versions of %s: %q, want 1.0 and %s", lib, v, snapshot)
		}
		for _, p := range want {
			if n := e.requests(p, 0); n != 1 {
				t.Errorf("the stub was asked for %s %d times, want once", p, n)
			}
		}
		if n := e.stub.Counts().Sum(func(en stubkit.Entry) bool { return !strings.HasPrefix(en.Path, "/org/acme/lib/") }); n != 0 {
			t.Errorf("the pass asked the stub %d times for another artifact's paths", n)
		}
	})

	t.Run("R-MVN-015 R-REPO-048 a first deploy to a local whose virtual's remote serves the artifact is refused", func(t *testing.T) {
		e.stub.Reset()
		put := func(artifact, v string) testenv.Answer {
			return e.st.Do(e.r, http.MethodPut, "/api/maven/"+project+"/maven-local/"+mavenstub.Path(group, artifact, v, v, "pom"), deployer,
				mavenstub.POM(group, artifact, v))
		}
		if a := put("lib", "1.1"); a.Status != http.StatusForbidden || !has(string(a.Body), "shadows_remote_package") {
			t.Errorf("a first deploy of an artifact the remote serves: %d %q, want 403 shadows_remote_package", a.Status, a.Body)
		}
		if n := e.requests(mavenstub.DocumentPath(group, "lib", ""), 0); n != 1 {
			t.Errorf("the remote's document of %s was asked %d times, want once", lib, n)
		}
		if v := e.versions("maven-local", lib); v != "" {
			t.Errorf("the local holds %q of %s, want nothing", v, lib)
		}
		if a := put("own", "1.0"); a.Status != http.StatusCreated {
			t.Errorf("a first deploy of an artifact no remote serves: %d %q, want 201", a.Status, a.Body)
		}
	})
}
