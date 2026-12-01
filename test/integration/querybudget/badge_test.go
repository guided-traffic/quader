//go:build integration

package querybudget

import (
	"bytes"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/test/integration/testenv"
)

// R-API-087, R-VULN-055: a public package's status badge, as the anonymous caller reads it on the real chain. Its first request reads
// the package live and keeps the pictures; after that a request costs no statement at all; when the job status-badges rewrites a kept
// row, the next request reads that one row. An unknown name in a public repository and a package of a private one answer the same
// bytes and tag, a presented token changes nothing, and the unknown name asked again within its refusal's minute costs no statement. One npm package of a few hundred bytes, the role all, about 3 s of which the
// job's run is most.
func TestR_API_087_AKeptBadgeCostsNoStatementAndAfterAChangeOneRow(t *testing.T) {
	e := newEnv(t)
	e.st.Exec("UPDATE project SET visibility = 'public'")
	e.st.Exec("UPDATE repositories SET visibility_artifacts = 'public' WHERE key = $1", rNPM)
	r := e.start(t, testenv.ReplicaOptions{Name: "web-1", Role: "all"})
	e.publish(r, rNPM, "badge-pkg", "1.0.0")

	base := "/api/v1/projects/it/repositories/"
	badge := base + rNPM + "/badges/malware.svg?package=badge-pkg"
	e.rt.Count(true)
	first := e.st.Do(r, "GET", badge, "", nil)
	if first.Status != 200 || first.Header.Get("Content-Type") != "image/svg+xml" || !bytes.Contains(first.Body, []byte(`aria-label="Malware scan: `)) {
		t.Fatalf("the first request: %d %s %.200s", first.Status, first.Header.Get("Content-Type"), first.Body)
	}
	for _, other := range []string{
		base + rNPM + "/badges/vulnerabilities.svg?package=badge-pkg",
		base + rNPM + "/badges/signature.json?package=badge-pkg",
	} {
		if a := e.st.Do(r, "GET", other, "", nil); a.Status != 200 {
			t.Errorf("%s: %d %.200s", other, a.Status, a.Body)
		}
	}
	unknown := e.st.Do(r, "GET", base+rNPM+"/badges/malware.svg?package=no-such-package", "", nil)
	private := e.st.Do(r, "GET", base+rNPMRem+"/badges/malware.svg?package=badge-pkg", e.tokAdmin, nil)
	if unknown.Status != 200 || !bytes.Contains(unknown.Body, []byte("not found")) || !bytes.Equal(unknown.Body, private.Body) ||
		unknown.Header.Get("ETag") != private.Header.Get("ETag") || unknown.Header.Get("Cache-Control") != private.Header.Get("Cache-Control") {
		t.Errorf("an unknown name %d %q and a private package with a token %d %q answer differently", unknown.Status, unknown.Header.Get("ETag"),
			private.Status, private.Header.Get("ETag"))
	}

	statements := func(a testenv.Answer) int {
		n := 0
		for _, k := range e.rt.Of(a.Header.Get("X-Request-Id")).Statements() {
			n += k
		}
		return n
	}
	t.Logf("MEASURE the first request of an address: %d statements (the live read and the row it keeps)", statements(first))
	// A name that names nothing: its first request reads live, the next ones within the minute of its refusal read nothing.
	t.Logf("MEASURE the first request of an unknown name: %d statements", statements(unknown))
	for i := range 2 {
		if a := e.st.Do(r, "GET", base+rNPM+"/badges/malware.svg?package=no-such-package", "", nil); a.Status != 200 || !bytes.Equal(a.Body, unknown.Body) || statements(a) != 0 {
			t.Fatalf("request %d of an unknown name: %d, %d statements", i+2, a.Status, statements(a))
		}
	}
	for i := range 3 {
		a := e.st.Do(r, "GET", badge, "", nil)
		if a.Status != 200 || !bytes.Equal(a.Body, first.Body) || statements(a) != 0 {
			t.Fatalf("request %d of a kept badge: %d, %d statements", i, a.Status, statements(a))
		}
	}

	// The job finds the kept row's states moved (its fingerprint stands for the states of a change), writes the row and notifies
	// status_badge; the replica forgets the address and reads its row once. The publish may have queued a run already (409 with that
	// job); the test asks again until a run that started after the change has rewritten the rows.
	e.st.Exec("UPDATE status_badge SET fingerprint = 'moved'")
	deadline := time.Now().Add(30 * time.Second)
	for e.st.Number("SELECT count(*) FROM status_badge WHERE fingerprint = 'moved'") > 0 {
		if time.Now().After(deadline) {
			t.Fatal("the job did not rewrite the kept rows")
		}
		if a := e.st.Do(r, "POST", "/api/v1/system/tasks/status-badges/run", e.tokAdmin, nil); a.Status != 202 && a.Status != 409 {
			t.Fatalf("the job: %d %s", a.Status, a.Body)
		}
		time.Sleep(250 * time.Millisecond)
	}
	read := false
	for !read && time.Now().Before(deadline) {
		a := e.st.Do(r, "GET", badge, "", nil)
		switch n := statements(a); {
		case n > 1:
			t.Fatalf("a request after the change sent %d statements: %v", n, e.rt.Of(a.Header.Get("X-Request-Id")).Statements())
		case n == 1:
			read = true
			if !bytes.Equal(a.Body, first.Body) || !strings.Contains(a.Header.Get("Cache-Control"), "max-age=300") {
				t.Errorf("the row read after the change: %.200s %q", a.Body, a.Header.Get("Cache-Control"))
			}
		default:
			time.Sleep(50 * time.Millisecond)
		}
	}
	if !read {
		t.Fatal("no request read the rewritten row: the change area status_badge did not reach the replica's cache")
	}
}
