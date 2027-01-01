//go:build integration

package debremote

import (
	"bytes"
	"encoding/hex"
	"math/rand/v2"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/ProtonMail/go-crypto/openpgp"
	"github.com/ProtonMail/go-crypto/openpgp/clearsign"

	"github.com/guided-traffic/quader/test/debstub/debgen"
	"github.com/guided-traffic/quader/test/integration/testenv"
)

// tinyArchive is an upstream of one suite, dists/edge, with an InRelease no key verifies, whose files a test names: it counts the requests per path.
type tinyArchive struct {
	files map[string][]byte
	mu    sync.Mutex
	seen  map[string]int
}

func (a *tinyArchive) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	p := strings.TrimPrefix(r.URL.Path, "/")
	a.mu.Lock()
	a.seen[p]++
	a.mu.Unlock()
	b, ok := a.files[p]
	if !ok {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Length", strconv.Itoa(len(b))) // a file without one is held whatever decides it
	_, _ = w.Write(b)
}

func (a *tinyArchive) requests(p string) int {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.seen[p]
}

// newTinyArchive builds the archive of the files listed (path to package) in dists/edge's Packages of main, and the files beside; a listed
// path named there too has the bytes given, and the index lists those.
func newTinyArchive(t *testing.T, listed map[string]debgen.Spec, beside map[string][]byte) *tinyArchive {
	t.Helper()
	a := &tinyArchive{files: map[string][]byte{}, seen: map[string]int{}}
	var index strings.Builder
	for p, spec := range listed {
		if a.files[p] = beside[p]; a.files[p] == nil {
			a.files[p] = buildDeb(t, spec)
		}
		index.WriteString("Package: " + spec.Package + "\nVersion: " + spec.Version + "\nArchitecture: " + spec.Architecture + "\nFilename: " + p +
			"\nSize: " + strconv.Itoa(len(a.files[p])) + "\nSHA256: " + sum(a.files[p]) + "\nDescription: a test package\n\n")
	}
	for p, b := range beside {
		a.files[p] = b
	}
	a.files["dists/edge/"+packages] = []byte(index.String())
	a.files["dists/edge/InRelease"] = clearSigned(t, "Suite: edge\nCodename: edge\nComponents: main\nArchitectures: amd64\nDate: "+
		time.Now().UTC().Format("Mon, 02 Jan 2006 15:04:05 UTC")+"\nSHA256:\n "+sum([]byte(index.String()))+" "+strconv.Itoa(index.Len())+" "+packages+"\n")
	return a
}

// clearSigned signs the text with a key of its own, which no remote knows.
func clearSigned(t *testing.T, text string) []byte {
	t.Helper()
	key, err := openpgp.NewEntity("tiny archive", "", "tiny@quader.invalid", nil)
	if err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	w, err := clearsign.Encode(&out, key.PrivateKey, nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = w.Write([]byte(text)); err == nil {
		err = w.Close()
	}
	if err != nil {
		t.Fatal(err)
	}
	return out.Bytes()
}

func buildDeb(t *testing.T, spec debgen.Spec) []byte {
	t.Helper()
	p, err := debgen.Build(spec)
	if err != nil {
		t.Fatal(err)
	}
	return p.Bytes
}

// tinyRemote creates a remote of the archive with the rules, reads its release and its index as `apt-get update` does, and waits for the
// rows.
func (e *denv) tinyRemote(key string, a *tinyArchive, mode string, rule testenv.Rule) {
	e.t.Helper()
	e.tinyRemoteWith(key, a, map[string]any{"delivery": map[string]any{"mode": mode}}, rule)
}

// tinyRemoteWith is tinyRemote with these settings beside the address.
func (e *denv) tinyRemoteWith(key string, a *tinyArchive, remote map[string]any, rule testenv.Rule) {
	e.t.Helper()
	e.createTiny(key, a, remote)
	e.st.MustPutDeliveryRule(e.r, e.admin, key, rule)
	e.st.WaitDelivered(e.t, e.r, e.admin, key, rule.Name, "", rule.Effect == "allow")
	e.readTiny(key)
}

// createTiny creates a remote of the archive with these settings beside the address, without a rule.
func (e *denv) createTiny(key string, a *tinyArchive, remote map[string]any) {
	e.t.Helper()
	srv := httptest.NewServer(a)
	e.t.Cleanup(srv.Close)
	remote["url"] = srv.URL + "/"
	st, _, raw := e.api(http.MethodPost, reposPath, map[string]any{"key": key, "class": "remote", "format": "deb", "remote": remote})
	if st != http.StatusCreated {
		e.t.Fatalf("create %s: %d %s", key, st, raw)
	}
}

// readTiny reads the release and the index of a remote of a tiny archive and waits for the rows.
func (e *denv) readTiny(key string) {
	e.t.Helper()
	for _, p := range []string{"dists/edge/InRelease", "dists/edge/" + packages} {
		if r := e.get(key, p); r.Status != http.StatusOK {
			e.t.Fatalf("%s: %s: %d %s", key, p, r.Status, r.Body)
		}
	}
	id := e.repoID(key)
	eventually(e.t, 10*time.Second, "the rows of "+key, func() bool { return e.liveRows(id, "") > 0 })
}

// longNameSkipped: an index whose second paragraph names a package in 3,000 characters is parsed: the packages around it get their rows, and
// the paragraph is counted as skipped (R-DEB-023). The letters are random, so the key does not shrink. One remote, three files of a kilobyte.
func (e *denv) longNameSkipped() {
	t := e.t
	t.Helper()
	r, long := rand.New(rand.NewPCG(1, 2)), make([]byte, 3000) //nolint:gosec // G404: a test's letters
	for i := range long {
		long[i] = "abcdefghijklmnopqrstuvwxyz0123456789"[r.IntN(36)]
	}
	of := func(name string) debgen.Spec {
		return debgen.Spec{Package: name, Version: "1.0", Architecture: "amd64"}
	}
	a := newTinyArchive(t, map[string]debgen.Spec{"pool/1.deb": of("first"), "pool/2.deb": of(string(long)), "pool/3.deb": of("last")}, nil)
	e.tinyRemote("deb-longname", a, "allExceptBlocked", testenv.PackageRule("none", "block"))
	id := e.repoID("deb-longname")
	if got := e.st.Text(`SELECT string_agg(package, ' ' ORDER BY package) FROM deb_remote_entries WHERE repo_id = $1`, id); got != "first last" {
		t.Errorf("the rows are of %.60q, want the packages first and last", got)
	}
	if n := e.st.Number(`SELECT skipped FROM deb_remote_indexes WHERE repo_id = $1`, id); n != 1 {
		t.Errorf("%d paragraphs skipped, want 1", n)
	}
}

// namesDecided: a package file whose name does not say its package is decided by the package its index row names before the upstream is
// asked, and one no index lists by its own control data once it is stored, on the protocol and on /files/; onlyAllowed refuses the second
// without a request (R-DEB-036, Q-DEB-17210). Three remotes of a test's installation, eight small files and one of 106 KB.
func namesDecided(t *testing.T, e *denv) {
	t.Helper()
	const (
		listed, other = "pool/tool-1.0-amd64.deb", "pool/other-1.0-amd64.deb"
		old, unread   = "pool/tool-0.9-amd64.deb", "pool/broken.deb"
	)
	tool := debgen.Spec{Package: "tool", Version: "1:1.0", Architecture: "amd64"}
	before := tool
	before.Version = "1:0.9"
	archive := func() *tinyArchive {
		return newTinyArchive(t, map[string]debgen.Spec{listed: tool, other: {Package: "other", Version: "1.0", Architecture: "amd64"}},
			map[string][]byte{old: buildDeb(t, before), unread: []byte("no package")})
	}
	check := func(repo string, a *tinyArchive, p string, status, requests int) {
		t.Helper()
		r := e.get(repo, p)
		if r.Status != status || a.requests(p) != requests {
			t.Errorf("%s: %s: %d after %d requests, want %d after %d: %.300s", repo, p, r.Status, a.requests(p), status, requests, r.Body)
		}
		if status == http.StatusForbidden && r.Code(t) != "not_allowed_in_repository" {
			t.Errorf("%s: %s: %s", repo, p, r.Body)
		}
	}

	blocked := archive()
	e.tinyRemote("deb-blocked", blocked, "allExceptBlocked", testenv.PackageRule("tool", "block"))
	check("deb-blocked", blocked, listed, http.StatusForbidden, 0)
	check("deb-blocked", blocked, other, http.StatusOK, 1)
	// A HEAD stores nothing, so nothing would decide the file.
	if r := e.do(http.MethodHead, "deb-blocked", old); r.Status != http.StatusNotFound || blocked.requests(old) != 0 {
		t.Errorf("HEAD of %s: %d after %d requests, want 404 after none", old, r.Status, blocked.requests(old))
	}
	check("deb-blocked", blocked, old, http.StatusForbidden, 1)
	check("deb-blocked", blocked, old, http.StatusForbidden, 1) // the stored file
	check("deb-blocked", blocked, unread, http.StatusNotFound, 1)
	if r := e.st.Do(e.r, http.MethodGet, "/files/"+project+"/deb-blocked/"+old, e.admin, nil); r.Status != http.StatusForbidden {
		t.Errorf("/files/: %d %s, want 403", r.Status, r.Body)
	}
	versionsGo(t, e, "deb-blocked", map[string]string{other: "other", old: "tool"})

	allowed := archive()
	e.tinyRemote("deb-allowed", allowed, "onlyAllowed", testenv.PackageRule("tool", "allow"))
	// The rows went with the index, as the cache cleanup leaves them: the gate has them parsed again (Q-DEB-160).
	id := e.repoID("deb-allowed")
	e.parsesSettled(id)
	e.st.Exec(`DELETE FROM deb_remote_indexes WHERE repo_id = $1`, id)
	check("deb-allowed", allowed, listed, http.StatusOK, 1)
	check("deb-allowed", allowed, other, http.StatusForbidden, 0)
	check("deb-allowed", allowed, old, http.StatusForbidden, 0)

	// Where the checksum policy compares nothing, the row's digest says nothing of the file's bytes: its control data decides before its
	// first byte leaves, and the row names nothing of a file without any. The first file is larger than a small body the engine holds anyway.
	const garbled = "pool/other-2.0-amd64.deb"
	unheld := newTinyArchive(t, map[string]debgen.Spec{
		other: {Package: "other", Version: "1.0", Architecture: "amd64"}, garbled: {Package: "other", Version: "2.0", Architecture: "amd64"},
	}, nil)
	unheld.files[garbled] = []byte("no package")
	big := tool
	text := make([]byte, 100<<10)
	rnd := rand.NewChaCha8([32]byte{})
	_, _ = rnd.Read(text)
	big.Copyright = hex.EncodeToString(text)
	unheld.files[other] = buildDeb(t, big)
	e.tinyRemoteWith("deb-unheld", unheld, map[string]any{"integrity": map[string]any{"checksumPolicy": "ignore"}}, testenv.PackageRule("tool", "block"))
	check("deb-unheld", unheld, other, http.StatusForbidden, 1)
	check("deb-unheld", unheld, other, http.StatusForbidden, 1) // the stored file
	check("deb-unheld", unheld, garbled, http.StatusNotFound, 1)
	check("deb-unheld", unheld, garbled, http.StatusNotFound, 1) // the stored file
}

// unreadDecided: a stored package file whose control data Quader cannot read and that no index lists has no version, whatever its name says.
// It is delivered by the decision of the package its name says, and refused with 404 while a rule names a version of that package; once an
// index lists its digest, the version listed there decides it, with its epoch (R-DEB-036, R-DEB-037). One remote of a test's installation, one
// file of a few bytes, fetched once.
func unreadDecided(t *testing.T, e *denv) {
	t.Helper()
	const key, path = "deb-unread", "pool/main/h/hello/hello_2.0_amd64.deb"
	a := newTinyArchive(t, map[string]debgen.Spec{path: debgen.Hello("hello", "1:2.0", "amd64")}, map[string][]byte{path: []byte("no package")})
	e.createTiny(key, a, map[string]any{"delivery": map[string]any{"mode": "allExceptBlocked"}})
	check := func(what string, status int) {
		t.Helper()
		r := e.get(key, path)
		if r.Status != status || a.requests(path) != 1 {
			t.Errorf("%s: %d after %d requests, want %d after one: %.300s", what, r.Status, a.requests(path), status, r.Body)
		}
		if status != http.StatusOK && r.Header.Get("Cache-Control") != "no-store" {
			t.Errorf("%s: Cache-Control %q, want no-store", what, r.Header.Get("Cache-Control"))
		}
	}
	// under runs the check while the rule stands.
	under := func(rule testenv.Rule, check func()) {
		t.Helper()
		id := e.st.MustPutDeliveryRule(e.r, e.admin, key, rule)
		e.st.WaitDelivered(t, e.r, e.admin, key, rule.Name, rule.Version, false)
		check()
		if r := e.st.Do(e.r, http.MethodDelete, reposPath+"/"+key+"/delivery-rules/"+id, e.admin, nil); r.Status != http.StatusNoContent {
			t.Fatalf("remove the rule %+v: %d %s", rule, r.Status, r.Body)
		}
		e.st.WaitDelivered(t, e.r, e.admin, key, rule.Name, rule.Version, true)
	}

	check("no rule of its package", http.StatusOK)
	if n := e.st.Number(`SELECT count(*) FROM items i JOIN item_properties p ON p.item_id = i.id
		WHERE i.repo_id = $1 AND i.path = $2 AND i.version_id IS NULL AND p.key = 'deb.unread'`, e.repoID(key), path); n != 1 {
		t.Errorf("%d stored files with the mark and without a version, want the one fetched", n)
	}
	under(testenv.PackageRule("hello", "block"), func() { check("a block of its package", http.StatusForbidden) })
	under(testenv.VersionRule("hello", "1:2.0", "block"), func() {
		check("a block of a version of its package", http.StatusNotFound)
		e.readTiny(key)
		check("a block of the version an index lists it under", http.StatusForbidden)
	})
	under(testenv.VersionRule("hello", "1:5.0", "block"), func() { check("a block of another version than the one listed", http.StatusOK) })
}

// versionsGo: the version of each cached file (path to package) leaves the remote's list with the file, though the file's name does not say
// the package (R-DEB-037, Q-DEB-17230).
func versionsGo(t *testing.T, e *denv, repo string, files map[string]string) {
	t.Helper()
	id := e.repoID(repo)
	listed := func() string {
		return e.st.Text(`SELECT COALESCE(string_agg(p.name || ' ' || v.version, ', ' ORDER BY p.name), '') FROM package_versions v
			JOIN packages p ON p.id = v.package_id WHERE p.repo_id = $1`, id)
	}
	if got := listed(); got != "other 1.0, tool 1:0.9" {
		t.Errorf("%s lists %q before the removal, want other 1.0 and tool 1:0.9", repo, got)
	}
	for p, pkg := range files {
		if a := e.st.Do(e.r, http.MethodDelete, reposPath+"/"+repo+"/items?path="+url.QueryEscape(p), e.admin, nil); a.Status >= 300 {
			t.Fatalf("remove %s of %s: %d %s", p, pkg, a.Status, a.Body)
		}
	}
	if got := listed(); got != "" {
		t.Errorf("%s lists %q after the files left its cache, want nothing", repo, got)
	}
	a := e.st.Do(e.r, http.MethodGet, "/api/v1/packages?format=deb&repository="+url.QueryEscape(project+"/"+repo), e.admin, nil)
	if items, _ := a.JSON(t)["items"].([]any); a.Status != http.StatusOK || len(items) != 0 {
		t.Errorf("the packages of %s after the removal: %d %s, want none", repo, a.Status, a.Body)
	}
}

// belowDists: an archive that keeps its package files below dists/<suite>/ installs through a remote. The file its index lists is verified
// against the row's digest and stored as its package's version, one the index lists with another digest is refused and not stored, and the
// rules decide it as any package file (R-DEB-003, R-DEB-022, R-DEB-036, Q-DEB-17220). A file another Quader's virtual repository lists below
// members/<member tag>/ is verified and stored the same way. Three files of a kilobyte.
func belowDists(t *testing.T, e *denv) {
	t.Helper()
	const (
		tool  = "dists/edge/pool/main/amd64/tool_1.0_amd64.deb"
		wrong = "dists/edge/main/binary-amd64/wrong_1.0_amd64.deb"
		// The path of the file of another Quader's member.
		member = "members/0123456789abcdef/pool/m/member/member_1.0_amd64.deb"
	)
	a := newTinyArchive(t, map[string]debgen.Spec{
		tool: debgen.Hello("tool", "1:1.0", "amd64"), wrong: debgen.Hello("wrong", "1.0", "amd64"),
		member: debgen.Hello("member", "1:1.0", "amd64"),
	}, nil)
	a.files[wrong] = a.files[tool]
	e.tinyRemote("deb-below", a, "allExceptBlocked", testenv.PackageRule("other", "block"))
	id := e.repoID("deb-below")
	for p, pkg := range map[string]string{tool: "tool", member: "member"} {
		if r := e.get("deb-below", p); r.Status != http.StatusOK || sum(r.Body) != sum(a.files[p]) {
			t.Fatalf("%s: %d %.300s", p, r.Status, r.Body)
		}
		if n := e.st.Number(`SELECT count(*) FROM items i JOIN package_versions v ON v.id = i.version_id JOIN packages p ON p.id = v.package_id
			WHERE i.repo_id = $1 AND i.path = $2 AND p.name = $3 AND v.version = '1:1.0'`, id, p, pkg); n != 1 {
			t.Errorf("%d version rows of the stored %s, want 1", n, p)
		}
	}
	if r := e.get("deb-below", wrong); r.Status != http.StatusBadGateway || r.Code(t) != "upstream_integrity_mismatch" {
		t.Errorf("%s: %d %s, want 502 upstream_integrity_mismatch", wrong, r.Status, r.Body)
	}
	e.st.MustPutDeliveryRule(e.r, e.admin, "deb-below", testenv.PackageRule("tool", "block"))
	e.st.WaitDelivered(t, e.r, e.admin, "deb-below", "tool", "", false)
	if r := e.get("deb-below", tool); r.Status != http.StatusForbidden || r.Code(t) != "not_allowed_in_repository" {
		t.Errorf("%s under a block: %d %s, want the rules' 403", tool, r.Status, r.Body)
	}
}
