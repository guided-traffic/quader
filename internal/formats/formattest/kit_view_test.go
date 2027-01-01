package formattest_test

import (
	"context"
	"errors"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/formattest"
	"github.com/guided-traffic/quader/internal/formats/formattest/testformat"
	"github.com/guided-traffic/quader/internal/formats/versionkey"
)

// memView is a view adapter over a list the fixture's Seed fills: versions are ordered by a number
// ("1.2" < "1.10"), the order a defect can break, and arrive in the order Seed stores them. Each flag
// breaks one rule of ViewAdapter.
type memView struct {
	arrived []string
	flags   map[string]bool
	runs    []formats.Run // what every version runs
}

func num(v string) int {
	n, _ := strconv.Atoi(strings.ReplaceAll(v, ".", ""))
	return n
}

func (m *memView) Compare(a, b string) int {
	switch {
	case m.flags["all-equal"]:
		return 0
	case m.flags["cyclic"]:
		// 3 beats 1 beats 2 beats 3: antisymmetric and not transitive.
		if a == b {
			return 0
		}
		next := map[string]string{"1": "2", "2": "3", "3": "1"}
		if next[a] == b {
			return -1
		}
		return 1
	case m.flags["junk-last"] && num(a) == 0:
		return 1
	}
	_, an := strconv.Atoi(strings.ReplaceAll(a, ".", ""))
	_, bn := strconv.Atoi(strings.ReplaceAll(b, ".", ""))
	switch {
	case an != nil && bn != nil:
		return strings.Compare(a, b)
	case an != nil:
		return -1
	case bn != nil:
		return 1
	}
	return num(a) - num(b)
}

// SortKey is the key of Compare's order: the number of the version, or a string that is no version first.
func (m *memView) SortKey(v string) []byte {
	switch {
	case m.flags["key-one"]:
		return []byte{1}
	case m.flags["key-reversed"]:
		return versionkey.Of([]byte{byte(255 - num(v))}, true, v) //nolint:gosec // the sample's numbers are below 256
	}
	if m.flags["key-long"] && len(v) > 8 && strings.Trim(v, "0123456789.") == "" {
		return versionkey.Of(make([]byte, versionkey.MaxBytes), true, v)
	}
	_, err := strconv.Atoi(strings.ReplaceAll(v, ".", ""))
	return versionkey.Of([]byte{byte(num(v))}, err == nil, v) //nolint:gosec // the sample's numbers are below 256
}

// Prerelease calls the version 1 a pre-release, as the fixture says.
func (m *memView) Prerelease(v string) bool {
	switch {
	case m.flags["pre-none"]:
		return false
	case m.flags["pre-junk"]:
		return v == "1" || num(v) == 0
	}
	return v == "1"
}

func (m *memView) Describe(_ context.Context, _ formats.DataPorts, vs []formats.ViewVersion, _ formats.ViewFields, _ func(string) bool) (map[formats.VersionID]formats.ViewData, error) {
	out := map[formats.VersionID]formats.ViewData{}
	for _, v := range vs {
		out[v.ID] = formats.ViewData{Runs: m.runs}
	}
	return out, nil
}

func (m *memView) Find(context.Context, formats.DataPorts, formats.ViewFind, int) ([]formats.VersionID, error) {
	return nil, nil
}

func (m *memView) Withheld(_ context.Context, _ formats.DataPorts, repos []string) ([]formats.VersionID, error) {
	if m.flags["withheld-fails"] && len(repos) == 0 {
		return nil, errors.New("no repositories")
	}
	if m.flags["withholds-served"] && len(repos) > 0 && len(m.arrived) > 0 {
		return []formats.VersionID{1}, nil
	}
	return nil, nil
}

func (m *memView) Stored(_ context.Context, _ formats.DataPorts, q formats.StoredQuery) (formats.Stored, error) {
	// Until Seed ran the repository holds nothing: the package is unknown.
	if q.Package != "view-sample" || len(m.arrived) == 0 {
		if m.flags["unknown-fails"] {
			return formats.Stored{}, errors.New("no such package")
		}
		return formats.Stored{}, nil
	}
	if q.Repo.Class != formats.Local {
		return formats.Stored{}, nil
	}
	vs := slices.Clone(m.arrived)
	slices.Reverse(vs)
	if m.flags["by-version"] {
		slices.SortFunc(vs, func(a, b string) int { return m.Compare(b, a) })
	}
	if m.flags["ignores-limit"] {
		limit := len(vs)
		q.Limit = limit
	}
	vs = vs[:min(len(vs), max(q.Limit, 0))]
	st := formats.Stored{Versions: vs}
	if (q.Tags || m.flags["tags-unasked"]) && len(vs) > 0 {
		st.Tags = map[string]string{"latest": vs[0]}
	}
	if m.flags["tag-elsewhere"] && q.Tags {
		st.Tags = map[string]string{"latest": "9.9.9"}
	}
	return st, nil
}

type viewFormat struct {
	testformat.Format
	a *memView
}

func (v viewFormat) View() formats.ViewAdapter { return v.a }

// Descriptor declares what a fetch of a version is, which a format with a package view must (R-API-079).
func (v viewFormat) Descriptor() formats.Descriptor {
	d := v.Format.Descriptor()
	d.VersionFetch = formats.FetchLeadFile
	return d
}

// viewFixture is the fixture of the test format with a view fixture and without the skip.
func viewFixture(a *memView, versions ...string) formattest.Fixture {
	fx := sharedFixture()
	fx.Skip = nil
	fx.View = &formattest.ViewFixture{
		Versions: versions, Package: "view-sample", Prereleases: []string{"1"}, NoVersionLine: "the test format has no version line",
		NoDependencies: "the test format's versions name no dependencies",
		RunsNothing:    "the test format's packages have no code",
		Seed: func(*formattest.Host) error {
			a.arrived = slices.Clone(versions)
			return nil
		},
	}
	return fx
}

// TestR_ARCH_010_Check11ViewAdapter: a conforming adapter passes, and each defect fails the check that
// is meant for it and no other (R-ARCH-008, R-API-029, R-EP-016).
func TestR_ARCH_010_Check11ViewAdapter(t *testing.T) {
	versions := []string{"2", "1", "3"} // not in version order, so a Stored that sorts by version differs
	run := func(flags ...string) formattest.Report {
		a := &memView{flags: map[string]bool{}}
		for _, f := range flags {
			a.flags[f] = true
		}
		return formattest.Evaluate(viewFormat{Format: testformat.New(), a: a}, viewFixture(a, versions...))
	}
	t.Run("R-ARCH-010 a conforming view adapter passes check 11", func(t *testing.T) {
		rep := run()
		if got := messages(rep, formattest.CheckView); got != "" {
			t.Fatalf("check 11: %s", got)
		}
		if f := rep.Failed(); len(f) != 0 {
			t.Fatalf("failed %v", f)
		}
	})
	for _, c := range []struct {
		name, flag, want string
	}{
		{"a Compare that orders nothing", "all-equal", "the order is total"},
		{"a Compare that is not transitive", "cyclic", "not transitive"},
		{"a Compare that sorts a string that is no version last", "junk-last", "sorts before every version"},
		{"a SortKey that orders the versions against Compare", "key-reversed", "the sign of Compare"},
		{"a SortKey that gives two versions one key", "key-one", "one key"},
		{"a SortKey whose key of a long version passes the column's bound", "key-long", "more than versionkey.MaxBytes"},
		{"a Stored that sorts by version and not by arrival", "by-version", "newest arrival first"},
		{"a Stored that ignores its limit", "ignores-limit", "limit of 2"},
		{"a Stored that returns tags nobody asked for", "tags-unasked", "did not ask for them"},
		{"a Stored whose tag points to a version it does not serve", "tag-elsewhere", "does not serve"},
		{"a Stored that fails for a package the repository does not hold", "unknown-fails", "does not hold"},
		{"a Withheld that fails for no repository", "withheld-fails", "Withheld over no repository"},
		{"a Withheld that lists a version the repository serves", "withholds-served", "all served"},
		{"a Prerelease that calls no version a pre-release", "pre-none", "the fixture says true"},
		{"a Prerelease that calls a string that is no version one", "pre-junk", "no version is no pre-release"},
	} {
		t.Run("R-ARCH-010 "+c.name+" fails check 11", func(t *testing.T) {
			rep := run(c.flag)
			if f := rep.Failed(); len(f) != 1 || f[0] != formattest.CheckView {
				t.Fatalf("failed %v, want only check 11", f)
			}
			if got := messages(rep, formattest.CheckView); !strings.Contains(got, c.want) {
				t.Fatalf("%q does not say %q", got, c.want)
			}
		})
	}
	t.Run("R-ARCH-010 check 11 is not skipped for a format with a view adapter", func(t *testing.T) {
		a := &memView{}
		fx := viewFixture(a, versions...)
		fx.Skip = map[formattest.Check]string{formattest.CheckView: "later"}
		rep := formattest.EvaluateChecks(viewFormat{Format: testformat.New(), a: a}, fx, formattest.CheckView)
		if got := messages(rep, formattest.CheckView); !strings.Contains(got, "has a view adapter") {
			t.Fatalf("got %q", got)
		}
	})
	t.Run("R-ARCH-010 check 11 needs the sample's pre-releases or why the format has none", func(t *testing.T) {
		check := func(prereleases []string, reason string) string {
			a := &memView{flags: map[string]bool{"pre-none": true}}
			fx := viewFixture(a, versions...)
			fx.View.Prereleases, fx.View.NoPrereleases = prereleases, reason
			return checkMessages(viewFormat{Format: testformat.New(), a: a}, fx, formattest.CheckView)
		}
		if got := check(nil, ""); !strings.Contains(got, "names neither") {
			t.Fatalf("neither: %q", got)
		}
		if got := check(nil, "the test format has none"); got != "" {
			t.Fatalf("a reason: %q", got)
		}
		if got := check([]string{"9"}, "the test format has none"); !strings.Contains(got, "and a reason") {
			t.Fatalf("both: %q", got)
		}
		if got := check([]string{"9"}, ""); !strings.Contains(got, "not one of the sample's versions") {
			t.Fatalf("a pre-release outside the sample: %q", got)
		}
	})
	t.Run("R-ARCH-010 check 11 takes the longest version a format names", func(t *testing.T) {
		check := func(longest string) string {
			a := &memView{flags: map[string]bool{"key-long": true}}
			fx := viewFixture(a, versions...)
			fx.View.LongestVersion = longest
			return checkMessages(viewFormat{Format: testformat.New(), a: a}, fx, formattest.CheckView)
		}
		if got := check("12345678"); got != "" {
			t.Fatalf("a key within the bound: %q", got)
		}
		if got := check("123456789"); !strings.Contains(got, "more than versionkey.MaxBytes") {
			t.Fatalf("a key past the bound: %q", got)
		}
		if got := check("no version"); !strings.Contains(got, "no version the format ranks") {
			t.Fatalf("a string that is no version: %q", got)
		}
	})
	t.Run("R-ARCH-010 check 11 needs a sample and a seed", func(t *testing.T) {
		a := &memView{}
		f := viewFormat{Format: testformat.New(), a: a}
		fx := sharedFixture()
		fx.Skip = nil
		if got := checkMessages(f, fx, formattest.CheckView); !strings.Contains(got, "no View sample") {
			t.Fatalf("no fixture: %q", got)
		}
		fx.View = &formattest.ViewFixture{Versions: []string{"1", "1", "2"}, Package: "view-sample"}
		got := checkMessages(f, fx, formattest.CheckView)
		if !strings.Contains(got, "given twice") || !strings.Contains(got, "no Seed") {
			t.Fatalf("duplicate and no seed: %q", got)
		}
	})
	t.Run("R-ARCH-010 a format without a view adapter and without a skip fails check 11", func(t *testing.T) {
		fx := sharedFixture()
		fx.Skip = nil
		if got := checkMessages(testformat.New(), fx, formattest.CheckView); !strings.Contains(got, "no view adapter") {
			t.Fatalf("got %q", got)
		}
	})
}

// linedFormat is a view format with the optional VersionLiner (ADR-331): a version's number is its major; each flag breaks one rule.
type linedFormat struct {
	viewFormat
	flags map[string]bool
}

func (l linedFormat) VersionLine(v string) (major, minor, patch, line string, ok bool) {
	n, err := strconv.Atoi(v)
	switch {
	case l.flags["junk-in-line"] && err != nil:
		return "0", "0", "0", "", true
	case err != nil:
		return "", "", "", "", false
	case l.flags["leading-zero"]:
		return "0" + v, "0", "0", "", true
	case l.flags["against-order"]:
		return strconv.Itoa(10 - n), "0", "0", "", true
	}
	return v, "0", "0", "", true
}

// TestR_ARCH_010_Check11VersionLine: check 11 holds a format to a declared version line (storage.md R-STOR-038, ADR-331): a format
// with a VersionLine names the line of every sample version and reads exactly it, a format without one names why, and each defect
// of a line fails the check.
func TestR_ARCH_010_Check11VersionLine(t *testing.T) {
	versions := []string{"2", "1", "3"}
	lines := map[string]formattest.Line{"1": {Major: "1", Minor: "0", Patch: "0"}, "2": {Major: "2", Minor: "0", Patch: "0"}, "3": {Major: "3", Minor: "0", Patch: "0"}}
	run := func(flags ...string) string {
		a := &memView{flags: map[string]bool{}}
		f := linedFormat{viewFormat: viewFormat{Format: testformat.New(), a: a}, flags: map[string]bool{}}
		for _, fl := range flags {
			f.flags[fl] = true
		}
		fx := viewFixture(a, versions...)
		fx.View.Lines, fx.View.NoVersionLine = lines, ""
		return checkMessages(f, fx, formattest.CheckView)
	}
	t.Run("R-ARCH-010 a conforming version line passes check 11", func(t *testing.T) {
		if got := run(); got != "" {
			t.Fatalf("check 11: %s", got)
		}
	})
	for _, c := range []struct{ name, flag, want string }{
		{"a number with a leading zero", "leading-zero", "without a leading zero"},
		{"a line against the order", "against-order", "lower major or minor"},
		{"a string that is no version in a line", "junk-in-line", "no version is in no line"},
	} {
		t.Run("R-ARCH-010 "+c.name+" fails check 11", func(t *testing.T) {
			if got := run(c.flag); !strings.Contains(got, c.want) {
				t.Fatalf("%q does not say %q", got, c.want)
			}
		})
	}
	t.Run("R-ARCH-010 check 11 needs the lines or why the format has none", func(t *testing.T) {
		a := &memView{}
		fx := viewFixture(a, versions...)
		fx.View.NoVersionLine = ""
		if got := checkMessages(viewFormat{Format: testformat.New(), a: a}, fx, formattest.CheckView); !strings.Contains(got, "names why") {
			t.Fatalf("no line, no reason: %q", got)
		}
		f := linedFormat{viewFormat: viewFormat{Format: testformat.New(), a: a}}
		fx = viewFixture(a, versions...)
		if got := checkMessages(f, fx, formattest.CheckView); !strings.Contains(got, "names the Lines") {
			t.Fatalf("a line and a reason: %q", got)
		}
	})
}

// rangedFormat is a view format with the optional DependencyRanges (R-API-086, Q-API-490): a range is the lowest version a dependency
// takes ("" any), "?" is no range; the flag reads "?" against the fixture.
type rangedFormat struct {
	viewFormat
	unknownAsOutside bool
}

func (r rangedFormat) RangeHolds(rng, v string) formats.RangeVerdict {
	switch {
	case rng == "?" && r.unknownAsOutside:
		return formats.RangeOutside
	case rng == "?":
		return formats.RangeUnknown
	case rng == "" || rng <= v:
		return formats.RangeHolds
	}
	return formats.RangeOutside
}

// TestR_API_086_Check11DependencyRanges: check 11 holds a format to how its client reads a dependency's range (Q-API-490): a format
// with DependencyRanges names cases of each verdict and of the range "" and answers each, a format without it names why its versions
// name no dependencies, and each defect fails the check. Unit, microseconds.
func TestR_API_086_Check11DependencyRanges(t *testing.T) {
	versions := []string{"2", "1", "3"}
	cases := []formattest.RangeCase{
		{Range: "1", Version: "2", Want: formats.RangeHolds},
		{Range: "3", Version: "2", Want: formats.RangeOutside},
		{Range: "?", Version: "2", Want: formats.RangeUnknown},
		{Range: "", Version: "1", Want: formats.RangeHolds},
	}
	run := func(cs []formattest.RangeCase, unknownAsOutside bool) string {
		a := &memView{flags: map[string]bool{}}
		f := rangedFormat{viewFormat: viewFormat{Format: testformat.New(), a: a}, unknownAsOutside: unknownAsOutside}
		fx := viewFixture(a, versions...)
		fx.View.Ranges, fx.View.NoDependencies = cs, ""
		return checkMessages(f, fx, formattest.CheckView)
	}
	t.Run("R-API-086 conforming ranges pass check 11", func(t *testing.T) {
		if got := run(cases, false); got != "" {
			t.Fatalf("check 11: %s", got)
		}
	})
	for _, c := range []struct {
		name             string
		cs               []formattest.RangeCase
		unknownAsOutside bool
		want             string
	}{
		{"a range read against the fixture", cases, true, `RangeHolds("?", "2")`},
		{"no case of a verdict", cases[:2], false, "no case answered unknown"},
		{`no case of the range ""`, cases[:3], false, `no case of the range ""`},
	} {
		t.Run("R-API-086 "+c.name+" fails check 11", func(t *testing.T) {
			if got := run(c.cs, c.unknownAsOutside); !strings.Contains(got, c.want) {
				t.Fatalf("%q does not say %q", got, c.want)
			}
		})
	}
	t.Run("R-API-086 check 11 needs the ranges or why the format has none", func(t *testing.T) {
		a := &memView{}
		fx := viewFixture(a, versions...)
		fx.View.NoDependencies = ""
		if got := checkMessages(viewFormat{Format: testformat.New(), a: a}, fx, formattest.CheckView); !strings.Contains(got, "NoDependencies") {
			t.Fatalf("no ranges, no reason: %q", got)
		}
		f := rangedFormat{viewFormat: viewFormat{Format: testformat.New(), a: a}}
		fx = viewFixture(a, versions...)
		if got := checkMessages(f, fx, formattest.CheckView); !strings.Contains(got, "names its Ranges") {
			t.Fatalf("ranges and a reason: %q", got)
		}
	})
}

// sizedFormat is a view format with the optional ViewSizer (ADR-177); each flag breaks one rule of it.
type sizedFormat struct {
	viewFormat
	flags map[string]bool
}

func (s sizedFormat) ViewSizes(_ context.Context, _ formats.DataPorts, vs []formats.ViewVersion) (map[formats.VersionID]formats.ViewSize, error) {
	if s.flags["sizes-fails"] && len(vs) > 0 {
		return nil, errors.New("no sizes")
	}
	out := map[formats.VersionID]formats.ViewSize{}
	if s.flags["sizes-for-none"] && len(vs) == 0 {
		out[1] = formats.ViewSize{Bytes: 5}
	}
	for i, v := range vs {
		out[v.ID] = formats.ViewSize{Bytes: 10, Partial: i == 0}
	}
	if s.flags["sizes-unasked"] && len(vs) > 0 {
		out[vs[0].ID+1000] = formats.ViewSize{Bytes: 10}
	}
	if s.flags["sizes-negative"] && len(vs) > 0 {
		out[vs[0].ID] = formats.ViewSize{Bytes: -1}
	}
	if s.flags["sizes-unknown-number"] && len(vs) > 0 {
		out[vs[0].ID] = formats.ViewSize{Bytes: 7, Unknown: true}
	}
	return out, nil
}

// TestR_ARCH_010_Check11ViewSizer: a conforming ViewSizer passes check 11, and a ViewSizer that answers for an id it was not asked
// for or with a negative size fails it (ADR-177).
func TestR_ARCH_010_Check11ViewSizer(t *testing.T) {
	versions := []string{"2", "1", "3"}
	run := func(flags ...string) formattest.Report {
		a := &memView{flags: map[string]bool{}}
		s := sizedFormat{viewFormat: viewFormat{Format: testformat.New(), a: a}, flags: map[string]bool{}}
		for _, f := range flags {
			s.flags[f] = true
		}
		fx := viewFixture(a, versions...)
		seed := fx.View.Seed
		fx.View.Seed = func(h *formattest.Host) error {
			if err := seed(h); err != nil {
				return err
			}
			return h.Seed(context.Background(), func(w formats.PackageWriter) error {
				pkg, _, err := w.EnsureLocked(context.Background(), h.Ref(), "view-sample", "view-sample")
				if err != nil {
					return err
				}
				for _, v := range versions {
					if _, err := w.InsertVersion(context.Background(), pkg, formats.NewVersion{Version: v}); err != nil {
						return err
					}
				}
				return nil
			})
		}
		return formattest.EvaluateChecks(s, fx, formattest.CheckView)
	}
	t.Run("R-ARCH-010 a conforming ViewSizer passes check 11", func(t *testing.T) {
		if got := messages(run(), formattest.CheckView); got != "" {
			t.Fatalf("check 11: %s", got)
		}
	})
	for _, c := range []struct{ name, flag, want string }{
		{"a ViewSizer that answers for an id it was not asked for", "sizes-unasked", "not asked for"},
		{"a ViewSizer that answers a negative size", "sizes-negative", "not negative"},
		{"a ViewSizer that fails for the seeded package", "sizes-fails", "ViewSizes of the seeded package"},
		{"a ViewSizer that answers when asked for nothing", "sizes-for-none", "ViewSizes of no version"},
		{"a ViewSizer that gives a number for a size it does not know (R-API-080)", "sizes-unknown-number", "not known has no bytes"},
	} {
		t.Run("R-ARCH-010 "+c.name+" fails check 11", func(t *testing.T) {
			if got := messages(run(c.flag), formattest.CheckView); !strings.Contains(got, c.want) {
				t.Fatalf("%q does not say %q", got, c.want)
			}
		})
	}
}

// flagFormat is the view format that declares a pre-release flag of its data (catalog.Facts.PrereleaseFlag), or none for "".
type flagFormat struct {
	viewFormat
	flag string
}

func (f flagFormat) Descriptor() formats.Descriptor {
	d := f.viewFormat.Descriptor()
	d.PrereleaseFlag = f.flag
	return d
}

// TestR_API_029_Check11HoldsTheStoredPrereleaseFlag: check 11 holds the stored pre-release flag of every seeded version to the one
// declaration of the format's pre-release (Q-API-433, Q-ARCH-1507): the view adapter's number, and the flag of the version's data only
// where the format declares it, on the fixture's Flagged versions. Unit, milliseconds, three versions in memory.
func TestR_API_029_Check11HoldsTheStoredPrereleaseFlag(t *testing.T) {
	versions := []string{"2", "1", "3"}
	run := func(flag string, flagged []string, seeded ...string) string {
		a := &memView{flags: map[string]bool{}}
		fx := viewFixture(a, versions...)
		fx.View.Flagged = flagged
		seed := fx.View.Seed
		fx.View.Seed = func(h *formattest.Host) error {
			if err := seed(h); err != nil {
				return err
			}
			return h.Seed(context.Background(), func(w formats.PackageWriter) error {
				pkg, _, err := w.EnsureLocked(context.Background(), h.Ref(), "view-sample", "view-sample")
				if err != nil {
					return err
				}
				for _, v := range versions {
					nv := formats.NewVersion{Version: v, Prerelease: slices.Contains(seeded, v)}
					if _, err := w.InsertVersion(context.Background(), pkg, nv); err != nil {
						return err
					}
				}
				return nil
			})
		}
		return messages(formattest.EvaluateChecks(flagFormat{viewFormat: viewFormat{Format: testformat.New(), a: a}, flag: flag}, fx,
			formattest.CheckView), formattest.CheckView)
	}
	t.Run("R-API-029 a format that flags by its data and stores the flag on its Flagged version passes", func(t *testing.T) {
		if got := run("the test flag", []string{"3"}, "3"); got != "" {
			t.Fatalf("check 11: %s", got)
		}
	})
	t.Run("R-API-029 a format whose number alone says it passes without a flag", func(t *testing.T) {
		if got := run("", nil); got != "" {
			t.Fatalf("check 11: %s", got)
		}
	})
	for _, c := range []struct {
		name, flag    string
		flagged, seed []string
		want          string
	}{
		{"a format that stores a flag it does not declare", "", nil, []string{"3"}, "stored pre-release flag of view-sample 3 is true, want false"},
		{"a format that declares a flag and does not store it", "the test flag", []string{"3"}, nil, "stored pre-release flag of view-sample 3 is false, want true"},
		{"a format that declares a flag and seeds no flagged version", "the test flag", nil, nil, "seeds no Flagged version"},
		{"a fixture with Flagged versions of a format without the flag", "", []string{"3"}, nil, "declares no PrereleaseFlag"},
		{"a Flagged version whose number is a pre-release", "the test flag", []string{"1"}, []string{"1"}, "whose number is no pre-release"},
	} {
		t.Run("R-API-029 "+c.name+" fails check 11", func(t *testing.T) {
			if got := run(c.flag, c.flagged, c.seed...); !strings.Contains(got, c.want) {
				t.Fatalf("%q does not say %q", got, c.want)
			}
		})
	}
}

// TestR_UI_221_Check11Runs: check 11 holds a format to what its packages run on the machine that installs or builds them: it names cases
// Describe answers exactly, one of which runs something, or why they run nothing, which the seeded package's versions must bear out; each
// defect fails the check. Unit, milliseconds.
func TestR_UI_221_Check11Runs(t *testing.T) {
	code := []formats.Run{{Kind: formats.RunBuildFile, Names: []string{"mix"}}}
	of := func(want []formats.Run) formattest.RunCase {
		return formattest.RunCase{Name: "the case", Version: formats.ViewVersion{ID: 1, Package: "view-sample", Version: "1"}, Want: want}
	}
	// run checks an adapter whose versions run runs against a fixture with the cases and the reason.
	run := func(runs []formats.Run, cases []formattest.RunCase, nothing string) string {
		a := &memView{flags: map[string]bool{}, runs: runs}
		fx := viewFixture(a, "2.0.0", "1", "2.1.0")
		fx.View.Runs, fx.View.RunsNothing = cases, nothing
		seed := fx.View.Seed
		fx.View.Seed = func(h *formattest.Host) error {
			return errors.Join(seed(h), testformat.Publish(context.Background(), h, "view-sample", "2.0.0"))
		}
		return checkMessages(viewFormat{Format: testformat.New(), a: a}, fx, formattest.CheckView)
	}
	const reason = "the test format's packages have no code"
	for _, c := range []struct {
		name    string
		runs    []formats.Run
		cases   []formattest.RunCase
		nothing string
		want    string // "" for a format that conforms
	}{
		{"a case answered as the fixture says", code, []formattest.RunCase{of(code)}, "", ""},
		{"a format whose packages run nothing", nil, nil, reason, ""},
		{"neither cases nor a reason", nil, nil, "", "neither what the format's packages run"},
		{"cases and a reason", code, []formattest.RunCase{of(code)}, reason, "and a reason"},
		{"another answer than the fixture's", code, []formattest.RunCase{of([]formats.Run{{Kind: formats.RunBuildFile}})}, "", "the fixture says"},
		{"nothing where the fixture says not known", []formats.Run{}, []formattest.RunCase{of(nil)}, "", "the fixture says"},
		{"no case that runs anything", nil, []formattest.RunCase{of(nil)}, "", "runs anything"},
		{"a kind the contract does not know", []formats.Run{{Kind: "magic"}}, []formattest.RunCase{of([]formats.Run{{Kind: "magic"}})}, "", "not one of formats.RunKinds"},
		{"a kind named twice", append(code, code...), []formattest.RunCase{of(append(code, code...))}, "", "named twice"},
		{"a reason the stored versions contradict", code, nil, reason, "run nothing"},
	} {
		t.Run("R-UI-221 "+c.name, func(t *testing.T) {
			got := run(c.runs, c.cases, c.nothing)
			if c.want == "" && got != "" || !strings.Contains(got, c.want) {
				t.Fatalf("check 11 says %q, want %q", got, c.want)
			}
		})
	}
}
