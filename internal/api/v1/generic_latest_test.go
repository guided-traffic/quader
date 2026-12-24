package v1

import (
	"context"
	"fmt"
	"path"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/api/v1/gen"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/files"
	"github.com/guided-traffic/quader/internal/formats/generic"
	"github.com/guided-traffic/quader/internal/items"
	"github.com/guided-traffic/quader/internal/qname"
	"github.com/guided-traffic/quader/internal/repository"
)

// TestR_GENERIC_012_TheLookupTriesReleasesBeforePreReleasesHighestFirst: the lookup tries a module's version folders in Maven Resolver's
// order, every release from the highest down before any pre-release, and leaves out a folder that is no version; only a local repository
// whose module layout names one has a layout. Unit, microseconds, strings.
func TestR_GENERIC_012_TheLookupTriesReleasesBeforePreReleasesHighestFirst(t *testing.T) {
	ml := generic.Format{}.ModuleLayout([]byte(`{"generic":{"moduleLayout":"maven"}}`))
	got := latestCandidates([]string{"1.9", "2.0-SNAPSHOT", "1.10", "2.0-rc1", "not a version", "1.10.1-beta"}, ml)
	if want := []string{"1.10", "1.9", "2.0-SNAPSHOT", "2.0-rc1", "1.10.1-beta"}; !slices.Equal(got, want) {
		t.Fatalf("candidates %v, want %v", got, want)
	}
	local := repository.Repository{Format: "generic", Class: repository.Local, Config: []byte(`{"generic":{"moduleLayout":"maven"}}`)}
	if moduleLayoutOf(local) == nil {
		t.Fatal("a generic local repository in the Maven 2 layout has no layout")
	}
	for name, r := range map[string]repository.Repository{
		"none":   {Format: "generic", Class: repository.Local, Config: []byte(`{"generic":{"moduleLayout":"none"}}`)},
		"remote": {Format: "generic", Class: repository.Remote, Config: local.Config},
		"npm":    {Format: "npm", Class: repository.Local, Config: local.Config},
	} {
		if moduleLayoutOf(r) != nil {
			t.Errorf("%s has a layout", name)
		}
	}
}

// folderTree is a files service over folders in memory, the names of each folder's entries by its path, which counts its listings.
type folderTree struct {
	entries  map[string][]string
	listings int
}

func (f *folderTree) Children(_ context.Context, _ files.Caller, _ qname.Repo, q files.ChildrenQuery) (items.ChildrenPage, error) {
	f.listings++
	names, ok := f.entries[q.Path]
	if !ok {
		return items.ChildrenPage{}, errs.E(errs.NotFound, errs.CodeNotFound, "no folder")
	}
	from, _ := strconv.Atoi(q.After)
	to := min(from+q.Limit, len(names))
	var page items.ChildrenPage
	for _, n := range names[from:to] {
		page.Items = append(page.Items, items.Child{Path: n, Abs: path.Join(q.Path, n)})
	}
	if to < len(names) {
		page.Next = strconv.Itoa(to)
	}
	return page, nil
}

// TestR_GENERIC_012_ALookupMakesAtMostAHundredListings: the pages of the module's version folders and of the folders the lookup tries
// share one budget; a lookup that spends it answers 404 and says so, and the plain case costs what it did. Unit, milliseconds, names
// in memory.
func TestR_GENERIC_012_ALookupMakesAtMostAHundredListings(t *testing.T) {
	const folder = "org/acme/app"
	// tree is a module of n version folders, 1.0 to 1.<n-1>, each with one file that is not the module's; held are the versions with one.
	tree := func(n int, held ...string) *folderTree {
		f := &folderTree{entries: map[string][]string{}}
		for i := range n {
			v := fmt.Sprintf("1.%d", i)
			f.entries[folder] = append(f.entries[folder], v)
			f.entries[path.Join(folder, v)] = []string{"notes.txt"}
		}
		for _, v := range held {
			f.entries[path.Join(folder, v)] = []string{"app-" + v + ".jar"}
		}
		return f
	}
	crowded := tree(2, "1.0")
	crowded.entries[folder+"/1.1"] = make([]string, 98*listPage)
	for i := range crowded.entries[folder+"/1.1"] {
		crowded.entries[folder+"/1.1"][i] = "f" + strconv.Itoa(i)
	}
	const spent = "within the 100 listings"
	for _, c := range []struct {
		name     string
		tree     *folderTree
		version  string // "" is a 404
		listings int
		says     string
	}{
		{"the newest folder holds the file", tree(3, "1.2"), "1.2", 2, ""},
		{"the second newest folder holds the file", tree(3, "1.1"), "1.1", 3, ""},
		{"no folder holds a file", tree(3), "", 4, "No version of org.acme:app is stored in web/tree."},
		{"the last listing finds the file", tree(200, "1.101"), "1.101", 100, ""},
		{"the last listing ends the search", tree(99), "", 100, "is stored in"},
		{"5,000 folders without a file", tree(5000, "1.0"), "", 100, spent},
		{"150 pages of version folders", tree(150*listPage, "1.149999"), "", 100, spent},
		{"the pages of a tried folder count", crowded, "1.0", 100, ""},
	} {
		t.Run(c.name, func(t *testing.T) {
			ml := generic.Format{}.ModuleLayout([]byte(`{"generic":{"moduleLayout":"maven"}}`))
			l := lister{svc: c.tree, repo: qname.Repo{Project: "web", Key: "tree"}}
			got, err := l.latest(t.Context(), folder, "org.acme:app", ml)
			if c.tree.listings != c.listings {
				t.Errorf("%d listings, want %d", c.tree.listings, c.listings)
			}
			if c.version == "" {
				if errs.KindOf(err) != errs.NotFound || !strings.Contains(err.Error(), c.says) {
					t.Fatalf("got %+v, %v; want a 404 that says %q", got, err, c.says)
				}
				return
			}
			if want := (gen.GenericLatestVersion{Module: "org.acme:app", Version: c.version, Folder: folder + "/" + c.version}); err != nil || got != want {
				t.Fatalf("got %+v, %v; want %+v", got, err, want)
			}
		})
	}
}
