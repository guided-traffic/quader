package conan

import (
	"bytes"
	"context"
	"net/http"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/conan/conantest"
	"github.com/guided-traffic/quader/internal/formats/conan/manifest"
	"github.com/guided-traffic/quader/internal/formats/formattest"
)

// passHost is a remote with cache.storeArtifacts false of the format f over the fake upstream up, whose engine passes a file through.
func passHost(t *testing.T, f *Format, up *formattest.MemRemote) *formattest.Host {
	t.Helper()
	return passHostAs(t, f, 1, up)
}

// passHostAs is passHost of the remote with the ID repo.
func passHostAs(t *testing.T, f *Format, repo int64, up *formattest.MemRemote) *formattest.Host {
	t.Helper()
	up.NegativeMisses = true
	o := hostOptions()
	o.RemoteURL, o.RepoID = kitUpstream, repo
	h, err := formattest.PassHost(f, o, up)
	if err != nil {
		t.Fatal(err)
	}
	return h
}

// pending is how many manifests the replica holds.
func (p *pendingManifests) pending() int64 {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.held
}

// askedFiles are the files the engine was asked for, without the documents.
func askedFiles(up *formattest.MemRemote) []string {
	return slices.DeleteFunc(up.Asked(), func(s string) bool { return strings.HasPrefix(s, "metadata ") })
}

// between is a host whose engine runs fetched before it answers a fetch of the format's own, and whose cache holds the manifests where
// stored is set.
type between struct {
	formats.Host
	fetched func()
	stored  bool
}

func (h between) Remote() formats.RemoteFetcher { return betweenRemote{h.Host.Remote(), h} }

type betweenRemote struct {
	formats.RemoteFetcher
	h between
}

func (r betweenRemote) FetchOwn(ctx context.Context, rq *formats.Request, p formats.Path, d formats.Digests, keep int64) ([]byte, error) {
	if r.h.fetched != nil {
		r.h.fetched()
	}
	return r.RemoteFetcher.FetchOwn(ctx, rq, p, d, keep)
}

func (r betweenRemote) Cached(ctx context.Context, rq *formats.Request, p formats.Path) (formats.Item, bool, error) {
	if r.h.stored && strings.HasSuffix(p.Path, "/"+manifest.FileName) {
		return formats.Item{}, true, nil
	}
	return r.RemoteFetcher.Cached(ctx, rq, p)
}

// passed asks for a file under the ledger's ticket, over the host that wrap makes of the kit's.
func passed(t *testing.T, h *formattest.Host, l *formattest.WorkLedger, path string, wrap ...func(h formats.Host) formats.Host) *formattest.Response {
	t.Helper()
	rq, err := h.NewRequest(l.In(context.Background()), http.MethodGet, path, nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, w := range wrap {
		rq.Host = w(rq.Host)
	}
	return h.ServeRequest(rq, false)
}

// TestR_CONAN_018_APassedFileIsHeldToItsManifest: on a remote with cache.storeArtifacts false each file is held to its revision's
// manifest, which the request fetches for itself, holds in the replica's work memory and gives back, whether the file passes or not. A
// file the manifest does not name, a manifest of another revision and one past its bound are 502, the last two before the file is asked
// for. A stored manifest is used and none is fetched; a check without any is 503. Nothing is stored. Unit tier, files below a kilobyte.
func TestR_CONAN_018_APassedFileIsHeldToItsManifest(t *testing.T) {
	recipe, other := kitRecipe(kitKept), conantest.Recipe(kitPackage+"/"+kitKept, "other")
	binary := conantest.Binary(recipe, "Linux", "one")
	own := func(r conantest.Revision) string { return "own " + r.Stored(manifest.FileName) }
	file := func(r conantest.Revision, name string) string { return "artifact " + r.Stored(name) }
	for _, c := range []struct {
		name  string
		r     conantest.Revision
		file  string
		edit  func(up *formattest.MemRemote, f *Format)
		code  int
		asked []string
	}{
		{"a recipe's conanfile.py", recipe, "conanfile.py", nil, 200, []string{own(recipe), file(recipe, "conanfile.py")}},
		{"a recipe's sources", recipe, "conan_sources.tgz", nil, 200, []string{own(recipe), file(recipe, "conan_sources.tgz")}},
		{"a package", binary, "conan_package.tgz", nil, 200, []string{own(binary), file(binary, "conan_package.tgz")}},
		{"the manifest itself", recipe, manifest.FileName, nil, 200, []string{file(recipe, manifest.FileName)}},
		{"a file the manifest does not name so", recipe, "conanfile.py", func(up *formattest.MemRemote, _ *Format) {
			up.Artifacts[recipe.Stored("conanfile.py")] = []byte("import os\n")
		}, 502, []string{own(recipe)}},
		{"a manifest of another revision", recipe, "conanfile.py", func(up *formattest.MemRemote, _ *Format) {
			up.Artifacts[recipe.Stored(manifest.FileName)] = other.File(manifest.FileName).Data
		}, 502, nil},
		{"a manifest past the bound", recipe, "conanfile.py", func(_ *formattest.MemRemote, f *Format) { f.passing.maxBytes = 10 }, 502, []string{own(recipe)}},
	} {
		t.Run("R-CONAN-018 R-REPO-044 "+c.name, func(t *testing.T) {
			f, up := New(), kitRemote(kitKept)
			if c.edit != nil {
				c.edit(up, f)
			}
			h, l := passHost(t, f, up), &formattest.WorkLedger{}
			r := passed(t, h, l, c.r.Path(c.file))
			if r.Code != c.code || c.code == 200 && !bytes.Equal(r.Body.Bytes(), c.r.File(c.file).Data) {
				t.Errorf("%d %.200s, want %d", r.Code, r.Body, c.code)
			}
			if got := askedFiles(up); !slices.Equal(got, c.asked) {
				t.Errorf("the remote asked for %q, want %q", got, c.asked)
			}
			if wants := c.code == 200 && c.file != manifest.FileName; l.Held != 0 || wants && l.Charged == 0 {
				t.Errorf("the work memory charged %d and keeps %d, want a charge that is given back", l.Charged, l.Held)
			}
			if n := f.passing.pending(); n != 0 || len(h.LiveItems("")) != 0 {
				t.Errorf("the replica still holds %d manifests, the remote stores %v", n, h.LiveItems(""))
			}
		})
	}
	t.Run("R-CONAN-018 R-REPO-044 a stored manifest is used and none is fetched", func(t *testing.T) {
		f, up := New(), kitRemote(kitKept)
		h := passHost(t, f, up)
		if err := storedUpstream(up)(h); err != nil {
			t.Fatal(err)
		}
		f.passing.limit = 0 // it takes no place of a pending one
		r := passed(t, h, &formattest.WorkLedger{}, recipe.Path("conanfile.py"), func(h formats.Host) formats.Host { return between{Host: h, stored: true} })
		if got, want := askedFiles(up), []string{file(recipe, "conanfile.py")}; r.Code != 200 || !slices.Equal(got, want) {
			t.Errorf("%d, asked %q, want 200 and %q", r.Code, got, want)
		}
	})
	t.Run("R-CONAN-018 R-REPO-044 a check without a manifest is 503", func(t *testing.T) {
		h := passHost(t, New(), kitRemote(kitKept))
		rc := formats.RemoteContext{Repo: h.Repo(), Data: newTwin(), PassesThrough: true}
		_, err := h.Format().Remote().(formats.FillInspector).InspectFill(t.Context(), rc, formats.Path{Path: recipe.Stored("conanfile.py")},
			formattest.Spool(recipe.File("conanfile.py").Data))
		if e, ok := errs.As(err); !ok || e.Kind != errs.Unavailable {
			t.Errorf("%v, want 503", err)
		}
	})
}

// TestR_CONAN_018_AManifestIsChargedBeforeItIsFetched: the work memory is charged for the longest manifest before the upstream is asked for
// one, and where there is no room nothing is asked of it. While the file is checked the charge is what the manifest and its parse hold,
// also of one that holds more than the longest is long. A refused charge gives back the place and what was charged. Unit tier, files below
// a kilobyte.
func TestR_CONAN_018_AManifestIsChargedBeforeItIsFetched(t *testing.T) {
	recipe := kitRecipe(kitKept)
	path, size := recipe.Path("conanfile.py"), int64(len(recipe.File(manifest.FileName).Data))
	for _, c := range []struct {
		name     string
		maxBytes int64
		grants   int // the charges that are granted
		code     int
		held     int64 // at the start of the fetch, -1 for none
		asked    []string
	}{
		{"no room before the fetch", manifest.MaxBytes, 0, 503, -1, nil},
		{"no room for all of it", manifest.MaxBytes, 1, 503, -1, nil},
		{"room", manifest.MaxBytes, 99, 200, manifest.MaxBytes, []string{"own " + recipe.Stored(manifest.FileName), "artifact " + recipe.Stored("conanfile.py")}},
		{"a parse of more than was charged", size, 99, 200, size, []string{"own " + recipe.Stored(manifest.FileName), "artifact " + recipe.Stored("conanfile.py")}},
	} {
		t.Run("R-CONAN-018 "+c.name, func(t *testing.T) {
			f, up := New(), kitRemote(kitKept)
			f.passing.maxBytes = c.maxBytes
			l, held := &formattest.WorkLedger{Refuse: true, Grants: c.grants}, int64(-1)
			r := passed(t, passHost(t, f, up), l, path, func(h formats.Host) formats.Host {
				return between{Host: h, fetched: func() { _, held = l.Now() }}
			})
			if got := askedFiles(up); r.Code != c.code || held != c.held || !slices.Equal(got, c.asked) {
				t.Errorf("%d, %d bytes charged before the fetch, asked %q; want %d, %d, %q", r.Code, held, got, c.code, c.held, c.asked)
			}
			// The manifest's own check, and the longest manifest or what this one and its parse hold, whichever is more.
			if cost := manifest.Cost(size); c.code == 200 && l.Charged != cost+max(c.maxBytes, cost) {
				t.Errorf("%d bytes charged in all, want %d", l.Charged, cost+max(c.maxBytes, cost))
			}
			if n := f.passing.pending(); n != 0 || l.Held != 0 || len(f.passing.of) != 0 {
				t.Errorf("the replica still holds %d manifests and %d bytes", n, l.Held)
			}
		})
	}
}

// TestR_CONAN_018_TheManifestsPendingOnAReplicaAreBounded: a remote holds at most a quarter of the replica's places, and the places of
// every remote together end at the bound. A request without a place is 503 with Retry-After and asks for no file; the pending ones end
// well, and the next one after them is served. Unit tier, files below a kilobyte.
func TestR_CONAN_018_TheManifestsPendingOnAReplicaAreBounded(t *testing.T) {
	path := kitRecipe(kitKept).Path("conanfile.py")
	for _, c := range []struct {
		name   string
		limit  int64
		remote []int64 // the remote of each request; all are pending at once
		code   []int
	}{
		{"a remote at its quarter leaves room for another", 8, []int64{1, 1, 1, 2}, []int{200, 200, 503, 200}},
		{"the remotes together", 2, []int64{1, 2, 3}, []int{200, 200, 503}},
	} {
		t.Run("R-CONAN-018 "+c.name, func(t *testing.T) {
			f, code := New(), make([]int, len(c.remote))
			f.passing.limit = c.limit
			var ask func(i int)
			ask = func(i int) { // request i, and the ones after it while i is pending
				if i == len(c.remote) {
					return
				}
				up, later := kitRemote(kitKept), sync.OnceFunc(func() { ask(i + 1) })
				r := passed(t, passHostAs(t, f, c.remote[i], up), &formattest.WorkLedger{}, path, func(h formats.Host) formats.Host {
					return between{Host: h, fetched: later}
				})
				if code[i] = r.Code; r.Code == http.StatusServiceUnavailable && (r.Header().Get("Retry-After") != "1" || len(askedFiles(up)) != 0) {
					t.Errorf("request %d: Retry-After %q, asked %q; want 1 and no file", i, r.Header().Get("Retry-After"), askedFiles(up))
				}
				later() // where no manifest was fetched
			}
			ask(0)
			if !slices.Equal(code, c.code) {
				t.Errorf("the remotes %v answer %v, want %v", c.remote, code, c.code)
			}
			if r := passed(t, passHost(t, f, kitRemote(kitKept)), &formattest.WorkLedger{}, path); r.Code != http.StatusOK || f.passing.pending() != 0 {
				t.Errorf("the next one: %d, %d manifests pending, want 200 and none", r.Code, f.passing.pending())
			}
		})
	}
}

// membersResolver answers a file of a virtual repository through its members in turn, as the engine walks them: each member's gate runs
// under the request's context, and the first member that passes the file through and has it answers it.
type membersResolver struct {
	proceedResolver
	t       *testing.T
	members []*formattest.Host
	held    []int64 // the manifests pending after the gate of each member that keeps copies
	pending *pendingManifests
}

func (r *membersResolver) Artifact(ctx context.Context, rq *formats.Request, p formats.Path, _ formats.PathInfo, w http.ResponseWriter) error {
	for _, m := range r.members {
		mrq, err := m.NewRequest(ctx, rq.Method, rq.Escaped, nil)
		if err != nil {
			r.t.Fatal(err)
		}
		if s, _ := mrq.Repo.Remote(); !s.Cache.StoreArtifacts {
			if err := mrq.Host.Remote().Artifact(ctx, mrq, p, formats.Digests{}, w); !errs.IsMemberMiss(err) {
				return err
			}
			continue
		}
		if _, err := m.Format().Remote().BeforeArtifact(ctx, mrq.Host, mrq, p); err != nil {
			return err
		}
		r.held = append(r.held, r.pending.pending())
	}
	return notFound("file " + p.Path)
}

// TestR_CONAN_018_EachMemberPassesAFileByItsOwnSetting: through a virtual repository a member that keeps copies has its manifest stored
// and holds none for the request, and the next one, which stores none, holds its own for the one file (R-CONAN-021). Unit tier, files
// below a kilobyte.
func TestR_CONAN_018_EachMemberPassesAFileByItsOwnSetting(t *testing.T) {
	recipe := kitRecipe(kitKept)
	f, kept, none := New(), kitRemote(kitKept), kitRemote(kitKept)
	kept.NegativeMisses = true
	o := hostOptions()
	o.Class, o.RepoID, o.RepoKey, o.RemoteURL, o.Remote = formats.Remote, 2, "conan-kept", kitUpstream, kept
	r := &membersResolver{t: t, members: []*formattest.Host{formattest.NewHost(f, o), passHost(t, f, none)}, pending: f.passing}
	v := hostOptions()
	v.Class, v.RepoID, v.RepoKey, v.Resolver, v.Remote = formats.Virtual, 3, "conan-all", r, &formattest.MemRemote{}
	l := &formattest.WorkLedger{}
	resp := passed(t, formattest.NewHost(f, v), l, recipe.Path("conanfile.py"))
	if resp.Code != http.StatusOK || !bytes.Equal(resp.Body.Bytes(), recipe.File("conanfile.py").Data) {
		t.Errorf("%d %s, want the file", resp.Code, resp.Body)
	}
	own := "own " + recipe.Stored(manifest.FileName)
	if a, b := askedFiles(kept), askedFiles(none); !slices.Equal(a, []string{own}) || !slices.Equal(b, []string{own, "artifact " + recipe.Stored("conanfile.py")}) {
		t.Errorf("the members asked for %q and %q", a, b)
	}
	if !slices.Equal(r.held, []int64{0}) || f.passing.pending() != 0 || l.Held != 0 || l.Charged == 0 {
		t.Errorf("pending after the member that keeps copies: %v, at the end %d; charged %d, kept %d", r.held, f.passing.pending(), l.Charged, l.Held)
	}
}

// TestR_CONAN_018_AMemberWithoutTheFileLeavesNoManifestBehind: a member that passes files through, whose upstream lists the revision and
// lacks the file, holds its manifest no longer once the walk of the virtual repository asks the next member (R-CONAN-021). Unit tier,
// files below a kilobyte.
func TestR_CONAN_018_AMemberWithoutTheFileLeavesNoManifestBehind(t *testing.T) {
	recipe := kitRecipe(kitKept)
	f, lacks, kept, none := New(), kitRemote(kitKept), kitRemote(kitKept), kitRemote(kitKept)
	delete(lacks.Artifacts, recipe.Stored("conanfile.py"))
	kept.NegativeMisses = true
	o := hostOptions()
	o.Class, o.RepoID, o.RepoKey, o.RemoteURL, o.Remote = formats.Remote, 4, "conan-kept", kitUpstream, kept
	r := &membersResolver{
		t: t, members: []*formattest.Host{passHostAs(t, f, 2, lacks), formattest.NewHost(f, o), passHostAs(t, f, 5, none)}, pending: f.passing,
	}
	v := hostOptions()
	v.Class, v.RepoID, v.RepoKey, v.Resolver, v.Remote = formats.Virtual, 3, "conan-all", r, &formattest.MemRemote{}
	l := &formattest.WorkLedger{}
	resp := passed(t, formattest.NewHost(f, v), l, recipe.Path("conanfile.py"))
	if resp.Code != http.StatusOK || !bytes.Equal(resp.Body.Bytes(), recipe.File("conanfile.py").Data) {
		t.Errorf("%d %s, want the file of the last member", resp.Code, resp.Body)
	}
	if got, want := askedFiles(lacks), "own "+recipe.Stored(manifest.FileName); len(got) == 0 || got[0] != want {
		t.Errorf("the first member asked for %q, want its manifest first", got)
	}
	if !slices.Equal(r.held, []int64{0}) || f.passing.pending() != 0 || l.Held != 0 {
		t.Errorf("pending at the second member: %v, at the end %d; the work memory keeps %d", r.held, f.passing.pending(), l.Held)
	}
}
