//go:build integration

package cranremote

import (
	"context"
	"encoding/json"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/auth/scope"
	"github.com/guided-traffic/quader/internal/config"
	crandata "github.com/guided-traffic/quader/internal/formatdata/cran"
	"github.com/guided-traffic/quader/internal/formats/cran/crantest"
	"github.com/guided-traffic/quader/internal/jobs"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres"
	"github.com/guided-traffic/quader/internal/mirror"
	"github.com/guided-traffic/quader/test/cranstub"
	"github.com/guided-traffic/quader/test/integration/testenv"
	"github.com/guided-traffic/quader/test/stubkit"
)

// The cases of R-CRAN-019 that only the stack shows, run in the installation of TestR_CRAN_015_… (remote_test.go) after the remote's own:
// a mirror pass of the name its include names; the shadowing check of a local's first upload of a name a remote's index lists, with the
// remote's index filled by the job cran-remote-index, and of one only a stored list of built packages has; the connection test's stages index and file over a root that serves its files from a
// second host, and over a root whose file differs from its entry; and a remote that fetches a file a redirect serves from that second
// host without an extra host; a local's first upload beside an offline remote that stores no index, which passes without a request to
// its upstream. The repositories are written before the replica starts (catalogueRepos). The hints, the stages' verdicts, the names and
// the plan's reading are the unit tests' (internal/formats/cran). Packages of 300 to 700 bytes; seven requests to the stub for the
// mirror, four for the shadowing check, three per connection test, none for the offline remote.

// The stub's roots of these cases.
const (
	rootMirrored = "mirrored" // the mirror's upstream
	rootShadow   = "shadow"   // the remote member of the virtual
	rootFiles    = "files"    // files served from cranstub.FileHost, entries named by SHA256, as an R-universe
	rootTampered = "tampered" // a file whose bytes differ from its entry
	rootOffline  = "offline"  // the upstream of the offline remote member, never asked
)

// builtOnly is a package rootShadow lists among its built packages alone.
var builtOnly = crantest.Windows("acmebuilt", "1.0.0", "4.6.1")

// catalogueRepos writes the repositories of these cases as rows, since the replica starts after them: a mirror of acmehello alone, whose
// first pass the test starts; a local beside a remote of the stub in a virtual repository, its members written into virtual_members (the
// shadowing check reads the stored members alone, R-REPO-048); a remote of the root whose files come from the second host, with no extra
// host; and a second local beside an offline remote of the stub in a virtual repository of their own. It returns the token of a user who
// may upload to the two locals and holds no manage.
func catalogueRepos(e *tenv) (uploader string) {
	e.t.Helper()
	e.stub.SetRoot(rootMirrored, cranstub.Options{}, cranstub.Root{Current: []crantest.Spec{hello11, tool}})
	e.stub.SetRoot(rootShadow, cranstub.Options{}, cranstub.Root{Current: []crantest.Spec{tool}, Binaries: []crantest.Spec{builtOnly}})
	e.stub.SetRoot(rootFiles, cranstub.Options{NoGz: true, SHA256: true, FileHost: true}, cranstub.Root{Current: []crantest.Spec{hello11}})
	e.stub.SetRoot(rootTampered, cranstub.Options{Tampered: []string{crantest.SourceFile(tamper)}}, cranstub.Root{Current: []crantest.Spec{tamper}})
	e.repo("cran-mirror", rootMirrored)
	e.st.Exec(`UPDATE repositories SET config = jsonb_set(jsonb_set(config, '{remote,mode}', '"mirror"'), '{remote,mirror}',
		jsonb_build_object('concurrency', 1, 'include', jsonb_build_array('acmehello'))) WHERE key = $1`, "cran-mirror")
	e.st.Exec(`INSERT INTO mirror_state (repo_id, next_pass_at) SELECT id, now() + interval '1 hour' FROM repositories WHERE key = $1`, "cran-mirror")
	e.st.Repository("cran-local", "local", "cran", "")
	e.repo("cran-shadow", rootShadow)
	e.st.Repository("cran-v", "virtual", "cran", "")
	for i, m := range []string{"cran-local", "cran-shadow"} {
		e.st.Exec(`INSERT INTO virtual_members (virtual_id, position, member_id)
			SELECT v.id, $2, m.id FROM repositories v, repositories m WHERE v.key = $1 AND m.key = $3`, "cran-v", i, m)
	}
	e.repo("cran-files", rootFiles)
	e.stub.SetRoot(rootOffline, cranstub.Options{}, cranstub.Root{Current: []crantest.Spec{tool}})
	e.st.Repository("cran-local-off", "local", "cran", "")
	e.repo("cran-offline", rootOffline)
	e.st.Exec(`UPDATE repositories SET config = jsonb_set(config, '{remote,availability,mode}', '"offline"') WHERE key = $1`, "cran-offline")
	e.st.Repository("cran-v-off", "virtual", "cran", "")
	for i, m := range []string{"cran-local-off", "cran-offline"} {
		e.st.Exec(`INSERT INTO virtual_members (virtual_id, position, member_id)
			SELECT v.id, $2, m.id FROM repositories v, repositories m WHERE v.key = $1 AND m.key = $3`, "cran-v-off", i, m)
	}
	bob := e.st.User("bob")
	e.st.Policy("bob-uploads", []string{"read", "deploy"}, []string{"cran-local", "cran-local-off"}, bob)
	return e.st.Token(bob, scope.Default())
}

// stage is a stage of a connection test's result.
type stage struct {
	Name   string `json:"name"`
	State  string `json:"state"`
	Reason string `json:"reason"`
	Facts  []struct {
		Name  string `json:"name"`
		Value string `json:"value"`
	} `json:"facts"`
	Exchange *struct {
		URL    string `json:"url"`
		Status int    `json:"status"`
	} `json:"exchange"`
}

// fact is the value of a fact of the stage, "" without it.
func (s stage) fact(name string) string {
	for _, f := range s.Facts {
		if f.Name == name {
			return f.Value
		}
	}
	return ""
}

// connectionTest runs the unsaved connection test of a remote of a root and returns its stages by name, read from the event done of
// its stream, which carries the whole result (R-UI-288).
func (e *tenv) connectionTest(root string) map[string]stage {
	e.t.Helper()
	b, err := json.Marshal(map[string]any{"format": "cran", "remote": map[string]any{"url": e.run.URL(root)}})
	if err != nil {
		e.t.Fatal(err)
	}
	a := e.st.Do(e.r, http.MethodPost, "/api/v1/projects/"+project+"/upstream-tests", e.admin, b, "Content-Type", "application/json")
	_, done, ok := strings.Cut(string(a.Body), "event: done\ndata: ")
	var res struct{ Stages []stage }
	if a.Status != http.StatusOK || !ok || json.Unmarshal([]byte(strings.SplitN(done, "\n", 2)[0]), &res) != nil {
		e.t.Fatalf("the connection test of %s: %d %s", root, a.Status, snippet(a.Body))
	}
	out := map[string]stage{}
	for _, s := range res.Stages {
		out[s.Name] = s
	}
	return out
}

// storedLists are the paths of the package lists a remote stores, as the data port hands them to the shadowing check.
func (e *tenv) storedLists(repoID int64) ([]string, error) {
	loaded, err := config.Load(config.Options{Environ: e.st.Environ(), Command: config.CommandAdmin})
	if err != nil {
		return nil, err
	}
	db, err := postgres.Open(e.t.Context(), loaded.Config.Database, "cran-lists", meta.RoleWeb, testenv.Quiet())
	if err != nil {
		return nil, err
	}
	defer db.Close()
	st, err := crandata.New(crandata.Options{DB: db})
	if err != nil {
		return nil, err
	}
	lists, err := st.RemoteIndexes(e.t.Context(), repoID)
	var out []string
	for _, d := range lists {
		if d.Lost {
			d.Path += " lost"
		}
		out = append(out, d.Path)
	}
	return out, err
}

// catalogueCases are the subtests of R-CRAN-019 over the repositories of catalogueRepos.
func catalogueCases(t *testing.T, e *tenv, uploader string) {
	t.Run("R-CRAN-019 a mirror pass stores the source package of the name its include names and asks for no other name", func(t *testing.T) {
		e := e.at(t)
		id := e.repoID("cran-mirror")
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
		if n := e.stored("cran-mirror", src+"/"+crantest.SourceFile(hello11)); n != 1 {
			t.Errorf("%d items of %s, want it stored", n, crantest.SourceFile(hello11))
		}
		if n := e.stub.Counts().Sum(func(en stubkit.Entry) bool {
			return strings.HasPrefix(en.Path, "/"+rootMirrored+"/") && en.Kind == cranstub.KindFile && !strings.Contains(en.Path, "/acmehello_")
		}); n != 0 {
			t.Errorf("the pass fetched %d files of another name", n)
		}
	})

	t.Run("R-CRAN-019 R-REPO-048 a first upload of a name a member's index lists is refused", func(t *testing.T) {
		e := e.at(t)
		up := func(s crantest.Spec) testenv.Answer {
			return e.st.Do(e.r, http.MethodPut, "/api/cran/"+project+"/cran-local/"+src+"/"+crantest.SourceFile(s), uploader, crantest.Build(s))
		}
		if a := e.get("cran-shadow", cranstub.Binaries+"/PACKAGES"); a.Status != http.StatusOK {
			t.Fatalf("the remote's list of built packages: %d %s", a.Status, snippet(a.Body))
		}
		if a := up(crantest.Source(builtOnly.Name, "0.1.0")); a.Status != http.StatusForbidden || !strings.Contains(string(a.Body), "shadows_remote_package") {
			t.Errorf("a first upload of a name only the stored list of built packages has: %d %s, want 403 shadows_remote_package", a.Status, snippet(a.Body))
		}
		if n := e.requests(cranstub.KindIndex, "/"+rootShadow+"/"+src+"/PACKAGES.gz"); n != 0 {
			t.Errorf("the remote's source index was asked %d times for a name a stored list has, want never", n)
		}
		if a := up(crantest.Source(tool.Name, "0.1.0")); a.Status != http.StatusForbidden || !strings.Contains(string(a.Body), "shadows_remote_package") {
			t.Errorf("a first upload of a name the remote's index lists: %d %s, want 403 shadows_remote_package", a.Status, snippet(a.Body))
		}
		if n := e.requests(cranstub.KindIndex, "/"+rootShadow+"/"+src+"/PACKAGES.gz"); n != 1 {
			t.Errorf("the job cran-remote-index asked the remote's index %d times, want once", n)
		}
		if a := up(crantest.Source("acmeown", "0.1.0")); a.Status != http.StatusCreated {
			t.Errorf("a first upload of a name no remote lists: %d %s, want 201", a.Status, snippet(a.Body))
		}
		// A list whose bytes the object store has lost is stored again by the job, which asks its directory alone.
		id := e.repoID("cran-shadow")
		const status = `SELECT content_status FROM blobs b JOIN remote_cache_entries e ON e.blob_sha256 = b.sha256 WHERE e.repo_id = $1 AND e.path = $2`
		lose := func(path string) {
			e.st.Exec(`UPDATE blobs SET content_status = 'missing' WHERE sha256 = (SELECT blob_sha256 FROM remote_cache_entries WHERE repo_id = $1 AND path = $2)`, id, path)
		}
		list := cranstub.Binaries + "/PACKAGES.gz"
		lose(list)
		if got, err := e.storedLists(id); err != nil || !slices.Equal(got, []string{src + "/PACKAGES.gz", list + " lost"}) {
			t.Errorf("the lists the remote stores: %v, %v, want the list of built packages lost", got, err)
		}
		source, built := e.requests(cranstub.KindIndex, "/"+rootShadow+"/"+src+"/PACKAGES.gz"), e.requests(cranstub.KindIndex, "/"+rootShadow+"/"+list)
		if _, err := e.r.App.Queue().EnqueueNow(t.Context(), jobs.EnqueueSpec{
			Kind: crandata.IndexFillJobKind, Args: crandata.IndexFillArgs{RepoID: id}, DedupKey: crandata.IndexFillKey(id),
		}); err != nil {
			t.Fatal(err)
		}
		testenv.WaitFor(t, "the lost list to be stored again", 30*time.Second, func() bool { return e.st.Text(status, id, list) == "ok" })
		if s, b := e.requests(cranstub.KindIndex, "/"+rootShadow+"/"+src+"/PACKAGES.gz"), e.requests(cranstub.KindIndex, "/"+rootShadow+"/"+list); s != source || b != built+1 {
			t.Errorf("the job asked for the source list %d times and for the lost one %d times, want never and once", s-source, b-built)
		}
		// The lists the check reads: the source list first, and a directory's PACKAGES.gz before its PACKAGES, which stands alone where
		// there is no other. Two rows are written beside the two the remote stored.
		for to, from := range map[string]string{src + "/PACKAGES": src + "/PACKAGES.gz", "bin/windows/contrib/4.5/PACKAGES": cranstub.Binaries + "/PACKAGES.gz"} {
			e.st.Exec(`INSERT INTO remote_cache_entries (repo_id, path, kind, blob_sha256, upstream_url, fetched_at, validated_at, expires_at, last_used_at)
				SELECT repo_id, $2, kind, blob_sha256, upstream_url, fetched_at, validated_at, expires_at, last_used_at
				  FROM remote_cache_entries WHERE repo_id = $1 AND path = $3`, id, to, from)
		}
		got, err := e.storedLists(id)
		if want := []string{src + "/PACKAGES.gz", "bin/windows/contrib/4.5/PACKAGES", cranstub.Binaries + "/PACKAGES.gz"}; err != nil || !slices.Equal(got, want) {
			t.Errorf("the lists the remote stores: %v, %v, want %v", got, err, want)
		}
		// One the upstream deleted as well is left out, and its directory's other file takes its place.
		lose(src + "/PACKAGES.gz")
		e.st.Exec(`UPDATE remote_cache_entries SET upstream_gone_at = now() WHERE repo_id = $1 AND path = $2`, id, src+"/PACKAGES.gz")
		e.st.Exec(`UPDATE remote_cache_entries SET blob_sha256 = (SELECT blob_sha256 FROM remote_cache_entries WHERE repo_id = $1 AND path = $3)
			WHERE repo_id = $1 AND path = $2`, id, src+"/PACKAGES", list)
		if got, err := e.storedLists(id); err != nil || len(got) != 3 || got[0] != src+"/PACKAGES" {
			t.Errorf("the lists the remote stores: %v, %v, want PACKAGES in the place of the lost and deleted PACKAGES.gz", got, err)
		}
	})

	t.Run("R-CRAN-019 R-REPO-048 a first upload beside an offline remote that stores no index passes", func(t *testing.T) {
		e := e.at(t)
		s := crantest.Source(tool.Name, "0.1.0")
		a := e.st.Do(e.r, http.MethodPut, "/api/cran/"+project+"/cran-local-off/"+src+"/"+crantest.SourceFile(s), uploader, crantest.Build(s))
		if a.Status != http.StatusCreated {
			t.Errorf("a deployer's first upload beside the offline remote: %d %s, want 201", a.Status, snippet(a.Body))
		}
		if n := e.stub.Counts().Sum(func(en stubkit.Entry) bool { return strings.HasPrefix(en.Path, "/"+rootOffline+"/") }); n != 0 {
			t.Errorf("the offline remote's upstream was asked %d times, want never", n)
		}
		if n := e.st.Number(`SELECT count(*) FROM job WHERE kind = 'cran-remote-index' AND dedup_key = $1`,
			"cran-remote-index:"+strconv.FormatInt(e.repoID("cran-offline"), 10)); n != 0 {
			t.Errorf("%d fills of the offline remote's index queued, want none", n)
		}
	})

	t.Run("R-CRAN-019 the connection test counts the index and holds one file to its sum, served from a second host", func(t *testing.T) {
		e := e.at(t)
		got := e.connectionTest(rootFiles)
		if s := got["format"]; s.State != "passed" || s.fact("probePath") != src+"/PACKAGES" {
			t.Errorf("the stage format: %+v, want it passed on PACKAGES after the 404 of PACKAGES.gz", s)
		}
		if s := got["index"]; s.State != "passed" || s.fact("packages") != "1" || s.fact("firstPackage") != hello11.Name+" "+hello11.Version {
			t.Errorf("the stage index: %+v, want one package, acmehello 1.1.0", s)
		}
		if s := got["file"]; s.State != "passed" || s.fact("checkedAgainst") != "SHA256" || s.fact("fileHost") != cranstub.FileHost {
			t.Errorf("the stage file: %+v, want it passed against SHA256 from %s", s, cranstub.FileHost)
		}
		got = e.connectionTest(rootTampered)
		if s := got["file"]; s.State != "failed" || s.Reason != "cran_file_mismatch" || s.fact("checkedAgainst") != "MD5sum" || s.Exchange == nil ||
			!strings.HasSuffix(s.Exchange.URL, "/"+crantest.SourceFile(tamper)) {
			t.Errorf("the stage file of a tampered file: %+v, want it failed with cran_file_mismatch and the file's request", s)
		}
	})

	t.Run("R-CRAN-019 a remote fetches a file a redirect serves from another host without an extra host", func(t *testing.T) {
		e := e.at(t)
		if a := e.get("cran-files", src+"/"+crantest.SourceFile(hello11)); a.Status != http.StatusOK || string(a.Body) != string(crantest.Build(hello11)) {
			t.Fatalf("the file: %d %s", a.Status, snippet(a.Body))
		}
		if n := e.stub.Counts().Sum(func(en stubkit.Entry) bool {
			return stubkit.HostName(en.Host) == cranstub.FileHost && en.Kind == cranstub.KindFile && strings.HasPrefix(en.Path, "/"+rootFiles+"/")
		}); n < 1 {
			t.Errorf("the second host was asked %d times for the file, want it asked", n)
		}
		if n := e.stored("cran-files", src+"/"+crantest.SourceFile(hello11)); n != 1 {
			t.Errorf("%d items of the file, want it stored once", n)
		}
	})
}
