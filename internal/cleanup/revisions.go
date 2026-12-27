package cleanup

import (
	"cmp"
	"context"
	"slices"
	"time"

	"github.com/guided-traffic/quader/internal/meta/postgres/q"
)

// The revisions of a Conan version (storage.md R-STOR-038 and R-STOR-039, formats/conan.md R-CONAN-027, Q-CONAN-10510): every export of a
// changed recipe adds a recipe revision, with its binaries, to the version it names. A rule with "keep the newest N revisions"
// ([Conditions.KeepNewestRevisions]) has the recipe revision as its unit:
//
//	unit        the item of the revision's manifest, which every revision a repository holds has; marks and exceptions name it
//	order       per version, by the revision's time, as Conan's "latest" is; the newest N are not matched
//	removal     every file of the revision and of its binaries, one deletion of the trash can
//
// Every other condition decides on the revision's own dates or on its version (pre-release, patterns).

// hasRevisions reports whether a version of the format is a series of revisions a rule can keep the newest of.
func hasRevisions(format string) bool { return format == "conan" }

// revisionManifest is the file that makes a revision held (formats/conan.md R-CONAN-014).
const revisionManifest = "conanmanifest.txt"

// matchedRevisions is what the rule's conditions and patterns select of the revisions of a package's versions before any protection: the
// versions in the format's order, each one's revisions newest first, without the newest N of each.
func (e eval) matchedRevisions(units []Unit) []Unit {
	var versions []int64
	byVersion := map[int64][]Unit{}
	for _, u := range order(units) {
		if byVersion[u.OfVersion] == nil {
			versions = append(versions, u.OfVersion)
		}
		byVersion[u.OfVersion] = append(byVersion[u.OfVersion], u)
	}
	var out []Unit
	for _, v := range versions {
		revs := byVersion[v]
		// Two of one time are told apart by the revision, the one part of their paths that differs, as the format does.
		slices.SortFunc(revs, func(a, b Unit) int { return cmp.Or(b.Revised.Compare(a.Revised), cmp.Compare(b.Path, a.Path)) })
		for _, u := range revs[min(e.cond.KeepNewestRevisions, len(revs)):] {
			if e.dateConditions(u, false) {
				out = append(out, u)
			}
		}
	}
	return out
}

// revisionUnits reads the recipe revisions packages hold, by package.
func revisionUnits(ctx context.Context, qs *q.Queries, pkgs []int64) (map[int64][]Unit, error) {
	rows, err := qs.CleanupRevisionUnits(ctx, q.CleanupRevisionUnitsParams{PackageIds: pkgs, Manifest: revisionManifest})
	if err != nil {
		return nil, err
	}
	out := map[int64][]Unit{}
	for _, r := range rows {
		u := Unit{
			ItemID: r.ItemID, OfVersion: r.VersionID, PackageID: r.PackageID, Package: r.Name, Version: r.Version, Path: r.Path,
			SortKey: r.SortKey, Prerelease: r.Prerelease, Created: time.UnixMicro(r.CreatedUs).UTC(), Revised: time.UnixMicro(r.RevisedUs).UTC(),
			Size: r.Size,
		}
		if r.LastDownloadUs != 0 {
			u.LastDownload = time.UnixMicro(r.LastDownloadUs).UTC()
		}
		out[r.PackageID] = append(out[r.PackageID], u)
	}
	return out, nil
}

// revisionItems are the units' items that are revisions.
func revisionItems(us []Unit) []int64 {
	var out []int64
	for _, u := range us {
		if u.OfVersion != 0 {
			out = append(out, u.ItemID)
		}
	}
	return out
}

// keptBy is which units a rule's exceptions keep, by unit id. A person who kept a whole version keeps its revisions, and one who kept a
// revision keeps its version from the rule once it selects versions: the exception stays when the rule's unit changes (R-STOR-041).
func keptBy(ex []q.CleanupExceptionsOfUnitsRow, us []Unit) map[int64]bool {
	versions, items, ofItem := map[int64]bool{}, map[int64]bool{}, map[int64]bool{}
	for _, e := range ex {
		if e.ItemID != 0 {
			items[e.ItemID], ofItem[e.OfVersionID] = true, true
		} else {
			versions[e.VersionID] = true
		}
	}
	kept := map[int64]bool{}
	for _, u := range us {
		if u.ItemID != 0 && (items[u.ItemID] || versions[u.OfVersion]) || u.VersionID != 0 && (versions[u.VersionID] || ofItem[u.VersionID]) {
			kept[u.id()] = true
		}
	}
	return kept
}

// versionsOf are the versions revisions are of, each once.
func versionsOf(us []Unit) []int64 {
	var out []int64
	for _, u := range us {
		if u.OfVersion != 0 {
			out = append(out, u.OfVersion)
		}
	}
	slices.Sort(out)
	return slices.Compact(out)
}
