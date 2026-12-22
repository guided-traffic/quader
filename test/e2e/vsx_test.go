//go:build e2e

package e2e

// The VS Code extension acceptance tests (formats/vsx.md R-VSX-026, Q-VSX-24): code-server of its pinned release, one client pod
// (test/e2e/vsxclients, deploy/dev/vsx-clients.yaml) whose network policy admits the edge alone, against a remote repository of the
// counting Open VSX stub (test/vsxstub, deploy/dev/vsxstub.yaml). Each case has a HOME of its own below /tmp/quader-vsx, so code-server's
// configuration, user data and extensions are the case's; it sets EXTENSIONS_GALLERY with the lines the client setup renders for
// code-server (R-VSX-024), the token from its standard input, and is what the editor does that no cheaper tier shows:
//
//  1. The remote is private and the setup's lines carry the token as authorizationHeaderToken: `code-server --install-extension
//     acme.hello` installs the newest version, `acme.hello@0.9.0` the pinned one, and the extension of the publisher a delivery rule blocks
//     is not installed; every request of the editor is Quader's answered with its Bearer.
//  2. The remote at public and the setup's lines without a token: the install succeeds without a credential; at private again the same
//     lines fail as "not found", the editor's word for Quader's 401.
//
// What the editor asked is read from Quader's request records (R-OPS-010) of the packages replicas, not from its words. The gallery's
// answers, the IDs, the rules, the release age, the signature and the other editors' requests are the integration tier's
// (test/integration/vsxremote). The data are the stub's three .vsix files of about 1.2 KB. docs/developer/e2e.md#the-vs-code-extension-tests
// describes the whole.

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"os/exec"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/test/vsxstub"
)

const (
	// vsxRemote is the set's repository, a remote of the stub's registry.
	vsxRemote = "vsx-remote"
	// vsxSA reads the set's repository; its token is the editor's credential.
	vsxSA = "e2e-vsx"
	// vsxWork is the directory of the cases in the pod: each case has its own below it, its HOME.
	vsxWork = "/tmp/quader-vsx"
)

// The stub's extensions as the editor names them.
var (
	vsxExtension = vsxstub.E2ENamespace + "." + vsxstub.E2EName
	vsxBlocked   = vsxstub.E2EBlockedNamespace + "." + vsxstub.E2EBlockedName
)

// vsxPod is the client's pod and its namespace; a missing setting is a failure, never a skip.
func vsxPod(t testing.TB) (ns, pod string) {
	t.Helper()
	prefix, ns := os.Getenv("QUADER_E2E_VSX_CLIENTS_POD_PREFIX"), os.Getenv("QUADER_E2E_VSX_CLIENTS_NAMESPACE")
	if prefix == "" || ns == "" {
		t.Fatal("QUADER_E2E_VSX_CLIENTS_POD_PREFIX or _NAMESPACE is not set; run `deploy/dev/e2e.sh vsx-clients`")
	}
	return ns, prefix + "code-server"
}

// vsxTry runs a shell script in the client's pod and returns its output (both streams) and the error of a non-zero exit. A token reaches
// the script on its standard input as QUADER_TOKEN, the variable the setup's lines name, never on a command line, and stands as <token>
// in the output, so no log of the set holds one.
func vsxTry(t testing.TB, token, script string) (string, error) {
	t.Helper()
	ns, pod := vsxPod(t)
	pre := ""
	var stdin io.Reader
	if token != "" {
		pre, stdin = "read -r QUADER_TOKEN; export QUADER_TOKEN\n", strings.NewReader(token+"\n")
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

// vsxMust is vsxTry that fails the test on a non-zero exit, with the script and the end of the output.
func vsxMust(t testing.TB, token, script string) string {
	t.Helper()
	out, err := vsxTry(t, token, script)
	if err != nil {
		t.Fatalf("%v\n%s\n%s", err, script, tailLines(out, 40))
	}
	return out
}

// vsxCase is the start of a case's script: an empty directory of its own, its HOME and the working directory. The script stops at its
// first failed command.
func vsxCase(name string) string {
	d := vsxWork + "/" + name
	return "set -e\nrm -rf " + d + " && mkdir -p " + d + " && cd " + d + "\nexport HOME=" + d + "\n"
}

// vsxInstalled is the shell line that prints the case's installed extensions as code-server lists them, one <id>@<version> a line,
// after a marker line.
const vsxInstalled = "echo '-- installed'\ncode-server --list-extensions --show-versions\n"

// vsxList is the extensions the script's output lists after vsxInstalled's marker, and the output before it.
func vsxList(out string) (before string, installed []string) {
	before, after, _ := strings.Cut(out, "-- installed\n")
	for _, l := range strings.Split(after, "\n") {
		if l = strings.TrimSpace(l); strings.Contains(l, "@") {
			installed = append(installed, l)
		}
	}
	return before, installed
}

// vsxPinned is the code-server release the pin names.
func vsxPinned(t testing.TB) string {
	t.Helper()
	return nugetPinned(t, "E2E_VSXCLIENTS_CODESERVER_VERSION")
}

// vsxNode is a shell line that runs JavaScript with the Node code-server brings, the code in single quotes; it holds none.
func vsxNode(code string) string { return "/opt/code-server/lib/node -e '" + code + "'\n" }

// vsxRepoPath is a path below the set's repository as the edge serves it.
func vsxRepoPath(p string) string { return "/api/vsx/" + repoRef(vsxRemote) + "/" + p }

// TestR_VSX_026_VSXClients is the smoke test of the client pod (`deploy/dev/e2e.sh vsx-clients`): code-server is the release the pin
// names; its Node reaches the edge's port with the edge's certificate verified against the dev CA; and the pod's network policy lets no
// request leave the cluster.
//
// e2e, set vsx: three `kubectl exec`, the last waits out a timeout of 5 s; no data.
func TestR_VSX_026_VSXClients(t *testing.T) {
	t.Run("R-VSX-026 code-server is the release the pin names", func(t *testing.T) {
		out := vsxMust(t, "", vsxCase("version")+"code-server --version")
		if !strings.Contains(out, "\n"+vsxPinned(t)+" ") && !strings.HasPrefix(out, vsxPinned(t)+" ") {
			t.Fatalf("code-server --version printed %q, want the pin %s", tailLines(out, 5), vsxPinned(t))
		}
	})
	t.Run("R-VSX-006 R-VSX-026 code-server's Node reaches the edge with its certificate verified", func(t *testing.T) {
		// A private repository without a token: Quader answers 401, which only comes after a verified handshake.
		u := "https://localhost:" + edgePort(t) + "/api/vsx/" + repoRef("vsx-none") + "/api/-/search"
		out := vsxMust(t, "", vsxNode(`require("https").get("`+u+`", r => { console.log("status " + r.statusCode); process.exit(0); }).on("error", e => console.log("error " + e.code))`))
		if strings.TrimSpace(out) != "status 401" {
			t.Errorf("Node's read of %s printed %q, want Quader's 401 after a verified handshake", u, tailLines(out, 10))
		}
	})
	t.Run("R-VSX-026 the pod reaches nothing outside the cluster", func(t *testing.T) {
		// open-vsx.org, code-server's own default gallery: the policy drops the connection, so the request ends at its timeout. One IPv4
		// address alone: Node tries every address of a name in turn, a quarter of a second each, and where the last is an IPv6 address the
		// pod has no route to, it ends with ETIMEDOUT before the request's own timeout.
		out := vsxMust(t, "", vsxNode(`require("https").get("https://open-vsx.org/api/version", {timeout: 5000, family: 4, autoSelectFamily: false}, r => { console.log("status " + r.statusCode); process.exit(0); }).on("timeout", function () { console.log("timeout"); this.destroy(); }).on("error", e => console.log("error " + e.code))`))
		if !strings.HasPrefix(strings.TrimSpace(out), "timeout") {
			t.Errorf("Node's read of open-vsx.org printed %q, want its timeout: the pod's network policy admits the edge alone", tailLines(out, 10))
		}
	})
}

// ── the installation of the set ──────────────────────────────────────────────

// vsxEnv is the set's installation: the administrator and the service account's token.
type vsxEnv struct {
	adm   *api
	token string
}

func newVSXEnv(t *testing.T) *vsxEnv {
	t.Helper()
	host := os.Getenv("QUADER_E2E_VSXSTUB_HOST")
	if host == "" {
		t.Fatal("QUADER_E2E_VSXSTUB_HOST is not set; run `deploy/dev/e2e.sh vsx`")
	}
	e := &vsxEnv{adm: adminAPI(t)}
	ensureSA(t, e.adm, vsxSA)
	ensurePolicy(t, e.adm, vsxSA, []string{"vsx-*"}, [2]any{"sa:" + vsxSA, []string{"read"}})
	e.token = freshSAToken(t, e.adm, vsxSA, 3600, map[string]any{"inherit": true}).Token

	deleteRepository(t, e.adm, vsxRemote)
	// Private, the default visibility: the editor's first request is answered 401 without the token. The release age stays at its
	// default of 7 days in the field; the stub's versions are months old.
	var r reply
	waitFor(t, "the repository "+vsxRemote+" to be created", time.Minute, time.Second, func() bool {
		r = e.adm.do(http.MethodPost, reposRoute, map[string]any{
			"key": vsxRemote, "class": "remote", "format": "vsx",
			"remote": map[string]any{"url": "https://" + host + "/" + vsxstub.E2ERegistry + "/"},
		})
		return r.Status != 409
	})
	r.want(t, "create "+vsxRemote, 201)
	t.Cleanup(func() { deleteRepository(t, e.adm, vsxRemote) })
	// The publisher the set blocks (R-VSX-021): a delivery rule of the kind section on its namespace.
	e.adm.do(http.MethodPost, repoAPI(vsxRemote)+"/delivery-rules", map[string]any{
		"kind": "section", "pattern": vsxstub.E2EBlockedNamespace + ".*", "effect": "block",
	}).want(t, "block the publisher "+vsxstub.E2EBlockedNamespace, 200, 201)
	vsxEverywhere(t, e.token, "the grant and the block on the remote", http.StatusOK)
	return e
}

// setup is the shell lines of code-server's configuration as client-setup renders them for the remote at its present level, the token
// as the variable QUADER_TOKEN where the level needs one, and the line of its install of the extension, of a version where one is given.
func (e *vsxEnv) setup(t testing.TB, extension, version string) (configure, install string) {
	t.Helper()
	q := "/client-setup?client=code-server&credentials=env&package=" + extension
	if version != "" {
		q += "&version=" + version
	}
	var setup struct {
		Snippets []struct {
			ID      string `json:"id"`
			Content string `json:"content"`
		} `json:"snippets"`
	}
	e.adm.get(repoAPI(vsxRemote)+q).want(t, "client setup of "+vsxRemote+" for code-server", 200).JSON(t, &setup)
	for _, s := range setup.Snippets {
		switch s.ID {
		case "code-server.configure.env":
			configure = s.Content
		case "code-server.install":
			install = s.Content
		}
	}
	if configure == "" || install == "" {
		t.Fatalf("client-setup of %s for code-server has no configure or install snippet: %+v", vsxRemote, setup.Snippets)
	}
	return configure, install
}

// vsxEverywhere waits until every packages replica answers the extension's document of the remote with the status, asked with the
// token ("" for none): a grant, a level and a rule each reach a replica within a bound of their own.
func vsxEverywhere(t testing.TB, token, what string, status int) {
	t.Helper()
	addrs, stop := packagesForwardsEvery(t)
	defer stop()
	var h []string
	if token != "" {
		h = []string{"Authorization", "Bearer " + token}
	}
	for i, addr := range addrs {
		a := apiAtPod(t, addr, "")
		waitFor(t, what+" on the replica "+strconv.Itoa(i), 30*time.Second, 200*time.Millisecond, func() bool {
			return a.getOverForward(vsxRepoPath("api/"+vsxstub.E2ENamespace+"/"+vsxstub.E2EName), h...).Status == status
		})
	}
}

// vsxRequest is the request record of a packages replica (R-OPS-010) of a path of the remote.
type vsxRequest struct {
	Method    string `json:"method"`
	Path      string `json:"path"`
	Status    int    `json:"status"`
	UserAgent string `json:"user_agent"`
	Auth      string `json:"auth_method"`
}

func (r vsxRequest) String() string {
	return r.Method + " " + r.Path + " " + http.StatusText(r.Status) + " (" + r.Auth + ", " + r.UserAgent + ")"
}

// vsxRequests are the request records of the remote's paths that every packages replica logged since the time, path relative to the
// repository's root: what the editor asked of Quader, in each replica's order. The checks of the set itself (vsxEverywhere) ask the
// extension's REST document, which code-server never reads, and are left out.
func vsxRequests(t testing.TB, since time.Time) []vsxRequest {
	t.Helper()
	prefix := vsxRepoPath("")
	var out []vsxRequest
	for _, p := range podsOf(t, selPackages) {
		logs := kn(t, "logs", p.Name, "-c", "quader", "--since-time="+since.UTC().Format(time.RFC3339))
		sc := bufio.NewScanner(strings.NewReader(logs))
		sc.Buffer(make([]byte, 1<<20), 1<<20)
		for sc.Scan() {
			var rec struct {
				Msg string `json:"msg"`
				vsxRequest
			}
			if json.Unmarshal(sc.Bytes(), &rec) != nil || rec.Msg != "request completed" || !strings.HasPrefix(rec.Path, prefix) {
				continue
			}
			rec.Path = strings.TrimPrefix(rec.Path, prefix)
			if strings.HasPrefix(rec.Path, "api/") {
				continue
			}
			out = append(out, rec.vsxRequest)
		}
	}
	return out
}

// vsxAsked reports whether a request of the records matches the method, the path's start, the status and the authentication ("" for any).
func vsxAsked(reqs []vsxRequest, method, path string, status int, auth string) bool {
	return slices.ContainsFunc(reqs, func(r vsxRequest) bool {
		return r.Method == method && strings.HasPrefix(r.Path, path) && r.Status == status && (auth == "" || r.Auth == auth)
	})
}

// vsxListed is the records as lines, for a failure's message.
func vsxListed(reqs []vsxRequest) string {
	var b strings.Builder
	for _, r := range reqs {
		b.WriteString("\n  " + r.String())
	}
	return b.String()
}

// The gallery's paths code-server asks: the query, the control manifest at its controlUrl (R-VSX-023), and the .vsix of a version
// below its asset URI.
const (
	vsxQueryPath   = "vscode/gallery/extensionquery"
	vsxControlPath = "vscode/control"
)

func vsxAssetPath(version string) string {
	return "vscode/asset/" + vsxstub.E2ENamespace + "/" + vsxstub.E2EName + "/" + version + "/Microsoft.VisualStudio.Services.VSIXPackage"
}

// ── the cases ────────────────────────────────────────────────────────────────

// TestR_VSX_026_VSXCases is the two cases of R-VSX-026, each step in a directory of its own in the pod, on one installation.
//
// e2e, set vsx: the installation (a remote, a delivery rule, a token), then in case one three installs with the token, in case two an
// install without one at public and a refused one at private; the data are the stub's three .vsix files of about 1.2 KB.
func TestR_VSX_026_VSXCases(t *testing.T) {
	e := newVSXEnv(t)

	t.Run("R-VSX-004 R-VSX-006 R-VSX-007 R-VSX-008 R-VSX-021 R-VSX-024 R-VSX-026 code-server installs the newest and a pinned version with the token of the setup's lines, and not a blocked publisher's extension", func(t *testing.T) {
		configure, install := e.setup(t, vsxExtension, "")
		if !strings.Contains(configure, `"authorizationHeaderToken": "${QUADER_TOKEN}"`) {
			t.Fatalf("the setup's lines of a private remote carry no token:\n%s", configure)
		}
		since := time.Now().Add(-time.Second)
		out := vsxMust(t, e.token, vsxCase("newest")+configure+install+vsxInstalled)
		if before, got := vsxList(out); !slices.Equal(got, []string{vsxExtension + "@" + vsxstub.E2ENew}) {
			t.Errorf("code-server installed %v, want %s@%s:\n%s", got, vsxExtension, vsxstub.E2ENew, tailLines(before, 30))
		}
		reqs := vsxRequests(t, since)
		for _, want := range []struct{ method, path string }{{http.MethodPost, vsxQueryPath}, {http.MethodGet, vsxAssetPath(vsxstub.E2ENew)}} {
			if !vsxAsked(reqs, want.method, want.path, http.StatusOK, "bearer") {
				t.Errorf("code-server asked no %s %s that Quader answered 200 with its Bearer; the remote's records:%s", want.method, want.path, vsxListed(reqs))
			}
		}
		// code-server reads the control manifest without its Bearer, so a private repository answers it 401 (H-4626); every other
		// request carries the token.
		if slices.ContainsFunc(reqs, func(r vsxRequest) bool { return r.Auth != "bearer" && r.Path != vsxControlPath }) {
			t.Errorf("code-server sent a request of the gallery without its Bearer; the remote's records:%s", vsxListed(reqs))
		}

		_, install = e.setup(t, vsxExtension, vsxstub.E2EOld)
		since = time.Now().Add(-time.Second)
		out = vsxMust(t, e.token, vsxCase("pinned")+configure+install+vsxInstalled)
		if before, got := vsxList(out); !slices.Equal(got, []string{vsxExtension + "@" + vsxstub.E2EOld}) {
			t.Errorf("code-server installed %v, want %s@%s:\n%s", got, vsxExtension, vsxstub.E2EOld, tailLines(before, 30))
		}
		if reqs := vsxRequests(t, since); !vsxAsked(reqs, http.MethodGet, vsxAssetPath(vsxstub.E2EOld), http.StatusOK, "bearer") {
			t.Errorf("code-server fetched no .vsix of %s that Quader answered 200; the remote's records:%s", vsxstub.E2EOld, vsxListed(reqs))
		}

		_, install = e.setup(t, vsxBlocked, "")
		out, err := vsxTry(t, e.token, vsxCase("blocked")+configure+"set +e\n"+install+vsxInstalled)
		if before, got := vsxList(out); err != nil || len(got) != 0 || !strings.Contains(before, "'"+vsxBlocked+"'") {
			t.Errorf("code-server's install of the blocked publisher's %s: %v, installed %v, want none and the editor's refusal:\n%s", vsxBlocked, err, got, tailLines(out, 30))
		}
		if strings.Contains(out, "<token>") {
			t.Errorf("the token stands in code-server's output:\n%s", tailLines(out, 40))
		}
	})

	t.Run("R-VSX-006 R-VSX-024 R-VSX-026 code-server installs from the remote at public without a credential, and at private again finds nothing", func(t *testing.T) {
		ensureProjectLevel(t, e.adm, "public")
		setRepoLevels(t, e.adm, vsxRemote, publicLevels())
		t.Cleanup(func() { setRepoLevels(t, e.adm, vsxRemote, map[string]any{"artifacts": "private", "wiki": "private"}) })
		vsxEverywhere(t, "", "the public level", http.StatusOK)
		configure, install := e.setup(t, vsxExtension, "")
		if strings.Contains(configure, "authorizationHeaderToken") {
			t.Fatalf("the setup's lines of a public remote carry a token:\n%s", configure)
		}
		since := time.Now().Add(-time.Second)
		out := vsxMust(t, "", vsxCase("public")+configure+install+vsxInstalled)
		if before, got := vsxList(out); !slices.Equal(got, []string{vsxExtension + "@" + vsxstub.E2ENew}) {
			t.Errorf("code-server installed %v without a credential, want %s@%s:\n%s", got, vsxExtension, vsxstub.E2ENew, tailLines(before, 30))
		}
		reqs := vsxRequests(t, since)
		for _, want := range []struct{ method, path string }{{http.MethodPost, vsxQueryPath}, {http.MethodGet, vsxAssetPath(vsxstub.E2ENew)}} {
			if !vsxAsked(reqs, want.method, want.path, http.StatusOK, "none") {
				t.Errorf("code-server asked no %s %s without a credential that Quader answered 200; the remote's records:%s", want.method, want.path, vsxListed(reqs))
			}
		}

		setRepoLevels(t, e.adm, vsxRemote, map[string]any{"artifacts": "private", "wiki": "private"})
		vsxEverywhere(t, "", "the private level", http.StatusUnauthorized)
		since = time.Now().Add(-time.Second)
		out, err := vsxTry(t, "", vsxCase("private")+configure+"set +e\n"+install+vsxInstalled)
		if before, got := vsxList(out); err != nil || len(got) != 0 || !strings.Contains(before, "'"+vsxExtension+"' not found") {
			t.Errorf("code-server's install from the private remote without a credential: %v, installed %v, want none and \"not found\":\n%s", err, got, tailLines(out, 30))
		}
		if reqs := vsxRequests(t, since); !vsxAsked(reqs, http.MethodPost, vsxQueryPath, http.StatusUnauthorized, "") {
			t.Errorf("Quader answered no query of code-server without a credential 401; the remote's records:%s", vsxListed(reqs))
		}
	})
}
