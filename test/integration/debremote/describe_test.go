//go:build integration

package debremote

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/bastionmain/catalogue"
	debdata "github.com/guided-traffic/quader/internal/formatdata/deb"
	"github.com/guided-traffic/quader/internal/meta/postgres"
	"github.com/guided-traffic/quader/test/debstub/debgen"
	"github.com/guided-traffic/quader/test/integration/testenv"
)

// TestR_DEB_037_ACachedPackageFileIsDescribedByItsControlParagraph: a package file a remote repository cached has the row of its
// control paragraph a local one has (R-DEB-037), so the package API answers its description, its control fields and the suite and
// component of the index that listed it; the same reading tells the maintainer scripts of the cached file (R-DEB-3980); the removal of the
// cached file takes the row with it.
func TestR_DEB_037_ACachedPackageFileIsDescribedByItsControlParagraph(t *testing.T) {
	e := newEnvWith(t, envOptions{scripts: map[string][]debgen.Script{"quader-hello": {{Name: "postinst", Text: "#!/bin/sh\nldconfig\n"}}}})
	repo := e.fresh(true)
	e.fetchIndexes(repo)
	eventually(t, 10*time.Second, "the rows", func() bool { return e.liveRows(e.repoID(repo), "") > 0 })
	path := e.st.Text(`SELECT path FROM deb_remote_entries WHERE repo_id = $1 AND package = 'quader-hello' AND architecture = 'amd64'`, e.repoID(repo))
	if path == "" {
		t.Fatal("the stable index lists no quader-hello for amd64")
	}
	// The management API's requests go to a replica of the role api, which serves no package protocol and builds no format host
	// (R-ARCH-001, Q-ARCH-1070).
	apiRep := e.st.Start(t, testenv.ReplicaOptions{Name: "api-a", Role: "api"})
	if a := e.get(repo, path); a.Status != http.StatusOK {
		t.Fatalf("the package file: %d", a.Status)
	}
	a := e.st.Do(apiRep, "GET", "/api/v1/packages?format=deb&repository="+url.QueryEscape(project+"/"+repo), e.admin, nil)
	items, _ := a.JSON(t)["items"].([]any)
	if len(items) != 1 {
		t.Fatalf("the remote lists %v", items)
	}
	pkg, _ := items[0].(map[string]any)
	id, _ := pkg["id"].(string)
	version, _ := pkg["latestVersion"].(string)
	var md map[string]any
	eventually(t, 30*time.Second, "the control paragraph", func() bool {
		a := e.st.Do(apiRep, "GET", "/api/v1/packages/"+id+"/versions/"+url.PathEscape(version), e.admin, nil)
		if a.Status != http.StatusOK {
			t.Fatalf("the version: %d %s", a.Status, a.Body)
		}
		md, _ = a.JSON(t)["metadata"].(map[string]any)
		return md["maintainer"] != nil
	})
	local := e.st.CopiedOut(e.r, e.admin, "deb", repo, "quader-hello", version)
	// The package's description is its newest version's: the first line of the cached file's Description.
	if p := e.st.Do(apiRep, "GET", "/api/v1/packages/"+id, e.admin, nil).JSON(t); p["description"] != "prints a fixed line" {
		t.Errorf("description %v, want the paragraph's first line", p["description"])
	}
	if md["maintainer"] != "quader test archive <debstub@quader.invalid>" {
		t.Errorf("metadata.maintainer %v", md["maintainer"])
	}
	// The relations are sent parsed (R-DEB-038).
	if rel, _ := md["relations"].(map[string]any); !strings.Contains(jsonText(t, rel["depends"]), `{"name":"libquader1","op":">=","version":"1.2"}`) {
		t.Errorf("metadata.relations %v", md["relations"])
	}
	// The job wrote who depends on what (api-and-ui.md R-API-086): the cached package uses libquader1, on the replica of the role api.
	if a := e.st.Do(apiRep, "GET", "/api/v1/packages?format=deb&dependsOn=libquader1", e.admin, nil); a.Status != http.StatusOK ||
		!strings.Contains(string(a.Body), `"name":"quader-hello"`) {
		t.Errorf("the users of libquader1: %d %s", a.Status, a.Body)
	}
	// The job that wrote the row queued the reading of the cached file's data archive (R-DEB-039): the file list answers.
	eventually(t, 30*time.Second, "the data archive read", func() bool {
		a := e.st.Do(apiRep, "GET", "/api/v1/packages/"+id+"/versions/"+url.PathEscape(version)+"/contents", e.admin, nil)
		return a.Status == http.StatusOK && strings.Contains(string(a.Body), `"path":"/usr/bin/quader-hello"`)
	})
	// The same job read its scripts, in the same transaction (R-DEB-3980).
	if a := e.st.Do(apiRep, "GET", "/api/v1/packages/"+id+"/versions/"+url.PathEscape(version)+"/scripts", e.admin, nil).JSON(t); a["state"] != "read" ||
		jsonText(t, a["items"]) != `[{"bidi":0,"controls":0,"interpreter":"","kind":"text","lines":2,"name":"postinst","size":19,"text":"#!/bin/sh\nldconfig\n"}]` {
		t.Errorf("the scripts of the cached file: %s", jsonText(t, a))
	}
	if v := e.st.Do(apiRep, "GET", "/api/v1/packages/"+id+"/versions/"+url.PathEscape(version), e.admin, nil).JSON(t); jsonText(t, v["metadata"].(map[string]any)["maintainerScripts"]) != `["postinst"]` ||
		jsonText(t, v["runs"]) != `[{"kind":"maintainer-scripts","names":["postinst"]}]` {
		t.Errorf("the version's scripts: %v, what it runs: %v", v["metadata"], v["runs"])
	}
	// The version names the release its suite is the codename of, from the data the source eol stored (Q-VULN-16610).
	e.st.Exec(`INSERT INTO runtime_eol_line (product, line, release_date, eol_from, latest, codename) VALUES
		('debian', '11', '2021-08-14', '2026-08-31', '11.11', 'Stable')`)
	if v := e.st.Do(apiRep, "GET", "/api/v1/packages/"+id+"/versions/"+url.PathEscape(version), e.admin, nil).JSON(t); jsonText(t, v["distributionReleases"]) !=
		`[{"declared":"stable","name":"Debian 11","product":"debian","since":"2026-08-31","state":"end_of_life"}]` {
		t.Errorf("the releases of the version's suites: %s", jsonText(t, v["distributionReleases"]))
	}
	// A release that ends changes the version's document with no other write, so the Bastion's catalogue renders the package again (R-BAS-105).
	db, err := postgres.Open(context.Background(), e.st.DatabaseConfig(), "debremote", "worker", testenv.Quiet())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(db.Close)
	catalogued := func() string {
		t.Helper()
		facts, err := catalogue.NewDB(db).PackageFacts(context.Background())
		if err != nil {
			t.Fatal(err)
		}
		return facts[catalogue.PackageKey{Format: "deb", Name: "quader-hello"}].Content
	}
	e.st.Exec(`INSERT INTO vuln_source_state (source, ecosystem, state, ended_digest) VALUES ('eol', '', 'complete', '\x01')
		ON CONFLICT (source, ecosystem) DO UPDATE SET ended_digest = EXCLUDED.ended_digest`)
	unended := catalogued()
	e.st.Exec(`UPDATE vuln_source_state SET ended_digest = '\x02' WHERE source = 'eol' AND ecosystem = ''`)
	if ended := catalogued(); unended == "" || ended == unended {
		t.Errorf("the catalogue's fingerprint of the package %q, after a release ended %q", unended, ended)
	}
	if arch, _ := md["architectures"].([]any); len(arch) != 1 || arch[0] != "amd64" {
		t.Errorf("architectures %v, want [amd64]", md["architectures"])
	}
	if c, _ := md["coordinates"].([]any); len(c) != 1 || c[0] != "stable/main" {
		t.Errorf("coordinates %v, want [stable/main]: the index that listed the file", md["coordinates"])
	}

	// A file whose job failed after its attempts has no row: the task describe, which an operator runs (and a worker queues when it
	// starts), describes it from the stored file without a request to the upstream; a second run finds nothing left of the package and
	// queues nothing for it. The task walks every repository of the database, so the test counts the jobs of this package by their
	// keys, not the run's total.
	describeKey, contentsKey := debdata.DescribeKey(e.repoID(repo), "quader-hello"), debdata.ContentsKey(e.repoID(repo), "quader-hello")
	jobsOf := func(key string) int64 { return e.st.Number(`SELECT count(*) FROM job WHERE dedup_key = $1`, key) }
	revision := func() int64 {
		return e.st.Number(`SELECT rev_seq FROM packages WHERE repo_id = $1 AND name = 'quader-hello'`, e.repoID(repo))
	}
	undescribed := revision()
	// Deleting the row deletes what the data archive's reader kept of the file with it (deb_contents references deb_binaries).
	e.st.Exec(`DELETE FROM deb_binaries WHERE repo_id = $1`, e.repoID(repo))
	upstream := e.stub.Counts().Total()
	described := jobsOf(describeKey)
	// The run queues the package's description, unless a run the scheduler queued (on a new database its latest due slot) queued it
	// already: either way a job of the package's key follows the delete.
	runTask(t, e, "describe")
	if jobsOf(describeKey) == described {
		t.Error("the first run queued no description of the package whose row was deleted")
	}
	eventually(t, 30*time.Second, "the row of the file described again", func() bool { return e.rows("deb_binaries", repo) == 1 })
	// The description queues the reading of the data archive after it wrote the row, in a transaction of its own; until that job has
	// read the file the package is still left to read, and a run meanwhile queues the read again (one job may wait while another runs).
	eventually(t, 30*time.Second, "the read of the data archive", func() bool {
		return e.st.Number(`SELECT count(*) FROM deb_contents c JOIN deb_binaries b ON b.item_id = c.item_id WHERE b.repo_id = $1`, e.repoID(repo)) == 1 &&
			e.st.Number(`SELECT count(*) FROM job WHERE dedup_key IN ($1, $2) AND state IN ('queued', 'running')`, describeKey, contentsKey) == 0
	})
	// The row raised the package's revision, so that the Bastions' catalogue renders it with its description (bastion.md R-BAS-105).
	if rev := revision(); rev != undescribed+1 {
		t.Errorf("the package's revision is %d after its file is described, want %d", rev, undescribed+1)
	}
	before := jobsOf(describeKey) + jobsOf(contentsKey)
	if res := runTask(t, e, "describe"); !strings.Contains(res, `"state": "done"`) {
		t.Errorf("the second run's result %s, want done", res)
	}
	if after := jobsOf(describeKey) + jobsOf(contentsKey); after != before {
		t.Errorf("the second run queued %d job(s) for the described package", after-before)
	}
	if after := e.stub.Counts().Total(); after != upstream {
		t.Errorf("the description of the cached file made %d requests to the upstream", after-upstream)
	}

	second := e.secondFile(apiRep, repo, local, path, id, version)

	// The removal of a cached file takes its row, and no other file's.
	for i, p := range []string{path, second} {
		if a := e.st.Do(apiRep, "DELETE", "/api/v1/projects/"+project+"/repositories/"+repo+"/items?path="+url.QueryEscape(p), e.admin, nil); a.Status >= 300 {
			t.Fatalf("delete the cached file %s: %d %s", p, a.Status, a.Body)
		}
		eventually(t, 20*time.Second, "the row to go", func() bool { return e.rows("deb_binaries", repo) == int64(1-i) })
	}
}

// secondFile gives the remote a second file of the version and its architecture, as an upstream with a pool for each suite has, and
// returns its path: each file has its row, the task describe finds none left, the screens name the architecture once, and a copy to
// the repository local, which holds the first file, adds the suite of the second.
func (e *denv) secondFile(apiRep *testenv.Replica, repo, local, path, id, version string) string {
	t := e.t
	t.Helper()
	second := "pool/testing/" + path[strings.LastIndexByte(path, '/')+1:]
	e.st.Exec(`INSERT INTO items (repo_id, path, parent_path, kind, blob_sha256, size, version_id)
		SELECT repo_id, $2, 'pool/testing', 'file', blob_sha256, size, version_id FROM items WHERE repo_id = $1 AND path = $3 AND trashed_at IS NULL`,
		e.repoID(repo), second, path)
	e.st.Exec(`INSERT INTO deb_remote_coordinates (item_id, repo_id, suite, component)
		SELECT id, repo_id, 'testing', 'main' FROM items WHERE repo_id = $1 AND path = $2`, e.repoID(repo), second)
	jobs := func(states string) int64 {
		return e.st.Number(`SELECT count(*) FROM job WHERE dedup_key IN ($1, $2) AND state::text ~ $3`,
			debdata.DescribeKey(e.repoID(repo), "quader-hello"), debdata.ContentsKey(e.repoID(repo), "quader-hello"), states)
	}
	runTask(t, e, "describe")
	eventually(t, 30*time.Second, "a row and the contents of each of the two files", func() bool {
		return e.rows("deb_binaries", repo) == 2 && jobs("queued|running") == 0 &&
			e.st.Number(`SELECT count(*) FROM deb_contents c JOIN deb_binaries b ON b.item_id = c.item_id WHERE b.repo_id = $1`, e.repoID(repo)) == 2
	})
	before := jobs("")
	runTask(t, e, "describe")
	if after := jobs(""); after != before {
		t.Errorf("the task queued %d job(s) for a package whose two files are described", after-before)
	}
	for _, doc := range []string{"", "/contents"} {
		v := e.st.Do(apiRep, "GET", "/api/v1/packages/"+id+"/versions/"+url.PathEscape(version)+doc, e.admin, nil).JSON(t)
		if md, ok := v["metadata"].(map[string]any); ok {
			v = md
		}
		if got := jsonText(t, v["architectures"]); got != `["amd64"]` {
			t.Errorf("the architectures of the version%s: %s, want amd64 once", doc, got)
		}
	}
	if a := e.st.Do(e.r, "POST", "/api/v1/projects/"+project+"/repositories/"+repo+"/packages/quader-hello/versions/"+url.PathEscape(version)+"/copy", e.admin,
		map[string]any{"target": project + "/" + local, "dryRun": false}); a.Status != http.StatusOK || strings.Contains(string(a.Body), `"level":"error"`) {
		t.Errorf("the copy of the version with two files: %d %s", a.Status, a.Body)
	}
	if got := e.st.Text(`SELECT string_agg(c.suite || '/' || c.component, ' ' ORDER BY c.suite) FROM deb_coordinates c JOIN repositories r ON r.id = c.repo_id
		WHERE r.key = $1`, local); got != "stable/main testing/main" {
		t.Errorf("the copy is listed in %q, want the suites of both files", got)
	}
	return second
}

// runTask runs a maintenance task as an operator does and returns the result of its job once it succeeded.
func runTask(t *testing.T, e *denv, task string) string {
	t.Helper()
	// A run the scheduler queued (on a new database its latest due slot) ends first: a task runs once at a time.
	eventually(t, 60*time.Second, "the task to be idle", func() bool {
		return e.st.Number(`SELECT count(*) FROM job WHERE kind = $1 AND state IN ('queued', 'running')`, task) == 0
	})
	before := e.st.Number(`SELECT count(*) FROM job WHERE kind = $1`, task)
	if a := e.st.Do(e.r, http.MethodPost, "/api/v1/system/tasks/"+task+"/run", e.admin, nil); a.Status != http.StatusAccepted {
		t.Fatalf("run %s: %d %s", task, a.Status, a.Body)
	}
	eventually(t, 60*time.Second, "the run of "+task, func() bool {
		return e.st.Number(`SELECT count(*) FROM job WHERE kind = $1`, task) > before &&
			e.st.Number(`SELECT count(*) FROM job WHERE kind = $1 AND state IN ('queued', 'running')`, task) == 0
	})
	if s := e.st.Text(`SELECT state::text FROM job WHERE kind = $1 ORDER BY created_at DESC LIMIT 1`, task); s != "succeeded" {
		t.Fatalf("the run of %s ended %s: %s", task, s, e.st.Text(`SELECT COALESCE(error::text, '') FROM job WHERE kind = $1 ORDER BY created_at DESC LIMIT 1`, task))
	}
	return e.st.Text(`SELECT COALESCE(result::text, '') FROM job WHERE kind = $1 ORDER BY created_at DESC LIMIT 1`, task)
}

// jsonText is v as JSON without the escaping of HTML characters.
func jsonText(t *testing.T, v any) string {
	t.Helper()
	var b strings.Builder
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(v); err != nil {
		t.Fatal(err)
	}
	return strings.TrimSpace(b.String())
}
