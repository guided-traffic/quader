//go:build integration

package nuget

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"fmt"
	"testing"
	"time"

	"github.com/guided-traffic/quader/test/integration/testenv"
)

const (
	portablePDB = "BSJB\x01\x00\x01\x00portable-pdb-body"
	windowsPDB  = "Microsoft C/C++ MSF 7.00\r\n\x1aDS\x00\x00\x00windows-pdb-body"
)

// snupkg builds a symbol package of a version: the .nuspec with the SymbolsPackage type and the
// entries. The body makes two builds of one version differ.
func snupkg(t testing.TB, id, version, body string, entries map[string]string) []byte {
	t.Helper()
	nuspec := fmt.Sprintf(`<?xml version="1.0" encoding="utf-8"?>
<package xmlns="http://schemas.microsoft.com/packaging/2013/05/nuspec.xsd"><metadata><id>%s</id><version>%s</version><authors>Acme</authors><description>Symbols</description><packageTypes><packageType name="SymbolsPackage"/></packageTypes></metadata></package>`,
		id, version)
	all := map[string]string{id + ".nuspec": nuspec}
	if entries == nil {
		entries = map[string]string{"lib/net8.0/" + id + ".pdb": portablePDB + body}
	}
	for k, v := range entries {
		all[k] = v
	}
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for name, content := range all {
		w, err := zw.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		_, _ = w.Write([]byte(content))
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

// pushSymbols sends PUT v3/symbolpackage.
func (e *wenv) pushSymbols(r *testenv.Replica, repo, token string, pkg []byte) testenv.Answer {
	e.t.Helper()
	body, ct := form(e.t, pkg)
	return e.st.Do(r, "PUT", "/api/nuget/it/"+repo+"/v3/symbolpackage", token, body, "Content-Type", ct)
}

func (e *wenv) symbolPackages(repo string) int64 {
	e.t.Helper()
	return e.st.Number(`SELECT count(*) FROM nuget_symbol_package sp JOIN package_versions pv ON pv.id = sp.version_id
		JOIN packages p ON p.id = pv.package_id JOIN repositories r ON r.id = p.repo_id WHERE r.key = $1`, repo)
}

// symbolState is what the version's page reads of its symbol package (R-NUGET-038), as JSON with its members in order; "null" without one.
func (e *wenv) symbolState(m *testenv.Replica, name, version string) string {
	e.t.Helper()
	id, _ := e.st.Do(m, "GET", "/api/v1/packages/lookup?format=nuget&name="+name, e.tokReader, nil).JSON(e.t)["id"].(string)
	md, _ := e.st.Do(m, "GET", "/api/v1/packages/"+id+"/versions/"+version, e.tokReader, nil).JSON(e.t)["metadata"].(map[string]any)
	b, err := json.Marshal(md["symbols"])
	if err != nil {
		e.t.Fatal(err)
	}
	return string(b)
}

func (e *wenv) indexJobs(state string) int64 {
	e.t.Helper()
	return e.st.Number(`SELECT count(*) FROM job WHERE kind = 'nuget-symbol-index' AND ($1 = '' OR state::text = $1)`, state)
}

// TestR_NUGET_020_ASymbolPushIsStoredLinkedAndQueuedForIndexing: after the package, the symbol
// package answers 201 and is stored byte for byte on its canonical path as an item of the
// version, with its row; the same transaction queued one indexing job on the index queue,
// exclusive per symbol package, and no worker has touched the package (Q-NUGET-11), which the version's page says (R-NUGET-038).
func TestR_NUGET_020_ASymbolPushIsStoredLinkedAndQueuedForIndexing(t *testing.T) {
	e := newWriteEnv(t)
	a, b := e.replica("web-a"), e.replica("web-b")
	e.mustPush(a, "nuget-local", e.tokDev, nupkg(t, pkgSpec{id: "Acme.Widgets", version: "1.2.3"}))
	rev := e.rev("nuget-local", "acme.widgets")
	sym := snupkg(t, "Acme.Widgets", "1.2.3", "", map[string]string{
		"lib/net8.0/Acme.Widgets.pdb": portablePDB, "lib/net48/Acme.Widgets.pdb": windowsPDB, "docs/Acme.Widgets.xml": "<doc/>",
	})
	// the other replica takes the symbol push: the package is looked up in PostgreSQL
	if ans := e.pushSymbols(b, "nuget-local", e.tokDev, sym); ans.Status != 201 || len(ans.Body) != 0 {
		t.Fatalf("%d %s", ans.Status, ans.Body)
	}
	if got := e.st.Text(`SELECT encode(b.sha512, 'hex') FROM items i JOIN blobs b ON b.sha256 = i.blob_sha256 WHERE i.path = 'acme.widgets/1.2.3/acme.widgets.1.2.3.snupkg'`); got != sha512hex(sym) {
		t.Errorf("the stored symbol package differs from the pushed one: %s", got)
	}
	if got := e.st.Number(`SELECT count(*) FROM items i JOIN package_versions pv ON pv.id = i.version_id WHERE i.path = 'acme.widgets/1.2.3/acme.widgets.1.2.3.snupkg' AND NOT i.generated`); got != 1 {
		t.Errorf("the symbol package is not an item of the version (%d)", got)
	}
	if got := e.st.Text(`SELECT (sp.item_id = i.id AND sp.indexed_at IS NULL AND sp.index_error IS NULL)::text FROM nuget_symbol_package sp
		JOIN items i ON i.path = 'acme.widgets/1.2.3/acme.widgets.1.2.3.snupkg'`); got != "true" {
		t.Errorf("symbol package row: %q", got)
	}
	if e.symbolPackages("nuget-local") != 1 || e.files("nuget-local", "acme.widgets", "1.2.3") != 3 {
		t.Errorf("rows %d, files %d", e.symbolPackages("nuget-local"), e.files("nuget-local", "acme.widgets", "1.2.3"))
	}
	if e.rev("nuget-local", "acme.widgets") <= rev {
		t.Error("the symbol push did not raise the package revision (generic writer rule, Q-ARCH-212)")
	}
	if got := e.st.Text(`SELECT j.queue || '|' || j.dedup_mode || '|' || j.state::text || '|' || (j.dedup_key = 'nuget-symbol-index:' || sp.item_id)::text || '|' || (j.args->>'item_id' = sp.item_id::text)::text
		FROM job j, nuget_symbol_package sp WHERE j.kind = 'nuget-symbol-index'`); got != "index|exclusive|queued|true|true" {
		t.Errorf("job = %q", got)
	}
	m := e.st.Start(t, testenv.ReplicaOptions{Name: "api-a", Role: "api"})
	if got := e.symbolState(m, "Acme.Widgets", "1.2.3"); got != `{"state":"waiting"}` {
		t.Errorf("the version's page reads %s of the symbol package", got)
	}
	// R-NUGET-020: the push extracts nothing
	if got := e.st.Number(`SELECT count(*) FROM nuget_symbol_file`); got != 0 {
		t.Errorf("%d symbol files after the push", got)
	}
	if got := e.events("package.published", "nuget-local", "acme.widgets/1.2.3"); got != 1 {
		t.Errorf("%d package.published events: the symbol push is no publication", got)
	}
	// R-OPS-056: the symbol file names the unit of its package's push, so the audit log shows the package and its symbols as one row.
	if got := e.st.Text(`SELECT string_agg(DISTINCT COALESCE(details->>'unit', '<none>'), ',') || '|' ||
		count(DISTINCT audit_row_key(action, repository, details, actor_type, actor_id, actor_name, token_id, source_ip))
		FROM audit_event WHERE repository = 'it/nuget-local' AND action IN ('artifact.deployed', 'package.published')`); got != "acme.widgets@1.2.3|1" {
		t.Errorf("units|rows of the package's and the symbols' push = %q, want one unit and one row", got)
	}
}

// TestR_NUGET_020_ASymbolPushNeedsThePackageFirst: before the .nupkg the symbol package is 404 and
// leaves nothing; after it, 201; the same bytes again are 201 on any replica and change nothing;
// other bytes are 409 nuget_symbol_package_exists and the stored package stays.
func TestR_NUGET_020_ASymbolPushNeedsThePackageFirst(t *testing.T) {
	e := newWriteEnv(t)
	a, b := e.replica("web-a"), e.replica("web-b")
	sym := snupkg(t, "Acme.Widgets", "1.5.1", "", nil)
	if ans := e.pushSymbols(a, "nuget-local", e.tokDev, sym); ans.Status != 404 {
		t.Fatalf("before the package: %d %s", ans.Status, ans.Body)
	}
	if e.symbolPackages("nuget-local") != 0 || e.indexJobs("") != 0 || e.st.Number(`SELECT count(*) FROM items WHERE kind = 'file'`) != 0 ||
		e.st.Number(`SELECT count(*) FROM packages`) != 0 {
		t.Fatal("a symbol push before the package left rows behind")
	}
	e.mustPush(a, "nuget-local", e.tokDev, nupkg(t, pkgSpec{id: "Acme.Widgets", version: "1.5.1"}))
	for i, r := range []*testenv.Replica{a, b, a} {
		if ans := e.pushSymbols(r, "nuget-local", e.tokDev, sym); ans.Status != 201 {
			t.Fatalf("push %d: %d %s", i, ans.Status, ans.Body)
		}
	}
	if e.symbolPackages("nuget-local") != 1 || e.indexJobs("") != 1 {
		t.Errorf("rows %d, jobs %d after a replay", e.symbolPackages("nuget-local"), e.indexJobs(""))
	}
	other := snupkg(t, "Acme.Widgets", "1.5.1", "-rebuilt", nil)
	if ans := e.pushSymbols(b, "nuget-local", e.tokDev, other); ans.Status != 409 || code(t, ans) != "nuget_symbol_package_exists" {
		t.Fatalf("other bytes: %d %s", ans.Status, ans.Body)
	}
	if got := e.st.Text(`SELECT encode(b.sha512, 'hex') FROM items i JOIN blobs b ON b.sha256 = i.blob_sha256 WHERE i.path = 'acme.widgets/1.5.1/acme.widgets.1.5.1.snupkg'`); got != sha512hex(sym) {
		t.Error("the stored symbol package changed")
	}
	// another version of the ID has no package: 404
	if ans := e.pushSymbols(a, "nuget-local", e.tokDev, snupkg(t, "Acme.Widgets", "1.5.2", "", nil)); ans.Status != 404 {
		t.Errorf("another version: %d %s", ans.Status, ans.Body)
	}
}

// TestR_NUGET_020_ASymbolPushNeedsDeployOnTheDeclaredID: a reader and a person without a grant are
// 403, an anonymous caller 401 with the Basic challenge; none of them learns whether the version
// exists, and nothing is stored.
func TestR_NUGET_020_ASymbolPushNeedsDeployOnTheDeclaredID(t *testing.T) {
	e := newWriteEnv(t)
	a := e.replica("web-a")
	e.mustPush(a, "nuget-local", e.tokDev, nupkg(t, pkgSpec{id: "Acme.Widgets", version: "1.0.0"}))
	for name, c := range map[string]struct {
		token  string
		status int
	}{"reader": {e.tokReader, 403}, "nobody": {e.tokNobody, 403}, "anonymous": {"", 401}} {
		for _, version := range []string{"1.0.0", "9.9.9"} {
			ans := e.pushSymbols(a, "nuget-local", c.token, snupkg(t, "Acme.Widgets", version, "", nil))
			if ans.Status != c.status {
				t.Errorf("%s, version %s: %d %s", name, version, ans.Status, ans.Body)
			}
			if c.status == 401 && ans.Header.Get("WWW-Authenticate") != `Basic realm="quader"` {
				t.Errorf("%s: challenge %q", name, ans.Header.Get("WWW-Authenticate"))
			}
		}
	}
	if e.symbolPackages("nuget-local") != 0 || e.indexJobs("") != 0 {
		t.Fatal("a refused caller stored symbols")
	}
	if ans := e.pushSymbols(a, "nuget-local", e.tokPeer, snupkg(t, "Acme.Widgets", "1.0.0", "", nil)); ans.Status != 201 {
		t.Errorf("the peer who holds deploy: %d %s", ans.Status, ans.Body)
	}
}

// TestR_NUGET_020_TheIndexingJobRunsOnAWorkerAndRecordsWhatItFound: with a worker the queued job
// succeeds on the index queue and records the state of the package. The package's .pdb carries the
// signature of a Portable PDB and no stream that reads, so the package ends with index_error
// unparseable and indexed_at, keeps no key and no extracted file, and is not retried (R-NUGET-021).
// The job of a package whose version was deleted meanwhile succeeds with state gone.
func TestR_NUGET_020_TheIndexingJobRunsOnAWorkerAndRecordsWhatItFound(t *testing.T) {
	e := newWriteEnv(t)
	a := e.replica("web-a")
	e.mustPush(a, "nuget-local", e.tokDev, nupkg(t, pkgSpec{id: "Acme.Widgets", version: "1.0.0"}))
	e.mustPush(a, "nuget-hard", e.tokDev, nupkg(t, pkgSpec{id: "Acme.Widgets", version: "1.0.0"}))
	for _, repo := range []string{"nuget-local", "nuget-hard"} {
		if ans := e.pushSymbols(a, repo, e.tokDev, snupkg(t, "Acme.Widgets", "1.0.0", "", nil)); ans.Status != 201 {
			t.Fatalf("%s: %d %s", repo, ans.Status, ans.Body)
		}
	}
	// With the web replica alone nothing claims the jobs.
	if e.indexJobs("queued") != 2 {
		t.Fatalf("%d queued jobs, want 2", e.indexJobs("queued"))
	}
	// The hard repository's version goes to the trash can before the worker starts: its job finds it gone (R-STOR-022).
	if ans := e.send(a, "DELETE", "nuget-hard", "acme.widgets/1.0.0", e.tokDev); ans.Status != 204 {
		t.Fatalf("delete: %d %s", ans.Status, ans.Body)
	}
	e.st.Start(t, testenv.ReplicaOptions{Name: "worker-a", Role: "worker"})
	testenv.WaitFor(t, "the indexing jobs", 30*time.Second, func() bool { return e.indexJobs("succeeded") == 2 })
	if got := e.st.Number(`SELECT count(*) FROM job WHERE kind = 'nuget-symbol-index' AND result->>'state' = 'failed' AND result->>'reason' = 'unparseable' AND args->>'repository_id' = (SELECT id::text FROM repositories WHERE key = 'nuget-local')`); got != 1 {
		t.Errorf("%d jobs recorded the package that cannot be indexed", got)
	}
	if got := e.st.Number(`SELECT count(*) FROM job WHERE kind = 'nuget-symbol-index' AND result->>'state' = 'gone'`); got != 1 {
		t.Errorf("%d jobs recorded the gone package", got)
	}
	if got := e.st.Text(`SELECT (s.indexed_at IS NOT NULL)::text || '|' || COALESCE(s.index_error, '') FROM nuget_symbol_package s
		JOIN package_versions pv ON pv.id = s.version_id WHERE pv.trashed_at IS NULL`); got != "true|unparseable" {
		t.Errorf("the symbol package: %q", got)
	}
	if got := e.st.Number(`SELECT count(*) FROM nuget_symbol_file`) + e.st.Number(`SELECT count(*) FROM items WHERE path LIKE '%/.symbols/%' AND trashed_at IS NULL`); got != 0 {
		t.Errorf("%d keys and extracted files of a package that cannot be indexed", got)
	}
}
