package conda

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"slices"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/conda/condatest"
	"github.com/guided-traffic/quader/internal/formats/conda/repodata"
	"github.com/guided-traffic/quader/internal/formats/conda/rows"
	"github.com/guided-traffic/quader/internal/formats/formattest"
	"github.com/guided-traffic/quader/internal/observability"
	"github.com/guided-traffic/quader/internal/qname"
	rc "github.com/guided-traffic/quader/internal/remotecuration"
	"github.com/guided-traffic/quader/internal/remotecuration/rules"
	"github.com/guided-traffic/quader/internal/repository"
)

// buildFixture is a virtual repository (30) over a local member (10, the Host's repository) and a remote member (20) whose stored indexes
// are a channel's, in one twin; claimed is the name a claim keeps away from the remote.
type buildFixture struct {
	h       *formattest.Host
	t       *twin
	src     *fakeSource
	claimed string
}

// fakeSource is the repository model of the replica that runs the job; behind applies what is stored and the replica has not seen yet.
type fakeSource struct {
	repos  map[int64]BuildRepo
	behind func()
}

func (s *fakeSource) CatchUp(context.Context) error {
	if s.behind != nil {
		s.behind()
		s.behind = nil
	}
	return nil
}

func (s *fakeSource) BuildRepository(_ context.Context, id int64, _ string) (BuildRepo, bool, error) {
	r, ok := s.repos[id]
	return r, ok, nil
}

func newBuildFixture(t *testing.T, local []condatest.Spec, remote []condatest.Spec) *buildFixture {
	t.Helper()
	return newBuildFixtureAt(t, nil, local, remote)
}

// newBuildFixtureAt is newBuildFixture whose twin has the clock now; nil is time.Now.
func newBuildFixtureAt(t *testing.T, now func() time.Time, local []condatest.Spec, remote []condatest.Spec) *buildFixture {
	t.Helper()
	o := hostOptions()
	o.RepoID = 10
	h := formattest.NewHost(New(), o)
	tw := twinOf(h)
	tw.now = now
	for _, s := range local {
		if err := uploaded(s)(h); err != nil {
			t.Fatal(err)
		}
	}
	for p, b := range condatest.NewChannel(remote, condatest.ChannelOptions{}).Docs {
		tw.storeDocument(20, p, b)
	}
	ref := func(id int64, key string, c formats.Class) formats.RepoRef {
		return formats.RepoRef{ID: id, Name: qname.Repo{Project: "it", Key: key}, Class: c, Format: ID}
	}
	fx := &buildFixture{h: h, t: tw, claimed: "acme-claimed"}
	fx.src = &fakeSource{repos: map[int64]BuildRepo{
		10: {Ref: ref(10, "local", formats.Local)},
		30: {
			Ref: ref(30, "all", formats.Virtual), Serving: 1, Admitted: true,
			// The remote first in the list: the build takes the local member first all the same.
			Members: []BuildMember{{Ref: ref(20, "remote", formats.Remote), Serving: 1}, {Ref: ref(10, "local", formats.Local), Serving: 1}},
			KeepsPackage: func(_ context.Context, m formats.RepoRef, name string) (bool, error) {
				return m.ID == 20 && name == fx.claimed, nil
			},
		},
	}}
	return fx
}

// files are the file names of a subdir's build, sorted, and the build's members.
func (fx *buildFixture) files(t *testing.T, subdir string) ([]string, []int64) {
	t.Helper()
	b, found, err := fx.t.Build(context.Background(), 30, subdir)
	if err != nil || !found || !b.Built() {
		t.Fatalf("the build of %s: %+v %v %v", subdir, b, found, err)
	}
	rc, err := fx.t.OpenDocument(context.Background(), b.Doc)
	if err != nil {
		t.Fatal(err)
	}
	r, _, err := classicReader(t.Context(), rc, true)
	if err != nil {
		t.Fatal(err)
	}
	plain, err := io.ReadAll(r)
	if err != nil {
		t.Fatal(err)
	}
	var doc struct {
		Info          map[string]any             `json:"info"`
		Packages      map[string]json.RawMessage `json:"packages"`
		PackagesConda map[string]json.RawMessage `json:"packages.conda"`
	}
	if err := json.Unmarshal(plain, &doc); err != nil {
		t.Fatalf("the build of %s does not read: %v", subdir, err)
	}
	if doc.Info["subdir"] != subdir || doc.Info["base_url"] != nil {
		t.Errorf("the build's info is %v, want the subdir %s and no base_url", doc.Info, subdir)
	}
	var out []string
	for f := range doc.Packages {
		out = append(out, f)
	}
	for f := range doc.PackagesConda {
		out = append(out, f)
	}
	slices.Sort(out)
	return out, b.Members
}

func (fx *buildFixture) run(t *testing.T, subdir string, reindex bool) {
	t.Helper()
	if err := RunIndex(context.Background(), fx.t, fx.src, 30, []string{subdir}, reindex, time.Minute); err != nil {
		t.Fatal(err)
	}
}

// TestR_CONDA_018_TheBuildMakesTheChoiceOfTheVirtualRepository: the job's build of a virtual repository's classic index over a local and
// a remote member's stored indexes takes each name from one member as R-CONDA-017's choice does (Q-CONDA-14): a name both hold from the
// local member, which the resolution order puts first; a noarch build of the local member keeps the remote's linux-64 builds of the name
// out; a claim keeps a name away from the remote. The build is current while nothing changed; a change within the interval asks for the
// build again instead of building; a reindex builds whatever the state. Unit, the twin, eight packages of under a kilobyte, milliseconds.
func TestR_CONDA_018_TheBuildMakesTheChoiceOfTheVirtualRepository(t *testing.T) {
	hello := condatest.Spec{Name: "acme-hello", Version: "1.0.0", Build: "py_0", Noarch: "python", Data: "the local acme-hello"}
	tool := condatest.Spec{Name: "acme-tool", Version: "2.1", Build: "py_0", Noarch: "generic"}
	upHello := condatest.Spec{Name: "acme-hello", Version: "1.1.0", Build: "py_0", Noarch: "python"}
	upOther := condatest.Spec{Name: "acme-other", Version: "1.0", Build: "py_0", Noarch: "python"}
	upClaimed := condatest.Spec{Name: "acme-claimed", Version: "1.0", Build: "py_0", Noarch: "python"}
	upTool := condatest.Spec{Name: "acme-tool", Version: "2.0", Build: "h0_0", Subdir: "linux-64"}
	upBin := condatest.Spec{Name: "acme-bin", Version: "1.0", Build: "h0_0", Subdir: "linux-64"}
	fx := newBuildFixture(t, []condatest.Spec{hello, tool}, []condatest.Spec{upHello, upOther, upClaimed, upTool, upBin})

	fx.run(t, noarch, false)
	fx.run(t, "linux-64", false)
	got, members := fx.files(t, noarch)
	want := []string{condatest.FileName(hello), condatest.FileName(upOther), condatest.FileName(tool)}
	slices.Sort(want)
	if !slices.Equal(got, want) {
		t.Errorf("the noarch build lists %v, want %v", got, want)
	}
	if !slices.Equal(members, []int64{10, 20}) {
		t.Errorf("the build's members are %v, want the local member before the remote one", members)
	}
	if got, _ := fx.files(t, "linux-64"); !slices.Equal(got, []string{condatest.FileName(upBin)}) {
		t.Errorf("the linux-64 build lists %v, want [%s]: the local noarch acme-tool keeps the remote's out", got, condatest.FileName(upBin))
	}

	before, _, _ := fx.t.Build(context.Background(), 30, noarch)
	fx.run(t, noarch, false)
	if after, _, _ := fx.t.Build(context.Background(), 30, noarch); after.Doc != before.Doc || !after.BuiltAt.Equal(before.BuiltAt) {
		t.Error("a build of an unchanged state was built again")
	}

	fresh := condatest.Spec{Name: "acme-fresh", Version: "0.1", Build: "py_0", Noarch: "python"}
	if err := uploaded(fresh)(fx.h); err != nil {
		t.Fatal(err)
	}
	asked := fx.t.requested
	fx.run(t, noarch, false)
	if fx.t.requested != asked+1 {
		t.Error("a change within the interval did not ask for the build after it")
	}
	if got, _ := fx.files(t, noarch); slices.Contains(got, condatest.FileName(fresh)) {
		t.Error("a change within the interval was built at once")
	}
	fx.run(t, noarch, true)
	if got, _ := fx.files(t, noarch); !slices.Contains(got, condatest.FileName(fresh)) {
		t.Errorf("the reindex's build lists %v, without acme-fresh", got)
	}
}

// TestR_CONDA_018_TheBuildLogsWhatItLeftOut: the job says in one line per member how many records of its index it left out, with the
// repository, the subdir and the member, for a virtual repository and for a remote with rules, whose one member is itself; a build that
// left nothing out says nothing. Unit, the twin, two packages of under a kilobyte, milliseconds.
func TestR_CONDA_018_TheBuildLogsWhatItLeftOut(t *testing.T) {
	hello := condatest.Spec{Name: "acme-hello", Version: "1.0.0", Build: "py_0", Noarch: "python"}
	other := condatest.Spec{Name: "acme-other", Version: "1.0", Build: "py_0", Noarch: "python"}
	fx := newBuildFixture(t, []condatest.Spec{{Name: "acme-local", Version: "1.0", Build: "py_0", Noarch: "python"}}, []condatest.Spec{hello, other})
	remote := fx.src.repos[30].Members[0].Ref
	blocked, err := rules.Compile(rc.AllExceptBlocked, 1, []rules.Rule{{Kind: rc.KindPackage, Name: "acme-blocked", Effect: rc.Block}}, nil, rules.Canon{})
	if err != nil {
		t.Fatal(err)
	}
	fx.src.repos[20] = BuildRepo{Ref: remote, Serving: 1, Rules: blocked}
	logged := func(id int64) []map[string]any {
		t.Helper()
		var log bytes.Buffer
		ctx := observability.ContextWithLogger(t.Context(), slog.New(slog.NewJSONHandler(&log, nil)))
		if err := RunIndex(ctx, fx.t, fx.src, id, []string{noarch}, true, time.Minute); err != nil {
			t.Fatal(err)
		}
		var out []map[string]any
		for d := json.NewDecoder(&log); d.More(); {
			var line map[string]any
			if err := d.Decode(&line); err != nil {
				t.Fatal(err)
			}
			out = append(out, line)
		}
		return out
	}
	if got := logged(30); len(got) != 0 {
		t.Errorf("a build that left nothing out logged %v", got)
	}
	// The record of acme-hello says another version than its file name.
	plain := condatest.NewChannel([]condatest.Spec{hello, other}, condatest.ChannelOptions{}).Docs[noarch+"/"+FileRepodata]
	zst, err := repodata.Compress(bytes.Replace(plain, []byte(`"version":"1.0.0"`), []byte(`"version":"9.0.0"`), 1))
	if err != nil {
		t.Fatal(err)
	}
	fx.t.storeDocument(20, noarch+"/"+FileRepodataZst, zst)
	for id, repo := range map[int64]string{30: "it/all", 20: "it/remote"} {
		got := logged(id)
		if len(got) != 1 {
			t.Fatalf("the build of %s logged %v, want one line", repo, got)
		}
		l := got[0]
		if l["repository"] != repo || l["member"] != "it/remote" || l["subdir"] != noarch || l["unreadable"] != 1.0 || l["duplicate"] != 0.0 ||
			l["first"] != `the record of "`+condatest.FileName(hello)+`" is of another file or names an address of its own` {
			t.Errorf("the build of %s logged %v", repo, l)
		}
	}
}

// TestR_CONDA_018_ARequestAsksForABuildOnceWhatIsServedChanged: a request of a filtered remote's classic index finds its build current
// after a change that left the remote's serving version (a description's, repositories-and-proxy.md R-REPO-011), and asks for the next one
// after a change that raised it. Unit, the twin, one package of under a kilobyte, milliseconds.
func TestR_CONDA_018_ARequestAsksForABuildOnceWhatIsServedChanged(t *testing.T) {
	fx := newBuildFixture(t, nil, []condatest.Spec{{Name: "acme-hello", Version: "1.0.0", Build: "py_0", Noarch: "python"}})
	repo, err := repository.WithRules(repository.Repository{
		ID: "20", Name: qname.Repo{Project: "it", Key: "remote"}, Class: formats.Remote, Format: string(ID), Lifecycle: repository.Active,
	}, rc.AllExceptBlocked, []rules.Rule{{Kind: rc.KindPackage, Name: "acme-blocked", Effect: rc.Block}}, rules.Canon{})
	if err != nil {
		t.Fatal(err)
	}
	rq := &formats.Request{Host: fx.h, Repo: &repo}
	fx.t.onRequest = func(id int64, subdir string) error {
		fx.src.repos[id] = BuildRepo{Ref: rq.RepoRef(), Serving: repo.Serving, Rules: repo.Delivery()}
		return RunIndex(context.Background(), fx.t, fx.src, id, []string{subdir}, false, 0)
	}
	for _, step := range []struct {
		what   string
		change func()
		asked  int
	}{
		{"the first request", func() {}, 1},
		{"a change of the configuration version alone", func() { repo.Version++ }, 1},
		{"a change of the serving version", func() { repo.Serving++ }, 2},
	} {
		step.change()
		if _, err := remoteBuilt(context.Background(), rq, repo.Delivery(), noarch); err != nil {
			t.Fatalf("%s: %v", step.what, err)
		}
		if fx.t.requested != step.asked {
			t.Errorf("%s: %d builds asked for so far, want %d", step.what, fx.t.requested, step.asked)
		}
	}
}

// TestR_CONDA_018_AReindexWritesALocalRepositorysShardsAgain: R-REPO-016's reindex of a local Conda repository writes every name's shard
// again from its records (formats/conda.md R-CONDA-010): a shard lost outside a commit is current again, and the revision is raised.
// Unit, the twin, one package, milliseconds.
func TestR_CONDA_018_AReindexWritesALocalRepositorysShardsAgain(t *testing.T) {
	hello := condatest.Spec{Name: "acme-hello", Version: "1.0.0", Build: "py_0", Noarch: "python"}
	fx := newBuildFixture(t, []condatest.Spec{hello}, nil)
	ctx := context.Background()
	index := func() map[string][32]byte {
		out := map[string][32]byte{}
		if err := fx.t.ShardIndex(ctx, 10, noarch, func(rows.Revision) error { return nil }, func(e rows.ShardEntry) error {
			out[e.Name] = e.SHA256
			return nil
		}); err != nil {
			t.Fatal(err)
		}
		return out
	}
	want := index()
	rev, _ := fx.t.Revision(ctx, 10)
	if err := fx.t.DropShard(ctx, nil, 10, noarch, "acme-hello", time.Now()); err != nil {
		t.Fatal(err)
	}
	if len(index()) != 0 {
		t.Fatal("the shard was not dropped")
	}
	if err := RunIndex(ctx, fx.t, fx.src, 10, nil, true, time.Minute); err != nil {
		t.Fatal(err)
	}
	if got := index(); len(got) != 1 || got["acme-hello"] != want["acme-hello"] {
		t.Errorf("the reindex wrote %v, want %v", got, want)
	}
	if now, _ := fx.t.Revision(ctx, 10); now.Revision <= rev.Revision {
		t.Errorf("the revision is %d, was %d: the reindex did not raise it", now.Revision, rev.Revision)
	}
}

// claimedMeanwhile is the twin with a claim stored while a run reads the claims' digest: the digest holds it.
type claimedMeanwhile struct {
	*twin
	commit func()
}

func (c *claimedMeanwhile) ClaimsFingerprint(ctx context.Context) (string, error) {
	if c.commit != nil {
		c.commit()
		c.commit = nil
	}
	return c.twin.ClaimsFingerprint(ctx)
}

// TestR_CONDA_018_ARunDecidesByTheClaimsItsBuildIsNamedAfter: a build names the claims it is made under, so its run takes no name by older
// ones, whether the claim was stored before the run started or while it read the claims' digest; and a run that a change of the settings
// asked for reads that change. Unit, the twin, two packages of under a kilobyte, milliseconds.
func TestR_CONDA_018_ARunDecidesByTheClaimsItsBuildIsNamedAfter(t *testing.T) {
	up := condatest.Spec{Name: "acme-other", Version: "1.0", Build: "py_0", Noarch: "python"}
	setup := func(t *testing.T) *buildFixture {
		fx := newBuildFixture(t, []condatest.Spec{{Name: "acme-hello", Version: "1.0.0", Build: "py_0", Noarch: "python"}}, []condatest.Spec{up})
		fx.run(t, noarch, false)
		if got, _ := fx.files(t, noarch); !slices.Contains(got, condatest.FileName(up)) {
			t.Fatalf("the first build lists %v, want acme-other", got)
		}
		return fx
	}
	// claim stores a claim that keeps acme-other from the remote member.
	claim := func(fx *buildFixture) func() {
		return func() {
			fx.t.claims = "claimed"
			fx.src.behind = func() { fx.claimed = "acme-other" }
		}
	}
	check := func(t *testing.T, fx *buildFixture, st Store) {
		t.Helper()
		if err := RunIndex(t.Context(), st, fx.src, 30, []string{noarch}, false, 0); err != nil {
			t.Fatal(err)
		}
		if got, _ := fx.files(t, noarch); slices.Contains(got, condatest.FileName(up)) {
			t.Errorf("the build after the claim lists %v, want no acme-other", got)
		}
	}
	t.Run("a claim stored before the run", func(t *testing.T) {
		fx := setup(t)
		claim(fx)()
		check(t, fx, fx.t)
	})
	t.Run("a claim stored while the run reads the digest", func(t *testing.T) {
		fx := setup(t)
		check(t, fx, &claimedMeanwhile{twin: fx.t, commit: claim(fx)})
	})
	t.Run("a change of the settings", func(t *testing.T) {
		fx := setup(t)
		before, _, _ := fx.t.Build(t.Context(), 30, noarch)
		fx.src.behind = func() {
			r := fx.src.repos[30]
			r.Serving++
			fx.src.repos[30] = r
		}
		if err := RunIndex(t.Context(), fx.t, fx.src, 30, []string{noarch}, false, 0); err != nil {
			t.Fatal(err)
		}
		if after, _, _ := fx.t.Build(t.Context(), 30, noarch); after.Fingerprint == before.Fingerprint {
			t.Error("the run left the build of the settings before the change")
		}
	})
}
