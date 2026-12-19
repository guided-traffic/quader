package rubygems

import (
	"context"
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
	b.KeepsAway = func(_ context.Context, m formats.RepoRef, name string) (bool, error) {
		return fx.away[name] == m.ID, nil
	}
	return b, true, nil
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
			RepoID: blID, Fold: fold, Name: name, Version: v, Platform: gemver.Ruby, OriginalPlatform: gemver.Ruby,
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

// run is one run of the job; the build's interval is no bound here.
func (fx *buildFixture) run() rows.Build {
	fx.tb.Helper()
	return fx.runAs(false, 0)
}

// runAs is one run of the job with a reindex's whole and the interval.
func (fx *buildFixture) runAs(whole bool, interval time.Duration) rows.Build {
	fx.tb.Helper()
	if err := RunIndex(context.Background(), fx.t, fx, bvID, whole, interval, fx.now); err != nil {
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
		RepoID: brID, Fold: "sinatra", Name: "sinatra", Version: "3.0.0", Platform: gemver.Ruby, OriginalPlatform: gemver.Ruby,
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
// state does nothing and one within the interval only asks again: versions with the run's time and one line per name served now, so a name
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
	if got := fx.file(appended, rows.BuildVersions); !strings.HasSuffix(got, "rails 8.0.0 "+upMD5+"\nrails -8.0.0 "+zeroMD5+"\n") {
		t.Fatalf("the run before the reindex did not append the removal:\n%s", got)
	}

	fx.now = fx.now.Add(time.Minute)
	if again := fx.runAs(false, time.Hour); again.Files[rows.BuildVersions] != appended.Files[rows.BuildVersions] {
		t.Fatalf("a run of the same state within the interval changed versions")
	}
	b := fx.runAs(true, time.Hour)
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
