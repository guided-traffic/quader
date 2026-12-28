//go:build e2e

package e2e

// The Ollama acceptance tests (formats/ollama.md R-OLL-021, Q-OLL-15): the real `ollama serve` of the pinned release (test/e2e/ollamaclients,
// deploy/dev/ollama-clients.yaml) pulls a model through a remote repository of the counting Ollama test upstream (test/ollamastub,
// deploy/dev/ollamastub.yaml), copies it and pushes it to a local repository with its key registered as alice's, and pulls the pushed model
// through a virtual repository over both. Each repository is the root of a bound host of the default endpoint (values-dev.yaml
// endpoints.default.hostRoots), the host the model's name starts with, and the server reaches it only through the CONNECT proxy of the test
// upstream (R-OLL-019). Every step asserts what the client did: the manifest it wrote, the bytes of every blob it stored, the repository that
// holds the model, and which hosts its tunnels and Quader's fetches reached. The protocol's sequences, the grammar and every refusal are the
// integration tier's (test/integration/ollamalocal, ollamaremote, ollamavirtual); this set holds what only the real client shows: the
// handshake it signs, the grant its parts read with, the public-address rule its proxy passes, the manifest it writes back on a push.
// docs/developer/e2e.md#the-ollama-tests describes the whole.
//
// The set stays in the default profile: what scatter shows is the same for every format and is tested without a format's client
// (CLAUDE.md, "Tests stay runnable"). The data is one model of the stub's corpus: a GGUF of 128 bytes, four text layers and a config.

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/test/ollamastub"
	"github.com/guided-traffic/quader/test/stubkit"
)

const (
	// The set's repositories and the hosts values-dev.yaml binds to them.
	olRemote, olRemoteHost   = "ollama-remote", "ollama-remote.quader.localhost"
	olLocal, olLocalHost     = "ollama-local", "ollama-local.quader.localhost"
	olVirtual, olVirtualHost = "ollama-virtual", "ollama-virtual.quader.localhost"
	// olPolicy grants alice read on the set's repositories and deploy, which the push to the local one needs.
	olPolicy = "e2e-ollama"
	// olPushed is the name the model is copied to and pushed under: one the upstream does not have, so the virtual repository can serve
	// it from its local member alone.
	olPushed = "team/smollm2"
	// olModels is where `ollama serve` keeps its models in the pod: manifests/<host>/<namespace>/<model>/<tag> and blobs/sha256-<hex>.
	olModels = "/home/ollama/.ollama/models"
)

// olPod is the client pod; a missing setting is a failure, never a skip.
func olPod(t testing.TB) (ns, pod string) {
	t.Helper()
	prefix, ns := os.Getenv("QUADER_E2E_OLLAMA_CLIENTS_POD_PREFIX"), os.Getenv("QUADER_E2E_OLLAMA_CLIENTS_NAMESPACE")
	if prefix == "" || ns == "" {
		t.Fatal("QUADER_E2E_OLLAMA_CLIENTS_POD_PREFIX or _NAMESPACE is not set; run `deploy/dev/e2e.sh ollama`")
	}
	return ns, prefix + "ollama"
}

// olTry runs a shell script in the client pod and returns its output (both streams) and the error of a non-zero exit.
func olTry(t testing.TB, script string) (string, error) {
	t.Helper()
	ns, pod := olPod(t)
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()
	cmd := exec.CommandContext(ctx, "kubectl", "--context", cfg.kubeContext, "-n", ns, "exec", "-c", "ollama", pod, "--", "sh", "-c", script)
	var out bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &out
	err := cmd.Run()
	return out.String(), err
}

// olMust is olTry that fails the test on a non-zero exit, with the script and the end of the output.
func olMust(t testing.TB, script string) string {
	t.Helper()
	out, err := olTry(t, script)
	if err != nil {
		t.Fatalf("%v\n%s\n%s", err, script, tailLines(out, 40))
	}
	return out
}

// olStore is what the server keeps: the bytes of every file below its models directory by its path relative to it.
func olStore(t testing.TB) map[string][]byte {
	t.Helper()
	out := olMust(t, "cd "+olModels+" 2>/dev/null || exit 0; find . -type f | LC_ALL=C sort | while read -r f; do echo \"== ${f#./}\"; base64 -w0 \"$f\"; echo; done")
	files := map[string][]byte{}
	lines := strings.Split(out, "\n")
	for i := 0; i+1 < len(lines); i++ {
		path, ok := strings.CutPrefix(lines[i], "== ")
		if !ok {
			continue
		}
		b, err := base64.StdEncoding.DecodeString(strings.TrimSpace(lines[i+1]))
		if err != nil {
			t.Fatalf("the content of %s: %v", path, err)
		}
		files[path] = b
		i++
	}
	return files
}

// olManifestFile is the path of a model's manifest below the models directory, as the server writes it.
func olManifestFile(host, name, tag string) string {
	return "manifests/" + host + "/" + name + "/" + tag
}

// olBlobFile is the path of a blob below the models directory.
func olBlobFile(digest string) string { return "blobs/" + strings.Replace(digest, ":", "-", 1) }

// olBlobs is the config and the layers of a manifest.
func olBlobs(m ollamastub.Manifest) []ollamastub.Descriptor {
	return append([]ollamastub.Descriptor{m.Config}, m.Layers...)
}

// olHasBlobs reports how the blob files of the store differ from the manifest's config and layers: each is there, of the declared size,
// with the SHA-256 its digest names and the bytes the test upstream serves.
func olHasBlobs(t testing.TB, store map[string][]byte, corpus *ollamastub.Server, m ollamastub.Manifest) []string {
	t.Helper()
	var diff []string
	for _, d := range olBlobs(m) {
		b, ok := store[olBlobFile(d.Digest)]
		want, err := corpus.Blob(d.Digest)
		switch {
		case err != nil:
			t.Fatal(err)
		case !ok:
			diff = append(diff, d.Digest+" ("+d.MediaType+"): not stored")
		case int64(len(b)) != d.Size || "sha256:"+sha256Hex(b) != d.Digest || !bytes.Equal(b, want):
			diff = append(diff, fmt.Sprintf("%s (%s): %d bytes of SHA-256 %s differ from the upstream's %d", d.Digest, d.MediaType, len(b), sha256Hex(b), d.Size))
		}
	}
	return diff
}

// olCountsOf reads the counters of the test upstream.
func olCountsOf(t testing.TB, s *stubControl) stubkit.Counts {
	t.Helper()
	var c stubkit.Counts
	if err := json.Unmarshal(s.send(t, http.MethodGet, "/-/stub/counts", nil), &c); err != nil {
		t.Fatal(err)
	}
	return c
}

// olTunnels are the targets of the CONNECTs the proxy answered 200 since the last reset, by host name, and the entries of every other
// kind: the requests of the registry and its object store, which only Quader's remote sends.
func olTunnels(c stubkit.Counts) (tunnels map[string]int, fetches []stubkit.Entry) {
	tunnels = map[string]int{}
	for _, e := range c.Entries {
		if e.Kind == ollamastub.KindConnect {
			tunnels[stubkit.HostName(e.Host)+" "+olStatuses(e)] += e.Count
			continue
		}
		fetches = append(fetches, e)
	}
	return tunnels, fetches
}

func olStatuses(e stubkit.Entry) string {
	var s []string
	for k := range e.Statuses {
		s = append(s, k)
	}
	sort.Strings(s)
	return strings.Join(s, ",")
}

// olItem is an item of a repository as the API describes it: its size, digests and creator.
type olItem struct {
	Kind    string            `json:"kind"`
	Size    int64             `json:"size"`
	Digests map[string]string `json:"digests"`
	Created struct {
		By string `json:"by"`
	} `json:"created"`
}

// olItemOf reads the item of a path of a repository with the administrator's token: what the repository holds, without asking an upstream.
func olItemOf(t testing.TB, adm *api, repo, path string) (olItem, int) {
	t.Helper()
	r := adm.get(repoAPI(repo) + "/items?path=" + url.QueryEscape(path))
	var it olItem
	if r.Status == 200 {
		r.JSON(t, &it)
	}
	return it, r.Status
}

// olEnv is the installation of the set: alice's browser session and personal token, the three repositories, the server's key registered as
// alice's, the test upstream and the model of its corpus the set pulls.
type olEnv struct {
	adm    *api
	alice  *browser
	stub   *stubControl
	corpus *ollamastub.Server
	smol   ollamastub.Manifest
}

func newOLEnv(t *testing.T) *olEnv {
	t.Helper()
	host := os.Getenv("QUADER_E2E_OLLAMASTUB_HOST")
	if host == "" {
		t.Fatal("QUADER_E2E_OLLAMASTUB_HOST is not set; run `deploy/dev/e2e.sh ollama`")
	}
	e := &olEnv{adm: adminAPI(t), alice: newBrowser(t)}
	e.stub = newStubControl(t, "svc/ollamastub", host, "quader-ollamastub", 30*time.Second)
	// The stub's models are generated in code, the same in this process as in the cluster: the test reads the bytes it must see from them.
	var err error
	if e.corpus, err = ollamastub.New(ollamastub.Config{}); err != nil {
		t.Fatal(err)
	}
	if e.smol, err = e.corpus.Manifest(ollamastub.ModelSmol, ollamastub.TagSmol); err != nil {
		t.Fatal(err)
	}

	// alice signs in (a session whose authentication is recent registers a key, R-AUTH-049) and is the principal of the policy.
	e.alice.oidcLogin("alice", secretValue(t, "quader-keycloak", "alice-password"))
	pat := e.alice.do(http.MethodPost, "/api/v1/tokens", map[string]any{"description": "e2e ollama", "ttlSeconds": 3600, "scope": map[string]any{"inherit": true}}).
		want(t, "alice's personal token", 201)
	var token createdToken
	pat.JSON(t, &token)
	t.Cleanup(func() { e.alice.do(http.MethodDelete, "/api/v1/tokens/"+token.ID, nil) })
	ensurePolicy(t, e.adm, olPolicy, []string{"ollama-*"}, [2]any{"user:alice", []string{"read", "deploy"}})

	for _, key := range []string{olVirtual, olLocal, olRemote} {
		deleteRepository(t, e.adm, key)
	}
	e.create(t, map[string]any{"key": olRemote, "class": "remote", "format": "ollama", "remote": map[string]any{"url": "https://" + host + "/"}})
	e.create(t, map[string]any{"key": olLocal, "class": "local", "format": "ollama"})
	e.create(t, map[string]any{
		"key": olVirtual, "class": "virtual", "format": "ollama",
		"virtual": map[string]any{"members": []string{olLocal, olRemote}, "deployTarget": olLocal},
	})
	olReadableOnEveryReplica(t, token.Token, olRemote, olLocal, olVirtual)

	// The server's key, made at its first start, becomes an Ollama key of alice: the credential of its handshake (R-AUTH-050).
	line := strings.TrimSpace(olMust(t, "cat /home/ollama/.ollama/id_ed25519.pub"))
	if !strings.HasPrefix(line, "ssh-ed25519 ") {
		t.Fatalf("the server's public key is %q, want an ssh-ed25519 line", line)
	}
	e.forgetKey(t, line)
	var key struct {
		ID string `json:"id"`
	}
	e.alice.do(http.MethodPost, "/api/v1/ollama-keys", map[string]any{"publicKey": line, "description": "e2e ollama server", "ttlSeconds": 3600}).
		want(t, "register the server's key", 201).JSON(t, &key)
	t.Cleanup(func() { e.alice.do(http.MethodDelete, "/api/v1/ollama-keys/"+key.ID, nil) })

	// Nothing of an earlier run stays in the server: a pull then fetches every blob.
	olMust(t, "ollama list | awk 'NR > 1 {print $1}' | while read -r m; do ollama rm \"$m\" >/dev/null; done")
	if store := olStore(t); len(store) != 0 {
		t.Fatalf("the server keeps %d files after every model was removed", len(store))
	}
	return e
}

// create makes a repository of the set; one that an aborted run left was deleted before, and its deletion is a job, so a 409 is waited
// out. The repositories go with the test, the virtual one first.
func (e *olEnv) create(t *testing.T, body map[string]any) {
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

// forgetKey revokes alice's keys of the line: the pod of a run before (QUADER_E2E_REUSE_CLIENTS=1) keeps its key, and a key active for
// anyone is a 409.
func (e *olEnv) forgetKey(t testing.TB, line string) {
	t.Helper()
	var keys struct {
		Items []struct {
			ID        string `json:"id"`
			PublicKey string `json:"publicKey"`
		} `json:"items"`
	}
	e.alice.get("/api/v1/ollama-keys").want(t, "alice's Ollama keys", 200).JSON(t, &keys)
	blob := strings.Fields(line)[1]
	for _, k := range keys.Items {
		if f := strings.Fields(k.PublicKey); len(f) > 1 && f[1] == blob {
			e.alice.do(http.MethodDelete, "/api/v1/ollama-keys/"+k.ID, nil).want(t, "revoke the key of a run before", 204, 200)
		}
	}
}

// olReadableOnEveryReplica waits until each packages replica lets the token read the new repositories (the bound of R-AUTHZ-028 plus one
// second for the poll and the request): a blob that no repository holds answers the format's BLOB_UNKNOWN, an answer of the format's
// handler, which a request the replica does not let read never reaches.
func olReadableOnEveryReplica(t testing.TB, token string, keys ...string) {
	t.Helper()
	addrs, stop := packagesForwardsEvery(t)
	defer stop()
	const within = 10 * time.Second
	probe := "/v2/e2e/probe/blobs/sha256:" + strings.Repeat("0", 64)
	for i, addr := range addrs {
		a := apiAtPod(t, addr, token)
		for _, key := range keys {
			start := time.Now()
			for {
				r := a.getOverForward("/api/ollama/" + repoRef(key) + probe)
				if r.Status == 404 && r.FieldCode() == "BLOB_UNKNOWN" {
					break
				}
				if time.Since(start) > within {
					t.Fatalf("replica %d: repository %s answered %s after its creation, want 404 BLOB_UNKNOWN within %s (R-AUTHZ-028)", i, key, r, within)
				}
				time.Sleep(100 * time.Millisecond)
			}
		}
	}
}

// pull runs `ollama pull` of a model on a bound host after a reset of the test upstream's counters, and returns what the server then
// keeps and the counters.
func (e *olEnv) pull(t *testing.T, host, name, tag string) (map[string][]byte, stubkit.Counts) {
	t.Helper()
	e.stub.send(t, http.MethodPost, "/-/stub/reset", nil)
	olMust(t, "ollama pull "+host+"/"+name+":"+tag)
	return olStore(t), olCountsOf(t, e.stub)
}

// olOnlyTunnelsTo fails unless every CONNECT of the step went to the host and was answered 200, and there was at least one.
func olOnlyTunnelsTo(t testing.TB, tunnels map[string]int, host string) {
	t.Helper()
	if len(tunnels) != 1 || tunnels[host+" 200"] == 0 {
		t.Errorf("the server's tunnels through the proxy: %v, want only %s answered 200: every request of the server goes through its HTTPS_PROXY (R-OLL-019)", tunnels, host)
	}
}

// TestR_OLL_021_OllamaClient is the smoke test of the client pod (`deploy/dev/e2e.sh ollama-clients`): the server runs the release its pin
// names and has made its key.
func TestR_OLL_021_OllamaClient(t *testing.T) {
	want := "ollama version is " + strings.TrimPrefix(nugetPinned(t, "E2E_OLLAMACLIENTS_VERSION"), "v")
	if got := strings.TrimSpace(olMust(t, "ollama --version")); got != want {
		t.Errorf("ollama --version printed %q, want %q (tools/versions.env)", got, want)
	}
	if out := olMust(t, "cat /home/ollama/.ollama/id_ed25519.pub"); !strings.HasPrefix(out, "ssh-ed25519 ") {
		t.Errorf("the server's public key is %q, want an ssh-ed25519 line", out)
	}
}

// TestR_OLL_021_PullPushPull is the set's flow, one step after the other on one server.
func TestR_OLL_021_PullPushPull(t *testing.T) {
	e := newOLEnv(t)
	smol := e.smol
	tag := ollamastub.TagSmol
	pushed := false

	t.Run("R-OLL-007 R-OLL-012 ollama pull reads a model of the upstream through the remote repository on its bound host", func(t *testing.T) {
		store, counts := e.pull(t, olRemoteHost, ollamastub.ModelSmol, tag)
		olWrote(t, store, olRemoteHost, ollamastub.ModelSmol, smol)
		if diff := olHasBlobs(t, store, e.corpus, smol); len(diff) > 0 {
			t.Errorf("the blobs the server stored differ from the upstream's: %v", diff)
		}
		tunnels, fetches := olTunnels(counts)
		olOnlyTunnelsTo(t, tunnels, olRemoteHost)
		// The remote fetched the manifest from the registry and the blobs from the object store its 307 names (R-REPO-039).
		kinds := map[string]int{}
		for _, f := range fetches {
			kinds[f.Kind] += f.Count
		}
		if kinds[ollamastub.KindManifest] == 0 || kinds[ollamastub.KindStorage] == 0 {
			t.Errorf("the upstream saw %v, want the remote's fetch of the manifest and of the blobs from the object store", kinds)
		}
		// The remote keeps the tag as metadata and the manifest as an item by its digest, beside every blob it served.
		if it, st := olItemOf(t, e.adm, olRemote, ollamastub.ModelSmol+"/_manifests/"+smol.Digest); st != 200 || "sha256:"+it.Digests["sha256"] != smol.Digest || it.Size != int64(len(smol.Body)) {
			t.Errorf("the remote's manifest item: %d %+v, want %s of %d bytes", st, it, smol.Digest, len(smol.Body))
		}
		for _, d := range olBlobs(smol) {
			if it, st := olItemOf(t, e.adm, olRemote, ollamastub.ModelSmol+"/_blobs/"+d.Digest); st != 200 || it.Size != d.Size || "sha256:"+it.Digests["sha256"] != d.Digest {
				t.Errorf("the remote's blob %s: %d %+v, want %d bytes", d.Digest, st, it, d.Size)
			}
		}
	})

	t.Run("R-OLL-006 R-OLL-008 R-OLL-009 ollama cp and ollama push write the model to the local repository with the server's key", func(t *testing.T) {
		e.stub.send(t, http.MethodPost, "/-/stub/reset", nil)
		olMust(t, "ollama cp "+olRemoteHost+"/"+ollamastub.ModelSmol+":"+tag+" "+olLocalHost+"/"+olPushed+":"+tag)
		olMust(t, "ollama push "+olLocalHost+"/"+olPushed+":"+tag)
		tunnels, fetches := olTunnels(olCountsOf(t, e.stub))
		olOnlyTunnelsTo(t, tunnels, olLocalHost)
		// The requests upstream are the shadowing check's probes of the first push of a name to a local member of a virtual repository
		// over a remote (R-REPO-048, Q-OLL-51): the remote asks for the pushed tag, then for the name's latest, neither of which the
		// upstream has.
		probes := map[string]bool{"/v2/" + olPushed + "/manifests/" + tag: true, "/v2/" + olPushed + "/manifests/latest": true}
		for _, f := range fetches {
			if f.Kind != ollamastub.KindManifest || !probes[f.Path] || f.Statuses["404"] != f.Count {
				t.Errorf("a push to the local repository reached the upstream with %+v, want only the shadowing check's probes of %s:%s and %s:latest", f, olPushed, tag, olPushed)
			}
		}
		// The tag is alice's: the key registered as hers signed the handshake, and only she may deploy. Ollama pushes the manifest it
		// pulled, byte for byte: the tag's item is the upstream's manifest.
		it, st := olItemOf(t, e.adm, olLocal, olPushed+"/_tags/"+tag)
		if st != 200 || it.Created.By != "user:alice" {
			t.Fatalf("the local repository's tag item: %d %+v, want one created by user:alice", st, it)
		}
		if "sha256:"+it.Digests["sha256"] != smol.Digest || it.Size != int64(len(smol.Body)) {
			t.Errorf("the pushed manifest is sha256:%s of %d bytes, want the pulled one, %s of %d bytes", it.Digests["sha256"], it.Size, smol.Digest, len(smol.Body))
		}
		for _, d := range olBlobs(smol) {
			if it, st := olItemOf(t, e.adm, olLocal, olPushed+"/_blobs/"+d.Digest); st != 200 || it.Size != d.Size || "sha256:"+it.Digests["sha256"] != d.Digest {
				t.Errorf("the local repository's blob %s: %d %+v, want %d bytes", d.Digest, st, it, d.Size)
			}
		}
		pushed = true
	})

	t.Run("R-OLL-015 ollama pull reads the pushed model through the virtual repository from its local member", func(t *testing.T) {
		if !pushed {
			t.Skip("the push before did not finish")
		}
		olMust(t, "ollama rm "+olRemoteHost+"/"+ollamastub.ModelSmol+":"+tag+" "+olLocalHost+"/"+olPushed+":"+tag+" >/dev/null")
		if store := olStore(t); len(store) != 0 {
			t.Fatalf("the server keeps %v after both models were removed: the pull would not fetch every blob", olPaths(store))
		}
		// Only the local member has the name: the remote's upstream answered the shadowing probe 404.
		store, counts := e.pull(t, olVirtualHost, olPushed, tag)
		olWrote(t, store, olVirtualHost, olPushed, smol)
		if diff := olHasBlobs(t, store, e.corpus, smol); len(diff) > 0 {
			t.Errorf("the blobs the server stored differ from the pushed ones: %v", diff)
		}
		tunnels, fetches := olTunnels(counts)
		olOnlyTunnelsTo(t, tunnels, olVirtualHost)
		if len(fetches) != 0 {
			t.Errorf("the virtual repository asked the upstream for a model its local member holds: %v", fetches)
		}
	})
}

// olWrote fails unless the server stored the manifest it was served under the model's name on the host: the manifest's bytes, which
// Ollama keeps as a blob of their own digest and pushes back unchanged, are the upstream's, and the manifest it writes for the name
// names the upstream's config and layers, and that blob.
func olWrote(t testing.TB, store map[string][]byte, host, name string, m ollamastub.Manifest) {
	t.Helper()
	if got, ok := store[olBlobFile(m.Digest)]; !ok || !bytes.Equal(got, m.Body) {
		t.Errorf("the manifest the server keeps as %s:\n%s\nwant the upstream's bytes:\n%s", olBlobFile(m.Digest), got, m.Body)
	}
	raw, ok := store[olManifestFile(host, name, ollamastub.TagSmol)]
	if !ok {
		t.Fatalf("the server wrote no manifest for %s/%s; it keeps %v", host, name, olPaths(store))
	}
	var written struct {
		Config ollamastub.Descriptor   `json:"config"`
		Layers []ollamastub.Descriptor `json:"layers"`
	}
	if err := json.Unmarshal(raw, &written); err != nil {
		t.Fatalf("the manifest the server wrote, %s: %v", raw, err)
	}
	var layers []ollamastub.Descriptor
	own := false
	for _, l := range written.Layers {
		if l.Digest == m.Digest {
			own = true
			continue
		}
		layers = append(layers, l)
	}
	if !own || !olSameBlobs(append([]ollamastub.Descriptor{written.Config}, layers...), olBlobs(m)) {
		t.Errorf("the manifest the server wrote names %s, want the upstream's config and layers and its own blob %s", raw, m.Digest)
	}
}

// olSameBlobs reports whether two lists name the same blobs with the same media types and sizes, in the same order.
func olSameBlobs(a, b []ollamastub.Descriptor) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i].Digest != b[i].Digest || a[i].MediaType != b[i].MediaType || a[i].Size != b[i].Size {
			return false
		}
	}
	return true
}

func olPaths(m map[string][]byte) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}
