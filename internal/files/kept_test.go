package files

import (
	"context"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/authz"
	"github.com/guided-traffic/quader/internal/config"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/items"
	"github.com/guided-traffic/quader/internal/qname"
	rc "github.com/guided-traffic/quader/internal/remotecuration"
	"github.com/guided-traffic/quader/internal/repository"
)

// scopedSeam classifies "@<scope>/<name>/-/<name>-<version>.tgz" into the package "@<scope>/<name>" and its version, a path below
// "@<scope>/<name>/" into the package, and the folder "@<scope>" into none, as npm's paths are.
type scopedSeam struct{ packageSeam }

func (s *scopedSeam) Classify(_ repository.Repository, p repository.Cleaned) PathClass {
	parts := strings.SplitN(p.Path, "/", 3)
	if len(parts) < 2 {
		return PathClass{Kind: authz.KindArtifact, ByName: true}
	}
	pc := PathClass{Kind: authz.KindArtifact, ByName: true, Package: parts[0] + "/" + parts[1]}
	if len(parts) == 3 {
		if file, ok := strings.CutPrefix(parts[2], "-/"+parts[1]+"-"); ok {
			pc.Version = strings.TrimSuffix(file, ".tgz")
		}
	}
	return pc
}

// subtree is an item store whose listings answer the files given, each asked of the visibility the caller handed it.
type subtree struct {
	store
	files []string
}

func (s *subtree) Children(ctx context.Context, _ items.RepoRef, cq items.ChildrenQuery, visible items.Visibility) (items.ChildrenPage, error) {
	var rows []items.Child
	for _, f := range s.files {
		if cq.Path == "" || strings.HasPrefix(f, cq.Path+"/") {
			rows = append(rows, items.Child{Abs: f, Path: f, Kind: items.KindFile})
		}
	}
	ok, err := visible(ctx, rows)
	if err != nil {
		return items.ChildrenPage{}, err
	}
	var page items.ChildrenPage
	for i, r := range rows {
		if ok[i] {
			page.Items = append(page.Items, r)
		}
	}
	return page, nil
}

// manager answers manage as decides says, and allows every read.
type manager struct {
	*access
	decides bool
}

func (m *manager) Decide(ctx context.Context, c authz.Coordinate) authz.Decision {
	if slices.Contains(c.Actions, authz.Manage) && !m.decides {
		return authz.Decision{Outcome: authz.DenyVisible, Reason: authz.ReasonNoGrant}
	}
	return m.access.Decide(ctx, c)
}

func (m *manager) PathsAllowed(ctx context.Context, base authz.Coordinate, a authz.Action, paths []string, classify authz.Classifier) ([]bool, error) {
	if a == authz.Manage {
		return slices.Repeat([]bool{m.decides}, len(paths)), nil
	}
	return m.access.PathsAllowed(ctx, base, a, paths, classify)
}

// TestR_CUR_015_TheFilesViewWithholdsWhatAnExaminationStored: of a remote, a caller who may not decide its requests is not listed what
// a request's examination stored and the rules do not deliver (Q-CUR-283): the version's file, the folders of a package withheld whole,
// and the scope's folder that holds nothing else, and a file that names no version where no delivered version holds it (Q-CUR-108150); a
// delivered version, a file it shares and a folder that holds one stay. A decider and a system subject
// are listed everything. Unit, microseconds, an item store of six paths.
func TestR_CUR_015_TheFilesViewWithholdsWhatAnExaminationStored(t *testing.T) {
	withheld := func(context.Context, []int64) (map[int64]rc.Withheld, error) {
		w := rc.NewWithheld([]string{"@acme/b", "@corp/c"}, map[string][]string{"@acme/b": {"1.0.0"}, "@corp/c": {"0.9.0", "1.0.0"}},
			func(name, version string) bool { return name == "@corp/c" && version == "0.9.0" })
		w.AddPaths("@acme/b", "1.0.0", []string{"@acme/b/-/b-1.0.0.tgz"})
		w.AddPaths("@corp/c", "1.0.0", []string{"@corp/c/-/c-1.0.0.tgz"})
		w = w.SetContent(func(context.Context) (map[string][]string, error) {
			return map[string][]string{"@corp/c": {"@corp/c/blobs/own"}}, nil
		})
		return map[int64]rc.Withheld{9: w}, nil
	}
	st := &subtree{files: []string{"@acme/b/-/b-1.0.0.tgz", "@corp/c/blobs/own", "@corp/c/blobs/shared", "@corp/c/-/c-0.9.0.tgz", "@corp/c/-/c-1.0.0.tgz", "left-pad/-/left-pad-1.3.0.tgz"}}
	remote := repository.Repository{ID: "9", Name: qr("npm-remote"), Class: repository.Remote, Format: "pkgfmt"}
	svc, err := New(Options{Items: st, Formats: &scopedSeam{}, Repos: repos{"npm-remote": remote}, Examined: withheld})
	if err != nil {
		t.Fatal(err)
	}
	entries := []items.Child{
		{Abs: "@acme", Kind: items.KindFolder},
		{Abs: "@acme/b", Kind: items.KindFolder},
		{Abs: "@acme/b/-/b-1.0.0.tgz", Kind: items.KindFile},
		{Abs: "@corp", Kind: items.KindFolder},
		{Abs: "@corp/c", Kind: items.KindFolder},
		{Abs: "@corp/c/-/c-0.9.0.tgz", Kind: items.KindFile},
		{Abs: "@corp/c/-/c-1.0.0.tgz", Kind: items.KindFile},
		{Abs: "left-pad/-/left-pad-1.3.0.tgz", Kind: items.KindFile},
		{Abs: "@corp/c/blobs/own", Kind: items.KindFile},
		{Abs: "@corp/c/blobs/shared", Kind: items.KindFile},
	}
	reader := []bool{false, false, false, true, true, true, false, true, false, true}
	for _, tc := range []struct {
		name string
		c    Caller
		want []bool
	}{
		{"a reader who may not decide", caller2(&manager{access: &access{allow: true}}), reader},
		{"a decider", caller2(&manager{access: &access{allow: true}, decides: true}), slices.Repeat([]bool{true}, len(entries))},
		{"a system subject", Caller{Access: &manager{access: &access{allow: true}}, Subject: authz.Subject{Kind: "system"}}, slices.Repeat([]bool{true}, len(entries))},
	} {
		t.Run("R-CUR-015 "+tc.name, func(t *testing.T) {
			got, err := svc.visibleRows(context.Background(), svc.keptFrom(tc.c, remote, nil, shows), false, entries)
			if err != nil {
				t.Fatal(err)
			}
			for i, e := range entries {
				if got[i] != tc.want[i] {
					t.Errorf("%s listed %v, want %v", e.Abs, got[i], tc.want[i])
				}
			}
		})
	}

	t.Run("R-CUR-015 a read of a withheld path is a read of nothing", func(t *testing.T) {
		k := svc.keptFrom(caller2(&manager{access: &access{allow: true}}), remote, nil, serves)
		for path, want := range map[string]bool{"@acme/b/-/b-1.0.0.tgz": true, "@acme": true, "@corp/c/-/c-0.9.0.tgz": false, "": false} {
			kind := items.KindFile
			if !strings.HasSuffix(path, ".tgz") {
				kind = items.KindFolder
			}
			shown := []bool{true}
			if err := k.clear(context.Background(), []items.Child{{Abs: path, Kind: kind}}, shown); err != nil || shown[0] == want {
				t.Errorf("%q hidden %v (%v), want %v", path, !shown[0], err, want)
			}
		}
	})
}

// keptSeam is scopedSeam for the repositories of its format, whose files have checksum files, and whose layout holds the content of
// @acme/app under a name the endpoint's rules do not expose, as an image's layer is held under its digest.
type keptSeam struct {
	scopedSeam
	asked []Exposure
}

func (s *keptSeam) Classify(repo repository.Repository, p repository.Cleaned) PathClass {
	if repo.Format != "pkgfmt" {
		return PathClass{}
	}
	return s.scopedSeam.Classify(repo, p)
}

func (s *keptSeam) ChecksumSidecars(repository.Repository) bool { return true }

func (s *keptSeam) Unexposed(_ context.Context, _ repository.Repository, x Exposure, paths []string) ([]bool, error) {
	s.asked = append(s.asked, x)
	out := make([]bool, len(paths))
	for i, p := range paths {
		out[i] = strings.HasPrefix(p, "@acme/")
	}
	return out, nil
}

// claimRouter routes every member and refuses a remote the names of @acme, except through the virtual repository whose pin rule names it.
type claimRouter struct{ pinned string }

func (claimRouter) Route(_ context.Context, v repository.Repository, _ repository.RouteRequest) (repository.Route, error) {
	return repository.Route{Admitted: true, Members: v.Members()}, nil
}

func (r claimRouter) RemoteRefused(_ context.Context, remote repository.Repository, name string, via *repository.Repository) (bool, error) {
	return remote.Class == repository.Remote && strings.HasPrefix(name, "@acme/") && (via == nil || via.Name.Key != r.pinned), nil
}

func (claimRouter) RefusesSome(_ context.Context, remote repository.Repository) (bool, error) {
	return remote.Class == repository.Remote, nil
}

// exposesAll is a view that exposes every package and version: what the seam says of a path is the only thing that hides it.
type exposesAll struct{}

func (exposesAll) Package(string) bool         { return true }
func (exposesAll) Version(string, string) bool { return true }

// searchStore is a treeStore whose search hits every file of the repositories asked, each through the visibility unless read whole.
type searchStore struct{ treeStore }

func (s *searchStore) Search(ctx context.Context, sq items.SearchQuery, visible items.HitVisibility) (items.SearchPage, error) {
	var page items.SearchPage
	for _, id := range sq.Repos {
		for _, p := range s.paths[id] {
			hit := items.Hit{RepoID: id, Path: p}
			if !sq.Whole[id] {
				ok, err := visible(ctx, []items.Hit{hit})
				if err != nil {
					return items.SearchPage{}, err
				}
				if !ok[0] {
					continue
				}
			}
			page.Hits = append(page.Hits, hit)
		}
	}
	return page, nil
}

const (
	keptFile  = "@acme/app/-/app-1.0.0.tgz"
	shownFile = "@corp/lib/-/lib-1.0.0.tgz"
)

// keptFixture is a remote that holds keptFile and shownFile, a virtual repository of its format and one of the /files/ protocol over it.
func keptFixture(t *testing.T, o Options) *Service {
	t.Helper()
	remote := member(1, "pkg-remote", "pkgfmt", repository.Remote)
	target := member(5, "generic-local", "generic", repository.Local)
	st := &searchStore{treeStore{paths: map[int64][]string{1: {"@acme/", keptFile, "@corp/", shownFile}}}}
	st.stored.SHA256[0], st.stored.Size = 0xAB, 1
	all := repository.Assemble(member(8, "pkg-all", "pkgfmt", repository.Virtual), []repository.Repository{remote}, nil, 0)
	merged := repository.Assemble(member(9, "files-all", "filesfmt", repository.Virtual), []repository.Repository{remote}, nil, 0)
	o.Items, o.Repos = st, repos{"pkg-remote": remote, "generic-local": target, "pkg-all": all, "files-all": merged}
	o.DeployByChecksum, o.Catalog = config.StorageDeployByChecksum{Enabled: true}, filesCatalog()
	svc, err := New(o)
	if err != nil {
		t.Fatal(err)
	}
	return svc
}

// routedSeam places every path in no package, a path below ".symbols/<name>" under that routing name.
type routedSeam struct{ packageSeam }

func (*routedSeam) Classify(_ repository.Repository, p repository.Cleaned) PathClass {
	pc := PathClass{Kind: authz.KindArtifact, ByName: true}
	if rest, ok := strings.CutPrefix(p.Path, ".symbols/"); ok {
		pc.RoutingName = rest
		if i := strings.LastIndex(rest, "/-/"); i >= 0 {
			pc.RoutingName = rest[:i]
		}
	}
	return pc
}

// TestR_REPO_023_AFileOfNoPackageIsKeptByItsRoutingName: what a remote stored of a globally claimed routing name (a symbol file, which
// belongs to no package) is hidden with its folder as a package's files are (Q-REPO-739), and shown on the management API's roads to who
// manages the remote; a file of another routing name and one of none stay.
func TestR_REPO_023_AFileOfNoPackageIsKeptByItsRoutingName(t *testing.T) {
	svc := keptFixture(t, Options{Formats: &routedSeam{}, Router: claimRouter{}})
	remote, err := svc.repos.ByName(t.Context(), qr("pkg-remote"))
	if err != nil {
		t.Fatal(err)
	}
	rows := []items.Child{
		{Abs: ".symbols/@acme/widgets.pdb/-/1", Kind: items.KindFile},
		{Abs: ".symbols/@acme/widgets.pdb", Kind: items.KindFolder},
		{Abs: ".symbols/@corp/lib.pdb/-/1", Kind: items.KindFile},
		{Abs: "index.json", Kind: items.KindFile},
	}
	for _, c := range []struct {
		name    string
		road    road
		manages bool
		want    []bool
	}{
		{"served", serves, true, []bool{false, false, true, true}},
		{"shown to a reader", shows, false, []bool{false, false, true, true}},
		{"shown to who manages the remote", shows, true, []bool{true, true, true, true}},
	} {
		got := slices.Repeat([]bool{true}, len(rows))
		k := svc.keptFrom(caller2(&manager{access: &access{allow: true}, decides: c.manages}), remote, nil, c.road)
		if err := k.clear(t.Context(), rows, got); err != nil || !slices.Equal(got, c.want) {
			t.Errorf("%s: %v, %v, want %v", c.name, got, err, c.want)
		}
	}
}

// membersClaim routes a name of @team, which no global claim covers, to the local members alone, as a claim of scope members of one of them does.
type membersClaim struct{ claimRouter }

func (membersClaim) Route(_ context.Context, v repository.Repository, req repository.RouteRequest) (repository.Route, error) {
	out := repository.Route{Admitted: true}
	for _, m := range v.Members() {
		if m.Class == repository.Local || !strings.HasPrefix(req.Name, "@team/") {
			out.Members = append(out.Members, m)
		}
	}
	return out, nil
}

// TestR_REPO_023_AVirtualRepositoryRoutesAFileOfNoPackageByItsRoutingName: a read of /files/ and the item API through a virtual repository
// ask the claims and pin rules for the routing name of a file that belongs to no package, as the format's own road does. Unit, no data.
func TestR_REPO_023_AVirtualRepositoryRoutesAFileOfNoPackageByItsRoutingName(t *testing.T) {
	const claimed, free = ".symbols/@team/widgets.pdb/-/1", ".symbols/@corp/lib.pdb/-/1"
	remote := member(1, "pkg-remote", "pkgfmt", repository.Remote)
	st := &searchStore{treeStore{paths: map[int64][]string{1: {claimed, free}}}}
	st.stored.SHA256[0], st.stored.Size = 0xAB, 1
	all := repository.Assemble(member(8, "pkg-all", "pkgfmt", repository.Virtual), []repository.Repository{remote}, nil, 0)
	svc, err := New(Options{
		Items: st, Repos: repos{"pkg-remote": remote, "pkg-all": all}, Catalog: filesCatalog(), Formats: &routedSeam{}, Router: membersClaim{},
	})
	if err != nil {
		t.Fatal(err)
	}
	for path, served := range map[string]bool{claimed: false, free: true} {
		_, download := svc.Stat(t.Context(), caller2(&access{allow: true}), qr("pkg-all"), repository.Cleaned{Path: path})
		_, described := svc.Properties(t.Context(), caller2(&access{allow: true}), qr("pkg-all"), path, nil)
		for road, err := range map[string]error{"a download": download, "the properties": described} {
			if served && err != nil || !served && errs.KindOf(err) != errs.NotFound {
				t.Errorf("%s of %s: %v, want it served %v", road, path, err, served)
			}
		}
	}
}

// keptRoad is a read of a file: whether it finds the file at the path.
type keptRoad struct {
	name string
	// managed is a road of the management API on the remote itself, which shows who manages the remote what a claim keeps.
	managed bool
	// folder is a road that asks the folder above the file, which the decision point hides on an endpoint with rules.
	folder bool
	finds  func(ctx context.Context, svc *Service, c Caller, path string) (bool, error)
}

func keptRoads() []keptRoad {
	found := func(err error) (bool, error) {
		if errs.KindOf(err) == errs.NotFound {
			return false, nil
		}
		return err == nil, err
	}
	stat := func(repo, suffix string) func(context.Context, *Service, Caller, string) (bool, error) {
		return func(ctx context.Context, svc *Service, c Caller, path string) (bool, error) {
			_, err := svc.Stat(ctx, c, qr(repo), repository.Cleaned{Path: path + suffix})
			return found(err)
		}
	}
	list := func(repo string, strict bool) func(context.Context, *Service, Caller, string) (bool, error) {
		return func(ctx context.Context, svc *Service, c Caller, path string) (bool, error) {
			page, err := svc.Children(ctx, c, qr(repo), ChildrenQuery{Recursive: true, Limit: 10, Strict: strict})
			return slices.ContainsFunc(page.Items, func(e items.Child) bool { return e.Abs == path }), err
		}
	}
	describe := func(repo string) func(context.Context, *Service, Caller, string) (bool, error) {
		return func(ctx context.Context, svc *Service, c Caller, path string) (bool, error) {
			_, err := svc.ItemInfo(ctx, c, qr(repo), path)
			return found(err)
		}
	}
	search := func(addressed qname.Repo) func(context.Context, *Service, Caller, string) (bool, error) {
		return func(ctx context.Context, svc *Service, c Caller, path string) (bool, error) {
			remote, err := svc.repos.ByName(ctx, qr("pkg-remote"))
			if err != nil {
				return false, err
			}
			page, err := svc.Search(ctx, c, []SearchRepo{{Repo: remote, Addressed: addressed, Whole: true}}, items.SearchQuery{})
			return slices.ContainsFunc(page.Hits, func(h items.Hit) bool { return h.Path == path }), err
		}
	}
	listed := func(addressed qname.Repo) func(context.Context, *Service, Caller, string) (bool, error) {
		return func(ctx context.Context, svc *Service, c Caller, path string) (bool, error) {
			ok, err := svc.Listed(ctx, c, addressed, qr("pkg-remote"), []string{path})
			return len(ok) == 1 && ok[0], err
		}
	}
	return []keptRoad{
		{name: "a download", finds: stat("pkg-remote", "")},
		{name: "a checksum file", finds: stat("pkg-remote", ".sha256")},
		{name: "the index of /files/", finds: list("pkg-remote", true)},
		{name: "a folder without its slash", folder: true, finds: func(ctx context.Context, svc *Service, c Caller, path string) (bool, error) {
			scope, _, _ := strings.Cut(path, "/")
			return svc.Folder(ctx, c, qr("pkg-remote"), scope)
		}},
		{name: "a deploy by checksum", finds: func(ctx context.Context, svc *Service, c Caller, path string) (bool, error) {
			st := svc.items.(*searchStore)
			st.referrers = []items.Referrer{{RepoID: 1, Path: path}}
			_, err := svc.Deploy(ctx, c, DeployRequest{
				Repo: qr("generic-local"), Path: repository.Cleaned{Path: "copy.tgz"}, Body: strings.NewReader(""), ByChecksum: ChecksumExplicit,
				Expect: items.Expected{SHA256: st.stored.SHA256[:]},
			})
			return found(err)
		}},
		{name: "a copy", finds: func(ctx context.Context, svc *Service, c Caller, path string) (bool, error) {
			with, st := *svc, &sourceStore{store: store{byPath: map[string]items.Item{path: {Path: path, Kind: items.KindFile}}}}
			with.items = st
			_, err := with.Copy(ctx, c, CopyRequest{Source: qr("pkg-remote"), SourcePath: path, Target: qr("generic-local"), TargetPath: "copy"})
			ok, err := found(err)
			return ok && len(st.ran) == 1, err
		}},
		{name: "the hold of a version's content", finds: func(ctx context.Context, svc *Service, c Caller, path string) (bool, error) {
			held, err := svc.Hold(ctx, c, qr("pkg-remote"), path)
			ok, err := found(err)
			return ok && held == "", err
		}},
		{name: "a name that stands on another row", managed: true, finds: listed(qname.Repo{})},
		{name: "a name that stands on another row through a virtual repository", finds: listed(qr("pkg-all"))},
		{name: "a name that stands on another row of a merged listing", finds: listed(qr("files-all"))},
		{name: "a download through a virtual repository", finds: stat("pkg-all", "")},
		{name: "a description through a virtual repository", finds: describe("pkg-all")},
		{name: "a search through a virtual repository", finds: search(qr("pkg-all"))},
		{name: "the merged listing of a virtual repository", finds: list("files-all", true)},
		{name: "a description", managed: true, finds: describe("pkg-remote")},
		{name: "the properties", managed: true, finds: func(ctx context.Context, svc *Service, c Caller, path string) (bool, error) {
			_, err := svc.Properties(ctx, c, qr("pkg-remote"), path, nil)
			return found(err)
		}},
		{name: "a listing of the management API", managed: true, finds: list("pkg-remote", false)},
		{name: "a search", managed: true, finds: search(qname.Repo{})},
	}
}

// TestR_EP_014_EveryRoadHidesWhatIsKept: each road that reads a stored item of a remote answers a kept one as a path that holds nothing
// and finds the one beside it, for each of the three things that keep an item (kept): a request's examination (R-CUR-015), which who
// manages the remote decides and sees; a global claim (R-REPO-023), which keeps the item from everyone on a road that serves it and
// shows it to who manages the remote on the management API's roads; and the endpoint's rules (R-EP-014), which exempt nobody. Unit tier,
// a store of two paths, no bodies, microseconds.
func TestR_EP_014_EveryRoadHidesWhatIsKept(t *testing.T) {
	ctx := context.Background()
	reader := caller2(&manager{access: &access{allow: true}})
	decider := caller2(&manager{access: &access{allow: true}, decides: true})
	system := Caller{Access: &manager{access: &access{allow: true}}, Subject: authz.Subject{Kind: "system"}}
	examined := func(context.Context, []int64) (map[int64]rc.Withheld, error) {
		w := rc.NewWithheld([]string{"@acme/app"}, map[string][]string{"@acme/app": {"1.0.0"}}, func(string, string) bool { return false })
		w.AddPaths("@acme/app", "1.0.0", []string{keptFile})
		return map[int64]rc.Withheld{1: w}, nil
	}
	exposure := func(_ context.Context, _ *authz.Index, endpoint string, addressed, _ qname.Repo) Exposure {
		return Exposure{Endpoint: endpoint, Fingerprint: "f1", Addressed: addressed, View: exposesAll{}}
	}
	never := func(keptRoad) bool { return false }
	always := func(keptRoad) bool { return true }
	for _, thing := range []struct {
		name string
		o    Options
		// shown says for each caller on which roads the kept file is found.
		reader, decider, system func(keptRoad) bool
		skip                    func(keptRoad) bool
	}{
		{"R-CUR-015 an examination", Options{Examined: examined}, never, always, always, never},
		{"R-REPO-023 a global claim", Options{Router: claimRouter{}}, never, func(r keptRoad) bool { return r.managed }, never, never},
		// The decision point hides the folders of such a format on an endpoint with rules (Q-EP-59), and a virtual repository of the /files/
		// protocol has rules over paths, which it decided as well.
		{"R-EP-014 the endpoint's rules", Options{Exposure: exposure}, never, never, never, func(r keptRoad) bool {
			return r.folder || r.name == "the merged listing of a virtual repository" || r.name == "a name that stands on another row of a merged listing"
		}},
	} {
		for _, road := range keptRoads() {
			if thing.skip(road) {
				continue
			}
			t.Run(thing.name+": "+road.name, func(t *testing.T) {
				for _, c := range []struct {
					name  string
					c     Caller
					shown bool
				}{{"a reader", reader, thing.reader(road)}, {"who manages the remote", decider, thing.decider(road)}, {"a system subject", system, thing.system(road)}} {
					o := thing.o
					o.Formats = &keptSeam{}
					svc := keptFixture(t, o)
					if got, err := road.finds(ctx, svc, c.c, keptFile); err != nil || got != c.shown {
						t.Errorf("%s finds the kept file: %v (%v), want %v", c.name, got, err, c.shown)
					}
					if got, err := road.finds(ctx, svc, c.c, shownFile); err != nil || !got {
						t.Errorf("%s finds the file beside it: %v (%v), want true", c.name, got, err)
					}
				}
			})
		}
	}
}

// TestR_REPO_023_APinRuleServesAClaimedNameThroughItsVirtualRepository: through a virtual repository whose pin rule names the remote, a
// claimed name is served, and the remote addressed directly keeps refusing it. Unit tier, no bodies.
func TestR_REPO_023_APinRuleServesAClaimedNameThroughItsVirtualRepository(t *testing.T) {
	svc := keptFixture(t, Options{Router: claimRouter{pinned: "pkg-all"}, Formats: &keptSeam{}})
	c, p := caller2(&manager{access: &access{allow: true}}), repository.Cleaned{Path: keptFile}
	if res, err := svc.Stat(context.Background(), c, qr("pkg-all"), p); err != nil || res.ResolvedFrom != "pkg-remote" {
		t.Errorf("through the virtual repository: from %q, %v", res.ResolvedFrom, err)
	}
	if _, err := svc.Stat(context.Background(), c, qr("pkg-remote"), p); errs.KindOf(err) != errs.NotFound {
		t.Errorf("the remote itself: %v, want the 404", err)
	}
}

// TestR_REPO_023_AFileAClaimKeepsSaysSoToWhoManagesTheRemote: of a file that a global claim keeps, who manages the remote reads the
// description, is told that the claim keeps it, and finds nothing at its download; of the file beside it nothing is said and the download
// finds it. A reader and a system subject are told nothing, and through a virtual repository nobody is, also where its pin rule serves
// the name. Unit tier, no bodies.
func TestR_REPO_023_AFileAClaimKeepsSaysSoToWhoManagesTheRemote(t *testing.T) {
	manages := caller2(&manager{access: &access{allow: true}, decides: true})
	reader := caller2(&manager{access: &access{allow: true}})
	system := Caller{Access: &manager{access: &access{allow: true}}, Subject: authz.Subject{Kind: "system"}}
	for _, tc := range []struct {
		name, repo, path              string
		c                             Caller
		pinned                        string
		described, downloaded, claims bool
	}{
		{"who manages the remote", "pkg-remote", keptFile, manages, "", true, false, true},
		{"who manages the remote, where a pin rule serves the name elsewhere", "pkg-remote", keptFile, manages, "pkg-all", true, false, true},
		{"who manages the remote, of a free name", "pkg-remote", shownFile, manages, "", true, true, false},
		{"a reader", "pkg-remote", keptFile, reader, "", false, false, false},
		{"a system subject", "pkg-remote", keptFile, system, "", false, false, false},
		{"through a virtual repository", "pkg-all", keptFile, manages, "", false, false, false},
		{"through a virtual repository whose pin rule names the remote", "pkg-all", keptFile, manages, "pkg-all", true, true, false},
	} {
		t.Run("R-REPO-023 "+tc.name, func(t *testing.T) {
			svc := keptFixture(t, Options{Router: claimRouter{pinned: tc.pinned}, Formats: &keptSeam{}})
			_, described := svc.ItemInfo(t.Context(), tc.c, qr(tc.repo), tc.path)
			_, downloaded := svc.Stat(t.Context(), tc.c, qr(tc.repo), repository.Cleaned{Path: tc.path})
			for road, r := range map[string]struct {
				err  error
				want bool
			}{"the description": {described, tc.described}, "the download": {downloaded, tc.downloaded}} {
				if r.want && r.err != nil || !r.want && errs.KindOf(r.err) != errs.NotFound {
					t.Errorf("%s: %v, want it found: %v", road, r.err, r.want)
				}
			}
			if got, err := svc.KeptByClaim(t.Context(), tc.c, qr(tc.repo), tc.path); err != nil || got != tc.claims {
				t.Errorf("kept by a claim: %v (%v), want %v", got, err, tc.claims)
			}
		})
	}
}

// TestR_EP_014_TheExposureIsAskedForTheAddressedRepository: a member of a virtual repository of its own format is asked with the rules of
// the virtual one, read in the member's own names; one of another format, whose rules name paths, is not asked, and neither is a repository on an endpoint without rules.
func TestR_EP_014_TheExposureIsAskedForTheAddressedRepository(t *testing.T) {
	var names qname.Repo
	view := func(_ context.Context, _ *authz.Index, endpoint string, addressed, repo qname.Repo) Exposure {
		names = repo
		return Exposure{Endpoint: endpoint, Fingerprint: "f1", Addressed: addressed, View: exposesAll{}}
	}
	none := func(context.Context, *authz.Index, string, qname.Repo, qname.Repo) Exposure { return Exposure{} }
	for _, tc := range []struct {
		name, repo, want string
		read             ExposureReader
	}{
		{"the repository itself", "pkg-remote", "pkg-remote", view},
		{"through a virtual repository of its format", "pkg-all", "pkg-all", view},
		{"through a virtual repository of another format", "files-all", "", view},
		{"an endpoint without rules", "pkg-remote", "", none},
	} {
		t.Run("R-EP-014 "+tc.name, func(t *testing.T) {
			seam := &keptSeam{}
			svc := keptFixture(t, Options{Exposure: tc.read, Formats: seam})
			if _, err := svc.Stat(context.Background(), caller2(&manager{access: &access{allow: true}}), qr(tc.repo), repository.Cleaned{Path: shownFile}); err != nil {
				t.Fatal(err)
			}
			if tc.want == "" {
				if len(seam.asked) != 0 {
					t.Fatalf("asked %+v, want nothing", seam.asked)
				}
				return
			}
			if len(seam.asked) != 1 || seam.asked[0].Addressed != qr(tc.want) || seam.asked[0].Endpoint != "customers" || seam.asked[0].Fingerprint != "f1" {
				t.Fatalf("asked %+v, want once for %s", seam.asked, tc.want)
			}
			if names != qr("pkg-remote") {
				t.Errorf("the rules are read in the names of %s, want those of the repository that holds the file", names)
			}
		})
	}
}

// TestR_CUR_015_AFolderOfWithheldFilesIsHiddenHoweverManyItHolds: the probe of a folder of no package reads at most folderProbe files; a
// folder whose files read are all withheld is hidden, also when it holds more, and one that shows a file among them is listed. Unit tier,
// 250 paths, no bodies.
func TestR_CUR_015_AFolderOfWithheldFilesIsHiddenHoweverManyItHolds(t *testing.T) {
	examined := func(context.Context, []int64) (map[int64]rc.Withheld, error) {
		w := rc.NewWithheld([]string{"@acme/app"}, nil, func(string, string) bool { return false })
		w.AddPaths("@acme/app", "1.0.0", []string{keptFile})
		return map[int64]rc.Withheld{1: w}, nil
	}
	many := make([]string, 0, folderProbe+50)
	for i := range folderProbe + 50 {
		many = append(many, fmt.Sprintf("@acme/app/-/app-1.0.%03d.tgz", i))
	}
	for _, tc := range []struct {
		name  string
		files []string
		want  bool
	}{
		{"more withheld files than the probe reads", many, false},
		{"a shown file among them", append([]string{"@acme/aaa/-/aaa-1.0.0.tgz"}, many...), true},
	} {
		t.Run("R-CUR-015 "+tc.name, func(t *testing.T) {
			svc := keptFixture(t, Options{Examined: examined, Formats: &keptSeam{}})
			svc.items.(*searchStore).paths[1] = append([]string{"@acme/"}, tc.files...)
			page, err := svc.Children(context.Background(), caller2(&manager{access: &access{allow: true}}), qr("pkg-remote"), ChildrenQuery{Folders: true, Limit: 10})
			if err != nil {
				t.Fatal(err)
			}
			if got := slices.ContainsFunc(page.Items, func(e items.Child) bool { return e.Abs == "@acme" }); got != tc.want {
				t.Errorf("the folder is listed: %v, want %v", got, tc.want)
			}
		})
	}
}

// TestR_EP_014_EveryReadAsksWhatIsKept holds the package to one lookup: s.items.Live is called by kept.look and s.items.LiveAll by kept.lookAll,
// which ask what is kept from the caller, and by the writes named here, which answer nothing of an item to a caller who may only read. A new read goes through
// keptFrom. Unit tier, the package's own source.
func TestR_EP_014_EveryReadAsksWhatIsKept(t *testing.T) {
	allowed := map[string]string{
		"look":        "the lookup that asks",
		"lookAll":     "the lookup that asks, for many paths",
		"commitSpec":  "a deploy's check of what it overwrites",
		"Deployed":    "the caller's own deploy, just stored",
		"Delete":      "a delete, which needs the right to delete the path",
		"LinkTarget":  "a link's creation in a local repository, which needs the right to deploy and to read the path",
		"sidecarPath": "the upload of a checksum file",
	}
	pkgs, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}
	called := map[string]bool{}
	for _, name := range pkgs {
		if strings.HasSuffix(name, "_test.go") {
			continue
		}
		f, err := parser.ParseFile(token.NewFileSet(), name, nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		for _, d := range f.Decls {
			fn, ok := d.(*ast.FuncDecl)
			if !ok {
				continue
			}
			ast.Inspect(fn, func(n ast.Node) bool {
				if sel, ok := n.(*ast.SelectorExpr); ok && (sel.Sel.Name == "Live" || sel.Sel.Name == "LiveAll") {
					if of, ok := sel.X.(*ast.SelectorExpr); ok && of.Sel.Name == "items" {
						called[fn.Name.Name] = true
						if allowed[fn.Name.Name] == "" {
							t.Errorf("%s: %s reads an item with items.%s; a read asks what is kept from the caller (keptFrom)", name, fn.Name.Name, sel.Sel.Name)
						}
					}
				}
				return true
			})
		}
	}
	for fn := range allowed {
		if !called[fn] {
			t.Errorf("%s no longer calls items.Live or items.LiveAll; take it off the list", fn)
		}
	}
}
