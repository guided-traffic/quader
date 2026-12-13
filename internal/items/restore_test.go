package items

import (
	"reflect"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/meta/postgres/q"
	"github.com/guided-traffic/quader/internal/qname"
)

// R-STOR-023 (Q-STOR-767): a restore and a permanent removal take units, never a part of one: the files of one deletion that belong to
// one package (an image's tag, manifest and layers, which carry no version of their own beside the tag), or one file of no package. A
// named entry selects its unit; a deletion named by its id selects all of them; a deletion's file never joins another deletion's unit.
// Unit tier, microseconds, no data beyond the rows.
func TestR_STOR_023_ARestoreTakesWholeUnits(t *testing.T) {
	s := &Store{units: func(format, path string) DownloadUnit {
		switch {
		case format == "generic":
			return DownloadUnit{Files: true}
		case strings.HasPrefix(path, "v2/app/"):
			return DownloadUnit{Package: "app"}
		case strings.HasPrefix(path, "left-pad/"):
			return DownloadUnit{Package: "left-pad", Version: strings.TrimSuffix(strings.TrimPrefix(path, "left-pad/-/left-pad-"), ".tgz")}
		}
		return DownloadUnit{}
	}}
	oci := RepoRef{ID: 1, Name: qname.Repo{Project: "web", Key: "oci-local"}, Class: "local", Format: "oci"}
	npm := RepoRef{ID: 2, Name: qname.Repo{Project: "web", Key: "npm-local"}, Class: "local", Format: "npm"}
	gen := RepoRef{ID: 3, Name: qname.Repo{Project: "web", Key: "generic-local"}, Class: "local", Format: "generic"}
	repoOf := map[string]RepoRef{"op-oci": oci, "op-npm": npm, "op-npm2": npm, "op-gen": gen}
	files := []q.TrashedFilesOfOperationsRow{
		{ID: 1, Operation: "op-oci", Path: "v2/app/blobs/sha256-aa"},
		{ID: 2, Operation: "op-oci", Path: "v2/app/manifests/sha256-bb"},
		{ID: 3, Operation: "op-oci", Path: "v2/app/tags/1.0", VersionID: 70},
		{ID: 4, Operation: "op-npm", Path: "left-pad/-/left-pad-1.3.0.tgz", VersionID: 71},
		{ID: 5, Operation: "op-npm", Path: "left-pad/-/left-pad-1.4.0.tgz", VersionID: 72},
		{ID: 6, Operation: "op-npm2", Path: "left-pad/-/left-pad-1.5.0.tgz", VersionID: 73},
		{ID: 7, Operation: "op-gen", Path: "releases/a.bin"},
		{ID: 8, Operation: "op-gen", Path: "releases/b.bin"},
		{ID: 9, Operation: "op-gone", Path: "x"},
	}
	keys := func(p TrashPlan) []string {
		var out []string
		for _, u := range p.Units {
			ids := make([]string, len(u.Files))
			for i, f := range u.Files {
				ids[i] = string(rune('0' + f.ID))
			}
			out = append(out, u.Key+"="+strings.Join(ids, ","))
		}
		return out
	}
	for _, c := range []struct {
		name  string
		seeds map[int64]bool
		want  []string
		items int
	}{
		{
			"every deletion whole; a repository being deleted is left out", nil,
			[]string{"op-oci/app=1,2,3", "op-npm/left-pad=4,5", "op-npm2/left-pad=6", "op-gen/releases/a.bin=7", "op-gen/releases/b.bin=8"},
			8,
		},
		{"the tag alone brings its manifest and layers", map[int64]bool{3: true}, []string{"op-oci/app=1,2,3"}, 3},
		{"a version of a deletion brings the deletion's other versions of the package", map[int64]bool{4: true}, []string{"op-npm/left-pad=4,5"}, 2},
		{"a file of no package is a unit of its own", map[int64]bool{8: true}, []string{"op-gen/releases/b.bin=8"}, 1},
		{"nothing named, nothing taken", map[int64]bool{}, nil, 0},
	} {
		t.Run(c.name, func(t *testing.T) {
			plan := s.cutUnits(files, repoOf, c.seeds)
			if got := keys(plan); !reflect.DeepEqual(got, c.want) {
				t.Errorf("units %v, want %v", got, c.want)
			}
			if plan.Items != c.items {
				t.Errorf("items %d, want %d", plan.Items, c.items)
			}
		})
	}
	if u := s.cutUnits(files[:1], repoOf, nil).Units[0]; u.Package != "app" || u.Repo != oci || u.Operation != "op-oci" {
		t.Errorf("the unit names its package, repository and deletion: %+v", u)
	}
}
