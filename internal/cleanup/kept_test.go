package cleanup

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/repository"
)

// held names held units as "version=kind detail;kind", sorted.
func held(hs []Held) []string {
	out := []string{}
	for _, h := range hs {
		name := h.Version
		if name == "" {
			name = h.Path
		}
		out = append(out, name+"="+reasonsText(h.Reasons))
	}
	slices.Sort(out)
	return out
}

// TestR_STOR_042_ARunNamesWhyItKeptEachVersionItMatched: of the versions a rule's conditions and patterns match, the ones a protection
// keeps are held with every reason (the latest, a person's exception, the format's protections with their detail, the core's first);
// the newest N of keepNewest and what the conditions do not match are not held at all, and the selection is what it was. Unit,
// milliseconds, no data.
func TestR_STOR_042_ARunNamesWhyItKeptEachVersionItMatched(t *testing.T) {
	w := pkg("1.0.0@200", "1.1.0@170/1", "1.2.0@130", "1.3.0@90", "1.4.0@50", "1.5.0@10")
	prot := map[string][]Reason{
		"1.2.0": {{Kind: "dist-tag", Detail: "next"}},
		"1.5.0": {{Kind: "dist-tag", Detail: "latest"}},
		"1.4.0": {{Kind: "dist-tag", Detail: "beta"}},
	}
	for _, c := range []struct {
		name     string
		cond     Conditions
		kept     map[int64]bool
		sel      []string
		wantHeld []string
	}{
		{
			"every version matches: the latest with its dist-tag, a tagged one, a person's exception",
			Conditions{OlderThanDays: 1},
			map[int64]bool{1: true},
			[]string{"1.1.0", "1.3.0"},
			[]string{"1.0.0=exception", "1.2.0=dist-tag next", "1.4.0=dist-tag beta", "1.5.0=latest; dist-tag latest"},
		},
		{
			"the newest N are not matched, so neither the latest nor beta is held",
			Conditions{KeepNewest: 2},
			nil,
			[]string{"1.0.0", "1.1.0", "1.3.0"},
			[]string{"1.2.0=dist-tag next"},
		},
		{
			"what the conditions do not match is not held: the latest is younger than 60 days",
			Conditions{OlderThanDays: 60},
			nil,
			[]string{"1.0.0", "1.1.0", "1.3.0"},
			[]string{"1.2.0=dist-tag next"},
		},
		{"nothing matched, nothing held", Conditions{OlderThanDays: 365}, nil, nil, []string{}},
	} {
		t.Run(c.name, func(t *testing.T) {
			sel, h := mustEval(t, Spec{Conditions: c.cond}).Package(w, prot, c.kept)
			want := append([]string{}, c.sel...)
			if got := versions(sel); !slices.Equal(got, want) {
				t.Fatalf("selected %v, want %v", got, want)
			}
			if got := held(h); !slices.Equal(got, c.wantHeld) {
				t.Fatalf("held %v, want %v", got, c.wantHeld)
			}
		})
	}
	t.Run("an exception that is also the latest names both, the core's reasons first", func(t *testing.T) {
		_, h := mustEval(t, Spec{Conditions: Conditions{OlderThanDays: 1}}).Package(w, prot, map[int64]bool{6: true})
		if got := held(h); !slices.Contains(got, "1.5.0=latest; exception; dist-tag latest") {
			t.Fatalf("held %v", got)
		}
	})
}

// TestR_STOR_042_AWithheldVersionTheRuleMatchesIsHeldAndChangesNoSelection: a version the format withholds is matched in the order of
// every version of its package and held for being withheld; one the conditions do not match is not held; the live versions' selection
// and latest are those without it (Q-STOR-791). Unit, milliseconds, no data.
func TestR_STOR_042_AWithheldVersionTheRuleMatchesIsHeldAndChangesNoSelection(t *testing.T) {
	all := pkg("1.0.0@200", "1.1.0@170", "1.2.0@130", "2.0.0@5")
	withheld := map[int64]bool{2: true, 4: true} // 1.1.0, matched; 2.0.0, too young
	e := mustEval(t, Spec{Conditions: Conditions{OlderThanDays: 60}})
	sel, h, live := e.evaluate(all, withheld, map[string][]Reason{"1.1.0": {{Kind: "dist-tag", Detail: "old"}}}, map[int64]bool{2: true})
	if got := versions(sel); !slices.Equal(got, []string{"1.0.0"}) {
		t.Fatalf("selected %v: 1.2.0 is the live latest and stays", got)
	}
	if got := held(h); !slices.Equal(got, []string{"1.1.0=withheld; exception; dist-tag old", "1.2.0=latest"}) {
		t.Fatalf("held %v", got)
	}
	if len(live) != 2 {
		t.Fatalf("live %v", versions(live))
	}
}

// TestR_STOR_042_AModuleVersionsKeptReasonsAreItsFiles: in a repository read as modules, the files of a version the rule matched but
// kept (its module's latest) are held with the version's reasons, a file a person kept with its exception besides. Unit, milliseconds,
// no data.
func TestR_STOR_042_AModuleVersionsKeptReasonsAreItsFiles(t *testing.T) {
	stored := files("app/1.0.0/app.jar@300", "app/2.0.0/app.jar@200", "app/2.0.0/app.pom@200")
	e, err := newEval(Spec{Conditions: Conditions{OlderThanDays: 100}}, NoFormat{}, now)
	if err != nil {
		t.Fatal(err)
	}
	g := newModuleVersions(pathModules{})
	g.add(stored)
	e.mods = e.Modules(g)
	sel, h := e.Files(stored, map[int64]bool{102: true})
	if got := paths(sel); !slices.Equal(got, []string{"app/1.0.0/app.jar=app@1.0.0"}) {
		t.Fatalf("selected %v", got)
	}
	if got := held(h); !slices.Equal(got, []string{"2.0.0=latest", "2.0.0=latest; exception"}) {
		t.Fatalf("held %v", got)
	}
}

// TestR_STOR_042_AnExecutionAndAMarkingRunKeepWhatAProtectionHolds: an execution takes a held version's due mark as kept, not as no
// longer matching; a marking run's held version loses its mark as kept, not as unmarked; the row names the reasons and that the mark
// went. Unit, milliseconds, no data.
func TestR_STOR_042_AnExecutionAndAMarkingRunKeepWhatAProtectionHolds(t *testing.T) {
	v := pkg("1.0.0@100", "1.1.0@100/1", "1.2.0@100", "2.0.0@50")
	x := &executor{s: &Service{o: Options{Now: func() time.Time { return now }}}, run: Run{Kind: KindExecute}}
	x.ev = mustEval(t, Spec{Conditions: Conditions{NotDownloadedForDays: 30}})
	due := now.Add(-time.Hour).UnixMicro()
	st := ruleState{kept: map[int64]bool{}, marked: map[int64]int64{1: due, 2: due, 3: due}}
	s, h := x.ev.Package(v, map[string][]Reason{"1.2.0": {{Kind: "dist-tag", Detail: "next"}}}, st.kept)
	sel, keptDue, unmatched := x.candidates(s, h, v, st)
	if versions(sel)[0] != "1.0.0" || len(sel) != 1 {
		t.Fatalf("executed %v", versions(sel))
	}
	if got := held(keptDue); !slices.Equal(got, []string{"1.2.0=dist-tag next"}) {
		t.Fatalf("kept %v: the latest 2.0.0 has no mark", got)
	}
	if got := versions(unmatched); !slices.Equal(got, []string{"1.1.0"}) {
		t.Fatalf("unmatched %v", got)
	}
	if got := versions(unselectedOf(v, s, h, st)); !slices.Equal(got, []string{"1.1.0"}) {
		t.Fatalf("a marking run unmarks %v; the held 1.2.0 goes as kept", got)
	}
	rows := keptRows(repo(repository.Local, "npm"), keptDue, map[int64]bool{3: true})
	if len(rows) != 1 || rows[0].Status != ItemKept || rows[0].Message != keptMessage || rows[0].Version != "1.2.0" ||
		!slices.Equal(rows[0].Reasons, []Reason{{Kind: "dist-tag", Detail: "next"}}) {
		t.Fatalf("the row: %+v", rows)
	}
}

// TestR_STOR_042_TheUnsavedPreviewNamesItsFirstKeptVersionsApart: an unsaved rule's preview keeps its first PreviewItems kept units
// beside its selected ones, with their reasons; kept units never take a selected unit's place and never say that it selected more; the
// report's cell joins the reasons. Unit, milliseconds, no data.
func TestR_STOR_042_TheUnsavedPreviewNamesItsFirstKeptVersionsApart(t *testing.T) {
	var d draftSink
	var rows []itemRow
	for i := range 25 {
		rows = append(rows, itemRow{Package: fmt.Sprintf("p%d", i), Version: "1.0.0", Status: ItemKept, Reasons: []Reason{{Kind: ReasonLatest}}})
	}
	rows = append(rows, itemRow{Package: "p0", Version: "0.1.0", Status: ItemSelected})
	d.add(rows)
	if len(d.kept) != PreviewItems || len(d.items) != 1 || d.more || d.kept[19].Seq != 20 || d.kept[0].Reasons[0].Kind != ReasonLatest {
		t.Fatalf("kept %d, items %d, more %v", len(d.kept), len(d.items), d.more)
	}
	if got := reasonsText([]Reason{{Kind: ReasonLatest}, {Kind: "suite-newest", Detail: "bookworm/main/amd64"}}); got != "latest; suite-newest bookworm/main/amd64" {
		t.Fatalf("the report's cell: %q", got)
	}
	if strings.Contains(reasonsText(nil), ";") {
		t.Fatal("no reason, no separator")
	}
}

// TestR_STOR_042_ARunListsItsKeptVersionsUpToTheBoundAndCountsTheRest: with cleanup.max_kept_items_per_run 3, a run that keeps two
// versions in one package and two in the next lists the first three as items and counts all four, the one past the bound in
// keptUnlisted; a later batch lists none and counts on; an execution's kept unit keeps its message while it is listed. Unit,
// milliseconds, no data.
func TestR_STOR_042_ARunListsItsKeptVersionsUpToTheBoundAndCountsTheRest(t *testing.T) {
	x := &executor{maxKept: 3}
	r := repo(repository.Local, "npm")
	held := func(vs ...string) []Held {
		out := make([]Held, len(vs))
		for i, v := range vs {
			out[i] = Held{Unit: Unit{VersionID: int64(i + 1), Package: "w", Version: v}, Reasons: []Reason{{Kind: ReasonLatest}}}
		}
		return out
	}
	for _, c := range []struct {
		held                    []Held
		marked                  map[int64]bool
		rows                    int
		unlisted, kept, unlKept int64
	}{
		{held("1.0.0", "1.1.0"), map[int64]bool{1: true}, 2, 0, 2, 0},
		{held("2.0.0", "2.1.0"), nil, 1, 1, 4, 1},
		{held("3.0.0"), nil, 0, 1, 5, 2},
	} {
		rows, unlisted := x.listKept(r, c.held, c.marked)
		x.countKept(c.held, unlisted)
		if len(rows) != c.rows || unlisted != c.unlisted || x.c.Kept != c.kept || x.c.KeptUnlisted != c.unlKept {
			t.Fatalf("%v: %d rows, %d unlisted, counters %+v", c.held, len(rows), unlisted, x.c)
		}
		if c.marked != nil && (rows[0].Message != keptMessage || rows[1].Message != "") {
			t.Fatalf("the messages of the listed: %+v", rows)
		}
	}
	if x.c.Kept-x.c.KeptUnlisted != x.maxKept {
		t.Fatalf("listed %d, the bound is %d", x.c.Kept-x.c.KeptUnlisted, x.maxKept)
	}
}

// pageFormat is a format whose protections answer by package, recording every call with the names it was asked for.
type pageFormat struct {
	semverLines
	prot  map[string]map[string][]Reason
	calls *[][]string
}

func (f pageFormat) Protected(_ context.Context, _ repository.Repository, names []string) (map[string]map[string][]Reason, error) {
	*f.calls = append(*f.calls, slices.Clone(names))
	out := map[string]map[string][]Reason{}
	for _, n := range names {
		if p, ok := f.prot[n]; ok {
			out[n] = p
		}
	}
	return out, nil
}

// TestR_STOR_042_TheFormatIsAskedOncePerPageForThePackagesTheRuleMatches: a run reads the format's protections in one call per page of
// packages, for every package the rule matches a version of and no other (Q-STOR-829); a page it matches nothing of asks nothing, and
// every kept version names the format's reasons beside the core's, also in a package the rule selects nothing from. Unit, milliseconds,
// no data.
func TestR_STOR_042_TheFormatIsAskedOncePerPageForThePackagesTheRuleMatches(t *testing.T) {
	named := func(name string, id int64, specs ...string) []Unit {
		us := pkg(specs...)
		for i := range us {
			us[i].Package, us[i].PackageID, us[i].VersionID = name, id, id*100+int64(i)
		}
		return us
	}
	byPkg := map[int64][]Unit{
		1: named("only-latest", 1, "1.0.0@10", "1.2.0@60"),         // the latest alone matches: kept, nothing selected
		2: named("selects", 2, "1.0.0@60", "1.1.0@60", "1.2.0@60"), // 1.1.0 selected, 1.0.0 tagged, 1.2.0 the latest
		3: named("young", 3, "1.0.0@10", "1.2.0@10"),               // nothing matches
		4: nil,                                                     // no live unit
	}
	tags := map[string]map[string][]Reason{
		"only-latest": {"1.2.0": {{Kind: "dist-tag", Detail: "latest"}}},
		"selects":     {"1.0.0": {{Kind: "dist-tag", Detail: "next"}}, "1.2.0": {{Kind: "dist-tag", Detail: "latest"}}},
		"young":       {"1.2.0": {{Kind: "dist-tag", Detail: "latest"}}},
	}
	e := mustEval(t, Spec{Conditions: Conditions{OlderThanDays: 30}})
	var calls [][]string
	f := pageFormat{prot: tags, calls: &calls}
	prot, err := e.protections(context.Background(), f, repository.Repository{}, []int64{1, 2, 3, 4}, byPkg, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	if want := [][]string{{"only-latest", "selects"}}; !slices.EqualFunc(calls, want, slices.Equal[[]string]) {
		t.Fatalf("the format was asked %v, want %v", calls, want)
	}
	for _, c := range []struct {
		id        int64
		sel, held []string
	}{
		{1, []string{}, []string{"1.2.0=latest; dist-tag latest"}},
		{2, []string{"1.1.0"}, []string{"1.0.0=dist-tag next", "1.2.0=latest; dist-tag latest"}},
		{3, []string{}, []string{}},
	} {
		us := byPkg[c.id]
		sel, h, _ := e.evaluate(us, nil, prot[us[0].Package], nil)
		if got := versions(sel); !slices.Equal(got, c.sel) {
			t.Errorf("%s: selected %v, want %v", us[0].Package, got, c.sel)
		}
		if got := held(h); !slices.Equal(got, c.held) {
			t.Errorf("%s: held %v, want %v", us[0].Package, got, c.held)
		}
	}
	t.Run("a page the rule matches nothing of asks nothing", func(t *testing.T) {
		calls = nil
		if _, err := e.protections(context.Background(), f, repository.Repository{}, []int64{3, 4}, byPkg, nil, nil); err != nil || len(calls) != 0 {
			t.Fatalf("asked %v, %v", calls, err)
		}
	})
	t.Run("a package whose only matched version is withheld or kept by a person is asked about", func(t *testing.T) {
		calls = nil
		if _, err := e.protections(context.Background(), f, repository.Repository{}, []int64{1}, map[int64][]Unit{1: named("w", 1, "1.0.0@60", "1.2.0@10")},
			map[int64]bool{100: true}, nil); err != nil || len(calls) != 1 {
			t.Fatalf("withheld: asked %v, %v", calls, err)
		}
		calls = nil
		if _, err := e.protections(context.Background(), f, repository.Repository{}, []int64{1}, map[int64][]Unit{1: named("k", 1, "1.0.0@60", "1.2.0@10")},
			nil, map[int64]bool{100: true}); err != nil || len(calls) != 1 {
			t.Fatalf("kept: asked %v, %v", calls, err)
		}
	})
}
