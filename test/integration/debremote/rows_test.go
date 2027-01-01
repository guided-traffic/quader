//go:build integration

package debremote

import (
	"context"
	"crypto/sha512"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path"
	"strconv"
	"strings"
	"testing"
	"time"

	debdata "github.com/guided-traffic/quader/internal/formatdata/deb"
	"github.com/guided-traffic/quader/internal/formats"
	debformat "github.com/guided-traffic/quader/internal/formats/deb"
	"github.com/guided-traffic/quader/internal/formats/deb/rows"
	"github.com/guided-traffic/quader/internal/jobs"
	"github.com/guided-traffic/quader/internal/mirror/discover"
	"github.com/guided-traffic/quader/test/debstub"
	"github.com/guided-traffic/quader/test/integration/testenv"
)

// poolFile is a package file of the stub's stable suite: the path a client asks for and the stub's digest.
func (e *denv) poolFile() (path, digest string) {
	e.t.Helper()
	for _, f := range e.stub.Files() {
		if strings.HasPrefix(f.Path, debstub.ArchiveBase+"/pool/main/") && strings.HasSuffix(f.Path, "_amd64.deb") {
			return strings.TrimPrefix(f.Path, debstub.ArchiveBase+"/"), f.SHA256
		}
	}
	e.t.Fatal("the stub has no package file")
	return "", ""
}

// fetchIndexes does what apt-get update does: the release and the index of main/binary-amd64.
func (e *denv) fetchIndexes(repo string) {
	e.t.Helper()
	for _, p := range []string{"InRelease", packages + ".gz"} {
		if a := e.get(repo, suitePath+p); a.Status != http.StatusOK {
			e.t.Fatalf("%s: %s: %d %s", repo, p, a.Status, a.Body)
		}
	}
}

// paragraphs counts the paragraphs of the stub's Packages index of main/binary-amd64 for stable.
func (e *denv) paragraphs(suite string) int {
	e.t.Helper()
	body := e.stubGet(debstub.ArchiveBase + "/dists/" + suite + "/" + packages)
	return strings.Count("\n"+string(body), "\nPackage: ")
}

func TestR_DEB_023_TheRowsOfAnIndexAreParsedAfterAnUpdateAndReplacedWhenItChanges(t *testing.T) {
	e := newEnv(t)
	want := e.paragraphs("stable")
	if want == 0 {
		t.Fatal("the stub's index has no paragraph")
	}
	e.fetchIndexes(rFast)
	id := e.repoID(rFast)
	eventually(t, 10*time.Second, "the rows of main/binary-amd64", func() bool {
		return e.liveRows(id, packages) == int64(want)
	})
	if n := e.st.Number(`SELECT entries FROM deb_remote_indexes WHERE repo_id = $1 AND path = $2`, id, packages); n != int64(want) {
		t.Errorf("deb_remote_indexes says %d entries, want %d", n, want)
	}
	// The stub publishes a new generation whose Packages changed. The client never fetches the index again: the rows follow the
	// release, which the next fetch of the InRelease stores (Q-DEB-36).
	if _, err := e.stub.NewGeneration("stable"); err != nil {
		t.Fatal(err)
	}
	time.Sleep(2500 * time.Millisecond)
	if a := e.get(rFast, suitePath+"InRelease"); a.Status != http.StatusOK {
		t.Fatalf("%d %s", a.Status, a.Body)
	}
	eventually(t, 10*time.Second, "the rows to follow the new release", func() bool {
		return e.liveRows(id, packages) == int64(want+1)
	})
	// R-DEB-033: the runs of deb-remote-parse that replaced the rows are counted.
	if m := e.r.Metrics(t); !strings.Contains(m, `quader_deb_remote_parse_total{outcome="parsed"}`) {
		t.Errorf("no parsed run of deb-remote-parse is counted:\n%s", grepLines(m, "quader_deb_remote_parse_total"))
	}
}

// TestR_DEB_023_AnIndexFetchedByItsHashIsParsed: APT fetches every index by its hash when the release says Acquire-By-Hash, as the
// stub's and Debian's do, here by its SHA-512 as APT 3.0 does; the remote parses the directory's Packages all the same (Q-CUR-162). Before,
// only an index fetched at its plain path was parsed, and a remote APT read had no rows. Integration tier, about 2 s, the stub's index of
// main/binary-amd64.
func TestR_DEB_023_AnIndexFetchedByItsHashIsParsed(t *testing.T) {
	e := newEnv(t)
	want := e.paragraphs("stable")
	if a := e.get(rFast, suitePath+"InRelease"); a.Status != http.StatusOK {
		t.Fatalf("InRelease: %d %s", a.Status, a.Body)
	}
	sum := sha512.Sum512(e.stubGet(debstub.ArchiveBase + "/" + suitePath + packages + ".gz"))
	byHash := path.Dir(packages) + "/by-hash/SHA512/" + hex.EncodeToString(sum[:])
	if a := e.get(rFast, suitePath+byHash); a.Status != http.StatusOK {
		t.Fatalf("%s: %d %.300s", byHash, a.Status, a.Body)
	}
	id := e.repoID(rFast)
	eventually(t, 10*time.Second, "the rows of main/binary-amd64 after a fetch by hash", func() bool {
		return e.liveRows(id, packages) == int64(want)
	})
}

// grepLines returns the lines of text that contain s.
func grepLines(text, s string) string {
	var out []string
	for _, l := range strings.Split(text, "\n") {
		if strings.Contains(l, s) {
			out = append(out, l)
		}
	}
	return strings.Join(out, "\n")
}

func TestR_DEB_022_APackageFileIsVerifiedAgainstTheDigestOfTheParsedIndex(t *testing.T) {
	e := newEnv(t)
	path, digest := e.poolFile()
	e.fetchIndexes(rKeyed)
	id := e.repoID(rKeyed)
	eventually(t, 10*time.Second, "the rows", func() bool { return e.liveRows(e.repoID(rKeyed), "") > 0 })
	if n := e.st.Number(`SELECT count(*) FROM deb_remote_entries WHERE repo_id = $1 AND path = $2`, id, path); n < 1 {
		t.Fatalf("no parsed row lists %s", path)
	}
	e.stub.Reset()
	a := e.get(rKeyed, path)
	if a.Status != http.StatusOK || sum(a.Body) != digest {
		t.Fatalf("%d, %s, want %s", a.Status, sum(a.Body), digest)
	}
	if b := e.get(rKeyed, path); b.Status != http.StatusOK {
		t.Errorf("second read: %d", b.Status)
	}
	if n := e.requests(debstub.ArchiveBase + "/" + path); n != 1 {
		t.Errorf("the stub saw %d requests for the package file, want 1", n)
	}
}

func TestR_DEB_022_APackageFileThatIsNotTheListedOneIsRefusedAndNothingIsStored(t *testing.T) {
	e := newEnv(t)
	path, _ := e.poolFile()
	repo := e.fresh(true)
	e.fetchIndexes(repo)
	eventually(t, 10*time.Second, "the rows", func() bool { return e.liveRows(e.repoID(repo), "") > 0 })
	if err := e.stub.SetMode(debstub.Mode{WrongPackage: []string{"all"}}); err != nil {
		t.Fatal(err)
	}
	a := e.get(repo, path)
	if a.Status != http.StatusBadGateway || a.Code(t) != "upstream_integrity_mismatch" {
		t.Fatalf("%d %s", a.Status, a.Body)
	}
	if n := e.st.Number(`SELECT count(*) FROM items i WHERE i.repo_id = $1 AND i.path = $2`, e.repoID(repo), path); n != 0 {
		t.Errorf("%d items stored for the refused file", n)
	}
}

func TestR_DEB_022_AFileNoParsedIndexListsIsStoredUnverifiedOrRefusedByTheRequirePolicy(t *testing.T) {
	e := newEnv(t)
	path, digest := e.poolFile()
	// No release was read and no row exists: verify-if-available stores the file unverified and counts it.
	if a := e.get(rPlain, path); a.Status != http.StatusOK || sum(a.Body) != digest {
		t.Fatalf("verify-if-available: %d", a.Status)
	}
	if !strings.Contains(e.r.Metrics(t), "quader_deb_unverified_fills_total") {
		t.Error("the unverified fill was not counted")
	}
	// The policy require refuses it, before the upstream is asked.
	e.stub.Reset()
	a := e.get(rRequire, path)
	if a.Status != http.StatusBadGateway || a.Code(t) != "upstream_digest_missing" {
		t.Fatalf("require: %d %s", a.Status, a.Body)
	}
	if n := e.stub.Counts().Total(); n != 0 {
		t.Errorf("the stub saw %d requests for a file the policy refuses", n)
	}
}

// upstreamOf is a discover.Upstream over the stub for the jobs the test runs itself: the engine's background path is the replica's.
type upstreamOf struct{ base *url.URL }

func (u upstreamOf) Base() *url.URL            { return u.base }
func (u upstreamOf) Settings() json.RawMessage { return nil }
func (u upstreamOf) Get(context.Context, *url.URL, string, int64) (*discover.Response, error) {
	return nil, errors.New("not used")
}

func (u upstreamOf) fetch(ctx context.Context, path string) ([]byte, bool, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.base.String()+path, nil)
	if err != nil {
		return nil, false, err
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, false, err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode == http.StatusNotFound {
		return nil, false, nil
	}
	var sb strings.Builder
	buf := make([]byte, 32<<10)
	for {
		n, err := resp.Body.Read(buf)
		sb.Write(buf[:n])
		if err != nil {
			break
		}
	}
	return []byte(sb.String()), true, nil
}

func (u upstreamOf) Document(ctx context.Context, path, _ string) ([]byte, bool, error) {
	return u.fetch(ctx, path)
}

func (u upstreamOf) Artifact(ctx context.Context, path string, _ int64) ([]byte, bool, error) {
	return u.fetch(ctx, path)
}

type backgroundOf struct{ base *url.URL }

func (b backgroundOf) Upstream(context.Context, int64, string) (discover.Upstream, error) {
	return upstreamOf(b), nil
}

func TestR_DEB_023_AnIndexOverTheBoundFailsItsRunAndTheEarlierRowsStay(t *testing.T) {
	e := newEnv(t)
	repo := e.fresh(true)
	// The suite bulk holds the 70,000 paragraphs of the stub's large index.
	for _, p := range []string{"InRelease", "main/binary-amd64/Packages.gz"} {
		if a := e.get(repo, "dists/bulk/"+p); a.Status != http.StatusOK {
			t.Fatalf("%s: %d %s", p, a.Status, a.Body)
		}
	}
	id := e.repoID(repo)
	eventually(t, 60*time.Second, "the rows of the large index", func() bool {
		return e.liveRows(id, "") >= 70000
	})
	e.parsesSettled(id)
	before := e.rows("deb_remote_entries", repo)

	h := e.r.App.FormatHost()
	port, ok := h.FormatData(debformat.ID).(*debdata.Store)
	if !ok {
		t.Fatalf("the data port is %T", h.FormatData(debformat.ID))
	}
	base, _ := url.Parse(e.srv.URL + "/debian/")
	var outcomes []string
	j := &debdata.RemoteJobs{
		Store: port, Fills: backgroundOf{base: base}, Tuning: debdata.ParseTuning{MaxParagraphs: 1000},
		CountParse: func(outcome string) { outcomes = append(outcomes, outcome) },
	}
	args, _ := json.Marshal(debdata.ParseArgs{RepoID: id, Dir: "dists/bulk", Path: "main/binary-amd64/Packages"})
	// R-DEB-033: a run whose rows match the release parses nothing and counts skipped.
	if err := j.RunParse(context.Background(), &jobs.Run{Job: jobs.Job{ID: "it", Args: args}}); err != nil {
		t.Fatalf("a run over parsed rows: %v", err)
	}
	// The index is parsed already; a parse runs when the hash it recorded is not the one the release lists, so the recorded hash is changed.
	e.st.Exec(`UPDATE deb_remote_indexes SET sha256 = decode(repeat('00', 32), 'hex') WHERE repo_id = $1`, id)
	err := j.RunParse(context.Background(), &jobs.Run{Job: jobs.Job{ID: "it", Args: args}})
	if err == nil || !jobs.IsPermanent(err) || !strings.Contains(err.Error(), "too_many_entries") {
		t.Fatalf("RunParse = %v, want a permanent too_many_entries", err)
	}
	if after := e.rows("deb_remote_entries", repo); after != before {
		t.Errorf("the rows are %d after the failed run, were %d", after, before)
	}
	if strings.Join(outcomes, " ") != debdata.ParseSkipped+" "+debdata.ParseFailed {
		t.Errorf("the runs counted %v, want skipped then failed", outcomes)
	}
}

func TestR_DEB_023_TheShadowingCheckAsksTheRowsOfTheScopeAndEnqueuesWhatSettlesIt(t *testing.T) {
	e := newEnv(t)
	h := e.r.App.FormatHost()
	st, ok := h.FormatData(debformat.ID).(debformat.Store)
	if !ok {
		t.Fatalf("the data port is %T", h.FormatData(debformat.ID))
	}
	repo := e.fresh(true)
	id := e.repoID(repo)
	ctx := context.Background()
	scope := func(name string, suites []string, comps ...string) rows.NameScope {
		return rows.NameScope{RepoID: id, Name: name, Suites: suites, Components: comps, Architectures: []string{"amd64"}}
	}
	// Nothing is fetched yet: the answer is undetermined and the fetch and the parse are enqueued through the background path.
	a, err := st.ServesName(ctx, scope("quader-hello", []string{"stable"}, "main"))
	if err != nil || a.Served || a.Known || len(a.Releases) > 0 || len(a.Former) > 0 {
		t.Fatalf("before: %+v %v", a, err)
	}
	if enq, err := st.EnsureParsed(ctx, scope("quader-hello", []string{"stable"}, "main")); err != nil || !enq {
		t.Fatalf("EnsureParsed: %v %v", enq, err)
	}
	// The scope is settled when every index of it that the release lists is parsed (R-DEB-023). A name that an index lists is known
	// as soon as that one index is parsed, while another index of the scope (the architecture-independent one is always in it) may
	// still be queued, so the wait asks about a name nobody lists: it is known only when no index is left to parse.
	eventually(t, 30*time.Second, "the scope to be settled", func() bool {
		a, err := st.ServesName(ctx, scope("no-such-package", []string{"stable"}, "main"))
		return err == nil && a.Known
	})
	if a, err := st.ServesName(ctx, scope("quader-hello", []string{"stable"}, "main")); err != nil || !a.Served || !a.Known {
		t.Errorf("a name the stub lists: %+v %v", a, err)
	}
	if a, err := st.ServesName(ctx, scope("acme-tool", []string{"stable"}, "main")); err != nil || a.Served || !a.Known {
		t.Errorf("a name the stub does not list: %+v %v", a, err)
	}
	// A suite the upstream does not have is recorded absent and settles the scope without a parse.
	if err := e.stub.SetMode(debstub.Mode{NotFound: []string{"testing"}}); err != nil {
		t.Fatal(err)
	}
	if _, err := st.EnsureParsed(ctx, scope("acme-tool", []string{"stable", "testing"}, "main")); err != nil {
		t.Fatal(err)
	}
	eventually(t, 30*time.Second, "the absent suite to be recorded", func() bool {
		a, err := st.ServesName(ctx, scope("acme-tool", []string{"stable", "testing"}, "main"))
		return err == nil && a.Known
	})
	if n := e.st.Number(`SELECT count(*) FROM deb_remote_releases WHERE repo_id = $1 AND dir = 'dists/testing' AND document = 'absent'`, id); n != 1 {
		t.Errorf("absent records = %d", n)
	}

	// The check enqueues the fetch of an unsettled suite at each of its questions while it waits (R-REPO-048, Q-DEB-41). A fetch that
	// failed against the upstream and waits for its retry keeps its run time, whatever the number of questions (EnqueueSpec.KeepRetry):
	// five questions about a repository nothing was fetched through, the job as it was. Milliseconds, no request.
	other := e.repoID(e.fresh(true))
	key := "deb-remote-parse:" + strconv.FormatInt(other, 10) + ":dists/stable:"
	e.st.Exec(`INSERT INTO job (id, kind, queue, state, attempt, max_attempts, run_at, dedup_key, dedup_mode)
		VALUES (gen_random_uuid(), 'deb-remote-parse', 'index', 'queued', 1, 5, now() + interval '1 hour', $1, 'coalesce')`, key)
	runAt := func() int64 {
		return e.st.Number(`SELECT (extract(epoch FROM run_at) * 1000000)::bigint FROM job WHERE dedup_key = $1 AND state = 'queued'`, key)
	}
	before := runAt()
	for range 5 {
		sc := rows.NameScope{RepoID: other, Name: "acme-tool", Suites: []string{"stable"}, Components: []string{"main"}, Architectures: []string{"amd64"}}
		if _, err := st.EnsureParsed(ctx, sc); err != nil {
			t.Fatal(err)
		}
	}
	if after, n := runAt(), e.st.Number(`SELECT count(*) FROM job WHERE dedup_key = $1 AND state = 'queued' AND attempt = 1`, key); after != before || n != 1 {
		t.Errorf("after five checks the retry runs at %d (was %d), %d jobs wait with one attempt; want the run time kept and one job", after, before, n)
	}
	e.st.Exec(`DELETE FROM job WHERE dedup_key = $1`, key)

	t.Run("R-DEB-023 a suite is settled only by records of the address the remote has now", func(t *testing.T) {
		e := e.at(t)
		e.movedNames(repo)
	})

	t.Run("R-DEB-023 an offline remote answers from what it stores", func(t *testing.T) {
		e := e.at(t)
		e.offlineNames()
	})

	t.Run("R-DEB-023 the record of a missing suite is as old as the upstream's answer", func(t *testing.T) {
		e := e.at(t)
		e.askedSuite(st)
	})

	t.Run("R-DEB-023 the names parsed before stay until the parse of a renewed release ended", func(t *testing.T) {
		e := e.at(t)
		e.renewedNames()
	})
}

// askedSuite holds the record of a suite the upstream lacks to the time its 404s were asked (Q-DEB-41, Q-REPO-206350). A record made from the
// negative entries, by a request or by the check's job, carries the time of the answer they remember, and the miss of an offline remote
// makes none. A record counts for the not-found period from its asking, and an invalidation covers one asked before it or within the 5 s a
// replica's clock may differ. Of two records the one asked later stays. Under 1 s, two requests to the stub, no data.
func (e *denv) askedSuite(st debformat.Store) {
	t := e.t
	t.Helper()
	const dir = "dists/testing"
	if err := e.stub.SetMode(debstub.Mode{NotFound: []string{"testing"}}); err != nil {
		t.Fatal(err)
	}
	repo := e.fresh(true)
	id := e.repoID(repo)
	sc := rows.NameScope{RepoID: id, Name: "acme-tool", Suites: []string{"testing"}, Components: []string{"main"}, Architectures: []string{"amd64"}}
	recorded := func() int64 {
		return e.st.Number(`SELECT COALESCE(max((extract(epoch FROM stored_at) * 1000000)::bigint), 0)::bigint FROM deb_remote_releases
			WHERE repo_id = $1 AND dir = $2 AND document = 'absent'`, id, dir)
	}
	forget := func() { e.st.Exec(`DELETE FROM deb_remote_releases WHERE repo_id = $1 AND document = 'absent'`, id) }
	miss := func() {
		t.Helper()
		if a := e.get(repo, dir+"/InRelease"); a.Status != http.StatusNotFound {
			t.Fatalf("%d %.300s", a.Status, a.Body)
		}
	}
	miss()
	answered := time.Now().UnixMicro()
	if at := recorded(); at == 0 || at > answered {
		t.Fatalf("the suite is recorded as of %d, want a time before %d", at, answered)
	}
	forget()
	miss()
	if at := recorded(); at == 0 || at > answered {
		t.Errorf("from the negative entries it is recorded as of %d, want the time of the answer, before %d", at, answered)
	}
	forget()
	if _, err := st.EnsureParsed(t.Context(), sc); err != nil {
		t.Fatal(err)
	}
	eventually(t, 30*time.Second, "the job to record the suite", func() bool { return recorded() != 0 })
	if at := recorded(); at > answered {
		t.Errorf("the job recorded it as of %d, want the time of the answer, before %d", at, answered)
	}
	forget()
	a := e.st.Do(e.r, http.MethodPatch, "/api/v1/projects/"+project+"/repositories/"+repo, e.admin,
		map[string]any{"remote": map[string]any{"availability": map[string]any{"mode": "offline"}}},
		"Content-Type", "application/merge-patch+json", "If-Match", "*")
	if a.Status != http.StatusOK {
		t.Fatalf("set %s offline: %d %s", repo, a.Status, a.Body)
	}
	miss()
	if at := recorded(); at != 0 {
		t.Errorf("the miss of the offline remote recorded the suite as of %d, want no record", at)
	}

	now := time.Now()
	e.st.Exec(`INSERT INTO remote_cache_invalidations (repo_id, prefix, scope, created_at) VALUES ($1, '', 'all', $2)`, id, now.Add(-10*time.Second))
	for _, c := range []struct {
		age   time.Duration // of the asking
		known bool
	}{{10 * time.Minute, false}, {11 * time.Second, false}, {6 * time.Second, false}, {4 * time.Second, true}, {11 * time.Second, true}} {
		if err := st.RecordAbsent(t.Context(), id, dir, e.srv.URL+"/debian/", now.Add(-c.age)); err != nil {
			t.Fatal(err)
		}
		if a, err := st.ServesName(t.Context(), sc); err != nil || a.Served || a.Known != c.known {
			t.Errorf("asked %s before, an invalidation 10 s before: %+v %v, want known %t", c.age, a, err, c.known)
		}
	}
}

// flatName asks the check for the name of a file a remote holds of a flat directory, which no suite is recorded for: it counts for a new name
// in every scope, and a question of stored rows alone, what a virtual repository listed before a change, does not count it, as no virtual
// repository lists it (R-REPO-048, Q-DEB-105270, Q-REPO-205360). Milliseconds, no data of its own.
func (e *denv) flatName(repo, name string) {
	e.t.Helper()
	for _, storedOnly := range []bool{false, true} {
		got := e.st.NameAnswer(e.r, formats.NameQuery{
			Remote: formats.RepoRef{ID: e.repoID(repo), Class: formats.Remote, Format: debformat.ID}, Name: name, StoredOnly: storedOnly,
			ViaSettings: json.RawMessage(`{"suites":["stable"],"components":["main"],"architectures":["amd64"]}`),
		})
		if (got == testenv.NameServed) == storedOnly {
			e.t.Errorf("%s: %s, asked of stored rows alone %v: %s", repo, name, storedOnly, got)
		}
	}
}

// movedNames asks the check of a remote whose suite stable is parsed and whose suite testing is absent at its upstream (Q-DEB-41,
// Q-DEB-45090). A record of another address, or of none, settles neither suite, by statement. After a change of the address the check knows
// nothing until the new upstream answered; that one serves a Release and no InRelease, and the InRelease of the address before does not
// stand in front of it. A stored package file is served meanwhile, and the new address is not asked for it. About 1 s, the stub's releases
// and indexes and one package file.
func (e *denv) movedNames(repo string) {
	t := e.t
	t.Helper()
	id := e.repoID(repo)
	port, ok := e.r.App.FormatHost().FormatData(debformat.ID).(debformat.Store)
	if !ok {
		t.Fatal("the replica has no data port of the Debian format")
	}
	ask := func(suite string) string {
		return e.st.NameAnswer(e.r, formats.NameQuery{
			Remote: formats.RepoRef{ID: id, Class: formats.Remote, Format: debformat.ID}, Name: "no-such-package",
			ViaSettings: json.RawMessage(`{"suites":["` + suite + `"],"components":["main"],"architectures":["amd64"]}`),
		})
	}
	var own any = e.srv.URL + "/debian/"
	for _, c := range []struct {
		of    any
		known bool
	}{{"https://other.example.com/", false}, {nil, false}, {own, true}} {
		e.st.Exec(`UPDATE deb_remote_releases SET upstream = $2 WHERE repo_id = $1`, id, c.of)
		for _, suite := range []string{"stable", "testing"} {
			// The data port's question, which queues no fetch that would write the records anew.
			sc := rows.NameScope{RepoID: id, Name: "no-such-package", Suites: []string{suite}, Components: []string{"main"}, Architectures: []string{"amd64"}}
			if a, err := port.ServesName(t.Context(), sc); err != nil || a.Served || a.Known != c.known {
				t.Errorf("the suite %s with a record of the address %v: %+v %v, want known %v", suite, c.of, a, err, c.known)
			}
		}
	}

	e.st.NamesAfterHeader(e.r, e.admin, repo, func() string {
		sc := rows.NameScope{RepoID: id, Name: "no-such-package", Suites: []string{"testing"}, Components: []string{"main"}, Architectures: []string{"amd64"}}
		if a, err := port.ServesName(t.Context(), sc); err != nil || a.Served || !a.Known {
			return testenv.NameUnknown
		}
		return testenv.NameNotServed
	})

	second := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/InRelease") {
			http.NotFound(w, r)
			return
		}
		if strings.HasSuffix(r.URL.Path, ".deb") {
			t.Errorf("the new address was asked for the stored package file %s", r.URL.Path)
		}
		e.stub.ServeHTTP(w, r)
	}))
	t.Cleanup(second.Close)
	file, digest := e.poolFile()
	if a := e.get(repo, file); a.Status != http.StatusOK || sum(a.Body) != digest {
		t.Fatalf("a package file: %d %.300s", a.Status, a.Body)
	}
	e.st.MoveUpstream(e.r, e.admin, repo, second.URL+"/debian/")
	if a := e.get(repo, file); a.Status != http.StatusOK || sum(a.Body) != digest {
		t.Errorf("the stored package file while the index is absent: %d %.300s", a.Status, a.Body)
	}
	for _, suite := range []string{"stable", "testing"} {
		if got := ask(suite); got != testenv.NameUnknown {
			t.Errorf("the suite %s once another address is stored: %s, want %s", suite, got, testenv.NameUnknown)
		}
	}
	eventually(t, 30*time.Second, "the suite stable to be settled by the new address's Release", func() bool { return ask("stable") == testenv.NameNotServed })
	if got := e.st.Text(`SELECT string_agg(document, ' ' ORDER BY document) FROM deb_remote_releases WHERE repo_id = $1 AND dir = 'dists/stable'`, id); got != rows.DocRelease {
		t.Errorf("the documents recorded of dists/stable: %q, want the new address's Release alone", got)
	}
}

// offlineNames asks the format's shadowing check of remotes that are offline, for a virtual repository of the suites stable and testing
// (R-DEB-023, Q-DEB-300, Q-DEB-301). One stores nothing and one the release alone: no name is served, and a generation that is being
// written makes the answer unknown. The others store an index whose rows are gone (by statement, the state before a parse): one holds the
// package's file, which serves the name; at the other a name is unknown until the parse, which needs no request, although nothing is
// stored of testing, and then the names the index lists are served and no other. About 1 s, the stub's release, index and one package
// file.
func (e *denv) offlineNames() {
	t := e.t
	t.Helper()
	ctx := context.Background()
	host := e.r.App.FormatHost()
	offline := func(repo string) int64 {
		t.Helper()
		a := e.st.Do(e.r, http.MethodPatch, "/api/v1/projects/"+project+"/repositories/"+repo, e.admin,
			map[string]any{"remote": map[string]any{"availability": map[string]any{"mode": "offline"}}},
			"Content-Type", "application/merge-patch+json", "If-Match", "*")
		if a.Status != http.StatusOK {
			t.Fatalf("set %s offline: %d %s", repo, a.Status, a.Body)
		}
		return e.repoID(repo)
	}
	ask := func(id int64, name string) string {
		t.Helper()
		a, err := formats.RemoteCapabilities(debformat.ID).Names.ServesName(ctx, host, formats.NameQuery{
			Remote: formats.RepoRef{ID: id}, Name: name, Offline: true,
			ViaSettings: json.RawMessage(`{"suites":["stable","testing"],"components":["main"],"architectures":["amd64"]}`),
		})
		switch {
		case err != nil:
			t.Fatal(err)
		case a.Served:
			return "served"
		case a.Known:
			return "not served"
		}
		return "unknown"
	}
	want := func(when string, id int64, name, answer string) {
		t.Helper()
		if got := ask(id, name); got != answer {
			t.Errorf("%s, %s: %s, want %s", when, name, got, answer)
		}
	}

	// The case above left the suite testing answering 404; here it is one the stub has and the remotes never read.
	if err := e.stub.SetMode(debstub.Mode{}); err != nil {
		t.Fatal(err)
	}
	pool, _ := e.poolFile()
	pkg, _, _ := strings.Cut(path.Base(pool), "_")
	empty, release, held, stored := e.fresh(true), e.fresh(true), e.fresh(true), e.fresh(true)
	for repo, p := range map[string]string{release: suitePath + "InRelease", held: pool} {
		if a := e.get(repo, p); a.Status != http.StatusOK {
			t.Fatalf("%s: %d %.300s", p, a.Status, a.Body)
		}
	}
	e.fetchIndexes(held)
	e.fetchIndexes(stored)
	id := e.repoID(stored)
	eventually(t, 10*time.Second, "the rows of main/binary-amd64", func() bool { return e.liveRows(id, packages) > 0 })
	for _, repo := range []string{release, held, stored} {
		e.parsesSettled(e.repoID(repo))
	}
	offline(stored)
	emptyID, releaseID, heldID := offline(empty), offline(release), offline(held)
	e.st.Exec(`DELETE FROM deb_remote_indexes WHERE repo_id = ANY($1::bigint[])`, []int64{id, heldID})
	e.stub.Reset()

	want("nothing stored", emptyID, pkg, "not served")
	if n := e.st.Number(`SELECT count(*) FROM job WHERE dedup_key LIKE 'deb-remote-parse:' || $1::bigint || ':%'`, emptyID); n != 0 {
		t.Errorf("%d parses queued for an offline remote that stores nothing", n)
	}
	want("the release alone", releaseID, pkg, "not served")
	e.st.Exec(`WITH i AS (INSERT INTO deb_remote_indexes (repo_id, dir, path, entries, generation, last_generation)
		VALUES ($1, 'dists/stable', $2, 0, 0, 1) RETURNING repo_id, dir, path)
		INSERT INTO deb_remote_index_generations (repo_id, dir, path, generation, state, sha256, file)
		SELECT repo_id, dir, path, 1, 'pending', decode(repeat('00', 32), 'hex'), path || '.xz' FROM i`, releaseID, packages)
	want("a generation being written", releaseID, pkg, "unknown")
	want("a held file", heldID, pkg, "served")

	want("a stored index not parsed", id, "acme-tool", "unknown")
	want("a stored index not parsed", id, pkg, "unknown")
	eventually(t, 10*time.Second, "the parse of the stored index", func() bool { return ask(id, "acme-tool") == "not served" })
	want("a parsed index", id, pkg, "served")
	if n := e.stub.Counts().Total(); n != 0 {
		t.Errorf("the offline remotes sent %d requests to the stub", n)
	}
}
