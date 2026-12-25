//go:build integration

package deblocal

import (
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/test/integration/testenv"
)

func (e *env) repoID() int64 {
	e.t.Helper()
	return e.st.Number(`SELECT r.id FROM repositories r JOIN project p ON p.id = r.project_id WHERE p.key = $1 AND r.key = $2`, project, repo)
}

// repoAbove is a virtual repository with the local one as its only member.
const repoAbove = "deb-virtual"

// history is one package of the restore test: the steps before and after the restore point, and what APT sees at the end, per suite and
// for a file no suite lists. P<n>:<suites> uploads <n>.0-1 to the suites, D<n> deletes it, R restores the package's file in the trash
// can, U purges it, K<n>:<suites> sets its suites.
type history struct{ name, before, after, want string }

// TestR_DEB_032_APostRestoreListsEveryPackageFileAsTheSourceDid: `quader admin post-restore` replays the journal into the database of a
// restore point, and APT sees there what it sees at the source: the files each suite's signed index lists, in the repository and in a
// virtual repository above it, and the files served. A file deleted after the backup is gone, one restored from the trash or stored again
// is back, also where the backup held it in the trash, a file is listed in the suites it was given last, and what the backup holds inside
// the replay margin is not repeated (Q-DEB-302, Q-DEB-303, Q-ARCH-1524). Between the replay and the builds it queued, the index files of a
// suite that lost a file answer 503 in both repositories, those of a suite that lost none are served, and no index ever names a file
// that is not served (Q-ARCH-1534). The same holds for a file deleted before the restore point whose build was still outstanding
// there, in the repository or only in the virtual one above it (Q-ARCH-1535). The restore point is a copy of the installation's database,
// the command the binary, the view a replica's on the copy. The sums of the indexes are a recount of the files' rows at the source and on
// the copy (R-DEB-009). One installation, 17 packages of a few hundred bytes.
func TestR_DEB_032_APostRestoreListsEveryPackageFileAsTheSourceDid(t *testing.T) {
	e := newEnvOpts(t, envOpts{env: []string{"QUADER_BACKUP_REVOCATION_JOURNAL_SHIP_INTERVAL=1s", "QUADER_JOBS_POLL_INTERVAL=200ms"}, seed: func(e *env) {
		e.st.Repository(repoAbove, "virtual", "deb", `{"deb":{"suites":["stable","testing","untouched","late","behind"],"components":["main"],"architectures":["amd64"]}}`)
		e.st.Exec(`INSERT INTO virtual_members (virtual_id, position, member_id) SELECT v.id, 0, m.id FROM repositories v, repositories m WHERE v.key = $1 AND m.key = $2`, repoAbove, repo)
		e.st.Policy("above-readers", []string{"read"}, []string{repoAbove}, e.alice)
	}})
	packages := []history{
		{"deleted", "P1:stable P2:stable", "D2", "stable=1"},
		{"restored", "P1:stable", "D1 R", "stable=1"},
		{"back-from-trash", "P1:stable D1", "R", "stable=1"},
		{"stored-again", "P1:stable", "D1 U P1:stable", "stable=1"},
		{"never-in-the-backup", "", "P1:stable D1", ""},
		{"other-suite", "P1:testing", "K1:stable", "stable=1"},
		{"suite-by-upload", "P1:stable", "P1:testing", "stable=1 testing=1"},
		{"listed-after-the-trash", "P1:stable,testing D1", "R K1:stable", "stable=1"},
		{"before-the-backup", "P1:testing D1 R K1:stable", "", "stable=1"},
		{"untouched", "P1:untouched P2:untouched", "", "untouched=1 untouched=2"},
		{"late", "P1:late P2:late", "", "late=1"},
		{"behind", "P1:behind P2:behind", "", "behind=1"},
	}
	want := make([]string, len(packages))
	for i, p := range packages {
		want[i] = strings.TrimSpace(p.name + ": " + p.want)
		e.history(p.name, p.before)
	}
	// The virtual repository gets its key once the member's indexes are built: the build the key queues merges every suite. A later build of
	// the member reaches it after deb.virtual_index_interval.
	e.wait("the indexes of "+repo, func() bool { return e.unbuilt(repo) == 0 })
	e.keyOf(repoAbove)
	e.wait("the merge in "+repoAbove, func() bool {
		return e.st.Number(`SELECT count(*) FROM deb_suites s JOIN repositories r ON r.id = s.repo_id WHERE r.key = $1 AND s.inputs -> 'members' ? $2`, repoAbove, repo) == 5
	})
	// Two files are deleted just before the restore point: no build ran since one, and only the virtual repository's is outstanding for the
	// other.
	releaseAbove := e.st.HoldBuilds(repoAbove)
	e.history("behind", "D2")
	e.wait("the indexes of "+repo, func() bool { return e.unbuilt(repo) == 0 })
	releaseLocal := e.st.HoldBuilds(repo)
	e.history("late", "D2")
	database, at := e.st.RestorePoint(t)
	releaseAbove()
	releaseLocal()
	for _, p := range packages {
		e.history(p.name, p.after)
	}
	e.wait("the source's indexes", func() bool { return e.unbuilt(repo) == 0 })
	if got := e.shown(repo, packages); !slices.Equal(got, want) {
		t.Fatalf("the source shows\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
	e.sumsHold("every kind of write", e.st.Database())
	out := e.st.PostRestore(t, database, at)
	e.sumsHold("the replay", database)
	if err := e.r.Stop(); err != nil {
		t.Fatal(err)
	}

	// A replica that runs no job shows the window before the builds.
	onCopy := []string{"QUADER_DATABASE_NAME=" + database, "QUADER_JOBS_POLL_INTERVAL=200ms", "QUADER_DEB_INDEX_DELAY=1s"}
	e.r = e.st.Start(t, testenv.ReplicaOptions{Name: "web-restored", Role: "web", Env: onCopy})
	due := map[string]int{"stable": 503, "testing": 503, "untouched": 200, "late": 503, "behind": 200}
	for _, rp := range []string{repo, repoAbove} {
		if rp == repoAbove {
			due["behind"] = 503
		}
		for suite, status := range due {
			a := e.st.Do(e.r, "GET", "/api/deb/"+project+"/"+rp+"/dists/"+suite+"/InRelease", e.tokA, nil)
			if a.Status != status || (status == 503) != (a.Header.Get("Retry-After") != "") {
				t.Errorf("before the builds InRelease of %s in %s answers %d (Retry-After %q), want %d\n%s", suite, rp, a.Status, a.Header.Get("Retry-After"), status, out)
			}
		}
	}
	// The virtual repository's build is due with its member's, not after deb.virtual_index_interval (60 s by default).
	e.st.Start(t, testenv.ReplicaOptions{Name: "worker-restored", Role: "worker", Env: onCopy})
	for _, rp := range []string{repo, repoAbove} {
		var got []string
		for deadline := time.Now().Add(30 * time.Second); time.Now().Before(deadline); time.Sleep(200 * time.Millisecond) {
			if got = e.shown(rp, packages); slices.Equal(got, want) {
				break
			}
		}
		if !slices.Equal(got, want) {
			t.Errorf("%s of the restored installation shows\n%s\nwant\n%s\n%s", rp, strings.Join(got, "\n"), strings.Join(want, "\n"), out)
		}
	}
	// The rebuilt release documents of the suite verify with the key of the repository.
	e.release("stable")
}

// wait asks until done, at most a minute.
func (e *env) wait(what string, done func() bool) {
	e.t.Helper()
	for deadline := time.Now().Add(time.Minute); !done(); time.Sleep(100 * time.Millisecond) {
		if time.Now().After(deadline) {
			e.t.Fatalf("%s took more than a minute", what)
		}
	}
}

// unbuilt counts the suites of a repository whose last change no generation holds, 1 for a repository without a suite.
func (e *env) unbuilt(key string) int64 {
	e.t.Helper()
	return e.st.Number(`SELECT CASE WHEN count(*) = 0 THEN 1 ELSE count(*) FILTER (WHERE s.built_seq < s.change_seq) END
		FROM deb_suites s JOIN repositories r ON r.id = s.repo_id WHERE r.key = $1`, key)
}

func debFile(name, number string) (file, path string) {
	file = name + "_" + number + ".0-1_amd64.deb"
	return file, "pool/" + name[:1] + "/" + name + "/" + file
}

// history runs the steps of one package against the replica.
func (e *env) history(name, steps string) {
	e.t.Helper()
	for _, s := range strings.Fields(steps) {
		number, suites, _ := strings.Cut(s[1:], ":")
		file, path := debFile(name, number)
		op := func() string {
			return e.st.Text(`SELECT trash_operation::text FROM items WHERE path LIKE $1 AND trashed_at IS NOT NULL`, "pool/%/"+name+"/%")
		}
		var a testenv.Answer
		switch s[0] {
		case 'P':
			a = e.upload(e.tokA, file, build(e.t, name, number+".0-1", nil), strings.Split(suites, ","))
		case 'D':
			a = e.st.Do(e.r, "DELETE", e.base()+path, e.tokA, nil)
		case 'R':
			a = e.st.Do(e.r, "POST", "/api/v1/trash-can/restorations", e.tokAdmin, map[string]any{"operationId": op()})
		case 'U':
			a = e.st.Do(e.r, "DELETE", "/api/v1/trash-can/items?operationId="+op(), e.tokAdmin, nil)
		case 'K':
			var cs [][2]string
			for _, suite := range strings.Split(suites, ",") {
				cs = append(cs, [2]string{suite, "main"})
			}
			a = e.setCoordinates(e.tokA, path, cs...)
		}
		if a.Status/100 != 2 {
			e.t.Fatalf("%s: %s of %q: %d %s", name, s, steps, a.Status, a.Body)
		}
	}
}

// shown is what APT sees of each package in a repository: the versions the signed index of each suite lists, and the served files no
// suite lists. A suite whose index files wait for a build shows nothing. A listed file that is not served fails the test at any moment.
func (e *env) shown(key string, packages []history) []string {
	e.t.Helper()
	base := "/api/deb/" + project + "/" + key + "/"
	lines, listed := map[string][]string{}, map[string]bool{}
	for _, suite := range []string{"stable", "testing", "untouched", "late", "behind"} {
		rel := e.st.Do(e.r, "GET", base+"dists/"+suite+"/Release", e.tokA, nil)
		if rel.Status != 200 {
			continue
		}
		var digest string
		for _, l := range strings.Split(paragraphs(e.t, rel.Body)[0].Value("SHA256"), "\n") {
			if f := strings.Fields(l); len(f) == 3 && f[2] == "main/binary-amd64/Packages.gz" {
				digest = f[0]
			}
		}
		if digest == "" {
			continue
		}
		index := e.st.Do(e.r, "GET", base+"dists/"+suite+"/main/binary-amd64/by-hash/SHA256/"+digest, e.tokA, nil)
		if index.Status != 200 {
			e.t.Errorf("%s: the index %s of %s names answers %d", key, digest, suite, index.Status)
			continue
		}
		for _, p := range paragraphs(e.t, gunzip(e.t, index.Body)) {
			name, number := p.Value("Package"), strings.TrimSuffix(p.Value("Version"), ".0-1")
			a := e.st.Do(e.r, "GET", base+p.Value("Filename"), e.tokA, nil)
			if a.Status != 200 || fmt.Sprintf("%x", sha256sum(a.Body)) != p.Value("SHA256") {
				e.t.Errorf("%s: the index of %s lists %s, which answers %d", key, suite, p.Value("Filename"), a.Status)
			}
			lines[name] = append(lines[name], suite+"="+number)
			listed[name+number] = true
		}
	}
	out := make([]string, len(packages))
	for i, p := range packages {
		line := append([]string{p.name + ":"}, lines[p.name]...)
		for _, number := range []string{"1", "2"} {
			_, path := debFile(p.name, number)
			if key == repo && !listed[p.name+number] && e.st.Do(e.r, "GET", base+path, e.tokA, nil).Status == 200 {
				line = append(line, "unlisted="+number)
			}
		}
		out[i] = strings.Join(line, " ")
	}
	return out
}
