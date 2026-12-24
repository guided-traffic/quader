//go:build integration

package querybudget

import (
	"bytes"
	"math/rand/v2"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres"
	"github.com/guided-traffic/quader/internal/repository"
	"github.com/guided-traffic/quader/internal/statusbadge"
	badgestore "github.com/guided-traffic/quader/internal/statusbadge/store"
	"github.com/guided-traffic/quader/test/integration/testenv"
)

// rBadgeFiles is the public generic repository of the badges' long paths.
const rBadgeFiles = "badge-files"

// R-API-087, R-VULN-055: a public package's status badge, as the anonymous caller reads it on the real chain. Its first request reads
// the package live and keeps the pictures; after that a request costs no statement at all; when the job status-badges rewrites a kept
// row, the next request reads that one row. An unknown name in a public repository and a package of a private one answer the same
// bytes and tag, a presented token changes nothing, and the unknown name asked again within its refusal's minute costs no statement. A
// public file has its badge, kept like any other, whatever the length of its path, and a row takes the longest subject there is. One npm
// package of a few hundred bytes, two files of five bytes, the role all, about 3 s of which the job's run is most.
func TestR_API_087_AKeptBadgeCostsNoStatementAndAfterAChangeOneRow(t *testing.T) {
	e := newEnv(t)
	e.st.Repository(rBadgeFiles, "local", "generic", `{}`)
	e.st.Exec("UPDATE project SET visibility = 'public'")
	e.st.Exec("UPDATE repositories SET visibility_artifacts = 'public' WHERE key IN ($1, $2)", rNPM, rBadgeFiles)
	// Before the replica starts, whose job would delete rows that name no file.
	e.longestBadgeSubject(t)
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

	// The longest path there is, and one that does not compress, as long as the item store takes such a path with a margin.
	longest := strings.Repeat("node_modules/some-package/src/", repository.MaxPathBytes/30+1)[:repository.MaxPathBytes-6] + "/f.txt"
	longestBadge := base + rBadgeFiles + "/badges/malware.svg?path=" + longest
	var longestFirst testenv.Answer
	for _, path := range []string{longest, lettersPath(1200)} {
		if a := e.st.Do(r, "PUT", "/files/it/"+rBadgeFiles+"/"+path, e.tokAdmin, []byte("hello")); a.Status != 201 {
			t.Fatalf("the upload at a path of %d bytes: %d %.300s", len(path), a.Status, a.Body)
		}
		address := base + rBadgeFiles + "/badges/malware.svg?path=" + path
		a := e.st.Do(r, "GET", address, "", nil)
		if a.Status != 200 || !bytes.Contains(a.Body, []byte(`aria-label="Malware scan: `)) || bytes.Equal(a.Body, unknown.Body) {
			t.Fatalf("the badge of a file at a path of %d bytes: %d %.200s", len(path), a.Status, a.Body)
		}
		t.Logf("MEASURE the first request of a file at a path of %d bytes: %d statements", len(path), statements(a))
		if again := e.st.Do(r, "GET", address, "", nil); again.Status != 200 || !bytes.Equal(again.Body, a.Body) || statements(again) != 0 {
			t.Errorf("the second request of a file at a path of %d bytes: %d, %d statements", len(path), again.Status, statements(again))
		}
		if n := e.st.Number("SELECT count(*) FROM status_badge WHERE subject = $1", "/"+path); n != 1 {
			t.Errorf("a file at a path of %d bytes keeps %d rows, not one", len(path), n)
		}
		if path == longest {
			longestFirst = a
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
	for _, c := range []struct {
		address string
		first   testenv.Answer
	}{{badge, first}, {longestBadge, longestFirst}} {
		readAfterChange(t, e.at(t), r, c.address, c.first, deadline)
	}
}

// readAfterChange asks a kept address until a request reads its rewritten row, with one statement and the picture as before.
func readAfterChange(t *testing.T, e *env, r *testenv.Replica, address string, first testenv.Answer, deadline time.Time) {
	t.Helper()
	for time.Now().Before(deadline) {
		a := e.st.Do(r, "GET", address, "", nil)
		sent := e.rt.Of(a.Header.Get("X-Request-Id")).Statements()
		n := 0
		for _, k := range sent {
			n += k
		}
		switch {
		case n > 1:
			t.Fatalf("a request of %.120s after the change sent %d statements: %v", address, n, sent)
		case n == 1:
			if !bytes.Equal(a.Body, first.Body) || !strings.Contains(a.Header.Get("Cache-Control"), "max-age=300") {
				t.Errorf("the row of %.120s read after the change: %.200s %q", address, a.Body, a.Header.Get("Cache-Control"))
			}
			return
		}
		time.Sleep(50 * time.Millisecond)
	}
	t.Fatalf("no request of %.120s read the rewritten row: the change area status_badge did not reach the replica's cache", address)
}

// longestBadgeSubject keeps, reads, rewrites and deletes, through the store alone, the row of the longest subject an address can have, the
// slash of a file and a path of repository.MaxPathBytes: letters and digits, which no index compresses to what it can hold. A second
// subject differs in its last byte only and keeps its own row throughout.
func (e *env) longestBadgeSubject(t *testing.T) {
	t.Helper()
	ctx := t.Context()
	db, err := postgres.Open(ctx, e.st.DatabaseConfig(), "badge-subject", meta.RoleWeb, testenv.Quiet())
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	st := badgestore.New(db, nil)
	path := lettersPath(repository.MaxPathBytes)
	if err := repository.CheckPath(path); err != nil {
		t.Fatal(err)
	}
	key := badgestore.Key{RepoID: e.st.Number("SELECT id FROM repositories WHERE key = $1", rBadgeFiles), Subject: "/" + path}
	other := key
	other.Subject = key.Subject[:len(key.Subject)-1] + "-"
	was := []statusbadge.State{statusbadge.Signature("none")}
	now := []statusbadge.State{statusbadge.NotFound(statusbadge.CheckSignature)}
	reads := func(step string, k badgestore.Key, want []statusbadge.State) {
		t.Helper()
		p, ok, err := st.Get(ctx, k)
		pictures, _ := badgestore.Render(want)
		if err != nil || ok != (want != nil) || !bytes.Equal(p[statusbadge.CheckSignature].SVG, pictures[statusbadge.CheckSignature].SVG) {
			t.Fatalf("%s: a row %t, %v, %.200s", step, ok, err, p[statusbadge.CheckSignature].SVG)
		}
	}
	for _, k := range []badgestore.Key{key, other} {
		pictures, fingerprint := badgestore.Render(was)
		if err := st.Insert(ctx, k, pictures, fingerprint); err != nil {
			t.Fatalf("a subject of %d bytes: %v", len(k.Subject), err)
		}
		reads("inserted", k, was)
	}
	if changed, deleted, err := st.Apply(ctx, []badgestore.Change{{Key: key, States: now}}); err != nil || changed != 1 || deleted != 0 {
		t.Fatalf("the rewrite changed %d and deleted %d rows: %v", changed, deleted, err)
	}
	reads("rewritten", key, now)
	reads("the other after the rewrite", other, was)
	if changed, deleted, err := st.Apply(ctx, []badgestore.Change{{Key: key}}); err != nil || changed != 0 || deleted != 1 {
		t.Fatalf("the delete changed %d and deleted %d rows: %v", changed, deleted, err)
	}
	reads("deleted", key, nil)
	reads("the other after the delete", other, was)
	if _, deleted, err := st.Apply(ctx, []badgestore.Change{{Key: other}}); err != nil || deleted != 1 {
		t.Fatalf("the other's delete deleted %d rows: %v", deleted, err)
	}
}

// lettersPath is a path of n bytes of letters and digits in segments of 200, the same in every run, which does not compress.
func lettersPath(n int) string {
	const letters = "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789"
	rnd := rand.New(rand.NewPCG(uint64(n), 1))
	b := make([]byte, n)
	for i := range b {
		b[i] = letters[rnd.IntN(len(letters))]
		if i%201 == 200 && i != n-1 {
			b[i] = '/'
		}
	}
	return string(b)
}
