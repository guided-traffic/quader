//go:build e2e

package e2e

// The harness of the Hugging Face acceptance tests (formats/huggingface.md R-HF-017): a reader with a token, a remote repository of the
// counting Hub test upstream (test/hfstub, deploy/dev/hfstub.yaml) made by the test that uses it, the setup snippets the API renders for
// it, the two clients of huggingface_clients_test.go, and what Quader served, read from the request counters of every serving replica. The
// scenarios are in huggingface_downloads_test.go; docs/developer/e2e.md#the-hugging-face-tests describes the whole.
//
// The set stays in the default profile: what scatter shows (a write in force on every replica) is the same for every format and is tested
// without a format's client (CLAUDE.md, "Tests stay runnable"). The stub's models never move here (the refs' period of R-HF-004 needs a branch that moves).

import (
	"crypto/sha1" //nolint:gosec // git's object names are SHA-1; the test computes them as git does, not as a security function
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/guided-traffic/quader/test/hfstub"
	"github.com/guided-traffic/quader/test/stubkit"
)

const (
	hfReader = "e2e-huggingface" // the reader: read on the set's repositories, which fills a remote's cache
	// hfPolicyGlob names every repository of the set; each test makes the one it uses.
	hfPolicyGlob = "huggingface*"
)

// hfFixture is the installation the Hugging Face tests share: created once per run.
type hfFixture struct {
	adm   *api
	token string // the reader's token
}

var (
	hfFxOnce sync.Once
	hfFxVal  *hfFixture
)

// hfFx creates the reader and its token, once per run.
func hfFx(t *testing.T) *hfFixture {
	t.Helper()
	hfFxOnce.Do(func() {
		adm := adminAPI(t)
		fx := &hfFixture{adm: adm}
		ensureSA(t, adm, hfReader)
		ensurePolicy(t, adm, hfReader, []string{hfPolicyGlob}, [2]any{"sa:" + hfReader, []string{"read"}})
		fx.token = freshSAToken(t, adm, hfReader, 3600, map[string]any{"inherit": true}).Token
		hfFxVal = fx
	})
	if hfFxVal == nil {
		t.Fatal("the Hugging Face fixture did not finish (see the first failure)")
	}
	return hfFxVal
}

// hfStubHost is the Hub's host name of the test upstream; a missing setting is a failure, never a skip.
func hfStubHost(t testing.TB) string {
	t.Helper()
	host := os.Getenv("QUADER_E2E_HFSTUB_HOST")
	if host == "" {
		t.Fatal("QUADER_E2E_HFSTUB_HOST is not set; run `deploy/dev/e2e.sh huggingface`")
	}
	return host
}

var (
	hfStubOnce sync.Once
	hfStubVal  *stubControl
)

// hfStub is the control client of the Hub test upstream.
func hfStub(t testing.TB) *stubControl {
	t.Helper()
	host := hfStubHost(t)
	hfStubOnce.Do(func() { hfStubVal = newStubControl(t, "svc/hfstub", host, "quader-hfstub", 30*time.Second) })
	return hfStubVal
}

// hfStubAsked is how many requests the test upstream counted since its last reset.
func hfStubAsked(t testing.TB) int {
	t.Helper()
	var c stubkit.Counts
	if err := json.Unmarshal(hfStub(t).send(t, http.MethodGet, "/-/stub/counts", nil), &c); err != nil {
		t.Fatal(err)
	}
	return c.Total()
}

// hfCommit is a model or a dataset of the test upstream as it stands, by its package name (t/tiny, datasets/t/tickets): the commit a
// branch or a convert ref names (main, refs/convert/parquet), with the files the listing declares.
func hfCommit(t testing.TB, pkg, rev string) hfstub.Commit {
	t.Helper()
	var models []hfstub.ModelState
	if err := json.Unmarshal(hfStub(t).send(t, http.MethodGet, "/-/stub/models", nil), &models); err != nil {
		t.Fatal(err)
	}
	for _, m := range models {
		if m.ID != pkg {
			continue
		}
		sha, ok := m.Branches[rev]
		if !ok {
			sha = m.Converts[rev]
		}
		for _, c := range m.Commits {
			if c.SHA == sha {
				return c
			}
		}
	}
	t.Fatalf("the test upstream has no %s with a commit named %s", pkg, rev)
	return hfstub.Commit{}
}

// remoteRepo makes a private remote repository of the test upstream again for a test, with the values of the format's preset (R-HF-001),
// and waits until every packages replica lets the reader read it: every client needs the reader's token. The repository goes with the
// test.
func (fx *hfFixture) remoteRepo(t *testing.T, key string) {
	t.Helper()
	deleteRepository(t, fx.adm, key)
	body := map[string]any{"key": key, "class": "remote", "format": "huggingface", "remote": map[string]any{"url": "https://" + hfStubHost(t) + "/"}}
	var r reply
	waitFor(t, "the repository "+key+" to be created", time.Minute, time.Second, func() bool {
		r = fx.adm.do(http.MethodPost, reposRoute, body)
		return r.Status != 409
	})
	r.want(t, "create "+key, 201)
	t.Cleanup(func() { deleteRepository(t, fx.adm, key) })
	hfReadableOnEveryReplica(t, fx.token, key)
}

// hfReadableOnEveryReplica waits until each packages replica lets the token read each new repository (the bound of R-AUTHZ-028 plus
// one second for the poll and the request): whoami-v2 answers 200, a route that asks the upstream nothing.
func hfReadableOnEveryReplica(t testing.TB, token string, keys ...string) {
	t.Helper()
	addrs, stop := packagesForwardsEvery(t)
	defer stop()
	const within = 10 * time.Second
	for i, addr := range addrs {
		a := apiAtPod(t, addr, token)
		for _, key := range keys {
			start := time.Now()
			for {
				r := a.getOverForward(hfRepoPath(key) + "/api/whoami-v2")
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

// hfRepoPath is the path of a repository's address below the main host: /api/huggingface/<project>/<key>.
func hfRepoPath(key string) string { return "/api/huggingface/" + repoRef(key) }

// setupSnippets are the snippets of the client setup of a repository for one client by id (credentials=env: the token is the reference
// $QUADER_TOKEN the shell expands); kind is the package's kind (huggingface.KindDataset), "" for a model.
func (fx *hfFixture) setupSnippets(t testing.TB, key, client, pkg, kind string) map[string]string {
	t.Helper()
	q := url.Values{"client": {client}, "credentials": {"env"}, "package": {pkg}}
	if kind != "" {
		q.Set("kind", kind)
	}
	r := fx.adm.get(repoAPI(key)+"/client-setup?"+q.Encode()).want(t, "client setup of "+key+" for "+client, 200)
	var setup struct {
		Snippets []struct {
			ID      string `json:"id"`
			Content string `json:"content"`
		} `json:"snippets"`
	}
	r.JSON(t, &setup)
	out := map[string]string{}
	for _, s := range setup.Snippets {
		out[s.ID] = s.Content
	}
	return out
}

// snippets returns the named snippets of a setup, failing the test when one is missing.
func hfSnippets(t testing.TB, all map[string]string, ids ...string) []string {
	t.Helper()
	out := make([]string, 0, len(ids))
	for _, id := range ids {
		s, ok := all[id]
		if !ok || strings.TrimSpace(s) == "" {
			t.Fatalf("the setup has no snippet %s: %v", id, all)
		}
		out = append(out, s)
	}
	return out
}

// ── what Quader served ───────────────────────────────────────────────────────

// hfServed is how many requests of each of the format's routes the serving replicas have answered, by "<route> <method>": the sum of
// quader_http_requests_total over every replica that opens the client listener, whatever answered (the route name is the handler label).
type hfServed map[string]float64

var hfRequestLine = regexp.MustCompile(`^quader_http_requests_total\{(.*)\} (\S+)$`)

// hfServedNow reads the counters of every serving replica.
func hfServedNow(t testing.TB) hfServed {
	t.Helper()
	out := hfServed{}
	for _, p := range livePods(t, selServing) {
		code, body := ops(p.Name, "/metrics")
		if code != 200 {
			t.Fatalf("%s :8081/metrics = %d", p.Name, code)
		}
		for _, l := range strings.Split(body, "\n") {
			m := hfRequestLine.FindStringSubmatch(l)
			if m == nil {
				continue
			}
			labels := map[string]string{}
			for _, kv := range strings.Split(m[1], ",") {
				k, v, _ := strings.Cut(kv, "=")
				labels[k] = strings.Trim(v, `"`)
			}
			if !strings.HasPrefix(labels["handler"], "huggingface.") {
				continue
			}
			v, err := strconv.ParseFloat(m[2], 64)
			if err != nil {
				t.Fatalf("%s: %q: %v", p.Name, l, err)
			}
			out[labels["handler"]+" "+labels["method"]] += v
		}
	}
	return out
}

// since is what the replicas answered between before and now; a counter that went down (a replica restarted) fails the test, since its
// requests are lost.
func (after hfServed) since(t testing.TB, before hfServed) hfServed {
	t.Helper()
	out := hfServed{}
	for k, v := range after {
		d := v - before[k]
		if d < 0 {
			t.Fatalf("the counter of %s went down from %v to %v: a replica restarted during the step", k, before[k], v)
		}
		if d > 0 {
			out[k] = d
		}
	}
	return out
}

func (s hfServed) String() string {
	keys := make([]string, 0, len(s))
	for k := range s {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	parts := make([]string, 0, len(keys))
	for _, k := range keys {
		parts = append(parts, fmt.Sprintf("%s=%v", k, s[k]))
	}
	return "{" + strings.Join(parts, ", ") + "}"
}

// ── the files a client wrote ─────────────────────────────────────────────────

// hfFilesScript prints every file below a directory as "== <path relative to it>" and its bytes in base64 on the next line; symbolic
// links (the cache's snapshots point into its blobs) are followed.
func hfFilesScript(dir string) string {
	return "cd " + dir + " && find -L . -type f | LC_ALL=C sort | while read -r f; do echo \"== ${f#./}\"; base64 -w0 \"$f\"; echo; done"
}

// hfFiles reads the output of hfFilesScript: the bytes of each file by its path.
func hfFiles(t testing.TB, out string) map[string][]byte {
	t.Helper()
	files := map[string][]byte{}
	lines := strings.Split(out, "\n")
	for i := 0; i < len(lines); i++ {
		path, ok := strings.CutPrefix(lines[i], "== ")
		if !ok {
			continue
		}
		if i+1 >= len(lines) {
			t.Fatalf("no content after %q", lines[i])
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

// hfSameAsListing reports how each file differs from the commit's listing of the test upstream: the size, and the SHA-256 of an LFS file
// or the git blob SHA-1 of a file in git (R-HF-007); a file the listing lacks is a difference too.
func hfSameAsListing(c hfstub.Commit, files map[string][]byte) []string {
	var diff []string
	for path, b := range files {
		f := hfListed(c, path)
		switch {
		case f == nil:
			diff = append(diff, path+": not in the listing of "+c.SHA)
		case int64(len(b)) != f.Size:
			diff = append(diff, fmt.Sprintf("%s: %d bytes, the listing says %d", path, len(b), f.Size))
		case f.LFS != nil && sha256Hex(b) != f.LFS.SHA256:
			diff = append(diff, fmt.Sprintf("%s: SHA-256 %s, the listing says %s", path, sha256Hex(b), f.LFS.SHA256))
		case f.LFS == nil && gitBlobSHA1(b) != f.OID:
			diff = append(diff, fmt.Sprintf("%s: git blob %s, the listing says %s", path, gitBlobSHA1(b), f.OID))
		}
	}
	sort.Strings(diff)
	return diff
}

func hfListed(c hfstub.Commit, path string) *hfstub.File {
	for i := range c.Files {
		if c.Files[i].Path == path {
			return &c.Files[i]
		}
	}
	return nil
}

// gitBlobSHA1 is the git object name of a file in git: SHA-1("blob <size>\x00" ‖ content), the listing's oid.
func gitBlobSHA1(b []byte) string {
	h := sha1.New() //nolint:gosec // git's object name
	fmt.Fprintf(h, "blob %d\x00", len(b))
	h.Write(b)
	return hex.EncodeToString(h.Sum(nil))
}
