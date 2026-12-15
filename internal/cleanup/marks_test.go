package cleanup

import (
	"slices"
	"testing"

	"github.com/guided-traffic/quader/internal/meta/postgres/q"
)

// TestR_STOR_041_AFileCarriesItsVersionsMarkOnlyWhereTheRemovalTakesIt: an OCI image whose one manifest the tags a and b share; a rule
// marked the tag a. The candidates of a folder's page are the tag items of a and b, the manifest (as if a format linked it to a's version;
// OCI links none) and a generic file's own mark. The removal of a's version takes only its tag item (CleanupVersionPaths, the
// statement the execution removes by), so the tag item of a and the generic file carry their marks, the shared manifest none, the tag b
// none (it has no mark). Unit, milliseconds, no data.
func TestR_STOR_041_AFileCarriesItsVersionsMarkOnlyWhereTheRemovalTakesIt(t *testing.T) {
	const tagA, tagB = 10, 11
	const manifest = "app/_manifests/sha256:ab12"
	cand := []q.CleanupMarksOfItemsRow{
		{ItemID: 1, Path: manifest, ID: "mark-a", VersionID: tagA},
		{ItemID: 2, Path: "app/_tags/a", ID: "mark-a", VersionID: tagA},
		{ItemID: 3, Path: "tools/old.bin", ID: "mark-file"},
	}
	if got := markedVersions(cand); !slices.Equal(got, []int64{tagA}) {
		t.Fatalf("the versions asked: %v", got)
	}
	takes := map[int64][]string{tagA: {"app/_tags/a"}, tagB: {"app/_tags/b"}}
	var got []int64
	for _, r := range deletedWith(cand, takes) {
		got = append(got, r.ItemID)
	}
	if !slices.Equal(got, []int64{2, 3}) {
		t.Fatalf("marked items %v, want the tag item of a and the generic file", got)
	}
	if rows := deletedWith(cand[:1], map[int64][]string{}); len(rows) != 0 {
		t.Fatalf("a version whose removal takes nothing marks %v", rows)
	}
}
