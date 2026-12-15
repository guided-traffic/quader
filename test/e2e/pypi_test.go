//go:build e2e

package e2e

// The PyPI acceptance tests (formats/pypi.md R-PYPI-019, R-PYPI-025, Q-PYPI-21): pip, uv, Poetry and Twine of their pinned releases in one
// client pod (test/e2e/pypiclients, deploy/dev/pypi-clients.yaml) against a local repository, a remote repository of the counting Python
// package index test upstream (test/pypistub, deploy/dev/pypistub.yaml), whose pages name the files on a second host, and a virtual
// repository over both whose deploy target is the local one. Each case is one thing a client does that no cheaper tier shows, with the
// client's configuration written in the form the setup snippets give (R-PYPI-020) in a home of the case's own:
//
//  1. Twine uploads a wheel and an sdist to the local repository, its form with SHA-256 and BLAKE2b-256, and again after the bytes changed: it
//     prints Quader's 409 with its text and stops (Twine 7 refuses --skip-existing for any index but pypi.org's and test.pypi.org's).
//  2. Poetry publishes through the virtual repository into its deploy target and installs from the virtual repository, a source of
//     priority primary with the http-basic credential.
//  3. uv publishes to the local repository and, the second time, skips the file its check URL finds (`--index quader`, which reads the
//     index with the index's credential); it locks over the virtual repository and the remote from the core metadata (.metadata) alone
//     and downloads the wheel only to install it.
//  4. pip installs with --require-hashes from the private remote with the credential in .netrc, the files from the upstream's second host;
//     an anonymous pip gets the 401 with Quader's challenge.
//
// What each client sent is read from what Quader answered (quader_http_requests_total of every serving replica, by route and status) and
// from what the test upstream was asked (its counters); what a client wrote, from the files in its home. The protocol's sequences, the
// negotiation, the merge and every refusal are the integration tier's (test/integration/pypilocal, pypiremote, pypivirtual). The set stays
// in the default profile; its data are the stub's two wheels and six files of 300 bytes to 1.2 KB built here or by `poetry build`, about
// 8 KB in all (test/pypistub corpus.go).
// docs/developer/e2e.md#the-pypi-tests describes the whole.

import (
	"archive/tar"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/test/pypistub"
	"github.com/guided-traffic/quader/test/stubkit"
)

const (
	// The set's repositories: the virtual one's deploy target is the local one.
	pyLocal, pyRemote, pyVirtual = "pypi-local", "pypi-remote", "pypi-all"
	// pySA reads and deploys on the set's repositories; its token is every client's credential, as __token__.
	pySA = "e2e-pypi"
	// The projects the clients publish; the remote's are pypistub.ProjectUV and pypistub.ProjectPip.
	pyTwine, pyPoetry, pyUV = "quader-e2e-twine", "quader-e2e-poetry", "quader-e2e-uvpub"
	// pyTokenFile is the file of a case's home that holds the token: the scripts read it, no command line carries it.
	pyTokenFile = ".quader-token"
)

// pyPod is the client pod and its namespace; a missing setting is a failure, never a skip.
func pyPod(t testing.TB) (ns, pod string) {
	t.Helper()
	prefix, ns := os.Getenv("QUADER_E2E_PYPI_CLIENTS_POD_PREFIX"), os.Getenv("QUADER_E2E_PYPI_CLIENTS_NAMESPACE")
	if prefix == "" || ns == "" {
		t.Fatal("QUADER_E2E_PYPI_CLIENTS_POD_PREFIX or _NAMESPACE is not set; run `deploy/dev/e2e.sh pypi-clients`")
	}
	return ns, prefix + "python"
}

// pyExec runs a command in the client pod with stdin (nil for none) and returns its output (both streams) and the error of a non-zero exit.
func pyExec(t testing.TB, stdin io.Reader, argv ...string) (string, error) {
	t.Helper()
	ns, pod := pyPod(t)
	args := []string{"--context", cfg.kubeContext, "-n", ns, "exec", "-c", "client"}
	if stdin != nil {
		args = append(args, "-i")
	}
	args = append(append(args, pod, "--"), argv...)
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()
	cmd := exec.CommandContext(ctx, "kubectl", args...)
	var out bytes.Buffer
	cmd.Stdin, cmd.Stdout, cmd.Stderr = stdin, &out, &out
	err := cmd.Run()
	return out.String(), err
}

// pyTry runs a shell script in the client pod in a home: an empty one runs it in a clean home (quader-clean), a home of the case's own
// (pyHome) keeps what the script writes there, the client's configuration and cache. The script starts in the home with QUADER_TOKEN read
// from its token file when there is one.
func pyTry(t testing.TB, home, script string) (string, error) {
	t.Helper()
	pre := `cd "$HOME" || exit 125` + "\n" + `if [ -f "$HOME/` + pyTokenFile + `" ]; then QUADER_TOKEN="$(cat "$HOME/` + pyTokenFile + `")"; export QUADER_TOKEN; fi` + "\n"
	if home == "" {
		return pyExec(t, nil, "quader-clean", "sh", "-c", pre+script)
	}
	return pyExec(t, nil, "env", "HOME="+home, "sh", "-c", pre+script)
}

// pyMust is pyTry that fails the test on a non-zero exit, with the script and the end of the output.
func pyMust(t testing.TB, home, script string) string {
	t.Helper()
	out, err := pyTry(t, home, script)
	if err != nil {
		t.Fatalf("%v\n%s\n%s", err, script, tailLines(out, 40))
	}
	return out
}

// pyHome makes a home of the case's own in the pod, removed when the test ends, and writes the files into it (relative path to bytes;
// the token file and .netrc are 0600, everything else 0644).
func pyHome(t *testing.T, files map[string][]byte) string {
	t.Helper()
	home := strings.TrimSpace(pyMust(t, "", "mktemp -d /tmp/quader-home.XXXXXX"))
	if !strings.HasPrefix(home, "/tmp/quader-home.") {
		t.Fatalf("mktemp answered %q", home)
	}
	t.Cleanup(func() {
		if out, err := pyTry(t, "", "rm -rf "+shellQuoteWord(home)); err != nil {
			t.Logf("removing %s: %v %s", home, err, out)
		}
	})
	var buf bytes.Buffer
	tw := tar.NewWriter(&buf)
	names := make([]string, 0, len(files))
	for name := range files {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		mode := int64(0o644)
		if name == pyTokenFile || name == ".netrc" {
			mode = 0o600
		}
		if err := tw.WriteHeader(&tar.Header{Name: name, Mode: mode, Size: int64(len(files[name])), Typeflag: tar.TypeReg, ModTime: time.Now()}); err != nil {
			t.Fatal(err)
		}
		if _, err := tw.Write(files[name]); err != nil {
			t.Fatal(err)
		}
	}
	if err := tw.Close(); err != nil {
		t.Fatal(err)
	}
	if out, err := pyExec(t, &buf, "tar", "-x", "--no-same-owner", "-C", home); err != nil {
		t.Fatalf("writing %v into %s: %v %s", names, home, err, out)
	}
	return home
}

// ── what Quader served ───────────────────────────────────────────────────────

// pyServed is how many requests of each of the format's routes the serving replicas have answered, by "<route> <method> <status>": the
// sum of quader_http_requests_total over every replica that opens the client listener (the route name is the handler label).
type pyServed map[string]float64

var pyRequestLine = regexp.MustCompile(`^quader_http_requests_total\{(.*)\} (\S+)$`)

func pyServedNow(t testing.TB) pyServed {
	t.Helper()
	out := pyServed{}
	for _, p := range livePods(t, selServing) {
		code, body := ops(p.Name, "/metrics")
		if code != 200 {
			t.Fatalf("%s :8081/metrics = %d", p.Name, code)
		}
		for _, l := range strings.Split(body, "\n") {
			m := pyRequestLine.FindStringSubmatch(l)
			if m == nil {
				continue
			}
			labels := map[string]string{}
			for _, kv := range strings.Split(m[1], ",") {
				k, v, _ := strings.Cut(kv, "=")
				labels[k] = strings.Trim(v, `"`)
			}
			if !strings.HasPrefix(labels["handler"], "pypi.") {
				continue
			}
			v, err := strconv.ParseFloat(m[2], 64)
			if err != nil {
				t.Fatalf("%s: %q: %v", p.Name, l, err)
			}
			out[labels["handler"]+" "+labels["method"]+" "+labels["code"]] += v
		}
	}
	return out
}

// since is what the replicas answered between before and now; a counter that went down (a replica restarted) fails the test.
func (after pyServed) since(t testing.TB, before pyServed) pyServed {
	t.Helper()
	out := pyServed{}
	for k, v := range after {
		d := v - before[k]
		if d < 0 {
			t.Fatalf("the counter of %s went down from %v to %v: a replica restarted during the step", k, before[k], v)
		}
		if d > 0 {
			out[k] = d
		}
	}
	return out
}

// of is the number of answers of a route and method whose status starts with the class ("2", "409").
func (s pyServed) of(route, method, status string) float64 {
	n := 0.0
	for k, v := range s {
		f := strings.Fields(k)
		if len(f) == 3 && f[0] == route && f[1] == method && strings.HasPrefix(f[2], status) {
			n += v
		}
	}
	return n
}

func (s pyServed) String() string {
	keys := make([]string, 0, len(s))
	for k := range s {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	parts := make([]string, 0, len(keys))
	for _, k := range keys {
		parts = append(parts, fmt.Sprintf("%s=%v", k, s[k]))
	}
	return "{" + strings.Join(parts, ", ") + "}"
}

// ── the installation of the set ──────────────────────────────────────────────

// pyEnv is the set's installation: the service account's token, the three repositories, the test upstream and the edge's address in the pod.
type pyEnv struct {
	adm       *api
	token     string
	stub      *stubControl
	filesHost string
	base      string // https://localhost:<edge port>, the address the pod's forwarder carries to the edge
}

func newPYEnv(t *testing.T) *pyEnv {
	t.Helper()
	host, files := os.Getenv("QUADER_E2E_PYPISTUB_HOST"), os.Getenv("QUADER_E2E_PYPISTUB_FILES_HOST")
	if host == "" || files == "" {
		t.Fatal("QUADER_E2E_PYPISTUB_HOST or _FILES_HOST is not set; run `deploy/dev/e2e.sh pypi`")
	}
	e := &pyEnv{adm: adminAPI(t), filesHost: files, base: "https://localhost:" + edgePort(t)}
	e.stub = newStubControl(t, "svc/pypistub", host, "quader-pypistub", 30*time.Second)
	ensureSA(t, e.adm, pySA)
	ensurePolicy(t, e.adm, pySA, []string{"pypi-*"}, [2]any{"sa:" + pySA, []string{"read", "deploy"}})
	e.token = freshSAToken(t, e.adm, pySA, 3600, map[string]any{"inherit": true}).Token

	for _, key := range []string{pyVirtual, pyLocal, pyRemote} {
		deleteRepository(t, e.adm, key)
	}
	// The remote is private (the default visibility): pip's anonymous request is answered 401. Its pages name the files on the
	// upstream's second host, which it reaches without the credential, as pypi.org's files.pythonhosted.org (R-PYPI-013).
	e.create(t, map[string]any{"key": pyRemote, "class": "remote", "format": "pypi", "remote": map[string]any{
		"url": "https://" + host + "/simple/", "extraHosts": []any{map[string]any{"pattern": files, "sendCredentials": false}},
	}})
	e.create(t, map[string]any{"key": pyLocal, "class": "local", "format": "pypi"})
	e.create(t, map[string]any{
		"key": pyVirtual, "class": "virtual", "format": "pypi",
		"virtual": map[string]any{"members": []string{pyLocal, pyRemote}, "deployTarget": pyLocal},
	})
	pyReadableOnEveryReplica(t, e.token, pyRemote, pyLocal, pyVirtual)
	return e
}

// create makes a repository of the set; one that an aborted run left was deleted before, and its deletion is a job, so a 409 is waited
// out. The repositories go with the test, the virtual one first.
func (e *pyEnv) create(t *testing.T, body map[string]any) {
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

// pyReadableOnEveryReplica waits until each packages replica lets the token read the new repositories (the bound of R-AUTHZ-028 plus one
// second for the poll and the request): the project list answers 200, which asks no upstream (a remote's lists the files it stored).
func pyReadableOnEveryReplica(t testing.TB, token string, keys ...string) {
	t.Helper()
	addrs, stop := packagesForwardsEvery(t)
	defer stop()
	const within = 10 * time.Second
	for i, addr := range addrs {
		a := apiAtPod(t, addr, token)
		for _, key := range keys {
			start := time.Now()
			for {
				r := a.getOverForward("/api/pypi/" + repoRef(key) + "/simple/")
				if r.Status == 200 {
					break
				}
				if time.Since(start) > within {
					t.Fatalf("replica %d: repository %s answered %s after its creation, want 200 within %s (R-AUTHZ-028)", i, key, r, within)
				}
				time.Sleep(100 * time.Millisecond)
			}
		}
	}
}

// repo is a repository's URL in the pod, the upload URL of Twine, uv and Poetry; index is its index URL, `<repo>simple/`.
func (e *pyEnv) repo(key string) string  { return e.base + "/api/pypi/" + repoRef(key) + "/" }
func (e *pyEnv) index(key string) string { return e.repo(key) + "simple/" }

// counts reads the test upstream's counters; reset zeroes them.
func (e *pyEnv) counts(t testing.TB) stubkit.Counts {
	t.Helper()
	var c stubkit.Counts
	if err := json.Unmarshal(e.stub.send(t, http.MethodGet, "/-/stub/counts", nil), &c); err != nil {
		t.Fatal(err)
	}
	return c
}

func (e *pyEnv) reset(t testing.TB) { e.stub.send(t, http.MethodPost, "/-/stub/reset", nil) }

// pyItem is a file of a repository as the API describes it.
type pyItem struct {
	Size    int64             `json:"size"`
	Digests map[string]string `json:"digests"`
	Created struct {
		By string `json:"by"`
	} `json:"created"`
}

// item reads a file of a repository with the administrator's token: what the repository holds, without asking an upstream.
func (e *pyEnv) item(t testing.TB, repo, path string) (pyItem, int) {
	t.Helper()
	r := e.adm.get(repoAPI(repo) + "/items?path=" + url.QueryEscape(path))
	var it pyItem
	if r.Status == 200 {
		r.JSON(t, &it)
	}
	return it, r.Status
}

// pyUploader is the creator the API names for a file the set's service account uploaded.
const pyUploader = "service_account:" + pySA

// holds fails unless the local repository holds each file with its bytes' SHA-256, uploaded by the set's service account.
func (e *pyEnv) holds(t testing.TB, project string, files ...pypistub.File) {
	t.Helper()
	for _, f := range files {
		it, st := e.item(t, pyLocal, "packages/"+project+"/"+f.Name)
		if st != 200 || it.Digests["sha256"] != sha256Hex(f.Body) || it.Size != int64(len(f.Body)) || it.Created.By != pyUploader {
			t.Errorf("the local repository's %s: %d %+v, want %d bytes of SHA-256 %s uploaded by %s", f.Name, st, it, len(f.Body), sha256Hex(f.Body), pyUploader)
		}
	}
}

// withToken is the files of a case's home: the token file and the client's own.
func (e *pyEnv) withToken(more map[string][]byte) map[string][]byte {
	out := map[string][]byte{pyTokenFile: []byte(e.token)}
	for k, v := range more {
		out[k] = v
	}
	return out
}

// ── the cases ────────────────────────────────────────────────────────────────

// pyClient is one client of the image: the command that prints its version and what it must print, from tools/versions.env.
type pyClient struct {
	name, version, pin string
	want               func(pin string) string
}

var pyClients = []pyClient{
	{"pip", "pip --version", "E2E_PYPICLIENTS_PIP_VERSION", func(v string) string { return `^pip ` + regexp.QuoteMeta(v) + ` from ` }},
	{"uv", "uv --version", "E2E_PYPICLIENTS_UV_VERSION", func(v string) string { return `^uv ` + regexp.QuoteMeta(v) + `( |$)` }},
	{"Poetry", "poetry --version", "E2E_PYPICLIENTS_POETRY_VERSION", func(v string) string { return `^Poetry \(version ` + regexp.QuoteMeta(v) + `\)$` }},
	{"Twine", "twine --version", "E2E_PYPICLIENTS_TWINE_VERSION", func(v string) string { return `^twine version ` + regexp.QuoteMeta(v) + ` ` }},
}

// TestR_PYPI_019_PyPIClients is the smoke test of the client pod (`deploy/dev/e2e.sh pypi-clients`): each client is the release its pin
// names, the pod reaches the edge's port with the edge's certificate verified against the dev CA, and every command starts in a clean home.
//
// e2e, set pypi: six `kubectl exec` of a second or less each, no data.
func TestR_PYPI_019_PyPIClients(t *testing.T) {
	for _, c := range pyClients {
		t.Run("R-PYPI-019 "+c.name+" is the release its pin names", func(t *testing.T) {
			out := strings.TrimSpace(pyMust(t, "", c.version))
			if want := regexp.MustCompile(c.want(nugetPinned(t, c.pin))); !want.MatchString(out) {
				t.Errorf("`%s` says %q, want %s (tools/versions.env %s)", c.version, out, want, c.pin)
			}
		})
	}

	// Any HTTP status proves that the handshake passed; a failed verification is the client's error and never reaches Quader.
	t.Run("R-PYPI-019 the pod reaches the edge's port with the edge's certificate verified", func(t *testing.T) {
		u := "https://localhost:" + edgePort(t) + "/api/v1/formats"
		out := pyMust(t, "", `python -c 'import sys, urllib.error, urllib.request
try:
    print(urllib.request.urlopen(sys.argv[1], timeout=10).status)
except urllib.error.HTTPError as e:
    print(e.code)' `+shellQuoteWord(u))
		if code := strings.TrimSpace(out); len(code) != 3 || code == "000" {
			t.Errorf("%s answered %q", u, out)
		}
	})

	t.Run("R-PYPI-019 every command starts in a clean home", func(t *testing.T) {
		out := pyMust(t, "", `echo x >"$HOME/marker"; ls -A "$HOME"`)
		if again := pyMust(t, "", `ls -A "$HOME"`); strings.TrimSpace(again) != "" {
			t.Errorf("a second command meets the state of the first: %q", again)
		}
		if !strings.Contains(out, "marker") {
			t.Errorf("the first command does not run in its home: %q", out)
		}
	})
}

// TestR_PYPI_019_FourClients is the four cases of R-PYPI-025, each in a home of its own on one installation.
//
// e2e, set pypi: the installation (three repositories, a token) and four cases of a few `kubectl exec` each, about 20 s; the data are the
// stub's two wheels (1.2 KB each) and six files of 311 bytes to 1.2 KB built here or by `poetry build`.
func TestR_PYPI_019_FourClients(t *testing.T) {
	e := newPYEnv(t)

	t.Run("R-PYPI-010 R-PYPI-019 R-PYPI-025 twine uploads a wheel and an sdist and stops on Quader's 409 with its text when the bytes changed", func(t *testing.T) {
		first := []pypistub.File{pypistub.Wheel(pyTwine, "1.0.0", "VALUE = 1\n"), pypistub.Sdist(pyTwine, "1.0.0", "VALUE = 1\n")}
		changed := pypistub.Wheel(pyTwine, "1.0.0", "VALUE = 2\n")
		files := map[string][]byte{
			// ~/.pypirc of the setup snippets (R-PYPI-020), the password in TWINE_PASSWORD
			".pypirc":                 []byte("[distutils]\nindex-servers = quader\n\n[quader]\nrepository = " + e.repo(pyLocal) + "\nusername = __token__\n"),
			"changed/" + changed.Name: changed.Body,
		}
		for _, f := range first {
			files["first/"+f.Name] = f.Body
		}
		home := pyHome(t, e.withToken(files))
		const twine = `TWINE_PASSWORD="$QUADER_TOKEN" twine upload --non-interactive --disable-progress-bar --verbose -r quader `

		// Twine 7's form carries sha256_digest and blake2_256_digest; Quader checks the SHA-256 against the bytes (R-PYPI-009).
		before := pyServedNow(t)
		pyMust(t, home, twine+"first/*")
		mid := pyServedNow(t)
		if d := mid.since(t, before); d.of("pypi.upload", "POST", "2") != 2 || d.of("pypi.upload", "POST", "4") != 0 {
			t.Errorf("Quader answered %v to twine's upload, want two uploads answered 2xx", d)
		}
		e.holds(t, pyTwine, first...)

		// Other bytes under a stored name: Quader answers 409 with its line of text, which Twine prints and stops on. (Twine 7 takes
		// --skip-existing for pypi.org and test.pypi.org only and refuses it for any other index before it sends a request.)
		out, err := pyTry(t, home, twine+"changed/*")
		if d := pyServedNow(t).since(t, mid); d.of("pypi.upload", "POST", "409") != 1 || d.of("pypi.upload", "POST", "2") != 0 {
			t.Errorf("Quader answered %v to the upload of other bytes, want one 409", d)
		}
		if err == nil || !strings.Contains(out, "409 Conflict") || !strings.Contains(out, "pypi_file_exists: ") {
			t.Errorf("twine upload of other bytes: %v, want a failure that prints the 409 and Quader's text pypi_file_exists:\n%s", err, tailLines(out, 20))
		}
		e.holds(t, pyTwine, first...)
	})

	t.Run("R-PYPI-017 R-PYPI-019 R-PYPI-025 poetry publishes through the virtual repository into its deploy target and installs from it", func(t *testing.T) {
		mod := pypistub.Module(pyPoetry)
		home := pyHome(t, e.withToken(map[string][]byte{
			"pub/pyproject.toml": []byte("[project]\nname = \"" + pyPoetry + "\"\nversion = \"1.0.0\"\ndescription = \"A test package of the PyPI e2e set\"\n" +
				"requires-python = \">=3.10\"\n\n[tool.poetry]\npackages = [{include = \"" + mod + "\"}]\n\n" +
				"[build-system]\nrequires = [\"poetry-core>=2.0\"]\nbuild-backend = \"poetry.core.masonry.api\"\n"),
			"pub/" + mod + "/__init__.py": []byte("VALUE = \"poetry\"\n"),
			"use/pyproject.toml":          []byte("[project]\nname = \"use\"\nversion = \"0\"\nrequires-python = \">=3.15\"\n\n[tool.poetry]\npackage-mode = false\n"),
		}))
		// The repository and its credential of the setup snippets (R-PYPI-020): `poetry config http-basic` asks for the password at a prompt.
		pyMust(t, home, "poetry config repositories.quader "+shellQuoteWord(e.repo(pyVirtual))+
			` && printf '%s\n' "$QUADER_TOKEN" | poetry config http-basic.quader __token__`)

		before := pyServedNow(t)
		pyMust(t, home, "cd pub && poetry build --no-interaction && poetry publish --no-interaction -r quader")
		mid := pyServedNow(t)
		if d := mid.since(t, before); d.of("pypi.upload", "POST", "2") != 2 {
			t.Errorf("Quader answered %v to poetry's publish, want two uploads answered 2xx", d)
		}
		built := strings.Fields(pyMust(t, home, "cd pub/dist && ls"))
		sort.Strings(built)
		if want := []string{pypistub.Module(pyPoetry) + "-1.0.0-py3-none-any.whl", pypistub.Module(pyPoetry) + "-1.0.0.tar.gz"}; strings.Join(built, " ") != strings.Join(want, " ") {
			t.Fatalf("poetry build wrote %v, want %v", built, want)
		}
		for _, name := range built {
			if it, st := e.item(t, pyLocal, "packages/"+pyPoetry+"/"+name); st != 200 || it.Created.By != pyUploader {
				t.Errorf("the deploy target's %s: %d %+v, want the file uploaded by %s", name, st, it, pyUploader)
			}
		}

		out := pyMust(t, home, "cd use && poetry source add --priority=primary quader "+shellQuoteWord(e.index(pyVirtual))+
			" && poetry add --no-interaction "+pyPoetry+"==1.0.0 && poetry run python -c 'import "+mod+"; print(\"value=\" + "+mod+".VALUE)'")
		if !strings.Contains(out, "value=poetry") {
			t.Errorf("the installed package does not hold the published module:\n%s", tailLines(out, 20))
		}
		d := pyServedNow(t).since(t, mid)
		if d.of("pypi.project.get", "GET", "2") == 0 || d.of("pypi.file.get", "GET", "2") == 0 || d.of("pypi.upload", "POST", "") != 0 {
			t.Errorf("Quader answered %v to poetry's install, want the virtual repository's page and a file", d)
		}
	})

	t.Run("R-PYPI-008 R-PYPI-019 R-PYPI-025 uv skips the file its check URL finds and resolves over the remote from the core metadata alone", func(t *testing.T) {
		wheel := pypistub.Wheel(pyUV, "1.0.0", "VALUE = \"uv\"\n")
		// The snippets of R-PYPI-020: the index in pyproject.toml with its publish URL, the credential in UV_INDEX_QUADER_USERNAME and
		// _PASSWORD. `uv publish --index quader` is `--publish-url <repo> --check-url <index>`, and it reads the check URL and uploads with
		// the index's credential, so it needs no UV_PUBLISH_TOKEN: with --check-url alone uv reads the index without one, takes the 401 and
		// uploads.
		index := func(url string, publish bool) []byte {
			s := "\n[[tool.uv.index]]\nname = \"quader\"\nurl = \"" + url + "\"\ndefault = true\n"
			if publish {
				s += "publish-url = \"" + e.repo(pyLocal) + "\"\n"
			}
			return []byte(s)
		}
		home := pyHome(t, e.withToken(map[string][]byte{
			"pub/dist/" + wheel.Name: wheel.Body,
			"pub/pyproject.toml":     append([]byte("[project]\nname = \""+pyUV+"\"\nversion = \"1.0.0\"\n"), index(e.index(pyLocal), true)...),
			"use/pyproject.toml": append([]byte("[project]\nname = \"use\"\nversion = \"0\"\nrequires-python = \">=3.15\"\ndependencies = [\""+
				pypistub.ProjectUV+"=="+pypistub.CorpusVersion+"\"]\n"), index(e.index(pyVirtual), false)...),
		}))
		const creds = `export UV_INDEX_QUADER_USERNAME=__token__ UV_INDEX_QUADER_PASSWORD="$QUADER_TOKEN"; `
		const publish = creds + `cd pub && uv publish --index quader dist/*`

		before := pyServedNow(t)
		pyMust(t, home, publish)
		mid := pyServedNow(t)
		if d := mid.since(t, before); d.of("pypi.upload", "POST", "2") != 1 {
			t.Errorf("Quader answered %v to uv's publish, want one upload answered 2xx", d)
		}
		e.holds(t, pyUV, wheel)
		out := pyMust(t, home, publish)
		after := pyServedNow(t)
		if d := after.since(t, mid); d.of("pypi.upload", "POST", "") != 0 || d.of("pypi.project.get", "GET", "2") == 0 {
			t.Errorf("Quader answered %v to uv's second publish, want the check URL's page read and no upload", d)
		}
		if !strings.Contains(out, wheel.Name) || !strings.Contains(strings.ToLower(out), "skipping") {
			t.Errorf("uv publish does not say that it skipped %s:\n%s", wheel.Name, tailLines(out, 20))
		}

		// uv lock resolves from the core metadata (.metadata, PEP 658) that the virtual repository serves from the remote, without the
		// wheel; uv sync downloads the wheel to install it. The remote fetched both from the upstream's files host, without the credential.
		e.reset(t)
		pyMust(t, home, creds+"cd use && uv lock")
		locked := pyServedNow(t)
		if d := locked.since(t, after); d.of("pypi.metadata.get", "GET", "2") == 0 || d.of("pypi.file.get", "GET", "") != 0 {
			t.Errorf("Quader answered %v to uv lock, want the core metadata and no file", d)
		}
		out = pyMust(t, home, creds+"cd use && uv sync && .venv/bin/python -c 'import "+pypistub.Module(pypistub.ProjectUV)+" as m; print(\"source=\" + m.SOURCE)'")
		if !strings.Contains(out, "source=pypistub") {
			t.Errorf("the installed package is not the upstream's:\n%s", tailLines(out, 20))
		}
		if d := pyServedNow(t).since(t, locked); d.of("pypi.file.get", "GET", "2") != 1 {
			t.Errorf("Quader answered %v to uv sync, want the wheel once", d)
		}
		c := e.counts(t)
		if c.OfKind(pypistub.KindMetadata, http.MethodGet) == 0 || c.OfKind(pypistub.KindFile, http.MethodGet) == 0 ||
			c.OnHost(e.filesHost) != c.OfKind(pypistub.KindMetadata, "")+c.OfKind(pypistub.KindFile, "") || c.WithAuth(e.filesHost, "") != c.OnHost(e.filesHost) {
			t.Errorf("the upstream saw %+v, want the remote's fetch of the core metadata and of the wheel from %s without a credential", c, e.filesHost)
		}
	})

	t.Run("R-PYPI-013 R-PYPI-019 R-PYPI-025 pip installs with --require-hashes and the credential in .netrc, and an anonymous pip gets the 401", func(t *testing.T) {
		wheel := pypistub.Corpus()[pypistub.ProjectPip][0]
		mod := pypistub.Module(pypistub.ProjectPip)
		pipConf := []byte("[global]\nindex-url = " + e.index(pyRemote) + "\n")
		home := pyHome(t, e.withToken(map[string][]byte{
			// the snippets of R-PYPI-020: the index in pip.conf, the token in ~/.netrc for the index's host
			".config/pip/pip.conf": pipConf,
			".netrc":               []byte("machine localhost login __token__ password " + e.token + "\n"),
			"requirements.txt":     []byte(pypistub.ProjectPip + "==" + pypistub.CorpusVersion + " --hash=sha256:" + sha256Hex(wheel.Body) + "\n"),
		}))
		e.reset(t)
		before := pyServedNow(t)
		out := pyMust(t, home, "pip install --no-input --require-hashes --no-deps --target site -r requirements.txt && cat site/"+mod+"/__init__.py")
		if !strings.Contains(out, `SOURCE = "pypistub"`) {
			t.Errorf("pip did not install the upstream's module:\n%s", tailLines(out, 20))
		}
		if d := pyServedNow(t).since(t, before); d.of("pypi.project.get", "GET", "2") == 0 || d.of("pypi.file.get", "GET", "2") != 1 || d.of("pypi.project.get", "GET", "401") != 0 {
			t.Errorf("Quader answered %v to pip, want the remote's page and the wheel, each with the credential of .netrc at once", d)
		}
		c := e.counts(t)
		if c.OfKind(pypistub.KindPage, http.MethodGet) == 0 || c.OfKind(pypistub.KindFile, http.MethodGet) != 1 || c.WithAuth(e.filesHost, "") != c.OnHost(e.filesHost) {
			t.Errorf("the upstream saw %+v, want the remote's page and one fetch of the wheel from %s without a credential", c, e.filesHost)
		}

		// Without .netrc pip has no credential and, with --no-input and no keyring, asks for none: the 401 ends it. The challenge is the
		// one the edge passed to pip, read once more with the standard library.
		anon := pyHome(t, map[string][]byte{".config/pip/pip.conf": pipConf})
		out, err := pyTry(t, anon, "pip download --no-input --no-deps -vv -d dl "+pypistub.ProjectPip+"=="+pypistub.CorpusVersion)
		if err == nil || !strings.Contains(out, "401") {
			t.Errorf("an anonymous pip: %v, want a failure on the 401:\n%s", err, tailLines(out, 20))
		}
		challenge := pyMust(t, anon, `python -c 'import sys, urllib.error, urllib.request
try:
    urllib.request.urlopen(sys.argv[1], timeout=10)
except urllib.error.HTTPError as e:
    print(e.code, e.headers.get("WWW-Authenticate"))' `+shellQuoteWord(e.index(pyRemote)+pypistub.ProjectPip+"/"))
		if got := strings.TrimSpace(challenge); got != `401 Basic realm="quader"` {
			t.Errorf("the anonymous request of the remote's page is answered %q, want 401 with Basic realm=\"quader\"", got)
		}
	})
}
