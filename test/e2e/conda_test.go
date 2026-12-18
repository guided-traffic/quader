//go:build e2e

package e2e

// The conda acceptance tests (formats/conda.md R-CONDA-020, R-CONDA-025, Q-CONDA-21): conda and mamba of the pinned Miniforge image and
// pixi's pinned release binary, in one client pod (test/e2e/condaclients, deploy/dev/conda-clients.yaml), against a private virtual
// repository over a local one and a remote of the counting conda channel (test/condastub, deploy/dev/condastub.yaml) whose deploy target
// is the local one. The local holds acme-hello, which depends on the remote's stub-dep below 2, so every install reads both members
// through the virtual and chooses between the stub's two versions. Every case runs in a home of its own with a package cache of its own,
// configured by the virtual repository's configure snippets as client-setup renders them (R-CONDA-021), and is one thing a client does
// that no cheaper tier shows:
//
//  1. conda create from the shards (conda's default), with the credential of .netrc.
//  2. The same with repodata_use_shards: false, from the classic index.
//  3. mamba create, through libmamba's own reading of the shards after its HEAD probes.
//  4. pixi add in a new workspace whose channel is the virtual one: rattler's reading of the shards and its check of their hashes.
//  5. conda search without the .netrc: conda fails and names Quader's 401.
//
// The classes, the merge, the indexes, the upstream's checks and every refusal are the integration tier's (test/integration/condalocal,
// condaremote, condavirtual), with the requests as the clients send them. The set stays in the default profile; its data are three
// packages of about 1 KiB built in the test and by the stub. docs/developer/e2e.md#the-conda-tests describes the whole.

import (
	"bytes"
	"context"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/formats/conda/condatest"
	"github.com/guided-traffic/quader/test/condastub"
)

const (
	// The set's repositories: the virtual one's deploy target is the local one.
	condaLocal, condaRemote, condaVirtual = "conda-local", "conda-remote", "conda-all"
	// condaSA reads and deploys on the set's repositories; its token is every client's credential.
	condaSA = "e2e-conda"
	// condaHello is the local's package; it depends on the remote's stub-dep below 2.
	condaHello, condaHelloVersion = "acme-hello", "1.0.0"
)

// condaHelloSpec is the package the set publishes into the local repository.
var condaHelloSpec = condatest.Spec{
	Name: condaHello, Version: condaHelloVersion, Build: "0", Depends: []string{condastub.E2EDep + " <2"}, Paths: true,
}

// condaPod is the client pod and its namespace; a missing setting is a failure, never a skip.
func condaPod(t testing.TB) (ns, pod string) {
	t.Helper()
	prefix, ns := os.Getenv("QUADER_E2E_CONDA_CLIENTS_POD_PREFIX"), os.Getenv("QUADER_E2E_CONDA_CLIENTS_NAMESPACE")
	if prefix == "" || ns == "" {
		t.Fatal("QUADER_E2E_CONDA_CLIENTS_POD_PREFIX or _NAMESPACE is not set; run `deploy/dev/e2e.sh conda-clients`")
	}
	return ns, prefix + "miniforge"
}

// condaTry runs a shell script in the client pod and returns its output (both streams) and the error of a non-zero exit. A home ("" for
// the image's) is the script's HOME and working directory, with a package cache of its own below it; a token reaches the script on its
// standard input as QUADER_TOKEN, never on a command line.
func condaTry(t testing.TB, home, token, script string) (string, error) {
	t.Helper()
	ns, pod := condaPod(t)
	pre := ""
	if home != "" {
		pre = "export HOME=" + shellQuoteWord(home) + ` CONDA_PKGS_DIRS="` + home + `/pkgs"` + "\ncd \"$HOME\" || exit 125\n"
	}
	var stdin io.Reader
	if token != "" {
		pre, stdin = pre+"read -r QUADER_TOKEN; export QUADER_TOKEN\n", strings.NewReader(token+"\n")
	}
	args := []string{"--context", cfg.kubeContext, "-n", ns, "exec", "-c", "client"}
	if stdin != nil {
		args = append(args, "-i")
	}
	args = append(args, pod, "--", "sh", "-c", pre+script)
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()
	cmd := exec.CommandContext(ctx, "kubectl", args...)
	var out bytes.Buffer
	cmd.Stdin, cmd.Stdout, cmd.Stderr = stdin, &out, &out
	err := cmd.Run()
	return out.String(), err
}

// condaMust is condaTry that fails the test on a non-zero exit, with the script and the end of the output.
func condaMust(t testing.TB, home, token, script string) string {
	t.Helper()
	out, err := condaTry(t, home, token, script)
	if err != nil {
		t.Fatalf("%v\n%s\n%s", err, script, tailLines(out, 40))
	}
	return out
}

// condaHome makes a home of the case's own in the pod, removed when the test ends.
func condaHome(t *testing.T) string {
	t.Helper()
	home := strings.TrimSpace(condaMust(t, "", "", "mktemp -d /tmp/quader-home.XXXXXX"))
	if !strings.HasPrefix(home, "/tmp/quader-home.") {
		t.Fatalf("mktemp answered %q", home)
	}
	t.Cleanup(func() {
		if out, err := condaTry(t, "", "", "rm -rf "+shellQuoteWord(home)); err != nil {
			t.Logf("removing %s: %v %s", home, err, out)
		}
	})
	return home
}

// TestR_CONDA_025_CondaClients is the smoke test of the client pod (`deploy/dev/e2e.sh conda-clients`): the image runs the conda of the
// Miniforge release its pin names, mamba 2 and the pixi of its pin, Miniforge's own channel configuration is gone, and the edge's
// certificate is verified against the dev CA by both bundles the clients read: conda's and mamba's, and the system's, which pixi reads.
//
// e2e, set conda: six `kubectl exec` of a second or less each, no data.
func TestR_CONDA_025_CondaClients(t *testing.T) {
	t.Run("R-CONDA-020 the clients are the versions their pins name", func(t *testing.T) {
		ref, _, _ := strings.Cut(nugetPinned(t, "E2E_CONDACLIENTS_IMAGE"), "@")
		tag := ref[strings.LastIndex(ref, ":")+1:]
		release, _, _ := strings.Cut(tag, "-")
		if out := strings.TrimSpace(condaMust(t, "", "", "conda --version")); out != "conda "+release {
			t.Errorf("conda --version: %q, want conda %s of the tag %s", out, release, tag)
		}
		if out := strings.TrimSpace(condaMust(t, "", "", "mamba --version")); !strings.HasPrefix(out, "2.") {
			t.Errorf("mamba --version: %q, want 2.x", out)
		}
		pixi := strings.TrimPrefix(nugetPinned(t, "E2E_CONDACLIENTS_PIXI_VERSION"), "v")
		if out := strings.TrimSpace(condaMust(t, "", "", "pixi --version")); out != "pixi "+pixi {
			t.Errorf("pixi --version: %q, want pixi %s", out, pixi)
		}
		if out, err := condaTry(t, "", "", "test ! -s /opt/conda/.condarc"); err != nil {
			t.Errorf("the image's /opt/conda/.condarc is not empty, so its channels would join every case's: %v %s", err, out)
		}
	})
	t.Run("R-CONDA-020 both bundles verify the edge's certificate", func(t *testing.T) {
		u := shellQuoteWord("https://localhost:" + edgePort(t) + "/")
		if out, err := condaTry(t, "", "", "wget -q -O /dev/null "+u); err != nil {
			t.Errorf("wget with the system bundle: %v %s", err, out)
		}
		py := `import ssl, sys, urllib.request, certifi; urllib.request.urlopen(sys.argv[1], context=ssl.create_default_context(cafile=certifi.where()))`
		if out, err := condaTry(t, "", "", "/opt/conda/bin/python -c "+shellQuoteWord(py)+" "+u); err != nil {
			t.Errorf("python with conda's bundle: %v %s", err, out)
		}
	})
}

// ── the installation of the set ──────────────────────────────────────────────

// condaSnippet is one configure snippet of client-setup: a file's content, or a script when it names no file.
type condaSnippet struct {
	ID       string `json:"id"`
	FileName string `json:"fileName"`
	Content  string `json:"content"`
}

// condaEnv is the set's installation: the administrator, the service account's token and the virtual repository's configure snippets
// by client.
type condaEnv struct {
	adm      *api
	token    string
	snippets map[string][]condaSnippet
}

func newCondaEnv(t *testing.T) *condaEnv {
	t.Helper()
	host := os.Getenv("QUADER_E2E_CONDASTUB_HOST")
	if host == "" {
		t.Fatal("QUADER_E2E_CONDASTUB_HOST is not set; run `deploy/dev/e2e.sh conda`")
	}
	e := &condaEnv{adm: adminAPI(t)}
	ensureSA(t, e.adm, condaSA)
	ensurePolicy(t, e.adm, condaSA, []string{"conda-*"}, [2]any{"sa:" + condaSA, []string{"read", "deploy"}})
	e.token = freshSAToken(t, e.adm, condaSA, 3600, map[string]any{"inherit": true}).Token

	for _, k := range []string{condaVirtual, condaLocal, condaRemote} {
		deleteRepository(t, e.adm, k)
	}
	// All three are private (the default visibility): a client without the credential is answered 401.
	e.create(t, map[string]any{
		"key": condaRemote, "class": "remote", "format": "conda",
		"remote": map[string]any{"url": "https://" + host + "/" + condastub.E2EChannel + "/"},
	})
	e.create(t, map[string]any{"key": condaLocal, "class": "local", "format": "conda"})
	e.create(t, map[string]any{
		"key": condaVirtual, "class": "virtual", "format": "conda",
		"virtual": map[string]any{"members": []string{condaLocal, condaRemote}, "deployTarget": condaLocal},
	})

	e.snippets = map[string][]condaSnippet{}
	for _, client := range []string{"conda", "mamba", "pixi"} {
		var setup struct {
			Snippets []condaSnippet `json:"snippets"`
		}
		e.adm.get(repoAPI(condaVirtual)+"/client-setup?client="+client+"&credentials=env").want(t, "client setup of "+condaVirtual+" for "+client, 200).JSON(t, &setup)
		for _, s := range setup.Snippets {
			if strings.HasPrefix(s.ID, client+".configure.") {
				e.snippets[client] = append(e.snippets[client], s)
			}
		}
		if len(e.snippets[client]) == 0 {
			t.Fatalf("client-setup of %s for %s has no configure snippet: %+v", condaVirtual, client, setup)
		}
	}
	return e
}

// create makes a repository of the set; one that an aborted run left was deleted before, and its deletion is a job, so a 409 is waited
// out. The repositories go with the test, the virtual one first.
func (e *condaEnv) create(t *testing.T, body map[string]any) {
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

// publish uploads a package through the virtual repository into its deploy target, as the publish snippet's curl -T does (the image
// has no curl), and waits until every packages replica lets the token read it through the virtual repository: the bound of R-AUTHZ-028
// for the new policy and the local's commit of the file.
func (e *condaEnv) publish(t testing.TB, s condatest.Spec) {
	t.Helper()
	p := "/api/conda/" + repoRef(condaVirtual) + "/noarch/" + condatest.FileName(s)
	body := condatest.Build(s)
	var r reply
	// The policy of the token may not have reached the replica that takes the upload yet.
	waitFor(t, "the upload of "+p, 30*time.Second, 200*time.Millisecond, func() bool {
		r = newAPI(t).withToken(e.token).do(http.MethodPut, p, body, "Content-Type", "application/octet-stream")
		return r.Status != 401 && r.Status != 403
	})
	r.want(t, "publish "+p, 201)
	awaitPathOnEveryReplica(t, e.token, p)
}

// configure writes the virtual repository's configure snippets of the client into a home, in their order: a file's content into the
// file it names (~ is the home, a relative name is below the working directory), a script run as it is, stopping at its first failed
// command. It runs in dir below the home ("" for the home itself).
func (e *condaEnv) configure(t testing.TB, home, dir, client string) {
	t.Helper()
	var b strings.Builder
	b.WriteString("set -e\n")
	if dir != "" {
		b.WriteString("mkdir -p " + shellQuoteWord(dir) + " && cd " + shellQuoteWord(dir) + "\n")
	}
	for _, s := range e.snippets[client] {
		if s.FileName == "" {
			b.WriteString(s.Content + "\n")
			continue
		}
		f := s.FileName
		if strings.HasPrefix(f, "~/") {
			f = home + f[1:]
		}
		b.WriteString("mkdir -p " + shellQuoteWord(path.Dir(f)) + "\ncat >" + shellQuoteWord(f) + " <<'QUADER_SNIPPET'\n" + s.Content)
		if !strings.HasSuffix(s.Content, "\n") {
			b.WriteString("\n")
		}
		b.WriteString("QUADER_SNIPPET\n")
	}
	condaMust(t, home, e.token, b.String())
}

// condaInstalled fails unless the environment below the home holds the data files of acme-hello and of the stub's version 1.0.0 of
// stub-dep, which acme-hello's depends chose over 2.0.0.
func condaInstalled(t testing.TB, home, env string) {
	t.Helper()
	for _, want := range []string{condaHello + " " + condaHelloVersion + " 0", condastub.E2EDep + " 1.0.0 0"} {
		name, _, _ := strings.Cut(want, " ")
		f := env + "/share/" + name + "/data.txt"
		if out, err := condaTry(t, home, "", "cat "+shellQuoteWord(f)); err != nil || strings.TrimSpace(out) != want {
			t.Errorf("%s: %v %q, want %q", f, err, out, want)
		}
	}
}

// ── what Quader served ───────────────────────────────────────────────────────

// condaServed is how many requests of each of conda's routes the serving replicas have answered, by "<route> <method> <status>": the sum
// of quader_http_requests_total over every replica that opens the client listener (the route name is the handler label).
type condaServed map[string]float64

var condaRequestLine = regexp.MustCompile(`^quader_http_requests_total\{(.*)\} (\S+)$`)

func condaServedNow(t testing.TB) condaServed {
	t.Helper()
	out := condaServed{}
	for _, p := range livePods(t, selServing) {
		code, body := ops(p.Name, "/metrics")
		if code != 200 {
			t.Fatalf("%s :8081/metrics = %d", p.Name, code)
		}
		for _, l := range strings.Split(body, "\n") {
			m := condaRequestLine.FindStringSubmatch(l)
			if m == nil {
				continue
			}
			labels := map[string]string{}
			for _, kv := range strings.Split(m[1], ",") {
				k, v, _ := strings.Cut(kv, "=")
				labels[k] = strings.Trim(v, `"`)
			}
			if !strings.HasPrefix(labels["handler"], "conda.") {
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
func (after condaServed) since(t testing.TB, before condaServed) condaServed {
	t.Helper()
	out := condaServed{}
	for k, v := range after {
		d := v - before[k]
		if d < 0 {
			t.Fatalf("the counter of %s went down from %v to %v: a replica restarted during the case", k, before[k], v)
		}
		if d > 0 {
			out[k] = d
		}
	}
	return out
}

// of is the number of answers of a route and method ("" for any) whose status starts with the class ("2", "401").
func (s condaServed) of(route, method, status string) float64 {
	n := 0.0
	for k, v := range s {
		f := strings.Fields(k)
		if len(f) == 3 && f[0] == route && (method == "" || f[1] == method) && strings.HasPrefix(f[2], status) {
			n += v
		}
	}
	return n
}

// ── the cases ────────────────────────────────────────────────────────────────

// TestR_CONDA_025_FiveClientCases is the five cases of R-CONDA-025, each in a home and a package cache of its own on one installation.
//
// e2e, set conda: the installation (three repositories, a token), one upload and five cases of a few `kubectl exec` each; the data are
// acme-hello of about 1 KiB built here and the stub's two versions of stub-dep, with indexes and shards of under 1 KiB each.
func TestR_CONDA_025_FiveClientCases(t *testing.T) {
	e := newCondaEnv(t)
	e.publish(t, condaHelloSpec)

	t.Run("R-CONDA-006 R-CONDA-017 R-CONDA-020 R-CONDA-021 conda create installs the local's package and the remote's dependency from the virtual repository's shards with the credential of .netrc", func(t *testing.T) {
		home := condaHome(t)
		e.configure(t, home, "", "conda")
		if out := condaMust(t, home, "", "stat -c %a .netrc; cat .condarc"); !strings.HasPrefix(out, "600\n") || strings.Contains(out, e.token) {
			t.Errorf("the snippets wrote %q: want a .netrc of mode 600 and a .condarc without the token", out)
		}
		before := condaServedNow(t)
		condaMust(t, home, "", "conda create --yes --quiet --prefix \"$HOME/env\" "+condaHello)
		d := condaServedNow(t).since(t, before)
		t.Logf("served: %v", d)
		// The platform's subdir holds nothing: its shard index answers 404, and so does its classic index, which conda asks for then.
		if d.of("conda.shards.get", "", "2") == 0 || d.of("conda.shard.get", "", "2") == 0 || d.of("conda.repodata.get", "", "2") != 0 {
			t.Errorf("conda read %v, want the shard index and shards and no classic index", d)
		}
		condaInstalled(t, home, home+"/env")
	})

	t.Run("R-CONDA-007 R-CONDA-018 conda create with repodata_use_shards false installs from the virtual repository's classic index", func(t *testing.T) {
		home := condaHome(t)
		e.configure(t, home, "", "conda")
		before := condaServedNow(t)
		condaMust(t, home, "", "echo 'repodata_use_shards: false' >>.condarc && conda create --yes --quiet --prefix \"$HOME/env\" "+condaHello)
		d := condaServedNow(t).since(t, before)
		t.Logf("served: %v", d)
		if d.of("conda.repodata.get", "", "2") == 0 || d.of("conda.shards.get", "", "") != 0 || d.of("conda.shard.get", "", "") != 0 {
			t.Errorf("conda read %v, want the classic index and no shards", d)
		}
		condaInstalled(t, home, home+"/env")
	})

	t.Run("R-CONDA-006 R-CONDA-020 mamba create installs from the virtual repository's shards after its HEAD probes", func(t *testing.T) {
		home := condaHome(t)
		e.configure(t, home, "", "mamba")
		// mamba 2.9 loads every channel mirrored_channels names beside those of channels, and the snippet's conda-forge is the project
		// upstream's preset repository, which this installation has switched off (repositories-and-proxy.md R-REPO-068): with the block
		// mamba fails on "Subdir conda-forge/noarch not loaded!" (formats/conda.md R-CONDA-021, Q-CONDA-71). The case reads the
		// repository; it holds that the block is still there, so a change of the snippet changes the case.
		condaMust(t, home, "", "grep -q '^mirrored_channels:' .condarc && sed -i '/^mirrored_channels:/,$d' .condarc")
		before := condaServedNow(t)
		condaMust(t, home, "", "mamba create --yes --quiet --prefix \"$HOME/env\" "+condaHello)
		d := condaServedNow(t).since(t, before)
		t.Logf("served: %v", d)
		// libmamba asks a subdir's shard index with HEAD before it fetches it, which no other client of the set does.
		if d.of("conda.shards.get", "HEAD", "2") == 0 || d.of("conda.shards.get", "GET", "2") == 0 || d.of("conda.shard.get", "", "2") == 0 ||
			d.of("conda.file.get", "GET", "2") < 2 {
			t.Errorf("mamba read %v, want the shard index after its HEAD, shards and both package files", d)
		}
		condaInstalled(t, home, home+"/env")
	})

	t.Run("R-CONDA-006 R-CONDA-020 pixi add installs from the virtual repository's shards in a new workspace", func(t *testing.T) {
		home := condaHome(t)
		e.configure(t, home, "ws", "pixi")
		before := condaServedNow(t)
		condaMust(t, home, "", `cd ws && case "$(uname -m)" in aarch64) p=linux-aarch64 ;; *) p=linux-64 ;; esac &&
echo "platforms = [\"$p\"]" >>pixi.toml && pixi add `+condaHello)
		d := condaServedNow(t).since(t, before)
		t.Logf("served: %v", d)
		if d.of("conda.shards.get", "", "2") == 0 || d.of("conda.shard.get", "", "2") == 0 || d.of("conda.repodata.get", "", "2") != 0 {
			t.Errorf("pixi read %v, want the shard index and shards and no classic index", d)
		}
		condaInstalled(t, home, home+"/ws/.pixi/envs/default")
	})

	t.Run("R-CONDA-020 without the .netrc conda search fails and names Quader's 401", func(t *testing.T) {
		home := condaHome(t)
		e.configure(t, home, "", "conda")
		out, err := condaTry(t, home, "", "rm .netrc && conda search "+condaHello)
		if err == nil || !strings.Contains(out, "401") {
			t.Errorf("conda search without a credential: %v %s, want a failure that names the 401", err, tailLines(out, 20))
		}
	})
}
