//go:build e2e

package e2e

// The Composer acceptance tests (formats/composer.md R-COMPOSER-023, R-COMPOSER-029, Q-COMPOSER-32): the Composer of the official image, one
// client pod (test/e2e/composerclients, deploy/dev/composer-clients.yaml), against a private virtual repository over a local one and a
// remote of the counting stub (test/composerstub, deploy/dev/composerstub.yaml) whose deploy target is the local one. Each case configures
// Composer with the snippets client-setup renders (R-COMPOSER-024) and the CI line of the guide's authentication, and is one thing Composer
// does that no cheaper tier shows:
//
//  1. Upload, require, lock and a locked install: `composer archive` and curl's PUT of the upload snippet, the configure snippet's `composer
//     repo add` and Packagist disabled, the token in COMPOSER_AUTH as Bearer, `composer require` of the uploaded package, which requires
//     the stub's, with `preferred-install: source`; composer.lock names the virtual's dist URLs and the stored archives' SHA-1, both
//     packages are installed from their dist; `composer update` with the cache asks for every document with If-Modified-Since and gets
//     304 once every packages replica has dated the bytes; an install from the lock with an empty cache.
//  2. A revoked token in COMPOSER_AUTH: Composer stops on Quader's 401 without a prompt.
//
// A third case is R-STOR-071's for composer.archive.get: Composer fetches an archive through a signed link of the object store and refuses
// the link's altered bytes on the dist's shasum.
//
// The classes, the merge, the dates, the upload's checks, the advisories and every refusal are the integration tier's
// (test/integration/composerlocal, composerremote, composervirtual), with the requests as Composer sends them. The data are archives of a
// few hundred bytes: one built by Composer in the pod, the stub's and the link case's built by the test. docs/developer/e2e.md#the-composer-tests
// describes the whole.

import (
	"bytes"
	"context"
	"crypto/sha1" //nolint:gosec // Composer's shasum is SHA-1
	"encoding/hex"
	"encoding/json"
	"html"
	"io"
	"net/http"
	"os"
	"os/exec"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/formats/composer/composertest"
	"github.com/guided-traffic/quader/test/composerstub"
)

const (
	// The set's repositories: the virtual one's deploy target is the local one; composerLinks is the link case's own local repository.
	composerLocal, composerRemote, composerVirtual, composerLinks = "composer-local", "composer-remote", "composer-all", "composer-links"
	// composerSA reads and deploys on the set's repositories; its token is the client's credential.
	composerSA = "e2e-composer"
	// The package the set uploads, which requires the stub's composerstub.E2EPackage; another vendor, so that no claim hides the stub's.
	composerPkg, composerVersion = "acme/e2e-billing", "1.0.0"
	// composerWork is the directory of the cases in the pod: each case has its own below it, COMPOSER_HOME and the cache included.
	composerWork = "/tmp/quader-composer"
	// The examples the upload snippet names, which a reader replaces by the archive and the path of the version (setup.go).
	composerExampleArchive, composerExampleUpload = "acme-billing-1.3.0", "acme/billing/1.3.0"
)

// composerPod is the client's pod and its namespace; a missing setting is a failure, never a skip.
func composerPod(t testing.TB) (ns, pod string) {
	t.Helper()
	prefix, ns := os.Getenv("QUADER_E2E_COMPOSER_CLIENTS_POD_PREFIX"), os.Getenv("QUADER_E2E_COMPOSER_CLIENTS_NAMESPACE")
	if prefix == "" || ns == "" {
		t.Fatal("QUADER_E2E_COMPOSER_CLIENTS_POD_PREFIX or _NAMESPACE is not set; run `deploy/dev/e2e.sh composer-clients`")
	}
	return ns, prefix + "composer"
}

// composerTry runs a shell script in the client pod and returns its output (both streams) and the error of a non-zero exit. A token reaches
// the script on its standard input as QUADER_TOKEN, never on a command line.
func composerTry(t testing.TB, token, script string) (string, error) {
	t.Helper()
	ns, pod := composerPod(t)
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
	return out.String(), err
}

// composerMust is composerTry that fails the test on a non-zero exit, with the script and the end of the output.
func composerMust(t testing.TB, token, script string) string {
	t.Helper()
	out, err := composerTry(t, token, script)
	if err != nil {
		t.Fatalf("%v\n%s\n%s", err, script, tailLines(out, 40))
	}
	return out
}

// composerCase is the start of a case's script: an empty directory of its own with COMPOSER_HOME and the cache below it, so that no case
// meets another's configuration, credential or cache. The script stops at its first failed command.
func composerCase(name string) string {
	d := composerWork + "/" + name
	return "set -e\nrm -rf " + d + " && mkdir -p " + d + "/home && cd " + d + "\n" + composerIn(name)
}

// composerIn is the environment of a case's directory, for a later script of the same case. COLUMNS keeps Composer from wrapping a
// message in the middle of a word, so that a case reads it whole.
func composerIn(name string) string {
	d := composerWork + "/" + name
	return "export COMPOSER_HOME=" + d + "/home COMPOSER_CACHE_DIR=" + d + "/cache COLUMNS=400\n"
}

// composerFile is a shell line that writes content to the file path, verbatim.
func composerFile(path, content string) string {
	return "cat >" + path + " <<'QUADER_EOF'\n" + content + "QUADER_EOF\n"
}

// composerPinnedVersion is the Composer release the client image's pin names in its tag (composer:<version>).
func composerPinnedVersion(t testing.TB) string {
	t.Helper()
	pin := nugetPinned(t, "E2E_COMPOSERCLIENTS_IMAGE")
	m := regexp.MustCompile(`:([0-9]+\.[0-9]+\.[0-9]+)@`).FindStringSubmatch(pin)
	if m == nil {
		t.Fatalf("the pin E2E_COMPOSERCLIENTS_IMAGE names no release in its tag: %s", pin)
	}
	return m[1]
}

// composerURL is a repository's URL as the setup snippets name it, through the pod's forwarder.
func composerURL(t testing.TB, key string) string {
	t.Helper()
	return "https://localhost:" + edgePort(t) + "/api/composer/" + repoRef(key) + "/"
}

// TestR_COMPOSER_023_ComposerClients is the smoke test of the client pod (`deploy/dev/e2e.sh composer-clients`): Composer is the release
// the pin names, and Composer reaches the edge's port with the edge's certificate verified against the dev CA alone (COMPOSER_CAFILE).
//
// e2e, set composer: two `kubectl exec` of a second or two each, no data.
func TestR_COMPOSER_023_ComposerClients(t *testing.T) {
	t.Run("R-COMPOSER-023 composer is the release the pin names", func(t *testing.T) {
		want := composerPinnedVersion(t)
		if out := composerMust(t, "", "composer --version --no-ansi 2>/dev/null"); !strings.HasPrefix(out, "Composer version "+want+" ") {
			t.Errorf("composer --version: %q, want release %s of the pin", out, want)
		}
	})
	t.Run("R-COMPOSER-023 composer reaches the edge with its certificate verified", func(t *testing.T) {
		// A private repository without a token: Quader's packages.json answers 401, and Composer stops on that answer, which only comes
		// after a verified handshake, as it cannot ask for a password outside a terminal.
		u := composerURL(t, "composer-none")
		out, err := composerTry(t, "", composerCase("smoke")+composerFile("composer.json", "{}\n")+
			"composer repo add edge composer "+u+" && composer repo disable packagist.org && composer require --no-ansi quader-none/none")
		if err == nil || !strings.Contains(out, "required authentication (HTTP 401)") || strings.Contains(out, "SSL") {
			t.Errorf("composer against %s: %v %s, want a failure on Quader's 401 after a verified handshake", u, err, tailLines(out, 20))
		}
	})
}

// ── the installation of the set ──────────────────────────────────────────────

// composerEnv is the set's installation: the administrator, the service account's token, the virtual repository's snippets and the guide's
// CI line of the credential.
type composerEnv struct {
	adm   *api
	token string
	// snippets are the virtual repository's snippets by ID, as client-setup renders them with the token's reference.
	snippets map[string]string
	// auth is the guide's line that exports COMPOSER_AUTH from QUADER_TOKEN, for CI.
	auth string
}

func newComposerEnv(t *testing.T) *composerEnv {
	t.Helper()
	host := os.Getenv("QUADER_E2E_COMPOSERSTUB_HOST")
	if host == "" {
		t.Fatal("QUADER_E2E_COMPOSERSTUB_HOST is not set; run `deploy/dev/e2e.sh composer`")
	}
	suffix := strings.TrimPrefix(host, "composerstub")
	e := &composerEnv{adm: adminAPI(t)}
	ensureSA(t, e.adm, composerSA)
	ensurePolicy(t, e.adm, composerSA, []string{"composer-*"}, [2]any{"sa:" + composerSA, []string{"read", "deploy"}})
	e.token = freshSAToken(t, e.adm, composerSA, 3600, map[string]any{"inherit": true}).Token

	for _, k := range []string{composerVirtual, composerLocal, composerRemote} {
		deleteRepository(t, e.adm, k)
	}
	// All are private (the default visibility): Composer's first request is answered 401.
	e.create(t, map[string]any{
		"key": composerRemote, "class": "remote", "format": "composer",
		"remote": map[string]any{
			"url": "https://" + host + "/" + composerstub.E2ERegistry + "/",
			"extraHosts": []map[string]any{
				{"pattern": "composerstub-api" + suffix, "sendCredentials": false},
				{"pattern": "composerstub-files" + suffix, "sendCredentials": false},
			},
		},
	})
	e.create(t, map[string]any{"key": composerLocal, "class": "local", "format": "composer"})
	e.create(t, map[string]any{
		"key": composerVirtual, "class": "virtual", "format": "composer",
		"virtual": map[string]any{"members": []string{composerLocal, composerRemote}, "deployTarget": composerLocal},
	})
	composerRootEverywhere(t, e.token, 200, composerVirtual)
	e.snippets = composerSnippets(t, e.adm, composerVirtual, composerPkg, composerVersion)
	e.auth = composerAuthLine(t, e.adm, composerVirtual)
	return e
}

// create makes a repository of the set; one that an aborted run left was deleted before, and its deletion is a job, so a 409 is waited
// out. The repositories go with the test.
func (e *composerEnv) create(t *testing.T, body map[string]any) {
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

// composerSnippets are a repository's Composer snippets by ID, rendered with the token's reference and the package and version named.
func composerSnippets(t testing.TB, adm *api, key, pkg, version string) map[string]string {
	t.Helper()
	var setup struct {
		Snippets []struct {
			ID      string `json:"id"`
			Content string `json:"content"`
		} `json:"snippets"`
	}
	adm.get(repoAPI(key)+"/client-setup?client=composer&credentials=env&package="+pkg+"&version="+version).
		want(t, "client setup of "+key, 200).JSON(t, &setup)
	m := map[string]string{}
	for _, s := range setup.Snippets {
		m[s.ID] = s.Content
	}
	return m
}

// composerAuthLine is the line of the guide's authentication that exports COMPOSER_AUTH for GitLab CI, as the guide renders it for the
// repository: the CI path of R-COMPOSER-024's credential, which the set runs as the guide prints it.
func composerAuthLine(t testing.TB, adm *api, key string) string {
	t.Helper()
	var g struct {
		Sections []struct {
			ID   string `json:"id"`
			HTML string `json:"html"`
		} `json:"sections"`
	}
	adm.get(repoAPI(key)+"/guide?client=composer").want(t, "the guide of "+key, 200).JSON(t, &g)
	for _, s := range g.Sections {
		if s.ID != "composer.authenticate" {
			continue
		}
		text := html.UnescapeString(regexp.MustCompile(`<[^>]+>`).ReplaceAllString(s.HTML, ""))
		if m := regexp.MustCompile(`(?m)^\s*(export COMPOSER_AUTH=.*)$`).FindStringSubmatch(text); m != nil {
			return m[1] + "\n"
		}
		t.Fatalf("the guide's authentication of %s exports no COMPOSER_AUTH:\n%s", key, text)
	}
	t.Fatalf("the guide of %s has no section composer.authenticate", key)
	return ""
}

// snippet is one of the virtual repository's snippets; a missing one fails the test.
func (e *composerEnv) snippet(t testing.TB, id string) string {
	t.Helper()
	s := e.snippets[id]
	if s == "" {
		t.Fatalf("client-setup of %s has no snippet %s: %v", composerVirtual, id, sortedKeys(e.snippets))
	}
	return s
}

// composerRootPath is the route of a repository's packages.json.
func composerRootPath(key string) string { return "/api/composer/" + repoRef(key) + "/packages.json" }

// composerRootEverywhere waits until packages.json of each repository answers the status to the token on every packages replica: 200 once
// a new repository's grant reached them (the bound of R-AUTHZ-028 plus the poll), 401 once a revocation did (auth.revocation_bound). No
// upstream is asked for it.
func composerRootEverywhere(t testing.TB, token string, status int, keys ...string) {
	t.Helper()
	addrs, stop := packagesForwardsEvery(t)
	defer stop()
	const within = 15 * time.Second
	for i, addr := range addrs {
		a := apiAtPod(t, addr, token)
		for _, key := range keys {
			start := time.Now()
			for {
				r := a.getOverForward(composerRootPath(key))
				if r.Status == status {
					break
				}
				if time.Since(start) > within {
					t.Fatalf("replica %d: packages.json of %s answered %s, want %d within %s", i, key, r, status, within)
				}
				time.Sleep(100 * time.Millisecond)
			}
		}
	}
}

// composerLocked is a package of composer.lock: its name, version and dist.
type composerLocked struct {
	Name    string `json:"name"`
	Version string `json:"version"`
	Dist    struct {
		Type, URL, Reference, Shasum string
	} `json:"dist"`
	Source *json.RawMessage `json:"source"`
}

// composerLock reads composer.lock's packages by name.
func composerLock(t testing.TB, raw string) map[string]composerLocked {
	t.Helper()
	var lock struct {
		Packages []composerLocked `json:"packages"`
	}
	if err := json.Unmarshal([]byte(raw), &lock); err != nil {
		t.Fatalf("composer.lock: %v\n%s", err, raw)
	}
	m := map[string]composerLocked{}
	for _, p := range lock.Packages {
		m[p.Name] = p
	}
	return m
}

// storedSHA1 is the SHA-1 of the archive Quader serves at a dist URL of the pod's view, read by the test through the edge with the token.
func (e *composerEnv) storedSHA1(t testing.TB, distURL string) string {
	t.Helper()
	_, path, ok := strings.Cut(distURL, "/api/composer/")
	if !ok {
		t.Fatalf("the dist URL %q is not Quader's", distURL)
	}
	r := newAPI(t).withToken(e.token).get("/api/composer/"+path).want(t, "GET "+distURL, 200)
	sum := sha1.Sum(r.Body) //nolint:gosec // Composer's shasum
	return hex.EncodeToString(sum[:])
}

// composerUploadScript is the upload snippet with its examples replaced by the archive's name and the version's path.
func composerUploadScript(t testing.TB, snippet, archive, upload string) string {
	t.Helper()
	if !strings.Contains(snippet, composerExampleArchive) || !strings.Contains(snippet, composerExampleUpload) {
		t.Fatalf("the upload snippet names no example %s or %s to replace: %q", composerExampleArchive, composerExampleUpload, snippet)
	}
	return strings.NewReplacer(composerExampleArchive, archive, composerExampleUpload, upload).Replace(snippet)
}

// ── the cases ────────────────────────────────────────────────────────────────

// TestR_COMPOSER_023_ComposerCases is the two cases of R-COMPOSER-029, each in a directory of its own in the pod, on one installation.
//
// e2e, set composer: the installation (three repositories, a token), then an archive and an upload, a `composer require`, a `composer
// update` and a locked install in case 1 and one failed require in case 2, a `kubectl exec` each; the data are the archive Composer builds
// in the pod (composer.json and one PHP line, under 1 KiB) and the stub's archive of a few hundred bytes.
func TestR_COMPOSER_023_ComposerCases(t *testing.T) {
	e := newComposerEnv(t)
	virtual := composerURL(t, composerVirtual)

	t.Run("R-COMPOSER-006 R-COMPOSER-009 R-COMPOSER-016 R-COMPOSER-019 R-COMPOSER-020 R-COMPOSER-023 R-COMPOSER-024 composer uploads through curl, requires through the virtual repository, locks Quader's dist URLs and SHA-1, revalidates with 304 and installs from the lock", func(t *testing.T) {
		lib := composerCase("require") + "mkdir -p lib/src && cd lib\n" +
			composerFile("composer.json", `{"name": "`+composerPkg+`", "description": "Quader's e2e package", "license": "MIT", "require": {"`+
				composerstub.E2EPackage+`": "^1.0"}}`+"\n") +
			composerFile("src/Billing.php", "<?php\n// "+composerPkg+"\n") +
			composerUploadScript(t, e.snippet(t, "composer.publish.curl"), "acme-e2e-billing-"+composerVersion, composerPkg+"/"+composerVersion)
		composerMust(t, e.token, lib)

		// The consumer: Packagist disabled by the configure snippet, the token in COMPOSER_AUTH by the guide's CI line, source preferred,
		// which Quader serves none of.
		app := "cd " + composerWork + "/require && " + composerIn("require") + "mkdir app && cd app\n" +
			composerFile("composer.json", `{"config": {"preferred-install": "source"}}`+"\n") +
			e.snippet(t, "composer.configure.repo-virtual") + e.auth + "export COMPOSER_AUTH\n" + e.snippet(t, "composer.install")
		composerMust(t, e.token, "set -e\n"+app)

		lock := composerLock(t, composerMust(t, "", "cat "+composerWork+"/require/app/composer.lock"))
		for _, name := range []string{composerPkg, composerstub.E2EPackage} {
			p, ok := lock[name]
			switch {
			case !ok:
				t.Errorf("composer.lock does not name %s: %v", name, sortedKeys(lock))
			case !strings.HasPrefix(p.Dist.URL, virtual) || p.Dist.Type != "zip":
				t.Errorf("composer.lock names %s's dist %+v, want a zip on the virtual repository %s", name, p.Dist, virtual)
			case p.Source != nil:
				t.Errorf("composer.lock names a source of %s, which Quader serves none of: %s", name, *p.Source)
			case p.Dist.Shasum != e.storedSHA1(t, p.Dist.URL):
				t.Errorf("composer.lock names %s's shasum %q, want the SHA-1 of the archive Quader stores", name, p.Dist.Shasum)
			}
		}
		stubSum := sha1.Sum(composerstub.E2EBody()) //nolint:gosec // Composer's shasum
		if got := lock[composerstub.E2EPackage].Dist.Shasum; got != hex.EncodeToString(stubSum[:]) {
			t.Errorf("composer.lock names the stub's package with shasum %q, want the SHA-1 of the stub's archive", got)
		}
		installed := composerMust(t, "", "cd "+composerWork+"/require/app && cat vendor/composer/installed.json && ls vendor/"+composerPkg+"/src vendor/"+composerstub.E2EPackage+"/src")
		if n := strings.Count(installed, `"installation-source": "dist"`); n != 2 {
			t.Errorf("vendor/composer/installed.json names %d packages installed from their dist, want both:\n%s", n, tailLines(installed, 40))
		}

		// Updates that keep the cache: Composer asks for each document with If-Modified-Since. Each packages replica dates the bytes
		// the second it first renders them (Q-COMPOSER-4, H-4218), so an update that reaches a replica which has not rendered them yet
		// gets a 200 with a later date; once every replica has, the same bytes answer 304 everywhere. With n replicas at most n answers
		// of a document are 200s, so n+1 updates after the require get a 304 of each document.
		replicas, err := strconv.Atoi(strings.TrimSpace(kn(t, "get", "deployment", "quader-packages", "-o", "jsonpath={.spec.replicas}")))
		if err != nil {
			t.Fatalf("the replicas of quader-packages: %v", err)
		}
		docs := []string{virtual + "p2/" + composerPkg + ".json", virtual + "p2/" + composerstub.E2EPackage + ".json"}
		got304 := map[string]int{}
		for run := 1; run <= replicas+1 && (got304[docs[0]] == 0 || got304[docs[1]] == 0); run++ {
			update := composerMust(t, e.token, "cd "+composerWork+"/require/app && "+composerIn("require")+e.auth+"export COMPOSER_AUTH\ncomposer update --no-ansi -vvv 2>&1")
			for _, doc := range docs {
				if !strings.Contains(update, "Downloading "+doc+" if modified") {
					t.Fatalf("update %d asked for %s without If-Modified-Since:\n%s", run, doc, composerLines(update, "/p2/"))
				}
				if strings.Contains(update, "[304] "+doc) {
					got304[doc]++
				}
			}
			t.Logf("update %d: %s", run, strings.ReplaceAll(composerLines(update, "] https://"), "\n", "; "))
		}
		for _, doc := range docs {
			if got304[doc] == 0 {
				t.Errorf("%d updates with the cache got no 304 of %s from %d replicas", replicas+1, doc, replicas)
			}
		}

		// The lock alone, with an empty cache: Composer downloads the locked dist URLs and checks their shasum.
		composerMust(t, e.token, "set -e\ncd "+composerWork+"/require/app && "+composerIn("require")+e.auth+"export COMPOSER_AUTH\n"+
			"rm -rf vendor ../cache && composer install --no-ansi && test -s vendor/"+composerPkg+"/composer.json && test -s vendor/"+composerstub.E2EPackage+"/composer.json")
	})

	t.Run("R-COMPOSER-007 R-COMPOSER-023 with a revoked token in COMPOSER_AUTH composer stops on Quader's 401 without a prompt", func(t *testing.T) {
		revoked := newSAToken(t, e.adm, composerSA, 600, map[string]any{"inherit": true})
		e.adm.do(http.MethodDelete, "/api/v1/tokens/"+revoked.ID, nil).want(t, "revoke the token", 204, 200)
		composerRootEverywhere(t, revoked.Token, 401, composerVirtual)
		script := composerCase("revoked") + composerFile("composer.json", "{}\n") + e.snippet(t, "composer.configure.repo-virtual") +
			e.auth + "export COMPOSER_AUTH\n" + e.snippet(t, "composer.install")
		out, err := composerTry(t, revoked.Token, script)
		if err == nil || !strings.Contains(out, "required authentication (HTTP 401)") || !strings.Contains(out, "interactive console") {
			t.Errorf("composer with a revoked token: %v %s, want a stop on Quader's 401 without a prompt", err, tailLines(out, 30))
		}
	})
}

// composerLines are the lines of out that contain sub, for a failure's message.
func composerLines(out, sub string) string {
	var keep []string
	for _, l := range strings.Split(out, "\n") {
		if strings.Contains(l, sub) {
			keep = append(keep, l)
		}
	}
	return strings.Join(keep, "\n")
}

// TestR_COMPOSER_023_R_STOR_071_ComposerChecksALink: with the switch on and minSize 0, Composer fetches a fresh archive of a local repository
// through a 307 to a link of the object store; after the archive's object was overwritten in the bucket with other bytes of the same length,
// an install from the lock refuses it on the dist's shasum (R-STOR-071's rule of evidence for composer.archive.get). The links issued count
// each attempt, so the refusal is the client's.
//
// e2e, set composer: a repository, an upload from the test, a `composer require` and a `composer install` of a consumer; the data are an
// archive of a few hundred bytes whose PHP file carries the run's time, so that its blob is the run's own.
func TestR_COMPOSER_023_R_STOR_071_ComposerChecksALink(t *testing.T) {
	e := &composerEnv{adm: adminAPI(t)}
	admin := adminToken(t)
	deleteRepository(t, e.adm, composerLinks)
	e.create(t, map[string]any{"key": composerLinks, "class": "local", "format": "composer"})
	name := "acme/e2e-links"
	body := composertest.Archive(composertest.Spec{Name: name, Data: "<?php\n// " + strconv.FormatInt(time.Now().UnixNano(), 10) + "\n"})
	path := "/api/composer/" + repoRef(composerLinks) + "/" + composertest.Path(name, composerVersion)
	newAPI(t).withToken(admin).do(http.MethodPut, path, body).want(t, "upload "+name, 201, 200)
	snippets := composerSnippets(t, e.adm, composerLinks, name, composerVersion)
	for _, id := range []string{"composer.configure.repo", "composer.install"} {
		if snippets[id] == "" {
			t.Fatalf("client-setup of %s has no snippet %s: %v", composerLinks, id, sortedKeys(snippets))
		}
	}
	auth := composerAuthLine(t, e.adm, composerLinks)

	sha := blobOf(t, composerLinks, ".zip")
	markClean(t, sha)
	linksOn(t)
	if link := waitForLink(t, e.adm.withToken(admin), path); !strings.Contains(link, "X-Amz-Signature=") {
		t.Fatalf("the 307 names no signed link: %q", link)
	}

	// The local's configure snippet keeps Packagist; the consumer requires only the repository's package, which Composer finds there first.
	consumer := composerCase("links") + "mkdir app && cd app\n" + composerFile("composer.json", "{}\n") + snippets["composer.configure.repo"] +
		auth + "export COMPOSER_AUTH\n" + snippets["composer.install"]
	t.Run("composer fetches the archive through a link", func(t *testing.T) {
		before := issuedLinks(t, "composer")
		composerMust(t, admin, consumer)
		if after := issuedLinks(t, "composer"); after <= before {
			t.Fatalf("composer fetched without a link (issued %v, before %v)", after, before)
		}
	})
	driver(t, "overwrite", sha)
	t.Run("composer refuses the archive's altered bytes", func(t *testing.T) {
		before := issuedLinks(t, "composer")
		out, err := composerTry(t, admin, "set -e\ncd "+composerWork+"/links/app && "+composerIn("links")+auth+"export COMPOSER_AUTH\n"+
			"rm -rf vendor ../cache && composer install --no-ansi")
		if after := issuedLinks(t, "composer"); after <= before {
			t.Fatalf("composer asked for the archive without getting a link (issued %v, before %v):\n%s", after, before, tailLines(out, 30))
		}
		if err == nil {
			t.Fatalf("composer installed the altered archive: R-STOR-071's declaration of composer.archive.get does not hold for it\n%s", tailLines(out, 30))
		}
		if !strings.Contains(out, "The checksum verification of the file failed") {
			t.Errorf("composer failed, but not on the checksum:\n%s", tailLines(out, 30))
		}
	})
}
