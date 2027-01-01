//go:build integration

package deblocal

import (
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/guided-traffic/quader/internal/formats/deb/control"
	"github.com/guided-traffic/quader/internal/openpgp"
	"github.com/guided-traffic/quader/test/debstub/debgen"
	"github.com/guided-traffic/quader/test/integration/testenv"
)

func (e *env) base() string { return "/api/deb/" + project + "/" + repo + "/" }

func (e *env) get(path, token string, hdr ...string) testenv.Answer {
	e.t.Helper()
	return e.st.Do(e.r, "GET", e.base()+path, token, nil, hdr...)
}

func (e *env) dbNow() time.Time {
	e.t.Helper()
	return time.Unix(e.st.Number(`SELECT extract(epoch from now())::bigint`), 0).UTC()
}

// suiteState is a suite as a unit of the shared index state (R-API-090); debFacts are its Debian member, promoted for the tests.
type suiteState struct {
	Distribution string `json:"unit"`
	ChangeSeq    int64  `json:"changeSeq"`
	PublishedSeq int64  `json:"publishedSeq"`
	Generation   int64  `json:"generation"`
	ReleaseDate  string `json:"publishedAt"`
	State        string `json:"state"`
	Reason       string `json:"reason"`
	SignedBy     []string
	debFacts     `json:"deb"`
}

type debFacts struct {
	// Components are the components the published generation lists (Q-DEB-152).
	Components []string `json:"components"`
	// Release is the release the suite's codename names (Q-VULN-340).
	Release *struct {
		Product, Name, Declared, State string
		Since                          *string
	} `json:"release"`
}

// waitIndex is waitIndexOf for the repository most tests of the area use.
func (e *env) waitIndex(suite string, seq int64) suiteState {
	e.t.Helper()
	return e.waitIndexOf(repo, suite, seq)
}

// waitIndexOf reads a repository's index state with waitFor until the suite published seq (R-DEB-014) and returns the suite's state. After a
// failed build the read answers at once while the retry is due only after the wait's end (Q-API-28600), so a caller has to pause and ask
// again until a time of its own has passed: a number of reads is used up before the retry has run. A read the handler's bound cut, since
// the database did not answer it in time, says nothing about the build either and is asked again.
func (e *env) waitIndexOf(repository, suite string, seq int64) suiteState {
	e.t.Helper()
	const within = 40 * time.Second
	path := "/api/v1/projects/" + project + "/repositories/" + repository + "/index?waitFor=" + suite + ":" + strconv.FormatInt(seq, 10)
	for deadline := time.Now().Add(within); time.Now().Before(deadline); time.Sleep(200 * time.Millisecond) {
		a := e.st.Do(e.r, "GET", path, e.tokA, nil)
		if testenv.CutByBound(a) {
			continue
		}
		if a.Status != 200 {
			e.t.Fatalf("index state = %d %s", a.Status, a.Body)
		}
		var body struct {
			Suites []suiteState `json:"units"`
		}
		if err := json.Unmarshal(a.Body, &body); err != nil {
			e.t.Fatal(err)
		}
		for _, s := range body.Suites {
			if s.Distribution == suite && s.PublishedSeq >= seq {
				return s
			}
		}
	}
	e.t.Logf("suite rows: %s", e.st.Text(`SELECT coalesce(string_agg(suite || ' change=' || change_seq || ' built=' || built_seq || ' ' || state || ' ' || coalesce(reason, ''), '; '), 'none') FROM deb_suites`))
	e.st.Query(`SELECT kind, state, coalesce(error::text, ''), coalesce(target_key, '-') || ' ' || coalesce(dedup_key, '-'), args::text FROM job ORDER BY created_at`, func(rows pgx.Rows) error {
		for rows.Next() {
			var kind, state, errText, key, args string
			if err := rows.Scan(&kind, &state, &errText, &key, &args); err != nil {
				return err
			}
			e.t.Logf("job %s %s %s target %s args %s", kind, state, errText, key, args)
		}
		return rows.Err()
	})
	e.t.Fatalf("suite %s of %s did not publish change %d within %s", suite, repository, seq, within)
	return suiteState{}
}

func seqOf(e *env, a map[string]any, suite string) int64 {
	e.t.Helper()
	for _, x := range a["index"].([]any) {
		m := x.(map[string]any)
		if m["distribution"] == suite {
			return int64(m["changeSeq"].(float64))
		}
	}
	e.t.Fatalf("no index number for %s in %v", suite, a)
	return 0
}

func (e *env) certs() []openpgp.Certificate {
	e.t.Helper()
	a := e.get("signing-key.asc", e.tokA)
	if a.Status != 200 {
		e.t.Fatalf("signing-key.asc = %d %s", a.Status, a.Body)
	}
	cs, err := openpgp.ParseCertificates(a.Body, e.dbNow(), openpgp.DefaultLimits())
	if err != nil {
		e.t.Fatal(err)
	}
	return cs
}

func paragraphs(t *testing.T, b []byte) []control.Paragraph {
	t.Helper()
	r := control.NewReader(bytes.NewReader(b), false)
	var out []control.Paragraph
	for {
		p, err := r.Next()
		if errors.Is(err, io.EOF) {
			return out
		}
		if err != nil {
			t.Fatal(err)
		}
		out = append(out, p)
	}
}

func gunzip(t *testing.T, b []byte) []byte {
	t.Helper()
	zr, err := gzip.NewReader(bytes.NewReader(b))
	if err != nil {
		t.Fatal(err)
	}
	out, err := io.ReadAll(zr)
	if err != nil {
		t.Fatal(err)
	}
	return out
}

// release reads and checks the three release documents of a suite and returns the Release paragraph.
func (e *env) release(suite string) (control.Paragraph, []byte) {
	e.t.Helper()
	dir := "dists/" + suite + "/"
	rel, in, gpg := e.get(dir+"Release", e.tokA), e.get(dir+"InRelease", e.tokA), e.get(dir+"Release.gpg", e.tokA)
	for name, a := range map[string]testenv.Answer{"Release": rel, "InRelease": in, "Release.gpg": gpg} {
		if a.Status != 200 {
			e.t.Fatalf("%s = %d %s", name, a.Status, a.Body)
		}
	}
	certs := e.certs()
	now := e.dbNow()
	text, signer, err := openpgp.VerifyClear(in.Body, certs, now, openpgp.DefaultLimits())
	if err != nil {
		e.t.Fatalf("InRelease does not verify: %v", err)
	}
	if !bytes.Equal(text, rel.Body) {
		e.t.Errorf("the text InRelease signs differs from Release:\n%q\n%q", text, rel.Body)
	}
	if _, err := openpgp.VerifyDetached(rel.Body, gpg.Body, certs, now, openpgp.DefaultLimits()); err != nil {
		e.t.Errorf("Release.gpg does not verify: %v", err)
	}
	if signer == "" {
		e.t.Error("no signer")
	}
	ps := paragraphs(e.t, rel.Body)
	if len(ps) != 1 {
		e.t.Fatalf("Release has %d paragraphs", len(ps))
	}
	return ps[0], rel.Body
}

func releaseDate(t *testing.T, p control.Paragraph) time.Time {
	t.Helper()
	d, err := time.Parse("Mon, 02 Jan 2006 15:04:05 MST", p.Value("Date"))
	if err != nil {
		t.Fatal(err)
	}
	return d
}

// packagesOf reads and returns the Package names of a suite's index through the Release's listing, checking sizes and digests.
func (e *env) packagesOf(suite string, rel control.Paragraph, path string) []control.Paragraph {
	return e.packagesOn(e.r, suite, rel, path)
}

// packagesOn is packagesOf through one replica.
func (e *env) packagesOn(r *testenv.Replica, suite string, rel control.Paragraph, path string) []control.Paragraph {
	e.t.Helper()
	var line string
	for _, l := range strings.Split(rel.Value("SHA256"), "\n") {
		if strings.HasSuffix(l, " "+path) {
			line = l
		}
	}
	if line == "" {
		e.t.Fatalf("Release lists no %s", path)
	}
	f := strings.Fields(line)
	a := e.getOn(r, "dists/"+suite+"/"+path, e.tokA)
	if a.Status != 200 {
		e.t.Fatalf("%s = %d", path, a.Status)
	}
	if strconv.Itoa(len(a.Body)) != f[1] {
		e.t.Errorf("%s: size %d, Release says %s", path, len(a.Body), f[1])
	}
	if sha := fmt.Sprintf("%x", sha256sum(a.Body)); sha != f[0] {
		e.t.Errorf("%s: sha256 %s, Release says %s", path, sha, f[0])
	}
	h := e.getOn(r, "dists/"+suite+"/"+strings.TrimSuffix(path, "Packages.gz")+"by-hash/SHA256/"+f[0], e.tokA)
	if h.Status != 200 || !bytes.Equal(h.Body, a.Body) {
		e.t.Errorf("by-hash of %s = %d", path, h.Status)
	}
	if cc := h.Header.Get("Cache-Control"); cc != "private, max-age=31536000, immutable" {
		e.t.Errorf("by-hash Cache-Control = %q", cc)
	}
	return paragraphs(e.t, gunzip(e.t, a.Body))
}

// R-DEB-010, R-DEB-011, R-DEB-016: an upload is published as a signed generation: InRelease and Release.gpg verify with the repository's
// key, InRelease signs Release byte for byte, Release lists every index file with its size and digest, Packages lists the upload with
// the computed fields, the Date trails the database clock by at least 30 s and equals the Last-Modified of InRelease.
func TestR_DEB_010_AnUploadIsPublishedAsASignedGeneration(t *testing.T) {
	e := newEnv(t)
	body := build(t, "hello", "2.10-3", nil)
	a := e.mustUpload(e.tokA, "hello_2.10-3_amd64.deb", body, 201, []string{"stable"})
	seq := seqOf(e, a, "stable")
	st := e.waitIndex("stable", seq)
	if st.State != "current" || st.Generation < 1 || len(st.SignedBy) != 1 {
		t.Fatalf("state after the wait: %+v", st)
	}
	rel, _ := e.release("stable")
	if rel.Value("Suite") != "stable" || rel.Value("Acquire-By-Hash") != "yes" || rel.Value("Components") != "main" || rel.Value("Origin") != "quader" {
		t.Errorf("Release fields: %v", rel.Fields)
	}
	date := releaseDate(t, rel)
	if now := e.dbNow(); now.Sub(date) < 30*time.Second {
		t.Errorf("the Release Date %s is less than 30 s before the database time %s", date, now)
	}
	in := e.get("dists/stable/InRelease", e.tokA)
	lm, err := http.ParseTime(in.Header.Get("Last-Modified"))
	if err != nil || !lm.Equal(date) {
		t.Errorf("Last-Modified %q does not equal the Date %s", in.Header.Get("Last-Modified"), date)
	}
	if cc := in.Header.Get("Cache-Control"); cc != "private, max-age=0, must-revalidate" {
		t.Errorf("InRelease Cache-Control = %q", cc)
	}
	ps := e.packagesOf("stable", rel, "main/binary-amd64/Packages.gz")
	if len(ps) != 1 || ps[0].Value("Package") != "hello" || ps[0].Value("Filename") != poolHello || ps[0].Value("SHA256") == "" || ps[0].Value("MD5sum") == "" {
		t.Fatalf("Packages: %v", ps)
	}
	if got := ps[0].Value("Size"); got != strconv.Itoa(len(body)) {
		t.Errorf("Size = %s, want %d", got, len(body))
	}
	if _, err := openpgp.VerifyDetached(body, []byte("x"), e.certs(), e.dbNow(), openpgp.DefaultLimits()); err == nil {
		t.Error("a package verified against a foreign signature")
	}
	if a := e.get("dists/stable/main/binary-amd64/Packages", e.tokA); a.Status != 404 {
		t.Errorf("an uncompressed Packages = %d, want 404", a.Status)
	}
	if a := e.get("dists/nosuch/InRelease", e.tokA); a.Status != 404 {
		t.Errorf("an unknown suite = %d", a.Status)
	}
}

// R-DEB-012: the by-hash files of earlier generations stay while retention keeps them, and a later generation has a later Date.
func TestR_DEB_012_EarlierGenerationsStayByHash(t *testing.T) {
	e := newEnv(t)
	a := e.mustUpload(e.tokA, "hello_2.10-3_amd64.deb", build(t, "hello", "2.10-3", nil), 201, []string{"stable"})
	first := e.waitIndex("stable", seqOf(e, a, "stable"))
	rel1, _ := e.release("stable")
	oldHash := ""
	for _, l := range strings.Split(rel1.Value("SHA256"), "\n") {
		if strings.HasSuffix(l, " main/binary-amd64/Packages.gz") {
			oldHash = strings.Fields(l)[0]
		}
	}
	a = e.mustUpload(e.tokA, "hello_2.11-1_amd64.deb", build(t, "hello", "2.11-1", nil), 201, []string{"stable"})
	second := e.waitIndex("stable", seqOf(e, a, "stable"))
	if second.Generation <= first.Generation {
		t.Errorf("generation %d does not follow %d", second.Generation, first.Generation)
	}
	rel2, _ := e.release("stable")
	if !releaseDate(t, rel2).After(releaseDate(t, rel1)) {
		t.Errorf("Date %s does not follow %s", rel2.Value("Date"), rel1.Value("Date"))
	}
	if ps := e.packagesOf("stable", rel2, "main/binary-amd64/Packages.gz"); len(ps) != 2 {
		t.Errorf("the second generation lists %d packages", len(ps))
	}
	if old := e.get("dists/stable/main/binary-amd64/by-hash/SHA256/"+oldHash, e.tokA); old.Status != 200 {
		t.Errorf("the first generation's index by hash = %d", old.Status)
	}
}

// R-DEB-013, R-DEB-014: the deletion of a file is published; after the last file of a suite is deleted a reindex drops the suite.
func TestR_DEB_014_DeleteAndReindex(t *testing.T) {
	e := newEnv(t)
	e.mustUpload(e.tokA, "hello_2.10-3_amd64.deb", build(t, "hello", "2.10-3", nil), 201, []string{"stable"})
	a := e.mustUpload(e.tokA, "hello_2.11-1_amd64.deb", build(t, "hello", "2.11-1", nil), 201, []string{"stable", "testing"})
	e.waitIndex("stable", seqOf(e, a, "stable"))
	e.waitIndex("testing", seqOf(e, a, "testing"))

	if d := e.st.Do(e.r, "DELETE", e.base()+"pool/h/hello/hello_2.10-3_amd64.deb", e.tokA, nil); d.Status != 204 {
		t.Fatalf("delete = %d %s", d.Status, d.Body)
	}
	seq := e.st.Number(`SELECT s.change_seq FROM deb_suites s JOIN repositories r ON r.id = s.repo_id WHERE r.key = $1 AND s.suite = 'stable'`, repo)
	e.waitIndex("stable", seq)
	rel, _ := e.release("stable")
	if ps := e.packagesOf("stable", rel, "main/binary-amd64/Packages.gz"); len(ps) != 1 || ps[0].Value("Version") != "2.11-1" {
		t.Errorf("after the deletion: %v", ps)
	}

	// The last file leaves testing: its generation stays with empty indexes until a reindex drops the suite.
	if a := e.setCoordinates(e.tokA, "pool/h/hello/hello_2.11-1_amd64.deb", [2]string{"stable", "main"}); a.Status != 200 {
		t.Fatalf("move = %d %s", a.Status, a.Body)
	}
	seq = e.st.Number(`SELECT s.change_seq FROM deb_suites s JOIN repositories r ON r.id = s.repo_id WHERE r.key = $1 AND s.suite = 'testing'`, repo)
	e.waitIndex("testing", seq)
	rel, _ = e.release("testing")
	if ps := e.packagesOf("testing", rel, "main/binary-amd64/Packages.gz"); len(ps) != 0 {
		t.Errorf("testing still lists %v", ps)
	}
	r := e.st.Do(e.r, "POST", "/api/v1/projects/"+project+"/repositories/"+repo+"/reindex", e.tokAdmin, nil)
	if r.Status != 202 {
		t.Fatalf("reindex = %d %s", r.Status, r.Body)
	}
	deadline := time.Now().Add(60 * time.Second)
	for time.Now().Before(deadline) {
		if e.get("dists/testing/InRelease", e.tokA).Status == 404 {
			return
		}
		time.Sleep(500 * time.Millisecond)
	}
	t.Error("dists/testing/InRelease still answers after the reindex")
}

// TestR_DEB_014_ARestoredFileIsListedWhereItWasAfterARecalculation: a recalculation takes away a suite whose only file lies in the trash
// can: its index answers 404, the index state does not name it, and neither a change of the repository's settings or keys nor the purge
// of the file brings it back. The file restored, the suite is published again and lists it; the file purged, the next recalculation
// removes the suite. Integration, area deblocal, one generated package of a few hundred bytes, two index generations; about six seconds.
func TestR_DEB_014_ARestoredFileIsListedWhereItWasAfterARecalculation(t *testing.T) {
	e := newEnv(t)
	a := e.mustUpload(e.tokA, "hello_2.10-3_amd64.deb", build(t, "hello", "2.10-3", nil), 201, []string{"testing"})
	e.waitIndex("testing", seqOf(e, a, "testing"))
	api := "/api/v1/projects/" + project + "/repositories/" + repo
	recalculate := func() {
		t.Helper()
		if r := e.st.Do(e.r, "POST", api+"/reindex", e.tokAdmin, nil); r.Status != 202 {
			t.Fatalf("reindex = %d %s", r.Status, r.Body)
		}
	}
	takenAway := func() {
		t.Helper()
		if d := e.st.Do(e.r, "DELETE", e.base()+poolHello, e.tokAdmin, nil); d.Status != 204 {
			t.Fatalf("delete = %d %s", d.Status, d.Body)
		}
		recalculate()
		testenv.WaitFor(t, "the index of testing gone", 30*time.Second, func() bool { return e.get("dists/testing/InRelease", e.tokA).Status == 404 })
		if s := e.st.Do(e.r, "GET", api+"/index", e.tokA, nil); s.Status != 200 || strings.Contains(string(s.Body), "testing") {
			t.Errorf("the index state after the recalculation = %d %s", s.Status, s.Body)
		}
	}
	nothingDue := func(after string) {
		t.Helper()
		if n := e.st.Number(`SELECT count(*) FROM deb_suites WHERE change_seq = built_seq AND published_at IS NULL`); n != 1 {
			t.Errorf("after %s the suite is due for a build or has gone", after)
		}
	}

	takenAway()
	if s := e.save(map[string]any{"deb": map[string]any{"origin": "another"}}); s.Status != 200 {
		t.Fatalf("save = %d %s", s.Status, s.Body)
	}
	nothingDue("a change of the settings")
	op := e.st.Text(`SELECT trash_operation::text FROM items WHERE path = $1 AND trashed_at IS NOT NULL`, poolHello)
	if r := e.st.Do(e.r, "POST", "/api/v1/trash-can/restorations", e.tokAdmin, map[string]any{"operationId": op}); r.Status/100 != 2 {
		t.Fatalf("restore = %d %s", r.Status, r.Body)
	}
	if got := e.coordinates(poolHello); got != "testing/main" {
		t.Fatalf("the restored file is listed in %q", got)
	}
	e.waitIndex("testing", e.changeSeq("testing"))
	rel, _ := e.release("testing")
	if ps := e.packagesOf("testing", rel, "main/binary-amd64/Packages.gz"); len(ps) != 1 || ps[0].Value("Version") != "2.10-3" {
		t.Errorf("after the restore: %v", ps)
	}

	takenAway()
	if k := e.st.Do(e.r, "POST", api+"/signing-keys", e.tokAdmin, map[string]any{"generate": true}); k.Status/100 != 2 {
		t.Fatalf("the next key = %d %s", k.Status, k.Body)
	}
	nothingDue("a change of the keys")
	e.st.Exec(`UPDATE storage_settings SET trash_retention_days = 0 WHERE id = 1`)
	if res, err := e.r.App.Items().PurgeExpiredTrash(t.Context(), false); err != nil || res.Err() != nil {
		t.Fatal(err, res.Err())
	}
	nothingDue("the purge")
	recalculate()
	testenv.WaitFor(t, "the row of testing gone", 30*time.Second, func() bool { return e.st.Number(`SELECT count(*) FROM deb_suites`) == 0 })
}

// R-DEB-014: waitFor on a number above the suite's changeSeq, which no build publishes, answers with the state at once instead of after
// deb.index_wait_max (2 s here, Q-API-628), and a malformed waitFor is refused.
func TestR_DEB_014_WaitForANumberTheSuiteHasNotBeenGivenAnswersAtOnce(t *testing.T) {
	e := newEnv(t)
	a := e.mustUpload(e.tokA, "hello_2.10-3_amd64.deb", build(t, "hello", "2.10-3", nil), 201, []string{"stable"})
	st := e.waitIndex("stable", seqOf(e, a, "stable"))
	start := time.Now()
	r := e.st.Do(e.r, "GET", "/api/v1/projects/"+project+"/repositories/"+repo+"/index?waitFor=stable:"+strconv.FormatInt(st.ChangeSeq+1000, 10), e.tokA, nil)
	if took := time.Since(start); r.Status != 200 || took > 1500*time.Millisecond || !strings.Contains(string(r.Body), `"stable"`) {
		t.Errorf("a wait for a number the suite has not been given: %d after %s: %s", r.Status, took, r.Body)
	}
	if bad := e.st.Do(e.r, "GET", "/api/v1/projects/"+project+"/repositories/"+repo+"/index?waitFor=stable", e.tokA, nil); bad.Status != 422 && bad.Status != 400 {
		t.Errorf("a malformed waitFor = %d", bad.Status)
	}
}

// R-DEB-010: a build that stops between its blob writes and its commit leaves the previous generation served byte for byte; the next
// build publishes.
func TestR_DEB_010_AStoppedBuildLeavesThePreviousGeneration(t *testing.T) {
	e := newEnv(t)
	a := e.mustUpload(e.tokA, "hello_2.10-3_amd64.deb", build(t, "hello", "2.10-3", nil), 201, []string{"stable"})
	e.waitIndex("stable", seqOf(e, a, "stable"))
	before := e.get("dists/stable/InRelease", e.tokA)

	x := e.r.App.DebIndexer()
	if x == nil {
		t.Fatal("no index builder is bound")
	}
	var mu sync.Mutex
	stopped := 0
	// The retry waits until the test has read the index of the stopped build; on a slow runner it publishes before that read otherwise.
	read := make(chan struct{})
	var readOnce sync.Once
	x.BeforeCommit = func(string) error {
		mu.Lock()
		first := stopped == 0
		if first {
			stopped++
		}
		mu.Unlock()
		if first {
			return errors.New("injected fault")
		}
		<-read
		return nil
	}
	t.Cleanup(func() {
		readOnce.Do(func() { close(read) })
		x.BeforeCommit = nil
	})

	a = e.mustUpload(e.tokA, "hello_2.11-1_amd64.deb", build(t, "hello", "2.11-1", nil), 201, []string{"stable"})
	seq := seqOf(e, a, "stable")
	deadline := time.Now().Add(30 * time.Second)
	for time.Now().Before(deadline) {
		mu.Lock()
		n := stopped
		mu.Unlock()
		if n > 0 {
			break
		}
		time.Sleep(200 * time.Millisecond)
	}
	if now := e.get("dists/stable/InRelease", e.tokA); !bytes.Equal(now.Body, before.Body) {
		t.Error("InRelease changed although the build stopped before its commit")
	}
	readOnce.Do(func() { close(read) })
	e.waitIndex("stable", seq) // the retry publishes
	rel, _ := e.release("stable")
	if ps := e.packagesOf("stable", rel, "main/binary-amd64/Packages.gz"); len(ps) != 2 {
		t.Errorf("after the retry the index lists %d packages", len(ps))
	}
}

// R-DEB-016, R-DEB-017: while a next key exists each file verifies with either key alone and is signed by both.
func TestR_DEB_016_CoSignedWhileANextKeyExists(t *testing.T) {
	e := newEnv(t)
	a := e.mustUpload(e.tokA, "hello_2.10-3_amd64.deb", build(t, "hello", "2.10-3", nil), 201, []string{"stable"})
	first := e.waitIndex("stable", seqOf(e, a, "stable"))
	keys := "/api/v1/projects/" + project + "/repositories/" + repo + "/signing-keys"
	if r := e.st.Do(e.r, "POST", keys, e.tokAdmin, map[string]any{"generate": true}); r.Status/100 != 2 {
		t.Fatalf("create next = %d %s", r.Status, r.Body)
	}
	deadline := time.Now().Add(120 * time.Second)
	for time.Now().Before(deadline) {
		st := e.waitIndex("stable", 1)
		if len(st.SignedBy) == 2 && st.Generation > first.Generation {
			break
		}
		time.Sleep(time.Second)
	}
	certs := e.certs()
	if len(certs) != 2 {
		t.Fatalf("signing-key.asc holds %d certificates", len(certs))
	}
	in, gpg, rel := e.get("dists/stable/InRelease", e.tokA), e.get("dists/stable/Release.gpg", e.tokA), e.get("dists/stable/Release", e.tokA)
	now := e.dbNow()
	for i := range certs {
		if _, _, err := openpgp.VerifyClear(in.Body, certs[i:i+1], now, openpgp.DefaultLimits()); err != nil {
			t.Errorf("InRelease with key %d alone: %v", i, err)
		}
		if _, err := openpgp.VerifyDetached(rel.Body, gpg.Body, certs[i:i+1], now, openpgp.DefaultLimits()); err != nil {
			t.Errorf("Release.gpg with key %d alone: %v", i, err)
		}
	}
}

func sha256sum(b []byte) [32]byte { return sha256.Sum256(b) }

// TestR_DEB_014_ASuiteNamesItsReleaseWithItsEndOfLife: the index state names, for a suite whose name is a codename of the end-of-life data,
// the release of Debian it names and whether it is supported on the server's day (bookworm supported, bullseye-security ended), and nothing
// for an own name. The lines are written as the source eol stores them (its import is test/integration/vulnsync's). One upload of a few
// hundred bytes to three suites; about 2 s.
func TestR_DEB_014_ASuiteNamesItsReleaseWithItsEndOfLife(t *testing.T) {
	e := newEnv(t)
	e.st.Exec(`INSERT INTO runtime_eol_line (product, line, release_date, eol_from, latest, codename) VALUES
		('debian', '12', '2023-06-10', '2099-06-30', '12.15', 'Bookworm'), ('debian', '11', '2021-08-14', '2026-08-31', '11.11', 'Bullseye'),
		('ubuntu', '22.04', '2022-04-21', '2099-06-01', '22.04.5', 'Jammy Jellyfish')`)
	suites := []string{"bookworm", "bullseye-security", "internal"}
	a := e.mustUpload(e.tokA, "hello_2.10-3_amd64.deb", build(t, "hello", "2.10-3", nil), 201, suites)
	got := map[string]suiteState{}
	for _, s := range suites {
		got[s] = e.waitIndex(s, seqOf(e, a, s))
	}
	if r := got["bookworm"].Release; r == nil || r.Product != "debian" || r.Name != "Debian 12" || r.Declared != "bookworm" || r.State != "supported" || r.Since != nil {
		t.Errorf("bookworm: %+v", r)
	}
	if r := got["bullseye-security"].Release; r == nil || r.Name != "Debian 11" || r.State != "end_of_life" || r.Since == nil || *r.Since != "2026-08-31" {
		t.Errorf("bullseye-security: %+v", r)
	}
	if r := got["internal"].Release; r != nil {
		t.Errorf("internal names a release: %+v", r)
	}
}

// TestR_DEB_014_ASuiteNamesTheComponentsItsIndexLists: the index state names, per suite, the components its published generation lists, in
// order, which the upload dialog offers (Q-DEB-152): `contrib` and `main` for a file uploaded to both. The package of `all` is listed in the
// index of each architecture of both, and each index is the file its Release names (R-DEB-011). Two uploads of a few hundred bytes; about
// 2 s.
func TestR_DEB_014_ASuiteNamesTheComponentsItsIndexLists(t *testing.T) {
	e := newEnv(t)
	e.mustUpload(e.tokA, "hello_2.10-3_amd64.deb", build(t, "hello", "2.10-3", nil), 201, []string{"stable"}, "main", "contrib")
	all := build(t, "docs", "1.0-1", func(s *debgen.Spec) { s.Architecture = "all" })
	a := e.mustUpload(e.tokA, "docs_1.0-1_all.deb", all, 201, []string{"stable"}, "main", "contrib")
	if got := e.waitIndex("stable", seqOf(e, a, "stable")).Components; !slices.Equal(got, []string{"contrib", "main"}) {
		t.Errorf("components of stable: %v", got)
	}
	rel, _ := e.release("stable")
	for path, want := range map[string]int{
		"main/binary-amd64/Packages.gz": 2, "contrib/binary-amd64/Packages.gz": 2,
		"main/binary-all/Packages.gz": 1, "contrib/binary-all/Packages.gz": 1,
	} {
		if got := e.packagesOf("stable", rel, path); len(got) != want {
			t.Errorf("%s lists %d packages, want %d", path, len(got), want)
		}
	}
}
