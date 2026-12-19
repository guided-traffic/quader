//go:build e2e

package e2e

// The RubyGems acceptance tests (formats/rubygems.md R-GEMS-022, R-GEMS-028, Q-GEMS-33): gem and Bundler of the official Ruby image, one
// client pod (test/e2e/rubygemsclients, deploy/dev/rubygems-clients.yaml), against a private virtual repository over a local one and a
// remote of the counting stub (test/rubygemsstub, deploy/dev/rubygemsstub.yaml) whose deploy target is the local one. Each case
// configures the clients with the snippets client-setup renders (R-GEMS-023) and the guide's yank line, and is what the clients do that no
// cheaper tier shows:
//
//  1. Push, install, lock, yank: `gem build` of two gems of one line (a pure one that depends on the stub's gem, and a native one of the
//     pod's platform), the gemspec line `allowed_push_host` and `gem push` with GEM_HOST_API_KEY to the virtual; `gem sources` with the
//     token in the URL, which loads the virtual's built specs.4.8.gz, `gem search -r` listing the native gem's platform from it, and
//     `gem install` of the native gem, which loads the Go-written .rz; the Gemfile's source and BUNDLE_<HOST>, `bundle add` of the pure
//     gem, which Bundler resolves with the stub's through the virtual; Gemfile.lock holds no token and its CHECKSUMS are the SHA-256 of
//     the .gem gem built and of the stub's; `bundle lock --update` revalidates versions with a 304; the guide's `gem yank`, a reindex of
//     the virtual so that its build shows the yank at once (H-4236), and the locked `bundle install` with empty caches fails with
//     Bundler's words for a removed version, exit 7.
//  2. A revoked token: Bundler stops with exit 17 and "Bad username or password", `gem push` prints Quader's sentence of the 401.
//
// The classes, the merge, the build's appends, the names, the requirements, the bounds and every refusal are the integration tier's
// (test/integration/rubygemslocal, rubygemsremote, rubygemsvirtual), with the requests as gem and Bundler send them. The data are gems
// of one line of about 4 KB: three built by gem in the pod, the stub's built by the test upstream. docs/developer/e2e.md#the-rubygems-tests
// describes the whole.

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"html"
	"io"
	"net/http"
	"os"
	"os/exec"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/test/rubygemsstub"
)

const (
	// The set's repositories: the virtual one's deploy target is the local one.
	gemsLocal, gemsRemote, gemsVirtual = "rubygems-local", "rubygems-remote", "rubygems-all"
	// gemsSA reads and deploys on the set's repositories; its token is the clients' credential.
	gemsSA = "e2e-rubygems"
	// The gems the set builds and pushes: a pure one that depends on the stub's rubygemsstub.E2EGem, and a native one of the pod's platform.
	// Their names are not the stub's, so no claim hides it.
	gemsPure, gemsNative, gemsVersion = "acme-e2e-billing", "acme-e2e-native", "1.0.0"
	// gemsWork is the directory of the cases in the pod: each case has its own below it, its HOME and GEM_HOME included.
	gemsWork = "/tmp/quader-rubygems"
	// The example the push snippet names, which a reader replaces by the file gem build wrote (setup.go).
	gemsExampleFile = "acme-billing-2.4.0.gem"
)

// gemsPod is the clients' pod and its namespace; a missing setting is a failure, never a skip.
func gemsPod(t testing.TB) (ns, pod string) {
	t.Helper()
	prefix, ns := os.Getenv("QUADER_E2E_RUBYGEMS_CLIENTS_POD_PREFIX"), os.Getenv("QUADER_E2E_RUBYGEMS_CLIENTS_NAMESPACE")
	if prefix == "" || ns == "" {
		t.Fatal("QUADER_E2E_RUBYGEMS_CLIENTS_POD_PREFIX or _NAMESPACE is not set; run `deploy/dev/e2e.sh rubygems-clients`")
	}
	return ns, prefix + "ruby"
}

// gemsTry runs a shell script in the clients' pod and returns its output (both streams) and the error of a non-zero exit. A token reaches
// the script on its standard input as QUADER_TOKEN, never on a command line, and stands as <token> in the output: gem prints a source's URL
// with its credential (H-4230), and no log of the set holds a token.
func gemsTry(t testing.TB, token, script string) (string, error) {
	t.Helper()
	ns, pod := gemsPod(t)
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

// gemsMust is gemsTry that fails the test on a non-zero exit, with the script and the end of the output.
func gemsMust(t testing.TB, token, script string) string {
	t.Helper()
	out, err := gemsTry(t, token, script)
	if err != nil {
		t.Fatalf("%v\n%s\n%s", err, script, tailLines(out, 40))
	}
	return out
}

// gemsCase is the start of a case's script: an empty directory of its own with HOME (~/.gemrc, ~/.bundle, the clients' caches) and
// GEM_HOME below it, so that no case meets another's configuration, credential, cache or installed gem. The script stops at its first
// failed command.
func gemsCase(name string) string {
	d := gemsWork + "/" + name
	return "set -e\nrm -rf " + d + " && mkdir -p " + d + "/home " + d + "/gems && cd " + d + "\n" + gemsIn(name)
}

// gemsIn is the environment of a case's directory, for a later script of the same case. The image's BUNDLE_APP_CONFIG names its shared
// GEM_HOME, so it is dropped: a project's own configuration is its .bundle.
func gemsIn(name string) string {
	d := gemsWork + "/" + name
	return "unset BUNDLE_APP_CONFIG\nexport HOME=" + d + "/home GEM_HOME=" + d + "/gems COLUMNS=400\n"
}

// gemsFile is a shell line that writes content to the file path, verbatim.
func gemsFile(path, content string) string {
	return "cat >" + path + " <<'QUADER_EOF'\n" + content + "QUADER_EOF\n"
}

// gemsGemspec is a gemspec of one line of Ruby with the extra lines (a dependency, the platform, the snippet's allowed_push_host).
func gemsGemspec(name string, extra ...string) string {
	return "Gem::Specification.new do |spec|\n  spec.name = \"" + name + "\"\n  spec.version = \"" + gemsVersion + "\"\n" +
		"  spec.summary = \"Quader's e2e gem " + name + "\"\n  spec.authors = [\"Quader\"]\n  spec.license = \"MIT\"\n" +
		"  spec.files = [\"lib/" + name + ".rb\"]\n  " + strings.Join(extra, "\n  ") + "\nend\n"
}

// gemsPinnedRuby is the Ruby release the clients image's pin names in its tag (ruby:<version>-<variant>).
func gemsPinnedRuby(t testing.TB) string {
	t.Helper()
	pin := nugetPinned(t, "E2E_RUBYGEMSCLIENTS_IMAGE")
	m := regexp.MustCompile(`:([0-9]+\.[0-9]+\.[0-9]+)-`).FindStringSubmatch(pin)
	if m == nil {
		t.Fatalf("the pin E2E_RUBYGEMSCLIENTS_IMAGE names no release in its tag: %s", pin)
	}
	return m[1]
}

// gemsURL is a repository's URL as the setup snippets name it, through the pod's forwarder.
func gemsURL(t testing.TB, key string) string {
	t.Helper()
	return "https://localhost:" + edgePort(t) + "/api/rubygems/" + repoRef(key) + "/"
}

// TestR_GEMS_022_RubyGemsClients is the smoke test of the client pod (`deploy/dev/e2e.sh rubygems-clients`): Ruby is the release the pin
// names, with gem and Bundler of one release, and gem reaches the edge's port with the edge's certificate verified against the dev CA.
//
// e2e, set rubygems: two `kubectl exec` of a second or two each, no data.
func TestR_GEMS_022_RubyGemsClients(t *testing.T) {
	t.Run("R-GEMS-022 ruby is the release the pin names, gem and bundle of one release", func(t *testing.T) {
		want := gemsPinnedRuby(t)
		out := gemsMust(t, "", "ruby --version; gem --version; bundle --version")
		lines := strings.Split(strings.TrimSpace(out), "\n")
		if len(lines) != 3 || !strings.HasPrefix(lines[0], "ruby "+want+" ") {
			t.Fatalf("ruby, gem and bundle print %q, want ruby %s of the pin", out, want)
		}
		if gem, bundle := strings.TrimSpace(lines[1]), strings.TrimPrefix(strings.TrimSpace(lines[2]), "Bundler version "); gem != bundle {
			t.Errorf("gem %s and Bundler %s are not one release", gem, bundle)
		}
		t.Logf("%s; gem %s; %s", lines[0], lines[1], lines[2])
	})
	t.Run("R-GEMS-022 gem reaches the edge with its certificate verified", func(t *testing.T) {
		// A private repository without a token: Quader answers 401, which only comes after a verified handshake.
		u := gemsURL(t, "rubygems-none")
		out, err := gemsTry(t, "", gemsCase("smoke")+"gem sources --add "+u)
		if err == nil || !strings.Contains(out, "Unauthorized 401") || strings.Contains(out, "SSL") {
			t.Errorf("gem sources --add %s: %v %s, want a failure on Quader's 401 after a verified handshake", u, err, tailLines(out, 20))
		}
	})
}

// ── the installation of the set ──────────────────────────────────────────────

// gemsEnv is the set's installation: the administrator, the service account's token, the virtual repository's snippets and the guide's
// yank line.
type gemsEnv struct {
	adm   *api
	token string
	// snippets are the virtual repository's snippets of Bundler and gem by ID, as client-setup renders them with the token's reference.
	snippets map[string]string
	// yank is the guide's yank line for the virtual, its example gem and version left for the case to replace.
	yank string
}

func newGemsEnv(t *testing.T) *gemsEnv {
	t.Helper()
	host := os.Getenv("QUADER_E2E_RUBYGEMSSTUB_HOST")
	if host == "" {
		t.Fatal("QUADER_E2E_RUBYGEMSSTUB_HOST is not set; run `deploy/dev/e2e.sh rubygems`")
	}
	e := &gemsEnv{adm: adminAPI(t)}
	ensureSA(t, e.adm, gemsSA)
	ensurePolicy(t, e.adm, gemsSA, []string{"rubygems-*"}, [2]any{"sa:" + gemsSA, []string{"read", "deploy"}})
	e.token = freshSAToken(t, e.adm, gemsSA, 3600, map[string]any{"inherit": true}).Token

	for _, k := range []string{gemsVirtual, gemsLocal, gemsRemote} {
		deleteRepository(t, e.adm, k)
	}
	// All are private (the default visibility): the clients' first request is answered 401. The stub serves its compact index on its
	// own host, as a gem server other than rubygems.org does (Q-GEMS-17).
	e.create(t, map[string]any{"key": gemsRemote, "class": "remote", "format": "rubygems", "remote": map[string]any{"url": "https://" + host + "/"}})
	e.create(t, map[string]any{"key": gemsLocal, "class": "local", "format": "rubygems"})
	e.create(t, map[string]any{
		"key": gemsVirtual, "class": "virtual", "format": "rubygems",
		"virtual": map[string]any{"members": []string{gemsLocal, gemsRemote}, "deployTarget": gemsLocal},
	})
	// The grant on every replica, read on a path that asks the members and not the virtual's build: the build's first run is left to the
	// first read after the pushes, so that it holds them (H-4236).
	gemsAnswerEverywhere(t, e.token, 404, gemsVirtual)
	e.snippets = map[string]string{}
	for _, client := range []string{"bundler", "gem"} {
		for id, s := range gemsSnippets(t, e.adm, gemsVirtual, client, gemsPure, gemsVersion) {
			e.snippets[id] = s
		}
	}
	e.yank = gemsYankLine(t, e.adm, gemsVirtual)
	return e
}

// create makes a repository of the set; one that an aborted run left was deleted before, and its deletion is a job, so a 409 is waited
// out. The repositories go with the test.
func (e *gemsEnv) create(t *testing.T, body map[string]any) {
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

// gemsSnippets are a repository's snippets of a client by ID, rendered with the token's reference and the gem and version named.
func gemsSnippets(t testing.TB, adm *api, key, client, gem, version string) map[string]string {
	t.Helper()
	var setup struct {
		Snippets []struct {
			ID      string `json:"id"`
			Content string `json:"content"`
		} `json:"snippets"`
	}
	adm.get(repoAPI(key)+"/client-setup?client="+client+"&credentials=env&package="+gem+"&version="+version).
		want(t, "client setup of "+key+" for "+client, 200).JSON(t, &setup)
	m := map[string]string{}
	for _, s := range setup.Snippets {
		m[s.ID] = s.Content
	}
	return m
}

// gemsYankLine is the yank command of the guide's section "Yank and delete" as the guide renders it for the repository, the content of its
// code element, with its examples `<gem>` and `1.0.1` for the case to replace.
func gemsYankLine(t testing.TB, adm *api, key string) string {
	t.Helper()
	var g struct {
		Sections []struct {
			ID   string `json:"id"`
			HTML string `json:"html"`
		} `json:"sections"`
	}
	adm.get(repoAPI(key)+"/guide?client=gem").want(t, "the guide of "+key, 200).JSON(t, &g)
	for _, s := range g.Sections {
		if s.ID != "rubygems.maintain" {
			continue
		}
		if m := regexp.MustCompile(`<code>(gem yank [^<]+)</code>`).FindStringSubmatch(s.HTML); m != nil {
			if line := html.UnescapeString(m[1]); strings.HasPrefix(line, "gem yank <gem> --version 1.0.1 --host ") {
				return line
			}
		}
		t.Fatalf("the guide's section rubygems.maintain of %s names no gem yank:\n%s", key, s.HTML)
	}
	t.Fatalf("the guide of %s has no section rubygems.maintain", key)
	return ""
}

// snippet is one of the virtual repository's snippets; a missing one fails the test.
func (e *gemsEnv) snippet(t testing.TB, id string) string {
	t.Helper()
	s := e.snippets[id]
	if s == "" {
		t.Fatalf("client-setup of %s has no snippet %s: %v", gemsVirtual, id, sortedKeys(e.snippets))
	}
	return s
}

// gemsBasic is the Authorization header gem and Bundler send for a read with the token.
func gemsBasic(token string) string {
	return "Basic " + base64.StdEncoding.EncodeToString([]byte("token:"+token))
}

// gemsAnswerEverywhere waits until info/quader-none of each repository answers the status to the token on every packages replica: 404
// once a new repository's grant reached them (the bound of R-AUTHZ-028 plus the poll), 401 once a revocation did
// (auth.revocation_bound). A virtual asks its members for an info file and not its build.
func gemsAnswerEverywhere(t testing.TB, token string, status int, keys ...string) {
	t.Helper()
	addrs, stop := packagesForwardsEvery(t)
	defer stop()
	const within = 15 * time.Second
	for i, addr := range addrs {
		a := apiAtPod(t, addr, "")
		for _, key := range keys {
			start := time.Now()
			for {
				r := a.getOverForward("/api/rubygems/"+repoRef(key)+"/info/quader-none", "Authorization", gemsBasic(token))
				if r.Status == status {
					break
				}
				if time.Since(start) > within {
					t.Fatalf("replica %d: info/quader-none of %s answered %s, want %d within %s", i, key, r, status, within)
				}
				time.Sleep(100 * time.Millisecond)
			}
		}
	}
}

// gemsBuilt waits until the virtual repository's built versions lists every name, read through the edge with the token: the first read
// asks for the build, and a read waits up to 8 s for a first build, then answers 503 (R-GEMS-020).
func (e *gemsEnv) gemsBuilt(t testing.TB, names ...string) {
	t.Helper()
	a := newAPI(t)
	var last reply
	waitFor(t, "the build of "+gemsVirtual+" to list "+strings.Join(names, ", "), 90*time.Second, time.Second, func() bool {
		last = a.get("/api/rubygems/"+repoRef(gemsVirtual)+"/versions", "Authorization", gemsBasic(e.token))
		if last.Status != 200 {
			return false
		}
		for _, n := range names {
			if !regexp.MustCompile(`(?m)^` + regexp.QuoteMeta(n) + ` `).Match(last.Body) {
				return false
			}
		}
		return true
	})
}

// gemsBuiltWithout waits until the virtual repository's built versions offers no version of the name: its line removed, or its versions
// taken back by a later line.
func (e *gemsEnv) gemsBuiltWithout(t testing.TB, name string) {
	t.Helper()
	a := newAPI(t)
	offered := regexp.MustCompile(`(?m)^` + regexp.QuoteMeta(name) + ` [0-9]`)
	removed := regexp.MustCompile(`(?m)^` + regexp.QuoteMeta(name) + ` -`)
	waitFor(t, "the build of "+gemsVirtual+" to offer no "+name, time.Minute, 500*time.Millisecond, func() bool {
		r := a.get("/api/rubygems/"+repoRef(gemsVirtual)+"/versions", "Authorization", gemsBasic(e.token))
		return r.Status == 200 && (!offered.Match(r.Body) || removed.Match(r.Body))
	})
}

// gemsChecksums are the gems of Gemfile.lock's CHECKSUMS by "<name> (<version>)", their SHA-256 in hexadecimal.
func gemsChecksums(lock string) map[string]string {
	m := map[string]string{}
	_, section, ok := strings.Cut(lock, "\nCHECKSUMS\n")
	if !ok {
		return m
	}
	for _, l := range regexp.MustCompile(`(?m)^  (\S+ \([^)]+\)) sha256=([0-9a-f]{64})$`).FindAllStringSubmatch(section, -1) {
		m[l[1]] = l[2]
	}
	return m
}

// ── the cases ────────────────────────────────────────────────────────────────

// TestR_GEMS_022_RubyGemsCases is the two cases of R-GEMS-028, each in a directory of its own in the pod, on one installation.
//
// e2e, set rubygems: the installation (three repositories, a token), then two gem builds, two pushes, the virtual's first build, gem
// sources, search and install, a bundle add, a bundle lock --update, a yank, a reindex and a failed locked install in case 1, and a gem
// build, a failed bundle install and a failed push in case 2, a `kubectl exec` each; the data are gems of one line of Ruby, about 4 KB
// each, three built by gem in the pod and the stub's.
func TestR_GEMS_022_RubyGemsCases(t *testing.T) {
	e := newGemsEnv(t)
	virtual := gemsURL(t, gemsVirtual)
	push := func(file string) string {
		s := e.snippet(t, "gem.publish")
		if !strings.Contains(s, gemsExampleFile) {
			t.Fatalf("the push snippet names no example %s to replace: %q", gemsExampleFile, s)
		}
		return strings.ReplaceAll(s, gemsExampleFile, file)
	}

	t.Run("R-GEMS-005 R-GEMS-006 R-GEMS-009 R-GEMS-012 R-GEMS-017 R-GEMS-019 R-GEMS-020 R-GEMS-021 R-GEMS-022 R-GEMS-023 gem pushes, searches and installs a native gem, Bundler locks through the virtual repository with Quader's checksums, revalidates with 304 and fails on a yanked gem", func(t *testing.T) {
		// gem build of both gems with the snippet's allowed_push_host, and the push snippet to the virtual, which pushes to its target.
		allowed := strings.TrimSpace(e.snippet(t, "gem.publish.gemspec"))
		build := gemsCase("push") + "mkdir -p lib\n" +
			gemsFile("lib/"+gemsPure+".rb", "module AcmeE2EBilling; end\n") + gemsFile("lib/"+gemsNative+".rb", "module AcmeE2ENative; end\n") +
			gemsFile(gemsPure+".gemspec", gemsGemspec(gemsPure, `spec.add_dependency "`+rubygemsstub.E2EGem+`", "~> 1.0"`, allowed)) +
			gemsFile(gemsNative+".gemspec", gemsGemspec(gemsNative, "spec.platform = Gem::Platform.local", allowed)) +
			"gem build " + gemsPure + ".gemspec && gem build " + gemsNative + ".gemspec\n" +
			push(gemsPure+"-"+gemsVersion+".gem") + push(gemsNative+"-"+gemsVersion+"-*.gem") +
			"ruby -e 'print Gem::Platform.local'; echo; sha256sum " + gemsPure + "-" + gemsVersion + ".gem\n"
		out := gemsMust(t, e.token, build)
		lines := strings.Split(strings.TrimSpace(out), "\n")
		platform := strings.TrimSpace(lines[len(lines)-2])
		pureSum := strings.Fields(lines[len(lines)-1])[0]
		if n := strings.Count(out, "Successfully registered gem"); n != 2 {
			t.Fatalf("gem push printed %d registrations, want 2:\n%s", n, tailLines(out, 30))
		}

		// The first read after the pushes asks for the virtual's first build, which lists the stub's gem and both pushed ones.
		e.gemsBuilt(t, rubygemsstub.E2EGem, gemsPure, gemsNative)

		// gem: the sources snippet loads the build's specs.4.8.gz, gem search -r names the native gem's platform from the tuples of it, and
		// the install snippet's line of the native gem resolves through info, loads the .rz Quader writes and installs the platform's .gem.
		native := strings.ReplaceAll(e.snippet(t, "gem.install"), gemsPure, gemsNative)
		out = gemsMust(t, e.token, "cd "+gemsWork+"/push && "+gemsIn("push")+e.snippet(t, "gem.configure.sources-replace")+
			"echo '-- sources'; gem sources --list\necho '-- search'; gem search --remote --all "+gemsNative+"\necho '-- install'\n"+native+
			"echo '-- installed'; ruby -e 'print Gem::Specification.find_by_name(\""+gemsNative+"\").platform'; echo\n")
		sources, search, install, installed := gemsSection(out, "sources"), gemsSection(out, "search"), gemsSection(out, "install"), gemsSection(out, "installed")
		if want := strings.Replace(virtual, "https://", "https://token:<token>@", 1); !strings.Contains(sources, "\n"+want+"\n") ||
			strings.Count(sources, "https://") != 1 {
			t.Errorf("gem sources: want the virtual repository with the token in its URL alone, got:\n%s", sources)
		}
		if !strings.Contains(search, gemsNative+" ("+gemsVersion+" "+platform+")") {
			t.Errorf("gem search -r does not name the native gem's platform %s from the built specs file:\n%s", platform, search)
		}
		if !strings.Contains(install, "Successfully installed "+gemsNative+"-"+gemsVersion+"-"+platform) || strings.TrimSpace(installed) != platform {
			t.Errorf("gem install did not install %s %s for %s:\n%s%s", gemsNative, gemsVersion, platform, install, installed)
		}

		// Bundler: the Gemfile's source, the credential by host from the environment snippet, and the install snippet's bundle add, which
		// resolves the pushed gem from the local member and the stub's from the remote member through the virtual.
		app := "cd " + gemsWork + "/push && " + gemsIn("push") + "mkdir app && cd app\n" + gemsFile("Gemfile", e.snippet(t, "bundler.configure.gemfile")) +
			e.snippet(t, "bundler.configure.env") + e.snippet(t, "bundler.install") + "cat Gemfile.lock\n"
		out = gemsMust(t, e.token, "set -e\n"+app)
		lock := out[strings.LastIndex(out, "GEM\n"):]
		if strings.Contains(lock, "<token>") || strings.Contains(lock, "token:") {
			t.Errorf("Gemfile.lock holds the credential:\n%s", lock)
		}
		if !strings.Contains(lock, "remote: "+virtual+"\n") {
			t.Errorf("Gemfile.lock names no remote %s:\n%s", virtual, lock)
		}
		stubSum := sha256.Sum256(rubygemsstub.E2EBody())
		sums := gemsChecksums(lock)
		for gem, want := range map[string]string{gemsPure + " (" + gemsVersion + ")": pureSum, rubygemsstub.E2EGem + " (" + rubygemsstub.E2EVersion + ")": hex.EncodeToString(stubSum[:])} {
			if sums[gem] != want {
				t.Errorf("Gemfile.lock's CHECKSUMS name %s with %q, want %s, the SHA-256 of the .gem as built:\n%s", gem, sums[gem], want, lock)
			}
		}

		// A run with the cache revalidates versions with Range and If-None-Match: the stored build's ETag answers 304. Bundler prints each
		// answer with --verbose, the URL's user kept and its password, the token, filtered.
		out = gemsMust(t, e.token, "cd "+gemsWork+"/push/app && "+gemsIn("push")+e.snippet(t, "bundler.configure.env")+"bundle lock --update --verbose 2>&1")
		if want := "HTTP 304 Not Modified " + strings.Replace(virtual, "https://", "https://token@", 1) + "versions"; !strings.Contains(out, want) {
			t.Errorf("bundle lock --update did not revalidate versions with a 304 (%q):\n%s", want, gemsLines(out, "HTTP "))
		}
		if strings.Contains(out, "<token>") {
			t.Errorf("Bundler printed the token:\n%s", gemsLines(out, "<token>"))
		}

		// The guide's yank through the virtual reaches its deploy target. The virtual's build shows it after its next run, at most
		// rubygems.virtual_index_interval after the last (H-4236); a reindex runs it now (R-REPO-016), so the case does not wait a minute.
		// Then a locked install with empty caches fails with Bundler's words for a version removed from its source.
		yank := strings.NewReplacer("<gem>", gemsPure, "1.0.1", gemsVersion).Replace(e.yank)
		out = gemsMust(t, e.token, "cd "+gemsWork+"/push && "+gemsIn("push")+"export GEM_HOST_API_KEY=\"${QUADER_TOKEN}\"\n"+yank+"\n")
		if want := "Successfully deleted gem: " + gemsPure + " (" + gemsVersion + ")"; !strings.Contains(out, want) {
			t.Fatalf("gem yank did not print Quader's answer %q:\n%s", want, tailLines(out, 10))
		}
		e.adm.do(http.MethodPost, repoAPI(gemsVirtual)+"/reindex", nil).want(t, "reindex "+gemsVirtual, 202)
		e.gemsBuiltWithout(t, gemsPure)
		out, err := gemsTry(t, e.token, "cd "+gemsWork+"/push/app && "+gemsIn("push")+"rm -rf ../gems ../home/.bundle/cache ../home/.cache .bundle\n"+
			e.snippet(t, "bundler.configure.env")+"bundle install 2>&1; echo \"bundle-exit=$?\"")
		if err != nil || !strings.Contains(out, "bundle-exit=7") ||
			!strings.Contains(strings.Join(strings.Fields(out), " "), "Your bundle is locked to "+gemsPure+" ("+gemsVersion+") from rubygems repository "+virtual) ||
			!strings.Contains(strings.Join(strings.Fields(out), " "), "that version can no longer be found in that source") {
			t.Errorf("bundle install of a lock that pins the yanked %s %s: want exit 7 and Bundler's words for a removed version:\n%s", gemsPure, gemsVersion, tailLines(out, 20))
		}
	})

	t.Run("R-GEMS-007 R-GEMS-008 R-GEMS-022 with a revoked token Bundler stops with exit 17 and gem push prints Quader's sentence", func(t *testing.T) {
		revoked := newSAToken(t, e.adm, gemsSA, 600, map[string]any{"inherit": true})
		e.adm.do(http.MethodDelete, "/api/v1/tokens/"+revoked.ID, nil).want(t, "revoke the token", 204, 200)
		gemsAnswerEverywhere(t, revoked.Token, 401, gemsVirtual)
		const other = "acme-e2e-revoked"
		script := gemsCase("revoked") + gemsFile("Gemfile", e.snippet(t, "bundler.configure.gemfile")+"gem \""+gemsPure+"\"\n") +
			e.snippet(t, "bundler.configure.env") + "set +e\nbundle install 2>&1; echo \"bundle-exit=$?\"\nset -e\n" +
			"mkdir -p lib\n" + gemsFile("lib/"+other+".rb", "module AcmeE2ERevoked; end\n") + gemsFile(other+".gemspec", gemsGemspec(other)) +
			"gem build " + other + ".gemspec\nset +e\n" + push(other+"-"+gemsVersion+".gem") + "echo \"push-exit=$?\"\n"
		out := gemsMust(t, revoked.Token, script)
		if !strings.Contains(out, "bundle-exit=17") || !strings.Contains(out, "Bad username or password") {
			t.Errorf("bundle install with a revoked token: want exit 17 and \"Bad username or password\":\n%s", tailLines(out, 30))
		}
		if !strings.Contains(out, "invalid_token: The token is not valid.") || !strings.Contains(out, "push-exit=1") {
			t.Errorf("gem push with a revoked token printed no sentence of Quader's 401:\n%s", tailLines(out, 30))
		}
	})
}

// gemsSection is the output of a script between its line "-- <name>" and the next such line.
func gemsSection(out, name string) string {
	_, after, ok := strings.Cut(out, "-- "+name+"\n")
	if !ok {
		return ""
	}
	if i := strings.Index(after, "\n-- "); i >= 0 {
		return after[:i+1]
	}
	return after
}

// gemsLines are the lines of out that contain sub, for a failure's message.
func gemsLines(out, sub string) string {
	var keep []string
	for _, l := range strings.Split(out, "\n") {
		if strings.Contains(l, sub) {
			keep = append(keep, l)
		}
	}
	return strings.Join(keep, "\n")
}
