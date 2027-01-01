package report

import (
	"context"
	"slices"
	"strings"
	"time"

	"github.com/guided-traffic/quader/internal/vuln"
	"github.com/guided-traffic/quader/internal/vuln/runtimeeol"
	"github.com/guided-traffic/quader/internal/vuln/store"
)

// The grade of a version (R-VULN-038), as the owner's cogpit grades a container image: a letter from the open findings by
// severity, C at best at the end of life of what the version must run on (an image's OS, the runtime a package declares, Q-VULN-304); N/A
// while the version is not evaluated. The API answers it with the facts
// a screen shows beside it (R-VULN-039); the words of the grade, its text and its rule, are the clients' (Q-VULN-157).

// Grade is a version's grade: S, A, B, C, D, E or N/A.
type Grade string

// The grades, from not evaluated through the best to the worst.
const (
	GradeNA Grade = "N/A"
	GradeS  Grade = "S"
	GradeA  Grade = "A"
	GradeB  Grade = "B"
	GradeC  Grade = "C"
	GradeD  Grade = "D"
	GradeE  Grade = "E"
)

// The thresholds of the grades, cogpit's (Q-VULN-159).
const (
	// GradeAMaxLow is the most Low, None and Unknown findings of an A; more is B.
	GradeAMaxLow = 10
	// GradeDMaxCritical is the most Critical findings of a D; more is E.
	GradeDMaxCritical = 5
)

// position orders the grades for the rank: N/A lowest, then from the best to the worst; 0 for no grade.
func position(g Grade) int64 {
	switch g {
	case GradeNA:
		return 1
	case GradeS:
		return 2
	case GradeA:
		return 3
	case GradeB:
		return 4
	case GradeC:
		return 5
	case GradeD:
		return 6
	case GradeE:
		return 7
	}
	return 0
}

// rankStep separates the grades in the rank; a count beyond it is cut there.
const rankStep = 10_000_000

// lowOrUnknown is the number of findings the grades count together: Low, None and Unknown (Q-VULN-153).
func (c Counts) lowOrUnknown() int64 { return c.Low + c.None + c.Unknown }

// counted is the grade by the counts alone.
func (c Counts) counted() Grade {
	switch low := c.lowOrUnknown(); {
	case c.Critical > GradeDMaxCritical:
		return GradeE
	case c.Critical > 0:
		return GradeD
	case c.High > 0:
		return GradeC
	case c.Medium > 0, low > GradeAMaxLow:
		return GradeB
	case low > 0:
		return GradeA
	}
	return GradeS
}

// GradeOf is the grade of a version with these open findings, which is or is not at the end of life of what it must run on (an image's
// OS, a package's runtime), and which is or is not evaluated (R-VULN-001): N/A while it is not, C at best at the end of life.
func GradeOf(c Counts, endOfLife, evaluated bool) Grade {
	if !evaluated {
		return GradeNA
	}
	g := c.counted()
	if endOfLife && position(g) < position(GradeC) {
		return GradeC
	}
	return g
}

// basis is the count that decides the grade: the Critical of D and E, the High of C (nothing when the end of life made it C), the
// Medium of B or else its Low, None and Unknown, those of A; nothing for S and N/A.
func basis(g Grade, c Counts, endOfLife bool) int64 {
	switch g {
	case GradeE, GradeD:
		return c.Critical
	case GradeC:
		if endOfLife && c.counted() != GradeC {
			return 0
		}
		return c.High
	case GradeB:
		if c.Medium > 0 {
			return c.Medium
		}
		return c.lowOrUnknown()
	case GradeA:
		return c.lowOrUnknown()
	}
	return 0
}

// Rank is a grade's order, worse higher (R-VULN-038): the grade, N/A lowest, then the count that decides it, so that "D · 4
// Critical" ranks above "D · 2 Critical", which ranks above "C · 120 High". An unknown grade ranks 0.
func Rank(g Grade, c Counts, endOfLife bool) int64 {
	pos := position(g)
	if pos == 0 {
		return 0
	}
	return pos*rankStep + min(basis(g, c, endOfLife), rankStep-1)
}

// The kinds of an end of life (R-VULN-038).
const (
	// EndOfLifeOS is an image's OS at its end of life, as the image scanning's analyser says it.
	EndOfLifeOS = "os"
	// EndOfLifeRuntime is the runtime a package declares, when no supported release of it runs the version (Q-VULN-304).
	EndOfLifeRuntime = "runtime"
)

// EndOfLife is what caps a grade at C: the kind, what is at its end (the OS as named, the runtimes' names joined with ", ") and, for a
// runtime, the day the last line that runs the version ended.
type EndOfLife struct {
	Kind, Name string
	Since      *time.Time
}

// VersionGrade is a version's grade in one repository, with what the screens show beside it (R-VULN-039).
type VersionGrade struct {
	Grade Grade
	// Open are the open findings of the version in the repository; zero for N/A.
	Open Counts
	// Fixable is how many of Open name a fixed version (R-VULN-040); zero for N/A.
	Fixable int64
	// EndOfLife is what capped the grade at C, nil for none: an image's OS or a package's runtime (R-VULN-038). It is there beside N/A
	// too, which it never changes. OS names an image's OS ("alpine 3.24.1"), empty for every other format.
	EndOfLife *EndOfLife
	OS        string
	// Runtimes are the verdicts on the runtimes the version declares (R-VULN-038), nil for a version that declares none.
	Runtimes []runtimeeol.Verdict
	// JavaArchives says that a manifest of the image holds Java archives the analysis did not read (Q-VULN-303): the grade counts only
	// what was read.
	JavaArchives bool
	// NoPackages says, of an image whose every platform is scanned, whether some or all of them yielded no package (Q-VULN-78630); empty:
	// each yielded one. Where some did the grade says nothing about those; where all did it is N/A, or C for the OS's end of life alone.
	NoPackages NoPackages
	// CheckedAt is, for an image, the oldest scan of its manifests, for every other format when the advisory data the evaluation
	// used was synchronised; nil for a version that is not evaluated.
	CheckedAt *time.Time
	// Scan is, for an image, who scanned the manifest whose scan is the oldest (CheckedAt) and against which database (R-VULN-051,
	// Q-VULN-290); nil for every other format, whose grade the worker matches against the advisory data, and for a
	// version that is not evaluated.
	Scan       *ScanFacts
	Evaluation vuln.Evaluation
	// Check is the state of the check by its cause (R-VULN-039, Q-VULN-274): checked, or why not and what comes.
	Check Check
	// Repository is the qualified name of the repository.
	Repository string
}

// NoPackages is how many platforms of a scanned image yielded no package.
type NoPackages string

// The values of NoPackages; empty stands for none.
const (
	NoPackagesSome NoPackages = "some"
	NoPackagesAll  NoPackages = "all"
)

// ScanFacts are who scanned an image and against which database (R-VULN-051).
type ScanFacts struct {
	// Scanner is the unit of the scan row's tool, vuln.UnitScanner; ToolVersion the analyser's version its answer stated, "" for a scan recorded before.
	Scanner, ToolVersion string
	// Database is the database the scan ran with; its build time is nil for a scan recorded before.
	Database Database
}

// Rank is the grade's order (Rank).
func (g VersionGrade) Rank() int64 { return Rank(g.Grade, g.Open, g.EndOfLife != nil) }

// worst returns the worse of two grades by their rank; the first on a tie, so the repositories' order decides it.
func worst(a, b VersionGrade) VersionGrade {
	if b.Rank() > a.Rank() {
		return b
	}
	return a
}

// tally is the open findings of a version in a repository: by severity, and how many of them name a fixed version.
type tally struct {
	open    Counts
	fixable int64
}

// add counts one row of the grade statements.
func (t *tally) add(c store.GradeCount) {
	t.open.Add(c.Severity, c.N)
	t.fixable += c.Fixable
}

// gradeIn is the grade of a version in a repository from its evaluation, its open findings, the manifests of an image (nil for a
// package), the verdict on the runtimes it declares and the time its advisory data was synchronised.
func gradeIn(repository string, evaluation vuln.Evaluation, found tally, images []ImageState, judged runtimeeol.Judgement, syncedAt *time.Time) VersionGrade {
	open := found.open
	g := VersionGrade{Evaluation: evaluation, Repository: repository, Runtimes: judged.Verdicts}
	if images != nil {
		g.OS = osOf(images)
		for _, m := range images {
			g.JavaArchives = g.JavaArchives || m.JavaArchives
		}
		if atEndOfLife(images) {
			g.EndOfLife = &EndOfLife{Kind: EndOfLifeOS, Name: g.OS}
		}
	}
	if judged.EndOfLife && g.EndOfLife == nil {
		since := judged.Since
		g.EndOfLife = &EndOfLife{Kind: EndOfLifeRuntime, Name: judged.Names, Since: &since}
	}
	evaluated := evaluation == vuln.EvaluationEvaluated
	// Where no platform yielded a package nothing was compared with the advisories, so no letter stands for it, unless the OS is past its end
	// of life, which the scan found without a package (Q-VULN-78630).
	none := noPackages(images)
	g.Grade = GradeOf(open, g.EndOfLife != nil, evaluated && (none != NoPackagesAll || g.EndOfLife != nil))
	if !evaluated {
		return g
	}
	g.NoPackages = none
	g.Open, g.Fixable = open, found.fixable
	if images == nil {
		g.CheckedAt = syncedAt
		return g
	}
	// The manifest scanned longest ago decides the time and names the scanner and the database (Q-VULN-290): the grade is as current as its
	// oldest part.
	for _, m := range images {
		if m.ScannedAt != nil && (g.CheckedAt == nil || m.ScannedAt.Before(*g.CheckedAt)) {
			at := *m.ScannedAt
			g.CheckedAt = &at
			g.Scan = &ScanFacts{Scanner: vuln.UnitScanner(m.Tool), ToolVersion: m.ToolVersion, Database: m.Database}
		}
	}
	return g
}

// noPackages says of an image whose every platform is scanned whether the scan found no package on some of them or on all. Before every
// platform is scanned, and for every other format (nil), it says neither.
func noPackages(images []ImageState) NoPackages {
	empty := 0
	for _, m := range images {
		if m.scanState() != store.ImageScanScanned {
			return ""
		}
		if m.NoPackages() {
			empty++
		}
	}
	switch empty {
	case 0:
		return ""
	case len(images):
		return NoPackagesAll
	}
	return NoPackagesSome
}

// atEndOfLife reports whether the OS of one of an image's platforms is past its end of life.
func atEndOfLife(images []ImageState) bool {
	return slices.ContainsFunc(images, func(m ImageState) bool { return m.EOSL })
}

// osOf names the OS of an image's manifests: "alpine 3.24.1", the different ones of several platforms joined with ", ".
func osOf(images []ImageState) string {
	var names []string
	for _, m := range images {
		if n := strings.TrimSpace(m.OSFamily + " " + m.OSName); n != "" && !slices.Contains(names, n) {
			names = append(names, n)
		}
	}
	return strings.Join(names, ", ")
}

// gradeKey names a version of a package.
type gradeKey = store.NameVersion

// holderKey names a version in a repository.
type holderKey struct {
	repo int64
	gradeKey
}

// grades grades versions of one format over the repositories that hold them (holders), the worst per version (Q-VULN-155), from
// the open findings in scope and, for an image, the scans of its manifests: the core of the package report and of the list's grades.
func (s *Service) grades(ctx context.Context, sc Scope, format string, holders []store.Candidate, f store.Filter) (map[gradeKey]VersionGrade, error) {
	out := map[gradeKey]VersionGrade{}
	err := s.eachGrade(ctx, sc, format, holders, f, func(k holderKey, g VersionGrade) {
		if prev, ok := out[k.gradeKey]; ok {
			g = worst(prev, g)
		}
		out[k.gradeKey] = g
	})
	return out, err
}

// gradePart is how many holders one round of the grades' statements asks for: above a page of the package list and GradeBatch, which stay
// one round, and few enough that no statement grows with the versions of a package (Q-VULN-94670).
const gradePart = 1000

// covered is what the scanning says of a name in a repository before a version's release or scans refine it.
type covered struct {
	eval  vuln.Evaluation
	state vuln.CheckState
}

// nameIn is what a repository's coverage of a version depends on: the name and the version's mark fetched (R-VULN-010).
type nameIn struct {
	repo    int64
	name    string
	fetched bool
}

// grading is what the parts of one answer's grades share: the state of the advisory data, the coverage per name and the scanners'
// presence, each read or decided once.
type grading struct {
	s        *Service
	sc       Scope
	format   string
	f        store.Filter
	data     map[string]DataInfo
	evals    map[nameIn]covered
	scanners *presenceOnce
}

// eachGrade grades each holder, a version in one repository, and hands the grade to fn in the order of holders. It reads gradePart holders
// at a time.
func (s *Service) eachGrade(ctx context.Context, sc Scope, format string, holders []store.Candidate, f store.Filter,
	fn func(k holderKey, g VersionGrade),
) error {
	if len(holders) == 0 {
		return nil
	}
	data, _, err := s.dataStates(ctx)
	if err != nil {
		return err
	}
	g := &grading{s: s, sc: sc, format: format, f: f, data: data, evals: map[nameIn]covered{}, scanners: &presenceOnce{s: s.scanners}}
	return g.each(ctx, holders, fn)
}

// each grades the holders part by part.
func (g *grading) each(ctx context.Context, holders []store.Candidate, fn func(k holderKey, g VersionGrade)) error {
	for part := range slices.Chunk(holders, gradePart) {
		if err := g.part(ctx, part, fn); err != nil {
			return err
		}
	}
	return nil
}

// facts are what the statements of one part read of its holders.
type facts struct {
	open       map[holderKey]tally
	scans      map[holderKey][]ImageState
	judged     map[holderKey]runtimeeol.Judgement
	unreleased map[holderKey]bool
	fetched    map[holderKey]bool
}

// read reads the facts of a part's holders: a fixed number of statements.
func (g *grading) read(ctx context.Context, holders []store.Candidate) (facts, error) {
	var pairs []store.NameVersion
	var repos []int64
	seen := map[gradeKey]bool{}
	for _, h := range holders {
		k := gradeKey{Name: h.Package, Version: h.Version}
		if !seen[k] {
			seen[k] = true
			pairs = append(pairs, k)
		}
		if !slices.Contains(repos, h.RepoID) {
			repos = append(repos, h.RepoID)
		}
	}
	out := facts{open: map[holderKey]tally{}}
	var counts []store.GradeCount
	var err error
	if g.format == imageFormat {
		counts, err = g.s.st.ImageGradeCounts(ctx, g.sc.Scope, pairs, g.f)
	} else {
		counts, err = g.s.st.GradeCounts(ctx, g.sc.Scope, g.format, pairs, g.f)
	}
	if err != nil {
		return out, err
	}
	for _, c := range counts {
		k := holderKey{c.RepoID, gradeKey{Name: c.Name, Version: c.Version}}
		o := out.open[k]
		o.add(c)
		out.open[k] = o
	}
	if g.format == imageFormat {
		if out.scans, err = g.s.tagScans(ctx, repos, pairs); err != nil {
			return out, err
		}
	}
	if out.judged, err = g.s.judgements(ctx, g.format, holders); err != nil {
		return out, err
	}
	if out.unreleased, err = g.s.unreleased(ctx, g.format, holders, g.data); err != nil {
		return out, err
	}
	out.fetched, err = g.s.fetchedHolders(ctx, g.sc.snap, holders)
	return out, err
}

// part grades the holders of one part in their order.
func (g *grading) part(ctx context.Context, holders []store.Candidate, fn func(k holderKey, g VersionGrade)) error {
	s, sc := g.s, g.sc
	read, err := g.read(ctx, holders)
	if err != nil {
		return err
	}
	for _, h := range holders {
		r, ok := sc.snap.Repository(h.RepoID)
		if !ok {
			continue
		}
		k := holderKey{h.RepoID, gradeKey{Name: h.Package, Version: h.Version}}
		ek := nameIn{h.RepoID, h.Package, read.fetched[k]}
		base, done := g.evals[ek]
		if !done {
			base.eval, base.state = s.coverage(ctx, r, h.Package, ek.fetched, g.data)
			g.evals[ek] = base
		}
		var images []ImageState
		eval, state := releaseCoverage(base.eval, base.state, read.unreleased[k])
		check := Check{State: state}
		if g.format == imageFormat {
			images = read.scans[k]
			if images == nil {
				images = []ImageState{}
			}
			eval = imageEvaluation(base.eval, images)
			presence, err := g.scanners.get(ctx, images)
			if err != nil {
				return err
			}
			check = imageCheck(base.state, images, presence, s.now(), s.cfg.ScanCallBound)
		}
		p := s.policy(sc.snap, h.RepoID)
		v := gradeIn(r.Name.String(), eval, read.open[k], images, read.judged[k], g.data[p.Ecosystem].SyncedAt)
		v.Check = check
		if sc.anonymous {
			v = publicGrade(v)
		}
		fn(k, v)
	}
	return nil
}

// tagScans reads the manifests of image tags in the repositories, by repository and tag; nil while the image scanning is not wired.
func (s *Service) tagScans(ctx context.Context, repos []int64, pairs []store.NameVersion) (map[holderKey][]ImageState, error) {
	out := map[holderKey][]ImageState{}
	if s.images == nil {
		return out, nil
	}
	rows, err := s.images.GradeScans(ctx, repos, pairs)
	if err != nil {
		return nil, err
	}
	for _, m := range rows {
		k := holderKey{m.RepoID, gradeKey{Name: m.Name, Version: m.Tag}}
		state := m.State
		if state == "" {
			state = store.ImageScanPending
		}
		out[k] = append(out[k], imageStateOf(m.ImageManifest, state))
	}
	return out, nil
}

// LatestEntry is an entry of a page of the packages list: its format, its stored name and its latest version.
type LatestEntry struct {
	Format, Name, Version string
}

// LatestGrades grades the latest version of each entry of a page of the packages list over the repositories of f that hold it
// (R-VULN-039, Q-VULN-154), by PackageListKey; a fixed number of statements per format of the page. An entry whose version no
// readable repository holds has no grade.
func (s *Service) LatestGrades(ctx context.Context, sc Scope, entries []LatestEntry, f store.Filter) (map[string]VersionGrade, error) {
	byFormat := map[string][]store.NameVersion{}
	var formats []string
	for _, e := range entries {
		if _, ok := byFormat[e.Format]; !ok {
			formats = append(formats, e.Format)
		}
		byFormat[e.Format] = append(byFormat[e.Format], store.NameVersion{Name: e.Name, Version: e.Version})
	}
	out := make(map[string]VersionGrade, len(entries))
	for _, format := range formats {
		holders, err := s.st.GradeHolders(ctx, sc.Scope, format, byFormat[format], f)
		if err != nil {
			return nil, err
		}
		gs, err := s.grades(ctx, sc, format, holders, f)
		if err != nil {
			return nil, err
		}
		for k, g := range gs {
			out[PackageListKey(format, k.Name)] = g
		}
	}
	return out, nil
}

// HeldGrades grades versions of one format, each in the one repository that holds it, by that triple (formats/helm.md R-HELM-022: the images
// a chart uses), in the scope of the caller; a fixed number of statements per gradePart of them. A version the caller may not read the
// findings of, or that its repository no longer holds, has no grade.
func (s *Service) HeldGrades(ctx context.Context, sn *Snapshot, c Caller, format string, held []store.Candidate) (map[store.Candidate]VersionGrade, error) {
	f := store.Filter{HasRepos: true, Formats: []string{format}, Statuses: vuln.OpenStatuses()}
	pairs := make([]store.NameVersion, 0, len(held))
	asked := make(map[store.Candidate]bool, len(held))
	for _, h := range held {
		pairs, asked[h] = append(pairs, store.NameVersion{Name: h.Package, Version: h.Version}), true
		if !slices.Contains(f.Repos, h.RepoID) {
			f.Repos = append(f.Repos, h.RepoID)
		}
	}
	for _, p := range pairs {
		f.Packages = append(f.Packages, p.Name)
	}
	sc, err := s.Scope(ctx, sn, c, f)
	if err != nil {
		return nil, err
	}
	holders, err := s.st.GradeHolders(ctx, sc.Scope, format, pairs, f)
	if err != nil {
		return nil, err
	}
	holders = slices.DeleteFunc(holders, func(h store.Candidate) bool { return !asked[h] })
	out := make(map[store.Candidate]VersionGrade, len(holders))
	err = s.eachGrade(ctx, sc, format, holders, f, func(k holderKey, g VersionGrade) {
		out[store.Candidate{RepoID: k.repo, Package: k.Name, Version: k.Version}] = g
	})
	return out, err
}
