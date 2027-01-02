//go:build integration

package proxy

import (
	"bytes"
	"net/http"
	"testing"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/proxy"
	"github.com/guided-traffic/quader/internal/proxy/proxytest"
	"github.com/guided-traffic/quader/internal/repository"
)

// unstoredCase is a state of the object store in which it takes no write, and the answer of a path that only an untaken document could name.
type unstoredCase struct {
	name, code, retryAfter string
	status                 int
	set                    func(*replica, bool)
}

func unstoredCases() []unstoredCase {
	return []unstoredCase{
		{"full", errs.CodeQuotaExceeded, "", http.StatusInsufficientStorage, func(r *replica, on bool) { r.obj.full.Store(on) }},
		{"unavailable", errs.CodeObjectStoreUnavail, "5", http.StatusServiceUnavailable, func(r *replica, on bool) { r.obj.down.Store(on) }},
	}
}

// refused says what is wrong with the answer s of a path that only an untaken document could name.
func (c unstoredCase) refused(t *testing.T, what string, s served) {
	t.Helper()
	if s.status != c.status || !bytes.Contains(s.body, []byte(`"`+c.code+`"`)) || s.header.Get("Retry-After") != c.retryAfter {
		t.Errorf("%s: %d %s, Retry-After %q; want %d %s with %q", what, s.status, s.body, s.header.Get("Retry-After"), c.status, c.code, c.retryAfter)
	}
}

func byDocument(rq *proxy.Request) { rq.Adapter = &proxytest.Adapter{ByDocument: true} }

// TestR_REPO_043_AnUnstoredDocumentRecordsItsAddresses (Q-REPO-15560): a document the object store does not take is served, and the files it
// names are fetched at the addresses it gives: a path without a row gets one, by the rules of a stored document's (an address of another
// scheme than HTTP, and a path of another package, get none; a foreign host is refused when the file is fetched), and a row that stands
// keeps its address. The address the format derives is never asked. Integration, two databases, bodies of a few bytes, about 1 s.
func TestR_REPO_043_AnUnstoredDocumentRecordsItsAddresses(t *testing.T) {
	for _, c := range unstoredCases() {
		t.Run(c.name, func(t *testing.T) {
			e := newEnv(t)
			up, files, foreign := e.upstream(), e.upstream(), e.upstream()
			files.Set("/new.whl", proxytest.Route{Body: []byte("new"), Type: "application/octet-stream"})
			files.Set("/stands.whl", proxytest.Route{Body: []byte("stands"), Type: "application/octet-stream"})
			files.Set("/moved.whl", proxytest.Route{Body: []byte("moved"), Type: "application/octet-stream"})
			doc := []byte("{}\nmap pkg/six/-/new.whl " + files.URL + "/new.whl\nmap pkg/six/-/stands.whl " + files.URL + "/moved.whl\n" +
				"map pkg/six/-/scheme.whl ftp://127.0.0.1/scheme.whl\nmap pkg/other/-/other.whl " + files.URL + "/new.whl\n")
			far := []byte("{}\nmap pkg/far/-/far.whl " + foreign.URL + "/far.whl\n")
			for _, p := range []string{"/pkg/six", "/pkg/far"} {
				up.Set(p, proxytest.Route{Type: "application/json", Body: map[string][]byte{"/pkg/six": doc, "/pkg/far": far}[p]})
			}
			rem := e.remote("unstored", up, func(s *repository.RemoteSettings) { s.ExtraHosts = []repository.ExtraHost{{Pattern: "127.0.0.1"}} })
			strict := e.remote("strict", up)
			r := e.newReplica("a", replicaOpts{})
			e.exec("INSERT INTO remote_url_map (repo_id, path, upstream_url, remote_url) SELECT id, 'pkg/six/-/stands.whl', $1, config->'remote'->>'url' "+
				"FROM repositories WHERE key = 'unstored'", files.URL+"/stands.whl")

			c.set(r, true)
			if s := r.metadata(rem, "pkg/six", byDocument); s.status != http.StatusOK || !bytes.Equal(s.body, doc) {
				t.Fatalf("the document: %d %s", s.status, s.body)
			}
			for file, want := range map[string]string{"new.whl": "new", "stands.whl": "stands"} {
				if s := r.artifact(rem, "pkg/six/-/"+file, byDocument); s.status != http.StatusOK || string(s.body) != want {
					t.Errorf("%s: %d %s, want %q", file, s.status, s.body, want)
				}
			}
			c.refused(t, "a path whose address has another scheme", r.artifact(rem, "pkg/six/-/scheme.whl", byDocument))
			if got := e.text("SELECT string_agg(path || ' ' || upstream_url, ', ' ORDER BY path) FROM remote_url_map"); got !=
				"pkg/six/-/new.whl "+files.URL+"/new.whl, pkg/six/-/stands.whl "+files.URL+"/stands.whl" {
				t.Errorf("the rows: %s", got)
			}
			if n := e.number("SELECT count(*) FROM remote_cache_entries"); n != 0 {
				t.Errorf("%d cache entries of an object store that takes nothing", n)
			}

			// The host of a named address is judged as that of a stored document's: the same answer, and no request.
			untaken := r.artifact(strict, "pkg/far/-/far.whl", byDocument)
			c.set(r, false)
			e.exec("DELETE FROM remote_url_map")
			if s := r.artifact(strict, "pkg/far/-/far.whl", byDocument); s.status == http.StatusOK || untaken.status != s.status || !bytes.Equal(untaken.body, s.body) {
				t.Errorf("a foreign host: %d %s, by a stored document %d %s", untaken.status, untaken.body, s.status, s.body)
			}
			if foreign.Total() != 0 {
				t.Errorf("the foreign host was asked %d times", foreign.Total())
			}
			for _, p := range []string{"new.whl", "stands.whl", "scheme.whl"} {
				if n := up.Count("", "/pkg/six/-/"+p); n != 0 {
					t.Errorf("the derived address of %s was asked %d times", p, n)
				}
			}
		})
	}
}

// TestR_REPO_043_AnUnstoredDocumentReplacesTheAddressesOfAnotherUpstreamAddress (Q-REPO-15560): a row recorded for an address the
// repository has left gives way to the address an unstored document of its address names, and a document that was asked at an address
// the repository has left meanwhile takes no row of its address. Integration, one database, bodies of a few bytes, about 0.5 s.
func TestR_REPO_043_AnUnstoredDocumentReplacesTheAddressesOfAnotherUpstreamAddress(t *testing.T) {
	e := newEnv(t)
	up, r := e.upstream(), e.newReplica("a", replicaOpts{})
	const file = "pkg/six/-/f-1.whl"
	for _, at := range []string{"old", "new"} {
		up.Set("/"+at+"/pkg/six", proxytest.Route{Type: "application/json", Body: []byte("{}\nmap " + file + " " + up.URL + "/" + at + "/files/1\n")})
		up.Set("/"+at+"/files/1", proxytest.Route{Body: []byte(at), Type: "application/octet-stream"})
	}
	m := twoAddresses{env: e, up: up, a: r, key: "moved"}
	before := m.before()
	if s := r.metadata(before, "pkg/six", byDocument); s.status != http.StatusOK {
		t.Fatalf("the document of the first address: %d %s", s.status, s.body)
	}
	rem := m.move()
	r.obj.full.Store(true)
	if s := r.artifact(rem, file, byDocument); s.status != http.StatusOK || string(s.body) != "new" {
		t.Errorf("the file under the second address: %d %s, want %q", s.status, s.body, "new")
	}
	row := "SELECT upstream_url FROM remote_url_map WHERE path = '" + file + "'"
	if got := e.text(row); got != up.URL+"/new/files/1" {
		t.Errorf("the row names %s", got)
	}
	m.expire("pkg/six")
	up.Set("/old/pkg/six", proxytest.Route{Type: "application/json", Body: []byte("{}\nmap " + file + " " + up.URL + "/old/files/2\n")})
	if s := r.metadata(before, "pkg/six", byDocument); s.status != http.StatusOK {
		t.Errorf("the document of a request that still holds the first address: %d %s", s.status, s.body)
	}
	if got := e.text(row); got != up.URL+"/new/files/1" {
		t.Errorf("a document of the address the repository has left changed the row to %s", got)
	}
}

// TestR_REPO_025_AFileOnlyAnUntakenRefreshNamesIsNotAnswered404 (Q-REPO-15560): with a stored document whose refresh the object store does
// not take, a file whose address could not be recorded, and one no document names, are refused by the store's state, 507 when it is full
// and 503 with Retry-After in an outage, the document is served all the same, and no negative entry is kept: the file is there as soon as
// the store takes the document. Integration, two databases, bodies of a few bytes, about 1 s.
func TestR_REPO_025_AFileOnlyAnUntakenRefreshNamesIsNotAnswered404(t *testing.T) {
	for _, c := range unstoredCases() {
		t.Run(c.name, func(t *testing.T) {
			e := newEnv(t)
			up := e.upstream()
			up.Set("/f/new.whl", proxytest.Route{Body: []byte("new"), Type: "application/octet-stream"})
			up.Set("/pkg/six", proxytest.Route{Type: "application/json", Body: []byte("{}\nmap pkg/six/-/old.whl " + up.URL + "/f/old.whl\n")})
			rem, r := e.remote("refreshed", up), e.newReplica("a", replicaOpts{})
			if s := r.metadata(rem, "pkg/six", byDocument); s.status != http.StatusOK {
				t.Fatalf("the first document: %d %s", s.status, s.body)
			}
			if s := r.artifact(rem, "pkg/six/-/new.whl", byDocument); s.status != http.StatusNotFound {
				t.Errorf("a file the stored document does not name: %d %s, want 404", s.status, s.body)
			}
			e.exec("UPDATE remote_cache_entries SET expires_at = now() - interval '1 minute', validated_at = now() - interval '2 minutes'")
			up.Set("/pkg/six", proxytest.Route{Type: "application/json", Body: []byte("{}\nmap pkg/six/-/new.whl " + up.URL + "/f/new.whl\n")})
			e.exec(`CREATE FUNCTION quader.no_row() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN RAISE EXCEPTION 'no row'; END $$`)
			e.exec(`CREATE TRIGGER no_row BEFORE INSERT ON quader.remote_url_map FOR EACH STATEMENT EXECUTE FUNCTION quader.no_row()`)

			c.set(r, true)
			if s := r.metadata(rem, "pkg/six", byDocument); s.status != http.StatusOK {
				t.Errorf("the document whose addresses are not recorded: %d %s", s.status, s.body)
			}
			c.refused(t, "a file whose address is not recorded", r.artifact(rem, "pkg/six/-/new.whl", byDocument))
			c.refused(t, "a file no document names", r.artifact(rem, "pkg/six/-/none.whl", byDocument))

			c.set(r, false)
			e.exec("DROP TRIGGER no_row ON quader.remote_url_map")
			if s := r.artifact(rem, "pkg/six/-/new.whl", byDocument); s.status != http.StatusOK || string(s.body) != "new" {
				t.Errorf("once the store takes the document: %d %s", s.status, s.body)
			}
			if n := up.Count("", "/pkg/six/-/new.whl"); n != 0 {
				t.Errorf("the derived address was asked %d times", n)
			}
		})
	}
}
