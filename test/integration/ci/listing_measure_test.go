//go:build integration

package ci

import (
	"bufio"
	"crypto/sha256"
	"encoding/json"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/test/integration/testenv"
	"github.com/guided-traffic/quader/test/oidcstub"
)

// TestMeasureBoundCITokenListing is a measurement, not a test (CLAUDE.md, "Tests stay runnable"): what a CI token whose mapping is
// bound to the triggering user (R-CI-024, Q-AUTHZ-422, Q-AUTHZ-424) costs a listing of a large repository, against the same mapping
// unbound and against the user's own token, each listed 51 times. The repository is a generic one of 3,000 file rows of one byte,
// listed through /files/ in one page; every subject reads it through the same policy. It runs only with QUADER_TEST_MEASURE_CI_LISTING
// set and writes the medians to the log, which docs/developer/ci-federation.md keeps:
//
//	QUADER_TEST_MEASURE_CI_LISTING=1 test/integration/run.sh -run TestMeasureBoundCITokenListing -v ./test/integration/ci/
//
// The authorization checks are counted by a build that counts every block of internal/authz (atomic coverage counters, which slow
// what they count, so that run reports no time): the test runs its own binary four times, a baseline and one more listing of each
// subject, and subtracts the baseline's profile from each: the calls of the evaluator, and the triggering user's own decisions.
//
//	QUADER_TEST_MEASURE_CI_LISTING=1 test/integration/run.sh -covermode=atomic \
//	  -coverpkg=github.com/guided-traffic/quader/internal/authz -run TestMeasureBoundCITokenListing -v ./test/integration/ci/
func TestMeasureBoundCITokenListing(t *testing.T) {
	if os.Getenv("QUADER_TEST_MEASURE_CI_LISTING") == "" {
		t.Skip("a measurement: set QUADER_TEST_MEASURE_CI_LISTING=1")
	}
	counted, child := os.LookupEnv(countedSubject)
	if testing.CoverMode() == "atomic" && !child {
		countChecks(t)
		return
	}
	const files, rounds, repo = 3000, 51, "generic-big"
	d := startDouble(t, oidcstub.Config{Audience: testenv.BrowserOrigin})
	secret := testenv.WriteFile(t, t.TempDir(), "gitlab-login-secret", "gitlab-login-secret")
	e := newEnv(t, options{env: []string{
		"QUADER_SERVER_BASE_URL=" + testenv.BrowserOrigin,
		`QUADER_AUTH_OIDC_PROVIDERS={"gitlab-login":{"display_name":"GitLab","issuer":` + strconv.Quote(d.stub.Issuer()) +
			`,"client_id":"quader","client_secret_file":` + strconv.Quote(secret) + `}}`,
	}})
	x := &xenv{env: e, d: d, xlog: &xlog{}}
	st := e.stack
	st.Repository(repo, "local", "generic", "")
	st.Policy("big-read", []string{"read"}, []string{repo})
	st.Policy("alice-big-read", []string{"read"}, []string{repo}, testenv.Person{ID: e.aliceID, Name: "alice", Kind: "user"})
	e.exec(`INSERT INTO user_identity (user_id, provider_id, issuer, subject, linked_at) VALUES ($1::uuid, 'gitlab-login', $2, '42', now())`,
		e.aliceID, d.stub.Issuer())

	a := x.web("web-a")
	x.issuer(a)
	read := map[string]any{"policies": []string{"big-read"}}
	x.addMapping(a, mapping("unbound", 20, eq("environment", "staging"), read))
	x.addMapping(a, mapping("bound", 10, eq("environment", "production"),
		map[string]any{"policies": []string{"big-read"}, "triggeringUser": map[string]any{"loginProvider": "gitlab-login"}}))

	// The rows a listing reads, of one blob of one byte: 3,000 deploys took minutes on a loaded host and measured nothing of the listing.
	sum := sha256.Sum256([]byte("x"))
	e.exec(`INSERT INTO blobs (sha256, sha1, md5, sha512, size) VALUES ($1, $2, $3, $4, 1)`, sum[:], make([]byte, 20), make([]byte, 16), make([]byte, 64))
	e.exec(`INSERT INTO items (repo_id, path, parent_path, kind, blob_sha256, size)
	        SELECT r.id, 'f-' || lpad(g::text, 5, '0') || '.txt', '', 'file', $1, 1 FROM repositories r, generate_series(1, $2::int) g WHERE r.key = $3`,
		sum[:], files, repo)

	// The jobs differ by their environment: another project_id than the job's other project claims is a fork's pipeline (R-CI-012).
	job := func(environment string) string {
		return wantToken(t, x.exchange(a, x.mint(oidcstub.MintOptions{Claims: map[string]any{"environment": environment, "user_id": "42"}}))).Token
	}
	subjects := []struct{ name, token string }{
		{"user alice", e.alicePAT}, {"CI token, unbound", job("staging")}, {"CI token, bound to alice", job("production")},
	}
	list := func(token string) (rows, pages int) {
		next := ""
		for {
			path := "/files/it/" + repo + "/?limit=10000"
			if next != "" {
				path += "&cursor=" + url.QueryEscape(next)
			}
			r := st.Do(a, "GET", path, token, nil, "Accept", "application/json")
			if r.Status != 200 {
				t.Fatalf("listing answered %d\n%s", r.Status, r.Body)
			}
			var page struct {
				Items      []json.RawMessage `json:"items"`
				NextCursor *string           `json:"nextCursor"`
			}
			if err := json.Unmarshal(r.Body, &page); err != nil {
				t.Fatal(err)
			}
			rows, pages = rows+len(page.Items), pages+1
			if page.NextCursor == nil {
				return rows, pages
			}
			next = *page.NextCursor
		}
	}
	for _, s := range subjects {
		if rows, pages := list(s.token); rows != files {
			t.Fatalf("%s lists %d rows in %d pages, want %d", s.name, rows, pages, files)
		}
	}

	if child {
		if i, err := strconv.Atoi(counted); err == nil {
			list(subjects[i].token)
		}
		return
	}
	took := make([][]time.Duration, len(subjects))
	for range rounds {
		for i, s := range subjects {
			t0 := time.Now()
			list(s.token)
			took[i] = append(took[i], time.Since(t0))
		}
	}
	_, pages := list(e.alicePAT)
	for i, s := range subjects {
		slices.Sort(took[i])
		med := took[i][len(took[i])/2]
		t.Logf("%-26s %d rows in %d pages: median %s, min %s, max %s; %.1f µs a row",
			s.name, files, pages, med.Round(time.Millisecond), took[i][0].Round(time.Millisecond),
			took[i][len(took[i])-1].Round(time.Millisecond), float64(med.Microseconds())/files)
	}
}

// countedSubject names, in a child of countChecks, the subject whose listing it adds to the baseline: none, 0, 1 or 2.
const countedSubject = "QUADER_TEST_MEASURE_CI_LISTING_SUBJECT"

// countChecks counts the authorization checks of one whole listing of each subject: the test's binary runs the measurement again as a
// baseline and once per subject with that subject's listing added, each writing the counts of every block of internal/authz, and the
// difference to the baseline is the listing's. It reports the evaluator's calls (`evaluateWith` of decide.go: the folder's decision
// and each row's, the triggering user's own included), the bound's questions (`userAllows` of ci.go, also asked of an unbound
// contribution) and the triggering user's own decisions (its memo's misses). The runtime's counter API refuses a test binary, whose
// coverage meta data the runtime does not hold, hence the runs.
func countChecks(t *testing.T) {
	root, err := filepath.Abs("../../..")
	if err != nil {
		t.Fatal(err)
	}
	// A function's first block starts on the line after its declaration.
	keys := []string{
		"decide.go:" + strconv.Itoa(lineOf(t, filepath.Join(root, "internal/authz/decide.go"), "func (e *Engine) evaluateWith(")+1),
		"ci.go:" + strconv.Itoa(lineOf(t, filepath.Join(root, "internal/authz/ci.go"), "func (e *Engine) userAllows(")+1),
		"ci.go:" + strconv.Itoa(lineOf(t, filepath.Join(root, "internal/authz/ci.go"), "\tuc := coord")),
	}
	dir := t.TempDir()
	run := func(subject string) map[string]int64 {
		profile := filepath.Join(dir, "cover-"+subject+".out")
		cmd := exec.Command(os.Args[0], "-test.run=^TestMeasureBoundCITokenListing$", "-test.count=1", "-test.coverprofile="+profile)
		cmd.Env = testenv.ChildEnv(countedSubject + "=" + subject)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("the run of subject %s: %v\n%s", subject, err, out)
		}
		return blockCounts(t, profile)
	}
	base := run("none")
	for i, name := range []string{"user alice", "CI token, unbound", "CI token, bound to alice"} {
		got := run(strconv.Itoa(i))
		var n [3]int64
		for k, key := range keys {
			n[k] = got[key] - base[key]
		}
		t.Logf("%-26s one listing of 3000 rows: %d evaluations (%.2f a row), %d questions to the bound, %d decisions of the user",
			name, n[0], float64(n[0])/3000, n[1], n[2])
	}
}

// lineOf is the number of the first line of a file that starts with the prefix.
func lineOf(t *testing.T, file, prefix string) int {
	t.Helper()
	b, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	for i, l := range strings.Split(string(b), "\n") {
		if strings.HasPrefix(l, prefix) {
			return i + 1
		}
	}
	t.Fatalf("%s has no line %q", file, prefix)
	return 0
}

// blockCounts sums a text coverage profile's counts by the file's base name and the line its block starts on.
func blockCounts(t *testing.T, profile string) map[string]int64 {
	t.Helper()
	f, err := os.Open(profile)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }()
	out := map[string]int64{}
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		// github.com/…/internal/authz/decide.go:551.75,553.2 2 3001
		where, rest, ok := strings.Cut(sc.Text(), ":")
		fields := strings.Fields(rest)
		if !ok || len(fields) != 3 {
			continue
		}
		line, _, _ := strings.Cut(fields[0], ".")
		n, err := strconv.ParseInt(fields[2], 10, 64)
		if err != nil {
			continue
		}
		out[filepath.Base(where)+":"+line] += n
	}
	if err := sc.Err(); err != nil {
		t.Fatal(err)
	}
	return out
}
