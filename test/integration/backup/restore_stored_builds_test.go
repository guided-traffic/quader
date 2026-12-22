//go:build integration

package backup

import (
	"net/http"
	"os/exec"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/auth/scope"
	"github.com/guided-traffic/quader/internal/backup/fixup"
	"github.com/guided-traffic/quader/internal/formats/catalog"
	"github.com/guided-traffic/quader/internal/formats/conda/condatest"
	"github.com/guided-traffic/quader/internal/formats/rubygems/gemtest"
	"github.com/guided-traffic/quader/internal/jobs"
	"github.com/guided-traffic/quader/test/integration/testenv"
)

// storedBuild is a format whose virtual repository keeps the build of its index and asks for the next one when a request finds it out of
// date: how a client publishes the package acme-a into the member, and the index a request reads of the virtual repository.
type storedBuild struct {
	publish func(member string) (method, path string, body []byte)
	index   string
}

// storedBuilds are these formats by the kind of their index job.
var storedBuilds = map[string]storedBuild{
	"conda-index": {index: "noarch/repodata.json", publish: func(member string) (string, string, []byte) {
		s := condatest.Spec{Name: "acme-a", Version: "1.0.0", Build: "0"}
		return http.MethodPut, "/api/conda/it/" + member + "/noarch/" + condatest.FileName(s), condatest.Build(s)
	}},
	"rubygems-index": {index: "versions", publish: func(member string) (string, string, []byte) {
		return http.MethodPost, "/api/rubygems/it/" + member + "/api/v1/gems", gemtest.Gem(gemtest.Spec{Name: "acme-a", Version: "1.0.0"})
	}},
}

// TestR_BAK_022_AStoredBuildIsCheckedAgainAfterARestore: after `quader admin post-restore` the first request of a virtual repository's
// index takes no stored build for the current one, though nothing but the restore happened: it serves the build and asks for the next,
// which replaces it. Every format that declares the job of an index goes through here or has its full build queued by the restore
// (TestR_BAK_022_ARestoreBuildsEveryIndexInFullWhateverBuildWaited); a new one fails here until it does one of the two. One database,
// one package of a few hundred bytes per format, the restore on the rows of the installation itself.
func TestR_BAK_022_AStoredBuildIsCheckedAgainAfterARestore(t *testing.T) {
	inFull := map[string]bool{}
	for _, f := range fixup.Fixups() {
		inFull[f.Name] = f.Order == fixup.OrderFormats
	}
	for _, k := range jobs.Declared() {
		format, isIndex := strings.CutSuffix(k.Name(), "-index")
		if _, registered := catalog.Default().Lookup(format); !isIndex || !registered {
			continue
		}
		if _, here := storedBuilds[k.Name()]; here == inFull[k.Name()] {
			t.Errorf("the job %s: its build is checked again by a request: %t, queued in full by a restore: %t; want one of the two", k.Name(), here, inFull[k.Name()])
		}
	}

	st := testenv.NewStack(t, testenv.StackOptions{Name: "storedbuilds"})
	ops := st.User("ops")
	st.Bind("admin", ops)
	tok := st.Token(ops, scope.Scope{Inherit: true, Admin: true})
	for kind := range storedBuilds {
		format := strings.TrimSuffix(kind, "-index")
		st.Repository(format+"-local", "local", format, "")
		st.Repository(format+"-all", "virtual", format, "")
		st.Exec(`INSERT INTO virtual_members (virtual_id, position, member_id)
			SELECT v.id, 0, m.id FROM repositories v, repositories m WHERE v.key = $1 AND m.key = $2`, format+"-all", format+"-local")
	}
	start := func(name string) *testenv.Replica {
		return st.Start(t, testenv.ReplicaOptions{Name: name, Role: "all", Env: []string{"QUADER_JOBS_POLL_INTERVAL=200ms"}})
	}
	built := func(st *testenv.Stack, format string) string {
		return st.Text(`SELECT coalesce(max(b.built_at)::text, '') FROM `+format+`_builds b JOIN repositories r ON r.id = b.repo_id WHERE r.key = $1`, format+"-all")
	}
	r := start("before")
	index := func(st *testenv.Stack, kind string) testenv.Answer {
		format := strings.TrimSuffix(kind, "-index")
		return st.Do(r, http.MethodGet, "/api/"+format+"/it/"+format+"-all/"+storedBuilds[kind].index, tok, nil)
	}
	for kind, b := range storedBuilds {
		method, path, body := b.publish(strings.TrimSuffix(kind, "-index") + "-local")
		if a := st.Do(r, method, path, tok, body, "Content-Type", "application/octet-stream"); a.Status/100 != 2 {
			t.Fatalf("publish %s: %d %s", path, a.Status, a.Body)
		}
		testenv.WaitFor(t, "the first build of "+kind, 20*time.Second, func() bool {
			a := index(st, kind)
			return a.Status == http.StatusOK && strings.Contains(string(a.Body), "acme-a")
		})
	}
	if err := r.Stop(); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(testenv.QuaderBinary(t), "admin", "post-restore", "--skip-revocation-journal", "--restored-to", time.Now().Format(time.RFC3339)) //nolint:gosec // G204: the binary of this tree
	cmd.Env = testenv.ChildEnv(append(st.Environ(), "QUADER_POD_NAME=post-restore")...)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("quader admin post-restore: %v\n%s", err, out)
	}
	r = start("restored")
	for kind := range storedBuilds {
		t.Run(kind, func(t *testing.T) {
			st := st.For(t)
			format := strings.TrimSuffix(kind, "-index")
			// Older than the least time between two builds, so that the next one is due at once.
			st.Exec(`UPDATE ` + format + `_builds SET built_at = built_at - interval '1 hour'`)
			before := built(st, format)
			if a := index(st, kind); a.Status != http.StatusOK || !strings.Contains(string(a.Body), "acme-a") {
				t.Fatalf("the first request after the restore: %d %.300s, want the build of before", a.Status, a.Body)
			}
			testenv.WaitFor(t, "the build after the restore", 20*time.Second, func() bool { return built(st, format) != before })
			if a := index(st, kind); a.Status != http.StatusOK || !strings.Contains(string(a.Body), "acme-a") {
				t.Errorf("the index of the build after the restore: %d %.300s", a.Status, a.Body)
			}
		})
	}
}
