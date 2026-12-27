package cleanup

import (
	"bytes"
	"context"
	"sort"
	"strings"
	"time"

	"github.com/guided-traffic/quader/internal/repository"
)

// Format is what the engine asks of the format of a repository (storage.md R-STOR-038). The composition root builds it from the format
// contract's optional formats.VersionLiner and formats.CleanupProtector (package W82-B fills them per format) and the view adapter's
// Withheld; a format without them gets [NoFormat]'s answers for that part.
type Format interface {
	// Lines reports whether the format ranks its versions in release lines (formats.VersionLiner); where it does not, refusal is the
	// sentence a rule with a condition of release lines is refused with when it is saved (422 not_applicable; the contract's
	// formats.NoVersionLine).
	Lines() (ok bool, refusal string)
	// VersionLine is formats.VersionLiner's answer for a normalized version: its major, minor and patch numbers (decimal, without
	// leading zeros) and its line; ok is false for a string in no release line, which neither condition of release lines selects.
	VersionLine(version string) (major, minor, patch, line string, ok bool)
	// Protected returns, of the named packages (normalized names) of the repository, the versions the format never lets a rule remove,
	// by package and version, each with why (formats.CleanupProtector): npm's dist-tag targets, Debian's newest per suite, the commits
	// of a Hugging Face model's refs. A package or version absent from the answer, or with no reason, is not protected. The engine asks
	// it once per page for the packages the rule matches a version of, and again for one package after it took the package's row lock
	// (Q-STOR-829).
	Protected(ctx context.Context, repo repository.Repository, names []string) (map[string]map[string][]Reason, error)
	// Withheld returns the ids of the versions of the repository the format does not serve (ViewAdapter.Withheld): a version a
	// restore's replay withheld is the administrator's (R-HA-054), never a rule's candidate.
	Withheld(ctx context.Context, repo string) (map[int64]bool, error)
	// Modules reads the modules and versions of a repository of a format whose unit is the file, when the repository's setting names
	// a layout (formats.ModuleLayouter, formats/generic.md R-GENERIC-012); nil for a repository that identifies none.
	Modules(repo repository.Repository) Modules
}

// Modules reads a repository's paths as the files of modules and their versions (formats.ModuleLayout): a rule that names a condition
// or a pattern of versions selects the files of whole versions, each module's versions decided as a package's are.
type Modules interface {
	// Module is the module and version of a file's path; ok is false for a path outside the layout.
	Module(path string) (module, version string, ok bool)
	// Version is a version's sort key and whether it is a pre-release; ok is false for no version of the layout.
	Version(version string) (sortKey []byte, prerelease, ok bool)
	// VersionLine is the layout's release line of a version, as [Format.VersionLine].
	VersionLine(version string) (major, minor, patch, line string, ok bool)
}

// NoFormat is the part of a format that has none of its own: no release lines (the two conditions refused), nothing protected,
// nothing withheld.
type NoFormat struct{}

// noLines is NoFormat's refusal of the conditions of release lines.
const noLines = "The versions of this format have no release lines: \"not in the current major\" and \"older patch of an older minor\" are not available for it."

// Lines implements [Format].
func (NoFormat) Lines() (bool, string) { return false, noLines }

// VersionLine implements [Format].
func (NoFormat) VersionLine(string) (major, minor, patch, line string, ok bool) {
	return "", "", "", "", false
}

// Protected implements [Format].
func (NoFormat) Protected(context.Context, repository.Repository, []string) (map[string]map[string][]Reason, error) {
	return nil, nil
}

// Withheld implements [Format].
func (NoFormat) Withheld(context.Context, string) (map[int64]bool, error) { return nil, nil }

// Modules implements [Format].
func (NoFormat) Modules(repository.Repository) Modules { return nil }

// Unit is one version of a package, or one file of a format whose unit is the file, with what the conditions read.
type Unit struct {
	VersionID int64
	ItemID    int64
	PackageID int64
	Package   string
	Version   string
	// Path is the lead item's path of a version, the file's of a file.
	Path string
	// SortKey is the stored key of the format's order (internal/formats/versionkey): a key whose class byte is below 0x01 (or none) is
	// a string the format does not rank.
	SortKey    []byte
	Prerelease bool
	Created    time.Time
	// LastDownload is the latest download of the version's files, zero when none was ever downloaded.
	LastDownload time.Time
	Size         int64
	// Freed is what the unit's removal alone frees, read with the unit where its content is a graph a statement per unit does not read (a
	// remote OCI repository's cached tag, Q-OCI-342); for every other unit the run reads it when it records the unit (freed).
	Freed int64
	// OfVersion and Revised are the version a revision is of and its time (revisions.go); zero for every other unit.
	OfVersion int64
	Revised   time.Time
}

// version is the id of the version the unit is or belongs to, 0 for a file.
func (u Unit) version() int64 {
	if u.OfVersion != 0 {
		return u.OfVersion
	}
	return u.VersionID
}

// id is the unit's id: the version's, or the file's. A remote OCI repository's cached tag has the negative id of its cache entry, as the
// listing names it.
func (u Unit) id() int64 {
	if u.VersionID != 0 {
		return u.VersionID
	}
	return u.ItemID
}

// ranked reports whether the format ranks the unit's version (the key's class is a version).
func (u Unit) ranked() bool { return len(u.SortKey) > 0 && u.SortKey[0] >= 0x01 }

// matcher is the compiled patterns of a rule.
type matcher struct {
	packages, versions, paths *repository.Admission
}

func compile(s Spec) (matcher, error) {
	var m matcher
	var err error
	if m.packages, err = repository.NewAdmission(repository.SubjectName, s.Packages.Include, s.Packages.Exclude); err != nil {
		return m, err
	}
	if m.versions, err = repository.NewAdmission(repository.SubjectName, s.Versions.Include, s.Versions.Exclude); err != nil {
		return m, err
	}
	m.paths, err = repository.NewAdmission(repository.SubjectPath, s.Paths.Include, s.Paths.Exclude)
	return m, err
}

// eval is one evaluation of a rule.
type eval struct {
	now  time.Time
	cond Conditions
	m    matcher
	fmt  Format
	// mods is the selection of a repository whose files are read as modules' versions (R-GENERIC-012), nil for every other.
	mods *moduleSel
}

func newEval(s Spec, f Format, now time.Time) (eval, error) {
	m, err := compile(s)
	if err != nil {
		return eval{}, err
	}
	if f == nil {
		f = NoFormat{}
	}
	return eval{now: now, cond: s.Conditions, m: m, fmt: f}, nil
}

// days is the time the given days before the evaluation; a day is 24 hours counted back from the run's start (R-STOR-038).
func (e eval) days(n int) time.Time { return e.now.Add(-time.Duration(n) * 24 * time.Hour) }

// dateConditions are the conditions every unit is decided on alone: age, downloads, pre-releases and patterns.
func (e eval) dateConditions(u Unit, file bool) bool {
	c := e.cond
	if c.NotDownloadedForDays > 0 {
		ref := u.LastDownload
		if ref.IsZero() {
			ref = u.Created
		}
		if !ref.Before(e.days(c.NotDownloadedForDays)) {
			return false
		}
	}
	if c.OlderThanDays > 0 && !u.Created.Before(e.days(c.OlderThanDays)) {
		return false
	}
	if file {
		return e.m.paths.Admits(u.Path)
	}
	if c.PrereleasesOnly && !u.Prerelease {
		return false
	}
	return e.m.packages.Admits(u.Package) && e.m.versions.Admits(u.Version)
}

// Files selects of files (a format whose unit is the file) the ones the rule selects, keeping their order, and returns the files it
// matched but kept with why. kept are the ids a person kept against the rule. In a repository read as modules, a file is matched when
// its version was ([eval.Modules]) and the rule's paths admit it; the conditions were decided on the version, the version's reasons
// (its module's latest) are the file's, and the file carries its module and version.
func (e eval) Files(units []Unit, kept map[int64]bool) (sel []Unit, held []Held) {
	for _, u := range units {
		var why []Reason
		if e.mods != nil {
			module, version, ok := e.mods.m.Module(u.Path)
			mv := moduleVersion{module, version}
			if !ok || !e.mods.matched[mv] || !e.m.paths.Admits(u.Path) {
				continue
			}
			u.Package, u.Version = module, version
			why = append(why, e.mods.held[mv]...)
		} else if !e.dateConditions(u, true) {
			continue
		}
		if kept[u.id()] {
			why = append(why, Reason{Kind: ReasonException})
		}
		if len(why) > 0 {
			held = append(held, Held{Unit: u, Reasons: why})
			continue
		}
		sel = append(sel, u)
	}
	return sel, held
}

// moduleVersion is a version of a module.
type moduleVersion struct{ module, version string }

// moduleSel is what a rule matches of a repository read as modules: the versions, decided once at the run's start, and why it keeps
// the ones a protection holds.
type moduleSel struct {
	m       Modules
	matched map[moduleVersion]bool
	held    map[moduleVersion][]Reason
}

// moduleVersions gathers files into one unit per version of a module: its sort key and pre-release flag, its creation the earliest of
// its files', its last download the latest, its size theirs together. A file outside the layout is no version's. ids numbers the
// versions within the run; they leave no evaluation.
type moduleVersions struct {
	m     Modules
	units map[moduleVersion]*Unit
}

func newModuleVersions(m Modules) *moduleVersions {
	return &moduleVersions{m: m, units: map[moduleVersion]*Unit{}}
}

// add takes a page of files.
func (g *moduleVersions) add(files []Unit) {
	for _, f := range files {
		module, version, ok := g.m.Module(f.Path)
		if !ok {
			continue
		}
		key, pre, ok := g.m.Version(version)
		if !ok {
			continue
		}
		mv := moduleVersion{module, version}
		u := g.units[mv]
		if u == nil {
			g.units[mv] = &Unit{
				VersionID: int64(len(g.units) + 1), Package: module, Version: version, SortKey: key, Prerelease: pre,
				Created: f.Created, LastDownload: f.LastDownload, Size: f.Size,
			}
			continue
		}
		if f.Created.Before(u.Created) {
			u.Created = f.Created
		}
		if f.LastDownload.After(u.LastDownload) {
			u.LastDownload = f.LastDownload
		}
		u.Size += f.Size
	}
}

// Modules decides the rule over the versions of each module as over a package's (the latest, the newest N, the release lines with the
// layout's, pre-releases, the patterns and the dates of the version) and returns the selection Files reads.
func (e eval) Modules(g *moduleVersions) *moduleSel {
	byModule := map[string][]Unit{}
	for _, u := range g.units {
		byModule[u.Package] = append(byModule[u.Package], *u)
	}
	e.fmt = moduleLines{g.m}
	out := &moduleSel{m: g.m, matched: map[moduleVersion]bool{}, held: map[moduleVersion][]Reason{}}
	for _, units := range byModule {
		sel, held := e.Package(units, nil, nil)
		for _, u := range sel {
			out.matched[moduleVersion{u.Package, u.Version}] = true
		}
		for _, h := range held {
			mv := moduleVersion{h.Package, h.Version}
			out.matched[mv], out.held[mv] = true, h.Reasons
		}
	}
	return out
}

// moduleLines is a format part whose release lines are a layout's.
type moduleLines struct{ m Modules }

func (moduleLines) Lines() (bool, string) { return true, "" }
func (l moduleLines) VersionLine(v string) (major, minor, patch, line string, ok bool) {
	return l.m.VersionLine(v)
}

func (moduleLines) Protected(context.Context, repository.Repository, []string) (map[string]map[string][]Reason, error) {
	return nil, nil
}
func (moduleLines) Withheld(context.Context, string) (map[int64]bool, error) { return nil, nil }
func (l moduleLines) Modules(repository.Repository) Modules                  { return l.m }

// order sorts the versions of a package newest first: the versions the format ranks by their key, then the strings it does not rank,
// newest first by their time (api-and-ui.md Q-API-431).
func order(units []Unit) []Unit {
	out := append([]Unit(nil), units...)
	sort.SliceStable(out, func(i, j int) bool {
		a, b := out[i], out[j]
		if a.ranked() != b.ranked() {
			return a.ranked()
		}
		if a.ranked() {
			if c := bytes.Compare(a.SortKey, b.SortKey); c != 0 {
				return c > 0
			}
		}
		if !a.Created.Equal(b.Created) {
			return a.Created.After(b.Created)
		}
		return a.id() > b.id()
	})
	return out
}

// latest is the package's latest version in the sense of the screens: its highest release, else its highest pre-release, else the
// newest string the format does not rank. units are in [order].
func latest(units []Unit) int64 {
	for _, u := range units {
		if u.ranked() && !u.Prerelease {
			return u.id()
		}
	}
	for _, u := range units {
		if u.ranked() {
			return u.id()
		}
	}
	if len(units) > 0 {
		return units[0].id()
	}
	return 0
}

// line is a unit's release line as the format names it.
type line struct {
	ok                  bool
	major, minor, patch string
	name                string
}

// matched is what the rule's conditions and patterns select of a package's versions (in [order]) before any protection: every given
// condition holds, and the version is not among the newest N of keepNewest.
func (e eval) matched(ordered []Unit) []Unit {
	var lineSel map[int64]bool
	if e.cond.lines() {
		lineSel = e.lineSelection(ordered)
	}
	var out []Unit
	for i, u := range ordered {
		if i < e.cond.KeepNewest || !e.dateConditions(u, false) || (lineSel != nil && !lineSel[u.id()]) {
			continue
		}
		out = append(out, u)
	}
	return out
}

// matches is what the rule matches of a package's units, newest first, and the id of its latest version, 0 where the unit is a revision:
// a version's newest revision is never matched, so the latest version keeps it and needs no protection of its own.
func (e eval) matches(units []Unit) ([]Unit, int64) {
	if e.cond.revisions() {
		return e.matchedRevisions(units), 0
	}
	ordered := order(units)
	return e.matched(ordered), latest(ordered)
}

// Package selects of the live versions of one package (none withheld) the ones the rule selects, newest first, and returns the
// versions it matched but kept with why (Q-STOR-790). protected are the reasons the format protects versions by (by version), kept
// the ids a person kept against the rule. The latest version, the protected and the kept are never selected; the newest N of
// keepNewest are not matched at all.
func (e eval) Package(units []Unit, protected map[string][]Reason, kept map[int64]bool) (sel []Unit, held []Held) {
	matched, top := e.matches(units)
	for _, u := range matched {
		var why []Reason
		if u.id() == top {
			why = append(why, Reason{Kind: ReasonLatest})
		}
		if kept[u.id()] {
			why = append(why, Reason{Kind: ReasonException})
		}
		why = append(why, protected[u.Version]...)
		if len(why) > 0 {
			held = append(held, Held{Unit: u, Reasons: why})
			continue
		}
		sel = append(sel, u)
	}
	return sel, held
}

// Withheld returns the withheld versions of one package the rule matches, each held for being withheld (and for a person's exception
// and the format's protections that name it too). A withheld version has no place among what the format serves, so it is matched in the
// order of every version of the package, the withheld included (Q-STOR-791); the live versions' selection is [eval.Package]'s alone.
func (e eval) Withheld(units []Unit, withheld map[int64]bool, protected map[string][]Reason, kept map[int64]bool) []Held {
	var out []Held
	matched, _ := e.matches(units)
	for _, u := range matched {
		if !withheld[u.version()] {
			continue
		}
		why := []Reason{{Kind: ReasonWithheld}}
		if kept[u.id()] {
			why = append(why, Reason{Kind: ReasonException})
		}
		out = append(out, Held{Unit: u, Reasons: append(why, protected[u.Version]...)})
	}
	return out
}

// lineSelection decides the conditions of release lines over a package's versions (in [order]): the ids both given conditions select.
// Per line, the line's latest release (else its latest version) is the reference: "not in the current major" selects the versions of a
// lower major, "older patch of an older minor" in every major.minor below the reference's every version but that minor's highest.
func (e eval) lineSelection(ordered []Unit) map[int64]bool {
	lines := make([]line, len(ordered))
	ref := map[string]int{} // line name -> index of its reference in ordered
	for i, u := range ordered {
		maj, min, pat, name, ok := e.fmt.VersionLine(u.Version)
		ok = ok && digits(maj) && digits(min) && digits(pat)
		lines[i] = line{ok: ok, major: maj, minor: min, patch: pat, name: name}
		if !ok {
			continue
		}
		if j, seen := ref[name]; !seen || (ordered[j].Prerelease && !u.Prerelease) {
			ref[name] = i
		}
	}
	out := map[int64]bool{}
	highest := map[string]bool{} // line + major.minor groups whose highest version was seen
	for i, u := range ordered {
		l := lines[i]
		if !l.ok {
			continue
		}
		r := lines[ref[l.name]]
		sel := true
		if e.cond.NotInCurrentMajor && numCmp(l.major, r.major) >= 0 {
			sel = false
		}
		if e.cond.OlderPatchOfOlderMinor {
			group := l.name + "\x00" + trim0(l.major) + "." + trim0(l.minor)
			below := numCmp(l.major, r.major) < 0 || (numCmp(l.major, r.major) == 0 && numCmp(l.minor, r.minor) < 0)
			first := !highest[group]
			highest[group] = true
			if !below || first {
				sel = false
			}
		}
		if sel {
			out[u.id()] = true
		}
	}
	return out
}

// digits reports whether s is a non-empty run of ASCII digits.
func digits(s string) bool {
	if s == "" {
		return false
	}
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return true
}

func trim0(s string) string {
	t := strings.TrimLeft(s, "0")
	if t == "" {
		return "0"
	}
	return t
}

// numCmp compares two runs of digits as numbers.
func numCmp(a, b string) int {
	a, b = trim0(a), trim0(b)
	if len(a) != len(b) {
		if len(a) < len(b) {
			return -1
		}
		return 1
	}
	return strings.Compare(a, b)
}
