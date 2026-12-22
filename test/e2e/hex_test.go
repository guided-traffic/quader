//go:build e2e

package e2e

// The Hex acceptance tests (formats/hex.md R-HEX-021, R-HEX-027, Q-HEX-38): Mix 1.20 of the official Elixir image with the Hex client and
// rebar3, one client pod (test/e2e/hexclients, deploy/dev/hex-clients.yaml) whose network policy admits the edge alone, against a private
// virtual repository over a local one and a remote of the counting stub (test/hexstub, deploy/dev/hexstub.yaml) whose deploy target is the
// local one. Each case has a HOME and projects of its own below /tmp/quader-hex, runs the virtual's snippets of R-HEX-022 as client-setup
// renders them (Mix: the variable, curl's fetch of the key file and `mix hex.repo set hexpm` with --no-oauth-exchange, HEX_API_URL of the
// publish; rebar3: the variable and its global configuration with the key), and takes the token in QUADER_TOKEN from its standard input.
// What each case shows is what a client does with Quader's answers and no cheaper tier shows:
//
//  1. Mix: `mix deps.get` and `mix hex.publish package` of acme_hello, which depends on the stub's tiny, through the virtual to its deploy
//     target; `mix hex.info` of both (a date for acme_hello, none for tiny, whose upstream names no publication time); a consumer's
//     `mix deps.get` that writes both checksums into mix.lock and reads the installs file without a credential; again with a cache, the
//     registry's 304; `mix hex.retire` and `mix hex.audit` failing on it; the stub replaces tiny's release, `mix deps.get` refuses the lock
//     and `mix deps.unlock tiny` with a `mix deps.get` takes the new checksum (`mix deps.update` checks the release it resolves against the
//     lock file it replaces, and refuses the same).
//  2. rebar3: `rebar3 get-deps` of a consumer of acme_hello writes both packages' hashes into rebar.lock, and a fetch from that lock with an
//     empty cache checks them.
//  3. Both, against a local repository of their own with the delivery by signed links on: each fetches a tarball through a 307 to the
//     object store and refuses it once its object holds other bytes (storage.md R-STOR-071, Q-HEX-57).
//
// What each client asked is read from Quader's request records (R-OPS-010) of the packages replicas, not from the clients' words. The
// classes, the merges, the checks, the bounds and the refusals are the integration tier's (test/integration/hexlocal, hexremote,
// hexvirtual). The data are two packages of one module, a few hundred bytes each: acme_hello, which Mix builds, and the stub's tiny in two
// builds of one release. docs/developer/e2e.md#the-hex-tests describes the whole.

import (
	"archive/tar"
	"bufio"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"os/exec"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/formats/hex/hextest"
	"github.com/guided-traffic/quader/test/hexstub"
)

const (
	// The set's repositories: hexVirtual's deploy target is hexLocal; hexLinks is the local repository of the case of the signed links.
	hexLocal, hexRemote, hexVirtual, hexLinks = "hex-local", "hex-remote", "hex-all", "hex-links"
	// hexSA reads and deploys on the set's repositories; its token is the clients' credential.
	hexSA = "e2e-hex"
	// hexPkg is the package the set publishes with Mix; it depends on the stub's hexstub.E2EPackage.
	hexPkg, hexVer = "acme_hello", "1.0.0"
	// hexWork is the directory of the cases in the pod: each case has its own below it, its HOME included.
	hexWork = "/tmp/quader-hex"
	// hexCA is the stack's CA in the pod: Mix reads it from HEX_CACERTS_PATH of the pod, rebar3 from ssl_cacerts_path of its global
	// configuration, which a site with a private CA adds to the setup's.
	hexCA = "/etc/quader-ca/ca.crt"
)

// hexPod is the clients' pod and its namespace; a missing setting is a failure, never a skip.
func hexPod(t testing.TB) (ns, pod string) {
	t.Helper()
	prefix, ns := os.Getenv("QUADER_E2E_HEX_CLIENTS_POD_PREFIX"), os.Getenv("QUADER_E2E_HEX_CLIENTS_NAMESPACE")
	if prefix == "" || ns == "" {
		t.Fatal("QUADER_E2E_HEX_CLIENTS_POD_PREFIX or _NAMESPACE is not set; run `deploy/dev/e2e.sh hex-clients`")
	}
	return ns, prefix + "mix"
}

// hexTry runs a shell script in the clients' pod and returns its output (both streams) and the error of a non-zero exit. A token reaches
// the script on its standard input as QUADER_TOKEN, the reference of the setup's snippets, and as HEX_REPOS_KEY and HEX_API_KEY, which the
// snippets export from it (R-HEX-022) and a later script of a case reads without them; never on a command line. It stands as <token> in the
// output, so no log of the set holds one.
func hexTry(t testing.TB, token, script string) (string, error) {
	t.Helper()
	ns, pod := hexPod(t)
	pre := ""
	var stdin io.Reader
	if token != "" {
		pre = "read -r QUADER_TOKEN; export QUADER_TOKEN HEX_REPOS_KEY=\"$QUADER_TOKEN\" HEX_API_KEY=\"$QUADER_TOKEN\"\n"
		stdin = strings.NewReader(token + "\n")
	}
	args := []string{"--context", cfg.kubeContext, "-n", ns, "exec", "-c", "client"}
	if stdin != nil {
		args = append(args, "-i")
	}
	args = append(args, pod, "--", "sh", "-c", pre+script)
	ctx, cancel := context.WithTimeout(context.Background(), 4*time.Minute)
	defer cancel()
	cmd := exec.CommandContext(ctx, "kubectl", args...)
	var out bytes.Buffer
	cmd.Stdin, cmd.Stdout, cmd.Stderr = stdin, &out, &out
	err := cmd.Run()
	if token == "" {
		return out.String(), err
	}
	return strings.ReplaceAll(out.String(), token, "<token>"), err
}

// hexMust is hexTry that fails the test on a non-zero exit, with the script and the end of the output.
func hexMust(t testing.TB, token, script string) string {
	t.Helper()
	out, err := hexTry(t, token, script)
	if err != nil {
		t.Fatalf("%v\n%s\n%s", err, script, tailLines(out, 40))
	}
	return out
}

// hexCase is the start of a case's script: an empty directory of its own with HOME below it. The script stops at its first failed command.
func hexCase(name string) string {
	d := hexWork + "/" + name
	return "set -e\nrm -rf " + d + " && mkdir -p " + d + "/home && cd " + d + "\n" + hexIn(name)
}

// hexIn is the environment of a case's directory, for a later script of the same case: its HOME and its directory.
func hexIn(name string) string {
	d := hexWork + "/" + name
	return "set -e\nexport HOME=" + d + "/home\ncd " + d + "\n"
}

// hexFile is a shell line that writes content to the file path (~ is the case's HOME), verbatim.
func hexFile(path, content string) string {
	return "cat >" + path + " <<'QUADER_EOF'\n" + content + "QUADER_EOF\n"
}

// hexURL is a repository's URL as the setup names it, through the pod's forwarder: without a trailing slash, as Hex names a repository.
func hexURL(t testing.TB, key string) string {
	t.Helper()
	return "https://localhost:" + edgePort(t) + "/api/hex/" + repoRef(key)
}

// hexSum is the SHA-256 of bytes in lower-case hex, as mix.lock writes the outer checksum.
func hexSum(b []byte) string {
	s := sha256.Sum256(b)
	return hex.EncodeToString(s[:])
}

// hexInner is the inner checksum of a tarball, its CHECKSUM member in lower case, as mix.lock writes it.
func hexInner(t testing.TB, file []byte) string {
	t.Helper()
	tr := tar.NewReader(bytes.NewReader(file))
	for {
		h, err := tr.Next()
		if errors.Is(err, io.EOF) {
			t.Fatal("the tarball has no CHECKSUM")
		}
		if err != nil {
			t.Fatal(err)
		}
		if h.Name == "CHECKSUM" {
			b, err := io.ReadAll(tr)
			if err != nil {
				t.Fatal(err)
			}
			return strings.ToLower(strings.TrimSpace(string(b)))
		}
	}
}

// TestR_HEX_021_HexClients is the smoke test of the client pod (`deploy/dev/e2e.sh hex-clients`): Elixir, Hex, rebar3 and curl are the
// releases the pins name; the pod reaches the edge's port with the edge's certificate verified against the dev CA HEX_CACERTS_PATH names; and the
// pod's network policy lets no request leave the cluster.
//
// e2e, set hex: three `kubectl exec`, the last waits out a connection timeout of 2 s; no data.
func TestR_HEX_021_HexClients(t *testing.T) {
	t.Run("R-HEX-021 Elixir, Hex, rebar3 and curl are the releases the pins name", func(t *testing.T) {
		pin := nugetPinned(t, "E2E_HEXCLIENTS_IMAGE")
		m := regexp.MustCompile(`:([0-9]+\.[0-9]+\.[0-9]+)-`).FindStringSubmatch(pin)
		if m == nil {
			t.Fatalf("the pin E2E_HEXCLIENTS_IMAGE names no Elixir release in its tag: %s", pin)
		}
		out := hexMust(t, "", hexCase("versions")+`elixir -e 'IO.puts(System.version())'; mix archive; rebar3 --version; `+
			`echo "curl $(dpkg-query -W -f '${Version}' curl)"`)
		wants := []string{
			m[1] + "\n",
			"* hex-" + nugetPinned(t, "E2E_HEXCLIENTS_HEX_VERSION") + "\n",
			"rebar " + nugetPinned(t, "E2E_HEXCLIENTS_REBAR3_VERSION") + " ",
			"curl " + nugetPinned(t, "E2E_HEXCLIENTS_CURL_VERSION") + "\n",
		}
		for _, want := range wants {
			if !strings.Contains(out, want) {
				t.Errorf("the pod's clients print no %q, the pins':\n%s", strings.TrimSpace(want), out)
			}
		}
	})
	// get is an Elixir line that reads a URL with OTP's httpc as Hex does, verifying the peer against HEX_CACERTS_PATH, and prints the status
	// or the error. A connection the policy drops ends at the 2 s bound.
	get := func(url string) string {
		return `elixir -e ':inets.start(); :ssl.start(); ` +
			`ssl = [verify: :verify_peer, cacertfile: String.to_charlist(System.fetch_env!("HEX_CACERTS_PATH")), ` +
			`customize_hostname_check: [match_fun: :public_key.pkix_verify_hostname_match_fun(:https)]]; ` +
			`case :httpc.request(:get, {~c"` + url + `", []}, [ssl: ssl, timeout: 3000, connect_timeout: 2000], []) do ` +
			`{:ok, {{_, code, _}, _, _}} -> IO.puts("status #{code}"); {:error, e} -> IO.puts("error #{inspect(e)}") end'`
	}
	t.Run("R-HEX-007 R-HEX-021 the pod reaches the edge with its certificate verified", func(t *testing.T) {
		// A private repository without a token: Quader answers 401, which only comes after a verified handshake.
		u := hexURL(t, "hex-none") + "/names"
		if out := hexMust(t, "", get(u)); strings.TrimSpace(out) != "status 401" {
			t.Errorf("httpc's read of %s printed %q, want Quader's 401 after a verified handshake", u, tailLines(out, 10))
		}
	})
	t.Run("R-HEX-021 the pod reaches nothing outside the cluster", func(t *testing.T) {
		// hex.pm's repository host, the default of Mix and rebar3: the policy drops the connection, so httpc gives up at its timeout.
		if out := hexMust(t, "", get("https://repo.hex.pm/names")); !strings.Contains(out, "error") || strings.Contains(out, "status") {
			t.Errorf("httpc's read of repo.hex.pm printed %q, want an error: the pod's network policy admits the edge alone", tailLines(out, 10))
		}
	})
}

// ── the installation of the set ──────────────────────────────────────────────

// hexEnv is the set's installation: the administrator, the clients' token, the test upstream's control, and the repository the clients
// are set up for (the virtual one, or the case of the signed links' local one) with its public key and its snippets.
type hexEnv struct {
	adm   *api
	token string
	stub  *stubControl
	repo  string
	key   string
	// snippets are the repository's snippets of Mix and rebar3 by ID, as client-setup renders them with the token's reference.
	snippets map[string]hexSnippet
}

// hexSnippet is a snippet of client-setup: shell lines, or the content of the file it names.
type hexSnippet struct {
	File, Content string
}

func newHexEnv(t *testing.T) *hexEnv {
	t.Helper()
	host := os.Getenv("QUADER_E2E_HEXSTUB_HOST")
	if host == "" {
		t.Fatal("QUADER_E2E_HEXSTUB_HOST is not set; run `deploy/dev/e2e.sh hex`")
	}
	e := &hexEnv{adm: adminAPI(t), repo: hexVirtual}
	e.stub = newStubControl(t, "svc/hexstub", host, "quader-hexstub", 30*time.Second)
	// A run before this one may have left the replaced release; the remote below is new and reads the first.
	e.stub.send(t, http.MethodPost, "/-/stub/reset", nil)
	rootKeys := string(e.stub.send(t, http.MethodGet, "/-/stub/root-keys", nil))
	ensureSA(t, e.adm, hexSA)
	ensurePolicy(t, e.adm, hexSA, []string{"hex-*"}, [2]any{"sa:" + hexSA, []string{"read", "deploy"}})
	e.token = freshSAToken(t, e.adm, hexSA, 3600, map[string]any{"inherit": true}).Token

	for _, k := range []string{hexVirtual, hexLocal, hexRemote} {
		deleteRepository(t, e.adm, k)
	}
	// All are private (the default visibility): the clients' requests are answered 401 without the token. The remote reads a package
	// again after a second, so that the stub's replacement reaches Mix within the case.
	e.create(t, map[string]any{
		"key": hexRemote, "class": "remote", "format": "hex", "hex": map[string]any{"upstreamRootKeys": rootKeys},
		"remote": map[string]any{"url": "https://" + host + "/" + hexstub.E2ERepo + "/", "cache": map[string]any{"metadataTtlSeconds": 1}},
	})
	e.create(t, map[string]any{"key": hexLocal, "class": "local", "format": "hex"})
	e.create(t, map[string]any{
		"key": hexVirtual, "class": "virtual", "format": "hex",
		"virtual": map[string]any{"members": []string{hexLocal, hexRemote}, "deployTarget": hexLocal},
	})
	hexEverywhere(t, e.token, "the grant on the virtual repository", http.StatusNotFound)
	e.setup(t)
	return e
}

// setup reads the repository's public key and its snippets of Mix and rebar3.
func (e *hexEnv) setup(t *testing.T) {
	t.Helper()
	e.key = string(e.get(t, "public_key").Body)
	if !strings.HasPrefix(e.key, "-----BEGIN PUBLIC KEY-----") {
		t.Fatalf("the public_key of %s is no PEM key: %q", e.repo, e.key)
	}
	e.snippets = map[string]hexSnippet{}
	for _, client := range []string{"mix", "rebar3"} {
		var setup struct {
			Snippets []struct {
				ID       string `json:"id"`
				FileName string `json:"fileName"`
				Content  string `json:"content"`
			} `json:"snippets"`
		}
		e.adm.get(repoAPI(e.repo)+"/client-setup?client="+client+"&credentials=env").
			want(t, "client setup of "+e.repo+" for "+client, 200).JSON(t, &setup)
		for _, s := range setup.Snippets {
			e.snippets[s.ID] = hexSnippet{File: s.FileName, Content: s.Content}
		}
	}
}

// create makes a repository of the set; one that an aborted run left was deleted before, and its deletion is a job, so a 409 is waited
// out. The repositories go with the test.
func (e *hexEnv) create(t *testing.T, body map[string]any) {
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

// get reads a path of the repository from the test's process with the token as Hex sends it, without a scheme, and wants 200.
func (e *hexEnv) get(t testing.TB, path string) reply {
	t.Helper()
	return newAPI(t).do(http.MethodGet, "/api/hex/"+repoRef(e.repo)+"/"+path, nil, "Authorization", e.token).want(t, "GET "+path, 200)
}

// snippet is a snippet of client-setup by ID; a missing one fails the test.
func (e *hexEnv) snippet(t testing.TB, id string) hexSnippet {
	t.Helper()
	s, ok := e.snippets[id]
	if !ok {
		t.Fatalf("client-setup of %s has no snippet %s: %v", e.repo, id, sortedKeys(e.snippets))
	}
	return s
}

// mix is Mix's configure snippets for the repository (R-HEX-022), as rendered: the token's variable, then curl's fetch of the key file
// and `mix hex.repo set hexpm` with --no-oauth-exchange. The script holds the key file to the key the test read from public_key, so a
// fetch that wrote another file fails the case where it happens.
func (e *hexEnv) mix(t testing.TB) string {
	t.Helper()
	repo := e.snippet(t, "mix.configure.repo").Content
	if !strings.Contains(repo, "--url "+hexURL(t, e.repo)+" ") {
		t.Fatalf("Mix's snippet names no --url %s, the address the pod's forwarder reaches:\n%s", hexURL(t, e.repo), repo)
	}
	m := regexp.MustCompile(`(?m)^curl .* -o (\S+) `).FindStringSubmatch(repo)
	if m == nil {
		t.Fatalf("Mix's snippet fetches no key file with curl -o <file>:\n%s", repo)
	}
	return e.snippet(t, "mix.configure.env").Content + repo + hexFile(m[1]+".want", e.key) + "cmp " + m[1] + " " + m[1] + ".want\n"
}

// api is the environment of a Mix command that speaks to the virtual repository's API: HEX_API_URL as the publish snippet sets it
// (R-HEX-022); the key is HEX_API_KEY of the script, which the snippet's export line sets to the same token.
func (e *hexEnv) api(t testing.TB) string {
	t.Helper()
	publish := e.snippet(t, "mix.publish").Content
	url, err := hexAPIURL(publish)
	if err != nil {
		t.Fatal(err)
	}
	return url + " "
}

// rebar3 is rebar3's configure snippets for the repository (R-HEX-022): the token's variable and the global configuration with
// the address, the primary key in its text, no root keys and no OAuth exchange; the stack's CA in ssl_cacerts_path follows it, as a site
// with a private CA adds it.
func (e *hexEnv) rebar3(t testing.TB) string {
	t.Helper()
	config := e.snippet(t, "rebar3.configure.config")
	if !strings.Contains(config.Content, strings.TrimSpace(e.key)) {
		t.Fatalf("rebar3's snippet holds not the key the public_key of %s serves:\n%s", e.repo, config.Content)
	}
	return e.snippet(t, "rebar3.configure.env").Content + "mkdir -p ~/.config/rebar3\n" +
		hexFile(config.File, config.Content+`{ssl_cacerts_path, "`+hexCA+`"}.`+"\n")
}

// hexAPIURL is the assignment HEX_API_URL=<address> of the publish snippet's command.
func hexAPIURL(snippet string) (string, error) {
	for _, f := range strings.Fields(snippet) {
		if strings.HasPrefix(f, "HEX_API_URL=") {
			return f, nil
		}
	}
	return "", errors.New("the publish snippet sets no HEX_API_URL:\n" + snippet)
}

// hexEverywhere waits until every packages replica answers a tarball no member holds in the virtual repository with the status, asked with
// the token: a new grant (404) reaches a replica within a bound of its own.
func hexEverywhere(t testing.TB, token, what string, status int) {
	t.Helper()
	addrs, stop := packagesForwardsEvery(t)
	defer stop()
	for i, addr := range addrs {
		a := apiAtPod(t, addr, "")
		waitFor(t, what+" on the replica "+strconv.Itoa(i), 15*time.Second, 100*time.Millisecond, func() bool {
			return a.getOverForward("/api/hex/"+repoRef(hexVirtual)+"/tarballs/quadernone-1.0.0.tar", "Authorization", token).Status == status
		})
	}
}

// hexRequest is the request record of a packages replica (R-OPS-010) of a path of the virtual repository.
type hexRequest struct {
	Method    string `json:"method"`
	Path      string `json:"path"`
	Status    int    `json:"status"`
	UserAgent string `json:"user_agent"`
	Auth      string `json:"auth_method"`
}

func (r hexRequest) String() string {
	return r.Method + " " + r.Path + " " + http.StatusText(r.Status) + " (" + r.Auth + ", " + r.UserAgent + ")"
}

// hexRequests are the request records of the virtual repository's paths that every packages replica logged since the time, path relative
// to the repository's root: what the clients asked of Quader, in each replica's order.
func hexRequests(t testing.TB, since time.Time) []hexRequest {
	t.Helper()
	prefix := "/api/hex/" + repoRef(hexVirtual) + "/"
	var out []hexRequest
	for _, p := range podsOf(t, selPackages) {
		logs := kn(t, "logs", p.Name, "-c", "quader", "--since-time="+since.UTC().Format(time.RFC3339))
		sc := bufio.NewScanner(strings.NewReader(logs))
		sc.Buffer(make([]byte, 1<<20), 1<<20)
		for sc.Scan() {
			var rec struct {
				Msg string `json:"msg"`
				hexRequest
			}
			if json.Unmarshal(sc.Bytes(), &rec) != nil || rec.Msg != "request completed" || !strings.HasPrefix(rec.Path, prefix) {
				continue
			}
			rec.Path = strings.TrimPrefix(rec.Path, prefix)
			out = append(out, rec.hexRequest)
		}
	}
	return out
}

// The clients by their user agents: both speak through hex_core, Mix's names the Hex client, rebar3's names rebar3.
const hexMix, hexRebar3 = " hex/", "(rebar3/"

// hexAsked reports whether a request of the records matches the method, the path, the status, the authentication and the client, whose
// user agent holds agent (hexMix, hexRebar3).
func hexAsked(reqs []hexRequest, method, path string, status int, auth, agent string) bool {
	return slices.ContainsFunc(reqs, func(r hexRequest) bool {
		return r.Method == method && r.Path == path && r.Status == status && r.Auth == auth && strings.Contains(r.UserAgent, agent)
	})
}

// hexListed is the records as lines, for a failure's message.
func hexListed(reqs []hexRequest) string {
	var b strings.Builder
	for _, r := range reqs {
		b.WriteString("\n  " + r.String())
	}
	return b.String()
}

// mixLock reads the entries of a mix.lock: each package's version, inner and outer checksum and repository.
func mixLock(t testing.TB, lock string) map[string][4]string {
	t.Helper()
	// The entry's middle holds the build tools and the requirements, nested lists; the repository and the outer checksum close it.
	re := regexp.MustCompile(`(?m)^  "([a-z0-9_]+)": \{:hex, :[a-z0-9_]+, "([^"]+)", "([0-9a-f]{64})", .*, "([^"]+)", "([0-9a-f]{64})"\},?$`)
	out := map[string][4]string{}
	for _, m := range re.FindAllStringSubmatch(lock, -1) {
		out[m[1]] = [4]string{m[2], m[3], m[5], m[4]}
	}
	if len(out) == 0 {
		t.Fatalf("mix.lock holds no package:\n%s", lock)
	}
	return out
}

// rebarLock reads the hashes of a rebar.lock: pkg_hash (inner) and pkg_hash_ext (outer) of each package, in lower case.
func rebarLock(t testing.TB, lock string) map[string][2]string {
	t.Helper()
	out := map[string][2]string{}
	for i, kind := range []string{"pkg_hash", "pkg_hash_ext"} {
		_, section, ok := strings.Cut(lock, "{"+kind+",[")
		if !ok {
			t.Fatalf("rebar.lock has no %s:\n%s", kind, lock)
		}
		section, _, _ = strings.Cut(section, "]}")
		for _, m := range regexp.MustCompile(`\{<<"([a-z0-9_]+)">>,\s*<<"([0-9A-F]{64})">>\}`).FindAllStringSubmatch(section, -1) {
			v := out[m[1]]
			v[i] = strings.ToLower(m[2])
			out[m[1]] = v
		}
	}
	return out
}

// ── the cases ────────────────────────────────────────────────────────────────

// TestR_HEX_021_HexCases is the two cases of R-HEX-027, each in a directory of its own in the pod, on one installation.
//
// e2e, set hex: the installation (three repositories, a token, the stub's keys), then in case one a publish, three reads of the API, three
// resolutions and an update, a retirement and an audit, in case two two fetches; the data are acme_hello, which Mix builds, and the stub's
// tiny in two builds, a few hundred bytes each.
func TestR_HEX_021_HexCases(t *testing.T) {
	e := newHexEnv(t)
	tiny := hexstub.E2EPackage + "-" + hexstub.E2EVersion + ".tar"
	first, replaced := hextest.Build(hexstub.E2ESpec()), hextest.Build(hexstub.E2EReplaced())
	pkgFile := hexPkg + "-" + hexVer + ".tar"

	t.Run("R-HEX-007 R-HEX-009 R-HEX-010 R-HEX-012 R-HEX-014 R-HEX-015 R-HEX-017 R-HEX-019 R-HEX-020 R-HEX-021 Mix publishes through the virtual repository, resolves with a checked mix.lock, audits a retirement and takes a replaced release", func(t *testing.T) {
		// The publisher: acme_hello, which needs the stub's tiny, fetched through the remote member and published to the deploy target.
		since := time.Now().Add(-time.Second)
		out := hexMust(t, e.token, hexCase("publish")+e.mix(t)+"mkdir -p acme_hello/lib && cd acme_hello\n"+
			hexFile("mix.exs", `defmodule AcmeHello.MixProject do
  use Mix.Project

  def project do
    [
      app: :acme_hello,
      version: "`+hexVer+`",
      elixir: "~> 1.18",
      deps: [{:`+hexstub.E2EPackage+`, "~> 0.1"}],
      description: "A package the Hex e2e set publishes.",
      package: [licenses: ["Apache-2.0"], links: %{"Source" => "https://git.example.com/acme_hello"}]
    ]
  end
end
`)+hexFile("lib/acme_hello.ex", "defmodule AcmeHello do\n  def hello, do: :world\nend\n")+
			hexFile("README.md", "# acme_hello\n")+
			"mix deps.get\n"+e.api(t)+"mix hex.publish package --yes\n")
		served := e.get(t, "tarballs/"+pkgFile).Body
		if !strings.Contains(out, "("+hexSum(served)+")") {
			t.Errorf("mix hex.publish printed no outer checksum of the tarball Quader serves (%s):\n%s", hexSum(served), tailLines(out, 30))
		}
		reqs := hexRequests(t, since)
		if !hexAsked(reqs, http.MethodPost, "api/packages/"+hexPkg+"/releases?replace=false", http.StatusCreated, "bare_token", hexMix) &&
			!hexAsked(reqs, http.MethodPost, "api/packages/"+hexPkg+"/releases", http.StatusCreated, "bare_token", hexMix) {
			t.Errorf("Mix's publish was not answered 201 with the token without a scheme; the virtual's records:%s", hexListed(reqs))
		}

		// Read back: the information of both packages through the virtual's API. The stub's release names no publication time, so Mix
		// prints none for it (Q-HEX-111); the published one has its date.
		info := hexMust(t, e.token, hexIn("publish")+e.api(t)+"mix hex.info "+hexPkg+"\necho '-- tiny'\n"+e.api(t)+"mix hex.info "+hexstub.E2EPackage+"\n")
		mine, theirs, _ := strings.Cut(info, "-- tiny\n")
		if !regexp.MustCompile(`(?m)^  `+regexp.QuoteMeta(hexVer)+` \(\d{4}-\d\d-\d\d\)$`).MatchString(mine) || !strings.Contains(mine, "A package the Hex e2e set publishes.") {
			t.Errorf("mix hex.info %s prints no release %s with its date or no description:\n%s", hexPkg, hexVer, mine)
		}
		if !regexp.MustCompile(`(?m)^  `+regexp.QuoteMeta(hexstub.E2EVersion)+`$`).MatchString(theirs) || strings.Contains(theirs, "1970") {
			t.Errorf("mix hex.info %s prints a date for a release without one:\n%s", hexstub.E2EPackage, theirs)
		}

		// The consumer: both packages through the virtual, both checksums in mix.lock; Mix's daily check reads the installs file without
		// a credential and gets the empty list (Q-HEX-113).
		consumer := hexFile("mix.exs", `defmodule Consumer.MixProject do
  use Mix.Project
  def project, do: [app: :consumer, version: "0.1.0", deps: [{:`+hexPkg+`, "~> 1.0"}]]
end
`)
		since = time.Now().Add(-time.Second)
		out = hexMust(t, e.token, hexCase("consume")+e.mix(t)+consumer+"mix deps.get\necho '-- lock'\ncat mix.lock\n")
		got, lock, _ := strings.Cut(out, "-- lock\n")
		locked := mixLock(t, lock)
		want := map[string][4]string{
			hexPkg:             {hexVer, hexInner(t, served), hexSum(served), "hexpm"},
			hexstub.E2EPackage: {hexstub.E2EVersion, hexInner(t, first), hexSum(first), "hexpm"},
		}
		for name, w := range want {
			if locked[name] != w {
				t.Errorf("mix.lock records %s as %v, want version, inner and outer checksum and repository %v", name, locked[name], w)
			}
		}
		if strings.Contains(got, "Failed to check for new Hex version") {
			t.Errorf("Mix's daily check failed:\n%s", tailLines(got, 20))
		}
		reqs = hexRequests(t, since)
		for _, p := range []string{"packages/" + hexPkg, "packages/" + hexstub.E2EPackage, "tarballs/" + pkgFile, "tarballs/" + tiny} {
			if !hexAsked(reqs, http.MethodGet, p, http.StatusOK, "bare_token", hexMix) {
				t.Errorf("Mix asked no %s with the token without a scheme that Quader answered 200; the virtual's records:%s", p, hexListed(reqs))
			}
		}
		if !hexAsked(reqs, http.MethodGet, "installs/hex-1.x.csv", http.StatusOK, "none", hexMix) {
			t.Errorf("Mix's daily check read no installs file without a credential that Quader answered 200; the virtual's records:%s", hexListed(reqs))
		}

		// Again with Hex's cache and without the dependencies: the registry is asked with its ETag and answered 304 (Q-HEX-118), and the
		// tarballs are checked against mix.lock, which stays as it was.
		since = time.Now().Add(-time.Second)
		out = hexMust(t, e.token, hexIn("consume")+"cp mix.lock mix.lock.before && rm -rf deps\nmix deps.get\ncmp mix.lock mix.lock.before\n")
		reqs = hexRequests(t, since)
		for _, p := range []string{"packages/" + hexPkg, "packages/" + hexstub.E2EPackage} {
			if !hexAsked(reqs, http.MethodGet, p, http.StatusNotModified, "bare_token", hexMix) {
				t.Errorf("Mix asked no %s with its ETag that Quader answered 304; the virtual's records:%s\n%s", p, hexListed(reqs), tailLines(out, 20))
			}
		}

		// The retirement through the virtual's API reaches the deploy target, and mix hex.audit reads it from the registry and fails.
		hexMust(t, e.token, hexIn("publish")+e.api(t)+"mix hex.retire "+hexPkg+" "+hexVer+" security --message 'Do not use this release.'\n")
		audit, err := hexTry(t, e.token, hexIn("consume")+"mix hex.audit\n")
		if err == nil || !strings.Contains(audit, hexPkg) || !strings.Contains(audit, "Do not use this release.") {
			t.Errorf("mix hex.audit of a retired release: %v, want a failure that names %s and the message:\n%s", err, hexPkg, tailLines(audit, 20))
		}

		// The stub replaces tiny's release under its version (Q-HEX-74, Q-HEX-108): after the remote's period Mix refuses the lock against
		// Quader's registry, and after mix deps.unlock mix deps.get takes the new checksum and the new tarball. mix deps.update is no way out:
		// Hex 2.8 checks the release it resolves against the lock file before it writes the new one (remote_converger.ex, verify_resolved).
		e.stub.send(t, http.MethodPost, "/-/stub/replace", nil)
		time.Sleep(1100 * time.Millisecond) // the remote's metadataTtlSeconds
		refused, err := hexTry(t, e.token, hexIn("consume")+"mix deps.get\n")
		if err == nil || !strings.Contains(refused, "Registry checksum mismatch against lock ("+hexstub.E2EPackage+" "+hexstub.E2EVersion+")") {
			t.Errorf("mix deps.get after the replacement: %v, want the refusal of the lock:\n%s", err, tailLines(refused, 20))
		}
		since = time.Now().Add(-time.Second)
		out = hexMust(t, e.token, hexIn("consume")+"mix deps.unlock "+hexstub.E2EPackage+"\nmix deps.get\necho '-- lock'\ncat mix.lock\n")
		_, lock, _ = strings.Cut(out, "-- lock\n")
		if w := [4]string{hexstub.E2EVersion, hexInner(t, replaced), hexSum(replaced), "hexpm"}; mixLock(t, lock)[hexstub.E2EPackage] != w {
			t.Errorf("mix.lock after mix deps.unlock and mix deps.get records %s as %v, want the replaced release %v", hexstub.E2EPackage, mixLock(t, lock)[hexstub.E2EPackage], w)
		}
		if reqs = hexRequests(t, since); !hexAsked(reqs, http.MethodGet, "tarballs/"+tiny, http.StatusOK, "bare_token", hexMix) {
			t.Errorf("mix deps.get after mix deps.unlock fetched no new tarball of %s; the virtual's records:%s", hexstub.E2EPackage, hexListed(reqs))
		}
	})

	t.Run("R-HEX-005 R-HEX-007 R-HEX-017 R-HEX-019 R-HEX-021 rebar3 fetches through the virtual repository with its global configuration and checks rebar.lock", func(t *testing.T) {
		served := e.get(t, "tarballs/"+pkgFile).Body
		since := time.Now().Add(-time.Second)
		out := hexMust(t, e.token, hexCase("rebar3")+e.rebar3(t)+"mkdir consumer && cd consumer\n"+
			hexFile("rebar.config", `{deps, [{`+hexPkg+`, "`+hexVer+`"}]}.`+"\n")+
			"rebar3 get-deps\necho '-- lock'\ncat rebar.lock\n")
		got, lock, _ := strings.Cut(out, "-- lock\n")
		locked := rebarLock(t, lock)
		// The stub serves tiny's replaced release since case one.
		for name, file := range map[string][]byte{hexPkg: served, hexstub.E2EPackage: replaced} {
			if w := [2]string{hexInner(t, file), hexSum(file)}; locked[name] != w {
				t.Errorf("rebar.lock records %s's hashes as %v, want inner and outer %v:\n%s", name, locked[name], w, tailLines(got, 20))
			}
		}
		// The lock alone, with an empty cache and no build: rebar3 fetches both again and checks each against its hashes.
		out = hexMust(t, e.token, hexIn("rebar3")+"cd consumer && rm -rf _build ~/.cache/rebar3 && cp rebar.lock rebar.lock.before\n"+
			"rebar3 get-deps\ncmp rebar.lock rebar.lock.before\nls _build/default/lib\n")
		for _, name := range []string{hexPkg, hexstub.E2EPackage} {
			if !regexp.MustCompile(`(?m)^` + name + `$`).MatchString(out) {
				t.Errorf("rebar3 fetched no %s from the lock:\n%s", name, tailLines(out, 20))
			}
		}
		reqs := hexRequests(t, since)
		for _, p := range []string{"packages/" + hexPkg, "packages/" + hexstub.E2EPackage, "tarballs/" + pkgFile, "tarballs/" + tiny} {
			if !hexAsked(reqs, http.MethodGet, p, http.StatusOK, "bare_token", hexRebar3) {
				t.Errorf("rebar3 asked no %s with the token without a scheme that Quader answered 200; the virtual's records:%s", p, hexListed(reqs))
			}
		}
	})
}

// TestR_HEX_021_R_STOR_071_MixAndRebar3CheckALink: with the switch on and minSize 0, Mix and rebar3 each fetch a fresh tarball of a local
// repository through a 307 to a link of the object store, set up by the repository's snippets; after the tarball's object was overwritten
// in the bucket with bytes whose members are the same and whose outer checksum differs (the first header's time flipped), each refuses it
// against the outer checksum of the signed packages/<name>, with an empty cache and no lock file (R-STOR-071's rule of evidence for
// hex.tarball.get, Q-HEX-57). The links issued count each attempt, so a refusal is the client's.
//
// e2e, set hex: a repository, a publish from the test, two fetches per client; the data are one tarball of 5 KB whose module carries
// the run's time, so that its blob is the run's own.
func TestR_HEX_021_R_STOR_071_MixAndRebar3CheckALink(t *testing.T) {
	admin := adminToken(t)
	e := &hexEnv{adm: adminAPI(t), token: admin, repo: hexLinks}
	deleteRepository(t, e.adm, hexLinks)
	e.create(t, map[string]any{"key": hexLinks, "class": "local", "format": "hex"})
	name := "quader_e2e_links"
	file := hextest.Build(hextest.Spec{Name: name, Version: hexVer, Note: strconv.FormatInt(time.Now().UnixNano(), 10)})
	newAPI(t).do(http.MethodPost, "/api/hex/"+repoRef(hexLinks)+"/api/packages/"+name+"/releases", file,
		"Authorization", admin, "Content-Type", "application/octet-stream").want(t, "publish "+name, 201)
	e.setup(t)

	sha := blobOf(t, hexLinks, name+"-"+hexVer+".tar")
	markClean(t, sha)
	linksOn(t)
	link := waitForLink(t, e.adm.withToken(admin), "/api/hex/"+repoRef(hexLinks)+"/tarballs/"+name+"-"+hexVer+".tar")
	if !strings.Contains(link, "X-Amz-Signature=") {
		t.Fatalf("the 307 names no signed link: %q", link)
	}
	// What the replica sends in place of the tarball, for the spec's account of what a link saves (formats/hex.md Q-HEX-57).
	t.Logf("the replica answers a 307 whose Location is %d bytes in place of the tarball's %d", len(link), len(file))

	// Each fetch starts from an empty HOME and project: no Hex or rebar3 cache, no lock file; the registry's outer checksum is the one
	// a client can hold the bytes to.
	mix := func() string {
		return hexCase("links-mix") + e.mix(t) + hexFile("mix.exs", `defmodule Consumer.MixProject do
  use Mix.Project
  def project, do: [app: :consumer, version: "0.1.0", deps: [{:`+name+`, "~> 1.0"}]]
end
`) + "mix deps.get\n"
	}
	rebar3 := func() string {
		return hexCase("links-rebar3") + e.rebar3(t) + hexFile("rebar.config", `{deps, [{`+name+`, "`+hexVer+`"}]}.`+"\n") + "rebar3 get-deps\n"
	}
	// refusal is what each client prints when the tarball's outer checksum is not the registry's: Mix its message, rebar3 3.28.1 the error
	// term, as its rebar_fetch:format_error has no clause for it and the escript stops with the term.
	clients := []struct{ name, script, refusal string }{
		{"Mix", mix(), "Checksum mismatch against registry (outer)"},
		{"rebar3", rebar3(), "{bad_registry_checksum,"},
	}
	for _, c := range clients {
		t.Run(c.name+" fetches the tarball through a link", func(t *testing.T) {
			before := issuedLinks(t, "hex")
			out := hexMust(t, admin, c.script)
			if after := issuedLinks(t, "hex"); after <= before {
				t.Fatalf("%s fetched without a link (issued %v, before %v):\n%s", c.name, after, before, tailLines(out, 30))
			}
		})
	}
	if out := driver(t, "overwrite", sha); !strings.Contains(out, `"altered": "tar-mtime"`) {
		t.Fatalf("driver overwrite did not flip the time of the tarball's first header: %s", out)
	}
	for _, c := range clients {
		t.Run(c.name+" refuses the tarball's altered bytes", func(t *testing.T) {
			before := issuedLinks(t, "hex")
			out, err := hexTry(t, admin, c.script)
			if after := issuedLinks(t, "hex"); after <= before {
				t.Fatalf("%s asked for the tarball without getting a link (issued %v, before %v):\n%s", c.name, after, before, tailLines(out, 30))
			}
			if err == nil {
				t.Fatalf("%s took the altered tarball: R-STOR-071's declaration of hex.tarball.get does not hold for it\n%s", c.name, tailLines(out, 30))
			}
			if !strings.Contains(strings.Join(strings.Fields(out), ""), strings.Join(strings.Fields(c.refusal), "")) {
				t.Errorf("%s failed, but not on the outer checksum (%q):\n%s", c.name, c.refusal, tailLines(out, 30))
			}
		})
	}
}
