package report

import (
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/vuln"
	"github.com/guided-traffic/quader/internal/vuln/runtimeeol"
	"github.com/guided-traffic/quader/internal/vuln/store"
)

// The grade of a version at every boundary of R-VULN-038: 0, 10 and 11 Low, None counted with Low, 1, 5 and 6 Critical, the end
// of life and N/A, with the count that decides each.
func TestR_VULN_038_GradeAtEveryBoundary(t *testing.T) {
	for _, tc := range []struct {
		name                 string
		c                    Counts
		endOfLife, evaluated bool
		grade                Grade
		basis                int64
	}{
		{"evaluated, nothing found", Counts{}, false, true, GradeS, 0},
		{"not evaluated", Counts{}, false, false, GradeNA, 0},
		{"not evaluated keeps N/A whatever it counts", Counts{Critical: 9}, true, false, GradeNA, 0},
		{"1 Low", Counts{Low: 1}, false, true, GradeA, 1},
		{"10 Low", Counts{Low: 10}, false, true, GradeA, 10},
		{"11 Low", Counts{Low: 11}, false, true, GradeB, 11},
		{"6 Low and 5 Unknown", Counts{Low: 6, Unknown: 5}, false, true, GradeB, 11},
		{"10 None", Counts{None: 10}, false, true, GradeA, 10},
		{"10 Unknown", Counts{Unknown: 10}, false, true, GradeA, 10},
		{"1 Medium", Counts{Medium: 1, Low: 3}, false, true, GradeB, 1},
		{"1 High", Counts{High: 1, Medium: 40}, false, true, GradeC, 1},
		{"1 Critical", Counts{Critical: 1, High: 2}, false, true, GradeD, 1},
		{"5 Critical", Counts{Critical: 5}, false, true, GradeD, 5},
		{"6 Critical", Counts{Critical: 6}, false, true, GradeE, 6},
		{"13 Critical, the owner's example", Counts{Critical: 13, High: 160, Medium: 113, Low: 16, Unknown: 843}, false, true, GradeE, 13},
		{"end of life without a finding", Counts{}, true, true, GradeC, 0},
		{"end of life with 1 Low", Counts{Low: 1}, true, true, GradeC, 0},
		{"end of life with 1 High counts the High", Counts{High: 1}, true, true, GradeC, 1},
		{"end of life with 6 Critical stays E", Counts{Critical: 6}, true, true, GradeE, 6},
		// The runtime a package declares is capped as an image's OS (Q-VULN-304): the same rule, the same basis.
		{"runtime end of life without a finding", Counts{}, true, true, GradeC, 0},
		{"runtime end of life with 1 High counts the High", Counts{High: 1}, true, true, GradeC, 1},
		{"runtime end of life with 6 Critical stays E", Counts{Critical: 6}, true, true, GradeE, 6},
		{"runtime end of life leaves N/A", Counts{}, true, false, GradeNA, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			g := GradeOf(tc.c, tc.endOfLife, tc.evaluated)
			if g != tc.grade {
				t.Fatalf("GradeOf(%+v, end of life %v, evaluated %v) = %s, want %s", tc.c, tc.endOfLife, tc.evaluated, g, tc.grade)
			}
			if b := basis(g, tc.c, tc.endOfLife); b != tc.basis {
				t.Errorf("the count that decides %s is %d, want %d", g, b, tc.basis)
			}
		})
	}
}

// The order of R-VULN-038: worse is higher, the grade first and the count that decides it within the grade, N/A below S.
func TestR_VULN_038_GradesOrderByGradeThenTheirCount(t *testing.T) {
	in := []struct {
		name      string
		c         Counts
		endOfLife bool
		eval      bool
	}{
		{"E · 13 Critical", Counts{Critical: 13}, false, true},
		{"E · 6 Critical", Counts{Critical: 6}, false, true},
		{"D · 4 Critical", Counts{Critical: 4}, false, true},
		{"D · 2 Critical", Counts{Critical: 2}, false, true},
		{"C · 120 High", Counts{High: 120}, false, true},
		{"C · OS end of life or runtime end of life", Counts{}, true, true},
		{"B · 45 Medium", Counts{Medium: 45}, false, true},
		{"A · 3 Low", Counts{Low: 3}, false, true},
		{"S", Counts{}, false, true},
		{"N/A", Counts{}, false, false},
	}
	for i := 1; i < len(in); i++ {
		a, b := in[i-1], in[i]
		ra := Rank(GradeOf(a.c, a.endOfLife, a.eval), a.c, a.endOfLife)
		rb := Rank(GradeOf(b.c, b.endOfLife, b.eval), b.c, b.endOfLife)
		if ra <= rb {
			t.Errorf("%s (%d) does not rank above %s (%d)", a.name, ra, b.name, rb)
		}
	}
	if r := Rank("X", Counts{}, false); r != 0 {
		t.Errorf("an unknown grade ranks %d, want 0", r)
	}
	if r := Rank(GradeB, Counts{Low: 20_000_000}, false); r != 4*rankStep+rankStep-1 {
		t.Errorf("a count beyond the step is cut there: %d", r)
	}
}

// TestR_VULN_039_AnImageWithoutAPackageHasNoGrade: a scan compares the packages it finds with the advisories, so an image none of whose
// platforms yielded one has nothing to compare: N/A with the state no_packages, evaluated all the same, with the day of its scan. Where
// some platforms yielded packages the letter stands for those and the grade says that a platform yielded none. An OS past
// its end of life is a result of the scan that needs no package: C, checked. A platform that is not scanned decides the state before it and
// says nothing of packages.
func TestR_VULN_039_AnImageWithoutAPackageHasNoGrade(t *testing.T) {
	at := time.Date(2026, 11, 12, 9, 0, 0, 0, time.UTC)
	scanned := func(packages int) ImageState {
		return ImageState{State: store.ImageScanScanned, Detected: true, ScannedAt: &at, Packages: packages, OSFamily: "alpine", OSName: "3.24.1", Tool: "trivy"}
	}
	eosl := scanned(0)
	eosl.EOSL = true
	for _, tc := range []struct {
		name       string
		images     []ImageState
		grade      Grade
		state      vuln.CheckState
		noPackages NoPackages
	}{
		{"one platform, no package", []ImageState{scanned(0)}, GradeNA, vuln.CheckNoPackages, NoPackagesAll},
		{"two platforms, no package", []ImageState{scanned(0), scanned(0)}, GradeNA, vuln.CheckNoPackages, NoPackagesAll},
		{"one of two without a package", []ImageState{scanned(14), scanned(0)}, GradeS, vuln.CheckChecked, NoPackagesSome},
		{"packages on every platform", []ImageState{scanned(14), scanned(9)}, GradeS, vuln.CheckChecked, ""},
		{"an OS at its end of life", []ImageState{eosl}, GradeC, vuln.CheckChecked, NoPackagesAll},
		{"a failed platform beside it", []ImageState{scanned(0), {State: store.ImageScanFailed}}, GradeNA, vuln.CheckScanFailed, ""},
		{"a running platform beside it", []ImageState{scanned(0), {State: store.ImageScanPending, StartedAt: &at}}, GradeNA, vuln.CheckScanning, ""},
		{"a waiting platform beside it", []ImageState{scanned(0), {State: store.ImageScanPending}}, GradeNA, vuln.CheckQueued, ""},
		{"worked off without a detection", []ImageState{{State: store.ImageScanScanned, ScannedAt: &at}}, GradeNA, vuln.CheckQueued, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			eval := imageEvaluation(vuln.EvaluationEvaluated, tc.images)
			g := gradeIn("web/images", eval, tally{}, tc.images, runtimeeol.Judgement{}, nil)
			check := imageCheck(vuln.CheckChecked, tc.images, PresenceUnknown, at, time.Hour)
			if g.Grade != tc.grade || check.State != tc.state || g.NoPackages != tc.noPackages {
				t.Errorf("grade %s, state %s, noPackages %q; want %s, %s, %q", g.Grade, check.State, g.NoPackages, tc.grade, tc.state, tc.noPackages)
			}
			if tc.state == vuln.CheckNoPackages && (eval != vuln.EvaluationEvaluated || g.CheckedAt == nil || !g.CheckedAt.Equal(at) || g.Scan == nil || g.OS != "alpine 3.24.1") {
				t.Errorf("%s, the scan's facts are gone: %+v", eval, g)
			}
			if tc.images[0].EOSL != (g.EndOfLife != nil) {
				t.Errorf("end of life = %+v", g.EndOfLife)
			}
		})
	}
	if got := imageCheck(vuln.CheckNoDatabase, []ImageState{scanned(0)}, PresenceUnknown, at, time.Hour); got.State != vuln.CheckNoDatabase {
		t.Errorf("while no database is in use = %s", got.State)
	}
}

// A version's grade in one repository (R-VULN-039): an image takes the end of life of any of its manifests, its OS and the oldest
// scan; a package the time of its advisory data; N/A has no counts and no time; several repositories give the worst (Q-VULN-155).
func TestR_VULN_039_GradeOfAVersionInARepository(t *testing.T) {
	old, recent := time.Date(2026, 11, 12, 9, 0, 0, 0, time.UTC), time.Date(2026, 11, 12, 11, 0, 0, 0, time.UTC)
	images := []ImageState{
		{Digest: "sha256:a", Platform: "linux/amd64", State: store.ImageScanScanned, ScannedAt: &recent, OSFamily: "alpine", OSName: "3.24.1"},
		{Digest: "sha256:b", Platform: "linux/arm64", State: store.ImageScanScanned, ScannedAt: &old, OSFamily: "alpine", OSName: "3.24.1", EOSL: true},
	}
	g := gradeIn("web/images", vuln.EvaluationEvaluated, tally{open: Counts{}}, images, runtimeeol.Judgement{}, nil)
	if g.Grade != GradeC || g.EndOfLife == nil || g.EndOfLife.Kind != EndOfLifeOS || g.EndOfLife.Name != "alpine 3.24.1" || g.OS != "alpine 3.24.1" || g.CheckedAt == nil || !g.CheckedAt.Equal(old) || g.Repository != "web/images" {
		t.Errorf("an image at its end of life = %+v", g)
	}
	two := append([]ImageState{}, images[0], ImageState{Digest: "sha256:c", State: store.ImageScanScanned, ScannedAt: &recent, OSFamily: "debian", OSName: "12.8"})
	if g := gradeIn("web/images", vuln.EvaluationEvaluated, tally{open: Counts{Low: 2}}, two, runtimeeol.Judgement{}, nil); g.Grade != GradeA || g.EndOfLife != nil || g.OS != "alpine 3.24.1, debian 12.8" {
		t.Errorf("two platforms of other OSes = %+v", g)
	}
	// A platform that holds Java archives the analysis did not read marks the grade and does not change it (Q-VULN-303).
	java := append([]ImageState{}, images[0], ImageState{Digest: "sha256:d", State: store.ImageScanScanned, ScannedAt: &recent, JavaArchives: true})
	if g := gradeIn("web/images", vuln.EvaluationEvaluated, tally{open: Counts{}}, java, runtimeeol.Judgement{}, nil); g.Grade != GradeS || !g.JavaArchives {
		t.Errorf("a platform with Java archives = %+v", g)
	}
	synced := recent
	p := gradeIn("web/npm", vuln.EvaluationEvaluated, tally{open: Counts{Critical: 6, High: 1}, fixable: 4}, nil, runtimeeol.Judgement{}, &synced)
	if p.Grade != GradeE || p.EndOfLife != nil || p.OS != "" || p.CheckedAt != &synced || p.Open.Critical != 6 || p.Fixable != 4 {
		t.Errorf("a package = %+v", p)
	}
	na := gradeIn("web/npm-off", vuln.EvaluationNotCovered, tally{open: Counts{Low: 3}, fixable: 1}, nil, runtimeeol.Judgement{}, &synced)
	if na.Grade != GradeNA || na.Open != (Counts{}) || na.Fixable != 0 || na.CheckedAt != nil || na.Evaluation != vuln.EvaluationNotCovered {
		t.Errorf("a version that is not covered = %+v", na)
	}
	pending := gradeIn("web/images", imageEvaluation(vuln.EvaluationEvaluated, []ImageState{{State: store.ImageScanPending}}), tally{open: Counts{}}, []ImageState{{State: store.ImageScanPending}}, runtimeeol.Judgement{}, nil)
	if pending.Grade != GradeNA || pending.Evaluation != vuln.EvaluationPendingScan {
		t.Errorf("a tag still pending = %+v", pending)
	}
	// Worked off while the repository's images were not scanned (Q-VULN-64580): it waits for its detection, as the pull's gate says.
	undetected := []ImageState{{State: store.ImageScanScanned, ScannedAt: &recent}}
	if got := imageEvaluation(vuln.EvaluationEvaluated, undetected); got != vuln.EvaluationPendingScan {
		t.Errorf("an image worked off without a detection is %s", got)
	}
	undetected[0].Detected = true
	if got := imageEvaluation(vuln.EvaluationEvaluated, undetected); got != vuln.EvaluationEvaluated {
		t.Errorf("an image whose detection finished is %s", got)
	}
	if w := worst(na, p); w.Repository != "web/npm" {
		t.Errorf("an evaluated repository wins over one that is not: %+v", w)
	}
	if w := worst(p, gradeIn("web/npm-2", vuln.EvaluationEvaluated, tally{open: Counts{Critical: 7}}, nil, runtimeeol.Judgement{}, &synced)); w.Repository != "web/npm-2" {
		t.Errorf("7 Critical is worse than 6: %+v", w)
	}
	if w := worst(p, p); w.Repository != "web/npm" {
		t.Errorf("a tie keeps the first: %+v", w)
	}
}

// R-VULN-040: the open findings of a version in a repository are counted per severity, and the ones that name a fixed version are
// summed over the severities; a grade that is N/A carries neither.
func TestR_VULN_040_GradeCarriesTheFixableFindings(t *testing.T) {
	var found tally
	for _, c := range []store.GradeCount{
		{Severity: "critical", N: 13, Fixable: 4},
		{Severity: "high", N: 160, Fixable: 100},
		{Severity: "unknown", N: 843},
	} {
		found.add(c)
	}
	if found.open.Critical != 13 || found.open.High != 160 || found.open.Unknown != 843 || found.fixable != 104 {
		t.Fatalf("tally = %+v", found)
	}
	synced := time.Date(2026, 11, 18, 9, 0, 0, 0, time.UTC)
	if g := gradeIn("web/npm-vendor", vuln.EvaluationEvaluated, found, nil, runtimeeol.Judgement{}, &synced); g.Grade != GradeE || g.Fixable != 104 || g.Open.Total() != 1016 {
		t.Errorf("evaluated: %+v", g)
	}
	if g := gradeIn("web/npm-vendor", vuln.EvaluationPendingData, found, nil, runtimeeol.Judgement{}, &synced); g.Grade != GradeNA || g.Fixable != 0 {
		t.Errorf("pending data: %+v", g)
	}
}

// R-VULN-051, Q-VULN-290: an image's grade names the unit, the analyser's version and the database of the platform image scanned longest
// ago, the scan its checkedAt is; a package's grade names no scanner and no database, only when its advisory data was synchronised; N/A
// names neither. Microseconds.
func TestR_VULN_051_AGradeNamesWhenByWhichScannerAndAgainstWhichDatabase(t *testing.T) {
	older, newer := time.Date(2026, 11, 20, 6, 0, 0, 0, time.UTC), time.Date(2026, 11, 26, 6, 0, 0, 0, time.UTC)
	builtThen, builtToday := time.Date(2026, 11, 20, 0, 12, 0, 0, time.UTC), time.Date(2026, 11, 26, 0, 12, 0, 0, time.UTC)
	images := []ImageState{
		{Platform: "linux/amd64", State: store.ImageScanScanned, ScannedAt: &newer, ToolVersion: "0.77.0", Database: Database{Digest: "sha256:b", BuiltAt: &builtToday}},
		{Platform: "linux/arm64", State: store.ImageScanScanned, ScannedAt: &older, ToolVersion: "0.76.1", Database: Database{Digest: "sha256:a", BuiltAt: &builtThen}},
	}
	g := gradeIn("web/images", vuln.EvaluationEvaluated, tally{}, images, runtimeeol.Judgement{}, nil)
	if g.CheckedAt == nil || !g.CheckedAt.Equal(older) || g.Scan == nil || g.Scan.Scanner != "vuln-scanner-trivy" || g.Scan.ToolVersion != "0.76.1" ||
		g.Scan.Database.Digest != "sha256:a" || g.Scan.Database.BuiltAt == nil || !g.Scan.Database.BuiltAt.Equal(builtThen) {
		t.Errorf("the image's grade: %+v %+v", g, g.Scan)
	}
	synced := time.Date(2026, 11, 26, 9, 0, 0, 0, time.UTC)
	if p := gradeIn("web/npm", vuln.EvaluationEvaluated, tally{}, nil, runtimeeol.Judgement{}, &synced); p.Scan != nil || p.CheckedAt == nil || !p.CheckedAt.Equal(synced) {
		t.Errorf("a package's grade: %+v", p)
	}
	if na := gradeIn("web/images", vuln.EvaluationPendingScan, tally{}, images, runtimeeol.Judgement{}, nil); na.Scan != nil || na.CheckedAt != nil {
		t.Errorf("N/A: %+v", na)
	}
	if pub := publicGrade(g); pub.Scan == nil || pub.Scan.Database.Digest != "sha256:a" {
		t.Errorf("an anonymous caller's grade: %+v", pub)
	}
}

// TestR_VULN_038_APackageAtItsRuntimesEndOfLifeGradesCAtBest: the runtime a package declares caps its grade as an image's OS does
// (Q-VULN-304), names the runtime and its day, and stands beside N/A without changing it. Literals, microseconds.
func TestR_VULN_038_APackageAtItsRuntimesEndOfLifeGradesCAtBest(t *testing.T) {
	since := time.Date(2023, 4, 30, 0, 0, 0, 0, time.UTC)
	ended := runtimeeol.Judgement{
		Verdicts:  []runtimeeol.Verdict{{Product: "nodejs", Label: "Node.js", Declared: "^14", State: runtimeeol.StateEndOfLife, Since: since}},
		EndOfLife: true, Since: since, Names: "Node.js",
	}
	synced := time.Date(2026, 12, 6, 8, 0, 0, 0, time.UTC)
	g := gradeIn("web/npm", vuln.EvaluationEvaluated, tally{open: Counts{Low: 1}}, nil, ended, &synced)
	if g.Grade != GradeC || g.EndOfLife == nil || g.EndOfLife.Kind != EndOfLifeRuntime || g.EndOfLife.Name != "Node.js" ||
		g.EndOfLife.Since == nil || !g.EndOfLife.Since.Equal(since) || len(g.Runtimes) != 1 || g.Rank() != 5*rankStep {
		t.Errorf("a package at its runtime's end of life = %+v", g)
	}
	if g := gradeIn("web/npm", vuln.EvaluationEvaluated, tally{open: Counts{Critical: 2}}, nil, ended, &synced); g.Grade != GradeD {
		t.Errorf("2 Critical stay D: %s", g.Grade)
	}
	na := gradeIn("web/ansible", vuln.EvaluationNotCovered, tally{}, nil, ended, nil)
	if na.Grade != GradeNA || na.EndOfLife == nil || na.EndOfLife.Kind != EndOfLifeRuntime {
		t.Errorf("N/A with its runtime's end of life = %+v", na)
	}
	supported := runtimeeol.Judgement{Verdicts: []runtimeeol.Verdict{{Product: "nodejs", State: runtimeeol.StateSupported}}}
	if g := gradeIn("web/npm", vuln.EvaluationEvaluated, tally{}, nil, supported, &synced); g.Grade != GradeS || g.EndOfLife != nil || len(g.Runtimes) != 1 {
		t.Errorf("a supported runtime = %+v", g)
	}
}
