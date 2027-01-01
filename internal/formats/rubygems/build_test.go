package rubygems

import (
	"context"
	"errors"
	"io"
	"maps"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/rubygems/gemver"
	"github.com/guided-traffic/quader/internal/formats/rubygems/names"
	"github.com/guided-traffic/quader/internal/formats/rubygems/rows"
	"github.com/guided-traffic/quader/internal/qname"
	rc "github.com/guided-traffic/quader/internal/remotecuration"
	"github.com/guided-traffic/quader/internal/remotecuration/rules"
	"github.com/guided-traffic/quader/internal/repository"
)

// The build of a virtual repository's index over the twin (R-GEMS-019, R-GEMS-020): a local member's rows and a remote member's stored
// versions of a few hundred bytes, the runs of the job called directly. Milliseconds.

const (
	bvID, blID, brID = int64(1), int64(2), int64(3)
	upMD5            = "0123456789abcdef0123456789abcdef"
	upHeader         = "created_at: 2026-12-01T00:00:00Z\n---\n"
)

// buildFixture is a virtual repository over a local member and a remote member, the twin that holds both, and the clock of its runs.
type buildFixture struct {
	t    *twin
	repo repository.Repository
	away map[string]int64 // a name kept away from a member
	now  time.Time
	tb   testing.TB
	// fetch is the run's fetch of a remote member's versions, nil for none.
	fetch func(ctx context.Context, m formats.RepoRef) error
	// behind is a stored change the replica's copies do not hold until it catches up, nil for none.
	behind func()
}

func newBuildFixture(tb testing.TB, remoteRules []rules.Rule) *buildFixture {
	local := repository.Repository{
		ID: "2", Name: qname.Repo{Project: "it", Key: "gems-local"}, Class: formats.Local, Format: string(ID), Lifecycle: repository.Active,
	}
	remote := repository.Repository{
		ID: "3", Name: qname.Repo{Project: "it", Key: "gems-remote"}, Class: formats.Remote, Format: string(ID), Lifecycle: repository.Active,
	}
	if remoteRules != nil {
		var err error
		if remote, err = repository.WithRules(remote, rc.AllExceptBlocked, remoteRules, rules.Canon{}); err != nil {
			tb.Fatal(err)
		}
	}
	v := repository.Repository{ID: "1", Name: qname.Repo{Project: "it", Key: "gems"}, Class: formats.Virtual, Format: string(ID), Lifecycle: repository.Active}
	fx := &buildFixture{t: newTwin(), away: map[string]int64{}, now: time.Date(2026, 12, 10, 12, 0, 0, 0, time.UTC), tb: tb}
	fx.repo = repository.Assemble(v, []repository.Repository{local, remote}, &local, 0)
	fx.t.clock = func() time.Time { return fx.now }
	return fx
}

func (fx *buildFixture) BuildRepository(_ context.Context, id int64) (BuildRepo, bool, error) {
	if id != bvID {
		return BuildRepo{}, false, nil
	}
	b := BuildRepoOf(&formats.Request{Repo: &fx.repo})
	b.Fetch = fx.fetch
	b.KeepsPackage = func(_ context.Context, m formats.RepoRef, name string) (bool, error) {
		return fx.away[name] == m.ID, nil
	}
	return b, true, nil
}

func (fx *buildFixture) CatchUp(context.Context) error {
	if fx.behind != nil {
		fx.behind()
		fx.behind = nil
	}
	return nil
}

// publish stores live files of a gem in the local member, as a push does, and its info MD5.
func (fx *buildFixture) publish(name string, versions ...string) {
	ctx := context.Background()
	fold := names.Fold(name)
	if _, err := fx.t.LockGem(ctx, nil, blID, fold, name); err != nil {
		fx.tb.Fatal(err)
	}
	for _, v := range versions {
		f := rows.File{
			RepoID: blID, Fold: fold, Name: name, Version: v, Platform: gemver.Ruby,
			Line: v + " |checksum:" + strings.Repeat("ab", 32),
		}
		if err := fx.t.PutFile(ctx, nil, f); err != nil {
			fx.tb.Fatal(err)
		}
	}
	if err := refreshInfo(ctx, fx.t, nil, blID, fold); err != nil {
		fx.tb.Fatal(err)
	}
}

// upstream stores the remote member's versions as its engine stores what it fetched.
func (fx *buildFixture) upstream(body string) { fx.t.storeDocument(brID, pathVersions, []byte(body)) }

// run is one run of the job.
func (fx *buildFixture) run() rows.Build {
	fx.tb.Helper()
	return fx.runAs(false)
}

// runAs is one run of the job with a reindex's whole.
func (fx *buildFixture) runAs(whole bool) rows.Build {
	fx.tb.Helper()
	if err := RunIndex(context.Background(), fx.t, fx, bvID, whole, fx.now); err != nil {
		fx.tb.Fatalf("run: %v", err)
	}
	b, found, err := fx.t.Build(context.Background(), bvID)
	if err != nil || !found || !b.Built() {
		fx.tb.Fatalf("build: %+v %v %v", b, found, err)
	}
	return b
}

func (fx *buildFixture) file(b rows.Build, name string) string {
	fx.tb.Helper()
	blob, ok := b.Files[name]
	if !ok {
		fx.tb.Fatalf("the build has no %s", name)
	}
	return string(fx.t.blobs[blob.SHA256])
}

func (fx *buildFixture) md5(name string) string {
	g, _, _ := fx.t.Gem(context.Background(), nil, blID, names.Fold(name))
	return g.InfoMD5
}

// TestR_GEMS_020_ARunAppendsALinePerNameWhoseServedLinesChanged: the first run writes versions whole, a line per name; each later run of
// the month appends one line per changed name and keeps every byte before it: a new name, a new version of a local and of a remote
// member, a removed version as -<v>, a changed MD5 alone as the newest version listed again. The remote member is read from its cursor
// on. The month's first run writes the file anew.
func TestR_GEMS_020_ARunAppendsALinePerNameWhoseServedLinesChanged(t *testing.T) {
	fx := newBuildFixture(t, nil)
	fx.publish("acme", "1.0.0")
	up := upHeader + "rack 3.0.0 " + upMD5 + "\nrails 8.0.0 " + upMD5 + "\n"
	fx.upstream(up)
	b := fx.run()
	first := fx.file(b, rows.BuildVersions)
	want := "created_at: 2026-12-10T12:00:00Z\n---\nacme 1.0.0 " + fx.md5("acme") + "\nrack 3.0.0 " + upMD5 + "\nrails 8.0.0 " + upMD5 + "\n"
	if first != want {
		t.Fatalf("the first build:\n%s\nwant:\n%s", first, want)
	}
	if got := fx.file(b, rows.BuildNames); got != "---\nacme\nrack\nrails\n" {
		t.Errorf("names %q", got)
	}
	if b.Cursors[0].Offset != int64(len(up)) {
		t.Errorf("the remote's cursor %+v", b.Cursors)
	}

	fx.now = fx.now.Add(time.Hour)
	fx.publish("acme", "1.1.0")
	fx.upstream(up + "rack 3.1.0 fedcba9876543210fedcba9876543210\nsinatra 4.0.0 " + upMD5 + "\n")
	b = fx.run()
	appended := "acme 1.1.0 " + fx.md5("acme") + "\nrack 3.1.0 fedcba9876543210fedcba9876543210\nsinatra 4.0.0 " + upMD5 + "\n"
	if got := fx.file(b, rows.BuildVersions); got != first+appended {
		t.Fatalf("the second run appended:\n%s\nwant:\n%s", strings.TrimPrefix(got, first), appended)
	}

	before := fx.file(b, rows.BuildVersions)
	if _, err := fx.t.RemoveFile(context.Background(), nil, blID, "acme", "1.0.0", gemver.Ruby, rows.StateTrashed); err != nil {
		t.Fatal(err)
	}
	if err := refreshInfo(context.Background(), fx.t, nil, blID, "acme"); err != nil {
		t.Fatal(err)
	}
	b = fx.run()
	if got, want := strings.TrimPrefix(fx.file(b, rows.BuildVersions), before), "acme -1.0.0 "+fx.md5("acme")+"\n"; got != want {
		t.Errorf("a removed version appended %q, want %q", got, want)
	}

	before = fx.file(b, rows.BuildVersions)
	if err := fx.t.SetInfoMD5(context.Background(), nil, blID, "acme", "99999999999999999999999999999999"); err != nil {
		t.Fatal(err)
	}
	b = fx.run()
	if got, want := strings.TrimPrefix(fx.file(b, rows.BuildVersions), before), "acme 1.1.0 99999999999999999999999999999999\n"; got != want {
		t.Errorf("a changed MD5 appended %q, want %q", got, want)
	}

	if again := fx.run(); again.Files[rows.BuildVersions] != b.Files[rows.BuildVersions] {
		t.Errorf("a run of the same state changed versions")
	}

	fx.now = time.Date(2027, 1, 1, 0, 5, 0, 0, time.UTC)
	fx.publish("acme", "1.2.0")
	b = fx.run()
	want = "created_at: 2027-01-01T00:05:00Z\n---\nacme 1.1.0,1.2.0 " + fx.md5("acme") + "\nrack 3.0.0,3.1.0 fedcba9876543210fedcba9876543210\nrails 8.0.0 " +
		upMD5 + "\nsinatra 4.0.0 " + upMD5 + "\n"
	if got := fx.file(b, rows.BuildVersions); got != want {
		t.Errorf("the month's first run:\n%s\nwant:\n%s", got, want)
	}
}

// TestR_GEMS_019_ANameIsTakenWholeFromItsFirstMember: a name both members hold is served from the local member with its lines alone; a
// claim that keeps the name away from the local takes it from the remote; a name the local loses comes from the remote, read whole.
func TestR_GEMS_019_ANameIsTakenWholeFromItsFirstMember(t *testing.T) {
	fx := newBuildFixture(t, nil)
	fx.publish("rack", "9.9.9")
	fx.upstream(upHeader + "rack 3.0.0,3.1.0 " + upMD5 + "\n")
	b := fx.run()
	if got, want := fx.file(b, rows.BuildVersions), "rack 9.9.9 "+fx.md5("rack")+"\n"; !strings.HasSuffix(got, "---\n"+want) {
		t.Errorf("a name in both members:\n%s\nwant the local's %q", got, want)
	}
	fx.away["rack"], fx.t.claims = blID, "claim-1"
	b = fx.run()
	if got := fx.file(b, rows.BuildVersions); !strings.HasSuffix(got, "rack -9.9.9,3.0.0,3.1.0 "+upMD5+"\n") {
		t.Errorf("a claim that keeps the name from the local:\n%s", got)
	}
	delete(fx.away, "rack")
	fx.t.claims = "claim-2"
	b = fx.run()
	if _, err := fx.t.RemoveFile(context.Background(), nil, blID, "rack", "9.9.9", gemver.Ruby, rows.StateTrashed); err != nil {
		t.Fatal(err)
	}
	b2 := fx.run()
	if got := strings.TrimPrefix(fx.file(b2, rows.BuildVersions), fx.file(b, rows.BuildVersions)); got != "rack -9.9.9,3.0.0,3.1.0 "+upMD5+"\n" {
		t.Errorf("a name the local lost appended %q", got)
	}
}

// TestR_GEMS_020_ANameWhoseServedInfoDiffersCarriesTheZeroMD5: a remote member's name carries the upstream's MD5 while its info is served
// unchanged, and 32 zeros where the remote holds a file its upstream no longer lists or its rules take a version out (Q-GEMS-25).
func TestR_GEMS_020_ANameWhoseServedInfoDiffersCarriesTheZeroMD5(t *testing.T) {
	fx := newBuildFixture(t, []rules.Rule{{Kind: rc.KindVersion, Name: "rails", Version: "8.0.0", Effect: rc.Block}})
	fx.upstream(upHeader + "rack 3.0.0 " + upMD5 + "\nrails 7.0.0,8.0.0 " + upMD5 + "\nsinatra 4.0.0 " + upMD5 + "\n")
	held := rows.File{
		RepoID: brID, Fold: "sinatra", Name: "sinatra", Version: "3.0.0", Platform: gemver.Ruby,
		Line: "3.0.0 |checksum:" + strings.Repeat("cd", 32),
	}
	if _, err := fx.t.LockGem(context.Background(), nil, brID, "sinatra", "sinatra"); err != nil {
		t.Fatal(err)
	}
	if err := fx.t.PutFile(context.Background(), nil, held); err != nil {
		t.Fatal(err)
	}
	b := fx.run()
	want := "---\nrack 3.0.0 " + upMD5 + "\nrails 7.0.0 " + zeroMD5 + "\nsinatra 4.0.0 " + zeroMD5 + "\n"
	if got := fx.file(b, rows.BuildVersions); !strings.HasSuffix(got, want) {
		t.Errorf("versions:\n%s\nwant the lines\n%s", got, want)
	}
}

// TestR_GEMS_020_AReindexRewritesTheBuildWhole: a reindex's run (R-REPO-016) writes the build anew mid-month, where a run of the same
// state does nothing: versions with the run's time and one line per name served now, so a name
// whose versions the remote's upstream removed is gone instead of listed and removed again; the remote's cursor set anew at the end of
// its whole file. Unit, over the twin, a versions file of a few hundred bytes; milliseconds.
func TestR_GEMS_020_AReindexRewritesTheBuildWhole(t *testing.T) {
	fx := newBuildFixture(t, nil)
	fx.publish("acme", "1.0.0")
	up := upHeader + "rack 3.0.0 " + upMD5 + "\nrails 8.0.0 " + upMD5 + "\n"
	fx.upstream(up)
	fx.run()
	fx.now = fx.now.Add(time.Hour)
	up += "rails -8.0.0 " + upMD5 + "\n"
	fx.upstream(up)
	appended := fx.run()
	if got := fx.file(appended, rows.BuildVersions); !strings.HasSuffix(got, "rails 8.0.0 "+upMD5+"\nrails -8.0.0 "+emptyInfoMD5+"\n") {
		t.Fatalf("the run before the reindex did not append the removal:\n%s", got)
	}

	fx.now = fx.now.Add(time.Minute)
	if again := fx.run(); again.Files[rows.BuildVersions] != appended.Files[rows.BuildVersions] {
		t.Fatalf("a run of the same state changed versions")
	}
	b := fx.runAs(true)
	want := "created_at: 2026-12-10T13:01:00Z\n---\nacme 1.0.0 " + fx.md5("acme") + "\nrack 3.0.0 " + upMD5 + "\n"
	if got := fx.file(b, rows.BuildVersions); got != want {
		t.Errorf("the reindex's versions:\n%s\nwant:\n%s", got, want)
	}
	if got := fx.file(b, rows.BuildNames); got != "---\nacme\nrack\n" {
		t.Errorf("the reindex's names %q", got)
	}
	if len(b.Cursors) != 1 || b.Cursors[0].Member != brID || b.Cursors[0].Offset != int64(len(up)) || !b.CreatedAt.Equal(fx.now) {
		t.Errorf("the reindex's cursors %+v and time %v, want the remote's at %d and %v", b.Cursors, b.CreatedAt, len(up), fx.now)
	}
	if fx.now = fx.now.Add(time.Minute); fx.run().Files[rows.BuildVersions] != b.Files[rows.BuildVersions] {
		t.Errorf("the run after the reindex changed versions, which nothing changed")
	}
}

// TestR_GEMS_020_AFirstBuildFetchesARemoteMembersVersions: the first run after a virtual repository's creation finds a remote member
// that stored no versions and fetches it once, so the build lists its gems; a later run reads what is stored, and only one after a change of
// the settings or a reindex asks a member again that stored nothing. An upstream that does not answer leaves its gems out, and the first read that finds the versions stored waits for a build with them instead of serving the one
// without (lacksMember). Unit, over the twin; milliseconds.
func TestR_GEMS_020_AFirstBuildFetchesARemoteMembersVersions(t *testing.T) {
	fx := newBuildFixture(t, nil)
	fx.publish("acme", "1.0.0")
	fetched, away := 0, true
	fx.fetch = func(_ context.Context, m formats.RepoRef) error {
		if fetched++; away || m.ID != brID {
			return errors.New("the upstream does not answer")
		}
		fx.upstream(upHeader + "rack 3.0.0 " + upMD5 + "\n")
		return nil
	}
	b := fx.run()
	if got := fx.file(b, rows.BuildNames); got != "---\nacme\n" || fetched != 1 {
		t.Fatalf("the build without the upstream: names %q after %d fetches", got, fetched)
	}
	states := func() []mstate {
		ms, err := readStates(context.Background(), fx.t, BuildRepoOf(&formats.Request{Repo: &fx.repo}).Members, nil)
		if err != nil {
			t.Fatal(err)
		}
		return ms
	}
	if lacksMember(b, states()) {
		t.Error("a build lacks a member that still has no versions stored")
	}
	fx.upstream(upHeader + "rack 3.0.0 " + upMD5 + "\n")
	if !lacksMember(b, states()) {
		t.Error("a build made before the member's versions were stored does not lack them")
	}
	if b = fx.run(); lacksMember(b, states()) || fetched != 1 || fx.file(b, rows.BuildNames) != "---\nacme\nrack\n" {
		t.Errorf("the build with the stored versions: names %q after %d fetches", fx.file(b, rows.BuildNames), fetched)
	}

	// Without the versions stored, a run after a gem's change asks nobody; one after a change of the settings and a reindex do.
	fx = newBuildFixture(t, nil)
	fx.publish("acme", "1.0.0")
	fetched = 0
	fx.fetch = func(context.Context, formats.RepoRef) error {
		fetched++
		return errors.New("the upstream does not answer")
	}
	fx.run()
	fx.publish("acme", "1.1.0")
	if b = fx.run(); fetched != 1 || !strings.Contains(fx.file(b, rows.BuildVersions), "acme 1.1.0 ") {
		t.Errorf("the run after a pushed gem: %d fetches in all, want the first run's one; versions:\n%s", fetched, fx.file(b, rows.BuildVersions))
	}
	fx.repo.Serving++
	if fx.run(); fetched != 2 {
		t.Errorf("the run after a change of the settings: %d fetches in all, want 2", fetched)
	}
	if fx.runAs(true); fetched != 3 {
		t.Errorf("the reindex: %d fetches in all, want 3", fetched)
	}

	fx, away = newBuildFixture(t, nil), false
	fetch := 0
	fx.fetch = func(context.Context, formats.RepoRef) error {
		fetch++
		fx.upstream(upHeader + "rack 3.0.0 " + upMD5 + "\n")
		return nil
	}
	if got := fx.file(fx.run(), rows.BuildNames); got != "---\nrack\n" || fetch != 1 {
		t.Errorf("the first build of a new repository: names %q after %d fetches", got, fetch)
	}
}

// TestR_GEMS_020_AMemberThatJoinsAppendsItsLines: the run after a member joined the repository keeps versions as it was, its header too, and adds the
// lines of the member's gems at its end. Unit, over the twin; milliseconds.
func TestR_GEMS_020_AMemberThatJoinsAppendsItsLines(t *testing.T) {
	fx := newBuildFixture(t, nil)
	fx.publish("acme", "1.0.0")
	fx.upstream(upHeader + "aaa 1.0.0 " + upMD5 + "\nrack 3.0.0 " + upMD5 + "\n")
	both := fx.repo.Members()
	fx.repo = repository.Assemble(fx.repo, both[:1], &both[0], 0)
	before := fx.run()
	if got := fx.file(before, rows.BuildNames); got != "---\nacme\n" {
		t.Fatalf("the build before the member joined: names %q", got)
	}
	fx.now = fx.now.Add(time.Hour)
	fx.repo = repository.Assemble(fx.repo, both, &both[0], 0)
	b := fx.run()
	if got, want := fx.file(b, rows.BuildVersions), fx.file(before, rows.BuildVersions)+"aaa 1.0.0 "+upMD5+"\nrack 3.0.0 "+upMD5+"\n"; got != want {
		t.Errorf("versions after the member joined:\n%s\nwant:\n%s", got, want)
	}
	if got := fx.file(b, rows.BuildNames); got != "---\naaa\nacme\nrack\n" || !b.CreatedAt.Equal(before.CreatedAt) {
		t.Errorf("names %q, created at %v, want the time of the build before, %v", got, b.CreatedAt, before.CreatedAt)
	}
}

// TestR_GEMS_019_ABuildKeepsTheMemberOfEachName: a run writes the member of each name it changed: a name that moves to another member
// with the same lines, one that nobody serves any more, which stays without a member until versions is written anew; a reindex writes
// every name served. Unit, over the twin; milliseconds.
func TestR_GEMS_019_ABuildKeepsTheMemberOfEachName(t *testing.T) {
	fx := newBuildFixture(t, nil)
	fx.publish("acme", "1.0.0")
	fx.publish("both", "1.0.0")
	line := func(n string) string { return n + " 1.0.0 " + fx.md5("both") + "\n" }
	fx.upstream(upHeader + line("both") + line("rack"))
	check := func(when string, b rows.Build, want map[string]int64) {
		t.Helper()
		if got := fx.t.nameMembers[bvID]; !maps.Equal(got, want) {
			t.Errorf("%s: members %v, want %v", when, got, want)
		}
		state, err := readServed(context.Background(), fx.t, b.Files[rows.BuildState], freeMeter())
		if err != nil {
			t.Fatal(err)
		}
		for n, m := range want {
			if m != 0 && (state[n] == nil || state[n].member != m) {
				t.Errorf("%s: the state's member of %s is not %d", when, n, m)
			}
		}
	}
	check("the first build", fx.run(), map[string]int64{"acme": blID, "both": blID, "rack": brID})
	fx.away["both"] = blID
	fx.repo.Serving++
	before := fx.file(fx.t.builds[bvID], rows.BuildVersions)
	b := fx.run()
	check("the same lines from another member", b, map[string]int64{"acme": blID, "both": brID, "rack": brID})
	if fx.file(b, rows.BuildVersions) != before {
		t.Error("versions changed although no served line did")
	}
	fx.away["acme"] = blID
	fx.repo.Serving++
	check("a name no member serves", fx.run(), map[string]int64{"acme": 0, "both": brID, "rack": brID})
	check("a reindex", fx.runAs(true), map[string]int64{"both": brID, "rack": brID})
}

// TestR_GEMS_020_AChangeOfANestedVirtualIsAnotherState: the serving version of a nested virtual repository is part of the state a build is made
// from, since its patterns and pin rules decide which member a name comes from.
func TestR_GEMS_020_AChangeOfANestedVirtualIsAnotherState(t *testing.T) {
	if configOf(BuildRepo{Nested: []string{"9:1"}}, "") == configOf(BuildRepo{Nested: []string{"9:2"}}, "") {
		t.Error("the state is the same after a change of the nested repository")
	}
}

// TestR_GEMS_020_TheClaimsOfABuildAreThoseOfItsRepositories: the claims a build's configuration names are those of the virtual repository, of
// each nested one and of every member, one that is switched off too, since its claims stay in effect.
func TestR_GEMS_020_TheClaimsOfABuildAreThoseOfItsRepositories(t *testing.T) {
	repo := func(id, key string, class formats.Class) repository.Repository {
		return repository.Repository{
			ID: id, Name: qname.Repo{Project: "it", Key: key}, Class: class, Format: string(ID), Lifecycle: repository.Active,
		}
	}
	off := repo("5", "gems-off", formats.Local)
	off.Disabled = true
	nested := repository.Assemble(repo("9", "gems-nested", formats.Virtual), []repository.Repository{off, repo("3", "gems-remote", formats.Remote)}, nil, 0)
	v := repository.Assemble(repo("1", "gems", formats.Virtual), []repository.Repository{repo("2", "gems-local", formats.Local), nested}, nil, 0)
	if got, want := BuildRepoOf(&formats.Request{Repo: &v}).ClaimRepos, []int64{1, 9, 2, 5, 3}; !slices.Equal(got, want) {
		t.Errorf("the claims of the repositories %v, want %v", got, want)
	}
	remote := repo("3", "gems-remote", formats.Remote)
	if got := BuildRepoOf(&formats.Request{Repo: &remote}).ClaimRepos; !slices.Equal(got, []int64{3}) {
		t.Errorf("the claims of a remote's build are those of %v, want its own", got)
	}
}

// TestR_GEMS_020_ABuildFollowsTheLastOneAfterAsLongAsThatOneTook: a run that a pushed gem asks for, one second after a build that took ten, builds
// nothing and asks for a run in nine; then it builds. The pause is at most the interval. A change of the settings, a reindex and a first
// build do not wait, and a run that finds the build current asks for none. Unit, over the twin with a clock; milliseconds.
func TestR_GEMS_020_ABuildFollowsTheLastOneAfterAsLongAsThatOneTook(t *testing.T) {
	fx := newBuildFixture(t, nil)
	fx.publish("acme", "1.0.0")
	before := time.Now()
	fx.run()
	if fx.t.started.Before(before) || fx.t.started.After(time.Now()) {
		t.Errorf("the build began at %v by its run, want a time since %v", fx.t.started, before)
	}
	step := func(what string, took, later time.Duration, whole bool, version string, want ...time.Duration) {
		t.Helper()
		fx.t.took, fx.t.pauses = map[int64]time.Duration{bvID: took}, nil
		last := fx.t.builds[bvID].BuiltAt
		fx.now = last.Add(later)
		if version != "" {
			fx.publish("acme", version)
		}
		b := fx.runAs(whole)
		if !slices.Equal(fx.t.pauses, want) {
			t.Errorf("%s: the next runs were asked for after %v, want %v", what, fx.t.pauses, want)
		}
		if built := b.BuiltAt.After(last); built != (len(want) == 0) {
			t.Errorf("%s: built %t, want %t", what, built, !built)
		}
	}
	step("a push one second after a build of ten", 10*time.Second, time.Second, false, "1.1.0", 9*time.Second)
	step("the run after the pause", 10*time.Second, 10*time.Second, false, "")
	step("a push within the longest pause", time.Hour, time.Second, false, "1.2.0", twinInterval-time.Second)
	step("the run after the longest pause", time.Hour, twinInterval, false, "")
	step("a reindex", 10*time.Second, time.Second, true, "1.3.0")
	fx.repo.Serving++
	step("a change of the settings", 10*time.Second, time.Second, false, "1.4.0")
	last := fx.t.builds[bvID]
	if fx.t.pauses = nil; fx.run().BuiltAt != last.BuiltAt || len(fx.t.pauses) != 0 {
		t.Errorf("a run that finds the build current stored one, or asked for another after %v", fx.t.pauses)
	}
}

// openedBlobs counts the blobs a run opens: a member's stored versions among them.
type openedBlobs struct {
	*twin
	n int
}

func (o *openedBlobs) OpenBlob(ctx context.Context, b rows.Blob, off, n int64) (io.ReadCloser, error) {
	o.n++
	return o.twin.OpenBlob(ctx, b, off, n)
}

// TestR_GEMS_020_ABuildFollowsWhatTheRepositoriesServe: a change that left the serving version of the virtual repository, of a nested one
// and of its members (a description's, R-REPO-011) leaves the build current: the run opens nothing and stores nothing. A change that raised a
// member's or the virtual repository's builds. Unit, over the twin; milliseconds.
func TestR_GEMS_020_ABuildFollowsWhatTheRepositoriesServe(t *testing.T) {
	fx := newBuildFixture(t, nil)
	fx.publish("acme", "1.0.0")
	fx.upstream(upHeader + "rack 3.0.0 " + upMD5 + "\n")
	first := fx.run()
	st := &openedBlobs{twin: fx.t}
	run := func() rows.Build {
		t.Helper()
		st.n, fx.now = 0, fx.now.Add(time.Hour)
		if err := RunIndex(context.Background(), st, fx, bvID, false, fx.now); err != nil {
			t.Fatal(err)
		}
		return fx.t.builds[bvID]
	}
	members := fx.repo.Members()
	fx.repo.Version++
	for i := range members {
		members[i].Version++
	}
	if b := run(); st.n != 0 || b.Fingerprint != first.Fingerprint || !b.BuiltAt.Equal(first.BuiltAt) {
		t.Errorf("the run after a change of the configuration version alone opened %d blobs and stored a build: %v, want neither", st.n, b.Fingerprint != first.Fingerprint)
	}
	last := first
	for what, raise := range map[string]*int64{"the virtual repository's": &fx.repo.Serving, "the remote member's": &members[1].Serving} {
		*raise++
		b := run()
		if st.n == 0 || b.Fingerprint == last.Fingerprint || b.Config == last.Config {
			t.Errorf("the run after a change of %s serving version opened %d blobs and stored a build: %v", what, st.n, b.Fingerprint != last.Fingerprint)
		}
		last = b
	}
}

// claimedMeanwhile commits a claim change while a run reads the digest of the claims: the digest holds it, the replica's copy does not.
type claimedMeanwhile struct {
	*twin
	commit func()
}

func (c *claimedMeanwhile) ClaimsFingerprint(ctx context.Context, repos []int64) (string, error) {
	if c.commit != nil {
		c.commit()
		c.commit = nil
	}
	return c.twin.ClaimsFingerprint(ctx, repos)
}

// TestR_GEMS_020_ARunDecidesByTheClaimsItsBuildIsNamedAfter: a build names the claims it is made under, so its run takes no name by older
// ones, whether the claim was stored before the run started or while it read the claims' digest; and a run that a change of the settings
// asked for reads that change. Unit, over the twin; milliseconds.
func TestR_GEMS_020_ARunDecidesByTheClaimsItsBuildIsNamedAfter(t *testing.T) {
	setup := func(t *testing.T) (*buildFixture, rows.Build) {
		fx := newBuildFixture(t, nil)
		fx.publish("acme", "1.0.0")
		fx.upstream(upHeader + "rack 3.0.0 " + upMD5 + "\n")
		first := fx.run()
		if got := fx.file(first, pathNames); !strings.Contains(got, "rack") {
			t.Fatalf("names of the first build: %q, want rack", got)
		}
		return fx, first
	}
	// claim stores a claim that keeps rack from the remote member.
	claim := func(fx *buildFixture) func() {
		return func() {
			fx.t.claims = "claimed"
			fx.behind = func() { fx.away["rack"] = brID }
		}
	}
	check := func(t *testing.T, fx *buildFixture, st Store) {
		t.Helper()
		fx.now = fx.now.Add(time.Hour)
		if err := RunIndex(context.Background(), st, fx, bvID, false, fx.now); err != nil {
			t.Fatal(err)
		}
		if got := fx.file(fx.t.builds[bvID], pathNames); strings.Contains(got, "rack") {
			t.Errorf("names after the claim: %q, want no rack", got)
		}
	}
	t.Run("a claim stored before the run", func(t *testing.T) {
		fx, _ := setup(t)
		claim(fx)()
		check(t, fx, fx.t)
	})
	t.Run("a claim stored while the run reads the digest", func(t *testing.T) {
		fx, _ := setup(t)
		check(t, fx, &claimedMeanwhile{twin: fx.t, commit: claim(fx)})
	})
	t.Run("a change of the settings", func(t *testing.T) {
		fx, first := setup(t)
		fx.behind = func() { fx.repo.Serving++ }
		fx.now = fx.now.Add(time.Hour)
		if b := fx.run(); b.Config == first.Config {
			t.Error("the run left the build of the settings before the change")
		}
	})
}
