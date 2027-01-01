//go:build integration

// Package apkremote tests what only the integration stack shows of the remote class of the apk format (formats/alpine.md R-APK-015 to
// R-APK-017) against the counting tree of test/apkstub: an index fetched once in its period and its rows written, a package checked
// against them and stored, a package whose bytes differ from its index refused with nothing stored, an index another key signs refused,
// a change of apk.upstreamKeys that verifies the stored index again, fetches one the new keys do not verify and holds a package to them, an
// OpenWrt feed signed with an ECDSA P-256 key (openwrt_test.go), the scripts of a cached package (R-APK-11560), the connection test's stage Signature with the right and a wrong key, saved and unsaved, and a first lookup that names the directory a
// read of the index takes, and that read (R-CUR-007), and another upstream address, which drops the indexes and their rows (R-REPO-048).
// The adapter's refusals, the probe's verdict, the catalogue, the mirror and the
// delivery rules are the unit tests' and the kit's (internal/formats/apk). The stub runs in the test process on plain HTTP and the installation admits its loopback
// address as an operator would; packages of about 600 bytes, indexes of under 1 KiB.
//
// What these tests do not prove, and who does: that apk installs through a remote, which is the e2e set apk's (package APK-10).
package apkremote

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/auth/scope"
	"github.com/guided-traffic/quader/internal/formats"
	_ "github.com/guided-traffic/quader/internal/formats/all"
	"github.com/guided-traffic/quader/internal/formats/apk/apktest"
	"github.com/guided-traffic/quader/internal/packages/view"
	"github.com/guided-traffic/quader/test/apkstub"
	"github.com/guided-traffic/quader/test/integration/testenv"
)

func TestMain(m *testing.M) { os.Exit(testenv.Main(m)) }

const (
	project   = testenv.DefaultProject
	reposPath = "/api/v1/projects/" + project + "/repositories"
)

// env is one installation with one replica, the stub and an administrator's token.
type env struct {
	t     *testing.T
	st    *testenv.Stack
	stub  *apkstub.Server
	srv   *httptest.Server
	r     *testenv.Replica
	admin string
}

func newEnv(t *testing.T) *env {
	t.Helper()
	stub, err := apkstub.New()
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(stub)
	t.Cleanup(srv.Close)
	e := &env{t: t, stub: stub, srv: srv}
	e.st = testenv.NewStack(t, testenv.StackOptions{Name: "apkremote", Env: []string{
		`QUADER_PROXY_OUTBOUND_ADDRESS_POLICY_ALLOW_CIDRS=["127.0.0.1/32"]`,
		"QUADER_PROXY_LOCK_POLL_INTERVAL_MS=50",
		"QUADER_API_RATE_LIMITS_ENABLED=false",
		"QUADER_VULNERABILITIES_SOURCES_OSV_MODE=off",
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

// api sends a request to the management API as the administrator.
func (e *env) api(method, path string, body any, hdr ...string) testenv.Answer {
	e.t.Helper()
	return e.st.Do(e.r, method, path, e.admin, body, hdr...)
}

// create creates a remote of the stub's tree through the service, so that the keys are checked and listed as at a save.
func (e *env) create(key string, keys ...string) {
	e.t.Helper()
	a := e.api(http.MethodPost, reposPath, map[string]any{
		"key": key, "class": "remote", "format": "apk",
		"remote": map[string]any{"url": e.srv.URL + "/"},
		"apk":    map[string]any{"upstreamKeys": e.pem(keys...)},
	})
	if a.Status != http.StatusCreated {
		e.t.Fatalf("create %s: %d %s", key, a.Status, a.Body)
	}
}

// pem is the stub keys' PEM text.
func (e *env) pem(keys ...string) string {
	var b strings.Builder
	for _, k := range keys {
		b.WriteString(e.stub.KeyPEM(k))
	}
	return b.String()
}

// get is a client's GET of a path below a repository's URL, as the administrator.
func (e *env) get(repo, p string) testenv.Answer {
	e.t.Helper()
	return e.api(http.MethodGet, "/api/apk/"+project+"/"+repo+"/"+p, nil)
}

// rows counts a table's rows of a repository.
func (e *env) rows(table, repo string) int64 {
	e.t.Helper()
	return e.st.Number(`SELECT count(*) FROM `+table+` t JOIN repositories r ON r.id = t.repo_id JOIN project p ON p.id = r.project_id
		WHERE p.key = $1 AND r.key = $2`, project, repo)
}

// gets is the number of the stub's GETs of a path.
func (e *env) gets(p string) int { return e.stub.Counts().Requests(http.MethodGet, "/"+p) }

// refused checks a 502 with the problem's code.
func refused(t *testing.T, a testenv.Answer, code string) {
	t.Helper()
	var p struct{ Code string }
	if a.Status != http.StatusBadGateway || json.Unmarshal(a.Body, &p) != nil || p.Code != code {
		t.Fatalf("got %d %s, want 502 %s", a.Status, a.Body, code)
	}
}

func TestR_APK_015_R_APK_016_ARemoteStoresWhatItsKeysAndIndexesVouchFor(t *testing.T) {
	e := newEnv(t)
	main := apkstub.MainDir + "/APKINDEX.tar.gz"
	libfoo, tool := apkstub.Packages[0], apkstub.Packages[2]

	t.Run("R-APK-015 an index is fetched once in its period and its rows are written; a package is checked and stored", func(t *testing.T) {
		e := e.at(t)
		e.create("apk-a", "a")
		for range 2 {
			if a := e.get("apk-a", main); a.Status != http.StatusOK || string(a.Body) != string(e.stub.File(main)) {
				t.Fatalf("the index: %d", a.Status)
			}
		}
		if n := e.gets(main); n != 1 {
			t.Errorf("the stub served the index %d times, want once", n)
		}
		if n := e.rows("apk_remote_entries", "apk-a"); n != 2 {
			t.Errorf("%d rows of the main directory's index, want 2", n)
		}
		for range 2 {
			if a := e.get("apk-a", libfoo.File()); a.Status != http.StatusOK || string(a.Body) != string(e.stub.File(libfoo.File())) {
				t.Fatalf("the package: %d %.200s", a.Status, a.Body)
			}
		}
		if n := e.gets(libfoo.File()); n != 1 {
			t.Errorf("the stub served the package %d times, want once", n)
		}
		// A package of a directory whose index the remote has not read: the index is fetched first, then the package. The index compresses
		// better than a package may, and is read by its sizes (Q-APK-16630).
		if err := e.stub.Repeat(200); err != nil {
			t.Fatal(err)
		}
		if a := e.get("apk-a", tool.File()); a.Status != http.StatusOK {
			t.Fatalf("a package before its index: %d %.200s", a.Status, a.Body)
		}
		if e.gets(apkstub.CommunityDir+"/APKINDEX.tar.gz") != 1 || e.rows("apk_packages", "apk-a") != 2 {
			t.Errorf("the community index was read %d times; %d packages stored", e.gets(apkstub.CommunityDir+"/APKINDEX.tar.gz"), e.rows("apk_packages", "apk-a"))
		}
	})

	t.Run("R-APK-11560 the page of a cached package names its scripts", func(t *testing.T) {
		e := e.at(t)
		scripted := apkstub.Package{Dir: apkstub.CommunityDir, Name: "scripted", Version: "1.0-r0"}
		if err := e.stub.Add(scripted, apktest.Build(apktest.Spec{
			Name: scripted.Name, Version: scripted.Version, Arch: "x86_64", Scripts: []apktest.Script{{Name: ".post-install", Body: "echo ready\n"}},
		}), true); err != nil {
			t.Fatal(err)
		}
		e.create("apk-scripts", "a")
		if a := e.get("apk-scripts", scripted.File()); a.Status != http.StatusOK {
			t.Fatalf("the package: %d %.200s", a.Status, a.Body)
		}
		page := "/api/v1/packages/" + url.PathEscape(view.ID("apk", scripted.Name)) + "/versions/" + scripted.Version
		runs, err := json.Marshal(e.api(http.MethodGet, page, nil).JSON(t)["runs"])
		if err != nil || string(runs) != `[{"kind":"install-scripts","names":["post-install"]}]` {
			t.Errorf("the version runs %s, %v", runs, err)
		}
		items, err := json.Marshal(e.api(http.MethodGet, page+"/scripts", nil).JSON(t)["items"])
		if err != nil || !strings.Contains(string(items), `"text":"echo ready\n"`) {
			t.Errorf("its scripts are %s, %v", items, err)
		}
	})

	t.Run("R-APK-015 a package whose bytes differ from its index is refused and nothing is stored", func(t *testing.T) {
		e := e.at(t)
		e.create("apk-forged", "a")
		if err := e.stub.Forge(true); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = e.stub.Forge(false) })
		refused(t, e.get("apk-forged", libfoo.File()), "apk_identity_mismatch")
		if n := e.rows("apk_packages", "apk-forged"); n != 0 {
			t.Errorf("%d packages stored", n)
		}
	})

	t.Run("R-APK-016 an index another key signs is refused and not stored", func(t *testing.T) {
		e := e.at(t)
		e.create("apk-b", "b")
		refused(t, e.get("apk-b", main), "apk_upstream_signature_invalid")
		if n := e.rows("apk_remote_indexes", "apk-b"); n != 0 {
			t.Errorf("%d indexes recorded", n)
		}
	})

	t.Run("R-APK-015 an OpenWrt feed signed with an ECDSA P-256 key is passed through", func(t *testing.T) {
		e := e.at(t)
		openwrtFeed(t, e)
	})

	t.Run("R-APK-016 a change of the keys verifies the stored index again and fetches one they do not verify", func(t *testing.T) {
		e := e.at(t)
		e.create("apk-change", "a")
		e.stub.ResetCounts()
		if a := e.get("apk-change", main); a.Status != http.StatusOK {
			t.Fatalf("the index: %d", a.Status)
		}
		patch := func(keys ...string) {
			t.Helper()
			a := e.api(http.MethodPatch, reposPath+"/apk-change", map[string]any{"apk": map[string]any{"upstreamKeys": e.pem(keys...)}},
				"Content-Type", "application/merge-patch+json", "If-Match", "*")
			if a.Status != http.StatusOK {
				t.Fatalf("the change of the keys: %d %s", a.Status, a.Body)
			}
		}
		patch("b")
		testenv.WaitFor(t, "the stored index refused under the key b", 10*time.Second, func() bool { return e.get("apk-change", main).Status == http.StatusBadGateway })
		for range 3 {
			refused(t, e.get("apk-change", main), "apk_upstream_signature_invalid")
		}
		// The stored index was fetched again, and once more before the replica remembers that it refuses these bytes (Q-REPO-744).
		asked := e.gets(main)
		if asked < 2 || asked > 3 {
			t.Errorf("the stub served the main index %d times, want it asked again after the change and not by every request", asked)
		}
		// A package no request stored yet is held to the keys too, and the upstream is not asked for it (Q-APK-71250).
		refused(t, e.get("apk-change", libfoo.File()), "apk_upstream_signature_invalid")
		if n := e.gets(libfoo.File()); n != 0 {
			t.Errorf("the stub served the package %d times, want it not asked for", n)
		}
		patch("b", "a")
		testenv.WaitFor(t, "the stored index served under the keys b and a", 10*time.Second, func() bool { return e.get("apk-change", main).Status == http.StatusOK })
		if n := e.gets(main); n != asked {
			t.Errorf("the stub served the main index %d times, want %d: keys that verify the stored bytes cost no fetch", n, asked)
		}
		// The upstream signs with the key b now: the index of the key a is within its period, and the new one is served at once (Q-APK-22661).
		if err := e.stub.SignWith("b"); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = e.stub.SignWith("a") })
		patch("b")
		testenv.WaitFor(t, "the index the key b signed", 10*time.Second, func() bool {
			a := e.get("apk-change", main)
			return a.Status == http.StatusOK && string(a.Body) == string(e.stub.File(main))
		})
		for range 2 {
			if a := e.get("apk-change", main); a.Status != http.StatusOK {
				t.Errorf("the index the key b signed: %d %s", a.Status, a.Body)
			}
		}
		if n := e.gets(main); n != asked+1 {
			t.Errorf("the stub served the main index %d times, want %d: the new index is fetched once", n, asked+1)
		}
		if a := e.get("apk-change", libfoo.File()); a.Status != http.StatusOK || e.gets(libfoo.File()) != 1 {
			t.Errorf("the package by the index the key b signed: %d %.200s", a.Status, a.Body)
		}
	})

	t.Run("R-REPO-048 another upstream address drops the indexes and their rows with the update", func(t *testing.T) {
		e := e.at(t)
		e.create("apk-moved", "a")
		if a := e.get("apk-moved", main); a.Status != http.StatusOK {
			t.Fatalf("the index: %d", a.Status)
		}
		id := e.st.Number(`SELECT id FROM repositories WHERE key = 'apk-moved'`)
		e.st.NamesAfterMove(e.r, e.admin, "apk-moved", formats.NameQuery{
			Remote: formats.RepoRef{ID: id, Format: "apk"}, Name: libfoo.Name, Path: libfoo.File(),
		}, testenv.NameServed, func() testenv.Answer { return e.get("apk-moved", tool.File()) })
		if n := e.rows("apk_remote_indexes", "apk-moved") + e.rows("apk_remote_entries", "apk-moved"); n != 0 {
			t.Errorf("%d rows of the index of the address before", n)
		}
	})

	t.Run("R-CUR-007 a first lookup names the directory a read of the index takes, whose run reads its index once", func(t *testing.T) {
		e := e.at(t)
		e.readIndex(libfoo.Name)
	})
}

// readIndex is the first lookup on a remote no client read through (remote-curation.md Q-CUR-297, Q-CUR-298): it asks the upstream
// nothing and answers 404 catalogue_not_indexed with the directory a first read takes, the one the format's probe asks for the stub's URL
// of no preset (latest-stable/main/x86_64). The read takes the directory's APKINDEX.tar.gz through the upstream, one request, and its
// fill writes the rows the lookup then finds the package in, again without a request; a second read asks for the index again, once, as
// apk update does (the stub knows no validators, so it sends it whole), and stores nothing anew. About 1 s, the stub's index of under
// 1 KiB.
func (e *env) readIndex(name string) {
	t := e.t
	t.Helper()
	e.create("apk-first", "a")
	base := reposPath + "/apk-first"
	lookup := func() testenv.Answer {
		t.Helper()
		before := e.stub.Counts().Total()
		a := e.api(http.MethodGet, base+"/upstream/package?name="+name, nil)
		if n := e.stub.Counts().Total() - before; n != 0 {
			t.Errorf("the lookup sent %d requests to the upstream, want none", n)
		}
		return a
	}
	if a := lookup(); a.Status != http.StatusNotFound {
		t.Fatalf("the lookup before a read: %d %s, want 404", a.Status, a.Body)
	} else if p := a.JSON(t); p["code"] != "catalogue_not_indexed" || p["indexesRead"] != false || p["index"] != apkstub.LatestDir {
		t.Fatalf("the lookup before a read: %s, want catalogue_not_indexed, indexesRead false and the index %s", a.Body, apkstub.LatestDir)
	}
	read := func() map[string]any {
		t.Helper()
		a := e.api(http.MethodPost, base+"/downloads", map[string]any{"level": "index", "section": apkstub.LatestDir})
		if a.Status != http.StatusAccepted {
			t.Fatalf("the read: %d %s", a.Status, a.Body)
		}
		row := a.JSON(t)["download"].(map[string]any)
		if row["index"] != true || row["name"] != apkstub.LatestDir || row["version"] != "" {
			t.Fatalf("the row of the read: %v", row)
		}
		id := row["id"].(string)
		testenv.WaitFor(t, "the read", 30*time.Second, func() bool {
			row = e.api(http.MethodGet, base+"/downloads/"+id, nil).JSON(t)
			return row["state"] == "done" || row["state"] == "failed"
		})
		return row
	}
	index := apkstub.LatestDir + "/APKINDEX.tar.gz"
	before := e.gets(index)
	if row := read(); row["state"] != "done" || row["files"] != 1.0 || row["stored"] != 1.0 {
		t.Fatalf("the read: %v, want done with one index stored", row)
	}
	if n := e.gets(index) - before; n != 1 {
		t.Errorf("the read fetched the index %d times, want once", n)
	}
	if a := lookup(); a.Status != http.StatusOK {
		t.Errorf("the lookup after the read: %d %s, want the package", a.Status, a.Body)
	} else if vs, _ := a.JSON(t)["versions"].([]any); len(vs) == 0 {
		t.Errorf("the lookup after the read lists no version: %s", a.Body)
	}
	before = e.gets(index)
	if row := read(); row["state"] != "done" || row["stored"] != 0.0 {
		t.Errorf("a second read: %v, want done with nothing stored anew", row)
	}
	if n := e.gets(index) - before; n != 1 {
		t.Errorf("a second read asked for the index %d times, want once", n)
	}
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
	Offer *struct {
		Setting string   `json:"setting"`
		Values  []string `json:"values"`
	} `json:"offer"`
}

// signatureOf is the stage Signature of a connection test.
func signatureOf(t *testing.T, a testenv.Answer) stage { return stageOf(t, a, "signature") }

// stageOf reads a stage of a connection test's stream, whose event done carries the whole result (R-UI-288).
func stageOf(t *testing.T, a testenv.Answer, name string) stage {
	t.Helper()
	_, done, ok := strings.Cut(string(a.Body), "event: done\ndata: ")
	var res struct{ Stages []stage }
	if a.Status != http.StatusOK || !ok || json.Unmarshal([]byte(strings.SplitN(done, "\n", 2)[0]), &res) != nil {
		t.Fatalf("the connection test: %d %s", a.Status, a.Body)
	}
	for _, s := range res.Stages {
		if s.Name == name {
			return s
		}
	}
	t.Fatalf("no stage %s: %s", name, a.Body)
	return stage{}
}

func TestR_APK_017_TheConnectionTestVerifiesTheIndexWithTheKeys(t *testing.T) {
	e := newEnv(t)
	unsaved := func(keys ...string) testenv.Answer {
		return e.api(http.MethodPost, "/api/v1/projects/"+project+"/upstream-tests",
			map[string]any{"format": "apk", "remote": map[string]any{"url": e.srv.URL + "/"}, "settings": map[string]any{"upstreamKeys": e.pem(keys...)}})
	}
	if s := signatureOf(t, unsaved("b", "a")); s.State != "passed" || len(s.Facts) == 0 || s.Facts[0].Name != "signedBy" || s.Facts[0].Value != "apkstub-a.rsa.pub (RSA 2048)" {
		t.Errorf("the right key: %+v", s)
	}
	if s := signatureOf(t, unsaved("b")); s.State != "failed" || s.Reason != "apk_upstream_signature_invalid" {
		t.Errorf("a wrong key: %+v", s)
	}
	e.create("apk-saved", "a")
	if s := signatureOf(t, e.api(http.MethodPost, reposPath+"/apk-saved/upstream-test", map[string]any{})); s.State != "passed" {
		t.Errorf("the saved remote: %+v", s)
	}
	if n := e.gets(apkstub.LatestDir + "/APKINDEX.tar.gz"); n != 3 {
		t.Errorf("the stub served the probe's index %d times, want once per test", n)
	}
}

// TestR_APK_017_TheConnectionTestReadsTheTreesDirectories: an address that ends at a repository of the tree has x86_64 alone. The test of a
// form that names the directory verifies its index; the test of one that names none finds it below the address and offers it for
// apk.directories (Q-APK-108080). About a second, kilobytes.
func TestR_APK_017_TheConnectionTestReadsTheTreesDirectories(t *testing.T) {
	e := newEnv(t)
	repository := strings.TrimSuffix(apkstub.LatestDir, "x86_64")
	test := func(directories ...string) testenv.Answer {
		settings := map[string]any{"upstreamKeys": e.pem("a")}
		if len(directories) > 0 {
			settings["directories"] = directories
		}
		return e.api(http.MethodPost, "/api/v1/projects/"+project+"/upstream-tests",
			map[string]any{"format": "apk", "remote": map[string]any{"url": e.srv.URL + "/" + repository}, "settings": settings})
	}
	named := test("x86_64")
	if s := signatureOf(t, named); s.State != "passed" {
		t.Errorf("the named directory's index: %+v", s)
	}
	if s := stageOf(t, named, "directories"); s.State != "passed" || s.Offer != nil || len(s.Facts) != 1 || s.Facts[0].Name != "directoryFound" || s.Facts[0].Value != "x86_64" {
		t.Errorf("the named directory: %+v", s)
	}
	if s := stageOf(t, test(), "directories"); s.State != "passed" || s.Offer == nil || s.Offer.Setting != "/apk/directories" || !slices.Equal(s.Offer.Values, []string{"x86_64"}) {
		t.Errorf("no directory named: %+v, want x86_64 offered", s)
	}
}
