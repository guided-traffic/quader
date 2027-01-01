package items

import (
	"reflect"
	"strconv"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/meta/postgres/q"
	"github.com/guided-traffic/quader/internal/qname"
	"github.com/guided-traffic/quader/internal/repository"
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
		{ID: 4, Operation: "op-npm", Path: "left-pad/-/left-pad-1.3.0.tgz", VersionID: 71, Package: "left-pad"},
		{ID: 5, Operation: "op-npm", Path: "left-pad/-/left-pad-1.4.0.tgz", VersionID: 72},
		{ID: 6, Operation: "op-npm2", Path: "left-pad/-/left-pad-1.5.0.tgz", VersionID: 73},
		{ID: 7, Operation: "op-gen", Path: "releases/a.bin", VersionID: 74, Package: "acme/null"},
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
	// R-REPO-023: a unit of one file stays one and brings back the package of its version.
	if us := s.cutUnits(files[6:8], repoOf, nil).Units; us[0].Package != "" || us[0].Name() != "acme/null" || us[1].Name() != "" {
		t.Errorf("the files' units bring back %q and %q, want the version's package and none: %+v", us[0].Name(), us[1].Name(), us)
	}
}

// R-STOR-023: a unit claims its name for whose versions come back. One whose own version stays in the trash can, since its number was
// published again, brings what is left, an upstream's; a unit without a claim stays without. Unit tier, microseconds, no data.
func TestR_STOR_023_AUnitClaimsForTheVersionsThatComeBack(t *testing.T) {
	own, fetched := TrashFile{ID: 1, Version: 71, OwnVersion: true}, TrashFile{ID: 2, Version: 72}
	spec := RestoreSpec{Claims: map[string]RestoreClaim{"op/ui": {Package: "ui", Origin: repository.OwnName}}}
	for _, c := range []struct {
		name  string
		files []TrashFile
		want  repository.NameOrigin
	}{
		{"both versions", []TrashFile{own, fetched}, repository.OwnName},
		{"the upstream's alone", []TrashFile{fetched}, repository.FetchedName},
	} {
		got := spec.claimOf(TrashUnit{Key: "op/ui", Package: "ui", Files: c.files})
		if got == nil || got.Package != "ui" || got.Origin != c.want {
			t.Errorf("%s: %+v, want the claim of ui with the origin %d", c.name, got, c.want)
		}
	}
	if got := spec.claimOf(TrashUnit{Key: "op/held", Package: "held", Files: []TrashFile{own}}); got != nil {
		t.Errorf("a unit without a claim makes %+v", got)
	}
}

// TestR_REPO_048_ARestoreSaysOnceWhatStandsInFrontOfARemote: a restore's answer says where its packages stand in front of a remote
// repository's, what reads alike for several packages and several batches of a job once, and at most MaxRestoredInFront of them
// (Q-REPO-219780). Unit tier, microseconds, no data.
func TestR_REPO_048_ARestoreSaysOnceWhatStandsInFrontOfARemote(t *testing.T) {
	front := func(virtual string, claimed bool) repository.InFront {
		return repository.InFront{Repository: "web/npm-local", Claimed: claimed, Pairs: []repository.InFrontPair{{Virtual: virtual, Remote: "web/npmjs"}}}
	}
	res := RestoreResult{}
	res.Add(RestoreResult{Restored: 2, InFront: []repository.InFront{front("web/npm-all", false)}})
	res.Add(RestoreResult{Restored: 1, InFront: []repository.InFront{front("web/npm-all", false), front("web/npm-all", true)}})
	if len(res.InFront) != 2 || res.InFront[0].Claimed || !res.InFront[1].Claimed || res.Restored != 3 {
		t.Errorf("the restore says %+v", res)
	}
	for i := range MaxRestoredInFront + 1 {
		res.Add(RestoreResult{InFront: []repository.InFront{front("web/npm-"+strconv.Itoa(i), false)}})
	}
	if len(res.InFront) != MaxRestoredInFront {
		t.Errorf("the restore says %d, want %d", len(res.InFront), MaxRestoredInFront)
	}
}
