//go:build e2e

package e2e

// The pub acceptance tests (formats/pub.md R-PUB-024, R-PUB-027, Q-PUB-32): `dart pub` of the official Dart image, one client pod
// (test/e2e/pubclients, deploy/dev/pub-clients.yaml), against a private virtual repository over a local one and a remote of the counting
// stub (test/pubstub, deploy/dev/pubstub.yaml) whose deployment target is the local one. Each case configures the client with the snippets
// client-setup renders (R-PUB-025), and is what the client does that no cheaper tier shows:
//
//  1. Publish, resolve, lock, retract: two versions of a package of one line that depends on the stub's, `dart pub publish --force` to the
//     virtual with the token from --env-var, which prints Quader's sentence; `dart pub add` in a new project with PUB_HOSTED_URL at the
//     virtual resolves both packages; pubspec.lock holds no token and the SHA-256 Quader lists; after the newer version was retracted,
//     `dart pub get --enforce-lockfile` with an empty cache installs it and a new project's `dart pub get` picks the older one. A publish to
//     a virtual repository without a deployment target prints the sentence of its 405.
//  2. A revoked token: `dart pub get` deletes its entry, prints Quader's sentence of the 401 and stops with exit 69.
//  3. A signed link (R-STOR-071): `dart pub get` of a local repository's package through a link refuses altered bytes, exit 75.
//
// The classes, the merge, the names, the bounds and every refusal are the integration tier's (test/integration/publocal, pubremote,
// pubvirtual), with the requests as dart pub sends them. The data are archives of one line of Dart below 1 KB: three packed by the client in
// the pod, one built by the test, the stub's built by the test upstream. docs/developer/e2e.md#the-pub-tests describes the whole.

import (
	"bytes"
	"context"
	"io"
	"net/http"
	"os"
	"os/exec"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/formats/pub/pubtest"
	"github.com/guided-traffic/quader/test/pubstub"
)

const (
	// The set's repositories: pubVirtual's deployment target is pubLocal, pubNoTarget has none, pubLinks is the signed links' own.
	pubLocal, pubRemote, pubVirtual, pubNoTarget, pubLinks = "pub-local", "pub-remote", "pub-all", "pub-no-target", "pub-links"
	// pubSA reads and deploys on the set's repositories; its token is the client's credential.
	pubSA = "e2e-pub"
	// pubPackage is the package the set publishes in two versions; it depends on the stub's pubstub.E2EPackage, whose name is another, so
	// that no claim of the local member hides it.
	pubPackage, pubOlder, pubNewer = "acme_e2e_core", "1.0.0", "1.1.0"
	// pubWork is the directory of the cases in the pod: each case has its own below it, its HOME and its PUB_CACHE included.
	pubWork = "/tmp/quader-pub"
	// The example the snippets of a dependency name, which a reader replaces (setup.go).
	pubExamplePackage, pubExampleConstraint = "acme_core", "^1.2.0"
)

// pubPod is the client's pod and its namespace; a missing setting is a failure, never a skip.
func pubPod(t testing.TB) (ns, pod string) {
	t.Helper()
	prefix, ns := os.Getenv("QUADER_E2E_PUB_CLIENTS_POD_PREFIX"), os.Getenv("QUADER_E2E_PUB_CLIENTS_NAMESPACE")
	if prefix == "" || ns == "" {
		t.Fatal("QUADER_E2E_PUB_CLIENTS_POD_PREFIX or _NAMESPACE is not set; run `deploy/dev/e2e.sh pub-clients`")
	}
	return ns, prefix + "dart"
}

// pubTry runs a shell script in the client's pod and returns its output (both streams) and the error of a non-zero exit. A token reaches
// the script on its standard input as QUADER_TOKEN, the variable the snippets name, never on a command line, and stands as <token> in the
// output, so no log of the set holds one.
func pubTry(t testing.TB, token, script string) (string, error) {
	t.Helper()
	ns, pod := pubPod(t)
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

// pubMust is pubTry that fails the test on a non-zero exit, with the script and the end of the output.
func pubMust(t testing.TB, token, script string) string {
	t.Helper()
	out, err := pubTry(t, token, script)
	if err != nil {
		t.Fatalf("%v\n%s\n%s", err, script, tailLines(out, 40))
	}
	return out
}

// pubCase is the start of a case's script: an empty directory of its own with HOME (the client's token file) and PUB_CACHE below it, so
// that no case meets another's token or archives. The script stops at its first failed command.
func pubCase(name string) string {
	d := pubWork + "/" + name
	return "set -e\nrm -rf " + d + " && mkdir -p " + d + "/home && cd " + d + "\n" + pubIn(name)
}

// pubIn is the environment of a case's directory, for a later script of the same case. The client asks a server that fails once more and
// not seven times, so a refusal of the set ends at once.
func pubIn(name string) string {
	d := pubWork + "/" + name
	return "export HOME=" + d + "/home PUB_CACHE=" + d + "/cache PUB_MAX_HTTP_RETRIES=1\n"
}

// pubFile is a shell line that writes content to the file path, verbatim.
func pubFile(path, content string) string {
	return "cat >" + path + " <<'QUADER_EOF'\n" + content + "QUADER_EOF\n"
}

// pubProject is the pubspec of a consumer with the lines given (a dependency).
func pubProject(lines string) string {
	return "name: consumer\nenvironment:\n  sdk: ^3.0.0\n" + lines
}

// pubPackageFiles are the shell lines that write a package of one line of Dart with the extra lines of its pubspec (publish_to, its
// dependencies) into the working directory.
func pubPackageFiles(name, version, extra string) string {
	return "mkdir -p lib\n" + pubFile("pubspec.yaml", "name: "+name+"\nversion: "+version+"\ndescription: A package of one line for an end-to-end test of Quader.\n"+
		"repository: https://example.com/"+name+"\nenvironment:\n  sdk: ^3.0.0\n"+extra) +
		pubFile("lib/"+name+".dart", "const version = '"+version+"';\n") + pubFile("README.md", "# "+name+"\n") +
		pubFile("CHANGELOG.md", "## "+version+"\n") + pubFile("LICENSE", "MIT\n")
}

// pubURL is a repository's hosted URL as the setup snippets name it, through the pod's forwarder.
func pubURL(t testing.TB, key string) string {
	t.Helper()
	return "https://localhost:" + edgePort(t) + "/api/pub/" + repoRef(key)
}

// TestR_PUB_024_PubClients is the smoke test of the client pod (`deploy/dev/e2e.sh pub-clients`): Dart is the release the pin names, and
// dart pub reaches the edge's port with the edge's certificate verified against the dev CA.
//
// e2e, set pub: two `kubectl exec` of about a second each, no data.
func TestR_PUB_024_PubClients(t *testing.T) {
	t.Run("R-PUB-024 dart is the release the pin names", func(t *testing.T) {
		pin := nugetPinned(t, "E2E_PUBCLIENTS_IMAGE")
		m := regexp.MustCompile(`:([0-9]+\.[0-9]+\.[0-9]+)@`).FindStringSubmatch(pin)
		if m == nil {
			t.Fatalf("the pin E2E_PUBCLIENTS_IMAGE names no release in its tag: %s", pin)
		}
		if out := pubMust(t, "", "dart --version"); !strings.HasPrefix(out, "Dart SDK version: "+m[1]+" (stable)") {
			t.Fatalf("dart --version prints %q, want the stable release %s of the pin", out, m[1])
		}
	})
	t.Run("R-PUB-024 dart pub reaches the edge with its certificate verified", func(t *testing.T) {
		// A private repository without a token: the client's word for a 401, which only comes after a verified handshake.
		out, err := pubTry(t, "", pubCase("smoke")+pubFile("pubspec.yaml", pubProject("dependencies:\n  "+pubPackage+": any\n"))+
			"export PUB_HOSTED_URL="+pubURL(t, "pub-none")+"\ndart pub get")
		if err == nil || !strings.Contains(out, "authentication failed") || strings.Contains(out, "TLS") {
			t.Errorf("dart pub get of a private repository without a token: %v %s, want a failure on Quader's 401 after a verified handshake", err, tailLines(out, 20))
		}
	})
}

// ── the installation of the set ──────────────────────────────────────────────

// pubEnv is the set's installation: the administrator and the service account's token.
type pubEnv struct {
	adm   *api
	token string
}

func newPubEnv(t *testing.T) *pubEnv {
	t.Helper()
	host := os.Getenv("QUADER_E2E_PUBSTUB_HOST")
	if host == "" {
		t.Fatal("QUADER_E2E_PUBSTUB_HOST is not set; run `deploy/dev/e2e.sh pub`")
	}
	e := &pubEnv{adm: adminAPI(t)}
	ensureSA(t, e.adm, pubSA)
	ensurePolicy(t, e.adm, pubSA, []string{"pub-*"}, [2]any{"sa:" + pubSA, []string{"read", "deploy"}})
	e.token = freshSAToken(t, e.adm, pubSA, 3600, map[string]any{"inherit": true}).Token

	for _, k := range []string{pubVirtual, pubNoTarget, pubLocal, pubRemote} {
		deleteRepository(t, e.adm, k)
	}
	// All are private (the default visibility): the client's first request is answered 401 without its token.
	e.create(t, map[string]any{"key": pubRemote, "class": "remote", "format": "pub", "remote": map[string]any{"url": "https://" + host + "/" + pubstub.E2ERegistry}})
	e.create(t, map[string]any{"key": pubLocal, "class": "local", "format": "pub"})
	e.create(t, map[string]any{
		"key": pubVirtual, "class": "virtual", "format": "pub",
		"virtual": map[string]any{"members": []string{pubLocal, pubRemote}, "deployTarget": pubLocal},
	})
	e.create(t, map[string]any{"key": pubNoTarget, "class": "virtual", "format": "pub", "virtual": map[string]any{"members": []string{pubLocal}}})
	pubEverywhere(t, e.token, "quader_none", "the grant on both virtual repositories", func(r reply) bool { return r.Status == 404 }, pubVirtual, pubNoTarget)
	return e
}

// create makes a repository of the set; one that an aborted run left was deleted before, and its deletion is a job, so a 409 is waited
// out. The repositories go with the test.
func (e *pubEnv) create(t *testing.T, body map[string]any) {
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

// pubSnippets gives a repository's snippets of `dart pub` by ID, rendered with the token's reference and the package and version named; a
// missing one fails the test.
func pubSnippets(t testing.TB, adm *api, key, pkg, version string) func(id string) string {
	t.Helper()
	var setup struct {
		Snippets []struct {
			ID      string `json:"id"`
			Content string `json:"content"`
		} `json:"snippets"`
	}
	adm.get(repoAPI(key)+"/client-setup?client=dart&credentials=env&package="+pkg+"&version="+version).want(t, "client setup of "+key, 200).JSON(t, &setup)
	m := map[string]string{}
	for _, s := range setup.Snippets {
		m[s.ID] = s.Content
	}
	return func(id string) string {
		t.Helper()
		if m[id] == "" {
			t.Fatalf("client-setup of %s has no snippet %s: %v", key, id, sortedKeys(m))
		}
		return m[id]
	}
}

// pubHosted is a snippet of one dependency with its example replaced, as a reader does.
func pubHosted(t testing.TB, snippet, pkg, constraint string) string {
	t.Helper()
	if !strings.Contains(snippet, pubExamplePackage+":") || !strings.Contains(snippet, pubExampleConstraint) {
		t.Fatalf("the snippet of a dependency names no example %s %s to replace:\n%s", pubExamplePackage, pubExampleConstraint, snippet)
	}
	return strings.NewReplacer(pubExamplePackage, pkg, pubExampleConstraint, constraint).Replace(snippet)
}

// pubEverywhere waits until the listing of the package in each repository passes the check on every packages replica, asked with the
// token: a new grant, a revocation and a retraction each reach a replica within a bound of their own.
func pubEverywhere(t testing.TB, token, pkg, what string, ok func(reply) bool, keys ...string) {
	t.Helper()
	addrs, stop := packagesForwardsEvery(t)
	defer stop()
	for i, addr := range addrs {
		a := apiAtPod(t, addr, "")
		for _, key := range keys {
			waitFor(t, what+" on the replica "+strconv.Itoa(i)+" in "+key, 15*time.Second, 100*time.Millisecond, func() bool {
				return ok(a.getOverForward("/api/pub/"+repoRef(key)+"/api/packages/"+pkg, "Authorization", "Bearer "+token))
			})
		}
	}
}

// pubListed is a version of a listing as the client reads it.
type pubListed struct {
	Version       string `json:"version"`
	Retracted     bool   `json:"retracted"`
	ArchiveSHA256 string `json:"archive_sha256"`
}

// pubListing is the versions of a package's listing in the virtual repository by version, read through the edge with the token.
func (e *pubEnv) pubListing(t testing.TB, pkg string) map[string]pubListed {
	t.Helper()
	var l struct {
		Versions []pubListed `json:"versions"`
	}
	newAPI(t).get("/api/pub/"+repoRef(pubVirtual)+"/api/packages/"+pkg, "Authorization", "Bearer "+e.token).want(t, "the listing of "+pkg, 200).JSON(t, &l)
	m := map[string]pubListed{}
	for _, v := range l.Versions {
		m[v.Version] = v
	}
	return m
}

// pubLocked is a package of a pubspec.lock; the client writes a hosted URL with a slash at its end.
type pubLocked struct{ sha, url, version string }

// pubLock reads the hosted packages of a pubspec.lock by name, as dart pub writes them.
func pubLock(lock string) map[string]pubLocked {
	m := map[string]pubLocked{}
	re := regexp.MustCompile(`(?m)^      name: "?([a-z0-9_]+)"?\n      sha256: "?([0-9a-f]{64})"?\n      url: "([^"]+)"\n    source: hosted\n    version: "([^"]+)"$`)
	for _, l := range re.FindAllStringSubmatch(lock, -1) {
		m[l[1]] = pubLocked{sha: l[2], url: l[3], version: l[4]}
	}
	return m
}

// ── the cases ────────────────────────────────────────────────────────────────

// TestR_PUB_024_PubCases is cases one and two of R-PUB-027, each in a directory of its own in the pod, on one installation.
//
// e2e, set pub: the installation (four repositories, a token), then three publishes (one refused), a `dart pub add` and two `dart pub get`
// in case one, and a `dart pub get` before and after the revocation in case two, about a second each; the data are archives of one line of
// Dart below 1 KB, two of them stored.
func TestR_PUB_024_PubCases(t *testing.T) {
	e := newPubEnv(t)
	virtual := pubURL(t, pubVirtual)
	dependency := "dependencies:\n  " + pubstub.E2EPackage + ": ^" + pubstub.E2EVersion + "\n"

	t.Run("R-PUB-006 R-PUB-007 R-PUB-009 R-PUB-012 R-PUB-017 R-PUB-018 R-PUB-019 R-PUB-024 R-PUB-025 dart pub publishes through the virtual repository, resolves its members, locks Quader's checksums and keeps a retracted version that is locked", func(t *testing.T) {
		snippet := pubSnippets(t, e.adm, pubVirtual, pubPackage, pubNewer)
		configure := snippet("dart.configure.env") + snippet("dart.configure.token")
		// The publish snippet with the guide's --force of a CI job, as no one answers the client's question here.
		publish := strings.TrimSpace(snippet("dart.publish")) + " --force\n"
		script := pubCase("publish") + "mkdir pkg && cd pkg\n" + configure
		for _, version := range []string{pubOlder, pubNewer} {
			script += pubPackageFiles(pubPackage, version, snippet("dart.publish.pubspec")+dependency) + publish
		}
		// The same project to a virtual repository without a deployment target, whose setup offers no publish: the client prints the sentence of
		// its 405.
		script += pubSnippets(t, e.adm, pubNoTarget, pubPackage, pubNewer)("dart.configure.token") +
			pubPackageFiles(pubPackage, "2.0.0", "publish_to: "+pubURL(t, pubNoTarget)+"\n"+dependency) +
			"echo '-- refused'\nset +e\n" + publish + "echo \"publish-exit=$?\"\n"
		out := pubMust(t, e.token, script)
		published, noTarget, _ := strings.Cut(out, "-- refused\n")
		for _, version := range []string{pubOlder, pubNewer} {
			if want := "Message from server: " + pubPackage + " " + version + " is published in " + repoRef(pubVirtual) + "."; !strings.Contains(published, want) {
				t.Errorf("dart pub publish printed no %q:\n%s", want, tailLines(published, 40))
			}
		}
		if want := repoRef(pubNoTarget) + " has no deployment target; publish to a local repository."; !strings.Contains(noTarget, want) || strings.Contains(noTarget, "publish-exit=0") {
			t.Errorf("dart pub publish without a deployment target: want a failure with %q:\n%s", want, tailLines(noTarget, 20))
		}

		// A new project of the install snippet: both packages through the virtual, the lock with their addresses and Quader's SHA-256.
		out = pubMust(t, e.token, pubCase("consumer")+configure+"mkdir app && cd app\n"+pubFile("pubspec.yaml", pubProject(""))+
			snippet("dart.install")+"echo '-- lock'; cat pubspec.lock; echo '-- tokens'; cat ../home/.config/dart/pub-tokens.json\n")
		printed, files, _ := strings.Cut(out, "-- lock\n")
		lock := pubLock(files)
		for pkg, version := range map[string]string{pubPackage: pubNewer, pubstub.E2EPackage: pubstub.E2EVersion} {
			want := pubLocked{sha: e.pubListing(t, pkg)[version].ArchiveSHA256, url: virtual + "/", version: version}
			if want.sha == "" || lock[pkg] != want {
				t.Errorf("pubspec.lock holds %+v for %s, want %+v of the virtual's listing\n%s", lock[pkg], pkg, want, files)
			}
		}
		if strings.Contains(out, "<token>") {
			t.Errorf("the token stands in the client's output, the lock or its token file:\n%s", out)
		}
		if strings.Contains(strings.ToLower(printed), "warning") {
			t.Errorf("dart pub add warns:\n%s", printed)
		}

		e.adm.do(http.MethodPut, repoAPI(pubLocal)+"/packages/"+pubPackage+"/yank", map[string]any{"version": pubNewer, "reason": "a retraction of the set"}).
			want(t, "retract "+pubPackage+" "+pubNewer, 200)
		pubEverywhere(t, e.token, pubPackage, "the retraction of "+pubNewer, func(r reply) bool { return bytes.Contains(r.Body, []byte(`"retracted":true`)) }, pubVirtual)
		out = pubMust(t, e.token, "set -e\n"+pubIn("consumer")+snippet("dart.configure.env")+"rm -rf "+pubWork+"/consumer/cache\n"+
			"cd "+pubWork+"/consumer/app && cp pubspec.lock before.lock && dart pub get --enforce-lockfile && cmp pubspec.lock before.lock\n"+
			"mkdir ../fresh && cd ../fresh\n"+pubFile("pubspec.yaml", pubProject("dependencies:\n  "+pubPackage+": ^"+pubOlder+"\n"))+
			"dart pub get\necho '-- lock'; cat pubspec.lock\n")
		if got := pubLock(out)[pubPackage].version; got != pubOlder {
			t.Errorf("a new project resolved %s %q after the retraction of %s, want %s\n%s", pubPackage, got, pubNewer, pubOlder, tailLines(out, 60))
		}
	})

	t.Run("R-PUB-005 R-PUB-008 R-PUB-024 with a revoked token dart pub deletes its entry and stops with Quader's sentence", func(t *testing.T) {
		snippet := pubSnippets(t, e.adm, pubVirtual, pubPackage, pubOlder)
		revoked := newSAToken(t, e.adm, pubSA, 600, map[string]any{"inherit": true})
		// The dependency with hosted:, the other way to name the repository: PUB_HOSTED_URL stays unset, and the package of the stub is
		// resolved from the repository too, as its listing names no host of its own. One read first: the token works until it is revoked.
		ready := []func(reply) bool{func(r reply) bool { return r.Status == 404 }, func(r reply) bool { return r.Status == 401 }}
		pubEverywhere(t, revoked.Token, "quader_none", "the new token", ready[0], pubVirtual)
		pubMust(t, revoked.Token, pubCase("revoked")+snippet("dart.configure.token")+"mkdir app && cd app\n"+
			pubFile("pubspec.yaml", pubProject(pubHosted(t, snippet("dart.configure.hosted"), pubstub.E2EPackage, "^"+pubstub.E2EVersion)))+"dart pub get\n")
		e.adm.do(http.MethodDelete, "/api/v1/tokens/"+revoked.ID, nil).want(t, "revoke the token", 204, 200)
		pubEverywhere(t, revoked.Token, "quader_none", "the revocation", ready[1], pubVirtual)
		out := pubMust(t, revoked.Token, "cd "+pubWork+"/revoked/app && "+pubIn("revoked")+"rm -rf ../cache pubspec.lock .dart_tool\n"+
			"dart pub get; echo \"get-exit=$?\"; echo '-- tokens'; dart pub token list")
		for _, want := range []string{"Invalid token for " + virtual + "/ deleted.", "The token is not valid.", "get-exit=69", "You do not have any secret tokens"} {
			if !strings.Contains(out, want) {
				t.Errorf("dart pub get with a revoked token printed no %q:\n%s", want, tailLines(out, 30))
			}
		}
	})
}

// TestR_PUB_024_R_STOR_071_PubChecksALink: with the switch on and minSize 0, dart pub fetches a fresh archive of a local repository through a
// 307 to a link of the object store; after the archive's object was overwritten in the bucket with other bytes of the same length, a get
// with an empty cache refuses it on the listing's archive_sha256 (R-STOR-071's rule of evidence for pub.archive.get). The links issued count
// each attempt, so the refusal is the client's.
//
// e2e, set pub: a repository, an upload from the test, a `dart pub add` and a `dart pub get` of a consumer; the data are an archive below
// 1 KB whose README carries the run's time, so that its blob is the run's own.
func TestR_PUB_024_R_STOR_071_PubChecksALink(t *testing.T) {
	e := &pubEnv{adm: adminAPI(t)}
	admin := adminToken(t)
	deleteRepository(t, e.adm, pubLinks)
	e.create(t, map[string]any{"key": pubLinks, "class": "local", "format": "pub"})
	spec := pubtest.Spec{Name: "acme_e2e_links", Version: pubOlder, Readme: strconv.FormatInt(time.Now().UnixNano(), 10) + "\n"}
	path := "/api/pub/" + repoRef(pubLinks) + "/" + pubtest.Path(spec)
	newAPI(t).withToken(admin).do(http.MethodPut, "/files/"+repoRef(pubLinks)+"/"+pubtest.Path(spec), pubtest.Archive(spec)).want(t, "upload "+spec.Name, 201, 200)
	snippet := pubSnippets(t, e.adm, pubLinks, spec.Name, spec.Version)

	sha := blobOf(t, pubLinks, ".tar.gz")
	markClean(t, sha)
	linksOn(t)
	if link := waitForLink(t, e.adm.withToken(admin), path); !strings.Contains(link, "X-Amz-Signature=") {
		t.Fatalf("the 307 names no signed link: %q", link)
	}

	t.Run("dart pub fetches the archive through a link", func(t *testing.T) {
		before := issuedLinks(t, "pub")
		pubMust(t, admin, pubCase("links")+snippet("dart.configure.token")+"mkdir app && cd app\n"+pubFile("pubspec.yaml", pubProject(""))+snippet("dart.install.local"))
		if after := issuedLinks(t, "pub"); after <= before {
			t.Fatalf("dart pub fetched without a link (issued %v, before %v)", after, before)
		}
	})
	driver(t, "overwrite", sha)
	t.Run("dart pub refuses the archive's altered bytes", func(t *testing.T) {
		before := issuedLinks(t, "pub")
		// The project names the package as the snippet of a local repository's dependency does.
		out := pubMust(t, admin, "cd "+pubWork+"/links/app && "+pubIn("links")+"rm -rf ../cache pubspec.lock .dart_tool\n"+
			pubFile("pubspec.yaml", pubProject(pubHosted(t, snippet("dart.configure.hosted-local"), spec.Name, "^"+spec.Version)))+"dart pub get; echo \"get-exit=$?\"")
		if after := issuedLinks(t, "pub"); after <= before {
			t.Fatalf("dart pub asked for the archive without getting a link (issued %v, before %v):\n%s", after, before, tailLines(out, 30))
		}
		if !strings.Contains(out, "Downloaded archive for "+spec.Name+"-"+spec.Version+" had wrong content-hash.") || !strings.Contains(out, "get-exit=75") {
			t.Errorf("dart pub get of altered bytes: want exit 75 and its words for a wrong content hash, or R-STOR-071's declaration of pub.archive.get does not hold:\n%s", tailLines(out, 30))
		}
	})
}
