//go:build e2e

package e2e

// The CRAN acceptance tests (formats/cran.md R-CRAN-022, R-CRAN-028, Q-CRAN-36): R 4.6 of the official r-base image with renv, remotes
// and pak, one client pod (test/e2e/cranclients, deploy/dev/cran-clients.yaml) whose network policy admits the edge alone, against a
// private virtual repository over a local one and a remote of the counting stub (test/cranstub, deploy/dev/cranstub.yaml) whose deploy
// target is the local one. Each case has a HOME, a library and a project of its own below /tmp/quader-cran, writes the netrc line and the
// R profile the client setup renders (R-CRAN-023) with the token from its standard input, and is what a client does that no cheaper tier
// shows:
//
//  1. R: the test uploads acmehello 1.0.0, which imports the stub's tinystub; install.packages reads Quader's PACKAGES.rds and installs
//     both with options(netrc); with a revoked token Quader answers the index 401 and R finds no package.
//  2. remotes and renv: acmehello 1.1.0 uploaded; remotes::install_version of 1.0.0 finds it through Quader's Meta/archive.rds;
//     renv::snapshot writes a lockfile whose repository is the virtual's URL without a credential; renv::restore with an empty library and
//     an empty cache installs 1.0.0 again.
//  3. pak with the setup's three options: pak::pkg_install reads PACKAGES.gz with Basic from the netrc file and takes both packages from
//     Quader, and a second resolution sends If-None-Match and gets 304.
//
// The pod's network policy lets no request leave the cluster. renv's question to crandb.r-pkg.org and pak's to github.com, which no
// option of theirs turns off (formats/cran.md H-4613, H-4614), are refused in the pod at once (deploy/dev/cran-clients.yaml).
//
// What each client asked is read from Quader's request records (R-OPS-010) of the packages replicas, not from the clients' words. The
// classes, the merges, the checks, the bounds and the refusals are the integration tier's (test/integration/cranlocal, cranremote,
// cranvirtual). The data are two source packages of one R function, a few hundred bytes each: acmehello in two versions built by the
// test, the stub's tinystub. docs/developer/e2e.md#the-cran-tests describes the whole.

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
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

	"github.com/guided-traffic/quader/internal/formats/cran/crantest"
	"github.com/guided-traffic/quader/test/cranstub"
)

const (
	// The set's repositories: cranVirtual's deploy target is cranLocal.
	cranLocal, cranRemote, cranVirtual = "cran-local", "cran-remote", "cran-all"
	// cranSA reads and deploys on the set's repositories; its token is the clients' credential.
	cranSA = "e2e-cran"
	// cranPkg is the package the set uploads in two versions; it imports the stub's cranstub.E2EPackage.
	cranPkg, cranOld, cranNew = "acmehello", "1.0.0", "1.1.0"
	// cranWork is the directory of the cases in the pod: each case has its own below it, its HOME and its library included.
	cranWork = "/tmp/quader-cran"
)

// cranPod is the clients' pod and its namespace; a missing setting is a failure, never a skip.
func cranPod(t testing.TB) (ns, pod string) {
	t.Helper()
	prefix, ns := os.Getenv("QUADER_E2E_CRAN_CLIENTS_POD_PREFIX"), os.Getenv("QUADER_E2E_CRAN_CLIENTS_NAMESPACE")
	if prefix == "" || ns == "" {
		t.Fatal("QUADER_E2E_CRAN_CLIENTS_POD_PREFIX or _NAMESPACE is not set; run `deploy/dev/e2e.sh cran-clients`")
	}
	return ns, prefix + "r"
}

// cranTry runs a shell script in the clients' pod and returns its output (both streams) and the error of a non-zero exit. A token reaches
// the script on its standard input as QUADER_TOKEN, the variable the setup's netrc line names, never on a command line, and stands as
// <token> in the output, so no log of the set holds one.
func cranTry(t testing.TB, token, script string) (string, error) {
	t.Helper()
	ns, pod := cranPod(t)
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

// cranMust is cranTry that fails the test on a non-zero exit, with the script and the end of the output.
func cranMust(t testing.TB, token, script string) string {
	t.Helper()
	out, err := cranTry(t, token, script)
	if err != nil {
		t.Fatalf("%v\n%s\n%s", err, script, tailLines(out, 40))
	}
	return out
}

// cranCase is the start of a case's script: an empty directory of its own with HOME, the library R installs into (R_LIBS_USER, which R
// takes only when it exists) and a project directory, the working directory. The script stops at its first failed command.
func cranCase(name string) string {
	d := cranWork + "/" + name
	return "set -e\nrm -rf " + d + " && mkdir -p " + d + "/home " + d + "/lib " + d + "/project && cd " + d + "/project\n" + cranIn(name)
}

// cranIn is the environment of a case's directory, for a later script of the same case.
func cranIn(name string) string {
	d := cranWork + "/" + name
	return "export HOME=" + d + "/home R_LIBS_USER=" + d + "/lib\n"
}

// cranFile is a shell line that writes content to the file path (~ is the case's HOME), verbatim.
func cranFile(path, content string) string {
	return "cat >" + path + " <<'QUADER_EOF'\n" + content + "QUADER_EOF\n"
}

// cranR is a shell line that runs R code with Rscript, the code in single quotes; it holds none.
func cranR(code string) string { return "Rscript -e '" + code + "'\n" }

// cranURL is a repository's URL as the setup snippets name it, through the pod's forwarder: without a trailing slash, as CRAN names a
// mirror.
func cranURL(t testing.TB, key string) string {
	t.Helper()
	return "https://localhost:" + edgePort(t) + "/api/cran/" + repoRef(key)
}

// cranPinnedR is the R release the client image's pin names in its tag (r-base:<version>).
func cranPinnedR(t testing.TB) string {
	t.Helper()
	pin := nugetPinned(t, "E2E_CRANCLIENTS_IMAGE")
	m := regexp.MustCompile(`:([0-9]+\.[0-9]+\.[0-9]+)@`).FindStringSubmatch(pin)
	if m == nil {
		t.Fatalf("the pin E2E_CRANCLIENTS_IMAGE names no release in its tag: %s", pin)
	}
	return m[1]
}

// TestR_CRAN_022_CRANClients is the smoke test of the client pod (`deploy/dev/e2e.sh cran-clients`): R, renv, remotes and pak are the
// releases the pins name; R reaches the edge's port with the edge's certificate verified against the dev CA; and the pod's network policy
// lets no request leave the cluster.
//
// e2e, set cran: three `kubectl exec`, the last waits out R's timeout of 5 s; no data.
func TestR_CRAN_022_CRANClients(t *testing.T) {
	t.Run("R-CRAN-022 R and its clients are the releases the pins name", func(t *testing.T) {
		want := cranPinnedR(t) + " " + nugetPinned(t, "E2E_CRANCLIENTS_RENV_VERSION") + " " + nugetPinned(t, "E2E_CRANCLIENTS_REMOTES_VERSION") +
			" " + nugetPinned(t, "E2E_CRANCLIENTS_PAK_VERSION")
		out := cranMust(t, "", cranR(`v <- function(p) as.character(packageVersion(p)); cat(as.character(getRversion()), v("renv"), v("remotes"), v("pak"))`))
		if strings.TrimSpace(out) != want {
			t.Fatalf("R, renv, remotes and pak print %q, want the pins %q", out, want)
		}
	})
	t.Run("R-CRAN-006 R-CRAN-022 R reaches the edge with its certificate verified", func(t *testing.T) {
		// A private repository without a token: Quader answers 401, which only comes after a verified handshake.
		u := cranURL(t, "cran-none") + "/src/contrib/PACKAGES"
		out := cranMust(t, "", cranR(`tryCatch(readLines("`+u+`"), condition = function(c) cat(conditionMessage(c)))`))
		if !strings.Contains(out, "HTTP status was '401 Unauthorized'") || strings.Contains(out, "SSL") {
			t.Errorf("R's read of %s printed %q, want a stop on Quader's 401 after a verified handshake", u, tailLines(out, 10))
		}
	})
	t.Run("R-CRAN-022 the pod reaches nothing outside the cluster", func(t *testing.T) {
		// CRAN's own host, the default of R, renv and pak: the policy drops the connection, so R gives up at its timeout.
		out := cranMust(t, "", cranR(`options(timeout = 5); tryCatch(readLines("https://cloud.r-project.org/"), condition = function(c) cat(conditionMessage(c)))`))
		if !strings.Contains(out, "Timeout of 5 seconds was reached") {
			t.Errorf("R's read of cloud.r-project.org printed %q, want its timeout: the pod's network policy admits the edge alone", tailLines(out, 10))
		}
	})
}

// ── the installation of the set ──────────────────────────────────────────────

// cranEnv is the set's installation: the administrator, the service account's token and the virtual repository's snippets.
type cranEnv struct {
	adm   *api
	token string
	// snippets are the virtual repository's snippets of R, renv and pak by ID, as client-setup renders them with the token's reference.
	snippets map[string]cranSnippet
}

// cranSnippet is a snippet of client-setup: a shell line, or the content of the file it names.
type cranSnippet struct {
	File, Content string
}

func newCRANEnv(t *testing.T) *cranEnv {
	t.Helper()
	host := os.Getenv("QUADER_E2E_CRANSTUB_HOST")
	if host == "" {
		t.Fatal("QUADER_E2E_CRANSTUB_HOST is not set; run `deploy/dev/e2e.sh cran`")
	}
	e := &cranEnv{adm: adminAPI(t), snippets: map[string]cranSnippet{}}
	ensureSA(t, e.adm, cranSA)
	ensurePolicy(t, e.adm, cranSA, []string{"cran-*"}, [2]any{"sa:" + cranSA, []string{"read", "deploy"}})
	e.token = freshSAToken(t, e.adm, cranSA, 3600, map[string]any{"inherit": true}).Token

	for _, k := range []string{cranVirtual, cranLocal, cranRemote} {
		deleteRepository(t, e.adm, k)
	}
	// All are private (the default visibility): the clients' first request is answered 401 without the token.
	e.create(t, map[string]any{"key": cranRemote, "class": "remote", "format": "cran", "remote": map[string]any{"url": "https://" + host + "/" + cranstub.E2ERoot + "/"}})
	e.create(t, map[string]any{"key": cranLocal, "class": "local", "format": "cran"})
	e.create(t, map[string]any{
		"key": cranVirtual, "class": "virtual", "format": "cran",
		"virtual": map[string]any{"members": []string{cranLocal, cranRemote}, "deployTarget": cranLocal},
	})
	cranEverywhere(t, e.token, "the grant on the virtual repository", http.StatusNotFound)
	for _, client := range []string{"r", "renv", "pak"} {
		var setup struct {
			Snippets []struct {
				ID       string `json:"id"`
				FileName string `json:"fileName"`
				Content  string `json:"content"`
			} `json:"snippets"`
		}
		e.adm.get(repoAPI(cranVirtual)+"/client-setup?client="+client+"&credentials=env").
			want(t, "client setup of "+cranVirtual+" for "+client, 200).JSON(t, &setup)
		for _, s := range setup.Snippets {
			e.snippets[s.ID] = cranSnippet{File: s.FileName, Content: s.Content}
		}
	}
	return e
}

// create makes a repository of the set; one that an aborted run left was deleted before, and its deletion is a job, so a 409 is waited
// out. The repositories go with the test.
func (e *cranEnv) create(t *testing.T, body map[string]any) {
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

// setup is the shell lines of a client's configuration as client-setup renders it for the virtual repository: its netrc line, and each
// file it names written with the snippet's content.
func (e *cranEnv) setup(t testing.TB, ids ...string) string {
	t.Helper()
	var b strings.Builder
	for _, id := range ids {
		s, ok := e.snippets[id]
		if !ok {
			t.Fatalf("client-setup of %s has no snippet %s: %v", cranVirtual, id, sortedKeys(e.snippets))
		}
		if s.File == "" {
			b.WriteString(s.Content)
			continue
		}
		b.WriteString(cranFile(s.File, s.Content))
	}
	return b.String()
}

// upload is the upload of a source package of acmehello through the virtual repository to its deploy target, from the test's process: an
// upload by curl is the integration tier's, and the image carries no curl program (R-CRAN-028).
func (e *cranEnv) upload(t testing.TB, version string) {
	t.Helper()
	sp := crantest.Spec{Name: cranPkg, Version: version, Fields: "Imports: " + cranstub.E2EPackage + "\n"}
	newAPI(t).withToken(e.token).do(http.MethodPut, "/api/cran/"+repoRef(cranVirtual)+"/src/contrib/"+crantest.SourceFile(sp), crantest.Build(sp)).
		want(t, "the upload of "+crantest.SourceFile(sp), 201)
}

// cranEverywhere waits until every packages replica answers a file no member holds in the virtual repository with the status, asked with
// the token: a new grant (404) and a revocation (401) each reach a replica within a bound of their own.
func cranEverywhere(t testing.TB, token, what string, status int) {
	t.Helper()
	addrs, stop := packagesForwardsEvery(t)
	defer stop()
	for i, addr := range addrs {
		a := apiAtPod(t, addr, "")
		waitFor(t, what+" on the replica "+strconv.Itoa(i), 15*time.Second, 100*time.Millisecond, func() bool {
			return a.getOverForward("/api/cran/"+repoRef(cranVirtual)+"/src/contrib/quadernone_1.0.0.tar.gz", "Authorization", "Bearer "+token).Status == status
		})
	}
}

// cranRequest is the request record of a packages replica (R-OPS-010) of a path of the virtual repository.
type cranRequest struct {
	Method    string `json:"method"`
	Path      string `json:"path"`
	Status    int    `json:"status"`
	UserAgent string `json:"user_agent"`
	Auth      string `json:"auth_method"`
}

func (r cranRequest) String() string {
	return r.Method + " " + r.Path + " " + http.StatusText(r.Status) + " (" + r.Auth + ", " + r.UserAgent + ")"
}

// cranRequests are the request records of the virtual repository's paths that every packages replica logged since the time, path
// relative to the repository's root: what the clients asked of Quader, in each replica's order.
func cranRequests(t testing.TB, since time.Time) []cranRequest {
	t.Helper()
	prefix := "/api/cran/" + repoRef(cranVirtual) + "/"
	var out []cranRequest
	for _, p := range podsOf(t, selPackages) {
		logs := kn(t, "logs", p.Name, "-c", "quader", "--since-time="+since.UTC().Format(time.RFC3339))
		sc := bufio.NewScanner(strings.NewReader(logs))
		sc.Buffer(make([]byte, 1<<20), 1<<20)
		for sc.Scan() {
			var rec struct {
				Msg string `json:"msg"`
				cranRequest
			}
			if json.Unmarshal(sc.Bytes(), &rec) != nil || rec.Msg != "request completed" || !strings.HasPrefix(rec.Path, prefix) {
				continue
			}
			rec.Path = strings.TrimPrefix(rec.Path, prefix)
			out = append(out, rec.cranRequest)
		}
	}
	return out
}

// cranAsked reports whether a request of the records matches the method, the path, the status and the authentication.
func cranAsked(reqs []cranRequest, method, path string, status int, auth string) bool {
	return slices.ContainsFunc(reqs, func(r cranRequest) bool {
		return r.Method == method && r.Path == path && r.Status == status && (auth == "" || r.Auth == auth)
	})
}

// cranListed is the records as lines, for a failure's message.
func cranListed(reqs []cranRequest) string {
	var b strings.Builder
	for _, r := range reqs {
		b.WriteString("\n  " + r.String())
	}
	return b.String()
}

// ── the cases ────────────────────────────────────────────────────────────────

// TestR_CRAN_022_CRANCases is the three cases of R-CRAN-028, each in a directory of its own in the pod, on one installation.
//
// e2e, set cran: the installation (three repositories, a token, the snippets), two uploads from the test, then in case one an install and
// a revoked token's install, in case two an install by version, a snapshot and a restore, in case three an install and a metadata update;
// the data are acmehello in two versions and the stub's tinystub, a few hundred bytes each.
func TestR_CRAN_022_CRANCases(t *testing.T) {
	e := newCRANEnv(t)
	stub := cranstub.E2EPackage + "_" + cranstub.E2EVersion + ".tar.gz"
	oldFile, newFile := cranPkg+"_"+cranOld+".tar.gz", cranPkg+"_"+cranNew+".tar.gz"

	t.Run("R-CRAN-005 R-CRAN-006 R-CRAN-020 R-CRAN-021 R-CRAN-022 R-CRAN-023 install.packages reads Quader's PACKAGES.rds with the netrc file and installs the package with the stub's, and stops on Quader's 401 for a revoked token", func(t *testing.T) {
		e.upload(t, cranOld)
		since := time.Now().Add(-time.Second)
		out := cranMust(t, e.token, cranCase("r")+e.setup(t, "r.configure.netrc", "r.configure.rprofile")+
			cranR(`install.packages("`+cranPkg+`")`)+
			"echo '-- loaded'\n"+cranR(`library(`+cranPkg+`); cat(hello(), as.character(packageVersion("`+cranPkg+`")), as.character(packageVersion("`+cranstub.E2EPackage+`")))`))
		installed, loaded, _ := strings.Cut(out, "-- loaded\n")
		if want := "Hello " + cranOld + " " + cranstub.E2EVersion; strings.TrimSpace(loaded) != want {
			t.Errorf("the installed packages print %q, want %q:\n%s", strings.TrimSpace(loaded), want, tailLines(installed, 40))
		}
		reqs := cranRequests(t, since)
		for _, want := range []string{"src/contrib/PACKAGES.rds", "src/contrib/" + oldFile, "src/contrib/" + stub} {
			if !cranAsked(reqs, http.MethodGet, want, http.StatusOK, "basic") {
				t.Errorf("R asked no %s with Basic from the netrc file that Quader answered 200; the virtual's records:%s", want, cranListed(reqs))
			}
		}
		if strings.Contains(out, "<token>") {
			t.Errorf("the token stands in R's output:\n%s", tailLines(out, 40))
		}

		revoked := newSAToken(t, e.adm, cranSA, 600, map[string]any{"inherit": true})
		cranEverywhere(t, revoked.Token, "the new token", http.StatusNotFound)
		e.adm.do(http.MethodDelete, "/api/v1/tokens/"+revoked.ID, nil).want(t, "revoke the token", 204, 200)
		cranEverywhere(t, revoked.Token, "the revocation", http.StatusUnauthorized)
		since = time.Now().Add(-time.Second)
		out = cranMust(t, revoked.Token, cranCase("revoked")+e.setup(t, "r.configure.netrc", "r.configure.rprofile")+
			cranR(`install.packages("`+cranPkg+`")`))
		// install.packages' warning names the index it could not open, not the status: Quader's record shows the 401.
		for _, want := range []string{"unable to access index for repository", "package ‘" + cranPkg + "’ is not available"} {
			if !strings.Contains(out, want) {
				t.Errorf("install.packages with a revoked token printed no %q:\n%s", want, tailLines(out, 30))
			}
		}
		if reqs := cranRequests(t, since); !slices.ContainsFunc(reqs, func(r cranRequest) bool {
			return strings.HasPrefix(r.Path, "src/contrib/PACKAGES") && r.Status == http.StatusUnauthorized
		}) {
			t.Errorf("Quader answered no read of the index with the revoked token 401; the virtual's records:%s", cranListed(reqs))
		}
	})

	t.Run("R-CRAN-009 R-CRAN-022 R-CRAN-023 remotes installs an archived version through Quader's Meta/archive.rds, renv locks it without a credential and restores it into an empty library", func(t *testing.T) {
		e.upload(t, cranNew)
		since := time.Now().Add(-time.Second)
		configure := e.setup(t, "renv.configure.netrc", "renv.configure.renviron", "renv.configure.rprofile")
		lib := `Sys.getenv("R_LIBS_USER")`
		out := cranMust(t, e.token, cranCase("renv")+configure+
			cranR(`remotes::install_version("`+cranPkg+`", "`+cranOld+`", upgrade = "never")`)+
			cranR(`renv::snapshot(library = `+lib+`, type = "all", prompt = FALSE)`)+
			"echo '-- lock'\ncat renv.lock\n")
		installed, lock, _ := strings.Cut(out, "-- lock\n")
		reqs := cranRequests(t, since)
		for _, want := range []string{"src/contrib/Meta/archive.rds", "src/contrib/Archive/" + cranPkg + "/" + oldFile} {
			if !cranAsked(reqs, http.MethodGet, want, http.StatusOK, "basic") {
				t.Errorf("remotes asked no %s that Quader answered 200; the virtual's records:%s\n%s", want, cranListed(reqs), tailLines(installed, 30))
			}
		}
		var l struct {
			R struct {
				Repositories []struct{ Name, URL string }
			}
			Packages map[string]struct{ Version, Source, Repository string }
		}
		if err := json.Unmarshal([]byte(lock), &l); err != nil {
			t.Fatalf("renv.lock does not parse: %v\n%s", err, tailLines(out, 40))
		}
		if want := cranURL(t, cranVirtual); len(l.R.Repositories) != 1 || l.R.Repositories[0].Name != "CRAN" || l.R.Repositories[0].URL != want {
			t.Errorf("renv.lock names the repositories %+v, want CRAN at %s, without a credential", l.R.Repositories, want)
		}
		for name, version := range map[string]string{cranPkg: cranOld, cranstub.E2EPackage: cranstub.E2EVersion} {
			if p := l.Packages[name]; p.Version != version || p.Repository != "CRAN" {
				t.Errorf("renv.lock records %s as %+v, want %s from CRAN", name, p, version)
			}
		}
		if strings.Contains(lock, "<token>") || strings.Contains(lock, "@localhost") {
			t.Errorf("renv.lock holds a credential:\n%s", lock)
		}

		// The lockfile alone, in a case with an empty library and an empty cache of renv.
		since = time.Now().Add(-time.Second)
		out = cranMust(t, e.token, "set -e\ncd "+cranWork+"/renv/project && cp renv.lock /tmp/quader-cran-renv.lock\n"+
			cranCase("restore")+configure+"cp /tmp/quader-cran-renv.lock renv.lock\n"+
			cranR(`renv::restore(library = `+lib+`, prompt = FALSE)`)+
			"echo '-- restored'\n"+cranR(`cat(as.character(packageVersion("`+cranPkg+`", lib.loc = `+lib+`)))`))
		restored, version, _ := strings.Cut(out, "-- restored\n")
		if strings.TrimSpace(version) != cranOld {
			t.Errorf("renv::restore installed %s %q, want %s:\n%s", cranPkg, strings.TrimSpace(version), cranOld, tailLines(restored, 30))
		}
		reqs = cranRequests(t, since)
		if !slices.ContainsFunc(reqs, func(r cranRequest) bool {
			return r.Method == http.MethodGet && strings.HasSuffix(r.Path, "/"+oldFile) && r.Status == http.StatusOK && r.Auth == "basic"
		}) {
			t.Errorf("renv asked no file of %s %s that Quader answered 200 with Basic; the virtual's records:%s", cranPkg, cranOld, cranListed(reqs))
		}
	})

	t.Run("R-CRAN-005 R-CRAN-022 R-CRAN-023 pak reads PACKAGES.gz with Basic from the netrc file, revalidates it with a 304 and takes both packages from Quader", func(t *testing.T) {
		since := time.Now().Add(-time.Second)
		// pak's worker carries its own bundle of certificate authorities and reads no CURL_CA_BUNDLE; async_http_cainfo, an option
		// pak hands to its worker, names the dev CA instead, as a site with a private CA would.
		out := cranMust(t, e.token, cranCase("pak")+e.setup(t, "pak.configure.netrc", "pak.configure.rprofile")+
			`echo 'options(async_http_cainfo = Sys.getenv("CURL_CA_BUNDLE"))' >>~/.Rprofile`+"\n"+
			cranR(`pak::pkg_install("`+cranPkg+`")`)+
			cranR(`pak::meta_update()`)+
			"echo '-- loaded'\n"+cranR(`cat(as.character(packageVersion("`+cranPkg+`")), as.character(packageVersion("`+cranstub.E2EPackage+`")))`))
		installed, loaded, _ := strings.Cut(out, "-- loaded\n")
		if want := cranNew + " " + cranstub.E2EVersion; strings.TrimSpace(loaded) != want {
			t.Errorf("pak installed %q, want %q:\n%s", strings.TrimSpace(loaded), want, tailLines(installed, 40))
		}
		reqs := cranRequests(t, since)
		for _, want := range []struct {
			path   string
			status int
		}{{"src/contrib/PACKAGES.gz", http.StatusOK}, {"src/contrib/PACKAGES.gz", http.StatusNotModified}, {"src/contrib/" + newFile, http.StatusOK}, {"src/contrib/" + stub, http.StatusOK}} {
			if !cranAsked(reqs, http.MethodGet, want.path, want.status, "basic") {
				t.Errorf("pak asked no %s that Quader answered %d with Basic from the netrc file; the virtual's records:%s", want.path, want.status, cranListed(reqs))
			}
		}
		if slices.ContainsFunc(reqs, func(r cranRequest) bool { return r.Path == "src/contrib/PACKAGES.rds" }) {
			t.Errorf("pak asked PACKAGES.rds, which it never reads:%s", cranListed(reqs))
		}
		if strings.Contains(out, "<token>") {
			t.Errorf("the token stands in pak's output:\n%s", tailLines(out, 40))
		}
	})
}
