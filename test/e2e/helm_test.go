//go:build e2e

package e2e

// The Helm acceptance tests (formats/helm.md R-HELM-019, R-HELM-024, Q-HELM-25): the pinned helm of the runner with the pinned push plugin
// (cm-push, tools/versions.env HELM_PUSH_VERSION), on the host and in a home of the case's own, against a local repository, a remote
// repository of the counting Helm chart repository test upstream (test/helmstub, deploy/dev/helmstub.yaml), whose index names one archive on
// a second host, and a virtual repository over both whose deploy target is the local one. Each case is one thing a client does that no
// cheaper tier shows:
//
//  1. local: an anonymous `helm repo add` is refused; `helm repo add --password-stdin`, `helm cm-push` of a chart and the `.prov` beside it,
//     `helm search repo`, `helm pull --verify` and `helm verify` against the served `.prov` with a key made for the test, `helm template`.
//  2. remote: `helm repo add` and `helm template` of the chart whose archive the upstream's index names on its second host, which the remote
//     fetches without the credential.
//  3. virtual: `helm cm-push` of a chart directory through the virtual repository into its deploy target, the merged `helm search repo`,
//     and `helm dependency update` of a chart whose dependencies name the virtual repository's URL, with the credential `helm repo add`
//     stored.
//
// The last subtest records what helm prints on Quader's 403 and 503 of an archive (R-MAL-016's Helm row): a reader whose remote fills only
// for deploy (R-AUTHZ-008) and an upstream that answers 429. The protocol's sequences, the merge, the shadowing check and every refusal are
// the integration tier's (test/integration/helmlocal, helmremote, helmvirtual). The set stays in the default profile; its data are the stub's
// three charts of about 400 bytes (helmstub.Corpus) and three charts of the same size and one `.prov` of about 600 bytes built here.
// docs/developer/e2e.md#the-helm-tests describes the whole.

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/openpgp"
	"github.com/guided-traffic/quader/test/helmstub"
	"github.com/guided-traffic/quader/test/stubkit"
)

const (
	// The set's repositories: the virtual one's deploy target is the local one; the frozen remote fills only for deploy (R-AUTHZ-008).
	helmLocal, helmRemote, helmVirtual, helmFrozen = "helm-local", "helm-remote", "helm-all", "helm-frozen"
	// helmSA reads and deploys on the set's repositories; helmReader reads the frozen remote alone.
	helmSA, helmReader = "e2e-helm", "e2e-helm-reader"
	// The charts the cases build: the signed one and the plugin's of the local case, the one pushed through the virtual repository, and
	// the umbrella.
	helmSigned, helmPlain, helmPushed, helmUmbrella = "e2e-signed", "e2e-plain", "e2e-pushed", "e2e-umbrella"
)

// helmEnv is the set's installation: the tokens, the repositories, the test upstream's control and the edge's address on the host.
type helmEnv struct {
	adm      *api
	token    string
	reader   string
	stub     *stubControl
	cdnHost  string
	base     string // https://localhost:<edge port>
	plugins  string // the directory HELM_PLUGINS names: the push plugin at its pin
	upstream string // the remotes' upstream URL
}

func newHelmEnv(t *testing.T) *helmEnv {
	t.Helper()
	host, cdn, plugins := os.Getenv("QUADER_E2E_HELMSTUB_HOST"), os.Getenv("QUADER_E2E_HELMSTUB_CDN_HOST"), os.Getenv("QUADER_E2E_HELM_PLUGINS")
	if host == "" || cdn == "" || plugins == "" {
		t.Fatal("QUADER_E2E_HELMSTUB_HOST, _CDN_HOST or QUADER_E2E_HELM_PLUGINS is not set; run `deploy/dev/e2e.sh helm`")
	}
	e := &helmEnv{
		adm: adminAPI(t), cdnHost: cdn, base: "https://localhost:" + edgePort(t), plugins: plugins,
		upstream: "https://" + host + "/" + helmstub.CorpusDir + "/",
	}
	e.stub = newStubControl(t, "svc/helmstub", host, "quader-helmstub", 30*time.Second)
	ensureSA(t, e.adm, helmSA)
	ensurePolicy(t, e.adm, helmSA, []string{"helm-*"}, [2]any{"sa:" + helmSA, []string{"read", "deploy"}})
	e.token = freshSAToken(t, e.adm, helmSA, 3600, map[string]any{"inherit": true}).Token
	// A policy names existing repositories or a pattern: the reader's names the frozen remote alone, by its key as a pattern.
	ensureSA(t, e.adm, helmReader)
	ensurePolicy(t, e.adm, helmReader, []string{helmFrozen + "*"}, [2]any{"sa:" + helmReader, []string{"read"}})
	e.reader = freshSAToken(t, e.adm, helmReader, 3600, map[string]any{"inherit": true}).Token

	for _, key := range []string{helmVirtual, helmLocal, helmRemote, helmFrozen} {
		deleteRepository(t, e.adm, key)
	}
	// The remotes are private (the default visibility). The index names one archive on the upstream's second host, which the remote
	// reaches without the credential, as a repository that keeps its archives on a CDN (R-HELM-013).
	remote := func(key, fill string) map[string]any {
		return map[string]any{"key": key, "class": "remote", "format": "helm", "remote": map[string]any{
			"url": e.upstream, "cacheFillAction": fill, "extraHosts": []any{map[string]any{"pattern": cdn, "sendCredentials": false}},
		}}
	}
	e.create(t, remote(helmRemote, "read"))
	e.create(t, remote(helmFrozen, "deploy"))
	e.create(t, map[string]any{"key": helmLocal, "class": "local", "format": "helm"})
	e.create(t, map[string]any{
		"key": helmVirtual, "class": "virtual", "format": "helm",
		"virtual": map[string]any{"members": []string{helmLocal, helmRemote}, "deployTarget": helmLocal},
	})
	// The frozen remote's index is a fill too (R-AUTHZ-008): the service account, which deploys, fills it, and the reader reads it after.
	helmReadableOnEveryReplica(t, e.token, helmLocal, helmVirtual, helmFrozen)
	helmReadableOnEveryReplica(t, e.reader, helmFrozen)
	return e
}

// create makes a repository of the set; one that an aborted run left was deleted before, and its deletion is a job, so a 409 is waited
// out. The repositories go with the test, the virtual one first.
func (e *helmEnv) create(t *testing.T, body map[string]any) {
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

// helmReadableOnEveryReplica waits until each packages replica lets the token read the new repositories (the bound of R-AUTHZ-028 plus one
// second for the poll and the request): the index answers 200. The index of the remote asks the upstream once, which also gives the
// virtual repository's shadowing check the remote's names (R-HELM-017) before the first upload.
func helmReadableOnEveryReplica(t testing.TB, token string, keys ...string) {
	t.Helper()
	addrs, stop := packagesForwardsEvery(t)
	defer stop()
	const within = 10 * time.Second
	for i, addr := range addrs {
		a := apiAtPod(t, addr, token)
		for _, key := range keys {
			start := time.Now()
			for {
				r := a.getOverForward("/api/helm/" + repoRef(key) + "/index.yaml")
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

// repo is a repository's URL on the host, what `helm repo add` takes.
func (e *helmEnv) repo(key string) string { return e.base + "/api/helm/" + repoRef(key) + "/" }

// counts reads the test upstream's counters; reset zeroes them.
func (e *helmEnv) counts(t testing.TB) stubkit.Counts {
	t.Helper()
	var c stubkit.Counts
	if err := json.Unmarshal(e.stub.send(t, http.MethodGet, "/-/stub/counts", nil), &c); err != nil {
		t.Fatal(err)
	}
	return c
}

func (e *helmEnv) reset(t testing.TB) { e.stub.send(t, http.MethodPost, "/-/stub/reset", nil) }

// helmItem is a file of a repository as the API describes it.
type helmItem struct {
	Size    int64             `json:"size"`
	Digests map[string]string `json:"digests"`
	Created struct {
		By string `json:"by"`
	} `json:"created"`
}

// item reads a file of a repository with the administrator's token: what the repository holds, without asking an upstream.
func (e *helmEnv) item(t testing.TB, repo, path string) (helmItem, int) {
	t.Helper()
	r := e.adm.get(repoAPI(repo) + "/items?path=" + url.QueryEscape(path))
	var it helmItem
	if r.Status == 200 {
		r.JSON(t, &it)
	}
	return it, r.Status
}

// helmUploader is the creator the API names for a file the set's service account uploaded.
const helmUploader = "service_account:" + helmSA

// ── helm in a home of its own ────────────────────────────────────────────────

// helmHome is a home of helm's own: its configuration, cache and data in a directory of the test, the push plugin of the pin, and nothing
// of the host's HELM_* settings.
type helmHome struct {
	dir string
	env []string
}

// home is a home of the set helm: the push plugin of its pin.
func (e *helmEnv) home(t *testing.T) *helmHome {
	t.Helper()
	return newHelmHome(t, "HELM_PLUGINS="+e.plugins)
}

// newHelmHome is a home of helm's own in a directory of the test, with the variables of extra (`NAME=value`) set: the Helm set's homes
// and the Helm case of the set oci (oci_helm_test.go) start from it.
func newHelmHome(t *testing.T, extra ...string) *helmHome {
	t.Helper()
	dir := t.TempDir()
	env := []string{}
	for _, kv := range os.Environ() {
		if !strings.HasPrefix(kv, "HELM_") {
			env = append(env, kv)
		}
	}
	env = append(env, "HELM_CONFIG_HOME="+filepath.Join(dir, "config"), "HELM_CACHE_HOME="+filepath.Join(dir, "cache"),
		"HELM_DATA_HOME="+filepath.Join(dir, "data"))
	return &helmHome{dir: dir, env: append(env, extra...)}
}

// try runs helm with the arguments and stdin ("" for none) and returns its output (both streams) and the error of a non-zero exit.
func (h *helmHome) try(t testing.TB, stdin string, args ...string) (string, error) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	cmd := exec.CommandContext(ctx, "helm", args...)
	cmd.Env, cmd.Dir = h.env, h.dir
	if stdin != "" {
		cmd.Stdin = strings.NewReader(stdin)
	}
	var out bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &out
	err := cmd.Run()
	return out.String(), err
}

// must is try that fails the test on a non-zero exit, with the command and the end of the output.
func (h *helmHome) must(t testing.TB, stdin string, args ...string) string {
	t.Helper()
	out, err := h.try(t, stdin, args...)
	if err != nil {
		t.Fatalf("helm %s: %v\n%s", strings.Join(args, " "), err, tailLines(out, 30))
	}
	return out
}

// add is `helm repo add <alias> <repo> --username quader --password-stdin --ca-file <dev CA>`, the snippet of R-HELM-020: the token on
// stdin, never on the command line.
func (h *helmHome) add(t testing.TB, alias, repo, token string) {
	t.Helper()
	h.must(t, token+"\n", "repo", "add", alias, repo, "--username", "quader", "--password-stdin", "--ca-file", cfg.caFile)
}

// curl runs curl in the home with the dev CA and the token as the password of the user quader on standard input (curl --config -), and
// fails the test unless the answer is below 400.
func (h *helmHome) curl(t testing.TB, token string, args ...string) string {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	cmd := exec.CommandContext(ctx, "curl", append([]string{"-sS", "--fail-with-body", "--cacert", cfg.caFile, "--config", "-"}, args...)...)
	cmd.Env, cmd.Dir = h.env, h.dir
	cmd.Stdin = strings.NewReader(`user = "quader:` + token + `"` + "\n")
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("curl %s: %v\n%s", strings.Join(args, " "), err, out)
	}
	return string(out)
}

// write writes files below the home (relative path to content).
func (h *helmHome) write(t testing.TB, files map[string][]byte) {
	t.Helper()
	for name, b := range files {
		p := filepath.Join(h.dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, b, 0o644); err != nil { //nolint:gosec // test files
			t.Fatal(err)
		}
	}
}

// searchLists says whether the table `helm search repo` printed has a row of the chart: a line whose first field is <alias>/<name>.
func searchLists(out, chart string) bool {
	for _, l := range strings.Split(out, "\n") {
		if f := strings.Fields(l); len(f) > 0 && f[0] == chart {
			return true
		}
	}
	return false
}

// chartDir is the files of a chart of helmstub.ChartFiles below dir/<name>/, for a home's write.
func chartDir(name, version, source string) map[string][]byte {
	out := map[string][]byte{}
	for _, f := range helmstub.ChartFiles(name, version, source) {
		out[name+"/"+f[0]] = []byte(f[1])
	}
	return out
}

// signedChart is a chart's archive and its provenance file as `helm package --sign` writes them, signed with a key made here, and the key's
// public half in ASCII armour, the keyring `helm verify` takes.
func signedChart(t testing.TB, name, version, source string) (archive, prov, keyring []byte) {
	t.Helper()
	archive = helmstub.ChartArchive(name, version, source)
	created := time.Now().UTC().Add(-time.Hour).Truncate(time.Second)
	secret, public, _, err := openpgp.Generate("Helm e2e publisher", created)
	if err != nil {
		t.Fatal(err)
	}
	key, err := openpgp.ParseSecret(secret, nil, time.Now(), openpgp.DefaultLimits())
	if err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(archive)
	text := helmstub.ChartFiles(name, version, source)[0][1] + "...\nfiles:\n  " + name + "-" + version + ".tgz: sha256:" + hex.EncodeToString(sum[:]) + "\n"
	prov, err = openpgp.ClearSign([]byte(text), []*openpgp.Key{key}, created.Add(time.Minute))
	if err != nil {
		t.Fatal(err)
	}
	return archive, prov, public
}

// TestR_HELM_019_R_HELM_024_HelmAndThePushPlugin is the three cases of R-HELM-024 and what helm prints on Quader's 403 and 503, each case
// in a home of its own on one installation.
//
// e2e, set helm: the installation (four repositories, two tokens) and three cases of a few helm commands each, about 20 s; the data are the
// stub's three charts of about 400 bytes and three charts of the same size and one `.prov` of about 600 bytes built here.
func TestR_HELM_019_R_HELM_024_HelmAndThePushPlugin(t *testing.T) {
	e := newHelmEnv(t)

	t.Run("R-HELM-009 R-HELM-019 R-HELM-023 helm cm-push, curl, search, pull --verify, verify and template against a local repository", func(t *testing.T) {
		archive, prov, keyring := signedChart(t, helmSigned, "0.1.0", "local")
		plain := helmstub.ChartArchive(helmPlain, "0.1.0", "plugin")
		h := e.home(t)
		signed, pushed := helmSigned+"-0.1.0.tgz", helmPlain+"-0.1.0.tgz"
		h.write(t, map[string][]byte{"push/" + signed: archive, "push/" + signed + ".prov": prov, "push/" + pushed: plain, "publisher.asc": keyring, "pulled/.keep": nil})

		// Without credentials the index answers 401 with the challenge, which helm reports; with them it is added.
		if out, err := h.try(t, "", "repo", "add", "anonymous", e.repo(helmLocal), "--ca-file", cfg.caFile); err == nil || !strings.Contains(out, "401") {
			t.Errorf("an anonymous helm repo add: %v, want a failure that names the 401:\n%s", err, tailLines(out, 10))
		}
		h.add(t, "quader", e.repo(helmLocal), e.token)

		// The plugin reads the upload path from serverInfo.contextPath of the cached index and the credential helm repo add stored, but not
		// its CA file: a private CA needs --ca-file once more. It loads the chart and packages it anew before it posts it (field chart alone),
		// so a signed chart goes up with curl, the archive and its .prov in one form, as the publish snippet of R-HELM-020 sends it, the
		// credential on standard input.
		h.must(t, "", "cm-push", "push/"+pushed, "quader", "--ca-file", cfg.caFile)
		h.curl(t, e.token, "-F", "chart=@push/"+signed, "-F", "prov=@push/"+signed+".prov", e.repo(helmLocal)+"api/charts")
		for _, p := range []string{"charts/" + helmPlain + "/" + pushed, "charts/" + helmSigned + "/" + signed, "charts/" + helmSigned + "/" + signed + ".prov"} {
			if it, st := e.item(t, helmLocal, p); st != 200 || it.Created.By != helmUploader {
				t.Errorf("the local repository's %s: %d %+v, want the file uploaded by %s", p, st, it, helmUploader)
			}
		}

		h.must(t, "", "repo", "update", "quader")
		out := h.must(t, "", "search", "repo", "quader/")
		for _, c := range []string{helmSigned, helmPlain} {
			if !searchLists(out, "quader/"+c) {
				t.Errorf("helm search repo does not list %s:\n%s", c, out)
			}
		}
		out = h.must(t, "", "pull", "quader/"+helmSigned, "--version", "0.1.0", "--verify", "--keyring", "publisher.asc", "-d", "pulled")
		if !strings.Contains(out, "Helm e2e publisher") {
			t.Errorf("helm pull --verify does not name the signer:\n%s", out)
		}
		out = h.must(t, "", "verify", "pulled/"+signed, "--keyring", "publisher.asc")
		if !strings.Contains(out, "Helm e2e publisher") || !strings.Contains(out, "sha256:"+sha256Hex(archive)) {
			t.Errorf("helm verify of the pulled archive and its .prov:\n%s", out)
		}
		out = h.must(t, "", "template", "rel", "quader/"+helmPlain, "--version", "0.1.0")
		if !strings.Contains(out, "name: rel-"+helmPlain) || !strings.Contains(out, `source: "plugin"`) {
			t.Errorf("helm template of the chart the plugin pushed:\n%s", out)
		}
	})

	t.Run("R-HELM-013 R-HELM-019 helm template over a remote whose index names the archive on a second host", func(t *testing.T) {
		h := e.home(t)
		h.add(t, "quader", e.repo(helmRemote), e.token)
		out := h.must(t, "", "search", "repo", "quader/")
		for _, c := range []string{helmstub.ChartCDN, helmstub.ChartRelative} {
			if !searchLists(out, "quader/"+c) {
				t.Errorf("helm search repo does not list the upstream's %s:\n%s", c, out)
			}
		}
		e.reset(t)
		out = h.must(t, "", "template", "rel", "quader/"+helmstub.ChartCDN, "--version", helmstub.CorpusVersion)
		if !strings.Contains(out, "name: rel-"+helmstub.ChartCDN) || !strings.Contains(out, `source: "helmstub-cdn"`) {
			t.Errorf("helm template of the upstream's chart:\n%s", out)
		}
		c := e.counts(t)
		if c.OfKind(helmstub.KindArchive, http.MethodGet) != 1 || c.OnHost(e.cdnHost) != 1 || c.WithAuth(e.cdnHost, "") != 1 {
			t.Errorf("the upstream saw %+v, want one fetch of the archive from %s without a credential", c, e.cdnHost)
		}
	})

	t.Run("R-HELM-017 R-HELM-018 R-HELM-019 helm cm-push through a virtual repository and dependency update from it", func(t *testing.T) {
		h := e.home(t)
		h.add(t, "quader", e.repo(helmVirtual), e.token)
		umbrella := "apiVersion: v2\nname: " + helmUmbrella + "\nversion: 0.1.0\ndependencies:\n" +
			"  - name: " + helmPushed + "\n    version: 0.1.0\n    repository: " + e.repo(helmVirtual) + "\n" +
			"  - name: " + helmstub.ChartCDN + "\n    version: " + helmstub.CorpusVersion + "\n    repository: " + e.repo(helmVirtual) + "\n"
		files := chartDir(helmPushed, "0.1.0", "virtual")
		files[helmUmbrella+"/Chart.yaml"] = []byte(umbrella)
		h.write(t, files)

		// The plugin packages the directory and posts it to the virtual repository's contextPath; the upload lands in its deploy target.
		h.must(t, "", "cm-push", helmPushed, "quader", "--ca-file", cfg.caFile)
		if it, st := e.item(t, helmLocal, "charts/"+helmPushed+"/"+helmPushed+"-0.1.0.tgz"); st != 200 || it.Created.By != helmUploader {
			t.Errorf("the deploy target's %s 0.1.0: %d %+v, want the archive uploaded by %s", helmPushed, st, it, helmUploader)
		}
		h.must(t, "", "repo", "update", "quader")
		out := h.must(t, "", "search", "repo", "quader/")
		for _, c := range []string{helmSigned, helmPushed, helmstub.ChartCDN} {
			if !searchLists(out, "quader/"+c) {
				t.Errorf("the merged index does not list %s:\n%s", c, out)
			}
		}

		// helm finds the credential of a dependency's repository URL among the repositories helm repo add stored.
		out = h.must(t, "", "dependency", "update", helmUmbrella)
		for _, f := range []string{helmPushed + "-0.1.0.tgz", helmstub.ChartCDN + "-" + helmstub.CorpusVersion + ".tgz"} {
			if _, err := os.Stat(filepath.Join(h.dir, helmUmbrella, "charts", f)); err != nil {
				t.Errorf("helm dependency update did not write charts/%s: %v\n%s", f, err, out)
			}
		}
		out = h.must(t, "", "template", "rel", helmUmbrella)
		if !strings.Contains(out, `source: "virtual"`) || !strings.Contains(out, `source: "helmstub-cdn"`) {
			t.Errorf("helm template of the umbrella does not render both dependencies:\n%s", out)
		}
	})

	// What helm prints when Quader refuses an archive (403) or cannot serve it yet (503, Retry-After): the status line of the request
	// (R-MAL-016's Helm row). The default profile runs no scanner, so the two answers come from the gates that write them in the same
	// form: the remote that fills only for deploy refuses a reader (403 populate_not_permitted, R-AUTHZ-008) and an upstream that answers
	// 429 makes the remote answer 503 upstream_rate_limited. Last: the 429 opens the remote's circuit.
	t.Run("R-HELM-019 R-MAL-016 helm pull prints the status line of Quader's 403 and 503", func(t *testing.T) {
		h := e.home(t)
		h.add(t, "frozen", e.repo(helmFrozen), e.reader)
		out, err := h.try(t, "", "pull", "frozen/"+helmstub.ChartRelative, "--version", helmstub.CorpusVersion)
		t.Logf("helm pull of a remote archive the reader may not fill: %v\n%s", err, out)
		if err == nil || !strings.Contains(out, "403 Forbidden") {
			t.Errorf("helm pull of an archive the reader may not fill: %v, want a failure on the 403:\n%s", err, tailLines(out, 10))
		}
		h.add(t, "quader", e.repo(helmRemote), e.token)
		out, err = h.try(t, "", "pull", "quader/"+helmstub.ChartThrottled, "--version", helmstub.CorpusVersion)
		t.Logf("helm pull of an archive the upstream throttles: %v\n%s", err, out)
		if err == nil || !strings.Contains(out, "503 Service Unavailable") {
			t.Errorf("helm pull of an archive the upstream throttles: %v, want a failure on the 503:\n%s", err, tailLines(out, 10))
		}
	})
}
