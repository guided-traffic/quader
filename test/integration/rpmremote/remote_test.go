//go:build integration

// Package rpmremote tests what only the integration stack shows of the remote class of the rpm format (formats/rpm.md R-RPM-015 to
// R-RPM-018) against the counting tree of test/rpmstub: repomd.xml, its signature, a metadata file, a dot file and a package passed
// through byte for byte, a package fetched once, the key beside the metadata under its type and a file repomd.xml does not name refused
// without a request to the stub; the job rpm-remote-parse writing the rows of a root's primary, the catalogue's search
// over them before a package was fetched, a package whose bytes differ from primary refused with nothing stored, a primary that names
// another server refused with nothing stored, a package listed by the member path of another Quader's virtual repository stored there, a
// changed repomd.xml served after its period and parsed once; a pair another key signs refused, the stored pair served instead and the refusal in the index
// state with the signing key, and the same pair served by a remote without keys; a pair a key signed before it expired, served only by a remote told
// to accept expired keys; an upstream that serves its earlier repomd.xml again, named in the index state and counted once until the newest
// is served again; a package fetched before the parse stored under its header's version (epoch_test.go); the delivery rules on
// a listed package and on one no row lists (rules_test.go); the connection test's stage Signature (conntest_test.go); a first
// lookup that names the root a read of the index takes, and the read that parses its primary in its run (R-CUR-007); another upstream
// address, which drops the roots (R-RPM-018). The
// adapter's grammar, digests and refusals, the kit's checks and the shadowing lookup are the unit tests' (internal/formats/rpm). The
// stub runs in the test process on plain HTTP and the installation admits its loopback address as an operator would; packages of a few
// hundred bytes, metadata of about 2 KB.
//
// What these tests do not prove, and who does: that dnf and zypper install through a remote, which is the e2e set rpm's (package RPM-12).
package rpmremote

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"encoding/xml"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/auth/scope"
	"github.com/guided-traffic/quader/internal/errs"
	rpmdata "github.com/guided-traffic/quader/internal/formatdata/rpm"
	"github.com/guided-traffic/quader/internal/formats"
	_ "github.com/guided-traffic/quader/internal/formats/all"
	"github.com/guided-traffic/quader/internal/formats/formattest"
	rpmformat "github.com/guided-traffic/quader/internal/formats/rpm"
	"github.com/guided-traffic/quader/internal/formats/rpm/repodata"
	"github.com/guided-traffic/quader/internal/jobs"
	"github.com/guided-traffic/quader/internal/mirror/discover"
	"github.com/guided-traffic/quader/internal/openpgp/openpgptest"
	"github.com/guided-traffic/quader/test/integration/testenv"
	"github.com/guided-traffic/quader/test/rpmstub"
)

func TestMain(m *testing.M) { os.Exit(testenv.Main(m)) }

const (
	project   = testenv.DefaultProject
	reposPath = "/api/v1/projects/" + project + "/repositories"
	repoMD    = rpmstub.Root + "/repodata/repomd.xml"
)

// env is one installation with one replica, the stub and an administrator's token.
type env struct {
	t     *testing.T
	st    *testenv.Stack
	stub  *rpmstub.Server
	srv   *httptest.Server
	r     *testenv.Replica
	admin string
	moved string // the primary of changed
}

func newEnv(t *testing.T) *env {
	t.Helper()
	stub, err := rpmstub.New()
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(stub)
	t.Cleanup(srv.Close)
	e := &env{t: t, stub: stub, srv: srv}
	e.st = testenv.NewStack(t, testenv.StackOptions{Name: "rpmremote", Env: []string{
		`QUADER_PROXY_OUTBOUND_ADDRESS_POLICY_ALLOW_CIDRS=["127.0.0.1/32"]`,
		"QUADER_PROXY_LOCK_POLL_INTERVAL_MS=50",
		"QUADER_API_RATE_LIMITS_ENABLED=false",
		"QUADER_VULNERABILITIES_SOURCES_OSV_MODE=off",
		"QUADER_JOBS_POLL_INTERVAL=200ms",
	}})
	ops := e.st.User("ops")
	e.st.Bind("admin", ops)
	e.admin = e.st.Token(ops, scope.Scope{Inherit: true, Admin: true})
	e.r = e.st.Start(t, testenv.ReplicaOptions{Name: "all-1", Role: "all"})
	return e
}

// at is the view of e for a subtest: its helpers report against t.
func (e *env) at(t *testing.T) *env {
	c := *e
	c.t = t
	c.st = e.st.For(t)
	return &c
}

// alone is the view of e with a stub of its own, so that the requests it counts are this case's: a parse job the cases before
// enqueued may still fetch a primary of the shared stub.
func (e *env) alone() *env {
	stub, err := rpmstub.New()
	if err != nil {
		e.t.Fatal(err)
	}
	srv := httptest.NewServer(stub)
	e.t.Cleanup(srv.Close)
	c := *e
	c.stub, c.srv = stub, srv
	return &c
}

// changed is the view of e with an upstream of its own: the stub's tree, unsigned, whose primary has the first of each pair's old replaced
// by its new.
func (e *env) changed(pairs ...[2]string) *env {
	e.t.Helper()
	old := e.primary()
	r, err := repodata.Decompress(e.t.Context(), bytes.NewReader(e.stub.File(old)), old, 1<<20)
	if err != nil {
		e.t.Fatal(err)
	}
	text, err := io.ReadAll(r)
	if err != nil {
		e.t.Fatal(err)
	}
	for _, p := range pairs {
		if !bytes.Contains(text, []byte(p[0])) {
			e.t.Fatalf("the stub's primary has no %q", p[0])
		}
		text = bytes.Replace(text, []byte(p[0]), []byte(p[1]), 1)
	}
	sum := sha256.Sum256(text)
	name, oldName := hex.EncodeToString(sum[:]), path.Base(old)[:64]
	c := *e
	c.moved = rpmstub.Root + "/repodata/" + name + "-primary.xml"
	md := bytes.ReplaceAll(e.stub.File(repoMD), []byte(oldName+"-primary.xml.zst"), []byte(name+"-primary.xml"))
	md = bytes.ReplaceAll(md, []byte(oldName), []byte(name))
	files := map[string][]byte{"/" + repoMD: md, "/" + repoMD + ".asc": nil, "/" + c.moved: text}
	c.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch b, ok := files[r.URL.Path]; {
		case !ok:
			e.stub.ServeHTTP(w, r)
		case b == nil:
			http.NotFound(w, r)
		default:
			_, _ = w.Write(b)
		}
	}))
	e.t.Cleanup(c.srv.Close)
	return &c
}

// api sends a request to the management API as the administrator.
func (e *env) api(method, path string, body any) testenv.Answer {
	e.t.Helper()
	return e.st.Do(e.r, method, path, e.admin, body)
}

// create creates a remote of the stub's tree whose metadata live ttl seconds, trusting the stub keys named (none: no keys).
func (e *env) create(key string, ttl int, keys ...string) {
	e.t.Helper()
	var text any
	if len(keys) > 0 {
		var b strings.Builder
		for _, k := range keys {
			b.WriteString(e.stub.KeyArmored(k))
		}
		text = b.String()
	}
	e.created(key, map[string]any{"cache": map[string]any{"metadataTtlSeconds": ttl}}, text)
}

// createWith makes an RPM remote of the upstream with these settings beside its address.
func (e *env) createWith(key string, remote map[string]any) {
	e.t.Helper()
	e.created(key, remote, nil)
}

func (e *env) created(key string, remote map[string]any, keys any) {
	e.t.Helper()
	remote["url"] = e.srv.URL + "/"
	a := e.api(http.MethodPost, reposPath, map[string]any{
		"key": key, "class": "remote", "format": "rpm",
		"remote": remote,
		"rpm":    map[string]any{"upstreamKeys": keys},
	})
	if a.Status != http.StatusCreated {
		e.t.Fatalf("create %s: %d %s", key, a.Status, a.Body)
	}
}

// get is a client's GET of a path below a repository's URL, as the administrator.
func (e *env) get(repo, p string) testenv.Answer {
	e.t.Helper()
	return e.api(http.MethodGet, "/api/rpm/"+project+"/"+repo+"/"+p, nil)
}

// number reads one number of a repository: the query's $1 and $2 are the project's and the repository's keys.
func (e *env) number(repo, query string) int64 {
	e.t.Helper()
	return e.st.Number(`SELECT `+query+` WHERE p.key = $1 AND r.key = $2`, project, repo)
}

// rows is the number of parsed rows of a repository.
func (e *env) rows(repo string) int64 {
	return e.number(repo, `count(*) FROM rpm_remote_packages t JOIN repositories r ON r.id = t.repo_id JOIN project p ON p.id = r.project_id`)
}

// parsed waits until the repository holds n rows.
func (e *env) parsed(repo string, n int64) {
	e.t.Helper()
	testenv.WaitFor(e.t, "the rows of "+repo, 10*time.Second, func() bool { return e.rows(repo) == n })
}

// gets is the number of the stub's GETs of a path.
func (e *env) gets(p string) int { return e.stub.Counts().Requests(http.MethodGet, "/"+p) }

// primary is the path of the stub's current primary.
func (e *env) primary() string {
	var md struct {
		Data []struct {
			Type     string `xml:"type,attr"`
			Location struct {
				Href string `xml:"href,attr"`
			} `xml:"location"`
		} `xml:"data"`
	}
	if err := xml.Unmarshal(e.stub.File(repoMD), &md); err != nil {
		e.t.Fatal(err)
	}
	for _, d := range md.Data {
		if d.Type == "primary" {
			return rpmstub.Root + "/" + d.Location.Href
		}
	}
	e.t.Fatal("the stub's repomd.xml names no primary")
	return ""
}

// heldRoot is a root a remote holds of its upstream, as the index state answers it (Q-RPM-27610).
type heldRoot struct {
	Unit        string
	PublishedAt *time.Time
	StoredAt    time.Time
	RPM         struct {
		Revision string
		Refusal  *struct {
			Code, Detail string
			Keys         []string
			Since        time.Time
		}
		WentBack *struct{ Since, Newest time.Time }
	}
}

// heldRoots reads the roots a remote holds of its upstream.
func (e *env) heldRoots(repo string) []heldRoot {
	e.t.Helper()
	var body struct{ Upstream []heldRoot }
	a := e.api(http.MethodGet, reposPath+"/"+repo+"/index", nil)
	if a.Status != http.StatusOK || json.Unmarshal(a.Body, &body) != nil {
		e.t.Fatalf("the index state of %s: %d %s", repo, a.Status, a.Body)
	}
	return body.Upstream
}

// setupSays checks that the client setup of a repository holds a text, or that it holds nothing of TLS for "" (Q-RPM-27620).
func (e *env) setupSays(repo, text string) {
	e.t.Helper()
	a := e.api(http.MethodGet, reposPath+"/"+repo+"/client-setup?client=dnf", nil)
	if a.Status != http.StatusOK || !strings.Contains(string(a.Body), text) || text == "" && strings.Contains(string(a.Body), "on TLS alone") {
		e.t.Errorf("the client setup of %s: %d, want it to say %q: %s", repo, a.Status, text, a.Body)
	}
}

// refused checks a 502 of the format: one line "<code>: <message>".
func refused(t *testing.T, a testenv.Answer, code string) {
	t.Helper()
	if a.Status != http.StatusBadGateway || !strings.HasPrefix(string(a.Body), code+": ") {
		t.Fatalf("got %d %s, want 502 %s", a.Status, a.Body, code)
	}
}

func TestR_RPM_015_R_RPM_016_R_RPM_017_R_RPM_018_ARemotePassesWhatItsKeysAndRowsVouchFor(t *testing.T) {
	e := newEnv(t)
	libfoo, libbar := rpmstub.Packages[0], rpmstub.Packages[1]

	t.Run("R-RPM-015 the tree is passed through byte for byte and a package is fetched once", func(t *testing.T) {
		e := e.at(t)
		e.create("rpm-a", 600, "a")
		treeinfo := rpmstub.Root + "/.treeinfo"
		for _, p := range []string{repoMD, repoMD, repoMD + ".asc", e.primary(), treeinfo, libfoo.File(), libfoo.File()} {
			if a := e.get("rpm-a", p); a.Status != http.StatusOK || !bytes.Equal(a.Body, e.stub.File(p)) {
				t.Fatalf("GET %s: %d %.200s", p, a.Status, a.Body)
			}
		}
		if a := e.get("rpm-a", rpmstub.Root+"/"+rpmstub.Image); a.Status != http.StatusNotFound || !strings.HasPrefix(string(a.Body), "rpm_not_found: An RPM remote serves") {
			t.Errorf("a file that is none of a remote's: %d %.200s, want 404 rpm_not_found naming what a remote serves", a.Status, a.Body)
		}
		if a := e.get("rpm-a", repoMD+".key"); a.Status != http.StatusOK || !bytes.Equal(a.Body, e.stub.File(repoMD+".key")) ||
			a.Header.Get("Content-Type") != rpmformat.KeyContentType {
			t.Errorf("repomd.xml.key: %d %q %.200s, want the stub's key as %s", a.Status, a.Header.Get("Content-Type"), a.Body, rpmformat.KeyContentType)
		}
		unnamed := path.Dir(repoMD) + "/primary.xml.gz"
		if a := e.get("rpm-a", unnamed); a.Status != http.StatusNotFound || !strings.HasPrefix(string(a.Body), "rpm_not_found: The folder's repomd.xml names no file") ||
			e.gets(unnamed) != 0 {
			t.Errorf("a file repomd.xml does not name: %d %.200s, asked of the stub %d times; want 404 rpm_not_found and none", a.Status, a.Body, e.gets(unnamed))
		}
		if n, m := e.gets(repoMD), e.gets(libfoo.File()); n != 1 || m != 1 {
			t.Errorf("the stub served repomd.xml %d and the package %d times, want once each", n, m)
		}
	})

	t.Run("R-RPM-016 the parse writes the rows, and the catalogue finds a package no client fetched", func(t *testing.T) {
		e := e.at(t)
		e.parsed("rpm-a", 3)
		a := e.api(http.MethodGet, reposPath+"/rpm-a/upstream/search?q="+url.QueryEscape("lib"), nil)
		if a.Status != http.StatusOK {
			t.Fatalf("search: %d %s", a.Status, a.Body)
		}
		hits, _ := a.JSON(t)["hits"].([]any)
		var names []string
		for _, h := range hits {
			names = append(names, h.(map[string]any)["name"].(string))
		}
		if strings.Join(names, ",") != "libbar,libfoo" || e.gets(libbar.File()) != 0 {
			t.Errorf("the search found %v; the stub served libbar %d times", names, e.gets(libbar.File()))
		}
	})

	t.Run("R-RPM-016 a package whose bytes differ from primary is refused and nothing is stored", func(t *testing.T) {
		e := e.at(t)
		e.create("rpm-forged", 600, "a")
		if a := e.get("rpm-forged", repoMD); a.Status != http.StatusOK {
			t.Fatalf("repomd.xml: %d %s", a.Status, a.Body)
		}
		e.parsed("rpm-forged", 3)
		if err := e.stub.Forge(true); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = e.stub.Forge(false) })
		refused(t, e.get("rpm-forged", libbar.File()), "upstream_integrity_mismatch")
		if n := e.number("rpm-forged", `count(*) FROM items i JOIN repositories r ON r.id = i.repo_id JOIN project p ON p.id = r.project_id
			AND i.kind = 'file' AND i.path LIKE '%.rpm'`); n != 0 {
			t.Errorf("%d package files stored", n)
		}
	})

	t.Run("R-RPM-016 a primary that sends dnf to another server is refused with the server and is not stored", func(t *testing.T) {
		e := e.at(t)
		e = e.changed([2]string{"<location ", `<location xml:base="https://packages.quader.invalid/" `})
		e.create("rpm-elsewhere", 600)
		if a := e.get("rpm-elsewhere", repoMD); a.Status != http.StatusOK {
			t.Fatalf("repomd.xml: %d %s", a.Status, a.Body)
		}
		for _, which := range []string{"the first", "a later"} {
			a := e.get("rpm-elsewhere", e.moved)
			refused(t, a, "upstream_error")
			if !strings.Contains(string(a.Body), `"https://packages.quader.invalid/"`) {
				t.Errorf("%s request: %s; want the server named", which, a.Body)
			}
		}
		if n := e.number("rpm-elsewhere", `count(*) FROM items i JOIN repositories r ON r.id = i.repo_id JOIN project p ON p.id = r.project_id
			AND i.kind = 'file' AND i.path LIKE '%-primary.xml'`); n != 0 {
			t.Errorf("%d files stored", n)
		}
	})

	t.Run("R-RPM-016 a package that does not read costs only itself", func(t *testing.T) {
		e := e.at(t)
		e = e.changed([2]string{"<name>", "<name>../"})
		e.create("rpm-unread", 600)
		if a := e.get("rpm-unread", repoMD); a.Status != http.StatusOK {
			t.Fatalf("repomd.xml: %d %s", a.Status, a.Body)
		}
		e.parsed("rpm-unread", 2) // of the stub's three
		if a := e.get("rpm-unread", e.moved); a.Status != http.StatusOK || !bytes.Contains(a.Body, []byte("<name>../")) {
			t.Errorf("primary: %d; want the upstream's file as it is", a.Status)
		}
	})

	t.Run("R-RPM-016 a package whose path passes the bounds of a path costs only itself", func(t *testing.T) {
		e := e.at(t)
		href := strings.TrimPrefix(libfoo.File(), rpmstub.Root+"/")
		long := strings.Repeat("a", 1024-len(".rpm")) + ".rpm" // a location within its bound, whose path below the repository is not
		e = e.changed([2]string{`href="` + href + `"`, `href="` + long + `"`})
		e.create("rpm-longpath", 600)
		if a := e.get("rpm-longpath", repoMD); a.Status != http.StatusOK {
			t.Fatalf("repomd.xml: %d %s", a.Status, a.Body)
		}
		e.parsed("rpm-longpath", 2) // of the stub's three
	})

	t.Run("R-RPM-015 a package another Quader's virtual repository lists by its member path is fetched, checked and stored there", func(t *testing.T) {
		const member = "members/0123456789abcdef/"
		href := strings.TrimPrefix(libfoo.File(), rpmstub.Root+"/")
		e := e.at(t)
		e = e.changed([2]string{`href="` + href + `"`, `href="` + member + href + `"`})
		tree := e.srv.Config.Handler
		e.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			r.URL.Path = strings.Replace(r.URL.Path, "/"+member, "/", 1)
			tree.ServeHTTP(w, r)
		}))
		t.Cleanup(e.srv.Close)
		e.create("rpm-quader", 600)
		if a := e.get("rpm-quader", repoMD); a.Status != http.StatusOK {
			t.Fatalf("repomd.xml: %d %s", a.Status, a.Body)
		}
		e.parsed("rpm-quader", 3)
		p := rpmstub.Root + "/" + member + href
		if a := e.get("rpm-quader", p); a.Status != http.StatusOK || !bytes.Equal(a.Body, e.stub.File(libfoo.File())) {
			t.Fatalf("GET %s: %d %.200s", p, a.Status, a.Body)
		}
		if n := e.number("rpm-quader", `count(*) FROM items i JOIN repositories r ON r.id = i.repo_id JOIN project p ON p.id = r.project_id
			JOIN package_versions v ON v.id = i.version_id AND v.version = '`+libfoo.EVR()+`' AND i.path = '`+p+`'`); n != 1 {
			t.Errorf("%d version rows of the stored package, want 1", n)
		}
	})

	t.Run("R-RPM-017 a pair another key signs keeps the stored pair, is refused without one and is served without keys", func(t *testing.T) {
		e := e.at(t)
		e.create("rpm-k", 1, "a")
		old, oldSig := e.stub.File(repoMD), e.stub.File(repoMD+".asc")
		if a := e.get("rpm-k", repoMD); a.Status != http.StatusOK {
			t.Fatalf("repomd.xml: %d %s", a.Status, a.Body)
		}
		if err := e.stub.SignWith("b"); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = e.stub.SignWith("a") })
		time.Sleep(1100 * time.Millisecond) // the period of rpm-k's metadata
		if a := e.get("rpm-k", repoMD); a.Status != http.StatusOK || !bytes.Equal(a.Body, old) {
			t.Fatalf("after b signed: %d; want the stored pair", a.Status)
		}
		if a := e.get("rpm-k", repoMD+".asc"); !bytes.Equal(a.Body, oldSig) {
			t.Error("the signature served is not the stored pair's")
		}
		fp := strings.ToUpper(e.stub.Fingerprint("b"))
		held := e.heldRoots("rpm-k")
		if len(held) != 1 || held[0].Unit != rpmstub.Root || held[0].PublishedAt == nil || held[0].StoredAt.IsZero() || held[0].RPM.Revision == "" {
			t.Fatalf("the index state: %+v, want the stub's root with its revision", held)
		}
		if why := held[0].RPM.Refusal; why == nil || why.Code != "rpm_upstream_signature_invalid" || !slices.Equal(why.Keys, []string{fp}) || why.Since.IsZero() {
			t.Errorf("the refusal: %+v, want the key %s", why, fp)
		}
		e.create("rpm-refused", 600, "a")
		refused(t, e.get("rpm-refused", repoMD), "rpm_upstream_signature_invalid")
		e.create("rpm-none", 600)
		if a := e.get("rpm-none", repoMD); a.Status != http.StatusOK || !bytes.Equal(a.Body, e.stub.File(repoMD)) {
			t.Errorf("without keys: %d", a.Status)
		}
	})

	t.Run("R-RPM-017 an upstream that goes back to its earlier repomd.xml is named and counted once until the newest is served", func(t *testing.T) {
		e := e.at(t)
		wentBack(e)
	})

	t.Run("R-RPM-016 a package has one version, its epoch included, whether it was fetched before or after the parse", func(t *testing.T) {
		e := e.at(t)
		e.headerVersions()
	})

	t.Run("R-RPM-016 the delivery rules decide a package by its row, and one no row lists by its header before its first byte", func(t *testing.T) {
		e := e.at(t)
		e.rulesByRow()
	})
	t.Run("R-RPM-016 a package its checksum policy does not hold to its row is decided by its header before its first byte", func(t *testing.T) {
		e := e.at(t)
		e.rulesUnheld()
	})

	t.Run("R-RPM-017 a pair a key signed before it expired is served by a remote told to accept expired keys", func(t *testing.T) {
		expiredKeys(e.at(t))
	})

	t.Run("R-RPM-016 a changed repomd.xml is served after its period and parsed once", func(t *testing.T) {
		e := e.at(t)
		e.create("rpm-ttl", 1, "a")
		if a := e.get("rpm-ttl", repoMD); a.Status != http.StatusOK {
			t.Fatalf("repomd.xml: %d %s", a.Status, a.Body)
		}
		e.parsed("rpm-ttl", 3)
		if err := e.stub.Publish(true); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = e.stub.Publish(false) })
		testenv.WaitFor(t, "the new repomd.xml", 10*time.Second, func() bool {
			return bytes.Equal(e.get("rpm-ttl", repoMD).Body, e.stub.File(repoMD))
		})
		e.parsed("rpm-ttl", 4)
		if n := e.gets(e.primary()); n != 1 {
			t.Errorf("the stub served the new primary %d times, want once", n)
		}
	})

	t.Run("R-RPM-018 a remote without keys names the roots whose stored signature a key could check, one with keys none", func(t *testing.T) {
		e := e.at(t)
		unchecked := func(repo string) []string {
			t.Helper()
			a := e.api(http.MethodGet, reposPath+"/"+repo+"/upstream-signatures", nil)
			var body struct {
				Setting        string   `json:"setting"`
				UncheckedRoots []string `json:"uncheckedRoots"`
			}
			if a.Status != http.StatusOK || json.Unmarshal(a.Body, &body) != nil || body.Setting != "/rpm/upstreamKeys" {
				t.Fatalf("upstream-signatures of %s: %d %s", repo, a.Status, a.Body)
			}
			return body.UncheckedRoots
		}
		e.create("rpm-unchecked", 600)
		if got := unchecked("rpm-unchecked"); len(got) != 0 {
			t.Errorf("before any fill: %v, want none", got)
		}
		e.setupSays("rpm-unchecked", "If the upstream signs its metadata, nothing checks that signature")
		if a := e.get("rpm-unchecked", repoMD); a.Status != http.StatusOK {
			t.Fatalf("repomd.xml: %d %s", a.Status, a.Body)
		}
		gets, ascGets := e.gets(repoMD), e.gets(repoMD+".asc")
		if got := unchecked("rpm-unchecked"); !slices.Equal(got, []string{rpmstub.Root}) {
			t.Errorf("after the fill: %v, want [%s]", got, rpmstub.Root)
		}
		if e.gets(repoMD) != gets || e.gets(repoMD+".asc") != ascGets {
			t.Error("the read asked the upstream")
		}
		e.setupSays("rpm-unchecked", "The upstream signs its metadata, but this repository holds no key")
		e.create("rpm-checked", 600, "a")
		if a := e.get("rpm-checked", repoMD); a.Status != http.StatusOK {
			t.Fatalf("repomd.xml with keys: %d %s", a.Status, a.Body)
		}
		if got := unchecked("rpm-checked"); len(got) != 0 {
			t.Errorf("with keys: %v, want none", got)
		}
		e.setupSays("rpm-checked", "")
	})

	t.Run("R-RPM-018 the connection test verifies repomd.xml with the keys", func(t *testing.T) {
		e := e.at(t)
		connectionTest(e)
	})

	t.Run("R-CUR-007 a first lookup names the root a read of the index takes, whose run parses the primary once", func(t *testing.T) {
		e := e.at(t)
		e = e.alone()
		e.readIndex(libfoo.Name)
	})

	t.Run("R-RPM-018 an offline remote answers the shadowing check from what it stores", func(t *testing.T) {
		e := e.at(t)
		e = e.alone()
		e.offlineNames(libfoo, libbar)
	})

	t.Run("R-RPM-018 another upstream address drops the roots with the update, and what the one before answered is not stored", func(t *testing.T) {
		e := e.at(t)
		e.moved048()
	})

	t.Run("R-RPM-018 the record of a missing root is as old as the upstream's answer", func(t *testing.T) {
		e := e.at(t)
		e.askedRoot()
	})

	t.Run("R-RPM-018 the names parsed before stay until the parse of a renewed repomd.xml ended", func(t *testing.T) {
		e := e.at(t)
		e.renewedNames()
	})

	t.Run("R-RPM-018 a package the parse leaves out counts for the shadowing check by its name", func(t *testing.T) {
		e := e.at(t)
		e.leftOutNames()
	})
}

// askedRoot holds the record of a root the upstream lacks to the time its 404 was asked (Q-RPM-70, Q-REPO-206350). One the job makes from the
// negative entry carries the time of the answer that remembers. A record counts for the period of a missing file from its asking, and an
// invalidation covers one asked before it or within the 5 s a replica's clock may differ. Of two records the one asked later stays. Under
// 1 s, one request to the stub, no data.
func (e *env) askedRoot() {
	t := e.t
	t.Helper()
	const key, nowhere = "rpm-asked", "nowhere"
	e.create(key, 600, "a")
	id := e.number(key, `r.id FROM repositories r JOIN project p ON p.id = r.project_id`)
	port, ok := e.r.App.FormatHost().FormatData("rpm").(*rpmdata.Store)
	if !ok {
		t.Fatal("the replica has no data port of the RPM format")
	}
	if a := e.get(key, nowhere+"/repodata/repomd.xml"); a.Status != http.StatusNotFound {
		t.Fatalf("%d %.200s", a.Status, a.Body)
	}
	answered := time.Now().UnixMicro()
	ask := formats.NameQuery{Remote: formats.RepoRef{ID: id, Format: "rpm"}, Name: "acme-nowhere", ViaSettings: json.RawMessage(`{"paths":["` + nowhere + `"]}`)}
	recorded := func() int64 {
		return e.st.Number(`SELECT COALESCE(max((extract(epoch FROM checked_at) * 1000000)::bigint), 0)::bigint FROM rpm_remote_absent_roots WHERE repo_id = $1`, id)
	}
	testenv.WaitFor(t, "the job to record the root", 30*time.Second, func() bool { return e.st.NameAnswer(e.r, ask) == testenv.NameNotServed })
	if at := recorded(); at == 0 || at > answered {
		t.Errorf("the root is recorded as of %d, want the time of the answer, before %d", at, answered)
	}
	e.st.Exec(`DELETE FROM rpm_remote_absent_roots WHERE repo_id = $1`, id)

	now := time.Now()
	e.st.Exec(`INSERT INTO remote_cache_invalidations (repo_id, prefix, scope, created_at) VALUES ($1, '', 'all', $2)`, id, now.Add(-10*time.Second))
	for _, c := range []struct {
		age  time.Duration // of the asking
		want int
	}{{24 * time.Hour, 0}, {11 * time.Second, 0}, {6 * time.Second, 0}, {4 * time.Second, 1}, {11 * time.Second, 1}} {
		if err := port.MarkRemoteRootAbsent(t.Context(), id, e.srv.URL+"/", nowhere, now.Add(-c.age)); err != nil {
			t.Fatal(err)
		}
		// The data port's question, which queues no fetch that would write the record anew.
		if got, err := port.RemoteRootsParsed(t.Context(), id, []string{nowhere}, ""); err != nil || len(got) != c.want {
			t.Errorf("asked %s before, an invalidation 10 s before: %+v %v, want %d records that count", c.age, got, err, c.want)
		}
	}
}

// moved048 gives a remote whose root is parsed, and of which another root is recorded absent, another upstream address (R-REPO-048,
// Q-REPO-85600): the check says nothing of either root any more, no row of the address before is left, and a pair and an absence of that
// address which arrive afterwards record nothing, the pair answered with 503 for a new try. About 0.3 s, the stub's tree.
func (e *env) moved048() {
	t := e.t
	t.Helper()
	const key, nowhere = "rpm-moved", "nowhere"
	ctx, before := context.Background(), e.srv.URL+"/"
	e.create(key, 600, "a")
	if a := e.get(key, repoMD); a.Status != http.StatusOK {
		t.Fatalf("repomd.xml: %d %.200s", a.Status, a.Body)
	}
	e.parsed(key, 3)
	id := e.number(key, `r.id FROM repositories r JOIN project p ON p.id = r.project_id`)
	port, ok := e.r.App.FormatHost().FormatData("rpm").(*rpmdata.Store)
	if !ok {
		t.Fatal("the replica has no data port of the RPM format")
	}
	if err := port.MarkRemoteRootAbsent(ctx, id, before, nowhere, time.Now()); err != nil {
		t.Fatal(err)
	}
	pair, found, err := port.RemoteRoot(ctx, nil, id, rpmstub.Root)
	if err != nil || !found {
		t.Fatalf("the stored root: %v %v", found, err)
	}
	ask := func(root string) formats.NameQuery {
		return formats.NameQuery{Remote: formats.RepoRef{ID: id, Format: "rpm"}, Name: "acme-nowhere", ViaSettings: json.RawMessage(`{"paths":["` + root + `"]}`)}
	}
	if got := e.st.NameAnswer(e.r, ask(nowhere)); got != testenv.NameNotServed {
		t.Fatalf("a root the upstream does not serve: %s, want %s", got, testenv.NameNotServed)
	}
	e.st.NamesAfterHeader(e.r, e.admin, key, func() string { return e.st.NameAnswer(e.r, ask(nowhere)) })
	e.st.NamesAfterMove(e.r, e.admin, key, ask(rpmstub.Root), testenv.NameNotServed,
		func() testenv.Answer { return e.get(key, rpmstub.Packages[0].File()) })
	if err := port.MarkRemoteRootAbsent(ctx, id, before, nowhere, time.Now()); err != nil {
		t.Fatal(err)
	}
	if stored, err := port.PutRemoteRoot(ctx, nil, id, before, pair); stored || errs.KindOf(err) != errs.Unavailable {
		t.Errorf("a pair of the address before: stored %v, %v; want it refused as unavailable", stored, err)
	}
	if got := e.st.NameAnswer(e.r, ask(nowhere)); got != testenv.NameUnknown {
		t.Errorf("a root the upstream before did not serve: %s, want %s", got, testenv.NameUnknown)
	}
	if n := e.st.Number(`SELECT (SELECT count(*) FROM rpm_remote_roots WHERE repo_id = $1) + (SELECT count(*) FROM rpm_remote_absent_roots WHERE repo_id = $1)
		+ (SELECT count(*) FROM rpm_remote_packages WHERE repo_id = $1)`, id); n != 0 {
		t.Errorf("%d rows of the address before", n)
	}
	// The parse takes the upstream of the check's fills, which reads a remote that a change enables (Q-REPO-142090), not Background.
	args, err := json.Marshal(rpmdata.RemoteParseArgs{RepoID: id})
	if err != nil {
		t.Fatal(err)
	}
	if err := (&rpmdata.RemoteParse{Store: port, Fills: noFills{}}).Run(ctx, &jobs.Run{Job: jobs.Job{ID: "it", Args: args}}); !errors.Is(err, errNoFills) {
		t.Errorf("the parse ends with %v, want the error of its Fills", err)
	}
}

// noFills is the upstream of the check's fills that no run gets.
type noFills struct{}

var errNoFills = errors.New("no upstream for a fill")

func (noFills) Upstream(context.Context, int64, string) (discover.Upstream, error) {
	return nil, errNoFills
}

// expiredKeys is R-RPM-017's case of an archive that no longer changes: the stub's repomd.xml with a signature by a key that has expired
// since, dated while the key was valid. A remote that trusts the key refuses the pair; told to accept expired keys it serves the pair and
// carries the warning; without the setting again it refuses the pair it stores. One pair of about 3 KB.
func expiredKeys(e *env) {
	t := e.t
	const day = 24 * time.Hour
	created := time.Now().Add(-1000 * day)
	old := openpgptest.SignerOf(t, "Vendor 2022", "keys@example.com", created, 365*day)
	md := e.stub.File(repoMD)
	asc := old.Detached(t, md, created.Add(100*day))
	c := *e
	c.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/"+repoMD+".asc" {
			_, _ = w.Write(asc)
			return
		}
		e.stub.ServeHTTP(w, r)
	}))
	t.Cleanup(c.srv.Close)
	accept := func(on bool) testenv.Answer {
		t.Helper()
		a := c.st.Do(c.r, http.MethodPatch, reposPath+"/rpm-archive", c.admin, map[string]any{"rpm": map[string]any{"acceptExpiredKeys": on}},
			"Content-Type", "application/merge-patch+json", "If-Match", "*")
		if a.Status != http.StatusOK {
			t.Fatalf("acceptExpiredKeys %t: %d %s", on, a.Status, a.Body)
		}
		return a
	}

	a := c.api(http.MethodPost, reposPath, map[string]any{
		"key": "rpm-archive", "class": "remote", "format": "rpm", "remote": map[string]any{"url": c.srv.URL + "/"},
		"rpm": map[string]any{"upstreamKeys": old.Public + e.stub.KeyArmored("b")},
	})
	if a.Status != http.StatusCreated {
		t.Fatalf("create: %d %s", a.Status, a.Body)
	}
	refused(t, c.get("rpm-archive", repoMD), "rpm_upstream_signature_invalid")
	if a := accept(true); !strings.Contains(string(a.Body), "rpm_expired_keys_accepted") {
		t.Errorf("no warning rpm_expired_keys_accepted: %s", a.Body)
	}
	testenv.WaitFor(t, "the pair served with the setting", 5*time.Second, func() bool {
		a := c.get("rpm-archive", repoMD)
		return a.Status == http.StatusOK && bytes.Equal(a.Body, md)
	})
	accept(false)
	testenv.WaitFor(t, "the stored pair refused without the setting", 5*time.Second, func() bool {
		return c.get("rpm-archive", repoMD).Status == http.StatusBadGateway
	})
}

// offlineNames asks the format's shadowing check of two remotes that are offline (R-RPM-018, Q-RPM-200, Q-RPM-201). One stores nothing of
// the root: a name is not served, and a parse queued before it went offline records nothing of the root, which online is unknown again.
// The other holds libbar's file, its snapshot and its primary, whose rows are gone (by statement, the state before a parse): the held
// name is served, libfoo is unknown until the parse, which needs no request, and then served, and a name the primary does not list is
// not. About 0.6 s, the stub's tree (repomd.xml and a primary of under 2 KB, one package).
func (e *env) offlineNames(libfoo, libbar rpmstub.Package) {
	t := e.t
	t.Helper()
	ctx := context.Background()
	host := e.r.App.FormatHost()
	port, ok := host.FormatData("rpm").(rpmformat.RemoteStore)
	if !ok {
		t.Fatal("the data port has no remote part")
	}
	create := func(key string) formats.NameQuery {
		e.create(key, 600, "a")
		return formats.NameQuery{
			Remote:      formats.RepoRef{ID: e.number(key, `r.id FROM repositories r JOIN project p ON p.id = r.project_id`)},
			ViaSettings: json.RawMessage(`{"paths":["` + rpmstub.Root + `"]}`),
		}
	}
	offline := func(key string) {
		t.Helper()
		a := e.st.Do(e.r, http.MethodPatch, reposPath+"/"+key, e.admin,
			map[string]any{"remote": map[string]any{"availability": map[string]any{"mode": "offline"}}},
			"Content-Type", "application/merge-patch+json", "If-Match", "*")
		if a.Status != http.StatusOK {
			t.Fatalf("set %s offline: %d %s", key, a.Status, a.Body)
		}
	}
	ask := func(q formats.NameQuery, name string, off bool) string {
		t.Helper()
		q.Name, q.Offline = name, off
		served, known, err := formattest.NameFacts(formats.RemoteCapabilities("rpm").Names.ServesName(ctx, host, q))
		switch {
		case err != nil:
			t.Fatal(err)
		case served:
			return "served"
		case known:
			return "not served"
		}
		return "unknown"
	}
	want := func(when string, q formats.NameQuery, name string, off bool, answer string) {
		t.Helper()
		if got := ask(q, name, off); got != answer {
			t.Errorf("%s, %s: %s, want %s", when, name, got, answer)
		}
	}
	settled := func(q formats.NameQuery) {
		t.Helper()
		testenv.WaitFor(t, "the parses of the remote", 10*time.Second, func() bool {
			return e.st.Number(`SELECT count(*) FROM job WHERE dedup_key = 'parse:' || $1::bigint AND kind = 'rpm-remote-parse'
				AND state IN ('queued', 'running', 'cancelling')`, q.Remote.ID) == 0
		})
	}
	unasked := func(before int) {
		t.Helper()
		if n := e.stub.Counts().Total() - before; n != 0 {
			t.Errorf("the offline remote asked the stub %d times", n)
		}
	}

	empty := create("rpm-off-empty")
	offline("rpm-off-empty")
	before := e.stub.Counts().Total()
	want("nothing stored", empty, libfoo.Name, true, "not served")
	if err := port.EnqueueRemoteParse(ctx, nil, empty.Remote.ID, []string{rpmstub.Root}); err != nil {
		t.Fatal(err)
	}
	settled(empty)
	unasked(before)
	want("after a parse that ran offline, asked online", empty, libfoo.Name, false, "unknown")

	held := create("rpm-off-held")
	for _, p := range []string{repoMD, repoMD + ".asc", libbar.File()} {
		if a := e.get("rpm-off-held", p); a.Status != http.StatusOK {
			t.Fatalf("GET %s: %d %.200s", p, a.Status, a.Body)
		}
	}
	e.parsed("rpm-off-held", 3)
	settled(held)
	offline("rpm-off-held")
	before = e.stub.Counts().Total()
	e.st.Exec(`DELETE FROM rpm_remote_packages WHERE repo_id = $1`, held.Remote.ID)
	e.st.Exec(`UPDATE rpm_remote_roots SET parsed_sha256 = NULL WHERE repo_id = $1`, held.Remote.ID)
	want("a held file, its row gone", held, libbar.Name, true, "served")
	want("a stored primary not parsed", held, libfoo.Name, true, "unknown")
	testenv.WaitFor(t, "the parse of the stored primary", 10*time.Second, func() bool { return ask(held, "absent", true) == "not served" })
	want("the parsed primary", held, libfoo.Name, true, "served")
	unasked(before)
}

// readIndex is the first lookup on a remote no client read through (remote-curation.md Q-CUR-297, Q-CUR-298): it asks the upstream
// nothing and answers 404 catalogue_not_indexed with the root a first read takes, the top of the tree for the stub's URL of no preset. A
// read of the top finds no repomd.xml in the stub's tree and fails; the read of the stub's root takes its snapshot and parses its primary
// in its run, one request each, and the lookup finds the package from the rows, again without a request; a second read asks for
// repomd.xml again, as dnf makecache does (the stub knows no validators, so it sends it whole), and fetches and parses no primary anew.
// A start of the failed top within the hour answers 409 index_read_failed with the failed row and starts nothing, and a lookup passes over
// it and names it; with again a start queues a row (remote-curation.md Q-CUR-301, Q-CUR-9860). About 1 s, the stub's tree (repomd.xml
// and a primary of under 2 KB).
func (e *env) readIndex(name string) {
	t := e.t
	t.Helper()
	e.create("rpm-first", 600, "a")
	base := reposPath + "/rpm-first"
	lookup := func() testenv.Answer {
		t.Helper()
		before := e.stub.Counts().Total()
		a := e.api(http.MethodGet, base+"/upstream/package?name="+url.QueryEscape(name), nil)
		if n := e.stub.Counts().Total() - before; n != 0 {
			t.Errorf("the lookup sent %d requests to the upstream, want none", n)
		}
		return a
	}
	if a := lookup(); a.Status != http.StatusNotFound {
		t.Fatalf("the lookup before a read: %d %s, want 404", a.Status, a.Body)
	} else if p := a.JSON(t); p["code"] != "catalogue_not_indexed" || p["indexesRead"] != false || p["index"] != "." {
		t.Fatalf("the lookup before a read: %s, want catalogue_not_indexed, indexesRead false and the index .", a.Body)
	}
	start := func(section string, again bool) testenv.Answer {
		t.Helper()
		body := map[string]any{"level": "index", "section": section}
		if again {
			body["again"] = true
		}
		return e.api(http.MethodPost, base+"/downloads", body)
	}
	readAgain := func(section string, again bool) map[string]any {
		t.Helper()
		a := start(section, again)
		if a.Status != http.StatusAccepted {
			t.Fatalf("the read of %s: %d %s", section, a.Status, a.Body)
		}
		row := a.JSON(t)["download"].(map[string]any)
		if row["index"] != true || row["name"] != section || row["version"] != "" {
			t.Fatalf("the row of the read of %s: %v", section, row)
		}
		id := row["id"].(string)
		testenv.WaitFor(t, "the read of "+section, 30*time.Second, func() bool {
			row = e.api(http.MethodGet, base+"/downloads/"+id, nil).JSON(t)
			return row["state"] == "done" || row["state"] == "failed"
		})
		return row
	}
	read := func(section string) map[string]any { t.Helper(); return readAgain(section, false) }
	failed := read(".")
	if failed["state"] != "failed" {
		t.Errorf("the read of the top of the stub's tree, which holds no repomd.xml: %v, want failed", failed)
	}
	before := e.stub.Counts().Total()
	if a := start(".", false); a.Status != http.StatusConflict {
		t.Errorf("a read of the top within the hour of its failure: %d %s, want 409", a.Status, a.Body)
	} else if p := a.JSON(t); p["code"] != "index_read_failed" || p["retryAt"] == nil || p["download"].(map[string]any)["id"] != failed["id"] {
		t.Errorf("a read of the top within the hour of its failure: %s, want index_read_failed with its row and retryAt", a.Body)
	}
	if n := e.stub.Counts().Total() - before; n != 0 {
		t.Errorf("the refused read sent %d requests to the upstream, want none", n)
	}
	// The lookup passes over the failed top and names it: no other level is left to read (Q-CUR-9860).
	if a := lookup(); a.Status != http.StatusNotFound {
		t.Errorf("the lookup after the failed read: %d %s, want 404", a.Status, a.Body)
	} else {
		p := a.JSON(t)
		levels, _ := p["failedIndexes"].([]any)
		if p["index"] != nil || len(levels) != 1 {
			t.Fatalf("the lookup after the failed read: %s, want no index and the failed top alone", a.Body)
		}
		if f, _ := levels[0].(map[string]any); f["level"] != "." || f["id"] != failed["id"] || f["retryAt"] == nil || f["failure"] == nil {
			t.Errorf("the lookup after the failed read names %v, want the top with its row, its failure and retryAt", f)
		}
	}
	if row := readAgain(".", true); row["state"] != "failed" || row["id"] == failed["id"] {
		t.Errorf("Try again of the top: %v, want a row of its own that fails again", row)
	}
	repomd, primary := e.gets(repoMD), e.gets(e.primary())
	if row := read(rpmstub.Root); row["state"] != "done" || row["files"] != 1.0 || row["stored"] != 1.0 {
		t.Fatalf("the read of %s: %v, want done with one index parsed", rpmstub.Root, row)
	}
	if n, m := e.gets(repoMD)-repomd, e.gets(e.primary())-primary; n != 1 || m != 1 {
		t.Errorf("the read fetched repomd.xml %d and the primary %d times, want once each", n, m)
	}
	if a := lookup(); a.Status != http.StatusOK {
		t.Errorf("the lookup after the read: %d %s, want the package", a.Status, a.Body)
	} else if vs, _ := a.JSON(t)["versions"].([]any); len(vs) == 0 {
		t.Errorf("the lookup after the read lists no version: %s", a.Body)
	}
	primary = e.gets(e.primary())
	if row := read(rpmstub.Root); row["state"] != "done" || row["stored"] != 0.0 {
		t.Errorf("a second read: %v, want done with nothing parsed anew", row)
	}
	if n := e.gets(e.primary()) - primary; n != 0 {
		t.Errorf("a second read fetched the primary %d times, want none: repomd.xml did not change", n)
	}
}
