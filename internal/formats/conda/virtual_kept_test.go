package conda

import (
	"bytes"
	"cmp"
	"context"
	"encoding/hex"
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

// viewFixture is a virtual repository over a local member with acme-hello and acme-tool, an empty local one and a remote one with another
// acme-hello, acme-other and acme-lib, whose shard index has an entry with an empty name besides.
type viewFixture struct {
	t      *testing.T
	f      *Format
	h      *formattest.Host
	tw     *twin
	up     *sourceRemote
	caller viewCaller
	// away names, per member, the package a claim keeps from it.
	away map[qname.Repo]string
	// refuse, when set, answers a request to the engine of the remote member for the caller of the name before the upstream does.
	refuse func(caller, path string) error
	// unnamed is the hash of the shard of the empty name.
	unnamed [32]byte
	// rendering counts the shared renders that run, renders those that ran.
	rendering, renders atomic.Int64
}

func newViewFixture(t *testing.T, held int) *viewFixture {
	t.Helper()
	spec := func(name, version string) condatest.Spec {
		return condatest.Spec{Name: name, Version: version, Build: "py_0", Noarch: "python"}
	}
	b := newBuildFixture(t, []condatest.Spec{spec("acme-hello", "1.0"), spec("acme-tool", "1.0")}, nil)
	c := condatest.NewChannel([]condatest.Spec{spec("acme-hello", "2.0"), spec("acme-other", "1.0"), spec("acme-lib", "1.0")}, condatest.ChannelOptions{})
	x := &viewFixture{t: t, f: New(), tw: b.t, up: &sourceRemote{MemRemote: &formattest.MemRemote{Docs: maps.Clone(c.Docs), Artifacts: maps.Clone(c.Shards)}}}
	ix, err := repodata.ReadShardIndex(c.Docs[noarch+"/"+FileShardIndex], shardLimits())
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
	x.f.bounds.HeldIndex = held
	o := hostOptions()
	o.Class, o.RepoID, o.RepoKey, o.Data, o.Remote, o.Resolver = formats.Virtual, 30, "all", x.tw, viewRemoteOf{x.up, x}, viewResolver{x: x}
	o.Allow = func(tg formats.Target) error {
		if cp, ok := parsePath(tg.Path); ok && cp.kind == kindFile && x.caller.local != nil && !x.caller.local(cp.file.Name) {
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

// viewRemoteOf is the engine of the remote member: no render that callers share may call it.
type viewRemoteOf struct {
	*sourceRemote
	x *viewFixture
}

func (r viewRemoteOf) called(rq *formats.Request, path string) error {
	if r.x.rendering.Load() != 0 {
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
	return r.sourceRemote.Metadata(ctx, rq, p, variant)
}

func (r viewRemoteOf) Artifact(ctx context.Context, rq *formats.Request, p formats.Path, want formats.Digests, w http.ResponseWriter) error {
	if err := r.called(rq, p.Path); err != nil {
		return err
	}
	return r.sourceRemote.Artifact(ctx, rq, p, want, w)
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
		if away || m.Name == viewThird && r.x.caller.lacks {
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

func (r viewResolver) ReadScope(context.Context, *formats.Request, []qname.Repo) (formats.ReadScope, error) {
	return viewScope{caller: r.x.caller}, nil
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
	return r.RenditionCache.Load(ctx, k, func(ctx context.Context) ([]byte, error) {
		r.x.renders.Add(1)
		r.x.rendering.Add(1)
		defer r.x.rendering.Add(-1)
		return render(ctx)
	})
}

func (r viewRenditions) Put(k formats.RenditionKey, doc []byte) {
	// The mark of an index past the bound is one byte and no document.
	if k.Repo.ID == 30 && !strings.HasSuffix(k.Variant, "#streamed") {
		r.x.t.Errorf("a document of the virtual repository was put under %q outside a joined render", k.Variant)
	}
	r.RenditionCache.Put(k, doc)
}

// ask sends a GET of the path as the caller of the name, revalidating etag where it is not "".
func (x *viewFixture) ask(caller, path, etag string) (*httptest.ResponseRecorder, error) {
	return x.send(http.MethodGet, caller, path, etag)
}

func (x *viewFixture) send(method, caller, path, etag string) (*httptest.ResponseRecorder, error) {
	rq, err := x.h.NewRequest(x.t.Context(), method, path, nil)
	if err != nil {
		return nil, err
	}
	rq.Host = viewHostOf{x.h, x}
	rq.Header.Set("X-Caller", caller)
	if etag != "" {
		rq.Header.Set("If-None-Match", etag)
	}
	if x.caller.system {
		rq.Subject = authz.Subject{Kind: principal.KindSystem}
	}
	w := httptest.NewRecorder()
	cp, _ := parsePath(path)
	switch cp.kind {
	case kindShardIndex:
		err = x.f.handleShardIndex(x.t.Context(), rq, w)
	case kindShard:
		err = x.f.handleShard(x.t.Context(), rq, w)
	default:
		err = x.f.handleRepodata(x.t.Context(), rq, w)
	}
	return w, err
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
		ix, err := repodata.ReadShardIndex(x.up.Docs[path], shardLimits())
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
