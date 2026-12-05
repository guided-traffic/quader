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
	// Protected returns the versions of one package (normalized name) of the repository the format never lets a rule remove
	// (formats.CleanupProtector): npm's dist-tag targets, Debian's newest per suite. The engine asks it before it selects and again
	// after it took the package's row lock.
	Protected(ctx context.Context, repo repository.Repository, name string) (map[string]bool, error)
	// Withheld returns the ids of the versions of the repository the format does not serve (ViewAdapter.Withheld): a version a
	// restore's replay withheld is the administrator's (R-HA-054), never a rule's candidate.
	Withheld(ctx context.Context, repo string) (map[int64]bool, error)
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
func (NoFormat) Protected(context.Context, repository.Repository, string) (map[string]bool, error) {
	return nil, nil
}

// Withheld implements [Format].
func (NoFormat) Withheld(context.Context, string) (map[int64]bool, error) { return nil, nil }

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
}

// id is the unit's id: the version's, or the file's.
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

// Files selects of files (a format whose unit is the file) the ones the rule selects, keeping their order. kept are the ids a person
// kept against the rule.
func (e eval) Files(units []Unit, kept map[int64]bool) []Unit {
	var out []Unit
	for _, u := range units {
		if !kept[u.id()] && e.dateConditions(u, true) {
			out = append(out, u)
		}
	}
	return out
}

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

// Package selects of the live versions of one package (none withheld) the ones the rule selects, newest first. protected are the
// versions the format protects (by version), kept the ids a person kept against the rule. The latest version, the newest N of
// KeepNewest, the protected and the kept are never selected.
func (e eval) Package(units []Unit, protected map[string]bool, kept map[int64]bool) []Unit {
	ordered := order(units)
	never := map[int64]bool{latest(ordered): true}
	for i, u := range ordered {
		if i < e.cond.KeepNewest || protected[u.Version] || kept[u.id()] {
			never[u.id()] = true
		}
	}
	var lineSel map[int64]bool
	if e.cond.lines() {
		lineSel = e.lineSelection(ordered)
	}
	var out []Unit
	for _, u := range ordered {
		if never[u.id()] || !e.dateConditions(u, false) {
			continue
		}
		if lineSel != nil && !lineSel[u.id()] {
			continue
		}
		out = append(out, u)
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
