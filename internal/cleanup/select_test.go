package cleanup

import (
	"context"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/repository"
)

var now = time.Date(2026, 12, 5, 12, 0, 0, 0, time.UTC)

// semverLines is a stand-in for a format's release lines (W82-B fills the real ones): "a.b.c[-pre]", a variant after "~".
type semverLines struct{}

func (semverLines) Lines() (bool, string) { return true, "" }
func (semverLines) VersionLine(v string) (major, minor, patch, line string, ok bool) {
	base, variant, _ := strings.Cut(v, "~")
	base, _, _ = strings.Cut(base, "-")
	parts := strings.Split(base, ".")
	if len(parts) != 3 {
		return "", "", "", "", false
	}
	return parts[0], parts[1], parts[2], variant, true
}

func (semverLines) Protected(context.Context, repository.Repository, []string) (map[string]map[string][]Reason, error) {
	return nil, nil
}
func (semverLines) Withheld(context.Context, string) (map[int64]bool, error) { return nil, nil }
func (semverLines) Modules(repository.Repository) Modules                    { return nil }

// pathModules is a stand-in for a layout of modules (formats.ModuleLayout): "<module>/<version>/<file>", the version as semverLines
// reads it; any other path is outside the layout.
type pathModules struct{}

func (pathModules) Module(p string) (string, string, bool) {
	parts := strings.Split(p, "/")
	if len(parts) != 3 || key(parts[1])[0] != 0x01 {
		return "", "", false
	}
	return parts[0], parts[1], true
}

func (pathModules) Version(v string) ([]byte, bool, bool) {
	k := key(v)
	return k, strings.Contains(v, "-"), k[0] == 0x01
}

func (pathModules) VersionLine(v string) (major, minor, patch, line string, ok bool) {
	return semverLines{}.VersionLine(v)
}

// key is a sort key in the order of the numbers of "a.b.c", a pre-release below its release; "" is no version.
func key(v string) []byte {
	base, variant, _ := strings.Cut(v, "~")
	base, pre, isPre := strings.Cut(base, "-")
	parts := strings.Split(base, ".")
	if len(parts) != 3 {
		return []byte{0x00}
	}
	k := []byte{0x01}
	for _, p := range parts {
		n, _ := strconv.Atoi(p)
		k = append(k, []byte(fmt.Sprintf("%06d", n))...)
	}
	if isPre {
		k = append(k, '0')
		k = append(k, pre...)
	} else {
		k = append(k, '1')
	}
	return append(k, variant...)
}

// pkg builds the versions of one package: "version@ageDays[/downloadedDaysAgo]".
func pkg(specs ...string) []Unit {
	var out []Unit
	for i, s := range specs {
		v, rest, _ := strings.Cut(s, "@")
		age, dl, hasDL := strings.Cut(rest, "/")
		a, _ := strconv.Atoi(age)
		u := Unit{
			VersionID: int64(i + 1), PackageID: 1, Package: "@acme/w", Version: v, SortKey: key(v), Prerelease: strings.Contains(strings.Split(v, "~")[0], "-"),
			Created: now.Add(-time.Duration(a) * 24 * time.Hour),
		}
		if hasDL {
			d, _ := strconv.Atoi(dl)
			u.LastDownload = now.Add(-time.Duration(d) * 24 * time.Hour)
		}
		out = append(out, u)
	}
	return out
}

// sel is the selection of an evaluation, without what it held.
func sel[T any](us []Unit, _ T) []Unit { return us }

func versions(us []Unit) []string {
	out := []string{}
	for _, u := range us {
		out = append(out, u.Version)
	}
	slices.Sort(out)
	return out
}

func mustEval(t *testing.T, s Spec) eval {
	t.Helper()
	e, err := newEval(s, semverLines{}, now)
	if err != nil {
		t.Fatal(err)
	}
	return e
}

// TestR_STOR_038_TheConditionsCombineWithAndAndTheLatestStays: each condition alone, their AND, and the protections that hold whatever a
// rule says: the latest release, the newest N, a version the format protects and one a person kept. Unit, milliseconds, no data.
func TestR_STOR_038_TheConditionsCombineWithAndAndTheLatestStays(t *testing.T) {
	// The fixture of R-STOR-038's acceptance case: 1.0.0 to 1.5.0 created 200 to 10 days ago, 1.1.0 downloaded yesterday.
	w := pkg("1.0.0@200", "1.1.0@170/1", "1.2.0@130", "1.3.0@90", "1.4.0@50", "1.5.0@10")
	for _, c := range []struct {
		name      string
		cond      Conditions
		protected map[string][]Reason
		kept      map[int64]bool
		want      []string
	}{
		{
			"the acceptance case: older than 60, not downloaded for 60, keep the newest 2",
			Conditions{OlderThanDays: 60, NotDownloadedForDays: 60, KeepNewest: 2},
			nil, nil,
			[]string{"1.0.0", "1.2.0", "1.3.0"},
		},
		{"older than 100 days", Conditions{OlderThanDays: 100}, nil, nil, []string{"1.0.0", "1.1.0", "1.2.0"}},
		{
			"not downloaded for 100 days counts the creation of what was never downloaded",
			Conditions{NotDownloadedForDays: 100},
			nil, nil,
			[]string{"1.0.0", "1.2.0"},
		},
		{"keep the newest 4 alone selects the rest", Conditions{KeepNewest: 4}, nil, nil, []string{"1.0.0", "1.1.0"}},
		{
			"the latest stays even when every condition selects it",
			Conditions{OlderThanDays: 1},
			nil, nil,
			[]string{"1.0.0", "1.1.0", "1.2.0", "1.3.0", "1.4.0"},
		},
		{
			"a version the format protects stays",
			Conditions{OlderThanDays: 1},
			map[string][]Reason{"1.2.0": {{Kind: "dist-tag", Detail: "next"}}},
			nil,
			[]string{"1.0.0", "1.1.0", "1.3.0", "1.4.0"},
		},
		{"a version a person kept stays", Conditions{OlderThanDays: 1}, nil, map[int64]bool{1: true}, []string{"1.1.0", "1.2.0", "1.3.0", "1.4.0"}},
	} {
		t.Run(c.name, func(t *testing.T) {
			got := versions(sel(mustEval(t, Spec{Conditions: c.cond}).Package(w, c.protected, c.kept)))
			if !slices.Equal(got, c.want) {
				t.Fatalf("got %v, want %v", got, c.want)
			}
		})
	}
}

// TestR_STOR_038_ReleaseLinesAndPrereleases: "not in the current major", "older patch of an older minor" per line (a variant is a line of
// its own), pre-releases only, the latest release is the reference even when a newer pre-release exists, and a version in no line is
// never selected by a condition of lines. Unit, milliseconds, no data.
func TestR_STOR_038_ReleaseLinesAndPrereleases(t *testing.T) {
	v := pkg("1.0.0@9", "1.0.1@9", "1.1.0@9", "1.1.1@9", "1.1.2@9", "2.0.0@9", "2.0.1@9", "2.1.0@9", "2.1.1@9", "3.0.0-rc.1@1",
		"1.2.0~alpine@9", "1.2.1~alpine@9", "1.3.0~alpine@9", "latest@1")
	for _, c := range []struct {
		name string
		cond Conditions
		want []string
	}{
		{
			"not in the current major: below 2 for the line without variant, below 1 for alpine (nothing)",
			Conditions{NotInCurrentMajor: true},
			[]string{"1.0.0", "1.0.1", "1.1.0", "1.1.1", "1.1.2"},
		},
		{
			"older patch of an older minor: every minor below 2.1 keeps its highest; alpine below 1.3 keeps 1.2.1",
			Conditions{OlderPatchOfOlderMinor: true},
			[]string{"1.0.0", "1.1.0", "1.1.1", "1.2.0~alpine", "2.0.0"},
		},
		{"both", Conditions{NotInCurrentMajor: true, OlderPatchOfOlderMinor: true}, []string{"1.0.0", "1.1.0", "1.1.1"}},
		{"pre-releases only: the release candidate is not the latest (2.1.1 is) and goes", Conditions{PrereleasesOnly: true}, []string{"3.0.0-rc.1"}},
	} {
		t.Run(c.name, func(t *testing.T) {
			got := versions(sel(mustEval(t, Spec{Conditions: c.cond}).Package(v, nil, nil)))
			want := append([]string(nil), c.want...)
			slices.Sort(want)
			if !slices.Equal(got, want) {
				t.Fatalf("got %v, want %v", got, want)
			}
		})
	}
	t.Run("a format without release lines selects nothing by them", func(t *testing.T) {
		e, err := newEval(Spec{Conditions: Conditions{NotInCurrentMajor: true}}, NoFormat{}, now)
		if err != nil {
			t.Fatal(err)
		}
		if got, held := e.Package(v, nil, nil); len(got)+len(held) != 0 {
			t.Fatalf("%v", versions(got))
		}
	})
}

// TestR_STOR_038_PatternsAndOrder: package and version patterns with exclusions; tags that are no versions rank after every version,
// newest first by their time, and only the latest of them stays when the package has no version at all. Unit, milliseconds, no data.
func TestR_STOR_038_PatternsAndOrder(t *testing.T) {
	v := pkg("1.0.0-ci.1@30", "1.0.0-ci.2@20", "1.0.0@20", "1.1.0@5")
	e := mustEval(t, Spec{Conditions: Conditions{OlderThanDays: 10}, Versions: Patterns{Include: []string{"*-ci.*"}, Exclude: []string{"1.0.0-ci.2"}}})
	if got := versions(sel(e.Package(v, nil, nil))); !slices.Equal(got, []string{"1.0.0-ci.1"}) {
		t.Fatalf("versions: %v", got)
	}
	e = mustEval(t, Spec{Conditions: Conditions{OlderThanDays: 10}, Packages: Patterns{Exclude: []string{"@acme/*"}}})
	if got, held := e.Package(v, nil, nil); len(got)+len(held) != 0 {
		t.Fatalf("an excluded package: %v", versions(got))
	}
	tags := pkg("main@30", "dev@10", "sha-1@20")
	got := versions(sel(mustEval(t, Spec{Conditions: Conditions{KeepNewest: 1}}).Package(tags, nil, nil)))
	if !slices.Equal(got, []string{"main", "sha-1"}) {
		t.Fatalf("tags that are no versions: %v (dev is the newest and stays)", got)
	}
	ordered := order(append(pkg("main@1"), pkg("0.0.1@100")...))
	if ordered[0].Version != "0.0.1" {
		t.Fatalf("a version ranks before a string that is none: %v", versions(ordered))
	}
}

// TestR_STOR_039_FilesAreTheirOwnUnits: a format without versions is selected file by file by age, downloads and path patterns; a kept
// file stays. Unit, milliseconds, no data.
func TestR_STOR_039_FilesAreTheirOwnUnits(t *testing.T) {
	files := []Unit{
		{ItemID: 1, Path: "builds/1/app.tar", Created: now.Add(-40 * 24 * time.Hour)},
		{ItemID: 2, Path: "builds/2/app.tar", Created: now.Add(-40 * 24 * time.Hour), LastDownload: now.Add(-24 * time.Hour)},
		{ItemID: 3, Path: "releases/1/app.tar", Created: now.Add(-40 * 24 * time.Hour)},
		{ItemID: 4, Path: "builds/4/app.tar", Created: now.Add(-40 * 24 * time.Hour)},
	}
	e := mustEval(t, Spec{Conditions: Conditions{NotDownloadedForDays: 30}, Paths: Patterns{Include: []string{"builds/**"}}})
	got, held := e.Files(files, map[int64]bool{4: true})
	if len(got) != 1 || got[0].ItemID != 1 {
		t.Fatalf("%v", got)
	}
	if len(held) != 1 || held[0].ItemID != 4 || !slices.Equal(held[0].Reasons, []Reason{{Kind: ReasonException}}) {
		t.Fatalf("the kept file is held for its exception: %+v", held)
	}
}

// TestR_STOR_041_AnExecutionDeletesOnlyWhatIsStillMarkedAndSelected: an execution takes the marks that are due and the rule still
// selects; a due mark the rule no longer selects (downloaded since) is unmatched, a mark not due yet waits. Unit, milliseconds, no data.
func TestR_STOR_041_AnExecutionDeletesOnlyWhatIsStillMarkedAndSelected(t *testing.T) {
	v := pkg("1.0.0@100", "1.1.0@100/1", "1.2.0@100", "1.3.0@100", "2.0.0@1")
	x := &executor{s: &Service{o: Options{Now: func() time.Time { return now }}}, run: Run{Kind: KindExecute}}
	x.ev = mustEval(t, Spec{Conditions: Conditions{NotDownloadedForDays: 30}})
	st := ruleState{kept: map[int64]bool{}, marked: map[int64]int64{
		1: now.Add(-time.Hour).UnixMicro(), // due
		2: now.Add(-time.Hour).UnixMicro(), // due, downloaded yesterday: no longer matches
		3: now.Add(time.Hour).UnixMicro(),  // not due yet
	}}
	s, h := x.ev.Package(v, nil, st.kept)
	sel, _, unmatched := x.candidates(s, h, v, st)
	if got := versions(sel); !slices.Equal(got, []string{"1.0.0"}) {
		t.Fatalf("executed %v", got)
	}
	if got := versions(unmatched); !slices.Equal(got, []string{"1.1.0"}) {
		t.Fatalf("unmatched %v", got)
	}
	x.all = true // the button: every mark, its time or not
	sel, _, _ = x.candidates(s, h, v, st)
	if got := versions(sel); !slices.Equal(got, []string{"1.0.0", "1.2.0"}) {
		t.Fatalf("the button executed %v", got)
	}
}

// files builds files of a repository: "path@ageDays".
func files(specs ...string) []Unit {
	var out []Unit
	for i, s := range specs {
		p, age, _ := strings.Cut(s, "@")
		a, _ := strconv.Atoi(age)
		out = append(out, Unit{ItemID: int64(100 + i), Path: p, Size: 10, Created: now.Add(-time.Duration(a) * 24 * time.Hour)})
	}
	return out
}

func paths(us []Unit) []string {
	out := []string{}
	for _, u := range us {
		out = append(out, u.Path+"="+u.Package+"@"+u.Version)
	}
	slices.Sort(out)
	return out
}

// TestR_GENERIC_012_AModuleLayoutGivesFilesTheVersionsOfTheirModules: in a repository read as modules, a rule decides over each
// module's versions as over a package's (the latest stays, the newest N stay, release lines, pre-releases, patterns of versions and
// the dates of the version, its earliest file) and selects every file of a selected version; a file outside the layout, and a file of a
// version the first pass did not see, are never selected. Unit, milliseconds, no data.
func TestR_GENERIC_012_AModuleLayoutGivesFilesTheVersionsOfTheirModules(t *testing.T) {
	stored := files(
		"app/1.0.0/app.jar@300", "app/1.0.0/app.pom@300", "app/1.1.0/app.jar@200", "app/2.0.0/app.jar@100",
		"app/2.1.0-rc.1/app.jar@50", "app/2.1.0/app.jar@40", "lib/0.1.0/lib.jar@300", "notes/readme.txt@400",
	)
	late := files("app/0.9.0/app.jar@500")[0] // stored after the first pass
	late.ItemID = 999
	for _, c := range []struct {
		name string
		spec Spec
		want []string
	}{
		{
			"keep the newest two of each module, a pre-release among them",
			Spec{Conditions: Conditions{KeepNewest: 2}},
			[]string{"app/1.0.0/app.jar=app@1.0.0", "app/1.0.0/app.pom=app@1.0.0", "app/1.1.0/app.jar=app@1.1.0", "app/2.0.0/app.jar=app@2.0.0"},
		},
		{
			"older than 150 days, decided on the version's earliest file; the latest of lib stays",
			Spec{Conditions: Conditions{OlderThanDays: 150}, Packages: Patterns{Include: []string{"*"}}},
			[]string{"app/1.0.0/app.jar=app@1.0.0", "app/1.0.0/app.pom=app@1.0.0", "app/1.1.0/app.jar=app@1.1.0"},
		},
		{"pre-releases only", Spec{Conditions: Conditions{PrereleasesOnly: true}}, []string{"app/2.1.0-rc.1/app.jar=app@2.1.0-rc.1"}},
		{
			"not in the current major, by the layout's lines",
			Spec{Conditions: Conditions{NotInCurrentMajor: true}},
			[]string{"app/1.0.0/app.jar=app@1.0.0", "app/1.0.0/app.pom=app@1.0.0", "app/1.1.0/app.jar=app@1.1.0"},
		},
		{
			"a pattern of versions and one of paths",
			Spec{Conditions: Conditions{KeepNewest: 1}, Versions: Patterns{Include: []string{"1.*"}}, Paths: Patterns{Exclude: []string{"**/*.pom"}}},
			[]string{"app/1.0.0/app.jar=app@1.0.0", "app/1.1.0/app.jar=app@1.1.0"},
		},
	} {
		t.Run(c.name, func(t *testing.T) {
			e, err := newEval(c.spec, NoFormat{}, now)
			if err != nil {
				t.Fatal(err)
			}
			g := newModuleVersions(pathModules{})
			g.add(stored)
			e.mods = e.Modules(g)
			got := paths(sel(e.Files(append(append([]Unit(nil), stored...), late), nil)))
			if !slices.Equal(got, c.want) {
				t.Fatalf("selected %v, want %v", got, c.want)
			}
			if kept, _ := e.Files(stored, map[int64]bool{100: true}); slices.ContainsFunc(kept, func(u Unit) bool { return u.ItemID == 100 }) {
				t.Fatal("a file a person kept was selected")
			}
		})
	}
}
