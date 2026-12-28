//go:build integration

package cargoremote

import (
	"context"
	"maps"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/auth/scope"
	"github.com/guided-traffic/quader/internal/formats/cargo/cargotest"
	"github.com/guided-traffic/quader/internal/formats/cargo/names"
	"github.com/guided-traffic/quader/internal/jobs"
	"github.com/guided-traffic/quader/internal/mirror"
	"github.com/guided-traffic/quader/test/cargostub"
	"github.com/guided-traffic/quader/test/integration/testenv"
	"github.com/guided-traffic/quader/test/stubkit"
)

// The cases of R-CARGO-016 and R-CARGO-018 that only the stack shows, run in the installation of TestR_CARGO_015_… (remote_test.go):
// an upstream index file with a line Quader cannot read, the deletion upstream of a crate whose name has "_", a mirror pass of the crate
// its include names, and the shadowing check of a local's first publish over a crate a remote serves under the other spelling. The
// repositories are written before the replica starts (catalogueRepos); the cases run after the remote's own (catalogueCases). Crates of
// about 300 bytes.

// catalogueRepos writes the stub's crates of these cases, a mirror of hello alone, whose first pass the test starts, and a local beside
// a remote of the stub in a virtual repository. The virtual's rows are written as data, before the replica starts: the shadowing check
// reads the stored members alone (R-REPO-048). It returns the token of a user who may publish to the local.
func catalogueRepos(e *tenv) (publisher string) {
	e.t.Helper()
	mended := version("mended", "1.0.0")
	e.stub.SetCrate("crates", "mended", mended, cargostub.Version{Raw: []byte(`{"name":"mended","vers":"1.1","cksum":"x"}` + "\n")})
	e.stub.SetCrate("crates", "gone_soon", version("gone_soon", "1.0.0"))
	e.stub.SetCrate("crates", "kept_on", version("kept_on", "1.0.0"))
	e.stub.SetCrate("mirror", "hello", version("hello", "1.0.0"), version("hello", "1.1.0"))
	e.stub.SetCrate("mirror", "other", version("other", "1.0.0"))
	e.repo("cargo-mirror", "mirror")
	e.st.Exec(`UPDATE repositories SET config = jsonb_set(jsonb_set(config, '{remote,mode}', '"mirror"'), '{remote,mirror}',
		jsonb_build_object('concurrency', 1, 'include', jsonb_build_array('hello'))) WHERE key = $1`, "cargo-mirror")
	e.st.Exec(`INSERT INTO mirror_state (repo_id, next_pass_at) SELECT id, now() + interval '1 hour' FROM repositories WHERE key = $1`, "cargo-mirror")
	e.stub.SetCrate("shadow", "acme-core", version("acme-core", "1.0.0"))
	e.stub.SetCrate("shadow", "acme-core_util", version("acme-core_util", "1.0.0"))
	e.st.Repository("cargo-local", "local", "cargo", "")
	e.repo("cargo-shadow", "shadow")
	e.st.Repository("cargo-v", "virtual", "cargo", "")
	for i, m := range []string{"cargo-local", "cargo-shadow"} {
		e.st.Exec(`INSERT INTO virtual_members (virtual_id, position, member_id)
			SELECT v.id, $2, m.id FROM repositories v, repositories m WHERE v.key = $1 AND m.key = $3`, "cargo-v", i, m)
	}
	alice := e.st.User("alice")
	e.st.Policy("alice-publishes", []string{"read", "deploy"}, []string{"cargo-local"}, alice)
	return e.st.Token(alice, scope.Default())
}

// gone is the number of a remote's versions of a crate that carry R-REPO-079's mark.
func (e *tenv) gone(repo, canonical string) int64 {
	e.t.Helper()
	return e.st.Number(`SELECT count(*) FROM version_upstream_gone g JOIN packages p ON p.id = g.package_id
		WHERE p.repo_id = $1 AND p.name = $2`, e.repoID(repo), canonical)
}

// catalogueCases are the subtests of R-CARGO-016 and R-CARGO-018 over the repositories of catalogueRepos.
func catalogueCases(t *testing.T, e *tenv, publisher string) {
	t.Run("R-CARGO-016 a line Quader cannot read costs only its version", func(t *testing.T) {
		e := e.at(t)
		if got := lines(t, e.get("cargo-remote", names.IndexPath("mended"))); !maps.Equal(got, map[string]bool{"1.0.0": false}) {
			t.Errorf("the index file of mended lists %v, want 1.0.0 alone", got)
		}
		if a := e.get("cargo-remote", names.CratePath("mended", "1.0.0")); a.Status != http.StatusOK {
			t.Errorf("the readable version's .crate: %d %.200s", a.Status, a.Body)
		}
	})

	t.Run("R-REPO-079 the deletion upstream of a crate with _ marks its versions, another spelling's 404 does not", func(t *testing.T) {
		e := e.at(t)
		for _, n := range []string{"gone_soon", "kept_on"} {
			if a := e.get("cargo-remote", names.CratePath(n, "1.0.0")); a.Status != http.StatusOK {
				t.Fatalf("%s: %d %.200s", n, a.Status, a.Body)
			}
		}
		e.stub.SetCrate("crates", "gone_soon")
		e.expire("cargo-remote")
		// Cargo's probe of the spelling the upstream never served: a 404 of a file never stored.
		if a := e.get("cargo-remote", names.IndexPath("kept-on")); a.Status != http.StatusNotFound {
			t.Errorf("the other spelling of kept_on: %d %.200s, want 404", a.Status, a.Body)
		}
		if got := lines(t, e.get("cargo-remote", names.IndexPath("gone_soon"))); !maps.Equal(got, map[string]bool{"1.0.0": false}) {
			t.Errorf("the index file of gone_soon lists %v, want the held 1.0.0", got)
		}
		if n := e.gone("cargo-remote", "gone_soon"); n != 1 {
			t.Errorf("%d marked versions of gone_soon, want its held 1.0.0", n)
		}
		if n := e.gone("cargo-remote", "kept_on"); n != 0 {
			t.Errorf("%d marked versions of kept_on, want none: the upstream serves it", n)
		}
	})

	t.Run("R-CARGO-018 a mirror pass stores each version of the crate its include names and no other's", func(t *testing.T) {
		e := e.at(t)
		id := e.repoID("cargo-mirror")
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
		for _, v := range []string{"1.0.0", "1.1.0"} {
			if n := e.items("cargo-mirror", names.CratePath("hello", v)); n != 1 {
				t.Errorf("%d items of hello %s, want the .crate stored", n, v)
			}
		}
		if n := e.stub.Counts().Sum(func(en stubkit.Entry) bool {
			return strings.HasPrefix(en.Path, "/mirror/") && strings.Contains(en.Path, "other")
		}); n != 0 {
			t.Errorf("the pass asked the stub %d times for another crate's paths", n)
		}
	})

	t.Run("R-CARGO-018 R-REPO-048 a first publish whose crate a member serves under the other spelling is refused", func(t *testing.T) {
		e := e.at(t)
		publish := func(name string) testenv.Answer {
			return e.st.Do(e.r, http.MethodPut, "/api/cargo/"+project+"/cargo-local/api/v1/crates/new", publisher,
				cargotest.Publish(cargotest.Spec{Name: name, Version: "0.1.0"}))
		}
		if a := publish("acme_core"); a.Status != http.StatusForbidden || !strings.Contains(string(a.Body), "shadows_remote_package") {
			t.Errorf("a first publish of a crate the remote serves as acme-core: %d %.300s, want 403 shadows_remote_package", a.Status, a.Body)
		}
		if n := e.requests(cargostub.KindIndex, "/ac/me/acme-core"); n != 1 {
			t.Errorf("the stub was asked for acme-core's index file %d times, want once", n)
		}
		if a := publish("own_crate"); a.Status != http.StatusOK {
			t.Errorf("a first publish of a crate no remote serves: %d %.300s, want 200", a.Status, a.Body)
		}
		if n := e.requests(cargostub.KindLookup, ""); n != 0 {
			t.Errorf("the stub's API was asked for %d crates, want none: a name with one _ has two spellings, both index files", n)
		}
		// A crate that mixes - and _ has an index file neither spelling names; the upstream's API answers every spelling.
		if a := publish("acme_core_util"); a.Status != http.StatusForbidden || !strings.Contains(string(a.Body), "shadows_remote_package") {
			t.Errorf("a first publish of a crate the remote serves as acme-core_util: %d %.300s, want 403 shadows_remote_package", a.Status, a.Body)
		}
		if a := publish("own_crate_util"); a.Status != http.StatusOK {
			t.Errorf("a first publish of a name with two _ no crate has: %d %.300s, want 200", a.Status, a.Body)
		}
		for _, n := range []string{"acme_core_util", "own_crate_util"} {
			if got := e.requests(cargostub.KindLookup, "/"+n); got != 1 {
				t.Errorf("the stub's API was asked for %s %d times, want once", n, got)
			}
		}
	})
}
