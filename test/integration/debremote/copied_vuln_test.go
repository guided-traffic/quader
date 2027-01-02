//go:build integration

package debremote

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/test/debstub/debgen"
)

// TestR_VULN_010_ACopiedDebianPackageOfAClaimedNameIsMatchedByItsSource: a binary package copied out of a remote is matched by its source
// package in the release of the suite it was listed in, and a claim on its name in the copy's repository does not end its finding; an own
// version of the name there has none, as the name is internal for it (Q-VULN-9560, Q-DEB-149).
//
// Integration, in process against the stack; the stub's archive under the suite name bookworm, two package files of about a kilobyte, one
// advisory written in SQL.
func TestR_VULN_010_ACopiedDebianPackageOfAClaimedNameIsMatchedByItsSource(t *testing.T) {
	const repo, name, advisory = "deb-bookworm", "libquader1", "DSA-9011-1"
	e := newEnv(t)
	// The stub's suite is called stable, which names no release of Debian.
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		r.URL.Path, r.URL.RawPath = strings.Replace(r.URL.Path, "/dists/bookworm/", "/dists/stable/", 1), ""
		e.stub.ServeHTTP(w, r)
	}))
	t.Cleanup(srv.Close)
	const repos = "/api/v1/projects/" + project + "/repositories"
	if a := e.st.Do(e.r, http.MethodPost, repos, e.admin, map[string]any{
		"key": repo, "class": "remote", "format": "deb",
		"remote": map[string]any{"url": srv.URL + "/debian/"},
	}); a.Status != http.StatusCreated {
		t.Fatalf("create %s: %d %s", repo, a.Status, a.Body)
	}
	e.st.Exec(`INSERT INTO vuln_advisory (ecosystem, id, canonical_id, modified, kind, aliases, summary, severity, severity_source, record_sha256)
		VALUES ('Debian', $1, $1, now(), 'vulnerability', '{}', 'a test advisory', 'high', 'cvss', '\x00')`, advisory)
	e.st.Exec(`INSERT INTO vuln_affected (ecosystem, advisory_id, ord, name, ranges, versions, every_version, fixed)
		VALUES ('Debian', $1, 0, 'bookworm/libquader', '[{"type":"ECOSYSTEM","events":[{"introduced":"0"}]}]'::jsonb, '{}', false, '{}')`, advisory)
	e.st.Exec(`INSERT INTO vuln_source_state (source, ecosystem, state, synced_at) VALUES ('osv', 'Debian', 'complete', now())`)

	for _, p := range []string{"InRelease", packages + ".gz"} {
		if a := e.get(repo, "dists/bookworm/"+p); a.Status != http.StatusOK {
			t.Fatalf("%s: %d %s", p, a.Status, a.Body)
		}
	}
	id := e.repoID(repo)
	eventually(t, 15*time.Second, "the rows", func() bool { return e.liveRows(id, "") > 0 })
	path := e.st.Text(`SELECT path FROM deb_remote_entries WHERE repo_id = $1 AND package = $2 AND architecture = 'amd64'`, id, name)
	if a := e.get(repo, path); a.Status != http.StatusOK {
		t.Fatalf("the package file %q: %d %s", path, a.Status, a.Body)
	}
	eventually(t, 30*time.Second, "the control paragraph of the cached file", func() bool {
		return e.st.Number(`SELECT count(*) FROM deb_binaries WHERE repo_id = $1 AND package = $2`, id, name) == 1
	})
	version := e.st.Text(`SELECT version FROM deb_binaries WHERE repo_id = $1 AND package = $2`, id, name)

	local := e.st.CopiedOut(e.r, e.admin, "deb", repo, name, version)
	findings := func(when string) {
		t.Helper()
		if got, want := e.st.Text(`SELECT COALESCE(string_agg(f.advisory_id || ' ' || f.version || ' ' || f.status, ', ' ORDER BY f.version), '')
			FROM vuln_finding f JOIN repositories r ON r.id = f.repo_id WHERE r.key = $1 AND f.package_name = $2`, local, name),
			advisory+" "+version+" needs_triage"; got != want {
			t.Errorf("%s the findings of %s are %q, want %q", when, name, got, want)
		}
	}
	findings("after the copy")
	claim := func(pattern string) {
		t.Helper()
		if a := e.st.Do(e.r, http.MethodPut, repos+"/"+local+"/claims", e.admin, map[string]any{"claims": []any{map[string]any{"pattern": pattern}}},
			"If-Match", "*"); a.Status != http.StatusOK {
			t.Fatalf("the claim on %s: %d %s", pattern, a.Status, a.Body)
		}
	}
	claim(name)
	own, err := debgen.Build(debgen.Spec{Package: name, Version: version + "+own1", Architecture: "amd64", Source: "libquader"})
	if err != nil {
		t.Fatal(err)
	}
	if a := e.st.Do(e.r, http.MethodPut, "/api/deb/"+project+"/"+local+"/upload/"+name+"_own_amd64.deb?distribution=bookworm&component=main", e.admin,
		own.Bytes, "Content-Type", "application/vnd.debian.binary-package"); a.Status != http.StatusCreated {
		t.Fatalf("the upload of an own version: %d %s", a.Status, a.Body)
	}
	findings("with an own version beside the copy")
	// A change of the claims evaluates the advisory again over the versions of the name.
	claim(name + "*")
	e.st.EvaluateQueued(t, e.r, advisory)
	findings("after the claims changed")
}
