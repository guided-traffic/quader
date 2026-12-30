//go:build integration

package debvirtual

import (
	"context"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	debdata "github.com/guided-traffic/quader/internal/formatdata/deb"
	"github.com/guided-traffic/quader/internal/formats/deb/rows"
	"github.com/guided-traffic/quader/test/debstub"
	"github.com/guided-traffic/quader/test/integration/testenv"
)

// ready uploads a local package and waits until the virtual repository lists it next to the stub's paragraphs. The member's publication
// enqueues the virtual repository's build held back by deb.virtual_index_interval (R-DEB-026); ready moves that build to now with a
// reindex (R-REPO-016, Q-ARCH-384) instead of waiting out the interval, which TestR_DEB_025_TheIndexMergesTheMembersAndIsSignedWithItsOwnKey
// does. It returns when no build of the virtual repository waits or runs, so the next generation a test reads is its own change's.
func (e *venv) ready(name string) {
	e.t.Helper()
	if a := e.upload(rLocal, e.admin, name, "1.0-1", "stable"); a.Status != 201 {
		e.t.Fatalf("upload = %d %s", a.Status, a.Body)
	}
	reindexed := false
	testenv.WaitFor(e.t, "the virtual index to list "+name, hung, func() bool {
		if s, ok := e.suite(rApt, "stable"); ok && s.Generation > 0 {
			if _, found := find(e.packages(rApt, "stable", e.admin), name, "1.0-1"); found {
				return true
			}
		}
		if !reindexed && e.st.Number(`SELECT count(*) FROM job WHERE kind = $1 AND dedup_key = 'index:' || (SELECT id::text FROM repositories WHERE key = $2)
			AND state = 'queued' AND run_at > clock_timestamp()`, debdata.IndexJobKind, rApt) > 0 {
			if a := e.st.Do(e.r, http.MethodPost, "/api/v1/projects/"+project+"/repositories/"+rApt+"/reindex", e.admin, nil); a.Status != 202 {
				e.t.Fatalf("reindex of %s = %d %s", rApt, a.Status, a.Body)
			}
			reindexed = true
		}
		return false
	})
	e.buildsEnded(rApt, e.mark())
}

// rebuild lets the period of one second pass, of the merged metadata and of the remote member's cache, and then has a build of the
// virtual repository that starts after it. It enqueues the builds that are due, which the task deb-index-refresh does every minute, until
// the queue shows that build: a repository another build checked in the meantime is not due yet, and nothing is enqueued for it.
func (e *venv) rebuild(repo string) {
	e.t.Helper()
	time.Sleep(1300 * time.Millisecond) // the period itself, a lower bound: a slow machine only lengthens it
	mark := e.mark()
	testenv.WaitForExplained(e.t, "a build of "+repo+" after the period", hung, func() bool {
		e.enqueueDue()
		return e.st.Number(`SELECT count(*) FROM job
			WHERE kind = $1 AND dedup_key = 'index:' || (SELECT id::text FROM repositories WHERE key = $2)
			  AND (state = 'queued' OR started_at >= $3::timestamptz)`, debdata.IndexJobKind, repo, mark) > 0
	}, func() string { return e.builds(repo) })
}

// enqueueDue enqueues the builds of the virtual repositories that are due.
func (e *venv) enqueueDue() {
	e.t.Helper()
	if err := e.r.App.DebIndexer().EnqueueVirtualsDue(context.Background()); err != nil {
		e.t.Fatal(err)
	}
}

// indexRead waits until a remote repository has read its indexes in the scope of the virtual repositories. A change that adds a remote
// member asks it, inside the request, for every name of the local members (R-REPO-048). For an index the remote has not read yet it waits
// within its own bound (Q-REPO-45760); on a loaded machine the names left open then are answered as not checked, with a 409 to confirm.
func (e *venv) indexRead(remote string) {
	e.t.Helper()
	ctx, store := context.Background(), e.r.App.DebIndexer().Store
	scope := rows.NameScope{
		RepoID: e.st.Number(`SELECT id FROM repositories WHERE key = $1`, remote), Name: "local-tool",
		Suites: []string{"stable"}, Components: []string{"main"}, Architectures: []string{"amd64"},
	}
	testenv.WaitFor(e.t, remote+" to read its indexes", hung, func() bool {
		_, known, err := store.ServesName(ctx, scope)
		if err == nil && !known {
			_, err = store.EnsureParsed(ctx, scope)
		}
		if err != nil {
			e.t.Fatal(err)
		}
		return known
	})
}

// R-DEB-027, Q-DEB-19: the generated files of a virtual repository need read on it and on every member; the package files follow the
// read on the member they come from. These are the read rows of the virtual class's action map (R-AUTHZ-007); its write rows are the
// decision point's (internal/authz, R-AUTHZ-009 rules 1 and 5) and the dispatcher's (R-REPO-021).
func TestR_DEB_027_TheGateAndTheMemberPaths(t *testing.T) {
	e := newEnv(t, options{})
	e.ready("local-tool")
	idx := "dists/stable/main/binary-amd64/Packages.gz"

	for _, p := range []string{"dists/stable/InRelease", idx, "signing-key.asc"} {
		if a := e.get(rApt, p, e.alice); a.Status != 200 {
			t.Errorf("%s with read on every member: %d", p, a.Status)
		}
		for name, tok := range map[string]string{"bob (no read on the remote member)": e.bob, "carol (no read on any member)": e.carol} {
			if a := e.get(rApt, p, tok); a.Status != 403 || codeOf(a) != "deb_members_unreadable" {
				t.Errorf("%s as %s: %d %s", p, name, a.Status, codeOf(a))
			}
		}
		// The gate (R-AUTHZ-009 rule 1): read on every member does not stand for read on the virtual repository.
		if a := e.get(rApt, p, e.erin); a.Status != 403 && a.Status != 404 {
			t.Errorf("%s as erin (read on every member, none on the virtual repository): %d", p, a.Status)
		}
		// The answer a client without a credential meets carries the challenge (R-AUTH-001).
		if a := e.get(rApt, p, ""); a.Status != 401 || a.Header.Get("WWW-Authenticate") != `Basic realm="quader"` {
			t.Errorf("%s anonymous: %d %q", p, a.Status, a.Header.Get("WWW-Authenticate"))
		}
	}

	list := e.packages(rApt, "stable", e.admin)
	local, _ := find(list, "local-tool", "")
	hello, _ := find(list, "quader-hello", "")

	a := e.get(rApt, local.Value("Filename"), e.alice)
	if a.Status != 200 || a.Header.Get("Quader-Resolved-From") != rLocal {
		t.Errorf("the local member's file: %d from %q", a.Status, a.Header.Get("Quader-Resolved-From"))
	}
	e.stub.Reset()
	a = e.get(rApt, hello.Value("Filename"), e.alice)
	if a.Status != 200 || a.Header.Get("Quader-Resolved-From") != rRemote {
		t.Fatalf("the remote member's file: %d from %q %s", a.Status, a.Header.Get("Quader-Resolved-From"), a.Body)
	}
	// Only the package files are counted: a build of a virtual repository revalidates its members' releases in the background at any
	// time (a 304 of apt-bulk's InRelease fell between the two reads once), which is not a read of the file.
	if n := e.stub.Counts().OfKind(debstub.ClassPool, ""); n == 0 {
		t.Error("the first read of the remote member's file did not reach the upstream")
	}
	e.stub.Reset()
	if a = e.get(rApt, hello.Value("Filename"), e.alice); a.Status != 200 {
		t.Fatalf("the second read = %d", a.Status)
	}
	if n := e.stub.Counts().OfKind(debstub.ClassPool, ""); n != 0 {
		t.Errorf("the second read reached the upstream %d times: %+v", n, e.stub.Counts().Entries)
	}
	// A member who is no member, and a path that is no member path.
	if a = e.get(rApt, e.below(rNoDeploy)+"pool/x/x/x_1_amd64.deb", e.alice); a.Status != 404 {
		t.Errorf("a non-member: %d", a.Status)
	}
	if a = e.get(rApt, e.below(rLocal)+"dists/stable/InRelease", e.alice); a.Status != 404 {
		t.Errorf("a member path outside pool/: %d", a.Status)
	}
	// bob reads the local member and not the remote one: the local file is his, the remote file is a 404 (R-AUTHZ-016). erin reads
	// every member and not the virtual repository: the gate refuses her the member's file too.
	if a = e.get(rApt, local.Value("Filename"), e.bob); a.Status != 200 {
		t.Errorf("bob, local member file: %d", a.Status)
	}
	if a = e.get(rApt, local.Value("Filename"), e.erin); a.Status != 403 && a.Status != 404 {
		t.Errorf("erin, local member file: %d", a.Status)
	}
	// The index state of the virtual repository needs read on it, not on its members.
	state := "/api/v1/projects/" + project + "/repositories/" + rApt + "/index"
	if a = e.st.Do(e.r, http.MethodGet, state, e.carol, nil); a.Status != 200 {
		t.Errorf("the index state with read on the virtual repository: %d", a.Status)
	}
	if a = e.st.Do(e.r, http.MethodGet, state, e.erin, nil); a.Status != 403 && a.Status != 404 {
		t.Errorf("the index state without read on the virtual repository: %d", a.Status)
	}
	if a = e.get(rApt, hello.Value("Filename"), e.bob); a.Status != 404 && a.Status != 403 {
		t.Errorf("bob, remote member file: %d", a.Status)
	}
	// pool/ by its own path resolves through the tiers: the local member first.
	a = e.get(rApt, "pool/l/local-tool/local-tool_1.0-1_amd64.deb", e.alice)
	if a.Status != 200 || a.Header.Get("Quader-Resolved-From") != rLocal {
		t.Errorf("pool/ of a local file: %d from %q", a.Status, a.Header.Get("Quader-Resolved-From"))
	}
	// The generated files are not writable through the virtual repository.
	if a = e.st.Do(e.r, http.MethodPut, e.url(rApt, idx), e.admin, []byte("x")); a.Status/100 == 2 {
		t.Errorf("a PUT of an index: %d", a.Status)
	}
}

// Q-DEB-18, R-DEB-025: the virtual repository's patterns and the members' claims decide which member a name is merged from. A name that
// the local member claims leaves the remote member's paragraphs out of the merged index, built at once by the claims write: the merged
// period is an hour and no periodic check runs.
func TestR_DEB_025_AClaimKeepsTheNameOfTheOtherMembersOut(t *testing.T) {
	e := newEnv(t, options{})
	e.ready("local-tool")
	if _, ok := find(e.packages(rApt, "stable", e.admin), "quader-hello", ""); !ok {
		t.Fatal("the stub's quader-hello is not listed before the claim")
	}
	before := mustSuite(t, e, rApt)
	gen := before.Generation
	// The suite names the components it merges, deb.components, and not the directory of its cached-only index (Q-DEB-152, Q-DEB-148).
	if !slices.Equal(before.Deb.Components, []string{"main"}) {
		t.Errorf("components of the virtual suite: %v", before.Deb.Components)
	}
	claims := "/api/v1/projects/" + project + "/repositories/" + rLocal + "/claims"
	a := e.st.Do(e.r, http.MethodPut, claims, e.admin,
		map[string]any{"claims": []map[string]string{{"pattern": "quader-hello", "scope": "members"}}}, "If-Match", "*")
	if a.Status/100 != 2 {
		t.Fatalf("claim = %d %s", a.Status, a.Body)
	}
	e.published(rApt, "stable", hung, func(s suiteState) bool { return s.Generation > gen })
	list := e.packages(rApt, "stable", e.admin)
	if _, ok := find(list, "quader-hello", ""); ok {
		t.Error("quader-hello is still listed although deb-local claims it")
	}
	if _, ok := find(list, "quader-tools", ""); !ok {
		t.Error("a name nobody claims left the index")
	}
}

func mustSuite(t *testing.T, e *venv, repo string) suiteState {
	t.Helper()
	s, ok := e.suite(repo, "stable")
	if !ok {
		t.Fatal("no suite stable in " + repo)
	}
	return s
}

// R-DEB-029, Q-DEB-34: a local member of a virtual repository that also has a remote member refuses an upload of a name the remote member
// lists, with 403 shadows_remote_package, and takes a name it does not list.
func TestR_DEB_029_ALocalMemberCannotShadowTheNamesOfItsRemoteMember(t *testing.T) {
	e := newEnv(t, options{})
	e.ready("seed-tool")
	// The remote member's index rows exist once its index is fetched through the member path.
	if a := e.get(rRemote, "dists/stable/main/binary-amd64/Packages.gz", e.admin); a.Status != 200 {
		t.Fatalf("the remote member's index = %d", a.Status)
	}
	var last testenv.Answer
	testenv.WaitFor(t, "the shadowing check to answer", hung, func() bool {
		last = e.upload(rLocal, e.alice, "quader-hello", "9.9-1", "stable")
		return codeOf(last) != "shadow_check_unavailable"
	})
	if last.Status != 403 || codeOf(last) != "shadows_remote_package" {
		t.Errorf("an upload of a name the remote member lists = %d %s", last.Status, last.Body)
	}
	if a := e.upload(rLocal, e.alice, "only-local", "1.0-1", "stable"); a.Status != 201 {
		t.Errorf("an upload of a name only the local member has = %d %s", a.Status, a.Body)
	}
}

// mark is the database clock, read after a change has answered. The change enqueued the build that answers it in its own transaction
// (Q-DEB-134): as a new job, or by moving the build that waited under the repository's key to now (the coalesce rule of Q-ARCH-384), so
// that job was created before the mark, and it starts only after the change committed.
func (e *venv) mark() string {
	e.t.Helper()
	return e.st.Text(`SELECT clock_timestamp()::text`)
}

// buildsEnded waits until every build of the repository that was enqueued before mark has ended: the change's own build among them,
// and a build that started before the change committed, which read the state before it and whose result is not the change's. A build
// enqueued later (the periodic task's) started after the change and decides the same. The wait is for the jobs and not for a state
// that a fixed period is guessed to reach: a loaded runner makes the build late, never wrong, and the bound is the hang of a job that
// never ends. What the build decided is asserted afterwards, at once.
func (e *venv) buildsEnded(repo, mark string) {
	e.t.Helper()
	deadline := time.Now().Add(5 * time.Minute)
	for e.st.Number(`SELECT count(*) FROM job
		 WHERE kind = $1 AND dedup_key = 'index:' || (SELECT id::text FROM repositories WHERE key = $2)
		   AND created_at < $3::timestamptz AND state IN ('queued', 'running', 'cancelling')`, debdata.IndexJobKind, repo, mark) > 0 {
		if time.Now().After(deadline) {
			e.t.Fatalf("the builds of %s enqueued before %s did not end within 5 minutes:\n%s", repo, mark, e.builds(repo))
		}
		time.Sleep(50 * time.Millisecond)
	}
}

// builds lists the index builds of a repository with their times, for the message of a failure.
func (e *venv) builds(repo string) string {
	e.t.Helper()
	return e.st.Text(`SELECT COALESCE(string_agg(format('%s %s attempt %s created %s run_at %s started %s finished %s %s', id, state, attempt,
			created_at, run_at, COALESCE(started_at::text, '-'), COALESCE(finished_at::text, '-'), COALESCE(error::text, '')), E'\n'
			ORDER BY created_at, id), '(none)')
		  FROM job WHERE kind = $1 AND dedup_key = 'index:' || (SELECT id::text FROM repositories WHERE key = $2)`, debdata.IndexJobKind, repo)
}

// failedWith waits until the builds enqueued before mark, the change's among them, have ended, then checks that the suite is failed for
// the reason and that the last generation stays published.
func (e *venv) failedWith(reason string, before suiteState, mark string) {
	e.t.Helper()
	e.buildsEnded(rApt, mark)
	s := mustSuite(e.t, e, rApt)
	if s.State != "failed" || !strings.HasPrefix(s.Reason, reason) {
		e.t.Fatalf("the build after the change at %s left the suite %s with reason %q, want failed with %s; the builds of %s:\n%s",
			mark, s.State, s.Reason, reason, rApt, e.builds(rApt))
	}
	if s.Generation != before.Generation {
		e.t.Errorf("the generation moved from %d to %d", before.Generation, s.Generation)
	}
	if _, ok := find(e.packages(rApt, "stable", e.admin), "local-tool", "1.0-1"); !ok {
		e.t.Error("the last published index is gone")
	}
}

// R-DEB-025, R-DEB-020: a remote member whose stored release no current key verifies is not merged. The keys of the member are changed to
// one that did not sign the release, which takes the verification of the stored release away; the change enqueues the build at once.
func TestR_DEB_025_AReleaseNoCurrentKeyVerifiesIsNotMerged(t *testing.T) {
	e := newEnv(t, options{})
	e.ready("local-tool")
	before := mustSuite(t, e, rApt)
	ring, err := e.stub.Keyring("b")
	if err != nil {
		t.Fatal(err)
	}
	a := e.st.Do(e.r, http.MethodPatch, "/api/v1/projects/"+project+"/repositories/"+rRemote, e.admin,
		map[string]any{"deb": map[string]any{"upstreamKeys": string(ring)}}, "Content-Type", "application/merge-patch+json", "If-Match", "*")
	if a.Status != 200 {
		t.Fatalf("change the keys = %d %s", a.Status, a.Body)
	}
	e.failedWith("member_unverified", before, e.mark())
}

// R-DEB-025, Q-DEB-43: a release older than the Date the last build recorded is a rollback and is not merged. The remote member loses its
// cache, as in a restore without remote caches: it refuses the older release by its own floor and holds none (Q-DEB-37510). Without the
// floor it stores the older release, and only the record of the virtual build catches it.
func TestR_DEB_025_AReleaseOlderThanTheRecordedDateIsNotMerged(t *testing.T) {
	e := newEnv(t, options{remoteTTL: 1, mergeTTL: 1})
	e.ready("local-tool")
	first := mustSuite(t, e, rApt) // before the upstream's change: a build of the periodic task may merge it at once
	if _, err := e.stub.NewGeneration("stable"); err != nil {
		t.Fatal(err)
	}
	e.rebuild(rApt)
	before := e.published(rApt, "stable", hung, func(s suiteState) bool { return s.Generation > first.Generation })
	if err := e.stub.SetMode(debstub.Mode{Date: debstub.DateOlder}); err != nil {
		t.Fatal(err)
	}
	for _, table := range []string{"deb_remote_releases", "remote_cache_entries"} {
		e.st.Exec(`DELETE FROM `+table+` WHERE repo_id = (SELECT id FROM repositories WHERE key = $1)`, rRemote)
	}
	held := func() int64 {
		return e.st.Number(`SELECT count(*) FROM deb_remote_releases l JOIN repositories r ON r.id = l.repo_id WHERE r.key = $1`, rRemote)
	}
	e.rebuild(rApt)
	e.failedWith("member_rollback", before, e.mark())
	if n := held(); n != 0 {
		t.Errorf("the remote member stored %d releases older than its floor", n)
	}
	e.st.Exec(`DELETE FROM deb_remote_floors WHERE repo_id = (SELECT id FROM repositories WHERE key = $1)`, rRemote)
	e.rebuild(rApt)
	e.failedWith("member_rollback", before, e.mark())
	if held() == 0 {
		t.Error("the remote member without a floor stored no release: the record of the virtual build was not asked")
	}

	// Q-DEB-43: the recorded Date goes with the member. Taken out of the virtual repository, the member is in no record; put back, the
	// older release has no record and is merged, which is the deliberate way to accept it. Each change enqueues the build at once.
	e.members(rApt, rLocal)
	e.buildsEnded(rApt, e.mark())
	if s := mustSuite(t, e, rApt); s.State != "current" {
		t.Fatalf("without the remote member the suite is %s %q; the builds:\n%s", s.State, s.Reason, e.builds(rApt))
	}
	e.indexRead(rRemote)
	e.members(rApt, rLocal, rRemote)
	e.buildsEnded(rApt, e.mark())
	if s := mustSuite(t, e, rApt); s.State != "current" || s.Generation <= before.Generation {
		t.Fatalf("the member put back left the suite %s %q at generation %d (before %d); the builds:\n%s",
			s.State, s.Reason, s.Generation, before.Generation, e.builds(rApt))
	}
	if _, ok := find(e.packages(rApt, "stable", e.admin), "quader-hello", ""); !ok {
		t.Error("the older release of the member put back is not merged")
	}
}

// members replaces the members of a virtual repository through the management API.
func (e *venv) members(virtual string, members ...string) {
	e.t.Helper()
	a := e.st.Do(e.r, http.MethodPatch, "/api/v1/projects/"+project+"/repositories/"+virtual, e.admin,
		map[string]any{"virtual": map[string]any{"members": members}}, "Content-Type", "application/merge-patch+json", "If-Match", "*")
	if a.Status != 200 {
		e.t.Fatalf("the members of %s = %d %s", virtual, a.Status, a.Body)
	}
}

// R-DEB-025: the earliest Valid-Until of the members' releases is the one of the merged release.
func TestR_DEB_025_TheEarliestValidUntilIsCarriedOver(t *testing.T) {
	e := newEnv(t, options{remoteTTL: 1, mergeTTL: 1})
	e.ready("local-tool")
	before := mustSuite(t, e, rApt)
	if err := e.stub.SetMode(debstub.Mode{ValidUntil: debstub.ValidUntilSixDays}); err != nil {
		t.Fatal(err)
	}
	if _, err := e.stub.NewGeneration("stable"); err != nil {
		t.Fatal(err)
	}
	e.rebuild(rApt)
	e.published(rApt, "stable", hung, func(s suiteState) bool { return s.Generation > before.Generation })
	rel := e.verifies(rApt, "stable")
	v, ok := rel.Get("Valid-Until")
	if !ok {
		t.Fatalf("the merged release has no Valid-Until: %v", rel.Fields)
	}
	until, err := time.Parse("Mon, 02 Jan 2006 15:04:05 MST", v)
	if err != nil {
		t.Fatal(err)
	}
	if d := time.Until(until); d < 5*24*time.Hour || d > 7*24*time.Hour {
		t.Errorf("Valid-Until %s is %s away, want about six days", v, d)
	}

	// R-DEB-025: a member's release whose Valid-Until has passed is not merged (member_expired), and the last generation stays served. While
	// the remote holds a verified copy, a refused refresh leaves that copy the member's release (Q-DEB-64), so the copy goes the way an
	// eviction takes it (R-REPO-032): the next build asks the upstream, whose release has expired.
	e.buildsEnded(rApt, e.mark()) // the generation is the last one: no build that read the change is left to publish another
	carried := mustSuite(t, e, rApt)
	if err := e.stub.SetMode(debstub.Mode{ValidUntil: debstub.ValidUntilPassed}); err != nil {
		t.Fatal(err)
	}
	if _, err := e.stub.NewGeneration("stable"); err != nil {
		t.Fatal(err)
	}
	e.st.Exec(`DELETE FROM remote_cache_entries c USING repositories r WHERE r.id = c.repo_id AND r.key = $1 AND c.path LIKE 'dists/stable/%Release%'`, rRemote)
	e.rebuild(rApt)
	e.failedWith("member_expired", carried, e.mark())

	// R-DEB-025, Q-DEB-23061: told that its upstream is an archive, the same member is merged, and the merged release has no Valid-Until: the
	// member's would have every client refuse it.
	if a := e.st.Do(e.r, http.MethodPatch, "/api/v1/projects/"+project+"/repositories/"+rRemote, e.admin,
		map[string]any{"deb": map[string]any{"acceptExpiredReleases": true}}, "Content-Type", "application/merge-patch+json", "If-Match", "*"); a.Status != 200 {
		t.Fatalf("acceptExpiredReleases = %d %s", a.Status, a.Body)
	}
	e.rebuild(rApt)
	e.published(rApt, "stable", hung, func(s suiteState) bool { return s.Generation > carried.Generation })
	if v, ok := e.verifies(rApt, "stable").Get("Valid-Until"); ok {
		t.Errorf("the merged release carries the Valid-Until %s of a member whose date does not apply", v)
	}

	// Another member's date still bounds the merged release. The builds enqueued before the member joined may publish a generation without
	// it, so the test waits for the one whose recorded releases name the member.
	if err := e.stub.SetMode(debstub.Mode{ValidUntil: debstub.ValidUntilSixDays}); err != nil {
		t.Fatal(err)
	}
	e.st.Repository("deb-second", "remote", "deb", e.remoteDoc(1, ""))
	e.indexRead("deb-second")
	e.members(rApt, rLocal, rRemote, "deb-second")
	e.published(rApt, "stable", hung, func(suiteState) bool {
		rels, _ := e.memberReleases(rApt, "stable", e.admin)
		return slices.ContainsFunc(rels, func(r memberRelease) bool { return r.Member == "deb-second" })
	})
	if _, ok := e.verifies(rApt, "stable").Get("Valid-Until"); !ok {
		t.Error("the merged release does not carry the Valid-Until of the member that has one")
	}
}

// R-DEB-025: a suite the members do not have contributes nothing and is no failure; the inputs that did not change publish nothing new.
func TestR_DEB_025_UnchangedInputsPublishNothingNew(t *testing.T) {
	e := newEnv(t, options{mergeTTL: 1})
	e.ready("local-tool")
	first := mustSuite(t, e, rApt)
	before := e.mark()
	e.rebuild(rApt)
	// the build the refresh enqueued has ended, and it is the check of the unchanged inputs
	e.buildsEnded(rApt, e.mark())
	if e.st.Number(`SELECT count(*) FROM job WHERE kind = $1 AND dedup_key = 'index:' || (SELECT id::text FROM repositories WHERE key = $2)
		AND state = 'succeeded' AND finished_at > $3::timestamptz`, debdata.IndexJobKind, rApt, before) == 0 {
		t.Fatalf("no build of %s ended after the refresh:\n%s", rApt, e.builds(rApt))
	}
	again := mustSuite(t, e, rApt)
	if again.Generation != first.Generation || again.State == "failed" {
		t.Errorf("a check of unchanged inputs: generation %d -> %d, state %s %s", first.Generation, again.Generation, again.State, again.Reason)
	}
}
