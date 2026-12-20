//go:build e2e

package e2e

// The npm part of the load of R-HA-052 and R-HA-059 (WP2.8, E2.11), which the drain and failover scenarios of
// npm_ha_test.go run under:
//
//   - npm ci loops (R-HA-059: eight) of a lockfile of at least 400 packages through npm-all, whose members are
//     npm-local (three packages of this run) and npm-remote (the corpus of the counting test upstream), with quader's
//     cache warm and an empty client cache per iteration (`npm ci --cache <new directory>`);
//   - an npm publish of a new version to npm-local every 10 s;
//   - the k6 npm requests of k6/npm.js through the edge.
//
// npm runs with its default retries. The loops run detached inside the client pods and write one record per command,
// so a kubectl exec that breaks during a fault is never counted as a failed client command, and the output of a
// failed command is kept. docs/developer/e2e.md#drain-and-failover-under-npm-load describes the whole.

import (
	"bufio"
	"crypto/sha512"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/guided-traffic/quader/test/npmstub/corpus"
	"github.com/guided-traffic/quader/test/perfgate"
)

const (
	haSA        = "e2e-npm-ha"
	haCILoops   = 8   // R-HA-059: eight parallel npm ci loops
	haMinLocked = 400 // R-HA-059: a fixture with 400 locked dependencies
	// haK6Rate is the npm share of R-HA-059's 150 requests/s: its 50 % documents and 30 % tarballs (Q-HA-65); the
	// 20 % of NuGet requests are k6/nuget.js at nugetK6Rate (nuget_load_test.go, Q-HA-100).
	haK6Rate = 120
	haRow    = "npm11"
	// haCIEvery is how often each npm ci loop of the HA loads starts a command at most, the loops haCIEvery/haCILoops apart
	// (Q-HA-563): about 0.25 commands a second, a quarter of what the loops ran as fast as the server let them, so the whole
	// load of a leg fits in the CPU a large runner is guaranteed beside its neighbours.
	haCIEvery = 32 * time.Second
	// haBlob1MiBVersion is the version of the blob package whose tarball is 1 MiB (npmHAFixture.blob1MiB), outside k6's tarballs
	haBlob1MiBVersion = "2.0.0"
)

// npmHAFixture is what every scenario's load uses: the tokens, the lockfile project and the input of k6/npm.js.
type npmHAFixture struct {
	fx *npmFixture
	// tokens: two per ci loop, then the publisher's. Each technical token is a subject of the download limits with a budget of
	// its own (R-LIM-001; the class package_read of R-API-016 that first met it, 200 requests/s per token with a burst of 1,000 in
	// 5 s, is removed by Q-LIM-4); one loop asks for 475 tarballs every 2.5 s, so on one token it met that budget in four of ten
	// commands (429, then npm's 10 s retry). A loop alternates its two tokens.
	tokens []string
	// k6 is k6's tokens, of an account of their own (haK6SA): k6 spreads its 120 requests/s over them (haK6Tokens).
	k6      []string
	pkgJSON string
	lock    string
	locked  int
	locals  []string
	k6Input []byte
	// k6InputAll is k6Input with the document of every package the lockfile locks, the blob's and the local
	// packages' (npmLoadOpts.allDocuments, the drain per role, Q-HA-94); allDocuments is their number.
	k6InputAll   []byte
	allDocuments int
	// for the load scripts of R-ARCH-027 (npm_perf_test.go): a 1 MiB and a 50 KiB tarball and the package names
	blob1MiB, small50KiB string
	blobPkg, smallPkg    string
	remoteRoots          []string
}

// haK6Tokens are k6's tokens, every one an account may hold (auth.tokens.max_active_per_principal), of the account haK6SA. k6
// does not slow down when answers stop: while the database holds every request (an OOM kill of the primary held 16 s on
// 2026-11-20, a switchover holds 6 to 9 s) its downloads pile up in flight, and a token held at most the 50 parallel transfers of
// the built-in profile of a technical token then (R-LIM-024; 1,000 since Q-LIM-294), which refused 168 of them when the load ran on three tokens at about 15
// tarballs a second each. The limit stays and the load spreads (decision 17 of the reading of 2026-11-23): on 20 tokens the same
// 45 tarballs a second leave a token 45 in flight after a hold of 20 s.
const (
	haK6Tokens = 20
	haK6SA     = haSA + "-k6"
)

func (h *npmHAFixture) k6Tokens() []string     { return h.k6 }
func (h *npmHAFixture) k6Token() string        { return h.k6[0] }
func (h *npmHAFixture) publisherToken() string { return h.tokens[2*haCILoops] }

var (
	haFxOnce sync.Once
	haFxVal  *npmHAFixture
	haFxErr  error
)

// npmHAFx builds the fixture once per process, in the scatter profile of the npm tests.
func npmHAFx(t *testing.T) *npmHAFixture {
	t.Helper()
	fx := npmFx(t)
	// The HA tests wait for the workers of the profile (quaderSettled: the main worker and the pool vuln); the pool of the mirror tests
	// is not among them, whether a mirror test ran before in this process or not.
	requireMirrorPool(t, false)
	requireScatter(t, fx)
	haFxOnce.Do(func() {
		haFxErr = fmt.Errorf("the fixture did not finish (see the first failure)")
		haFxVal = buildNPMHAFixture(t, fx)
		haFxErr = nil
	})
	if haFxErr != nil {
		t.Fatalf("npm HA fixture: %v", haFxErr)
	}
	return haFxVal
}

type haTarball struct {
	Path      string `json:"path"`
	Size      int    `json:"size"`
	Integrity string `json:"integrity"`
}

func buildNPMHAFixture(t *testing.T, fx *npmFixture) *npmHAFixture {
	start := time.Now()
	h := &npmHAFixture{fx: fx}
	adm := fx.adm
	ensureSA(t, adm, haSA)
	ensurePolicy(t, adm, haSA, []string{npmLocalKey}, [2]any{"sa:" + haSA, []string{"read", "deploy", "delete"}})
	ensurePolicy(t, adm, haSA+"-read", []string{npmRemoteKey, npmAllKey}, [2]any{"sa:" + haSA, []string{"read"}})
	h.tokens = pacedSATokens(t, adm, haSA, 2*haCILoops+1, 6*3600)
	ensureSA(t, adm, haK6SA)
	ensurePolicy(t, adm, haK6SA+"-read", []string{npmLocalKey, npmRemoteKey, npmAllKey}, [2]any{"sa:" + haK6SA, []string{"read"}})
	h.k6 = pacedSATokens(t, adm, haK6SA, haK6Tokens, 6*3600)
	// the policies are in force on every replica within R-AUTHZ-028's bound; the scatter edge spreads the probes
	waitFor(t, "the load's and k6's tokens to read npm-local and npm-all on every replica", 30*time.Second, 500*time.Millisecond, func() bool {
		for i := 0; i < 6; i++ {
			for _, key := range []string{npmLocalKey, npmAllKey} {
				for _, tok := range []string{h.tokens[0], h.k6[0]} {
					if r := adm.withToken(tok).get(npmAddr(key) + "/-/whoami"); r.Status != 200 {
						return false
					}
				}
			}
		}
		return true
	})

	c := newNPMClient(t, fx, haRow, 0)
	c.token = h.tokens[0]
	c.tag = "ha-" + fx.run + "-setup"
	for i := 0; i < 3; i++ {
		name := fmt.Sprintf("@e2e/ha-%s-lib%d", fx.run, i)
		c.publish(name, "1.0.0")
		h.locals = append(h.locals, name)
	}

	// The tarballs of k6's 30 %: nine versions of one local package, 128 KiB to 640 KiB of random bytes, so the tarball is as
	// large as its content and larger than a connection's send buffer (Q-HA-563). Version 2.0.0, 1 MiB, is the perf scripts'
	// and the object-store probe's tarball and not k6's.
	blob := fmt.Sprintf("@e2e/ha-%s-blob", fx.run)
	for i := 0; i < 10; i++ {
		version, size := fmt.Sprintf("1.0.%d", i), 128<<10+i*(64<<10)
		if i == 9 {
			version, size = haBlob1MiBVersion, 1<<20
		}
		dir := c.publishDir(blob, version, "marker:"+blob+"@"+version)
		if r := c.sh(dir, fmt.Sprintf("head -c %d /dev/urandom > data.bin", size)); r.Code != 0 {
			t.Fatalf("writing the content of %s@%s: %s", blob, version, r.Out)
		}
		c.must(dir, c.publishCmd(version)...)
	}
	_, _, doc := fx.versionsOf(t, npmAllKey, blob)
	var tarballs []haTarball
	versions, _ := doc["versions"].(map[string]any)
	for v, raw := range versions {
		dist, _ := raw.(map[string]any)["dist"].(map[string]any)
		u, err := url.Parse(fmt.Sprint(dist["tarball"]))
		if err != nil {
			t.Fatalf("%s@%s: tarball URL %v: %v", blob, v, dist["tarball"], err)
		}
		r := adm.withToken(h.k6Token()).get(u.EscapedPath()).want(t, "tarball of "+blob+"@"+v, 200)
		sum := sha512.Sum512(r.Body)
		integrity := "sha512-" + base64.StdEncoding.EncodeToString(sum[:])
		if integrity != dist["integrity"] {
			t.Fatalf("%s@%s: the tarball's sha512 is %s, the document says %v", blob, v, integrity, dist["integrity"])
		}
		if v == haBlob1MiBVersion {
			h.blob1MiB = u.EscapedPath()
			continue
		}
		tarballs = append(tarballs, haTarball{Path: u.EscapedPath(), Size: len(r.Body), Integrity: integrity})
	}
	sort.Slice(tarballs, func(i, j int) bool { return tarballs[i].Size < tarballs[j].Size })
	if len(tarballs) != 9 || tarballs[0].Size < 128<<10 || tarballs[8].Size > 1<<20 || h.blob1MiB == "" {
		t.Fatalf("the tarballs of %s: %+v, 1 MiB %q", blob, tarballs, h.blob1MiB)
	}
	h.blobPkg = blob
	h.smallPkg = fmt.Sprintf("@e2e/ha-%s-small", fx.run)
	sdir := c.publishDir(h.smallPkg, "1.0.0", "marker:"+h.smallPkg+"@1.0.0")
	if r := c.sh(sdir, fmt.Sprintf("head -c %d /dev/urandom > data.bin", 50<<10)); r.Code != 0 {
		t.Fatalf("writing the content of %s: %s", h.smallPkg, r.Out)
	}
	c.must(sdir, c.publishCmd("1.0.0")...)
	_, _, sdoc := fx.versionsOf(t, npmAllKey, h.smallPkg)
	sdist, _ := sdoc["versions"].(map[string]any)["1.0.0"].(map[string]any)["dist"].(map[string]any)
	su, err := url.Parse(fmt.Sprint(sdist["tarball"]))
	if err != nil {
		t.Fatalf("%s: tarball URL %v", h.smallPkg, sdist["tarball"])
	}
	h.small50KiB = su.EscapedPath()

	// The lockfile project: corpus roots whose closure has at least 400 names minus the three local packages, plus
	// those. `npm install` resolves it through npm-all, writes the lockfile and fills quader's cache: the loops find it
	// warm.
	roots := corpus.Default().Reference(haMinLocked - len(h.locals)).Dependencies
	deps := map[string]string{}
	for name, r := range roots {
		deps[name] = r
	}
	for _, l := range h.locals {
		deps[l] = "1.0.0"
	}
	dir := c.project("ha-fixture", map[string]any{"dependencies": deps})
	c.configure(dir)
	c.must(dir, "install")
	h.pkgJSON = c.read(dir + "/package.json")
	h.lock = c.read(dir + "/package-lock.json")
	var lock struct {
		Packages map[string]struct {
			Resolved string `json:"resolved"`
		} `json:"packages"`
	}
	if err := json.Unmarshal([]byte(h.lock), &lock); err != nil {
		t.Fatalf("the fixture's lockfile: %v", err)
	}
	locals := 0
	lockedNames := map[string]bool{}
	for path, p := range lock.Packages {
		if path == "" {
			continue
		}
		// node_modules/<name> or node_modules/<parent>/node_modules/<name>, <name> scoped or not
		lockedNames[path[strings.LastIndex(path, "node_modules/")+len("node_modules/"):]] = true
		h.locked++
		if strings.Contains(p.Resolved, "/@e2e/ha-"+fx.run+"-lib") {
			locals++
		}
	}
	if h.locked < haMinLocked || locals != len(h.locals) {
		t.Fatalf("the fixture's lockfile locks %d packages (%d of them from npm-local), want at least %d with %d local", h.locked, locals, haMinLocked, len(h.locals))
	}

	// k6's documents: the local packages and the first twenty roots of the remote, by name
	var docs []string
	for _, name := range append(append([]string{}, h.locals...), blob) {
		docs = append(docs, npmAddr(npmAllKey)+"/"+url.PathEscape(name))
	}
	names := sortedKeys(roots)
	h.remoteRoots = names[:min(20, len(names))]
	for _, name := range h.remoteRoots {
		docs = append(docs, npmAddr(npmAllKey)+"/"+url.PathEscape(name))
	}
	h.k6Input, _ = json.Marshal(map[string]any{"documents": docs, "tarballs": tarballs})
	all := []string{npmAddr(npmAllKey) + "/" + url.PathEscape(blob)}
	for _, name := range sortedKeys(lockedNames) {
		all = append(all, npmAddr(npmAllKey)+"/"+url.PathEscape(name))
	}
	h.allDocuments = len(all)
	h.k6InputAll, _ = json.Marshal(map[string]any{"documents": all, "tarballs": tarballs})
	t.Logf("npm HA fixture: %d locked packages (%d local, %d names), %d k6 documents (%d with every locked package's), tarballs of %d to %d bytes, %d tokens and %d of k6, built in %s",
		h.locked, locals, len(lockedNames), len(docs), h.allDocuments, tarballs[0].Size, tarballs[8].Size, len(h.tokens), len(h.k6), time.Since(start).Round(time.Second))
	return h
}

// pacedSATokens revokes the active tokens of a service account (an earlier run's) and mints n new ones. The
// administrator's token has the write budget of R-API-016 (burst 50), which revoking and minting 18 tokens after the
// fixture's other writes exceeds; the client waits out the write class (withPacedWrites).
func pacedSATokens(t testing.TB, adm *api, sa string, n, ttl int) []string {
	t.Helper()
	adm = adm.withPacedWrites()
	send := func(method, path string, body any, want ...int) reply {
		return adm.do(method, path, body).want(t, method+" "+path, want...)
	}
	var l struct {
		Items []struct {
			ID string `json:"id"`
		} `json:"items"`
	}
	send(http.MethodGet, "/api/v1/tokens?owner=sa:"+sa+"&state=active&limit=500", nil, 200).JSON(t, &l)
	for _, it := range l.Items {
		send(http.MethodDelete, "/api/v1/tokens/"+it.ID, nil, 200, 204, 404)
	}
	pruneTechnical(adm, "/api/v1/service-accounts/"+sa)
	var out []string
	for len(out) < n {
		var c technicalCreated
		body := map[string]any{"name": technicalName(), "description": "end-to-end test", "ttlSeconds": ttl, "scope": map[string]any{"inherit": true}}
		send(http.MethodPost, "/api/v1/service-accounts/"+sa+"/technical-tokens", body, 201).JSON(t, &c)
		out = append(out, c.Token)
	}
	return out
}

// ── the loops ────────────────────────────────────────────────────────────────

// ciLoopScript is one npm ci loop: the lockfile install with an empty client cache, again and again until the file
// stop appears, on the loop's two tokens in turn. Each command writes `R ci <start ms> <end ms> <exit status> <n>`;
// the output of a failed one stays. With CI_EVERY_MS set, a command starts at most that often, counted from the start of the
// previous one (npmLoadOpts.ciEvery), and the first after START_AFTER_MS; without it the next starts as soon as the last ended.
const ciLoopScript = `#!/bin/sh
mkdir -p out caches
first="$QUADER_TOKEN"
n=0
begin="$(date +%s%3N)"
while [ ! -e stop ] && [ $(( $(date +%s%3N) - begin )) -lt "${START_AFTER_MS:-0}" ]; do sleep 0.2; done
while [ ! -e stop ]; do
  n=$((n + 1))
  if [ $((n % 2)) -eq 0 ]; then QUADER_TOKEN="$QUADER_TOKEN_ALT"; else QUADER_TOKEN="$first"; fi
  export QUADER_TOKEN
  cache="$(mktemp -d -p "$PWD/caches")"
  start="$(date +%s%3N)"
  npm11 ci --cache "$cache" >"out/$n.log" 2>&1
  rc=$?
  end="$(date +%s%3N)"
  rm -rf "$cache" node_modules
  [ "$rc" -eq 0 ] && rm -f "out/$n.log"
  echo "R ci $start $end $rc $n" >>records
  if [ -n "${CI_EVERY_MS:-}" ]; then
    while [ ! -e stop ] && [ $(( $(date +%s%3N) - start )) -lt "$CI_EVERY_MS" ]; do sleep 0.2; done
  fi
done
echo finished >finished
`

// publishLoopScript publishes version 1.0.<n> of $PKG to npm-local every 10 s, counted from the start of the
// previous publish: `R publish <start ms> <end ms> <exit status> <n> <version>`.
const publishLoopScript = `#!/bin/sh
mkdir -p out
n=0
while [ ! -e stop ]; do
  n=$((n + 1))
  v="1.0.$n"
  start="$(date +%s%3N)"
  printf '{"name":"%s","version":"%s","description":"quader HA load","main":"index.js","license":"MIT"}\n' "$PKG" "$v" >pkg/package.json
  printf 'module.exports = "marker:%s@%s";\n' "$PKG" "$v" >pkg/index.js
  (cd pkg && npm11 publish) >"out/$n.log" 2>&1
  rc=$?
  end="$(date +%s%3N)"
  [ "$rc" -eq 0 ] && rm -f "out/$n.log"
  echo "R publish $start $end $rc $n $v" >>records
  while [ ! -e stop ] && [ $(( $(date +%s%3N) - start )) -lt 10000 ]; do sleep 0.2; done
done
echo finished >finished
`

type npmLoadOpts struct {
	ciLoops int  // npm ci loops; R-HA-059: eight
	publish bool // a publish of a new version to npm-local every 10 s
	k6      bool // the k6 npm requests at haK6Rate
	// allDocuments makes k6 ask for the document of every package the lockfile locks instead of the local packages and
	// twenty corpus roots, so a replaced packages replica renders hundreds of documents again (the drain per role, Q-HA-94).
	allDocuments bool
	// ciEvery, when set, starts each loop's npm ci at most that often instead of as soon as the last one ended, and the loops
	// ciEvery/ciLoops apart, so the loops' rate does not follow the speed of the server (Q-HA-563).
	ciEvery time.Duration
}

// haFullLoad is the npm part of R-HA-059's load, its loops paced (Q-HA-563); the pod-crash scenario of R-HA-052 runs it without k6.
func haFullLoad() npmLoadOpts {
	return npmLoadOpts{ciLoops: haCILoops, publish: true, k6: true, ciEvery: haCIEvery}
}

type npmLoop struct {
	name string
	c    *npmClient
	dir  string
}

type npmLoad struct {
	name    string
	h       *npmHAFixture
	loops   []*npmLoop // the ci loops, then the publish loop
	pubPkg  string
	k6      *k6run
	started time.Time
	ciEvery time.Duration // npmLoadOpts.ciEvery
	ciLoops int           // npmLoadOpts.ciLoops
}

// startNPMLoad starts the loops in the client pods (spread over them) and k6, and returns once each has begun.
func startNPMLoad(t *testing.T, h *npmHAFixture, name string, o npmLoadOpts) *npmLoad {
	t.Helper()
	l := &npmLoad{name: name, h: h, pubPkg: fmt.Sprintf("@e2e/ha-%s-%s-pub", h.fx.run, name), ciEvery: o.ciEvery, ciLoops: o.ciLoops}
	pods := npmClientCount(t)
	for i := 0; i < o.ciLoops; i++ {
		c := newNPMClient(t, h.fx, haRow, i%pods)
		c.token = h.tokens[2*i]
		c.extraEnv = []string{"QUADER_TOKEN_ALT=" + h.tokens[2*i+1]}
		if o.ciEvery > 0 {
			c.extraEnv = append(c.extraEnv, "CI_EVERY_MS="+strconv.FormatInt(o.ciEvery.Milliseconds(), 10),
				"START_AFTER_MS="+strconv.FormatInt(int64(i)*o.ciEvery.Milliseconds()/int64(o.ciLoops), 10))
		}
		c.tag = fmt.Sprintf("ha-%s-%s-ci%d", h.fx.run, name, i)
		dir := c.dir("loop")
		c.sh("/work", `rm -rf "/work/`+c.tag+`" && mkdir -p "`+dir+`"`)
		c.write(dir+"/package.json", h.pkgJSON)
		c.write(dir+"/package-lock.json", h.lock)
		c.configure(dir)
		c.write(dir+"/loop.sh", ciLoopScript)
		l.loops = append(l.loops, &npmLoop{name: fmt.Sprintf("ci%d", i), c: c, dir: dir})
	}
	if o.publish {
		c := newNPMClient(t, h.fx, haRow, 0)
		c.token = h.publisherToken()
		c.registryKey = npmLocalKey
		c.tag = fmt.Sprintf("ha-%s-%s-publish", h.fx.run, name)
		c.extraEnv = []string{"PKG=" + l.pubPkg}
		dir := c.dir("loop")
		c.sh("/work", `rm -rf "/work/`+c.tag+`" && mkdir -p "`+dir+`/pkg"`)
		c.configure(dir + "/pkg")
		c.write(dir+"/loop.sh", publishLoopScript)
		l.loops = append(l.loops, &npmLoop{name: "publish", c: c, dir: dir})
	}
	// registered before the first loop starts: a test that fails while the loops start, or while k6 starts, or before stop leaves no loop
	// running into the next scenario (a loop is detached from the exec session and from the test process)
	t.Cleanup(func() {
		for _, lp := range l.loops {
			touchStop(npmClientPod(t, lp.c.pod), lp.dir+"/stop")
		}
	})
	l.started = time.Now()
	for _, lp := range l.loops {
		// setsid and the redirections detach the loop from the exec session, which ends at once
		if r := lp.c.sh(lp.dir, `setsid nohup sh ./loop.sh </dev/null >loop.log 2>&1 &`); r.Code != 0 {
			t.Fatalf("starting the %s loop: %s", lp.name, r.Out)
		}
	}
	if o.k6 {
		input := h.k6Input
		if o.allDocuments {
			input = h.k6InputAll
		}
		l.k6 = startK6Script(t, "npm-"+name, "npm.js", time.Hour, k6Opts{rate: haK6Rate, prefix: "N ", token: strings.Join(h.k6Tokens(), "\n"), files: map[string][]byte{"npm-fixture.json": input}})
	}
	t.Logf("npm load %s: %d npm ci loops (a command at most every %s, 0s: as soon as the last ended), publish %v, k6 %v, every locked package's document %v", name, o.ciLoops, o.ciEvery, o.publish, o.k6, o.allDocuments)
	return l
}

// touchStop creates the file that ends a loop, trying again when the API server does not answer. A test that fails because
// the control plane was slow must still stop its loops: the next scenario mints new tokens and revokes these, and a loop that
// runs on with a revoked token meets 401 over and over, which trips the rate limit of rejected credentials for the address of
// its pod and fails the commands of the loops that share the pod (R-API-016; seen in the NuGet scenarios, e2e.md finding 2).
func touchStop(pod, path string) {
	for range 6 {
		if _, err := kubectl("-n", cfg.namespace, "exec", pod, "--", "touch", path); err == nil {
			return
		}
		time.Sleep(5 * time.Second)
	}
}

// npmCommand is one command of a loop.
type npmCommand struct {
	Loop    string    `json:"loop"`
	Kind    string    `json:"kind"`
	Start   time.Time `json:"start"`
	End     time.Time `json:"end"`
	Code    int       `json:"code"`
	N       int       `json:"n"`
	Version string    `json:"version,omitempty"`
	Log     string    `json:"log,omitempty"` // the tail of a failed command's output
}

type npmLoadResult struct {
	Name      string
	Commands  []npmCommand
	Published []string // the versions whose publish exited 0
	PubPkg    string
	K6        *npmK6Result
	CIEvery   time.Duration // the loops' pace, 0 when they ran as fast as the server let them
	CILoops   int           // the number of npm ci loops
}

var recordLine = regexp.MustCompile(`^R (ci|publish) (\d+) (\d+) (\d+) (\d+)(?: (\S+))?$`)

// stop ends k6, lets every loop finish the command it is running, and collects the records.
func (l *npmLoad) stop(t *testing.T) npmLoadResult {
	t.Helper()
	res := npmLoadResult{Name: l.name, PubPkg: l.pubPkg, CIEvery: l.ciEvery, CILoops: l.ciLoops}
	if l.k6 != nil {
		k := parseNPMK6(t, l.k6)
		res.K6 = &k
	}
	for _, lp := range l.loops {
		lp.c.sh(lp.dir, "touch stop")
	}
	for _, lp := range l.loops {
		// an npm command that retries waits up to a minute between attempts (fetch-retry-maxtimeout)
		waitFor(t, "the "+lp.name+" loop of "+l.name+" to finish its command", 10*time.Minute, 2*time.Second, func() bool {
			return lp.c.sh(lp.dir, "test -e finished").Code == 0
		})
		sc := bufio.NewScanner(strings.NewReader(lp.c.read(lp.dir + "/records")))
		for sc.Scan() {
			m := recordLine.FindStringSubmatch(sc.Text())
			if m == nil {
				t.Errorf("the %s loop wrote a record the test cannot read: %q", lp.name, sc.Text())
				continue
			}
			s, _ := strconv.ParseInt(m[2], 10, 64)
			e, _ := strconv.ParseInt(m[3], 10, 64)
			code, _ := strconv.Atoi(m[4])
			n, _ := strconv.Atoi(m[5])
			cmd := npmCommand{Loop: lp.name, Kind: m[1], Start: time.UnixMilli(s), End: time.UnixMilli(e), Code: code, N: n, Version: m[6]}
			if code != 0 {
				cmd.Log = tailLines(lp.c.read(fmt.Sprintf("%s/out/%d.log", lp.dir, n)), 30)
			} else if cmd.Kind == "publish" {
				res.Published = append(res.Published, cmd.Version)
			}
			res.Commands = append(res.Commands, cmd)
		}
	}
	noteResult(t, "npm-load-"+l.name, res)
	byKind := map[string][2]int{}
	var slowest time.Duration
	for _, c := range res.Commands {
		k := byKind[c.Kind]
		k[0]++
		if c.Code != 0 {
			k[1]++
		}
		byKind[c.Kind] = k
		slowest = max(slowest, c.End.Sub(c.Start))
	}
	t.Logf("npm load %s: commands (count, failed) %v, slowest %s, %d publishes acknowledged", l.name, byKind, slowest.Round(100*time.Millisecond), len(res.Published))
	return res
}

// allExitZero is R-HA-059's and R-HA-051's client condition: every npm command exits 0 with npm's default retries.
func (r npmLoadResult) allExitZero(t *testing.T) {
	t.Helper()
	if len(r.Commands) == 0 {
		t.Errorf("the npm load %s ran no command", r.Name)
	}
	for _, c := range r.Commands {
		if c.Code != 0 {
			t.Errorf("npm %s (%s, command %d %s) exited %d after %s, started %s:\n%s", c.Kind, c.Loop, c.N, c.Version, c.Code,
				c.End.Sub(c.Start).Round(100*time.Millisecond), c.Start.Format("15:04:05.000"), c.Log)
		}
	}
}

// count says how many commands of a kind (ci, publish) the load ran.
func (r npmLoadResult) count(kind string) int {
	n := 0
	for _, c := range r.Commands {
		if c.Kind == kind {
			n++
		}
	}
	return n
}

// loopsSpan requires that the fault [from, to] met the npm ci loops (loopsMet); the publish loop's overlap is reported only.
func (r npmLoadResult) loopsSpan(t *testing.T, from, to time.Time) {
	t.Helper()
	loopsMet(t, "npm load "+r.Name, "npm ci", "ci", r.CIEvery, r.CILoops, r.Commands, from, to)
}

// loopsMet requires that the fault [from, to] met a load's client loops, the commands of kind, not a gap between their commands. A
// loop that runs as fast as the server lets it is always in a command, so every loop must have met the fault. A paced loop
// (Q-HA-563, Q-HA-572) waits less than its pace between two commands, so a fault at least that long met every loop, and a
// shorter one at least one command of the loops, which start a pace's n-th apart: a fault shorter than that stagger is held from its
// start over one stagger, since a command shorter than the stagger may leave a gap between two loops. The publish and push loops run
// one short command every 10 s, which a fault of a second (a Sentinel failover) may fall between; their overlap is reported.
func loopsMet(t *testing.T, load, command, kind string, every time.Duration, loopCount int, commands []npmCommand, from, to time.Time) {
	t.Helper()
	overlap := map[string]int{}
	loops := map[string]bool{}
	met := 0
	metTo := to
	if every > 0 && loopCount > 0 && to.Sub(from) < every/time.Duration(loopCount) {
		metTo = from.Add(every / time.Duration(loopCount))
	}
	for _, c := range commands {
		if c.Kind == kind {
			loops[c.Loop] = true
		}
		if c.Start.Before(to) && c.End.After(from) {
			overlap[c.Loop]++
		}
		if c.Kind == kind && c.Start.Before(metTo) && c.End.After(from) {
			met++
		}
	}
	if len(loops) == 0 {
		t.Errorf("the %s ran no %s command", load, command)
	}
	if every > 0 && to.Sub(from) < every {
		if met == 0 {
			t.Errorf("no %s command ran between %s and %s (the fault took %s, less than the loops' pace of %s): the fault did not meet the loops",
				command, from.Format("15:04:05"), metTo.Format("15:04:05"), to.Sub(from).Round(time.Second), every)
		}
	} else {
		for loop := range loops {
			if overlap[loop] == 0 {
				t.Errorf("the %s loop ran no command between %s and %s: the fault did not meet it", loop, from.Format("15:04:05"), to.Format("15:04:05"))
			}
		}
	}
	t.Logf("%s: commands per loop that overlapped %s to %s: %v", load, from.Format("15:04:05"), to.Format("15:04:05"), overlap)
}

// installPublished is R-HA-059's "every acknowledged publish installs afterwards": one npm install through npm-all of
// every acknowledged version under an alias, then each alias loads with the marker of its version.
func (r npmLoadResult) installPublished(t *testing.T, h *npmHAFixture) {
	t.Helper()
	if len(r.Published) == 0 {
		t.Errorf("the npm load %s acknowledged no publish", r.Name)
		return
	}
	c := newNPMClient(t, h.fx, haRow, 0)
	c.token = h.tokens[0]
	c.tag = fmt.Sprintf("ha-%s-%s-verify", h.fx.run, r.Name)
	deps, want := map[string]string{}, map[string]string{}
	for _, v := range r.Published {
		alias := "v-" + strings.ReplaceAll(v, ".", "-")
		deps[alias] = "npm:" + r.PubPkg + "@" + v
		want[alias] = "marker:" + r.PubPkg + "@" + v
	}
	dir := c.project("installed", map[string]any{"dependencies": deps})
	c.configure(dir)
	c.must(dir, "install")
	raw, _ := json.Marshal(want)
	js := `const want = JSON.parse(process.argv[1]); const bad = [];
for (const [k, v] of Object.entries(want)) { let got; try { got = String(require(k)); } catch (e) { got = 'error ' + e.message; } if (got !== v) bad.push(k + ': ' + got); }
process.stdout.write(bad.length ? bad.join('\n') : 'ok');`
	if out := c.exec(dir, nil, "node", "-e", js, string(raw)); out.Code != 0 || strings.TrimSpace(out.Out) != "ok" {
		t.Errorf("acknowledged publishes of %s that do not install with their content: %s", r.PubPkg, out.Out)
	}
	t.Logf("%d acknowledged publishes of %s installed with their content", len(r.Published), r.PubPkg)
}

// committedTarballsReadable reads every version the registry lists for the publish loop's package and downloads its
// tarball against its integrity: an item row without its object would answer an error here. It is the client's reading of
// what the publish loop wrote (the upgrade tests' pass condition); the pod crash asks `quader admin storage verify`
// (requireStorageVerified) for every item of the installation.
func (r npmLoadResult) committedTarballsReadable(t *testing.T, h *npmHAFixture) {
	t.Helper()
	versions, _, doc := h.fx.versionsOf(t, npmLocalKey, r.PubPkg)
	acked := map[string]bool{}
	for _, v := range r.Published {
		acked[v] = true
	}
	listed := map[string]bool{}
	vs, _ := doc["versions"].(map[string]any)
	for _, v := range versions {
		listed[v] = true
		dist, _ := vs[v].(map[string]any)["dist"].(map[string]any)
		u, err := url.Parse(fmt.Sprint(dist["tarball"]))
		if err != nil {
			t.Errorf("%s@%s: tarball URL %v", r.PubPkg, v, dist["tarball"])
			continue
		}
		got := h.fx.adm.withToken(h.tokens[0]).get(u.EscapedPath())
		sum := sha512.Sum512(got.Body)
		if got.Status != 200 || "sha512-"+base64.StdEncoding.EncodeToString(sum[:]) != dist["integrity"] {
			t.Errorf("%s@%s is listed but its tarball answers %s with sha512 %x…, want 200 and %v", r.PubPkg, v, got, sum[:6], dist["integrity"])
		}
	}
	for v := range acked {
		if !listed[v] {
			t.Errorf("the acknowledged publish %s@%s is not listed by npm-local", r.PubPkg, v)
		}
	}
	t.Logf("%d versions of %s listed, every tarball read with its integrity (%d acknowledged)", len(versions), r.PubPkg, len(acked))
}

// ── k6 ───────────────────────────────────────────────────────────────────────

type npmK6Line struct {
	At      time.Time
	Status  int
	Replica string
	MS      int
	Kind    string
	Note    string
	Path    string
}

type npmK6Result struct {
	Total       int
	Status      map[string]int // "document 200", "document 304", "tarball 200", ...
	Replicas    map[string]int
	Failures    []npmK6Line
	Bad         int
	Interrupted int
	Lines       []npmK6Line
	First, Last time.Time
	Dropped     float64
}

var npmK6Pattern = regexp.MustCompile(`^N (\d+) (\d+) (\S+) (\d+) (document|tarball) (ok|bad) (\S+)$`)

// parseNPMK6 ends the k6 run with SIGINT and reads its lines. A request cut by the harness's own stop (status 0,
// "context canceled", ending within two seconds of the last request's end) is set aside; every other status 0 is a
// failure. A line carries the request's start, and a tarball can run for seconds before the stop cuts it, so the end
// decides, not the start as in parseK6's short requests.
func parseNPMK6(t *testing.T, k *k6run) npmK6Result { return parseK6Lines(t, k, npmK6Pattern) }

// parseK6Lines is parseNPMK6 for any script whose lines have the shape of k6/npm.js's: the NuGet script's differ in the prefix
// and the kinds (nuget_load_test.go).
func parseK6Lines(t *testing.T, k *k6run, pattern *regexp.Regexp) npmK6Result {
	t.Helper()
	stopK6(t, k)
	r := npmK6Result{Status: map[string]int{}, Replicas: map[string]int{}}
	f, err := os.Open(filepath.Join(k.dir, "console.log"))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	var all []npmK6Line
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 64*1024), 1<<20)
	for sc.Scan() {
		m := pattern.FindStringSubmatch(sc.Text())
		if m == nil {
			continue
		}
		ms, _ := strconv.ParseInt(m[1], 10, 64)
		status, _ := strconv.Atoi(m[2])
		dur, _ := strconv.Atoi(m[4])
		l := npmK6Line{At: time.UnixMilli(ms), Status: status, Replica: m[3], MS: dur, Kind: m[5], Note: m[6], Path: m[7]}
		all = append(all, l)
		if r.First.IsZero() || l.At.Before(r.First) {
			r.First = l.At
		}
		if l.At.After(r.Last) {
			r.Last = l.At
		}
	}
	var stopped time.Time
	for _, l := range all {
		if end := l.At.Add(time.Duration(l.MS) * time.Millisecond); end.After(stopped) {
			stopped = end
		}
	}
	for _, l := range all {
		end := l.At.Add(time.Duration(l.MS) * time.Millisecond)
		if l.Status == 0 && strings.HasSuffix(l.Replica, ":context_canceled") && end.After(stopped.Add(-2*time.Second)) {
			r.Interrupted++
			continue
		}
		r.Lines = append(r.Lines, l)
		r.Total++
		r.Status[fmt.Sprintf("%s %d", l.Kind, l.Status)]++
		ok := (l.Status >= 200 && l.Status < 300 || l.Status == 304) && l.Note == "ok"
		if l.Note == "bad" {
			r.Bad++
		}
		if ok {
			r.Replicas[l.Replica]++
		} else {
			r.Failures = append(r.Failures, l)
		}
	}
	if b, err := os.ReadFile(filepath.Join(k.dir, "summary.json")); err == nil {
		var s struct {
			Dropped float64 `json:"dropped_iterations"`
		}
		_ = json.Unmarshal(b, &s)
		r.Dropped = s.Dropped
	} else {
		t.Errorf("k6 %s wrote no summary.json: %v", k.name, err)
	}
	p99, _ := r.p99(r.First, r.Last.Add(time.Millisecond))
	t.Logf("k6 %s: %d requests over %s, status %v, replicas %v, %d wrong tarballs, %d failures, p99 %s, %d in flight at the stop set aside, dropped iterations %v",
		k.name, r.Total, r.Last.Sub(r.First).Round(time.Second), r.Status, r.Replicas, r.Bad, len(r.Failures), p99, r.Interrupted, r.Dropped)
	return r
}

// warmUpFailures reads the lines k6 has written so far, before a fault is injected, and returns an error that names the requests
// that already broke the load's own condition (only2xx304: a status other than 2xx and 304, a connection error, other bytes than
// were published), with the warm-up's p99, or nil when there is none. A request still in flight has no line yet; one cut by its 45 s
// timeout has. The run keeps going; the caller decides.
func (l *npmLoad) warmUpFailures() error {
	if l.k6 == nil {
		return nil
	}
	f, err := os.Open(filepath.Join(l.k6.dir, "console.log"))
	if err != nil {
		return nil // no line yet: nothing to judge, and startK6Script has already seen the first requests
	}
	defer f.Close()
	var durs []int
	var bad []npmK6Line
	status := map[string]int{}
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 64*1024), 1<<20)
	for sc.Scan() {
		m := npmK6Pattern.FindStringSubmatch(sc.Text())
		if m == nil {
			continue
		}
		ms, _ := strconv.ParseInt(m[1], 10, 64)
		st, _ := strconv.Atoi(m[2])
		dur, _ := strconv.Atoi(m[4])
		line := npmK6Line{At: time.UnixMilli(ms), Status: st, Replica: m[3], MS: dur, Kind: m[5], Note: m[6], Path: m[7]}
		durs = append(durs, dur)
		status[fmt.Sprintf("%s %d", line.Kind, st)]++
		if ok := (st >= 200 && st < 300 || st == 304) && line.Note == "ok"; !ok {
			bad = append(bad, line)
		}
	}
	if len(bad) == 0 {
		return nil
	}
	p99 := time.Duration(perfgate.Percentile(durs, 0.99)) * time.Millisecond
	first := bad
	if len(first) > 4 {
		first = first[:4]
	}
	return fmt.Errorf("%d of %d k6 requests of the warm-up were not 2xx or 304 with the published bytes (%v), p99 %s; first: %+v", len(bad), len(durs), status, p99, first)
}

// stopK6 ends a k6 run with SIGINT, which makes it write its summary.
func stopK6(t *testing.T, k *k6run) {
	t.Helper()
	_ = exec.Command("docker", "kill", "--signal=INT", k.container).Run()
	select {
	case <-k.done:
	case <-time.After(2 * time.Minute):
		t.Fatalf("k6 %s did not stop", k.name)
	}
}

// only2xx304 is the k6 condition of R-HA-059 and R-HA-057: no answer other than 2xx and 304, no connection error
// (k6 does not retry), no tarball with other bytes than were published, and the arrival rate held.
func (r npmK6Result) only2xx304(t *testing.T) {
	t.Helper()
	r.holds(t, haK6Rate, "document 200", "document 304", "tarball 200")
}

// holds is only2xx304 for a script of another rate and other kinds of request: every status in seen must have occurred.
func (r npmK6Result) holds(t *testing.T, rate int, seen ...string) {
	t.Helper()
	secs := r.Last.Sub(r.First).Seconds()
	if secs < 20 {
		t.Errorf("k6 ran for %.0f s, too short to say anything", secs)
	}
	if want := int(0.95 * float64(rate) * secs); r.Total < want {
		t.Errorf("k6 sent %d requests in %.0f s, want at least %d", r.Total, secs, want)
	}
	if len(r.Failures) != 0 {
		first := r.Failures
		if len(first) > 8 {
			first = first[:8]
		}
		t.Errorf("%d of %d k6 requests were not 2xx or 304 with the published bytes: %v; first: %+v", len(r.Failures), r.Total, r.Status, first)
	}
	if r.Dropped != 0 {
		t.Errorf("k6 dropped %v iterations: the load fell behind its rate", r.Dropped)
	}
	for _, s := range seen {
		if r.Status[s] == 0 {
			t.Errorf("k6 did not exercise every kind of request (no %q): %v", s, r.Status)
			break
		}
	}
}

// p99 is the 99th percentile of the duration of the requests started in [from, to), and their number.
func (r npmK6Result) p99(from, to time.Time) (time.Duration, int) { return r.p99Of("", from, to) }

// p99Of is p99 over the requests of one kind (document or tarball); "" is every kind.
func (r npmK6Result) p99Of(kind string, from, to time.Time) (time.Duration, int) {
	var d []time.Duration
	for _, l := range r.Lines {
		if (kind == "" || l.Kind == kind) && !l.At.Before(from) && l.At.Before(to) {
			d = append(d, time.Duration(l.MS)*time.Millisecond)
		}
	}
	if len(d) == 0 {
		return 0, 0
	}
	return perfgate.Percentile(d, 0.99), len(d)
}

// documentsServed counts, per replica, the distinct documents it answered with 200 to requests started at or after from:
// the first 200 of a document on a replica that was not warm is a rendering.
func (r npmK6Result) documentsServed(from time.Time) map[string]int {
	seen := map[string]map[string]bool{}
	for _, l := range r.Lines {
		if l.Kind != "document" || l.Status != 200 || l.At.Before(from) {
			continue
		}
		if seen[l.Replica] == nil {
			seen[l.Replica] = map[string]bool{}
		}
		seen[l.Replica][l.Path] = true
	}
	out := map[string]int{}
	for replica, paths := range seen {
		out[replica] = len(paths)
	}
	return out
}

// distinctDocuments is the number of distinct document paths k6 asked for.
func (r npmK6Result) distinctDocuments() int {
	paths := map[string]bool{}
	for _, l := range r.Lines {
		if l.Kind == "document" {
			paths[l.Path] = true
		}
	}
	return len(paths)
}

// ── misc ─────────────────────────────────────────────────────────────────────

// quaderSettled waits until the release has exactly its api, packages and worker pods, all ready and none terminating, so a
// scenario does not start inside the recovery of the one before.
func quaderSettled(t *testing.T, api, packages, worker int) {
	t.Helper()
	waitFor(t, "the quader pods to settle", 5*time.Minute, 2*time.Second, func() bool {
		ps := podsOf(t, selQuader)
		a, p, w := 0, 0, 0
		for _, pd := range ps {
			if !pd.Ready || pd.Deleting {
				return false
			}
			switch {
			case strings.HasPrefix(pd.Name, "quader-api-"):
				a++
			case strings.HasPrefix(pd.Name, "quader-packages-"):
				p++
			default:
				w++
			}
		}
		return a == api && p == packages && w == worker
	})
}

// replicaMetric reads one series of every quader pod (api, packages and worker).
func replicaMetric(t *testing.T, series string) map[string]float64 {
	t.Helper()
	out := map[string]float64{}
	for _, p := range livePods(t, selQuader) {
		out[p.Name] = metricsOf(t, p.Name)[series]
	}
	return out
}

// deletePackagesPod deletes a packages pod with its grace period, as an operator or a node upgrade does, and returns its name.
func deletePackagesPod(t *testing.T) string {
	t.Helper()
	webs := readyPackagesPods(t)
	if len(webs) == 0 {
		t.Fatal("no ready packages pod to delete")
	}
	kn(t, "delete", "pod", webs[0], "--wait=false")
	return webs[0]
}
