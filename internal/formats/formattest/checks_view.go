package formattest

import (
	"bytes"
	"context"
	"slices"
	"strings"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/versionkey"
)

// junkVersion is a string that is no version of any format the kit knows; the contract of
// ViewAdapter.Compare sorts it before every version.
const junkVersion = "\x00?! not a version"

// view is check 11: the format's view adapter keeps its contract (R-ARCH-008, R-API-029, R-EP-016).
// Compare is a total order on the sample versions; Withheld and Stored answer an empty repository and
// an unknown package without an error, and, over the seeded package, Stored lists exactly the
// versions the repository serves, newest arrival first, within its limit, with tags only when asked.
// A version is a pre-release by the view adapter's number or by the flag of its data the format
// declares (catalog.Facts.PrereleaseFlag), and its stored flag says exactly that (Q-ARCH-1507).
func (r *run) view() {
	a := r.f.View()
	if a == nil {
		r.failf("the format has no view adapter and the check is not skipped")
		return
	}
	v := r.fx.View
	if v == nil || len(v.Versions) < 3 {
		r.failf("the fixture has no View sample of at least three versions")
		return
	}
	for i, x := range v.Versions {
		if slices.Contains(v.Versions[:i], x) {
			r.failf("the sample version %q is given twice", x)
		}
	}
	r.viewCompare(a, v.Versions)
	r.viewSortKey(a, v.Versions)
	r.viewKeyLength(a, v)
	r.viewPrerelease(a, v)
	r.viewLines(a, v)
	r.viewRanges(v)
	r.viewRuns(a, v)
	r.viewEmpty(a)
	if v.Seed == nil {
		r.failf("the View fixture has no Seed: Stored cannot be checked over a package")
		return
	}
	r.viewStored(a, v)
}

func sign(n int) int {
	switch {
	case n < 0:
		return -1
	case n > 0:
		return 1
	}
	return 0
}

// viewCompare checks that Compare is a total order over the sample: reflexive, antisymmetric,
// transitive, never equal for two different versions, and a string that is no version sorts first.
func (r *run) viewCompare(a formats.ViewAdapter, vs []string) {
	for _, x := range vs {
		if c := a.Compare(x, x); c != 0 {
			r.failf("Compare(%q, %q) = %d: equal strings compare equal", x, x, c)
		}
		if c := a.Compare(junkVersion, x); c >= 0 {
			r.failf("Compare(%q, %q) = %d: a string that is no version sorts before every version", junkVersion, x, c)
		}
		if c := a.Compare(x, junkVersion); c <= 0 {
			r.failf("Compare(%q, %q) = %d: a string that is no version sorts before every version", x, junkVersion, c)
		}
	}
	for _, x := range vs {
		for _, y := range vs {
			if x == y {
				continue
			}
			cxy, cyx := sign(a.Compare(x, y)), sign(a.Compare(y, x))
			switch {
			case cxy == 0:
				r.failf("Compare(%q, %q) = 0: two different versions are ordered, the order is total", x, y)
			case cxy != -cyx:
				r.failf("Compare(%q, %q) and Compare(%q, %q) disagree (%d, %d): the order is not antisymmetric", x, y, y, x, cxy, cyx)
			}
		}
	}
	for _, x := range vs {
		for _, y := range vs {
			for _, z := range vs {
				if a.Compare(x, y) < 0 && a.Compare(y, z) < 0 && a.Compare(x, z) >= 0 {
					r.failf("%q < %q < %q, but Compare(%q, %q) = %d: the order is not transitive", x, y, z, x, z, a.Compare(x, z))
				}
			}
		}
	}
}

// viewSortKey checks that the stored sort key orders the sample and a string that is no version as Compare does (Q-API-429):
// bytes.Compare of two keys has the sign of Compare where Compare is not zero, and two different strings have two keys.
func (r *run) viewSortKey(a formats.ViewAdapter, vs []string) {
	all := append([]string{junkVersion}, vs...)
	for _, x := range all {
		for _, y := range all {
			if x == y {
				continue
			}
			kx, ky := a.SortKey(x), a.SortKey(y)
			if bytes.Equal(kx, ky) {
				r.failf("SortKey(%q) and SortKey(%q) are one key: two different strings have two keys", x, y)
				continue
			}
			if c := sign(a.Compare(x, y)); c != 0 && sign(bytes.Compare(kx, ky)) != c {
				r.failf("SortKey(%q) and SortKey(%q) do not order as Compare = %d: bytes.Compare of the keys has the sign of Compare", x, y, c)
			}
		}
	}
}

// viewKeyLength checks that the sort key of every version the format stores fits the column and its indexes (Q-API-109820): the key of
// the fixture's LongestVersion, else of each version of up to 1,024 bytes the format ranks that begins with a sample version or with
// nothing and goes on with one of tokens. A string the format does not rank has its own bytes as its key.
func (r *run) viewKeyLength(a formats.ViewAdapter, v *ViewFixture) {
	check := func(x string) bool {
		k := a.SortKey(x)
		if len(k) == 0 || k[0] != versionkey.Version || len(k) <= versionkey.MaxBytes {
			return true
		}
		r.failf("the sort key of a version of %d bytes (%.20q…) has %d bytes, more than versionkey.MaxBytes = %d: bound the length of a version, or name the longest one the format's checks take in the View fixture (LongestVersion)",
			len(x), x, len(k), versionkey.MaxBytes)
		return false
	}
	if x := v.LongestVersion; x != "" {
		if k := a.SortKey(x); len(k) == 0 || k[0] != versionkey.Version {
			r.failf("the View fixture's LongestVersion (%.20q…) is no version the format ranks", x)
		}
		check(x)
		return
	}
	// The densest tokens of the formats' grammars: their keys take the most bytes for each byte of the version.
	tokens := []string{"1", "a", ".1", ".a", "-a", "-1", "1a", "a1", "-1a", ".1a", ".a1", "+1", "+a", "_1", "_p", "~a", "^1", "~1a", "1.a-"}
	for _, start := range append([]string{""}, v.Versions...) {
		for _, token := range tokens {
			for _, n := range []int{64, 128, 255, 256, 512, 1024} {
				if len(start) < n && !check(start+strings.Repeat(token, (n-len(start))/len(token))) {
					return
				}
			}
		}
	}
}

// viewPrerelease checks that the format says which of its versions is a pre-release beside its order (Q-API-433): the fixture names
// the sample's pre-releases or why the format has none, Prerelease answers exactly that over the sample, a pre-release is a version the
// format ranks, and a string that is no version is none.
func (r *run) viewPrerelease(a formats.ViewAdapter, v *ViewFixture) {
	switch {
	case len(v.Prereleases) == 0 && v.NoPrereleases == "":
		r.failf("the View fixture names neither the sample's pre-releases (Prereleases) nor why the format has none (NoPrereleases)")
		return
	case len(v.Prereleases) > 0 && v.NoPrereleases != "":
		r.failf("the View fixture names pre-releases and a reason the format has none")
		return
	}
	for _, p := range v.Prereleases {
		if !slices.Contains(v.Versions, p) {
			r.failf("the pre-release %q is not one of the sample's versions", p)
		}
	}
	for _, x := range v.Versions {
		want := slices.Contains(v.Prereleases, x)
		if got := a.Prerelease(x); got != want {
			r.failf("Prerelease(%q) = %v, the fixture says %v", x, got, want)
		}
		if k := a.SortKey(x); want && (len(k) == 0 || k[0] != versionkey.Version) {
			r.failf("the pre-release %q is no version the format ranks: a pre-release has a place in the order of the versions", x)
		}
	}
	if a.Prerelease(junkVersion) {
		r.failf("Prerelease(%q) = true: a string that is no version is no pre-release", junkVersion)
	}
	flag := r.d.PrereleaseFlag
	switch {
	case flag != "" && len(v.Flagged) == 0:
		r.failf("the format flags pre-releases by %s and the View fixture seeds no Flagged version", flag)
	case flag == "" && len(v.Flagged) > 0:
		r.failf("the View fixture seeds Flagged versions and the format declares no PrereleaseFlag (catalog.Facts, Q-ARCH-1507)")
	}
	for _, x := range v.Flagged {
		if !slices.Contains(v.Versions, x) || a.Prerelease(x) {
			r.failf("the Flagged version %q is not one of the sample's versions whose number is no pre-release", x)
		}
	}
}

// viewStoredFlags holds the stored pre-release flag of every seeded version to the fixture (Q-API-433, Q-ARCH-1507): the host writes the
// view adapter's answer or the flag of the version's data (formats.NewVersion.Prerelease), which the lists read. A format whose number
// alone says it sets no flag of its own; a format that declares PrereleaseFlag sets it on the Flagged versions and on no other.
func (r *run) viewStoredFlags(h *Host, v *ViewFixture) {
	for _, sv := range h.StoredVersions() {
		if sv.Package != v.Package || !slices.Contains(v.Versions, sv.Version) {
			continue
		}
		want := slices.Contains(v.Prereleases, sv.Version) || slices.Contains(v.Flagged, sv.Version)
		if sv.Prerelease != want {
			r.failf("the stored pre-release flag of %s %s is %v, want %v: the host stores the view adapter's answer or the flag of the "+
				"version's data the format declares (formats.NewVersion.Prerelease)", v.Package, sv.Version, sv.Prerelease, want)
		}
	}
}

// viewLines checks that the format declares its version line or why it has none (storage.md R-STOR-038, ADR-331): the fixture names the
// line of every sample version or the reason, exactly as the format implements formats.VersionLiner or does not; the format reads
// exactly those lines; a number is decimal digits without a leading zero; a version in no line has empty parts and a string that is no
// version is in none; and within one line the order of the major and minor numbers is never against the format's Compare.
func (r *run) viewLines(a formats.ViewAdapter, v *ViewFixture) {
	vl := formats.CapabilitiesOf(r.f).VersionLine
	switch {
	case vl == nil && (v.NoVersionLine == "" || len(v.Lines) > 0):
		r.failf("the format has no VersionLine: the View fixture names why (NoVersionLine) and no Lines")
		return
	case vl == nil:
		return
	case v.NoVersionLine != "" || len(v.Lines) != len(v.Versions):
		r.failf("the format has a VersionLine: the View fixture names the Lines of all %d sample versions and no NoVersionLine", len(v.Versions))
		return
	}
	got := map[string]Line{}
	for _, x := range v.Versions {
		want, named := v.Lines[x]
		if !named {
			r.failf("the View fixture names no line for the sample version %q", x)
			continue
		}
		major, minor, patch, line, ok := vl.VersionLine(x)
		l := Line{Major: major, Minor: minor, Patch: patch, Line: line}
		switch {
		case !ok && l != (Line{}):
			r.failf("VersionLine(%q) = %+v and not ok: a version in no line has empty parts", x, l)
		case ok && (!decimal(major) || !decimal(minor) || !decimal(patch)):
			r.failf("VersionLine(%q) = %+v: a number is decimal digits without a leading zero", x, l)
		case l != want:
			r.failf("VersionLine(%q) = %+v, ok %v; the fixture says %+v", x, l, ok, want)
		}
		if ok {
			got[x] = l
		}
	}
	if _, _, _, _, ok := vl.VersionLine(junkVersion); ok {
		r.failf("VersionLine(%q) is ok: a string that is no version is in no line", junkVersion)
	}
	for x, lx := range got {
		for y, ly := range got {
			if lx.Line == ly.Line && numberLess(lx, ly) && a.Compare(x, y) >= 0 {
				r.failf("%q has a lower major or minor than %q in one line, but Compare(%q, %q) = %d", x, y, x, y, a.Compare(x, y))
			}
		}
	}
}

// viewRanges checks that the format declares how its client reads a dependency's range or why its versions name no dependencies
// (api-and-ui.md R-API-086, Q-API-490): the fixture names cases or the reason, exactly as the format implements
// formats.DependencyRanges or does not; the cases hold one of each verdict and the range "" (a dependency without one), and the format
// answers each as the fixture says.
func (r *run) viewRanges(v *ViewFixture) {
	dr := formats.CapabilitiesOf(r.f).DependencyRanges
	switch {
	case dr == nil && (v.NoDependencies == "" || len(v.Ranges) > 0):
		r.failf("the format has no DependencyRanges: the View fixture names why its versions name no dependencies (NoDependencies) and no Ranges")
		return
	case dr == nil:
		return
	case v.NoDependencies != "" || len(v.Ranges) == 0:
		r.failf("the format has DependencyRanges: the View fixture names its Ranges and no NoDependencies")
		return
	}
	seen := map[formats.RangeVerdict]bool{}
	empty := false
	for _, c := range v.Ranges {
		seen[c.Want] = true
		empty = empty || c.Range == ""
		if got := dr.RangeHolds(c.Range, c.Version); got != c.Want {
			r.failf("RangeHolds(%q, %q) = %v; the fixture says %v", c.Range, c.Version, got, c.Want)
		}
	}
	for _, w := range []formats.RangeVerdict{formats.RangeHolds, formats.RangeOutside, formats.RangeUnknown} {
		if !seen[w] {
			r.failf("the View fixture's Ranges have no case answered %v: one of each verdict says how the format reads a range", w)
		}
	}
	if !empty {
		r.failf(`the View fixture's Ranges have no case of the range "": a dependency without a range is answered too`)
	}
}

// runFields is what the version's page asks for.
const runFields = formats.ViewSummary | formats.ViewDetails | formats.ViewFacts

// viewRuns checks that the format says what its packages run on the machine that installs or builds them (api-and-ui.md R-UI-221): the
// fixture names cases, one of which runs something, or why the format's packages run nothing, never both; Describe answers each case
// exactly, with kinds the contract knows, each named once. A format that runs nothing is held to it over the seeded package (viewStored).
func (r *run) viewRuns(a formats.ViewAdapter, v *ViewFixture) {
	switch {
	case v.RunsNothing == "" && len(v.Runs) == 0:
		r.failf("the View fixture says neither what the format's packages run when they are installed or built (Runs) nor why they run nothing (RunsNothing)")
		return
	case v.RunsNothing != "" && len(v.Runs) > 0:
		r.failf("the View fixture names Runs and a reason the format's packages run nothing")
		return
	case v.RunsNothing != "":
		return
	}
	runs := false
	for _, c := range v.Runs {
		runs = runs || len(c.Want) > 0
		got, err := a.Describe(context.Background(), c.Ports, []formats.ViewVersion{c.Version}, runFields, func(string) bool { return true })
		if err != nil {
			r.failf("Describe of the case %q: %v", c.Name, err)
			continue
		}
		r.runKinds(c.Name, got[c.Version.ID].Runs)
		if !sameRuns(got[c.Version.ID].Runs, c.Want) {
			r.failf("Describe of the case %q says it runs %+v; the fixture says %+v", c.Name, got[c.Version.ID].Runs, c.Want)
		}
	}
	if !runs {
		r.failf("no case of the View fixture's Runs runs anything: a format whose packages run nothing says why (RunsNothing)")
	}
}

// runKinds checks that every kind is one of the contract's and named once: the page has one sentence for each.
func (r *run) runKinds(name string, runs []formats.Run) {
	seen := map[formats.RunKind]bool{}
	for _, x := range runs {
		if !slices.Contains(formats.RunKinds(), x.Kind) {
			r.failf("%s: the kind %q is not one of formats.RunKinds", name, x.Kind)
		}
		if seen[x.Kind] {
			r.failf("%s: the kind %q is named twice", name, x.Kind)
		}
		seen[x.Kind] = true
		if slices.Contains(x.Names, "") {
			r.failf("%s: a name of the kind %q is empty", name, x.Kind)
		}
	}
}

// sameRuns compares two answers; not known (nil) and nothing (empty) are two answers.
func sameRuns(a, b []formats.Run) bool {
	return (a == nil) == (b == nil) && slices.EqualFunc(a, b, func(x, y formats.Run) bool {
		return x.Kind == y.Kind && slices.Equal(x.Names, y.Names)
	})
}

// viewRunsNothing holds a format that names a reason its packages run nothing to it over the seeded package: no version says it runs
// something.
func (r *run) viewRunsNothing(a formats.ViewAdapter, h *Host, v *ViewFixture) {
	if v.RunsNothing == "" {
		return
	}
	stored, _, err := h.Packages().Versions(context.Background(), h.Ref(), v.Package)
	if err != nil {
		r.failf("the versions of the seeded package could not be read for what they run: %v", err)
		return
	}
	vs := make([]formats.ViewVersion, 0, len(stored))
	for _, s := range stored {
		vs = append(vs, formats.ViewVersion{ID: s.ID, Repo: h.Ref(), Package: v.Package, Version: s.Version})
	}
	got, err := a.Describe(context.Background(), h, vs, runFields, func(string) bool { return true })
	if err != nil {
		r.failf("Describe of the seeded package: %v", err)
		return
	}
	for id, d := range got {
		if len(d.Runs) > 0 {
			r.failf("the version id %d says it runs %+v, and the View fixture says the format's packages run nothing", id, d.Runs)
		}
	}
}

// decimal reports whether s is decimal digits without a leading zero.
func decimal(s string) bool {
	if s == "" || (len(s) > 1 && s[0] == '0') {
		return false
	}
	return strings.Trim(s, "0123456789") == ""
}

// numberLess reports whether a's major and minor are below b's.
func numberLess(a, b Line) bool {
	if c := compareDecimal(a.Major, b.Major); c != 0 {
		return c < 0
	}
	return compareDecimal(a.Minor, b.Minor) < 0
}

// compareDecimal orders two decimal numbers without leading zeros.
func compareDecimal(a, b string) int {
	if len(a) != len(b) {
		return len(a) - len(b)
	}
	return strings.Compare(a, b)
}

// viewEmpty checks Withheld and Stored over an empty repository of every class the format lists for
// them: no error, nothing listed.
func (r *run) viewEmpty(a formats.ViewAdapter) {
	ctx := context.Background()
	for _, class := range []formats.Class{formats.Local, formats.Remote} {
		if !r.supports(class) {
			continue
		}
		h := r.host(class)
		ids, err := a.Withheld(ctx, h, []string{h.Ref().Name.String()})
		if err != nil || len(ids) != 0 {
			r.failf("Withheld over an empty %s repository = %v, %v, want nothing and no error", class, ids, err)
		}
		if ids, err = a.Withheld(ctx, h, nil); err != nil || len(ids) != 0 {
			r.failf("Withheld over no repository = %v, %v, want nothing and no error", ids, err)
		}
		for _, tags := range []bool{false, true} {
			st, err := a.Stored(ctx, h, formats.StoredQuery{Repo: h.Ref(), Package: r.unknownPackage(), Limit: 10, Tags: tags})
			if err != nil || len(st.Versions) != 0 || len(st.Tags) != 0 {
				r.failf("Stored of a package an empty %s repository does not hold (tags %v) = %+v, %v, want the empty answer and no error", class, tags, st, err)
			}
		}
	}
}

func (r *run) supports(class formats.Class) bool { return slices.Contains(r.d.Classes, class) }

// unknownPackage is a package no repository of the check holds: the name the View fixture seeds, asked
// on a host nothing was seeded on. A name of another shape could break a format's name rule.
func (r *run) unknownPackage() string { return r.fx.View.Package }

// viewStored seeds the package in a local repository, or in a remote one for a format without the class local (Hugging Face), and
// checks what Stored lists.
func (r *run) viewStored(a formats.ViewAdapter, v *ViewFixture) {
	ctx := context.Background()
	class := formats.Local
	if !r.supports(formats.Local) {
		class = formats.Remote
	}
	if !r.supports(class) {
		r.failf("the View fixture seeds a local or a remote repository and the format has neither class")
		return
	}
	h := r.host(class)
	if err := v.Seed(h); err != nil {
		r.failf("the View fixture could not seed %q: %v", v.Package, err)
		return
	}
	r.viewStoredFlags(h, v)
	ask := func(limit int, tags bool) (formats.Stored, bool) {
		st, err := a.Stored(ctx, h, formats.StoredQuery{Repo: h.Ref(), Package: v.Package, Limit: limit, Tags: tags})
		if err != nil {
			r.failf("Stored(limit %d, tags %v) of the seeded package: %v", limit, tags, err)
			return st, false
		}
		return st, true
	}
	st, ok := ask(len(v.Versions)+10, false)
	if !ok {
		return
	}
	// Seed stores Versions in this order, so the newest arrival is the last one.
	newest := slices.Clone(v.Versions)
	slices.Reverse(newest)
	if !slices.Equal(st.Versions, newest) {
		r.failf("Stored lists %v, want the versions the repository serves, newest arrival first: %v", st.Versions, newest)
	}
	if len(st.Tags) != 0 {
		r.failf("Stored returned the tags %v although the query did not ask for them", st.Tags)
	}
	if two, ok := ask(2, false); ok && !slices.Equal(two.Versions, newest[:2]) {
		r.failf("Stored with a limit of 2 lists %v, want the two newest: %v", two.Versions, newest[:2])
	}
	if zero, ok := ask(0, false); ok && len(zero.Versions) != 0 {
		r.failf("Stored with a limit of 0 lists %v", zero.Versions)
	}
	if withTags, ok := ask(len(v.Versions)+10, true); ok {
		for tag, target := range withTags.Tags {
			if !slices.Contains(v.Versions, target) {
				r.failf("the tag %q points to %q, which the repository does not serve", tag, target)
			}
		}
		if !slices.Equal(withTags.Versions, newest) {
			r.failf("Stored with tags lists %v, want %v", withTags.Versions, newest)
		}
	}
	ids, err := a.Withheld(ctx, h, []string{h.Ref().Name.String()})
	if err != nil || len(ids) != 0 {
		r.failf("Withheld over a repository whose versions are all served = %v, %v, want nothing and no error", ids, err)
	}
	r.viewSizes(h, v)
	r.viewLatest(h, v)
	r.viewRunsNothing(a, h, v)
}

// viewLatest checks the optional ViewLatestNamer of a format that has one (ADR-370): over the seeded package it answers in one call,
// only for the id it was asked for, with versions that are no empty string and named once each; it answers nothing, without an error,
// when asked for nothing. Which version it names is the format's own tests' (a named version the repository does not hold is the core's
// to pass over).
func (r *run) viewLatest(h *Host, v *ViewFixture) {
	ln := formats.CapabilitiesOf(r.f).ViewLatest
	if ln == nil {
		return
	}
	ctx := context.Background()
	rows, _, err := h.Packages().Versions(ctx, h.Ref(), v.Package)
	if err != nil || len(rows) == 0 {
		r.failf("the versions of the seeded package could not be read for ViewLatest: %d rows, %v", len(rows), err)
		return
	}
	asked := formats.ViewVersion{ID: rows[0].ID, Repo: h.Ref(), Package: v.Package, Version: rows[0].Version}
	got, err := ln.ViewLatest(ctx, h, []formats.ViewVersion{asked})
	if err != nil {
		r.failf("ViewLatest of the seeded package: %v", err)
		return
	}
	for id, named := range got {
		if id != asked.ID {
			r.failf("ViewLatest answered for the version id %d, which it was not asked for", id)
		}
		seen := map[string]bool{}
		for _, n := range named {
			if n == "" || seen[n] {
				r.failf("ViewLatest named %q for the version id %d: every named version is a version, named once", named, id)
			}
			seen[n] = true
		}
	}
	if none, err := ln.ViewLatest(ctx, h, nil); err != nil || len(none) != 0 {
		r.failf("ViewLatest of no version = %v, %v, want nothing and no error", none, err)
	}
}

// viewSizes checks the optional ViewSizer of a format that has one (ADR-177): over the seeded package it answers in one call, only
// for the ids it was asked for, with sizes that are not negative and, when not known, no number (ADR-205); it answers nothing, without
// an error, when asked for nothing.
func (r *run) viewSizes(h *Host, v *ViewFixture) {
	z := formats.CapabilitiesOf(r.f).ViewSizer
	if z == nil {
		return
	}
	ctx := context.Background()
	rows, _, err := h.Packages().Versions(ctx, h.Ref(), v.Package)
	if err != nil || len(rows) < 2 {
		r.failf("the versions of the seeded package could not be read for ViewSizes: %d rows, %v", len(rows), err)
		return
	}
	asked := make([]formats.ViewVersion, 0, len(rows))
	for _, row := range rows {
		asked = append(asked, formats.ViewVersion{ID: row.ID, Repo: h.Ref(), Package: v.Package, Version: row.Version})
	}
	// Ask for all but one: the answer holds no id that was not asked for.
	subset := asked[1:]
	got, err := z.ViewSizes(ctx, h, subset)
	if err != nil {
		r.failf("ViewSizes of the seeded package: %v", err)
		return
	}
	for id, n := range got {
		if !slices.ContainsFunc(subset, func(x formats.ViewVersion) bool { return x.ID == id }) {
			r.failf("ViewSizes answered for the version id %d, which it was not asked for", id)
		}
		if n.Bytes < 0 {
			r.failf("ViewSizes answered %d for the version id %d: a size is not negative", n.Bytes, id)
		}
		if n.Unknown && (n.Bytes != 0 || n.Partial) {
			// A size that is not known is no number and no part of one (R-API-080).
			r.failf("ViewSizes answered %+v for the version id %d: a size that is not known has no bytes and is not partial", n, id)
		}
	}
	if none, err := z.ViewSizes(ctx, h, nil); err != nil || len(none) != 0 {
		r.failf("ViewSizes of no version = %v, %v, want nothing and no error", none, err)
	}
}
