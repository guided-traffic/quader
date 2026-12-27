package cleanup

import (
	"os"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/meta/postgres/q"
	"github.com/guided-traffic/quader/internal/repository"
)

// revs builds the recipe revisions of one package: "version#revision@ageDays[/downloadedDaysAgo]", each the unit of its manifest. The
// versions are numbered from 101 in the order they appear, the revisions from 1.
func revs(specs ...string) []Unit {
	var out []Unit
	of := map[string]int64{}
	for i, s := range specs {
		name, rest, _ := strings.Cut(s, "@")
		v, rev, _ := strings.Cut(name, "#")
		if of[v] == 0 {
			of[v] = int64(101 + len(of))
		}
		u := pkg(v + "@" + rest)[0]
		u.VersionID, u.OfVersion, u.ItemID = 0, of[v], int64(i+1)
		u.Path = "zlib/" + v + "/_/_/revisions/" + rev + "/export/conanmanifest.txt"
		u.Revised = u.Created
		out = append(out, u)
	}
	return out
}

func revisionNames(us []Unit) []string {
	out := []string{}
	for _, u := range us {
		out = append(out, u.Version+"#"+strings.Split(u.Path, "/")[5])
	}
	slices.Sort(out)
	return out
}

// TestR_STOR_038_ARuleKeepsAVersionsNewestRevisions: "all but the newest N revisions of each version" selects the older recipe revisions
// of every version by their time, the newest version's too, and never a version's newest; the dates, the patterns and "pre-releases only"
// narrow it; a revision a person kept, a version the format protects and a withheld one stay with their reason. Unit, milliseconds.
func TestR_STOR_038_ARuleKeepsAVersionsNewestRevisions(t *testing.T) {
	w := revs("1.0.0#a@90", "1.0.0#b@60/1", "1.0.0#c@30", "1.1.0#d@20", "1.1.0#e@5", "1.2.0-rc.1#f@9", "1.2.0-rc.1#g@8")
	for _, c := range []struct {
		name string
		spec Spec
		want []string
	}{
		{"the newest one of each version stays", Spec{Conditions: Conditions{KeepNewestRevisions: 1}}, []string{"1.0.0#a", "1.0.0#b", "1.1.0#d", "1.2.0-rc.1#f"}},
		{"the newest two of each version stay", Spec{Conditions: Conditions{KeepNewestRevisions: 2}}, []string{"1.0.0#a"}},
		{"and stored longer ago than 30 days", Spec{Conditions: Conditions{KeepNewestRevisions: 1, OlderThanDays: 30}}, []string{"1.0.0#a", "1.0.0#b"}},
		{"and not downloaded for 30 days", Spec{Conditions: Conditions{KeepNewestRevisions: 1, NotDownloadedForDays: 30}}, []string{"1.0.0#a"}},
		{"and of pre-releases only", Spec{Conditions: Conditions{KeepNewestRevisions: 1, PrereleasesOnly: true}}, []string{"1.2.0-rc.1#f"}},
		{"and of the versions a pattern names", Spec{Conditions: Conditions{KeepNewestRevisions: 1}, Versions: Patterns{Include: []string{"1.1.*"}}}, []string{"1.1.0#d"}},
	} {
		t.Run(c.name, func(t *testing.T) {
			got, held, _ := mustEval(t, c.spec).evaluate(w, nil, nil, nil)
			if !slices.Equal(revisionNames(got), c.want) || len(held) != 0 {
				t.Fatalf("got %v held %v, want %v", revisionNames(got), held, c.want)
			}
		})
	}

	got, held, live := mustEval(t, Spec{Conditions: Conditions{KeepNewestRevisions: 1}}).evaluate(w, map[int64]bool{103: true},
		map[string][]Reason{"1.1.0": {{Kind: "ref", Detail: "main"}}}, map[int64]bool{1: true})
	why := map[string]string{}
	for _, h := range held {
		why[revisionNames([]Unit{h.Unit})[0]] = reasonsText(h.Reasons)
	}
	if !slices.Equal(revisionNames(got), []string{"1.0.0#b"}) || len(live) != 5 ||
		len(why) != 3 || why["1.0.0#a"] != "exception" || why["1.1.0#d"] != "ref main" || why["1.2.0-rc.1#f"] != "withheld" {
		t.Fatalf("selected %v, held %v, %d live", revisionNames(got), why, len(live))
	}
}

// TestR_STOR_037_RevisionsAreKeptOnlyWhereAVersionHasThem: the condition is refused on a format whose versions have no revisions, on the
// files of a generic repository, out of its bounds and beside the conditions that rank versions; on a Conan repository, a remote too, it
// stands alone or beside the dates. Unit, milliseconds, no data.
func TestR_STOR_037_RevisionsAreKeptOnlyWhereAVersionHasThem(t *testing.T) {
	const ptr = "/spec/conditions/keepNewestRevisions="
	for i, c := range []struct {
		repo repository.Repository
		cond Conditions
		want string
	}{
		{repo(repository.Local, "conan"), Conditions{KeepNewestRevisions: 3}, ""},
		{repo(repository.Remote, "conan"), Conditions{KeepNewestRevisions: 3, OlderThanDays: 30, NotDownloadedForDays: 30, PrereleasesOnly: true}, ""},
		{repo(repository.Local, "npm"), Conditions{KeepNewestRevisions: 3}, ptr + "not_for_kind"},
		{repo(repository.Local, "generic"), Conditions{KeepNewestRevisions: 3}, ptr + "not_for_kind"},
		{modulesRepo(), Conditions{KeepNewestRevisions: 3}, ptr + "not_for_kind"},
		{repo(repository.Local, "conan"), Conditions{KeepNewestRevisions: 10001}, ptr + "out_of_range"},
		{repo(repository.Local, "conan"), Conditions{KeepNewestRevisions: 3, KeepNewest: 5}, ptr + "not_for_kind"},
		{repo(repository.Local, "conan"), Conditions{KeepNewestRevisions: 3, NotInCurrentMajor: true}, ptr + "not_for_kind"},
		{repo(repository.Local, "conan"), Conditions{KeepNewestRevisions: 3, OlderPatchOfOlderMinor: true}, ptr + "not_for_kind"},
	} {
		_, err := validate(Input{Key: "old", Lifetime: Once, Spec: Spec{Conditions: c.cond}}, Target{Repo: c.repo}, fakeFormats{}, now, 6*time.Hour)
		if got := fieldCodes(err); (c.want == "") != (err == nil) || !strings.Contains(got, c.want) {
			t.Errorf("case %d, %s %+v: %q, want %q", i, c.repo.Format, c.cond, got, c.want)
		}
	}
}

// TestR_STOR_041_AKeptUnitStaysKeptWhenTheRulesUnitChanges: a revision a person kept keeps its version once the rule selects versions, a
// kept version keeps each of its revisions, and an exception keeps nothing whose id is another unit's by chance. Unit, milliseconds.
func TestR_STOR_041_AKeptUnitStaysKeptWhenTheRulesUnitChanges(t *testing.T) {
	ex := []q.CleanupExceptionsOfUnitsRow{{ItemID: 2, OfVersionID: 101}, {VersionID: 102}}
	of := func(us ...Unit) (out []int64) {
		for id := range keptBy(ex, us) {
			out = append(out, id)
		}
		slices.Sort(out)
		return out
	}
	if got := of(revs("1.0.0#a@9", "1.0.0#b@8", "1.1.0#c@7", "1.1.0#d@6")...); !slices.Equal(got, []int64{2, 3, 4}) {
		t.Errorf("revisions kept: %v, want the kept one and both of the kept version", got)
	}
	if got := of(Unit{VersionID: 101}, Unit{VersionID: 102}, Unit{VersionID: 2}); !slices.Equal(got, []int64{101, 102}) {
		t.Errorf("versions kept: %v, want the kept revision's and the kept one", got)
	}
	if got := of(Unit{ItemID: 2}, Unit{ItemID: 102}); !slices.Equal(got, []int64{2}) {
		t.Errorf("files kept: %v", got)
	}
}

// TestR_STOR_038_TheRuleEditorOffersRevisionsWhereTheServerAcceptsThem: the formats of REVISION_FORMATS in cleanup-model.ts are the ones
// whose rules may keep the newest revisions (hasRevisions), of every format of the web's table. Unit, milliseconds, the one file.
func TestR_STOR_038_TheRuleEditorOffersRevisionsWhereTheServerAcceptsThem(t *testing.T) {
	src, err := os.ReadFile("../../web/src/app/features/cleanup/cleanup-model.ts")
	if err != nil {
		t.Fatal(err)
	}
	line := regexp.MustCompile(`(?m)^const REVISION_FORMATS: readonly string\[\] = \[(.*)\];$`).FindSubmatch(src)
	table := regexp.MustCompile(`(?m)^\s*([a-z]+): \{ versioned: `).FindAllSubmatch(src, -1)
	if line == nil || len(table) == 0 {
		t.Fatal("cleanup-model.ts holds no REVISION_FORMATS or no CAPS in the form this test reads")
	}
	for _, m := range table {
		f := string(m[1])
		if offered := strings.Contains(string(line[1]), "'"+f+"'"); offered != hasRevisions(f) {
			t.Errorf("%s: the editor offers the condition %v, the server accepts it %v", f, offered, hasRevisions(f))
		}
	}
}
