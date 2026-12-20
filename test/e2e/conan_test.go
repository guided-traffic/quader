//go:build e2e

package e2e

// The Conan acceptance tests (formats/conan.md R-CONAN-023, R-CONAN-030, Q-CONAN-37): `conan` of the client image (test/e2e/conanclients,
// deploy/dev/conan-clients.yaml), against a private virtual repository over a local one and a remote of the counting stub
// (test/conanstub, deploy/dev/conanstub.yaml) whose deploy target is the local one. Each case has a CONAN_HOME of its own with the
// remote `quader` at the virtual repository, ConanCenter disabled, the dev CA as core.net.http:cacert_path and a profile without a
// compiler (the recipes are header-only), and is what the client does that no cheaper tier shows:
//
//  1. The token in CONAN_LOGIN_USERNAME_QUADER and CONAN_PASSWORD_QUADER; `conan create` of acme-hello/1.0.0, which requires the stub's
//     tiny/[>=1.0 <2]; `conan upload` through the virtual; `conan lock create` from an empty cache pins both revisions with Quader's
//     times; `conan install --lockfile` with an empty cache brings both recipes and binaries; a second revision of acme-hello uploaded;
//     `conan install --lockfile` with an empty cache keeps the first, `conan install --update` takes the second.
//  2. The same install with a revoked token and core:non_interactive stops on Quader's 401 with "Conan interactive mode disabled".
//
// The classes, the merges, the checks, the bounds and the refusals are the integration tier's (test/integration/conanlocal, conanremote,
// conanvirtual), with the requests as Conan sends them. The data are header-only recipes of one header below 1 KB: two revisions built by
// the client in the pod, the stub's built by the test upstream. docs/developer/e2e.md#the-conan-tests describes the whole.

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"math"
	"net/http"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/test/conanstub"
)

const (
	// The set's repositories: conanVirtual's deploy target is conanLocal.
	conanLocal, conanRemote, conanVirtual = "conan-local", "conan-remote", "conan-all"
	// conanSA reads and deploys on the set's repositories; its token is the client's credential, its name the login's user.
	conanSA = "e2e-conan"
	// conanRecipe is the recipe the set uploads in two revisions; it requires the stub's conanstub.E2ERecipe through a range.
	conanRecipe = "acme-hello/1.0.0"
	// conanWork is the directory of the cases in the pod: each case has its own below it, its CONAN_HOME included.
	conanWork = "/tmp/quader-conan"
)

// conanPod is the client's pod and its namespace; a missing setting is a failure, never a skip.
func conanPod(t testing.TB) (ns, pod string) {
	t.Helper()
	prefix, ns := os.Getenv("QUADER_E2E_CONAN_CLIENTS_POD_PREFIX"), os.Getenv("QUADER_E2E_CONAN_CLIENTS_NAMESPACE")
	if prefix == "" || ns == "" {
		t.Fatal("QUADER_E2E_CONAN_CLIENTS_POD_PREFIX or _NAMESPACE is not set; run `deploy/dev/e2e.sh conan-clients`")
	}
	return ns, prefix + "conan"
}

// conanTry runs a shell script in the client's pod and returns its output (both streams) and the error of a non-zero exit. A token reaches
// the script on its standard input as CONAN_PASSWORD_QUADER, the variable Conan logs in to the remote `quader` with, never on a command
// line, and stands as <token> in the output, so no log of the set holds one.
func conanTry(t testing.TB, token, script string) (string, error) {
	t.Helper()
	ns, pod := conanPod(t)
	pre := ""
	var stdin io.Reader
	if token != "" {
		pre = "read -r CONAN_PASSWORD_QUADER; export CONAN_PASSWORD_QUADER CONAN_LOGIN_USERNAME_QUADER=" + conanSA + "\n"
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

// conanMust is conanTry that fails the test on a non-zero exit, with the script and the end of the output.
func conanMust(t testing.TB, token, script string) string {
	t.Helper()
	out, err := conanTry(t, token, script)
	if err != nil {
		t.Fatalf("%v\n%s\n%s", err, script, tailLines(out, 40))
	}
	return out
}

// conanCase is the start of a case's script: an empty directory of its own with its CONAN_HOME, the profile, the configuration and the
// remote `quader` at the repository's URL, ConanCenter disabled. The script stops at its first failed command.
func conanCase(t testing.TB, name, key string) string {
	t.Helper()
	d := conanWork + "/" + name
	return "set -e\nrm -rf " + d + " && mkdir -p " + d + "/home/profiles && cd " + d + "\n" + conanIn(name) +
		conanFile("$CONAN_HOME/profiles/default", "[settings]\nos=Linux\narch=x86_64\nbuild_type=Release\n") +
		conanFile("$CONAN_HOME/global.conf", "core.net.http:cacert_path=/etc/quader-ca/ca.crt\ncore:non_interactive=True\n") +
		"conan remote add quader " + conanURL(t, key) + " --index 0 >/dev/null\nconan remote disable conancenter >/dev/null\n"
}

// conanIn is the environment of a case's directory, for a later script of the same case.
func conanIn(name string) string { return "export CONAN_HOME=" + conanWork + "/" + name + "/home\n" }

// conanFile is a shell line that writes content to the file path, verbatim.
func conanFile(path, content string) string {
	return "cat >" + path + " <<'QUADER_EOF'\n" + content + "QUADER_EOF\n"
}

// conanRecipeFiles are the shell lines that write acme-hello's header-only recipe into the working directory, its header carrying the
// note: another note is another revision.
func conanRecipeFiles(note string) string {
	name, version, _ := strings.Cut(conanRecipe, "/")
	return "mkdir -p include\n" + conanFile("conanfile.py", `from conan import ConanFile
from conan.tools.files import copy


class Recipe(ConanFile):
    name = "`+name+`"
    version = "`+version+`"
    package_type = "header-library"
    exports_sources = "include/*"
    no_copy_source = True

    def requirements(self):
        self.requires("tiny/[>=1.0 <2]")

    def package(self):
        copy(self, "*.h", self.source_folder, self.package_folder)

    def package_info(self):
        self.cpp_info.bindirs = []
        self.cpp_info.libdirs = []
`) + conanFile("include/"+name+".h", "// "+note+"\n")
}

// conanURL is a repository's URL as a remote of Conan, through the pod's forwarder.
func conanURL(t testing.TB, key string) string {
	t.Helper()
	return "https://localhost:" + edgePort(t) + "/api/conan/" + repoRef(key)
}

// TestR_CONAN_023_ConanClients is the smoke test of the client pod (`deploy/dev/e2e.sh conan-clients`): Conan is the release the pin names,
// and it reaches the edge's port with the edge's certificate verified against the dev CA.
//
// e2e, set conan: two `kubectl exec` of about a second each, no data.
func TestR_CONAN_023_ConanClients(t *testing.T) {
	t.Run("R-CONAN-023 conan is the release the pin names", func(t *testing.T) {
		pin := nugetPinned(t, "E2E_CONANCLIENTS_CONAN_VERSION")
		if out := conanMust(t, "", "conan --version"); strings.TrimSpace(out) != "Conan version "+pin {
			t.Fatalf("conan --version prints %q, want the release %s of the pin", out, pin)
		}
	})
	t.Run("R-CONAN-009 R-CONAN-023 conan reaches the edge with its certificate verified", func(t *testing.T) {
		// A private repository without a token: the client's stop on a 401, which only comes after a verified handshake. conan search
		// prints a remote's error and exits 0.
		out := conanMust(t, "", conanCase(t, "smoke", "conan-none")+"conan search 'tiny/*' -r quader")
		for _, want := range []string{"Remote 'quader' needs authentication", "Conan interactive mode disabled"} {
			if !strings.Contains(out, want) || strings.Contains(out, "SSL") {
				t.Errorf("conan search of a private repository without a token printed no %q or a TLS error; want a stop on Quader's 401 after a verified handshake:\n%s", want, tailLines(out, 20))
			}
		}
	})
}

// ── the installation of the set ──────────────────────────────────────────────

// conanEnv is the set's installation: the administrator and the service account's token.
type conanEnv struct {
	adm   *api
	token string
}

func newConanEnv(t *testing.T) *conanEnv {
	t.Helper()
	host := os.Getenv("QUADER_E2E_CONANSTUB_HOST")
	if host == "" {
		t.Fatal("QUADER_E2E_CONANSTUB_HOST is not set; run `deploy/dev/e2e.sh conan`")
	}
	e := &conanEnv{adm: adminAPI(t)}
	ensureSA(t, e.adm, conanSA)
	ensurePolicy(t, e.adm, conanSA, []string{"conan-*"}, [2]any{"sa:" + conanSA, []string{"read", "deploy"}})
	e.token = freshSAToken(t, e.adm, conanSA, 3600, map[string]any{"inherit": true}).Token

	for _, k := range []string{conanVirtual, conanLocal, conanRemote} {
		deleteRepository(t, e.adm, k)
	}
	// All are private (the default visibility): the client's first request is answered 401 without its token.
	e.create(t, map[string]any{"key": conanRemote, "class": "remote", "format": "conan", "remote": map[string]any{"url": "https://" + host + "/" + conanstub.E2ERegistry + "/"}})
	e.create(t, map[string]any{"key": conanLocal, "class": "local", "format": "conan"})
	e.create(t, map[string]any{
		"key": conanVirtual, "class": "virtual", "format": "conan",
		"virtual": map[string]any{"members": []string{conanLocal, conanRemote}, "deployTarget": conanLocal},
	})
	conanEverywhere(t, e.token, "the grant on the virtual repository", http.StatusNotFound)
	return e
}

// create makes a repository of the set; one that an aborted run left was deleted before, and its deletion is a job, so a 409 is waited
// out. The repositories go with the test.
func (e *conanEnv) create(t *testing.T, body map[string]any) {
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

// conanEverywhere waits until every packages replica answers the latest revision of a recipe no member holds in the virtual repository
// with the status, asked with the token: a new grant (404) and a revocation (401) each reach a replica within a bound of their own.
func conanEverywhere(t testing.TB, token, what string, status int) {
	t.Helper()
	addrs, stop := packagesForwardsEvery(t)
	defer stop()
	for i, addr := range addrs {
		a := apiAtPod(t, addr, "")
		waitFor(t, what+" on the replica "+strconv.Itoa(i), 15*time.Second, 100*time.Millisecond, func() bool {
			return a.getOverForward("/api/conan/"+repoRef(conanVirtual)+"/v2/conans/quader-none/1.0.0/_/_/latest", "Authorization", "Bearer "+token).Status == status
		})
	}
}

// conanDated is a revision of a `revisions` answer.
type conanDated struct {
	Revision string `json:"revision"`
	Time     string `json:"time"`
}

// revisions is the `revisions` answer of a recipe in the virtual repository, the newest first, read through the edge with the token.
func (e *conanEnv) revisions(t testing.TB, ref string) []conanDated {
	t.Helper()
	var l struct {
		Revisions []conanDated `json:"revisions"`
	}
	newAPI(t).get("/api/conan/"+repoRef(conanVirtual)+"/v2/conans/"+ref+"/_/_/revisions", "Authorization", "Bearer "+e.token).
		want(t, "the revisions of "+ref, 200).JSON(t, &l)
	return l.Revisions
}

// conanLocked is the pin of a reference in a lockfile, `<ref>#<rrev>%<seconds>`, by its name/version.
func conanLocked(t testing.TB, lock string) map[string]conanDated {
	t.Helper()
	var l struct {
		Requires []string `json:"requires"`
	}
	if err := json.Unmarshal([]byte(lock), &l); err != nil {
		t.Fatalf("conan.lock does not parse: %v\n%s", err, lock)
	}
	m := map[string]conanDated{}
	for _, r := range l.Requires {
		ref, pin, _ := strings.Cut(r, "#")
		rrev, at, _ := strings.Cut(pin, "%")
		m[ref] = conanDated{Revision: rrev, Time: at}
	}
	return m
}

// sameTime: the lockfile's seconds are the time of the answer, Quader's (RFC 3339 in UTC with microseconds) or ConanCenter's
// (milliseconds and +0000), to below a millisecond.
func sameTime(t testing.TB, seconds, answer string) bool {
	t.Helper()
	at, err := time.Parse(time.RFC3339Nano, answer)
	if err != nil {
		at, err = time.Parse("2006-01-02T15:04:05.000-0700", answer)
	}
	s, serr := strconv.ParseFloat(seconds, 64)
	if err != nil || serr != nil {
		t.Errorf("the times %q and %q do not parse: %v %v", seconds, answer, err, serr)
		return false
	}
	return math.Abs(s-float64(at.UnixMicro())/1e6) < 0.0005
}

// ── the cases ────────────────────────────────────────────────────────────────

// TestR_CONAN_023_ConanCases is cases one and two of R-CONAN-030, each in a directory of its own in the pod, on one installation.
//
// e2e, set conan: the installation (three repositories, a token), then in case one two `conan create` and two uploads, a lock and three
// installs, in case two an install before and two after the revocation, about a second each; the data are header-only recipes of one
// header below 1 KB, two revisions of them stored.
func TestR_CONAN_023_ConanCases(t *testing.T) {
	e := newConanEnv(t)
	name, _, _ := strings.Cut(conanRecipe, "/")
	stubRecipe, stubBinary := conanstub.E2ERevisions()

	t.Run("R-CONAN-008 R-CONAN-012 R-CONAN-021 R-CONAN-022 R-CONAN-023 R-CONAN-024 conan uploads through the virtual repository, locks Quader's revisions and times, installs from the lockfile and updates to a newer revision", func(t *testing.T) {
		// The first revision, made with the stub's tiny resolved through the virtual's remote member and uploaded to its deploy target; a
		// lockfile from an empty cache; the install from it with an empty cache.
		out := conanMust(t, e.token, conanCase(t, "upload", conanVirtual)+"mkdir hello && cd hello\n"+conanRecipeFiles("revision one")+
			"conan create .\nconan upload '"+conanRecipe+"' -r quader -c\nconan remove '*' -c >/dev/null\n"+
			"conan lock create --requires '"+conanRecipe+"' --lockfile-out ../conan.lock\nconan remove '*' -c >/dev/null\n"+
			"echo '-- install'\nconan install --requires '"+conanRecipe+"' --lockfile ../conan.lock\necho '-- lock'\ncat ../conan.lock\n")
		made, rest, _ := strings.Cut(out, "-- install\n")
		installed, lock, _ := strings.Cut(rest, "-- lock\n")
		revs := e.revisions(t, conanRecipe)
		if len(revs) != 1 {
			t.Fatalf("the virtual lists %d revisions of %s after one upload, want 1: %+v\n%s", len(revs), conanRecipe, revs, tailLines(made, 40))
		}
		first := revs[0]
		if !strings.Contains(made, "Uploading recipe '"+conanRecipe+"#"+first.Revision+"'") {
			t.Errorf("conan upload printed no upload of the revision the virtual lists, %s:\n%s", first.Revision, tailLines(made, 40))
		}
		locked := conanLocked(t, lock)
		if got := locked[conanRecipe]; got.Revision != first.Revision || !sameTime(t, got.Time, first.Time) {
			t.Errorf("conan.lock pins %s#%s%%%s, want Quader's revision %s of %s\n%s", conanRecipe, got.Revision, got.Time, first.Revision, first.Time, lock)
		}
		if got := locked[conanstub.E2ERecipe]; got.Revision != stubRecipe.RRev || !sameTime(t, got.Time, conanstub.E2ETime) {
			t.Errorf("conan.lock pins %s#%s%%%s, want the upstream's revision %s of %s\n%s", conanstub.E2ERecipe, got.Revision, got.Time, stubRecipe.RRev, conanstub.E2ETime, lock)
		}
		for _, want := range []string{
			conanRecipe + "#" + first.Revision + " - Downloaded (quader)",
			conanstub.E2ERecipe + "#" + stubRecipe.RRev + " - Downloaded (quader)",
			conanstub.E2ERecipe + "#" + stubRecipe.RRev + ":" + stubBinary.PkgID + "#" + stubBinary.PRev + " - Download (quader)",
		} {
			if !strings.Contains(installed, want) {
				t.Errorf("conan install --lockfile with an empty cache printed no %q:\n%s", want, tailLines(installed, 60))
			}
		}

		// A second revision uploaded; the lockfile keeps the first, --update takes the second.
		out = conanMust(t, e.token, "set -e\n"+conanIn("upload")+"cd "+conanWork+"/upload/hello\n"+conanFile("include/"+name+".h", "// revision two\n")+
			"conan create . >/dev/null\nconan upload '"+conanRecipe+"' -r quader -c >/dev/null\nconan remove '*' -c >/dev/null\n"+
			"echo '-- locked'\nconan install --requires '"+conanRecipe+"' --lockfile ../conan.lock\n"+
			"echo '-- update'\nconan install --requires '"+conanRecipe+"' --update\n")
		_, rest, _ = strings.Cut(out, "-- locked\n")
		pinned, updated, _ := strings.Cut(rest, "-- update\n")
		revs = e.revisions(t, conanRecipe)
		if len(revs) != 2 || revs[1].Revision != first.Revision {
			t.Fatalf("the virtual lists %+v after the second upload, want a new revision before %s", revs, first.Revision)
		}
		second := revs[0]
		if want := conanRecipe + "#" + first.Revision + " - Downloaded (quader)"; !strings.Contains(pinned, want) || strings.Contains(pinned, second.Revision) {
			t.Errorf("conan install --lockfile after a newer revision: want %q and no %s:\n%s", want, second.Revision, tailLines(pinned, 40))
		}
		if want := conanRecipe + "#" + second.Revision; !strings.Contains(updated, want) {
			t.Errorf("conan install --update printed no %q, the newer revision:\n%s", want, tailLines(updated, 40))
		}
		if strings.Contains(out+made+installed, "<token>") {
			t.Errorf("the token stands in the client's output")
		}
	})

	t.Run("R-CONAN-008 R-CONAN-009 R-CONAN-023 with a revoked token conan stops on Quader's 401", func(t *testing.T) {
		revoked := newSAToken(t, e.adm, conanSA, 600, map[string]any{"inherit": true})
		// One install first: the token works until it is revoked, and Conan keeps what authenticate answered in .conan.db.
		conanEverywhere(t, revoked.Token, "the new token", http.StatusNotFound)
		conanMust(t, revoked.Token, conanCase(t, "revoked", conanVirtual)+"conan install --requires '"+conanRecipe+"'\n")
		e.adm.do(http.MethodDelete, "/api/v1/tokens/"+revoked.ID, nil).want(t, "revoke the token", 204, 200)
		conanEverywhere(t, revoked.Token, "the revocation", http.StatusUnauthorized)
		// The token it keeps, without the environment: Conan asks for credentials and, non-interactive, stops. Then with the environment:
		// Conan logs in with the revoked token, takes the 401 as a wrong password and stops without asking.
		out := conanMust(t, revoked.Token, "cd "+conanWork+"/revoked && "+conanIn("revoked")+"conan remove '*' -c >/dev/null\n"+
			"(unset CONAN_PASSWORD_QUADER CONAN_LOGIN_USERNAME_QUADER; conan install --requires '"+conanRecipe+"'; echo \"kept-exit=$?\")\n"+
			"echo '-- environment'\nconan install --requires '"+conanRecipe+"'; echo \"environment-exit=$?\"\n")
		kept, environment, _ := strings.Cut(out, "-- environment\n")
		for _, want := range []string{"Remote 'quader' needs authentication", "Conan interactive mode disabled", "kept-exit=1"} {
			if !strings.Contains(kept, want) {
				t.Errorf("conan install with the revoked token it keeps printed no %q:\n%s", want, tailLines(kept, 30))
			}
		}
		for _, want := range []string{"Wrong password for user \"" + conanSA + "\"", "Authentication error in remote 'quader'", "environment-exit=1"} {
			if !strings.Contains(environment, want) {
				t.Errorf("conan install with the revoked token in its environment printed no %q:\n%s", want, tailLines(environment, 30))
			}
		}
		if strings.Contains(out, "<token>") {
			t.Errorf("the token stands in the client's output:\n%s", out)
		}
	})
}
