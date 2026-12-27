//go:build integration

package mirror

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/guided-traffic/quader/internal/auth/scope"
	debdata "github.com/guided-traffic/quader/internal/formatdata/deb"
	"github.com/guided-traffic/quader/internal/formats/deb/release"
	"github.com/guided-traffic/quader/internal/meta/postgres"
	"github.com/guided-traffic/quader/internal/mirror"
	"github.com/guided-traffic/quader/internal/openpgp"
	"github.com/guided-traffic/quader/test/debstub"
	"github.com/guided-traffic/quader/test/integration/testenv"
)

// A Debian remote in mode mirror against the counting archive of test/debstub (docs/spec/formats/debian.md "Mirror discovery", R-DEB-024,
// R-REPO-051, R-REPO-052): the replicas are the real stack with the real format and host; the stub runs in the test process on loopback
// HTTP, which the installation admits as an operator would. Every pass runs on one of two worker processes that claim the queue mirror,
// and the clients read through a third, client-serving process.

type debOptions struct {
	include []string
	mirror  settings
	// deb is the member deb.mirror of the repository document; suites default to stable.
	deb map[string]any
	// keys is the armored upstream keys; empty: the key a.
	keys string
	// mode is the stub's switches.
	mode debstub.Mode
}

// debRig is a rig whose upstream is the Debian stub.
type debRig struct {
	*rig
	stub *debstub.Server
	srv  *httptest.Server
	repo string
}

// at is the debRig as the subtest t sees it: its helpers report a failure against t and stop t's goroutine (Q-ARCH-1327).
func (r *debRig) at(t *testing.T) *debRig {
	if r == nil {
		return nil
	}
	c := *r
	c.rig = r.rig.at(t)
	return &c
}

func newDebRig(t *testing.T, o debOptions) *debRig {
	t.Helper()
	stub, err := debstub.New(debstub.Config{})
	if err != nil {
		t.Fatal(err)
	}
	if err := stub.SetMode(o.mode); err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(stub)
	t.Cleanup(srv.Close)
	keys := o.keys
	if keys == "" {
		ring, err := stub.Keyring("a")
		if err != nil {
			t.Fatal(err)
		}
		keys = string(ring)
	}
	mirrorMember := map[string]any{"suites": []string{"stable"}}
	for k, v := range o.deb {
		mirrorMember[k] = v
	}
	var doc map[string]any
	if err := json.Unmarshal([]byte(remoteDocAt(srv.URL+"/debian/", "mirror", o.include, o.mirror, nil)), &doc); err != nil {
		t.Fatal(err)
	}
	doc["deb"] = map[string]any{"upstreamKeys": keys, "mirror": mirrorMember}
	raw, _ := json.Marshal(doc)

	r := &rig{t: t, format: "deb", traf: &traffic{}, url: srv.URL + "/", upstream: srv.URL + "/debian/"}
	st := testenv.NewStack(t, testenv.StackOptions{Name: "mirrorit", Env: append([]string{
		`QUADER_PROXY_OUTBOUND_ADDRESS_POLICY_ALLOW_CIDRS=["127.0.0.1/32"]`,
		"QUADER_PROXY_LOCK_POLL_INTERVAL_MS=50",
		"QUADER_API_RATE_LIMITS_ENABLED=false",
	}, fastJobs...)})
	st.Repository(repoKey, "remote", "deb", string(raw))
	st.Exec(`INSERT INTO mirror_state (repo_id, next_pass_at) SELECT id, now() + interval '1 hour' FROM repositories WHERE key = $1`, repoKey)
	reader, rita := st.User("reader"), st.User("rita")
	st.Bind("admin", rita)
	st.Policy("readers", []string{"read"}, []string{repoKey}, reader)
	r.reader = st.Token(reader, scope.Default())
	r.admin = st.Token(rita, scope.Scope{Inherit: true, Admin: true})
	db, err := postgres.Open(context.Background(), st.DatabaseConfig(), "mirror-it", "web", testenv.Quiet())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(db.Close)
	r.env = &env{t: t, st: st, db: db, store: mirror.NewPGStore(db)}
	r.repoN = st.Number(`SELECT id FROM repositories WHERE key = $1`, repoKey)
	r.dumpOnFailure()
	return &debRig{rig: r, stub: stub, srv: srv, repo: "/api/deb/" + testenv.DefaultProject + "/" + repoKey + "/"}
}

// workers starts the two processes that claim the queue mirror and the web process; the pass may run on either worker.
func (r *debRig) workers() (first, second, web *testenv.Replica) {
	return r.runner("runner-1"), r.runner("runner-2"), r.web("web")
}

// items lists the paths of the files the repository holds below a prefix, sorted.
func (r *debRig) items(prefix string) []string {
	var out []string
	r.st.Query(`SELECT i.path FROM items i JOIN repositories r ON r.id = i.repo_id WHERE r.key = $1 AND i.kind = 'file' AND i.path LIKE $2`, func(rows pgx.Rows) error {
		var p string
		if err := rows.Scan(&p); err != nil {
			return err
		}
		out = append(out, p)
		return nil
	}, repoKey, prefix+"%")
	sort.Strings(out)
	return out
}

// listed returns the Filename values of a plain Packages index of the stub.
func (r *debRig) listed(suite, comp, arch string) []string {
	r.t.Helper()
	resp, err := http.Get(r.srv.URL + "/debian/dists/" + suite + "/" + comp + "/binary-" + arch + "/Packages")
	if err != nil {
		r.t.Fatal(err)
	}
	defer func() { _ = resp.Body.Close() }()
	var sb strings.Builder
	buf := make([]byte, 32<<10)
	for {
		n, err := resp.Body.Read(buf)
		sb.Write(buf[:n])
		if err != nil {
			break
		}
	}
	var out []string
	for _, l := range strings.Split(sb.String(), "\n") {
		if f, ok := strings.CutPrefix(l, "Filename: "); ok {
			out = append(out, f)
		}
	}
	return out
}

// stubRequests counts the requests whose path contains one of the parts.
func (r *debRig) stubRequests(parts ...string) int {
	n := 0
	for _, e := range r.stub.Counts().Entries {
		for _, p := range parts {
			if strings.Contains(e.Path, p) {
				n += e.Count
				break
			}
		}
	}
	return n
}

// install is what apt-get install does through the mirror: the release, the index by its hash and the package file; any answer but 200
// fails the test. It returns the bytes of the package file.
func (r *debRig) install(rep *testenv.Replica, file string) []byte {
	r.t.Helper()
	a := r.st.Do(rep, http.MethodGet, r.repo+file, r.reader, nil)
	if a.Status != http.StatusOK {
		r.t.Fatalf("GET %s: %d %.200s", file, a.Status, a.Body)
	}
	return a.Body
}

// parsedBatch is one committed batch of a parse on one replica: the index path and the paragraphs its batches cover.
type parsedBatch struct {
	path string
	at   int64
}

// batches makes every parse of the replica commit one paragraph a time and returns what reads the batches so far; then is called after
// each one with the parse's context.
func (r *debRig) batches(rep *testenv.Replica, then func(ctx context.Context, b parsedBatch)) func() []parsedBatch {
	r.t.Helper()
	port := rep.App.DebStore()
	if port == nil {
		r.t.Fatal("the replica has no Debian data port")
	}
	var mu sync.Mutex
	var seen []parsedBatch
	port.TuneParses(debdata.ParseTuning{BatchRows: 1, AfterBatch: func(ctx context.Context, path string, at int64) {
		mu.Lock()
		seen = append(seen, parsedBatch{path, at})
		mu.Unlock()
		if then != nil {
			then(ctx, parsedBatch{path, at})
		}
	}})
	return func() []parsedBatch {
		mu.Lock()
		defer mu.Unlock()
		return slices.Clone(seen)
	}
}

// cutPass runs the repository's pass on the worker one until the first paragraph of the pass's second index is committed and a package of
// the first one is stored, and then shuts the worker down as a rollout does. It returns the paths of the two indexes and when the pass
// was made due.
func (r *debRig) cutPass(one *testenv.Replica) (first, second string, t0 time.Time) {
	r.t.Helper()
	stopped := make(chan error, 1)
	seen := r.batches(one, func(ctx context.Context, b parsedBatch) {
		if first == "" {
			first = b.path
		}
		if b.path == first || second != "" {
			return
		}
		second = b.path
		// The first index's packages are fetched beside this parse, which stands still until one of them is stored.
		for ctx.Err() == nil && len(r.items("pool/")) == 0 {
			time.Sleep(10 * time.Millisecond)
		}
		go func() { stopped <- one.Stop() }()
		<-ctx.Done()
	})
	t0 = r.pass(one)
	select {
	case err := <-stopped:
		if err != nil {
			r.t.Fatal(err)
		}
	case <-time.After(passWithin):
		r.t.Fatalf("the pass was not cut in its second index: %v", seen())
	}
	if got := seen(); got[len(got)-1] != (parsedBatch{second, 1}) {
		r.t.Fatalf("the cut worker's batches are %v, want the last one the first paragraph of %s", got, second)
	}
	return first, second, t0
}

// R-DEB-024, Mirror discovery: a pass with the defaults keeps the release, the Packages indexes of main for amd64 and all and every
// package file those indexes list, asks for nothing of contrib or arm64, and the repository then serves a client with the upstream
// stopped. Stable lists no translation; testing's is asserted in TheVersionBoundKeepsTheNewestVersionOfEachNameAcrossTheSuites.
//
// R-DEB-023, R-REPO-053: the pass's worker is shut down in the middle of the second index. By then a package of the first one is stored,
// and the worker that takes the pass over reads the first index no more and the second from the paragraph the cut parse had reached. Both
// workers commit a batch per paragraph; the stub's two indexes hold a few paragraphs each.
func TestR_DEB_024_APassStoresTheScopeAndTheMirrorServesWithTheStubStopped(t *testing.T) {
	r := newDebRig(t, debOptions{})
	web := r.web("web")
	first, second, t0 := r.cutPass(r.runner("runner-1"))
	atCut := len(r.items("pool/"))
	cursor := r.number(`SELECT paragraphs FROM deb_remote_index_generations WHERE repo_id = $1 AND path = $2 AND state = 'pending' AND writer = ''`,
		r.repoN, second)
	const live = `SELECT generation FROM deb_remote_indexes WHERE repo_id = $1 AND path = $2`
	generation, fetched := r.number(live, r.repoN, first), r.stubRequests(path.Dir(first)+"/") // by hash

	two := r.runner("runner-2")
	continued := r.batches(two, nil)
	r.waitPass(t0, "full", "complete", passWithin)
	refetched := r.stubRequests(path.Dir(first)+"/") - fetched

	want := append(r.listed("stable", "main", "amd64"), r.listed("stable", "main", "all")...)
	if len(want) == 0 {
		t.Fatal("the stub lists no package of main")
	}
	t.Run("R-REPO-053 a package is stored while an index is unread", func(t *testing.T) {
		if atCut == 0 || atCut >= len(want) {
			t.Errorf("%d of %d packages are stored at the cut", atCut, len(want))
		}
	})
	t.Run("R-DEB-023 the second worker reads the cut index from its cursor and the first one no more", func(t *testing.T) {
		r := r.at(t)
		got := continued()
		if cursor != 1 || len(got) == 0 || got[0] != (parsedBatch{second, 2}) {
			t.Errorf("the cursor of %s is %d and the second worker's batches are %v, want them to start at paragraph 2", second, cursor, got)
		}
		if slices.ContainsFunc(got, func(b parsedBatch) bool { return b.path == first }) || r.number(live, r.repoN, first) != generation {
			t.Errorf("the second worker parsed %s again: %v", first, got)
		}
		if fetched == 0 || refetched != 0 {
			t.Errorf("%d requests for %s before the cut and %d after it", fetched, first, refetched)
		}
		if !strings.Contains(two.Metrics(t), `quader_deb_remote_index_parses_total{result="continued"} 1`) {
			t.Error("the second worker counts no continued index")
		}
	})
	t.Run("R-DEB-024 every package file of main/binary-amd64 and binary-all is stored", func(t *testing.T) {
		r := r.at(t)
		got := r.items("pool/")
		sort.Strings(want)
		if strings.Join(got, "|") != strings.Join(want, "|") {
			t.Errorf("stored %v, want %v", got, want)
		}
	})
	t.Run("R-DEB-024 the stub saw no request for contrib or arm64", func(t *testing.T) {
		if n := r.stubRequests("/contrib/", "arm64"); n != 0 {
			t.Errorf("%d requests for contrib or arm64: %+v", n, r.stub.Counts().Entries)
		}
	})
	t.Run("R-DEB-024 the rows of the parsed indexes exist", func(t *testing.T) {
		r := r.at(t)
		if n := r.st.Number(`SELECT count(*) FROM deb_remote_entries WHERE repo_id = $1`, r.repoN); n != int64(len(want)) {
			t.Errorf("%d rows for %d files", n, len(want))
		}
	})
	t.Run("R-DEB-024 with the stub stopped, the release, an index by hash and a package file are served", func(t *testing.T) {
		r := r.at(t)
		r.srv.Close()
		rel := r.st.Do(web, http.MethodGet, r.repo+"dists/stable/InRelease", r.reader, nil)
		if rel.Status != http.StatusOK {
			t.Fatalf("InRelease: %d %.200s", rel.Status, rel.Body)
		}
		for _, f := range want {
			if len(r.install(web, f)) == 0 {
				t.Errorf("%s is empty", f)
			}
		}
		// Every variant of an index the release lists is served the way a client asks for it: by its hash.
		text, err := openpgp.ClearText(rel.Body, openpgp.Limits{})
		if err != nil {
			t.Fatal(err)
		}
		parsed, err := release.Parse(text)
		if err != nil {
			t.Fatal(err)
		}
		for _, f := range parsed.Files {
			if !strings.HasPrefix(f.Path, "main/binary-amd64/Packages") && !strings.HasPrefix(f.Path, "main/binary-all/Packages") || strings.Contains(f.Path, "by-hash") {
				continue
			}
			p := "dists/stable/" + path.Dir(f.Path) + "/by-hash/SHA256/" + hex.EncodeToString(f.SHA256[:])
			if a := r.st.Do(web, http.MethodGet, r.repo+p, r.reader, nil); a.Status != http.StatusOK {
				t.Errorf("%s (%s) by hash: %d", f.Path, p, a.Status)
			}
			// APT takes the strongest hash the release lists: the stub lists SHA512 too.
			d, ok := parsed.SHA512[f.Path]
			if !ok {
				t.Errorf("the release lists no SHA512 for %s", f.Path)
				continue
			}
			p = "dists/stable/" + path.Dir(f.Path) + "/by-hash/SHA512/" + d
			if a := r.st.Do(web, http.MethodGet, r.repo+p, r.reader, nil); a.Status != http.StatusOK {
				t.Errorf("%s (%s) by hash: %d", f.Path, p, a.Status)
			}
		}
		for _, f := range r.items("dists/") {
			if a := r.st.Do(web, http.MethodGet, r.repo+f, r.reader, nil); a.Status != http.StatusOK {
				t.Errorf("%s: %d", f, a.Status)
			}
		}
	})
}

// R-DEB-024: with include patterns and one version per name, only the newest version of each name is stored, over two suites; the
// pass keeps each listed variant of testing's English translation by its hashes, and nothing of stable's, whose release lists none. The
// same holds for the files a desktop (dep11) and command-not-found (cnf) ask for: a client gets them with the stub stopped, another
// architecture's are not requested, and a release that lists none is no note.
func TestR_DEB_024_TheVersionBoundKeepsTheNewestVersionOfEachNameAcrossTheSuites(t *testing.T) {
	r := newDebRig(t, debOptions{
		include: []string{"quader-hello", "quader-tools"}, mirror: settings{"maxVersionsPerPackage": 1},
		deb: map[string]any{"suites": []string{"stable", "testing"}},
	})
	one, _, web := r.workers()
	t0 := r.pass(one)
	r.waitPass(t0, "full", "complete", passWithin)

	got := r.items("pool/")
	has := func(sub string) bool {
		for _, p := range got {
			if strings.Contains(p, sub) {
				return true
			}
		}
		return false
	}
	if !has("quader-hello_1.1-1_amd64.deb") || has("quader-hello_1.0-1_") {
		t.Errorf("quader-hello: %v", got)
	}
	if !has("quader-tools_2.1-1_amd64.deb") || has("quader-tools_2.0-1_") {
		t.Errorf("quader-tools: %v", got)
	}
	if has("quader-config") || has("libquader1") {
		t.Errorf("a name no pattern names is stored: %v", got)
	}

	kept := r.items("dists/testing/main/i18n/")
	variants := 0
	rel := r.stubRelease("testing")
	for _, f := range rel.Files {
		if !strings.HasPrefix(f.Path, "main/i18n/Translation-en") || strings.Contains(f.Path, "by-hash") {
			continue
		}
		variants++
		for _, h := range []string{"SHA256/" + hex.EncodeToString(f.SHA256[:]), "SHA512/" + rel.SHA512[f.Path]} {
			if p := "dists/testing/main/i18n/by-hash/" + h; !slices.Contains(kept, p) {
				t.Errorf("%s is not kept as %s: %v", f.Path, p, kept)
			}
		}
	}
	if variants == 0 {
		t.Fatal("testing's release lists no main/i18n/Translation-en")
	}
	if n := len(r.items("dists/stable/main/i18n/")); n != 0 {
		t.Errorf("%d files below stable's i18n, whose release lists none", n)
	}

	t.Run("R-DEB-024 the dep11 and cnf files are served with the stub stopped", func(t *testing.T) {
		r := r.at(t)
		if note := r.text(`SELECT COALESCE(last_pass->>'discoveryNote', '') FROM mirror_state WHERE repo_id = $1`); note != "index_unlisted: dists/stable/main/i18n/Translation-en" {
			t.Errorf("the note of the pass is %q, want the translation stable's release does not list alone", note)
		}
		kept := len(r.items("dists/testing/main/dep11/")) + len(r.items("dists/testing/main/cnf/"))
		r.srv.Close()
		wanted := 0
		for _, f := range rel.Files {
			if !strings.HasPrefix(f.Path, "main/dep11/") && !strings.HasPrefix(f.Path, "main/cnf/") || strings.Contains(f.Path, "arm64") {
				continue
			}
			for _, h := range []string{"SHA256/" + hex.EncodeToString(f.SHA256[:]), "SHA512/" + rel.SHA512[f.Path]} {
				wanted++
				if a := r.st.Do(web, http.MethodGet, r.repo+"dists/testing/"+path.Dir(f.Path)+"/by-hash/"+h, r.reader, nil); a.Status != http.StatusOK {
					t.Errorf("%s as %s: %d", f.Path, h, a.Status)
				}
			}
		}
		if wanted == 0 || kept != wanted {
			t.Errorf("%d files kept below dep11 and cnf, want the %d of amd64 and the icons", kept, wanted)
		}
	})
}

// stubRelease is the stub's release of a suite, parsed.
func (r *debRig) stubRelease(suite string) *release.Release {
	r.t.Helper()
	resp, err := http.Get(r.srv.URL + "/debian/dists/" + suite + "/InRelease")
	if err != nil {
		r.t.Fatal(err)
	}
	defer func() { _ = resp.Body.Close() }()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		r.t.Fatal(err)
	}
	text, err := openpgp.ClearText(body, openpgp.Limits{})
	if err != nil {
		r.t.Fatal(err)
	}
	rel, err := release.Parse(text)
	if err != nil {
		r.t.Fatal(err)
	}
	return rel
}

// R-DEB-024: a second pass with nothing changed sends one conditional request per release document and nothing for an index or a
// package file; after the stub publishes a generation, the next pass stores the new index and the new file.
func TestR_DEB_024_ASecondPassIsQuietAndANewGenerationIsStored(t *testing.T) {
	r := newDebRig(t, debOptions{})
	one, _, _ := r.workers()
	t0 := r.pass(one)
	r.waitPass(t0, "full", "complete", passWithin)

	r.stub.Reset()
	t1 := r.pass(one)
	r.waitPass(t1, "full", "complete", passWithin)
	c := r.stub.Counts()
	if got := c.Total(); got != c.OfKind(debstub.ClassRelease, "") {
		t.Errorf("the second pass sent %d requests, %d of them for release documents: %+v", got, c.OfKind(debstub.ClassRelease, ""), c.Entries)
	}
	if c.OfKind(debstub.ClassRelease, "") != 1 || c.Conditional(debstub.ClassRelease) != 1 {
		t.Errorf("release requests %d, conditional %d, want one each", c.OfKind(debstub.ClassRelease, ""), c.Conditional(debstub.ClassRelease))
	}

	before := len(r.items("pool/"))
	if _, err := r.stub.NewGeneration("stable"); err != nil {
		t.Fatal(err)
	}
	t2 := r.pass(one)
	r.waitPass(t2, "full", "complete", passWithin)
	if after := len(r.items("pool/")); after != before+1 {
		t.Errorf("%d package files after the new generation, want %d", after, before+1)
	}
}

// R-DEB-024, Q-DEB-32: the stub signing with a key that is not in the set fails the pass's discovery and stores nothing new.
func TestR_DEB_024_AReleaseSignedByAnUnknownKeyFailsTheDiscoveryAndStoresNothing(t *testing.T) {
	r := newDebRig(t, debOptions{mode: debstub.Mode{SignWith: []string{"b"}}})
	one, _, _ := r.workers()
	t0 := r.pass(one)
	_ = t0
	testenv.WaitFor(t, "the pass to fail", passWithin, func() bool {
		return strings.HasPrefix(r.text(`SELECT COALESCE(last_error_code, '') FROM mirror_state WHERE repo_id = $1`), "discovery_failed")
	})
	if n := len(r.items("pool/")) + len(r.items("dists/")); n != 0 {
		t.Errorf("%d files stored from an unverified release", n)
	}
	if got := r.text(`SELECT COALESCE(last_error, '') FROM mirror_state WHERE repo_id = $1`); !strings.Contains(got, "signature") {
		t.Logf("last error: %s", got)
	}
}

// R-DEB-024: a pass on one of two workers while clients install through a third process; the sources are kept with sources: true.
func TestR_DEB_024_SourcesAreKeptOnRequestAndClientsInstallDuringThePass(t *testing.T) {
	r := newDebRig(t, debOptions{deb: map[string]any{"sources": true}})
	one, two, web := r.workers()
	_ = two
	t0 := r.pass(one)
	// A client installs while the pass runs: pull-through or the mirror, the answer is the same file.
	files := r.listed("stable", "main", "amd64")
	if a := r.st.Do(web, http.MethodGet, r.repo+files[0], r.reader, nil); a.Status != http.StatusOK {
		t.Fatalf("install during the pass: %d", a.Status)
	}
	r.waitPass(t0, "full", "complete", passWithin)
	var sources []string
	for _, p := range r.items("pool/") {
		if strings.HasSuffix(p, ".dsc") || strings.HasSuffix(p, ".tar.gz") || strings.HasSuffix(p, ".tar.xz") {
			sources = append(sources, p)
		}
	}
	if len(sources) == 0 {
		t.Errorf("no source file stored: %v", r.items("pool/"))
	}
}

// TestProofMirrorServer is the harness of the by-hand proof of the Debian mirror with real APT clients (docs/developer/deb.md, "Proven by
// hand"). It does nothing unless QUADER_DEB_PROOF_DIR names a directory: then it runs a pass, stops the stub, writes the port, a token,
// the stub's key a and the repository path into the directory, and serves until the file "done" appears there.
func TestProofMirrorServer(t *testing.T) {
	dir := os.Getenv("QUADER_DEB_PROOF_DIR")
	if dir == "" {
		t.Skip("QUADER_DEB_PROOF_DIR is not set")
	}
	r := newDebRig(t, debOptions{})
	one, _, web := r.workers()
	t0 := r.pass(one)
	r.waitPass(t0, "full", "complete", passWithin)
	r.srv.Close() // the clients read a mirror whose upstream is gone
	port := web.Addr("default")
	write := func(name, content string) {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	ring, err := r.stub.Keyring("a")
	if err != nil {
		t.Fatal(err)
	}
	write("port", port[strings.LastIndex(port, ":")+1:])
	write("token", r.reader)
	write("key.asc", string(ring))
	write("repo-keyed", r.repo)
	write("ready", "1")
	for deadline := time.Now().Add(25 * time.Minute); time.Now().Before(deadline); time.Sleep(time.Second) {
		if _, err := os.Stat(filepath.Join(dir, "done")); err == nil {
			break
		}
	}
	t.Logf("the requests of the clients that failed:\n%s", logLines(web.Logs.String(), `"status":4`, `"status":5`))
}

// TestR_DEB_024_AMirrorPlansNothingOfAReleasePastItsValidUntilUnlessItIsTaken: a pass notes a suite whose release is past its Valid-Until
// and stores nothing of it, also when the remote never held a release of it, and it goes on with the other suites; with
// deb.acceptExpiredReleases the next pass stores the suite's package (Q-DEB-32, Q-DEB-23060). One package of 1 KB, about 2 s past the stack.
func TestR_DEB_024_AMirrorPlansNothingOfAReleasePastItsValidUntilUnlessItIsTaken(t *testing.T) {
	r := newDebRig(t, debOptions{include: []string{"quader-hello"}, mode: debstub.Mode{ValidUntil: debstub.ValidUntilPassed}})
	one := r.runner("runner-1")
	t0 := r.pass(one)
	r.waitPass(t0, "full", "complete", passWithin)
	if note, _ := r.summary()["discoveryNote"].(string); !strings.Contains(note, "release_expired: stable") {
		t.Errorf("the pass notes %q, want release_expired: stable; %v", note, r.summary())
	}
	if got := r.items("pool/"); len(got) != 0 {
		t.Errorf("stored of a suite past its Valid-Until: %v", got)
	}

	var doc string
	r.st.Query(`SELECT jsonb_set(config, '{deb,acceptExpiredReleases}', 'true')::text FROM repositories WHERE id = $1`,
		func(rows pgx.Rows) error { return rows.Scan(&doc) }, r.repoN)
	r.setDocument(one, doc)
	t1 := r.pass(one)
	r.waitPass(t1, "full", "complete", passWithin)
	if note, _ := r.summary()["discoveryNote"].(string); strings.Contains(note, "release_expired") {
		t.Errorf("with the setting the pass notes %q", note)
	}
	if got := r.items("pool/"); len(got) == 0 {
		t.Error("with the setting the pass stored no package")
	}
}
