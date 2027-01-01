package conda

import (
	"bytes"
	"cmp"
	"context"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"maps"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/auth/principal"
	"github.com/guided-traffic/quader/internal/authz"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/conda/condatest"
	"github.com/guided-traffic/quader/internal/formats/conda/repodata"
	"github.com/guided-traffic/quader/internal/formats/formattest"
	"github.com/guided-traffic/quader/internal/qname"
	"github.com/guided-traffic/quader/internal/repository"
)

// viewCaller is a caller of the virtual repository of viewFixture: what it reads of the local and of the remote member (nil: the member
// whole), and the name of its read set of the remote member ("": its scope states none).
type viewCaller struct {
	local, remote func(name string) bool
	set           string
	// lacks says that it may not read the third member, whose build the stored one then is not the caller's.
	lacks bool
	// nothing says that it reads no name of the remote member, which the plan names all the same.
	nothing bool
	// system says that the read is Quader's own.
	system bool
	// unsealed says that the host has no key to seal its marks with.
	unsealed bool
}

// The names of the members of viewFixture.
var (
	viewLocal  = qname.Repo{Project: "it", Key: "local"}
	viewThird  = qname.Repo{Project: "it", Key: "third"}
	viewRemote = qname.Repo{Project: "it", Key: "remote"}
)

// viewFixture is a virtual repository over a local member with acme-hello and acme-tool in noarch and acme-platform in linux-64, an empty local one and a remote one with another
// acme-hello, acme-other and acme-lib, whose shard index has an entry with an empty name besides.
type viewFixture struct {
	t  *testing.T
	f  *Format
	h  *formattest.Host
	tw *twin
	up *sourceRemote
	// caller is the caller of a request, unless callers names another one by the request's X-Caller.
	caller  viewCaller
	callers map[string]viewCaller
	// opened, when set, runs before a document of the remote member is opened, with the X-Caller of the request it is opened for.
	opened func(caller string) error
	// unread is a version whose files of the local member no caller may read.
	unread string
	// away names, per member, the package a claim keeps from it.
	away map[qname.Repo]string
	// refuse, when set, answers a request to the engine of the remote member for the caller of the name before the upstream does.
	refuse func(caller, path string) error
	// unnamed is the hash of the shard of the empty name.
	unnamed [32]byte
	// bounded makes the host's cache keep no document of more than keeps bytes, none at all at 0.
	bounded bool
	keeps   int
	// rendering counts the shared renders that run, renders those that ran.
	rendering, renders atomic.Int64
}

// fixtureNow is one time for every change of a fixture whose bytes a test compares with another one's: an index states the time of the
// newest change, and the one of a virtual repository the newest of its members', so it is later than the created_at of a condatest channel.
func fixtureNow() time.Time { return time.Date(2027, 1, 1, 12, 0, 0, 0, time.UTC) }

func newViewFixture(t *testing.T, held int) *viewFixture {
	t.Helper()
	spec := func(name, version string) condatest.Spec {
		return condatest.Spec{Name: name, Version: version, Build: "py_0", Noarch: "python"}
	}
	platform := condatest.Spec{Name: "acme-platform", Version: "1.0", Build: "h0_0", Subdir: "linux-64"}
	b := newBuildFixtureAt(t, fixtureNow, []condatest.Spec{spec("acme-hello", "1.0"), spec("acme-tool", "1.0"), platform}, nil)
	c := condatest.NewChannel([]condatest.Spec{spec("acme-hello", "2.0"), spec("acme-other", "1.0"), spec("acme-lib", "1.0")}, condatest.ChannelOptions{})
	x := &viewFixture{t: t, f: New(), tw: b.t, up: &sourceRemote{MemRemote: &formattest.MemRemote{Docs: maps.Clone(c.Docs), Artifacts: maps.Clone(c.Shards)}}}
	ix, err := repodata.ReadShardIndex(t.Context(), c.Docs[noarch+"/"+FileShardIndex], shardLimits())
	if err != nil {
		t.Fatal(err)
	}
	shard, sum, err := repodata.WriteShard(repodata.Shard{})
	if err != nil {
		t.Fatal(err)
	}
	x.unnamed, ix.Shards[""] = sum, sum
	x.up.Artifacts[shardPath(noarch, sum)] = shard
	if x.up.Docs[noarch+"/"+FileShardIndex], err = repodata.WriteShardIndex(ix); err != nil {
		t.Fatal(err)
	}
	for p, doc := range x.up.Docs {
		x.tw.storeDocument(20, p, doc)
	}
	x.f.bounds.HeldIndex, x.f.now = held, x.tw.clock
	o := hostOptions()
	o.Class, o.RepoID, o.RepoKey, o.Data, o.Remote, o.Resolver = formats.Virtual, 30, "all", x.tw, viewRemoteOf{x.up, x}, viewResolver{x: x}
	o.Allow = func(tg formats.Target) error {
		if cp, ok := parsePath(tg.Path); ok && cp.kind == kindFile && x.caller.local != nil && (!x.caller.local(cp.file.Name) || cp.file.Version == x.unread) {
			return notFound(tg.Path)
		}
		return nil
	}
	for _, m := range []struct {
		id    string
		name  qname.Repo
		class formats.Class
	}{{"10", viewLocal, formats.Local}, {"11", viewThird, formats.Local}, {"20", viewRemote, formats.Remote}} {
		o.Members = append(o.Members, repository.Repository{ID: m.id, Name: m.name, Class: m.class, Format: string(ID), Lifecycle: repository.Active, Version: 1})
	}
	x.h = formattest.NewHost(x.f, o)
	x.tw.buildsFor(x.h)
	if err := x.tw.RequestBuild(t.Context(), 30, noarch); err != nil {
		t.Fatal(err)
	}
	return x
}

// callerOf is the caller of the request.
func (x *viewFixture) callerOf(rq *formats.Request) viewCaller {
	if c, ok := x.callers[rq.Header.Get("X-Caller")]; ok {
		return c
	}
	return x.caller
}

// viewRemoteOf is the engine of the remote member: no render that callers share may call it.
type viewRemoteOf struct {
	*sourceRemote
	x *viewFixture
}

func (r viewRemoteOf) called(rq *formats.Request, path string) error {
	if r.x.callers == nil && r.x.rendering.Load() != 0 { // with several callers another one's render may run
		r.x.t.Errorf("a shared render asked the engine of the remote member for %s", path)
	}
	if r.x.refuse != nil {
		return r.x.refuse(rq.Header.Get("X-Caller"), path)
	}
	return nil
}

func (r viewRemoteOf) Metadata(ctx context.Context, rq *formats.Request, p formats.Path, variant string) (*formats.RemoteDocument, error) {
	if err := r.called(rq, p.Path); err != nil {
		return nil, err
	}
	d, err := r.sourceRemote.Metadata(ctx, rq, p, variant)
	if err != nil || r.x.opened == nil {
		return d, err
	}
	out := *d
	out.Open = func(ctx context.Context) (io.ReadCloser, error) {
		if err := r.x.opened(rq.Header.Get("X-Caller")); err != nil {
			return nil, err
		}
		return d.Open(ctx)
	}
	return &out, nil
}

func (r viewRemoteOf) Artifact(ctx context.Context, rq *formats.Request, p formats.Path, want formats.Digests, w http.ResponseWriter) error {
	if err := r.called(rq, p.Path); err != nil {
		return err
	}
	return r.sourceRemote.Artifact(ctx, rq, p, want, w)
}

func (r viewRemoteOf) FetchOwn(ctx context.Context, rq *formats.Request, p formats.Path, want formats.Digests, keep int64) ([]byte, error) {
	if err := r.called(rq, p.Path); err != nil {
		return nil, err
	}
	return r.sourceRemote.FetchOwn(ctx, rq, p, want, keep)
}

// viewResolver plans the members the caller reads and states its read of each.
type viewResolver struct {
	formattest.Resolver
	x *viewFixture
}

func (r viewResolver) Plan(_ context.Context, rq *formats.Request, _ formats.Path, info formats.PathInfo) (*formats.VirtualPlan, error) {
	out := &formats.VirtualPlan{Admitted: true}
	for i, m := range rq.Repo.Members() {
		away := r.x.away[m.Name] != "" && r.x.away[m.Name] == cmp.Or(info.Package, info.RoutingName)
		if away || m.Name == viewThird && r.x.callerOf(rq).lacks {
			continue
		}
		mrq, err := rq.Member(&m)
		if err != nil {
			return nil, err
		}
		pm := formats.PlannedMember{Member: mrq.RepoRef(), Tier: formats.TierLocal, Position: i}
		if m.Class == formats.Remote {
			pm.Tier, pm.MayFill = formats.TierRemote, true
		}
		out.Members = append(out.Members, pm)
	}
	return out, nil
}

func (r viewResolver) KeepsAway(_ context.Context, _ *formats.Request, m formats.RepoRef, name string) (bool, error) {
	return name != "" && name == r.x.away[m.Name], nil
}

func (r viewResolver) ReadScope(_ context.Context, rq *formats.Request, _ []qname.Repo) (formats.ReadScope, error) {
	return viewScope{caller: r.x.callerOf(rq)}, nil
}

// viewScope answers as the decision point does, a question without a name included: it is one about the repository.
type viewScope struct {
	formats.NoCompiledRows
	caller viewCaller
}

func (s viewScope) of(repo qname.Repo) func(string) bool {
	switch repo {
	case viewLocal:
		return s.caller.local
	case viewRemote:
		return s.caller.remote
	}
	return nil
}

func (s viewScope) Shape(repo qname.Repo) formats.ReadShape {
	if s.caller.nothing && repo == viewRemote {
		return formats.ReadNone
	}
	if s.of(repo) == nil {
		return formats.ReadAll
	}
	return formats.ReadRows
}

func (s viewScope) MayRead(repo qname.Repo, pkg, _ string) bool {
	reads := s.of(repo)
	return reads == nil || pkg == "" || reads(pkg)
}

func (s viewScope) ReadSet(repo qname.Repo) (formats.ReadSet, bool) {
	return viewSet{s, repo}, repo == viewRemote && s.caller.set != ""
}

func (s viewScope) Seal(text string) (string, bool) { return "sealed " + text, !s.caller.unsealed }

type viewSet struct {
	scope viewScope
	repo  qname.Repo
}

func (v viewSet) Fingerprint() string    { return v.repo.String() + " " + v.scope.caller.set }
func (v viewSet) Reads(name string) bool { return name != "" && v.scope.MayRead(v.repo, name, "") }

// viewHostOf counts the renders of the virtual repository's documents.
type viewHostOf struct {
	*formattest.Host
	x *viewFixture
}

func (h viewHostOf) Renditions() formats.RenditionCache {
	return viewRenditions{h.Host.Renditions(), h.x}
}

type viewRenditions struct {
	formats.RenditionCache
	x *viewFixture
}

func (r viewRenditions) Load(ctx context.Context, k formats.RenditionKey, render func(context.Context) ([]byte, error)) ([]byte, error) {
	if k.Repo.ID == 30 && !strings.HasPrefix(k.ReadSet, "sealed ") {
		r.x.t.Errorf("an index of the virtual repository is kept under the marks %q, which the host did not seal", k.ReadSet)
	}
	counted := func(ctx context.Context) ([]byte, error) {
		r.x.renders.Add(1)
		r.x.rendering.Add(1)
		defer r.x.rendering.Add(-1)
		return render(ctx)
	}
	if !r.x.bounded {
		return r.RenditionCache.Load(ctx, k, counted)
	}
	doc, ok := r.Get(k)
	if ok {
		return doc, nil
	}
	doc, err := counted(ctx)
	if err == nil && len(doc) <= r.x.keeps {
		r.RenditionCache.Put(k, doc)
	}
	return doc, err
}

func (r viewRenditions) Put(k formats.RenditionKey, doc []byte) {
	// The mark of an index past the bound is one byte and no document.
	if k.Repo.ID == 30 && !strings.HasSuffix(k.Variant, "#streamed") {
		r.x.t.Errorf("a document of the virtual repository was put under %q outside a joined render", k.Variant)
	}
	if !r.x.bounded || len(doc) <= r.x.keeps {
		r.RenditionCache.Put(k, doc)
	}
}

// ask sends a GET of the path as the caller of the name, revalidating etag where it is not "".
func (x *viewFixture) ask(caller, path, etag string) (*httptest.ResponseRecorder, error) {
	return x.send(http.MethodGet, caller, path, etag)
}

func (x *viewFixture) send(method, caller, path, etag string) (*httptest.ResponseRecorder, error) {
	return x.sendIn(x.t.Context(), method, caller, path, etag)
}

func (x *viewFixture) sendIn(ctx context.Context, method, caller, path, etag string) (*httptest.ResponseRecorder, error) {
	rq, err := x.h.NewRequest(ctx, method, path, nil)
	if err != nil {
		return nil, err
	}
	rq.Host = viewHostOf{x.h, x}
	rq.Header.Set("X-Caller", caller)
	if etag != "" {
		rq.Header.Set("If-None-Match", etag)
	}
	if x.callerOf(rq).system {
		rq.Subject = authz.Subject{Kind: principal.KindSystem}
	}
	w := httptest.NewRecorder()
	cp, _ := parsePath(path)
	switch cp.kind {
	case kindShardIndex:
		err = x.f.handleShardIndex(ctx, rq, w)
	case kindShard:
		err = x.f.handleShard(ctx, rq, w)
	default:
		err = x.f.handleRepodata(ctx, rq, w)
	}
	return w, err
}

// waitRendering waits until n shared renders run, those that wait for a place included.
func (x *viewFixture) waitRendering(n int64) {
	x.t.Helper()
	for end := time.Now().Add(10 * time.Second); x.rendering.Load() != n; time.Sleep(time.Millisecond) {
		if time.Now().After(end) {
			x.t.Errorf("%d renders run, want %d", x.rendering.Load(), n)
			return
		}
	}
}

func (x *viewFixture) get(name, etag string, want int) *httptest.ResponseRecorder {
	x.t.Helper()
	w, err := x.ask("", noarch+"/"+name, etag)
	if err != nil || w.Code != want {
		x.t.Fatalf("%s: %d, %v; want %d", name, w.Code, err, want)
	}
	return w
}

// indexed is an index of the virtual repository on one of its roads.
type indexed struct {
	name string
	// lacks says that the build is not of the caller's members, so the request of a caller who reads its members whole merges; one of a
	// caller who reads by name merges without it.
	lacks bool
}

func (i indexed) String() string {
	return map[bool]string{false: "", true: "merged "}[i.lacks] + i.name
}

var viewIndexes = []indexed{
	{FileShardIndex, false}, {FileRepodata, false}, {FileRepodataZst, false}, {FileRepodata, true}, {FileRepodataZst, true},
}

func among(names ...string) func(string) bool {
	return func(n string) bool { return slices.Contains(names, n) }
}

// TestR_CONDA_017_AFilteredIndexIsKeptPerReadSetsOfTheMembers: a caller whose read of a member depends on the name gets a virtual
// repository's shard index and classic index, the request's merge, with a validator; a second caller of the same
// read sets gets the same bytes without another render, and a 304 without one. A caller filtered on the local member, to one name or another, on
// the remote one and on both gets its own names under its own validator; so does, for the merge, one who reads its members whole. A caller whose scope states
// no read set of a member gets its names and leaves nothing kept. No shared render asks the remote member's engine, and an entry without a
// name is neither listed nor served to a caller with a read set. Unit tier, six packages of a few hundred bytes, milliseconds.
func TestR_CONDA_017_AFilteredIndexIsKeptPerReadSetsOfTheMembers(t *testing.T) {
	for _, ix := range viewIndexes {
		t.Run(ix.String(), func(t *testing.T) {
			x := newViewFixture(t, heldIndexBytes)
			etags := map[string]string{}
			for _, c := range []struct {
				who    string
				caller viewCaller
				want   []string
			}{
				{"filtered on the local member", viewCaller{local: among("acme-hello")}, []string{"acme-hello", "acme-lib", "acme-other"}},
				{"filtered on the local member to another name", viewCaller{local: among("acme-tool")}, []string{"acme-lib", "acme-other", "acme-tool"}},
				{"filtered on the remote member", viewCaller{remote: among("acme-other"), set: "other"}, []string{"acme-hello", "acme-other", "acme-tool"}},
				{"filtered on both", viewCaller{local: among("acme-hello"), remote: among("acme-other"), set: "other"}, []string{"acme-hello", "acme-other"}},
				{"filtered to nothing", viewCaller{local: among(), remote: among(), set: "none"}, nil},
				{"without a filter", viewCaller{}, []string{"acme-hello", "acme-lib", "acme-other", "acme-tool"}},
			} {
				x.caller, x.caller.lacks = c.caller, ix.lacks
				whole := c.caller.local == nil && c.caller.remote == nil
				if whole != ix.lacks {
					continue // whole: the choice holds that shard index, and the build is sent as stored; by name: the same merge
				}
				names := func(w *httptest.ResponseRecorder) []string {
					// The channel's index has an entry without a name, which a caller who reads the remote member whole is passed.
					return slices.DeleteFunc(listed(t, ix.name, w.Body.Bytes()), func(n string) bool { return n == "" && c.caller.remote == nil })
				}
				x.renders.Store(0)
				if c.caller.set != "" {
					x.caller.set = ""
					if got := names(x.get(ix.name, "", http.StatusOK)); !slices.Equal(slices.DeleteFunc(got, func(n string) bool { return n == "" }), c.want) {
						t.Errorf("%s, no read set: the index lists %v, want %v", c.who, got, c.want)
					}
					if n := x.renders.Load(); n != 0 {
						t.Errorf("%s, no read set: %d renders to keep", c.who, n)
					}
					x.caller.set = c.caller.set
				}
				first := x.get(ix.name, "", http.StatusOK)
				if got := names(first); !slices.Equal(got, c.want) {
					t.Errorf("%s: the index lists %v, want %v", c.who, got, c.want)
				}
				etag := first.Header().Get("ETag")
				if etag == "" || first.Header().Get("Content-Length") == "" {
					t.Errorf("%s: no validator or no length: %v", c.who, first.Header())
					continue
				}
				if again := x.get(ix.name, "", http.StatusOK); !bytes.Equal(again.Body.Bytes(), first.Body.Bytes()) || again.Header().Get("ETag") != etag {
					t.Errorf("%s: the second caller got another index", c.who)
				}
				if n := x.renders.Load(); n != 1 {
					t.Errorf("%s: %d renders for two callers, want one", c.who, n)
				}
				x.h.ForgetRenditions()
				x.get(ix.name, etag, http.StatusNotModified)
				if n := x.renders.Load(); n != 1 {
					t.Errorf("%s: a 304 rendered the index", c.who)
				}
				for who, other := range etags {
					if other == etag {
						t.Errorf("%s has the validator of the caller %s", c.who, who)
					}
				}
				etags[c.who] = etag
				if c.caller.set != "" {
					if w, err := x.ask("", noarch+"/"+hex.EncodeToString(x.unnamed[:])+".msgpack.zst", ""); err == nil {
						t.Errorf("%s: the shard of an entry without a name: %d", c.who, w.Code)
					}
				}
			}
		})
	}
}

// TestR_CONDA_017_AClaimMovesEveryValidatorOfAChoice: a claim that takes a name from the remote member changes each index's validator at the
// next request, for a caller who reads the members whole and for one who reads some names; one that takes a name the caller may not read
// changes nothing for it, and none of its validators is made from that name. Unit tier, six packages of a few hundred bytes, milliseconds.
func TestR_CONDA_017_AClaimMovesEveryValidatorOfAChoice(t *testing.T) {
	some := viewCaller{remote: among("acme-other"), set: "other"}
	for _, ix := range viewIndexes {
		for who, c := range map[string]viewCaller{"whole": {}, "some names": some} {
			if !ix.lacks && who == "whole" && ix.name != FileShardIndex {
				continue // the stored build: its bytes' digest
			}
			if ix.lacks && who != "whole" {
				continue // the same merge
			}
			t.Run(ix.String()+" "+who, func(t *testing.T) {
				x := newViewFixture(t, heldIndexBytes)
				x.caller, x.caller.lacks = c, ix.lacks
				before := x.get(ix.name, "", http.StatusOK)
				etag := before.Header().Get("ETag")
				x.away = map[qname.Repo]string{viewRemote: "acme-lib"}
				if who != "whole" {
					x.get(ix.name, etag, http.StatusNotModified)
				}
				x.away = map[qname.Repo]string{viewRemote: "acme-other"}
				after := x.get(ix.name, etag, http.StatusOK)
				if got := listed(t, ix.name, after.Body.Bytes()); slices.Contains(got, "acme-other") {
					t.Errorf("the index lists %v after the claim", got)
				}
			})
		}
	}
}

// TestR_REPO_005_TheIndexesOfAVirtualRepositoryFollowItsPatterns: an index merged for a request lists no package the repository's own
// exclude pattern refuses or its include list leaves out, and a changed pattern moves its validator. Unit tier, packages of a few hundred bytes.
func TestR_REPO_005_TheIndexesOfAVirtualRepositoryFollowItsPatterns(t *testing.T) {
	for _, ix := range []string{FileShardIndex, FileRepodata} {
		x, etag := newViewFixture(t, heldIndexBytes), ""
		x.caller.lacks = true
		for _, c := range []struct{ include, exclude, want []string }{
			{nil, nil, []string{"acme-hello", "acme-lib", "acme-other", "acme-tool"}},
			{nil, []string{"acme-l*", "acme-t*"}, []string{"acme-hello", "acme-other"}},
			{[]string{"acme-l*", "acme-t*"}, nil, []string{"acme-lib", "acme-tool"}},
		} {
			x.h.SetPatterns(t, c.include, c.exclude)
			r := x.get(ix, etag, http.StatusOK)
			got := slices.DeleteFunc(listed(t, ix, r.Body.Bytes()), func(n string) bool { return n == "" })
			if !slices.Equal(got, c.want) {
				t.Errorf("%s, include %q, exclude %q: the index lists %q, want %q", ix, c.include, c.exclude, got, c.want)
			}
			etag = r.Header().Get("ETag")
		}
	}
}

// TestR_REPO_005_ANestedVirtualRepositorysChangedPatternAsksForTheNextBuild: the exclude pattern of a nested virtual repository raises the
// serving version of that one alone, and the stored build of the addressed repository is of an older state all the same (NestedServing): the
// request after the change asks for the next build, which lists no package the pattern refuses. Unit tier, packages of a few hundred bytes.
func TestR_REPO_005_ANestedVirtualRepositorysChangedPatternAsksForTheNextBuild(t *testing.T) {
	x := newViewFixture(t, heldIndexBytes)
	addressed, members := *x.h.Repo(), slices.Clone(x.h.Repo().Members())
	inner := formattest.NewHost(New(), formattest.HostOptions{Class: formats.Virtual, RepoID: 31, RepoKey: "inner", Data: newTwin(), Members: members})
	for i, c := range []struct{ exclude, want []string }{
		{nil, []string{"acme-hello", "acme-lib", "acme-other", "acme-tool"}},
		{[]string{"acme-l*", "acme-t*"}, []string{"acme-hello", "acme-other"}},
	} {
		inner.SetPatterns(t, nil, c.exclude)
		n := *inner.Repo()
		n.Lifecycle, n.Serving = repository.Active, int64(i+1)
		*x.h.Repo() = repository.Assemble(addressed, []repository.Repository{n}, nil, 0)
		x.get(FileRepodata, "", http.StatusOK) // the build of the state before, and the one of this state asked for
		if got := listed(t, FileRepodata, x.get(FileRepodata, "", http.StatusOK).Body.Bytes()); !slices.Equal(got, c.want) {
			t.Errorf("exclude %q on the nested repository: the index lists %q, want %q", c.exclude, got, c.want)
		}
	}
}

// TestR_CONDA_018_AMergeIsNamedByTheIndexesItReads: the request's merge reads the remote member's classic index, which may change while
// its shard index, by which the names are chosen, stays; the merge's validator changes with it. Unit tier, milliseconds.
func TestR_CONDA_018_AMergeIsNamedByTheIndexesItReads(t *testing.T) {
	x := newViewFixture(t, heldIndexBytes)
	x.caller.lacks = true
	etag := x.get(FileRepodata, "", http.StatusOK).Header().Get("ETag")
	newer := condatest.Spec{Name: "acme-other", Version: "9.0", Build: "py_0", Noarch: "python"}
	x.up.Docs[noarch+"/"+FileRepodataZst] = condatest.NewChannel([]condatest.Spec{newer}, condatest.ChannelOptions{}).Docs[noarch+"/"+FileRepodataZst]
	if body := x.get(FileRepodata, etag, http.StatusOK).Body.String(); !bytes.Contains([]byte(body), []byte(condatest.FileName(newer))) {
		t.Errorf("the merge does not list %s: %s", condatest.FileName(newer), body)
	}
}

// TestR_CONDA_018_AMergeACommitCameIntoIsNotKept: a commit to a local member while the request's merge reads its rows leaves nothing kept
// under the revision the request began with. Unit tier, milliseconds.
func TestR_CONDA_018_AMergeACommitCameIntoIsNotKept(t *testing.T) {
	x := newViewFixture(t, heldIndexBytes)
	x.caller.lacks = true
	x.tw.beforePage = func() {
		r := x.tw.revs[10]
		r.Revision++
		x.tw.revs[10] = r
	}
	raced := x.get(FileRepodata, "", http.StatusOK)
	if raced.Header().Get("Content-Length") != "" {
		t.Error("a merge over two revisions was held as one")
	}
	x.tw.beforePage = nil
	x.get(FileRepodata, raced.Header().Get("ETag"), http.StatusOK)
}

// TestR_CONDA_017_NothingIsKeptOfAPartialView: an index of a view the remote member was left out of, and one of a read of Quader's own,
// is made for its request alone; the first says partial. Unit tier, milliseconds.
func TestR_CONDA_017_NothingIsKeptOfAPartialView(t *testing.T) {
	for _, ix := range viewIndexes {
		for who, c := range map[string]viewCaller{"whole": {}, "some names": {remote: among("acme-other"), set: "other"}} {
			if ix.lacks && who != "whole" {
				continue // the same merge
			}
			t.Run(ix.String()+" "+who, func(t *testing.T) {
				x := newViewFixture(t, heldIndexBytes)
				x.caller, x.caller.lacks = c, ix.lacks
				x.get(ix.name, "", http.StatusOK)
				x.h.ForgetRenditions()
				x.renders.Store(0)
				x.caller.system = true
				if w := x.get(ix.name, "", http.StatusOK); x.renders.Load() != 0 || w.Header().Get("Cache-Status") != "" {
					t.Errorf("a read of Quader's own: %d renders to keep, %v", x.renders.Load(), w.Header())
				}
				x.caller.system = false
				x.refuse = func(string, string) error { return errs.E(errs.UpstreamFailed, errs.CodeUpstreamError, "down") }
				w := x.get(ix.name, "", http.StatusOK)
				if got := listed(t, ix.name, w.Body.Bytes()); !slices.Equal(got, []string{"acme-hello", "acme-tool"}) {
					t.Errorf("the partial index lists %v", got)
				}
				if x.renders.Load() != 0 || w.Header().Get("Cache-Status") != statusPartial {
					t.Errorf("a partial view: %d renders to keep, %v", x.renders.Load(), w.Header())
				}
			})
		}
	}
}

// TestR_CONDA_017_AFetchOfAMemberIsItsCallersOwn: two callers of the same read sets ask an index of the virtual repository, and the
// engine of the remote member refuses the first one. The refusal is the first one's answer, or, for a document it may not fetch, leaves
// that document out of the first one's merge; the second, who is refused nothing, gets its whole index meanwhile. Unit tier, milliseconds.
func TestR_CONDA_017_AFetchOfAMemberIsItsCallersOwn(t *testing.T) {
	limited := errs.E(errs.RateLimited, errs.CodeRateLimited, "not this caller")
	mayNot := errs.E(errs.Forbidden, errs.CodePopulateNotPermitted, "not this caller")
	for _, c := range []struct {
		indexed
		what  string
		err   error
		first []string // nil: the refusal
	}{
		{viewIndexes[0], "a refusal", limited, nil},
		{viewIndexes[1], "a refusal", limited, nil},
		{viewIndexes[1], "a document it may not fetch", mayNot, []string{"acme-hello", "acme-tool"}},
	} {
		t.Run(c.String()+" "+c.what, func(t *testing.T) {
			x := newViewFixture(t, heldIndexBytes)
			x.caller = viewCaller{remote: among("acme-other"), set: "other", lacks: c.lacks}
			started, release := make(chan struct{}), make(chan struct{})
			var once atomic.Bool
			document := FileShardIndex
			if c.name != FileShardIndex {
				document = FileRepodataZst
			}
			x.refuse = func(caller, path string) error {
				if caller != "first" || path != noarch+"/"+document {
					return nil
				}
				if once.CompareAndSwap(false, true) {
					close(started)
					<-release
				}
				return c.err
			}
			type answer struct {
				w   *httptest.ResponseRecorder
				err error
			}
			ask := func(caller string) chan answer {
				out := make(chan answer, 1)
				go func() { w, err := x.ask(caller, noarch+"/"+c.name, ""); out <- answer{w, err} }()
				return out
			}
			first := ask("first")
			<-started
			second := ask("second")
			var b answer
			select {
			case b = <-second:
			case <-time.After(10 * time.Second):
				t.Error("the second caller waited for the first one's fetch")
			}
			close(release)
			a := <-first
			if b.w == nil {
				b = <-second
			}
			if b.err != nil {
				t.Fatalf("the second caller: %v", b.err)
			}
			if got := listed(t, c.name, b.w.Body.Bytes()); !slices.Equal(got, []string{"acme-hello", "acme-other", "acme-tool"}) {
				t.Errorf("the second caller's index lists %v", got)
			}
			if c.first == nil {
				if e, ok := errs.As(a.err); !ok || e.Kind != errs.RateLimited {
					t.Errorf("the first caller: %v, want its refusal", a.err)
				}
				return
			}
			if a.err != nil {
				t.Fatalf("the first caller: %v", a.err)
			}
			if got := listed(t, c.name, a.w.Body.Bytes()); !slices.Equal(got, c.first) || a.w.Header().Get("ETag") == b.w.Header().Get("ETag") {
				t.Errorf("the first caller's index lists %v under the validator %s, the second's is %s", got, a.w.Header().Get("ETag"), b.w.Header().Get("ETag"))
			}
		})
	}
}

// TestR_CONDA_018_AMergePastTheBoundIsStreamed: a request's merge past the bound of a held index is sent while it is written, with the
// bytes and the validator a held one has, and is 304 as one. Unit tier, an index of under two kilobytes, milliseconds.
func TestR_CONDA_018_AMergePastTheBoundIsStreamed(t *testing.T) {
	for _, name := range indexNames[1:] {
		x := newViewFixture(t, heldIndexBytes)
		x.caller.lacks = true
		held := x.get(name, "", http.StatusOK)
		x.h.ForgetRenditions()
		x.f.bounds.HeldIndex = 100
		for range 2 { // the second is streamed by the mark, without a rendering that is given up
			w := x.get(name, "", http.StatusOK)
			if w.Header().Get("Content-Length") != "" || !bytes.Equal(w.Body.Bytes(), held.Body.Bytes()) || w.Header().Get("ETag") != held.Header().Get("ETag") {
				t.Errorf("%s: the streamed merge is not the held one: %v, %v", name, w.Header(), held.Header())
			}
		}
		if n := x.renders.Load(); n != 2 {
			t.Errorf("%s: %d renders, want the held one and the one past the bound", name, n)
		}
		x.get(name, held.Header().Get("ETag"), http.StatusNotModified)
	}
}

// TestR_CONDA_018_TheBuildIsServedOnlyToACallerWhoReadsEveryMemberWhole: a caller who reads a member by name gets each form of the classic
// index merged from the members, a name's files from the member the request takes the name from, whatever member the stored build took it
// from; its request asks for no build and waits for none. A caller who reads every member whole gets the stored build. A HEAD is answered as
// the GET, without the bytes. Unit tier, six packages of a few hundred bytes, milliseconds.
func TestR_CONDA_018_TheBuildIsServedOnlyToACallerWhoReadsEveryMemberWhole(t *testing.T) {
	file := func(name, version string) string {
		return condatest.FileName(condatest.Spec{Name: name, Version: version, Build: "py_0", Noarch: "python"})
	}
	tool, own, theirs, lib := file("acme-tool", "1.0"), file("acme-hello", "1.0"), file("acme-hello", "2.0"), file("acme-lib", "1.0")
	for _, name := range []string{FileRepodata, FileRepodataZst} {
		t.Run(name, func(t *testing.T) {
			x := newViewFixture(t, heldIndexBytes)
			byName := viewCaller{local: among("acme-tool"), remote: among("acme-hello"), set: "hello"}
			check := func(when string, want ...string) (etag string) {
				t.Helper()
				// The HEAD comes first: it is answered by its own road, not by what the GET left kept.
				head, err := x.send(http.MethodHead, "", noarch+"/"+name, "")
				if err != nil || head.Code != http.StatusOK || head.Body.Len() != 0 {
					t.Fatalf("%s: HEAD: %d, %v, %d bytes", when, head.Code, err, head.Body.Len())
				}
				get := x.get(name, "", http.StatusOK)
				etag = get.Header().Get("ETag")
				if got := head.Header().Get("ETag"); etag == "" || got != etag {
					t.Errorf("%s: HEAD has the validator %q, GET %q", when, got, etag)
				}
				body := plainOf(t, name, get.Body.Bytes())
				for _, f := range []string{tool, own, theirs, lib} {
					if got := bytes.Contains(body, []byte(f)); got != slices.Contains(want, f) {
						t.Errorf("%s: the index lists %s: %v", when, f, got)
					}
				}
				return etag
			}
			x.caller = byName
			check("the name is the local member's, where the caller does not read it", tool)
			x.away = map[qname.Repo]string{viewLocal: "acme-hello"}
			merged := check("a claim makes it the remote member's", tool, theirs)

			// The build was made before the claim, so its records of the name tell it from a merge.
			x.caller = viewCaller{}
			if built := check("a caller who reads every member whole", tool, own, lib); built == merged {
				t.Error("the build has the validator of the merge")
			}

			x.caller = byName
			x.tw.builds, x.tw.onRequest = nil, nil
			x.h.ForgetRenditions()
			asked := x.tw.requested
			check("no build is stored", tool, theirs)
			if x.tw.requested != asked {
				t.Errorf("the request asked for %d builds", x.tw.requested-asked)
			}
		})
	}
}

// TestR_CONDA_017_AnIndexMadeForOneRequestIsNamedByItsBytes: the shard index of a caller without a read set is made at each request and named
// by its bytes: a name the remote member gains leaves it current when the caller is not shown the name, and changes it when it is. Unit
// tier, milliseconds.
func TestR_CONDA_017_AnIndexMadeForOneRequestIsNamedByItsBytes(t *testing.T) {
	x := newViewFixture(t, heldIndexBytes)
	x.caller = viewCaller{remote: among("acme-other", "acme-shown")}
	etag := x.get(FileShardIndex, "", http.StatusOK).Header().Get("ETag")
	for _, c := range []struct {
		gained string
		want   int
	}{{"acme-hidden", http.StatusNotModified}, {"acme-shown", http.StatusOK}} {
		path := noarch + "/" + FileShardIndex
		ix, err := repodata.ReadShardIndex(t.Context(), x.up.Docs[path], shardLimits())
		if err != nil {
			t.Fatal(err)
		}
		ix.Shards[c.gained] = x.unnamed
		if x.up.Docs[path], err = repodata.WriteShardIndex(ix); err != nil {
			t.Fatal(err)
		}
		w := x.get(FileShardIndex, etag, c.want)
		if c.want != http.StatusOK {
			continue
		}
		if got := listed(t, FileShardIndex, w.Body.Bytes()); !slices.Contains(got, c.gained) || w.Header().Get("ETag") == etag {
			t.Errorf("the index lists %v under the validator %s, before %s", got, w.Header().Get("ETag"), etag)
		}
	}
}

// TestR_CONDA_017_NothingIsKeptWhereTheHostSealsNothing: a caller with read sets on a host without the key gets its names, made for its request
// alone, and no validator of the classic index. Unit tier, milliseconds.
func TestR_CONDA_017_NothingIsKeptWhereTheHostSealsNothing(t *testing.T) {
	x := newViewFixture(t, heldIndexBytes)
	x.caller = viewCaller{remote: among("acme-other"), set: "other", unsealed: true}
	x.renders.Store(0)
	for _, name := range indexNames {
		w := x.get(name, "", http.StatusOK)
		if got := listed(t, name, w.Body.Bytes()); !slices.Equal(got, []string{"acme-hello", "acme-other", "acme-tool"}) {
			t.Errorf("%s lists %v", name, got)
		}
		if etag := w.Header().Get("ETag"); (etag != "") != (name == FileShardIndex) {
			t.Errorf("%s: the validator %q", name, etag)
		}
	}
	if n := x.renders.Load(); n != 0 {
		t.Errorf("%d renders to keep", n)
	}
}

// TestR_CONDA_018_AReplicaMakesABoundedNumberOfFilteredIndexesAtOnce: of two callers more than maxMerges, each of a read set of its own,
// maxMerges have their index rendered and the others wait until one ends (Q-CONDA-78090). Meanwhile a kept index, its 304, a HEAD and the
// indexes that are sent while they are written are answered, and a caller who leaves ends its wait. No order of the goroutines changes what
// is asserted. Unit tier, six packages of a few hundred bytes, milliseconds.
func TestR_CONDA_018_AReplicaMakesABoundedNumberOfFilteredIndexesAtOnce(t *testing.T) {
	const path, all = noarch + "/" + FileRepodata, maxMerges + 2
	x := newViewFixture(t, heldIndexBytes)
	reads := func(set string) viewCaller { return viewCaller{remote: among("acme-other"), set: set} }
	x.callers = map[string]viewCaller{"kept": reads("kept"), "large": reads("large"), "unkeyed": reads(""), "gone": reads("gone")}
	for i := range all {
		x.callers[fmt.Sprint("caller-", i)] = reads(fmt.Sprint("set-", i))
	}
	ask := func(method, caller, etag string, want int) *httptest.ResponseRecorder {
		t.Helper()
		w, err := x.send(method, caller, path, etag)
		if err != nil || w.Code != want {
			t.Fatalf("%s for %q: %d, %v; want %d", method, caller, w.Code, err, want)
		}
		return w
	}
	etag := ask(http.MethodGet, "kept", "", http.StatusOK).Header().Get("ETag")
	x.f.bounds.HeldIndex = 100
	ask(http.MethodGet, "large", "", http.StatusOK) // marked as past the bound
	x.f.bounds.HeldIndex = heldIndexBytes

	var held, most atomic.Int64
	entered, release := make(chan struct{}, 2*all), make(chan struct{})
	x.opened = func(caller string) error {
		if !strings.HasPrefix(caller, "caller-") {
			return nil
		}
		n := held.Add(1)
		for m := most.Load(); n > m && !most.CompareAndSwap(m, n); m = most.Load() {
		}
		entered <- struct{}{}
		<-release
		held.Add(-1)
		return nil
	}
	done := make(chan error, all)
	for i := range all {
		go func() { _, err := x.ask(fmt.Sprint("caller-", i), path, ""); done <- err }()
	}
	for range maxMerges {
		<-entered
	}
	if n := len(x.f.merges); n != maxMerges {
		t.Errorf("%d indexes are rendered with %d places taken", maxMerges, n)
	}
	ask(http.MethodGet, "kept", "", http.StatusOK)
	ask(http.MethodGet, "kept", etag, http.StatusNotModified)
	ask(http.MethodHead, "gone", "", http.StatusOK)
	for _, caller := range []string{"large", "unkeyed"} {
		if w := ask(http.MethodGet, caller, "", http.StatusOK); w.Header().Get("Content-Length") != "" {
			t.Errorf("the index for %q was held", caller)
		}
	}
	x.waitRendering(all)
	gone, leave := context.WithCancel(t.Context())
	left := make(chan error, 1)
	go func() { _, err := x.sendIn(gone, http.MethodGet, "gone", path, ""); left <- err }()
	x.waitRendering(all + 1)
	leave()
	if err := <-left; !errors.Is(err, context.Canceled) {
		t.Errorf("a caller who left while its index waited: %v", err)
	}
	close(release)
	for range all {
		if err := <-done; err != nil {
			t.Error(err)
		}
	}
	if n := most.Load(); n != maxMerges {
		t.Errorf("%d indexes were rendered at once, want %d", n, maxMerges)
	}
	if n := len(x.f.merges); n != 0 {
		t.Errorf("%d places are taken after the last rendering", n)
	}
}

// TestR_CONDA_018_ARenderingGivesItsPlaceBack: a rendering that fails gives its place back, and one past the bound before the index is sent
// while it is written (Q-CONDA-78090). Unit tier, milliseconds.
func TestR_CONDA_018_ARenderingGivesItsPlaceBack(t *testing.T) {
	x := newViewFixture(t, 100)
	x.caller = viewCaller{remote: among("acme-other"), set: "other"}
	var taken []int
	failure := errors.New("not read")
	x.opened = func(string) error { taken = append(taken, len(x.f.merges)); return failure }
	if _, err := x.ask("", noarch+"/"+FileRepodata, ""); !errors.Is(err, failure) || len(x.f.merges) != 0 || !slices.Equal(taken, []int{1}) {
		t.Errorf("a rendering that failed: %v, %d places taken after it, %v in it", err, len(x.f.merges), taken)
	}
	taken, failure = nil, nil
	x.get(FileRepodata, "", http.StatusOK)
	if len(taken) < 2 || taken[0] != 1 || taken[len(taken)-1] != 0 || len(x.f.merges) != 0 {
		t.Errorf("the places taken at each read of an index past the bound: %v, %d after it", taken, len(x.f.merges))
	}
}

// TestR_CONDA_018_AnIndexTheCacheDoesNotKeepIsHeldAtMostOnce: an index larger than what the rendition cache keeps of one document takes a
// place for its first request alone, which finds that out, and where the cache keeps nothing for none (Q-CONDA-78090): it is sent while it is
// written, with the bytes and the validator of a held one. Unit tier, an index of under two kilobytes, milliseconds.
func TestR_CONDA_018_AnIndexTheCacheDoesNotKeepIsHeldAtMostOnce(t *testing.T) {
	for _, name := range indexNames[1:] {
		for keeps, want := range map[int][]int{100: {1, 0, 0}, 0: {0, 0, 0}} {
			x := newViewFixture(t, heldIndexBytes)
			x.caller = viewCaller{remote: among("acme-other"), set: "other"}
			held := x.get(name, "", http.StatusOK)
			x.h.ForgetRenditions()
			x.bounded, x.keeps = true, keeps
			x.f.SetKeptIndex(keeps)
			most := 0
			x.opened = func(string) error { most = max(most, len(x.f.merges)); return nil }
			var taken []int
			for range want {
				most = 0
				w := x.get(name, "", http.StatusOK)
				taken = append(taken, most)
				if !bytes.Equal(w.Body.Bytes(), held.Body.Bytes()) || w.Header().Get("ETag") != held.Header().Get("ETag") {
					t.Errorf("%s, a cache that keeps %d bytes: the index is not the held one: %v, %v", name, keeps, w.Header(), held.Header())
				}
			}
			if !slices.Equal(taken, want) || len(x.f.merges) != 0 {
				t.Errorf("%s, a cache that keeps %d bytes: places taken per request %v, want %v; %d after them", name, keeps, taken, want, len(x.f.merges))
			}
			x.get(name, held.Header().Get("ETag"), http.StatusNotModified)
		}
	}
}

// TestR_CONDA_017_APlatformSubdirIsEmptyWhereTheCallerIsShownNothing: a caller who may read none of the names a platform subdir lists gets
// 404 for each of its indexes, as from a local repository, and 200 for noarch's; one who may read a name of it, and one who reads the
// members whole, get the subdir's. Unit tier, seven packages of a few hundred bytes, milliseconds.
func TestR_CONDA_017_APlatformSubdirIsEmptyWhereTheCallerIsShownNothing(t *testing.T) {
	x := newViewFixture(t, heldIndexBytes)
	x.up.NegativeMisses = true // the remote's upstream has no linux-64
	if err := x.tw.RequestBuild(t.Context(), 30, "linux-64"); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		who    string
		caller viewCaller
		linux  int
	}{
		{"who reads no name of it", viewCaller{local: among("acme-hello")}, http.StatusNotFound},
		{"who reads nothing", viewCaller{local: among(), remote: among(), set: "none"}, http.StatusNotFound},
		{"who reads its name", viewCaller{local: among("acme-platform")}, http.StatusOK},
		{"who reads the members whole", viewCaller{}, http.StatusOK},
	} {
		x.caller = c.caller
		for _, name := range indexNames {
			for _, method := range []string{http.MethodGet, http.MethodHead} {
				for subdir, want := range map[string]int{"linux-64": c.linux, noarch: http.StatusOK} {
					w, err := x.send(method, "", subdir+"/"+name, "")
					got := w.Code
					if errs.KindOf(err) == errs.NotFound {
						got, err = http.StatusNotFound, nil
					}
					if got != want || err != nil {
						t.Errorf("a caller %s: %s %s/%s: %d, %v; want %d", c.who, method, subdir, name, got, err, want)
					}
				}
			}
		}
	}
}

// TestR_CONDA_018_AMergeThatFailsIsAnsweredWithItsRefusal: a build of the subdir is stored, and the merge of a caller who reads some names
// fails where the remote member's stored index does not open: the caller gets that refusal and no byte, not the build, which holds the names
// of every caller. Unit tier, milliseconds.
func TestR_CONDA_018_AMergeThatFailsIsAnsweredWithItsRefusal(t *testing.T) {
	for _, name := range indexNames[1:] {
		x := newViewFixture(t, heldIndexBytes)
		if built := x.get(name, "", http.StatusOK); !slices.Contains(listed(t, name, built.Body.Bytes()), "acme-lib") {
			t.Fatalf("%s: no build is stored", name)
		}
		x.caller = viewCaller{remote: among("acme-other"), set: "other"}
		refusal := errs.E(errs.UpstreamFailed, errs.CodeUpstreamError, "the stored index is gone")
		x.opened = func(string) error { return refusal }
		if w, err := x.ask("", noarch+"/"+name, ""); !errors.Is(err, refusal) || w.Body.Len() != 0 || len(w.Header()) != 0 {
			t.Errorf("%s: %v with %d bytes and the headers %v, want the member's refusal alone", name, err, w.Body.Len(), w.Header())
		}
	}
}

// TestR_CONDA_017_AMemberTheCallerReadsNothingOfAddsNothing: a remote member the plan names and the caller reads no name of: no index lists a
// name of it, and its classic index is neither looked up nor opened for the caller's merge. Unit tier, milliseconds.
func TestR_CONDA_017_AMemberTheCallerReadsNothingOfAddsNothing(t *testing.T) {
	x := newViewFixture(t, heldIndexBytes)
	x.caller = viewCaller{nothing: true}
	x.opened = func(string) error { t.Error("a document of the member was opened"); return nil }
	x.refuse = func(_, path string) error {
		if strings.HasPrefix(path, noarch+"/"+FileRepodata) {
			t.Errorf("the member was asked for %s", path)
		}
		return nil
	}
	for _, name := range indexNames {
		if got := listed(t, name, x.get(name, "", http.StatusOK).Body.Bytes()); !slices.Equal(got, []string{"acme-hello", "acme-tool"}) {
			t.Errorf("%s lists %v, want the local member's names", name, got)
		}
	}
}
