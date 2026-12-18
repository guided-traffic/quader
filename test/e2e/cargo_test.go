//go:build e2e

package e2e

// The Cargo acceptance tests (formats/cargo.md R-CARGO-021, R-CARGO-027, Q-CARGO-28): the cargo of the official Rust image, one client pod
// (test/e2e/cargoclients, deploy/dev/cargo-clients.yaml), against a private virtual repository over a local one and a remote of the
// counting stub registry (test/cargostub, deploy/dev/cargostub.yaml) whose deploy target is the local one. Each case configures Cargo
// with the snippets client-setup renders (R-CARGO-022) and is one thing Cargo does that no cheaper tier shows:
//
//  1. Publish, build, lock and yank: `cargo login` keeps the token, which Cargo sends bare only after the 401 of config.json; `cargo
//     publish` frames the crate and polls the index until the version is there; a consumer resolves the local's crate by the registry's
//     name and the stub's through the replacement of crates-io, and its Cargo.lock names both sources with the checksums of Quader's
//     lines; `cargo yank` and a locked build of the yanked version from an empty cache.
//  2. A revoked token, given as CI gives it, in CARGO_REGISTRIES_<NAME>_TOKEN (Q-CARGO-65): Cargo fails and prints Quader's detail of
//     the 401.
//
// A third case is R-STOR-071's for cargo.crate.get (Q-CARGO-42): Cargo fetches a crate through a signed link of the object store and
// refuses the link's altered bytes on the line's cksum.
//
// The classes, the merge, the frame, the identities and every refusal are the integration tier's (test/integration/cargolocal,
// cargoremote, cargovirtual), with the requests as Cargo sends them. The data are crates of one line of a few hundred bytes, built by
// cargo in the pod and by the stub. docs/developer/e2e.md#the-cargo-tests describes the whole.

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"os/exec"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/formats/cargo/cargotest"
	"github.com/guided-traffic/quader/test/cargostub"
)

const (
	// The set's repositories: the virtual one's deploy target is the local one; cargoLinks is the link case's own local repository.
	cargoLocal, cargoRemote, cargoVirtual, cargoLinks = "cargo-local", "cargo-remote", "cargo-all", "cargo-links"
	// cargoSA reads and deploys on the set's repositories; its token is the client's credential.
	cargoSA = "e2e-cargo"
	// The crate the set publishes; the remote's is the stub's quader_e2e_remote.
	cargoCrate, cargoVersion = "quader_e2e_local", "0.1.0"
	// cargoWork is the directory of the cases in the pod: each case has its own below it, CARGO_HOME included.
	cargoWork = "/tmp/quader-cargo"
)

// cargoPod is the client's pod and its namespace; a missing setting is a failure, never a skip.
func cargoPod(t testing.TB) (ns, pod string) {
	t.Helper()
	prefix, ns := os.Getenv("QUADER_E2E_CARGO_CLIENTS_POD_PREFIX"), os.Getenv("QUADER_E2E_CARGO_CLIENTS_NAMESPACE")
	if prefix == "" || ns == "" {
		t.Fatal("QUADER_E2E_CARGO_CLIENTS_POD_PREFIX or _NAMESPACE is not set; run `deploy/dev/e2e.sh cargo-clients`")
	}
	return ns, prefix + "rust"
}

// cargoTry runs a shell script in the client pod and returns its output (both streams) and the error of a non-zero exit. A token reaches
// the script on its standard input as QUADER_TOKEN, never on a command line.
func cargoTry(t testing.TB, token, script string) (string, error) {
	t.Helper()
	ns, pod := cargoPod(t)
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

// cargoMust is cargoTry that fails the test on a non-zero exit, with the script and the end of the output.
func cargoMust(t testing.TB, token, script string) string {
	t.Helper()
	out, err := cargoTry(t, token, script)
	if err != nil {
		t.Fatalf("%v\n%s\n%s", err, script, tailLines(out, 40))
	}
	return out
}

// cargoCase is the start of a case's script: an empty directory of its own with CARGO_HOME below it, so that no case meets another's
// configuration, credential or cache. The script stops at its first failed command.
func cargoCase(name string) string {
	d := cargoWork + "/" + name
	return "set -e\nrm -rf " + d + " && mkdir -p " + d + "/home && cd " + d + "\nexport CARGO_HOME=" + d + "/home\n"
}

// cargoFile is a shell line that writes content to the file path, verbatim.
func cargoFile(path, content string) string {
	return "cat >" + path + " <<'QUADER_EOF'\n" + content + "QUADER_EOF\n"
}

// cargoPinnedVersion is the Rust release the client image's pin names in its tag (rust:<version>-slim-<debian>).
func cargoPinnedVersion(t testing.TB) string {
	t.Helper()
	pin := nugetPinned(t, "E2E_CARGOCLIENTS_IMAGE")
	m := regexp.MustCompile(`:([0-9]+\.[0-9]+\.[0-9]+)-`).FindStringSubmatch(pin)
	if m == nil {
		t.Fatalf("the pin E2E_CARGOCLIENTS_IMAGE names no release in its tag: %s", pin)
	}
	return m[1]
}

// TestR_CARGO_021_CargoClients is the smoke test of the client pod (`deploy/dev/e2e.sh cargo-clients`): cargo and rustc are the release
// the pin names, and cargo reaches the edge's port with the edge's certificate verified against the dev CA alone (CARGO_HTTP_CAINFO).
//
// e2e, set cargo: three `kubectl exec` of a second or less each, no data.
func TestR_CARGO_021_CargoClients(t *testing.T) {
	t.Run("R-CARGO-021 cargo and rustc are the release the pin names", func(t *testing.T) {
		want := cargoPinnedVersion(t)
		for _, tool := range []string{"cargo", "rustc"} {
			if out := cargoMust(t, "", tool+" --version"); !strings.HasPrefix(out, tool+" "+want+" ") {
				t.Errorf("%s --version: %q, want release %s of the pin", tool, out, want)
			}
		}
	})
	t.Run("R-CARGO-021 cargo reaches the edge with its certificate verified", func(t *testing.T) {
		// A registry without a credential provider: Quader's config.json answers 401 with auth-required to a request without a token,
		// and Cargo stops on that answer, which only comes after a verified handshake.
		u := "https://localhost:" + edgePort(t) + "/api/cargo/" + repoRef("cargo-none") + "/"
		out, err := cargoTry(t, "", cargoCase("smoke")+cargoFile("home/config.toml", "[registries.edge]\nindex = \"sparse+"+u+"\"\n")+
			"cargo init -q --vcs none --name smoke . && cargo add -q quader_none --registry edge")
		if err == nil || !strings.Contains(out, "authenticated registries require a credential-provider") || strings.Contains(out, "SSL") {
			t.Errorf("cargo against %s: %v %s, want a failure on Quader's 401 after a verified handshake", u, err, tailLines(out, 20))
		}
	})
}

// ── the installation of the set ──────────────────────────────────────────────

// cargoEnv is the set's installation: the administrator, the service account's token and the virtual repository's snippets.
type cargoEnv struct {
	adm   *api
	token string
	// snippets are the virtual repository's snippets by ID, as client-setup renders them with the token's reference.
	snippets map[string]string
}

func newCargoEnv(t *testing.T) *cargoEnv {
	t.Helper()
	host := os.Getenv("QUADER_E2E_CARGOSTUB_HOST")
	if host == "" {
		t.Fatal("QUADER_E2E_CARGOSTUB_HOST is not set; run `deploy/dev/e2e.sh cargo`")
	}
	suffix := strings.TrimPrefix(host, "cargostub")
	e := &cargoEnv{adm: adminAPI(t)}
	ensureSA(t, e.adm, cargoSA)
	ensurePolicy(t, e.adm, cargoSA, []string{"cargo-*"}, [2]any{"sa:" + cargoSA, []string{"read", "deploy"}})
	e.token = freshSAToken(t, e.adm, cargoSA, 3600, map[string]any{"inherit": true}).Token

	for _, k := range []string{cargoVirtual, cargoLocal, cargoRemote} {
		deleteRepository(t, e.adm, k)
	}
	// All are private (the default visibility): Cargo's first request is answered 401, config.json says auth-required.
	e.create(t, map[string]any{
		"key": cargoRemote, "class": "remote", "format": "cargo",
		"remote": map[string]any{
			"url": "https://" + host + "/" + cargostub.E2ERegistry + "/",
			"extraHosts": []map[string]any{
				{"pattern": "cargostub-static" + suffix, "sendCredentials": false},
				{"pattern": "cargostub-api" + suffix, "sendCredentials": false},
			},
		},
	})
	e.create(t, map[string]any{"key": cargoLocal, "class": "local", "format": "cargo"})
	e.create(t, map[string]any{
		"key": cargoVirtual, "class": "virtual", "format": "cargo",
		"virtual": map[string]any{"members": []string{cargoLocal, cargoRemote}, "deployTarget": cargoLocal},
	})
	cargoConfigEverywhere(t, e.token, 200, cargoVirtual)
	e.snippets = cargoSnippets(t, e.adm, cargoVirtual, cargoCrate)
	return e
}

// create makes a repository of the set; one that an aborted run left was deleted before, and its deletion is a job, so a 409 is waited
// out. The repositories go with the test.
func (e *cargoEnv) create(t *testing.T, body map[string]any) {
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

// cargoSnippets are a repository's Cargo snippets by ID, rendered with the token's reference and the package named.
func cargoSnippets(t testing.TB, adm *api, key, pkg string) map[string]string {
	t.Helper()
	var setup struct {
		Snippets []struct {
			ID      string `json:"id"`
			Content string `json:"content"`
		} `json:"snippets"`
	}
	adm.get(repoAPI(key)+"/client-setup?client=cargo&credentials=env&package="+pkg).want(t, "client setup of "+key, 200).JSON(t, &setup)
	m := map[string]string{}
	for _, s := range setup.Snippets {
		m[s.ID] = s.Content
	}
	return m
}

// snippet is one of the virtual repository's snippets; a missing one fails the test.
func (e *cargoEnv) snippet(t testing.TB, id string) string {
	t.Helper()
	s := e.snippets[id]
	if s == "" {
		t.Fatalf("client-setup of %s has no snippet %s: %v", cargoVirtual, id, sortedKeys(e.snippets))
	}
	return s
}

// cargoConfigPath is the route of a repository's config.json.
func cargoConfigPath(key string) string { return "/api/cargo/" + repoRef(key) + "/config.json" }

// cargoConfigEverywhere waits until config.json of each repository answers the status to the token on every packages replica: 200 once a
// new repository's grant reached them (the bound of R-AUTHZ-028 plus the poll), 401 once a revocation did (auth.revocation_bound). No
// upstream is asked for it.
func cargoConfigEverywhere(t testing.TB, token string, status int, keys ...string) {
	t.Helper()
	addrs, stop := packagesForwardsEvery(t)
	defer stop()
	const within = 15 * time.Second
	for i, addr := range addrs {
		a := apiAtPod(t, addr, token)
		for _, key := range keys {
			start := time.Now()
			for {
				r := a.getOverForward(cargoConfigPath(key))
				if r.Status == status {
					break
				}
				if time.Since(start) > within {
					t.Fatalf("replica %d: config.json of %s answered %s, want %d within %s", i, key, r, status, within)
				}
				time.Sleep(100 * time.Millisecond)
			}
		}
	}
}

// cargoLine is the index line of a version as the repository serves it to the token.
type cargoLine struct {
	Name   string `json:"name"`
	Vers   string `json:"vers"`
	Cksum  string `json:"cksum"`
	Yanked bool   `json:"yanked"`
}

// line reads the version's line from the repository's index file of the crate; ok is false while the file does not list it.
func (e *cargoEnv) line(t testing.TB, key, name, version string) (l cargoLine, ok bool) {
	t.Helper()
	r := newAPI(t).withToken(e.token).get("/api/cargo/" + repoRef(key) + "/" + cargostub.Dir(name) + "/" + name)
	if r.Status != 200 {
		return l, false
	}
	for _, raw := range bytes.Split(bytes.TrimSpace(r.Body), []byte("\n")) {
		var c cargoLine
		if json.Unmarshal(raw, &c) == nil && c.Vers == version {
			return c, true
		}
	}
	return l, false
}

// cargoLock is the [[package]] entries of a Cargo.lock by name: the source and the checksum.
func cargoLock(lock string) map[string][2]string {
	m := map[string][2]string{}
	for _, block := range strings.Split(lock, "[[package]]")[1:] {
		var name, source, sum string
		for _, l := range strings.Split(block, "\n") {
			k, v, ok := strings.Cut(l, " = ")
			if !ok {
				continue
			}
			v = strings.Trim(v, `"`)
			switch k {
			case "name":
				name = v
			case "source":
				source = v
			case "checksum":
				sum = v
			}
		}
		m[name] = [2]string{source, sum}
	}
	return m
}

// ── the cases ────────────────────────────────────────────────────────────────

// TestR_CARGO_021_CargoCases is the two cases of R-CARGO-027, each in a directory of its own in the pod, on one installation.
//
// e2e, set cargo: the installation (three repositories, a token), then a publish, two `cargo add`, a run, a yank and a locked build in
// case 1 and one failed build in case 2, a `kubectl exec` each; the data are the crate built and published in the pod (one line of
// lib.rs, under 1 KiB) and the stub's crate of about 300 bytes.
func TestR_CARGO_021_CargoCases(t *testing.T) {
	e := newCargoEnv(t)
	index := regexp.MustCompile(`index = "(sparse\+[^"]+)"`).FindStringSubmatch(e.snippet(t, "cargo.configure.config-replace"))
	if index == nil {
		t.Fatalf("the configure snippet names no sparse index: %q", e.snippets["cargo.configure.config-replace"])
	}

	t.Run("R-CARGO-002 R-CARGO-007 R-CARGO-009 R-CARGO-012 R-CARGO-019 R-CARGO-021 R-CARGO-022 cargo publishes, builds through the replacement of crates-io, locks the lines' checksums, yanks and builds the yanked version locked", func(t *testing.T) {
		setup := cargoCase("publish") + cargoFile("home/config.toml", e.snippet(t, "cargo.configure.config-replace")) + e.snippet(t, "cargo.configure.login")
		lib := "mkdir -p lib/src\n" + cargoFile("lib/Cargo.toml", e.snippet(t, "cargo.publish.cargotoml")+"name = \""+cargoCrate+"\"\nversion = \""+cargoVersion+"\"\n"+
			"edition = \"2021\"\ndescription = \"Quader's e2e crate\"\nlicense = \"MIT\"\n") + cargoFile("lib/src/lib.rs", cargostub.LibLine(cargoCrate))
		cargoMust(t, e.token, setup+lib+"cd lib && "+e.snippet(t, "cargo.publish"))
		local, ok := e.line(t, cargoVirtual, cargoCrate, cargoVersion)
		if !ok || local.Yanked {
			t.Fatalf("the virtual repository's index does not list %s %s after cargo publish returned: %+v", cargoCrate, cargoVersion, local)
		}

		app := "cd " + cargoWork + "/publish && export CARGO_HOME=$PWD/home && cargo init -q --vcs none --name quader_e2e_app app && cd app\n" +
			e.snippet(t, "cargo.install") + "cargo add -q " + cargostub.E2ECrate + "@" + cargostub.E2EVersion + "\n" +
			cargoFile("src/main.rs", "fn main() { println!(\"{} {}\", "+cargoCrate+"::NAME, "+cargostub.E2ECrate+"::NAME); }\n") +
			"cargo run -q\n"
		if out := cargoMust(t, "", "set -e\n"+app); !strings.Contains(out, cargoCrate+" "+cargostub.E2ECrate) {
			t.Fatalf("cargo run printed %q, want both crates' names", tailLines(out, 20))
		}

		lock := cargoLock(cargoMust(t, "", "cat "+cargoWork+"/publish/app/Cargo.lock"))
		remote, ok := e.line(t, cargoVirtual, cargostub.E2ECrate, cargostub.E2EVersion)
		stubSum := sha256.Sum256(cargostub.E2EBody())
		if !ok || remote.Cksum != hex.EncodeToString(stubSum[:]) {
			t.Errorf("the virtual repository's line of the stub's crate is %+v, want the cksum of the stub's .crate", remote)
		}
		for name, want := range map[string][2]string{
			cargoCrate:         {index[1], local.Cksum},
			cargostub.E2ECrate: {"registry+https://github.com/rust-lang/crates.io-index", remote.Cksum},
		} {
			if got := lock[name]; got != want {
				t.Errorf("Cargo.lock names %s by source and checksum %q, want %q", name, got, want)
			}
		}

		cargoMust(t, "", "export CARGO_HOME="+cargoWork+"/publish/home && cargo yank -q "+cargoCrate+"@"+cargoVersion+" --registry "+cargoVirtual)
		waitFor(t, "the line of "+cargoCrate+" to say yanked", 30*time.Second, 200*time.Millisecond, func() bool {
			l, ok := e.line(t, cargoVirtual, cargoCrate, cargoVersion)
			return ok && l.Yanked
		})
		// Cargo keeps a yanked version that Cargo.lock names; the empty cache makes it fetch the crate again.
		cargoMust(t, "", "set -e\ncd "+cargoWork+"/publish && export CARGO_HOME=$PWD/home && rm -rf home/registry app/target && cd app && cargo build -q --locked")
	})

	t.Run("R-CARGO-021 R-CARGO-022 with a revoked token in CARGO_REGISTRIES_<NAME>_TOKEN cargo fails and prints Quader's detail of the 401", func(t *testing.T) {
		revoked := newSAToken(t, e.adm, cargoSA, 600, map[string]any{"inherit": true})
		e.adm.do(http.MethodDelete, "/api/v1/tokens/"+revoked.ID, nil).want(t, "revoke the token", 204, 200)
		cargoConfigEverywhere(t, revoked.Token, 401, cargoVirtual)
		variable := "CARGO_REGISTRIES_" + strings.ToUpper(strings.ReplaceAll(cargoVirtual, "-", "_")) + "_TOKEN"
		script := cargoCase("revoked") + cargoFile("home/config.toml", e.snippet(t, "cargo.configure.config-replace")) +
			"export " + variable + "=\"$QUADER_TOKEN\"\ncargo init -q --vcs none --name quader_e2e_revoked . && " + e.snippet(t, "cargo.install")
		out, err := cargoTry(t, revoked.Token, script)
		if err == nil || !strings.Contains(out, "The token is not valid.") {
			t.Errorf("cargo with a revoked token: %v %s, want a failure that prints Quader's detail", err, tailLines(out, 30))
		}
	})
}

// TestR_CARGO_021_R_STOR_071_CargoChecksALink: with the switch on and minSize 0, cargo fetches a fresh crate of a local repository through
// a 307 to a link of the object store; after the crate's object was overwritten in the bucket with other bytes of the same length, it
// refuses it on the line's cksum (R-STOR-071's rule of evidence for cargo.crate.get, Q-CARGO-42). The links issued count each attempt, so
// the refusal is the client's.
//
// e2e, set cargo: a repository, a publish from the test, two `cargo fetch` of a consumer; the data are a crate of about 300 bytes whose
// lib.rs carries the run's time, so that its blob is the run's own.
func TestR_CARGO_021_R_STOR_071_CargoChecksALink(t *testing.T) {
	e := &cargoEnv{adm: adminAPI(t)}
	admin := adminToken(t)
	deleteRepository(t, e.adm, cargoLinks)
	e.create(t, map[string]any{"key": cargoLinks, "class": "local", "format": "cargo"})
	name := "quader_e2e_links"
	spec := cargotest.Spec{Name: name, Version: cargoVersion, Data: cargostub.LibLine(name) + "// " + strconv.FormatInt(time.Now().UnixNano(), 10) + "\n"}
	newAPI(t).withToken(admin).do(http.MethodPut, "/api/cargo/"+repoRef(cargoLinks)+"/api/v1/crates/new", cargotest.Publish(spec)).want(t, "publish "+name, 200)
	snippets := cargoSnippets(t, e.adm, cargoLinks, name)
	for _, id := range []string{"cargo.configure.config", "cargo.configure.login", "cargo.install"} {
		if snippets[id] == "" {
			t.Fatalf("client-setup of %s has no snippet %s: %v", cargoLinks, id, sortedKeys(snippets))
		}
	}

	sha := blobOf(t, cargoLinks, ".crate")
	markClean(t, sha)
	linksOn(t)
	path := "/api/cargo/" + repoRef(cargoLinks) + "/crates/" + name + "/" + name + "-" + cargoVersion + ".crate"
	if link := waitForLink(t, e.adm.withToken(admin), path); !strings.Contains(link, "X-Amz-Signature=") {
		t.Fatalf("the 307 names no signed link: %q", link)
	}

	consumer := cargoCase("links") + cargoFile("home/config.toml", snippets["cargo.configure.config"]) + snippets["cargo.configure.login"] +
		"cargo init -q --vcs none --name quader_e2e_consumer app && cd app\n" + snippets["cargo.install"] + "cargo fetch\n"
	t.Run("cargo fetches the crate through a link", func(t *testing.T) {
		before := issuedLinks(t, "cargo")
		cargoMust(t, admin, consumer)
		if after := issuedLinks(t, "cargo"); after <= before {
			t.Fatalf("cargo fetched without a link (issued %v, before %v)", after, before)
		}
	})
	driver(t, "overwrite", sha)
	t.Run("cargo refuses the crate's altered bytes", func(t *testing.T) {
		before := issuedLinks(t, "cargo")
		out, err := cargoTry(t, "", "set -e\ncd "+cargoWork+"/links && export CARGO_HOME=$PWD/home && rm -rf home/registry && cd app && cargo fetch")
		if after := issuedLinks(t, "cargo"); after <= before {
			t.Fatalf("cargo asked for the crate without getting a link (issued %v, before %v):\n%s", after, before, tailLines(out, 30))
		}
		if err == nil {
			t.Fatalf("cargo fetched the altered crate: R-STOR-071's declaration of cargo.crate.get does not hold for it\n%s", tailLines(out, 30))
		}
		if !strings.Contains(out, "failed to verify the checksum") {
			t.Errorf("cargo failed, but not on the checksum:\n%s", tailLines(out, 30))
		}
	})
}
