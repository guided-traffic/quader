package cleanup

import (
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

// TestR_STOR_042_TheFormatIsAskedOnlyForAPackageTheRuleSelectsFrom: a run asks the format for a package's protections only where the
// core's evaluation selects a version of it (Q-STOR-829); a package whose matched versions the core keeps (its latest, an exception, a
// withheld one) costs no read and names the core's reasons alone, and where the format is asked its protections still keep what they
// name. Unit, milliseconds, no data.
func TestR_STOR_042_TheFormatIsAskedOnlyForAPackageTheRuleSelectsFrom(t *testing.T) {
	prot := map[string][]Reason{"1.0.0": {{Kind: "dist-tag", Detail: "next"}}, "1.2.0": {{Kind: "dist-tag", Detail: "latest"}}}
	e := mustEval(t, Spec{Conditions: Conditions{OlderThanDays: 30}})
	for _, c := range []struct {
		name      string
		units     []Unit
		withheld  map[int64]bool
		kept      map[int64]bool
		asked     int
		sel, held []string
	}{
		{"only the latest matches: not asked", pkg("1.0.0@10", "1.1.0@10", "1.2.0@60"), nil, nil, 0, []string{}, []string{"1.2.0=latest"}},
		{"only an exception matches: not asked", pkg("1.0.0@60", "1.2.0@10"), nil, map[int64]bool{1: true}, 0, []string{}, []string{"1.0.0=exception"}},
		{"only a withheld version matches: not asked", pkg("1.0.0@60", "1.2.0@10"), map[int64]bool{1: true}, nil, 0, []string{}, []string{"1.0.0=withheld"}},
		{"nothing matches: not asked", pkg("1.0.0@10", "1.2.0@10"), nil, nil, 0, []string{}, []string{}},
		{
			"a version is selected: asked once, and its protections keep what they name",
			pkg("1.0.0@60", "1.1.0@60", "1.2.0@60"), nil, nil, 1,
			[]string{"1.1.0"},
			[]string{"1.0.0=dist-tag next", "1.2.0=latest; dist-tag latest"},
		},
		{
			"every selected version is protected: asked once, nothing selected",
			pkg("1.0.0@60", "1.2.0@60"), nil, nil, 1,
			[]string{},
			[]string{"1.0.0=dist-tag next", "1.2.0=latest; dist-tag latest"},
		},
	} {
		t.Run(c.name, func(t *testing.T) {
			asked := 0
			sel, h, _, err := e.judge(c.units, c.withheld, c.kept, func() (map[string][]Reason, error) {
				asked++
				return prot, nil
			})
			if err != nil {
				t.Fatal(err)
			}
			if asked != c.asked {
				t.Fatalf("the format was asked %d times, want %d", asked, c.asked)
			}
			if got := versions(sel); !slices.Equal(got, c.sel) {
				t.Fatalf("selected %v, want %v", got, c.sel)
			}
			if got := held(h); !slices.Equal(got, c.held) {
				t.Fatalf("held %v, want %v", got, c.held)
			}
		})
	}
	t.Run("the format's error ends the evaluation", func(t *testing.T) {
		if _, _, _, err := e.judge(pkg("1.0.0@60", "1.2.0@60"), nil, nil, func() (map[string][]Reason, error) {
			return nil, fmt.Errorf("unreachable")
		}); err == nil {
			t.Fatal("no error")
		}
	})
}
