package files

import (
	"cmp"
	"context"
	"errors"
	"slices"

	"github.com/guided-traffic/quader/internal/auth/principal"
	"github.com/guided-traffic/quader/internal/authz"
	"github.com/guided-traffic/quader/internal/bastionmain"
	"github.com/guided-traffic/quader/internal/items"
	"github.com/guided-traffic/quader/internal/qname"
	rc "github.com/guided-traffic/quader/internal/remotecuration"
	"github.com/guided-traffic/quader/internal/repository"
)

// What a repository keeps from a caller who may read it, asked by every road of this package that reads a stored item (a file, its
// checksum, its description, a listing, a search, a deploy by checksum, the hold of a version's content). Three things keep an item:
//
//   - a request's examination stored it in a remote and no allow delivers it (remote-curation.md R-CUR-015, Q-CUR-283),
//   - a global claim covers its package name in a remote, or the routing name of a file of no package (repositories-and-proxy.md
//     R-REPO-023, Q-REPO-739, formats/nuget.md Q-NUGET-266),
//   - the endpoint's rules do not expose what its path names: a digest (endpoints.md R-EP-014, Q-EP-119), a document of many versions, or a
//     package file by the version of its row (Q-EP-78360).
//
// A file whose path does not say its version is asked about with the version its stored row names (PathClass.VersionInRow).
//
// A kept item answers as a path that holds nothing: a read is the 404 of a missing path, a listing and a search leave it out. [kept.look]
// is the one lookup of a read, and [kept.lookAll] the same for many paths; a test holds the package to it (TestR_EP_014_EveryReadAsksWhatIsKept).

// road says what a read does with an item that a global claim keeps.
type road int

const (
	// serves is a read that serves content, answers a client or goes through a virtual repository: the claim keeps the item from everyone.
	serves road = iota
	// shows is a read of the management API on the repository addressed directly: who holds manage on it is shown the item, to find and
	// delete it.
	shows
)

// kept is the question for one request and one repository. It reads what it needs once, at the first item it is asked about; it is not
// safe for concurrent use.
type kept struct {
	s    *Service
	c    Caller
	repo repository.Repository
	// via is the virtual repository the read goes through; nil for a repository addressed directly.
	via  *repository.Repository
	road road

	loaded   bool
	withheld rc.Withheld
	// claims says that a global claim may refuse a name of the repository; claimed that one of its format exists.
	claims, claimed bool
	refused         map[string]bool
	exposure        Exposure
	// rows are the versions read from the stored rows, by path, of files whose path does not say theirs; "" for a row that names none.
	rows   map[string]string
	manage *bool
}

// keptFrom is the question what the repository, read through via or directly, keeps from the caller.
func (s *Service) keptFrom(c Caller, repo repository.Repository, via *repository.Repository, how road) *kept {
	return &kept{s: s, c: c, repo: repo, via: via, road: how}
}

// load reads the three things once.
func (k *kept) load(ctx context.Context) error {
	if k.loaded {
		return nil
	}
	if err := k.loadWithheld(ctx); err != nil {
		return err
	}
	if err := k.loadClaims(ctx); err != nil {
		return err
	}
	k.loadExposure(ctx)
	k.loaded = true
	return nil
}

// loadWithheld reads what the requests' examinations keep: nothing in a repository that is not remote or whose format has no package
// names (no request names anything there, Q-REPO-545), from a system subject (a scanner reads what it scans) and from who may decide the
// repository's requests (manage, R-CUR-005).
func (k *kept) loadWithheld(ctx context.Context) error {
	if k.s.examined == nil || k.repo.Class != repository.Remote || k.c.Subject.Kind == principal.KindSystem {
		return nil
	}
	if e, ok := k.s.catalog.Lookup(k.repo.Format); ok && !e.PackageNames {
		return nil
	}
	if k.manages(ctx) {
		return nil
	}
	all, err := k.s.examined(ctx, []int64{k.repo.NumericID()})
	k.withheld = all[k.repo.NumericID()]
	return err
}

// loadClaims reads whether a global claim may refuse a name of the remote. It refuses every caller, a system subject and an administrator
// included, except who manages the remote on a road that only shows it (Q-REPO-739).
func (k *kept) loadClaims(ctx context.Context) (err error) {
	if k.s.router == nil || k.repo.Class != repository.Remote || k.road == shows && k.via == nil && k.manages(ctx) {
		return nil
	}
	k.claims, k.refused = true, map[string]bool{}
	k.claimed, err = k.s.router.RefusesSome(ctx, k.repo)
	return err
}

// loadExposure reads what the endpoint exposes of the addressed repository. A virtual repository of another format than the member's has
// rules over paths, and the decision point decided the path of every item: no digest is left to ask about.
func (k *kept) loadExposure(ctx context.Context) {
	if k.s.exposure == nil || k.s.formats == nil || k.c.Access == nil || k.via != nil && k.via.Format != k.repo.Format {
		return
	}
	addressed := k.repo.Name
	if k.via != nil {
		addressed = k.via.Name
	}
	k.exposure = k.s.exposure(ctx, k.c.Access.Index(), k.c.Subject.Endpoint, addressed, k.repo.Name)
}

// manages reports whether the caller holds manage on the repository, asked once: a question, which refuses nothing.
func (k *kept) manages(ctx context.Context) bool {
	if k.manage == nil {
		ok := false
		if k.c.Access != nil {
			held, err := k.c.quietly(ctx, authz.Coordinate{Repository: k.repo.Name, Kind: authz.KindWrite}, authz.Manage)
			ok = err == nil && held
		}
		k.manage = &ok
	}
	return *k.manage
}

// some reports whether anything can be kept from the caller in the repository, so that a search decides it hit by hit.
func (k *kept) some(ctx context.Context) (bool, error) {
	err := k.load(ctx)
	return !k.withheld.Empty() || k.claimed || k.exposure.View != nil, err
}

// look is the one lookup of a read: the item at the path, and whether it is kept from the caller, in which case found is false.
func (k *kept) look(ctx context.Context, ref items.RepoRef, path string) (it items.Item, found, hidden bool, err error) {
	it, found, err = k.s.items.Live(ctx, ref, path)
	if err != nil || !found {
		return items.Item{}, false, false, err
	}
	shown := []bool{true}
	if err := k.clear(ctx, []items.Child{{Abs: path, Kind: it.Kind}}, shown); err != nil {
		return items.Item{}, false, false, err
	}
	if !shown[0] {
		// Another caller may be served it: a Bastion must not keep the 404 as the absence of the path (R-BAS-013).
		bastionmain.NoteUnknown(ctx)
		return items.Item{}, false, true, nil
	}
	if k.repo.Delivery() == nil {
		return it, true, false, nil
	}
	one := map[string]items.Item{path: it}
	err = k.rowFacts(ctx, one)
	return one[path], err == nil, false, err
}

// lookAll is look for many paths, the items by their path: one read and one question whatever their number. An item that is kept is not
// among them.
func (k *kept) lookAll(ctx context.Context, ref items.RepoRef, keys []items.LiveKey) (map[string]items.Item, error) {
	found, err := k.s.items.LiveAll(ctx, ref, keys)
	if err != nil || len(found) == 0 {
		return nil, err
	}
	rows := make([]items.Child, 0, len(found))
	for path, it := range found {
		rows = append(rows, items.Child{Abs: path, Kind: it.Kind})
	}
	shown := slices.Repeat([]bool{true}, len(rows))
	if err := k.clear(ctx, rows, shown); err != nil {
		return nil, err
	}
	for i, r := range rows {
		if !shown[i] {
			bastionmain.NoteUnknown(ctx)
			delete(found, r.Abs)
		}
	}
	return found, k.rowFacts(ctx, found)
}

// live is look for a read to which a kept item is a missing one.
func (k *kept) live(ctx context.Context, ref items.RepoRef, path string) (items.Item, bool, error) {
	it, found, _, err := k.look(ctx, ref, path)
	return it, found, err
}

// rowFacts puts the version their rows name into the facts of the items found at their paths whose path does not say it, for a repository
// with delivery rules, which decide each by it when it is served (Formats.DeliverySubject).
func (k *kept) rowFacts(ctx context.Context, found map[string]items.Item) error {
	if k.repo.Delivery() == nil {
		return nil
	}
	rows := make([]items.Child, 0, len(found))
	for path, it := range found {
		rows = append(rows, items.Child{Abs: path, Kind: it.Kind})
	}
	if err := k.readRows(ctx, rows, nil); err != nil {
		return err
	}
	for path, it := range found {
		if v := k.rows[path]; v != "" {
			it.Facts.RowVersion = v
			found[path] = it
		}
	}
	return nil
}

// readRows reads the versions the rows of the files name whose path does not say theirs, in one read and each once. shown leaves out a row
// that is not shown; nil leaves out none.
func (k *kept) readRows(ctx context.Context, rows []items.Child, shown []bool) error {
	var paths []string
	for i, r := range rows {
		if shown != nil && !shown[i] || r.Abs == "" || r.Kind == items.KindFolder {
			continue
		}
		if _, read := k.rows[r.Abs]; !read && k.s.classify(k.repo, r.Abs, false).VersionInRow {
			paths = append(paths, r.Abs)
		}
	}
	if len(paths) == 0 {
		return nil
	}
	got, err := k.s.items.RowVersions(ctx, items.RepoOf(k.repo), paths)
	if err != nil {
		return err
	}
	if k.rows == nil {
		k.rows = map[string]string{}
	}
	for _, p := range paths {
		k.rows[p] = got[p]
	}
	return nil
}

// clear clears in shown the rows that are kept from the caller. A row that is not shown already is not asked about.
func (k *kept) clear(ctx context.Context, rows []items.Child, shown []bool) error {
	if !slices.Contains(shown, true) {
		return nil
	}
	if err := k.load(ctx); err != nil {
		return err
	}
	if !k.withheld.Empty() || k.exposure.View != nil {
		if err := k.readRows(ctx, rows, shown); err != nil {
			return err
		}
	}
	var files []string
	var at []int
	for i, r := range rows {
		if !shown[i] || r.Abs == "" {
			continue
		}
		hidden, err := k.named(ctx, r.Abs, r.Kind == items.KindFolder)
		if err != nil {
			return err
		}
		shown[i] = !hidden
		if !hidden && r.Kind != items.KindFolder && k.exposure.View != nil {
			files, at = append(files, r.Abs), append(at, i)
		}
	}
	if len(files) == 0 {
		return nil
	}
	x := k.exposure
	x.RowVersions = k.rows
	unexposed, err := k.s.formats.Unexposed(ctx, k.repo, x, files)
	if err != nil {
		return err
	}
	for j, i := range at {
		shown[i] = unexposed == nil || j < len(unexposed) && !unexposed[j]
	}
	return nil
}

// named reports whether an examination or a claim keeps the entry at the path: a file of a withheld version, one that names no version and
// that no delivered version holds (a document of the package: of a package withheld whole), an entry of a refused name, a folder its format places in a package withheld whole, and a folder of no
// package that holds nothing but such files.
func (k *kept) named(ctx context.Context, path string, folder bool) (bool, error) {
	if k.withheld.Empty() && !k.claims {
		return false, nil
	}
	pc := k.s.classify(k.repo, path, folder)
	if pc.Package == "" {
		if pc.RoutingName != "" {
			if refused, err := k.refuses(ctx, pc.RoutingName); err != nil || refused {
				return refused, err
			}
		}
		if !folder {
			return false, nil
		}
		if !k.claimed {
			if above, err := k.withheld.Above(ctx, path); err != nil || !above {
				return false, err
			}
		}
		return k.emptied(ctx, path)
	}
	if !folder {
		if held, err := k.withheld.Content(ctx, path); err != nil || held {
			return held, err
		}
		if pc.VersionInRow {
			if pc.Version = k.rows[path]; pc.Version == "" {
				return k.unversioned(ctx, pc.Package)
			}
		}
		return k.version(ctx, pc.Package, pc.Version)
	}
	if refused, err := k.refuses(ctx, pc.Package); err != nil || refused || k.withheld.Empty() {
		return refused, err
	}
	name, _ := k.repo.Delivery().Fold(pc.Package, pc.Version)
	return k.withheld.Package(name), nil
}

// unversioned reports whether an examination or a claim keeps a file of one version of the package that neither its path nor its row names:
// the examination, when it keeps any version of the package.
func (k *kept) unversioned(ctx context.Context, pkg string) (bool, error) {
	kept, err := k.version(ctx, pkg, "")
	if err != nil || kept || k.withheld.Empty() {
		return kept, err
	}
	name, _ := k.repo.Delivery().Fold(pkg, "")
	return len(k.withheld.Versions(name)) > 0, nil
}

// version reports whether an examination or a claim keeps the version of the package.
func (k *kept) version(ctx context.Context, pkg, version string) (bool, error) {
	if err := k.load(ctx); err != nil {
		return false, err
	}
	if refused, err := k.refuses(ctx, pkg); err != nil || refused || k.withheld.Empty() {
		return refused, err
	}
	return k.withheld.Version(k.repo.Delivery().Fold(pkg, version)), nil
}

// refuses reports whether a global claim keeps the package name from the remote, asked once per name.
func (k *kept) refuses(ctx context.Context, name string) (bool, error) {
	if !k.claims {
		return false, nil
	}
	if refused, asked := k.refused[name]; asked {
		return refused, nil
	}
	refused, err := k.s.router.RemoteRefused(ctx, k.repo, name, k.via)
	if err != nil {
		return false, err
	}
	k.refused[name] = refused
	return refused, nil
}

// ClaimKeeps answers of a stored file of the remote whether a global claim keeps it from who may not see it there to delete it, by the
// package its row names, else the package or the routing name its format gives the path: the question of keptFrom, for a list that shows
// files beside this package's roads (Q-MAL-26850). via is the virtual repository the read goes through, nil for the remote itself; who
// manages the remote is the caller's own question. A name is asked once per answer returned, which is not safe for concurrent use.
func (s *Service) ClaimKeeps(remote repository.Repository, via *repository.Repository) func(ctx context.Context, pkg, path string) (bool, error) {
	k := s.keptFrom(Caller{}, remote, via, serves)
	k.claims, k.refused = s.router != nil && remote.Class == repository.Remote, map[string]bool{}
	return func(ctx context.Context, pkg, path string) (bool, error) {
		if pkg == "" && k.claims {
			pc := s.classify(remote, path, false)
			pkg = cmp.Or(pc.Package, pc.RoutingName)
		}
		if pkg == "" {
			return false, nil
		}
		return k.refuses(ctx, pkg)
	}
}

// KeptByClaim reports of one file that [Service.ItemInfo] described, whether a global claim keeps it from every client of the addressed
// repository: of a stored file of a remote addressed directly, and only to who manages the remote, the one caller the file is shown to
// there (Q-REPO-739). The question is the one of the road that serves, so the answer is what a download finds.
func (s *Service) KeptByClaim(ctx context.Context, c Caller, repoKey qname.Repo, path string) (bool, error) {
	repo, err := s.repos.ByName(ctx, repoKey)
	if err != nil || repo.Class != repository.Remote {
		return false, err
	}
	k := s.keptFrom(c, repo, nil, serves)
	if !k.manages(ctx) {
		return false, nil
	}
	if err := k.loadClaims(ctx); err != nil || !k.claimed {
		return false, err
	}
	pc := s.classify(repo, path, false)
	name := cmp.Or(pc.Package, pc.RoutingName)
	if name == "" {
		return false, nil
	}
	return k.refuses(ctx, name)
}

// folderProbe is the most files a folder of no package is read for one that is shown. A folder whose first folderProbe files are all kept
// is hidden, whatever lies beyond them: showing it would say that something is kept there. probeStep is the page of the first read.
const (
	folderProbe = 200
	probeStep   = 15
)

// errProbed ends the listing of a probe that has its answer.
var errProbed = errors.New("files: the probe of a folder has its answer")

// emptied reports whether what the folder holds is kept from the caller: it holds files, and none of those read is shown. The listing
// stops at the first file that is shown.
func (k *kept) emptied(ctx context.Context, path string) (bool, error) {
	read, seen := 0, false
	_, err := k.s.items.Children(ctx, items.RepoOf(k.repo), items.ChildrenQuery{Path: path, Recursive: true, Limit: probeStep},
		func(ctx context.Context, rows []items.Child) ([]bool, error) {
			none := make([]bool, len(rows))
			rows = rows[:min(len(rows), folderProbe-read)]
			read += len(rows)
			shown := slices.Repeat([]bool{true}, len(rows))
			if err := k.clear(ctx, rows, shown); err != nil {
				return nil, err
			}
			if seen = slices.Contains(shown, true); seen || read >= folderProbe {
				return nil, errProbed
			}
			return none, nil
		})
	if err != nil && !errors.Is(err, errProbed) {
		return false, err
	}
	return read > 0 && !seen, nil
}
