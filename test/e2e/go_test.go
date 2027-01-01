//go:build e2e

package e2e

// The Go acceptance tests (formats/go.md R-GO-017, R-GO-023, Q-GO-22): the go command of go.mod on the host, with a GOPATH, module cache
// and build cache of the case's own, against a virtual repository over a local repository and a remote repository of the counting Go
// module proxy test upstream (test/gostub, deploy/dev/gostub.yaml). The stub's checksum database is sum.gostub.invalid, a name no
// resolver knows: the go command reaches it only through the virtual repository's relay. Each case is one thing the go command does that
// no cheaper tier shows:
//
//  1. `go get` of a module published to the local repository (its path in GONOSUMDB) and of the stub's module, with the credential of a
//     .netrc: the go command reads the database at the virtual repository, where GOSUMDB names it in the form of R-GO-018's snippet,
//     verifies the stub's module through the relay, and writes go.sum lines equal to the hashes Quader recorded.
//  2. The same without the .netrc: the go command fails and prints the status line and Quader's line of the 401.
//
// The protocol's sequences, the merge, the relay's refusals and every gate are the integration tier's (test/integration/golocal,
// goremote, govirtual). The set stays in the default profile; its data are two modules of one go.mod each (about 50 bytes, zips of about
// 200 bytes). docs/developer/e2e.md#the-go-tests describes the whole.

import (
	"bytes"
	"context"
	"crypto/tls"
	"io"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/test/gostub"
)

const (
	// The set's repositories: the virtual one's members are the local and the remote one, in that order, and its deploy target the
	// local one.
	goLocal, goRemote, goVirtual = "go-local", "go-remote", "go-all"
	// goSA reads and deploys on the set's repositories.
	goSA = "e2e-go"
	// goLib is the module the first case publishes to the local repository; goPrivate its prefix in GONOSUMDB.
	goLib, goPrivate = "gostub.example/acme/lib", "gostub.example/acme"
	// goSumName is the stub's checksum database (cmd/gostub -sumdb-name).
	goSumName = "sum.gostub.invalid"
)

// goEnv is the set's installation: the token, the repositories, the test upstream's control and its database's key.
type goEnv struct {
	adm   *api
	token string
	stub  *stubControl
	vkey  string // the verifier key of the stub's database, GOSUMDB
	base  string // https://localhost:<edge port>
}

func newGoEnv(t *testing.T) *goEnv {
	t.Helper()
	host, sum := os.Getenv("QUADER_E2E_GOSTUB_HOST"), os.Getenv("QUADER_E2E_GOSTUB_SUM_HOST")
	if host == "" || sum == "" {
		t.Fatal("QUADER_E2E_GOSTUB_HOST or _SUM_HOST is not set; run `deploy/dev/e2e.sh go`")
	}
	e := &goEnv{adm: adminAPI(t), base: "https://localhost:" + edgePort(t)}
	e.stub = newStubControl(t, "svc/gostub", host, "quader-gostub", 30*time.Second)
	e.vkey = strings.TrimSpace(string(e.stub.send(t, http.MethodGet, "/-/stub/sumdb-key", nil)))
	ensureSA(t, e.adm, goSA)
	ensurePolicy(t, e.adm, goSA, []string{"go-*"}, [2]any{"sa:" + goSA, []string{"read", "deploy"}})
	e.token = freshSAToken(t, e.adm, goSA, 3600, map[string]any{"inherit": true}).Token

	for _, key := range []string{goVirtual, goLocal, goRemote} {
		deleteRepository(t, e.adm, key)
	}
	// The remote checks what it fills against the stub's database and relays it (R-GO-012, R-GO-014): the setting in the form of GOSUMDB,
	// the database's host among its extra hosts.
	e.create(t, map[string]any{
		"key": goRemote, "class": "remote", "format": "go",
		"remote": map[string]any{
			"url": "https://" + host + "/", "cacheFillAction": "read",
			"extraHosts": []any{map[string]any{"pattern": sum, "sendCredentials": false}},
		},
		"go": map[string]any{"checksumDatabase": e.vkey + " https://" + sum + "/", "privatePaths": ""},
	})
	e.create(t, map[string]any{"key": goLocal, "class": "local", "format": "go"})
	e.create(t, map[string]any{
		"key": goVirtual, "class": "virtual", "format": "go",
		"virtual": map[string]any{"members": []string{goLocal, goRemote}, "deployTarget": goLocal},
	})
	goRelaysOnEveryReplica(t, e.token, goVirtual)
	return e
}

// create makes a repository of the set; one that an aborted run left was deleted before, and its deletion is a job, so a 409 is waited
// out. The repositories go with the test, the virtual one first.
func (e *goEnv) create(t *testing.T, body map[string]any) {
	t.Helper()
	key, _ := body["key"].(string)
	var r reply
	waitFor(t, "the repository "+key+" to be created", time.Minute, time.Second, func() bool {
		r = e.adm.do(http.MethodPost, reposRoute, body)
		return r.Status != 409
	})
	r.want(t, "create "+key, 201)
	t.Cleanup(func() { deleteRepository(t, e.adm, key) })
}

// goRelaysOnEveryReplica waits until each packages replica lets the token fill through the virtual repository (the bound of R-AUTHZ-028
// plus one second for the poll and the request): the virtual's `supported` of the stub's database answers 200, which needs its remote
// member and the token's right to fill it.
func goRelaysOnEveryReplica(t testing.TB, token, key string) {
	t.Helper()
	addrs, stop := packagesForwardsEvery(t)
	defer stop()
	const within = 10 * time.Second
	for i, addr := range addrs {
		a := apiAtPod(t, addr, token)
		start := time.Now()
		for {
			r := a.getOverForward("/api/go/" + repoRef(key) + "/sumdb/" + goSumName + "/supported")
			if r.Status == 200 {
				break
			}
			if time.Since(start) > within {
				t.Fatalf("replica %d: repository %s answered %s to supported after its creation, want 200 within %s (R-AUTHZ-028)", i, key, r, within)
			}
			time.Sleep(100 * time.Millisecond)
		}
	}
}

// repo is a repository's URL on the host, without the trailing slash: what GOPROXY takes.
func (e *goEnv) repo(key string) string { return e.base + "/api/go/" + repoRef(key) }

// publish uploads the zip of a module of one go.mod (gostub.Zip, the go command's zip) through the virtual repository with curl, as the
// publish snippet of R-GO-006 sends it: PUT of the zip, the token as the password of the user quader on standard input.
func (e *goEnv) publish(t testing.TB, module, v string) {
	t.Helper()
	f := filepath.Join(t.TempDir(), "module.zip")
	if err := os.WriteFile(f, gostub.Zip(module, v), 0o600); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	cmd := exec.CommandContext(ctx, "curl", "-sS", "--fail-with-body", "--cacert", cfg.caFile, "--config", "-", "-T", f,
		e.repo(goVirtual)+"/"+module+"/@v/"+v+".zip")
	cmd.Stdin = strings.NewReader(`user = "quader:` + e.token + `"` + "\n")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("curl -T of %s@%s: %v\n%s", module, v, err, out)
	}
}

// anonymous is the one line of text Quader answers an anonymous GET of a path below the virtual repository with: a 401's
// `<code>: <detail>` (Q-GO-8).
func (e *goEnv) anonymous(t testing.TB, p string) string {
	t.Helper()
	tr := &http.Transport{TLSClientConfig: &tls.Config{RootCAs: caPool(t), MinVersion: tls.VersionTLS12}}
	defer tr.CloseIdleConnections()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, e.repo(goVirtual)+"/"+p, nil)
	resp, err := (&http.Client{Transport: tr}).Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != http.StatusUnauthorized || resp.Header.Get("WWW-Authenticate") == "" {
		t.Fatalf("an anonymous GET of %s: %d %q, want 401 with a challenge", p, resp.StatusCode, b)
	}
	return strings.TrimSpace(string(b))
}

// goHashes are a version's hashes as the API describes them (R-GO-019): its h1: lines and the remote's record of the database.
type goHashes struct {
	Zip, Mod, SumDB string
}

// hashesOf reads a version's metadata through the management API, waiting up to 30 s for the version to be listed.
func (e *goEnv) hashesOf(t testing.TB, module, v string) goHashes {
	t.Helper()
	var h goHashes
	waitFor(t, "the version "+module+"@"+v+" in the API", 30*time.Second, time.Second, func() bool {
		r := e.adm.get("/api/v1/packages/lookup?format=go&name=" + url.QueryEscape(module))
		if r.Status != 200 {
			return false
		}
		var p struct {
			ID string `json:"id"`
		}
		r.JSON(t, &p)
		r = e.adm.get("/api/v1/packages/" + p.ID + "/versions/" + v)
		if r.Status != 200 {
			return false
		}
		var pv struct {
			Metadata struct {
				Hashes struct {
					Zip string `json:"zip"`
					Mod string `json:"mod"`
				} `json:"hashes"`
				SumDB struct {
					State string `json:"state"`
				} `json:"checksumDatabase"`
			} `json:"metadata"`
		}
		r.JSON(t, &pv)
		h = goHashes{Zip: pv.Metadata.Hashes.Zip, Mod: pv.Metadata.Hashes.Mod, SumDB: pv.Metadata.SumDB.State}
		return h.Zip != ""
	})
	return h
}

// ── the go command in a home of its own ─────────────────────────────────────

// goHome is a home of the go command's own: a new module in a directory of the test, its GOPATH, module cache and build cache there,
// nothing of the host's Go settings, and nothing that names proxy.golang.org or sum.golang.org.
type goHome struct {
	dir, gopath string
	env         []string
}

// home is a home whose GOPROXY is the virtual repository and whose GOSUMDB is the stub's database at the virtual repository's relay, the
// form of R-GO-018's snippet with the stub's key in place of sum.golang.org (Q-GO-43); with netrc, its NETRC file holds the token as the
// password of the user quader for the edge's host and port, the line of R-GO-018's snippet.
func (e *goEnv) home(t *testing.T, netrc bool) *goHome {
	t.Helper()
	dir := t.TempDir()
	for _, d := range []string{"tmp", "config", "mod"} {
		if err := os.MkdirAll(filepath.Join(dir, d), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	rc := filepath.Join(dir, "netrc")
	if netrc {
		line := "machine localhost:" + edgePort(t) + " login quader password " + e.token + "\n"
		if err := os.WriteFile(rc, []byte(line), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	gopath := filepath.Join(dir, "gopath")
	h := &goHome{dir: filepath.Join(dir, "mod"), gopath: gopath, env: []string{
		"PATH=" + os.Getenv("PATH"), "HOME=" + dir, "TMPDIR=" + filepath.Join(dir, "tmp"), "XDG_CONFIG_HOME=" + filepath.Join(dir, "config"),
		"GOENV=off", "GOWORK=off", "GOTOOLCHAIN=local", "GOFLAGS=-modcacherw", "CGO_ENABLED=0",
		"GOPATH=" + gopath, "GOMODCACHE=" + filepath.Join(gopath, "pkg", "mod"), "GOCACHE=" + filepath.Join(dir, "cache"),
		"SSL_CERT_FILE=" + cfg.caFile, "NETRC=" + rc,
		"GOPROXY=" + e.repo(goVirtual), "GOSUMDB=" + e.vkey + " " + e.repo(goVirtual) + "/sumdb/" + goSumName, "GONOSUMDB=" + goPrivate,
	}}
	h.must(t, "mod", "init", "example.com/e2e")
	return h
}

// try runs the go command with the arguments and returns its output (both streams) and the error of a non-zero exit.
func (h *goHome) try(t testing.TB, args ...string) (string, error) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	cmd := exec.CommandContext(ctx, "go", args...)
	cmd.Env, cmd.Dir = h.env, h.dir
	var out bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &out
	err := cmd.Run()
	return out.String(), err
}

// must is try that fails the test on a non-zero exit, with the command and the end of the output.
func (h *goHome) must(t testing.TB, args ...string) string {
	t.Helper()
	out, err := h.try(t, args...)
	if err != nil {
		t.Fatalf("go %s: %v\n%s", strings.Join(args, " "), err, tailLines(out, 30))
	}
	return out
}

// TestR_GO_017_R_GO_023_TheGoCommand is the two cases of R-GO-023, each in a home of its own on one installation.
//
// e2e, set go: the installation (three repositories, one token) and two cases of one go get each, about 3 s; the data are two modules of
// one go.mod each, zips of about 200 bytes.
func TestR_GO_017_R_GO_023_TheGoCommand(t *testing.T) {
	e := newGoEnv(t)
	h := e.home(t, true)
	t.Logf("%s", strings.TrimSpace(h.must(t, "version")))
	get := []string{"get", goLib + "@v1.0.0", gostub.Hello + "@v1.1.0"}

	t.Run("R-GO-002 R-GO-014 R-GO-015 R-GO-017 go get through a virtual repository, verified through its relay of the checksum database", func(t *testing.T) {
		e.publish(t, goLib, "v1.0.0")
		out := h.must(t, get...)
		sum, err := os.ReadFile(filepath.Join(h.dir, "go.sum"))
		if err != nil {
			t.Fatalf("go get wrote no go.sum: %v\n%s", err, out)
		}
		for _, m := range [][2]string{{goLib, "v1.0.0"}, {gostub.Hello, "v1.1.0"}} {
			zipHash, modHash := gostub.SumHashes(m[0], m[1])
			for _, l := range []string{m[0] + " " + m[1] + " " + zipHash, m[0] + " " + m[1] + "/go.mod " + modHash} {
				if !strings.Contains(string(sum), l+"\n") {
					t.Errorf("go.sum lacks %q:\n%s", l, sum)
				}
			}
			if got := e.hashesOf(t, m[0], m[1]); got.Zip != zipHash || got.Mod != modHash {
				t.Errorf("Quader recorded %s@%s as %+v, the go command's go.sum %s and %s", m[0], m[1], got, zipHash, modHash)
			}
		}
		if got := e.hashesOf(t, gostub.Hello, "v1.1.0").SumDB; got != "verified" {
			t.Errorf("the remote's record of %s@v1.1.0 against the database is %q, want verified", gostub.Hello, got)
		}
		// The go command keeps the newest tree of a database it checked against below GOPATH: it checked the stub's module through the
		// relay, the only way to sum.gostub.invalid.
		if _, err := os.Stat(filepath.Join(h.gopath, "pkg", "sumdb", goSumName, "latest")); err != nil {
			t.Errorf("the go command holds no tree of %s: %v\n%s", goSumName, err, out)
		}
	})

	t.Run("R-GO-002 R-GO-017 without a .netrc the go command prints Quader's 401", func(t *testing.T) {
		anon := e.home(t, false)
		out, err := anon.try(t, get...)
		t.Logf("go get without a .netrc: %v\n%s", err, out)
		line := e.anonymous(t, goLib+"/@v/v1.0.0.info")
		if err == nil || !strings.Contains(out, "401 Unauthorized") || !strings.Contains(out, "server response: "+line) {
			t.Errorf("go get without a .netrc: %v, want a failure that prints the 401 and %q:\n%s", err, line, tailLines(out, 10))
		}
	})
}
