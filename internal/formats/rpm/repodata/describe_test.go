package repodata_test

import (
	"encoding/xml"
	"fmt"
	"math/rand/v2"
	"reflect"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/formats/rpm/repodata"
	"github.com/guided-traffic/quader/internal/formats/rpm/rpmfile"
)

// TestR_RPM_026_AVersionIsDescribedFromItsStoredEntries: the version screens read a package's summary, links, build facts, requirements
// and provides and its newest changelog entries from the frames the upload stored, never from the file. Two fixtures of a few KiB,
// milliseconds.
func TestR_RPM_026_AVersionIsDescribedFromItsStoredEntries(t *testing.T) {
	fs := frames(t)
	d, err := repodata.Describe(t.Context(), fs[0].Primary, fs[0].Other, 2)
	if err != nil {
		t.Fatal(err)
	}
	if d.Summary != "Says hello & means it <really>" || d.URL != "https://quader.invalid/hello" || d.License != "Apache-2.0" ||
		d.SourceRPM != "quader-hello-1.0-1.src.rpm" || d.BuildTime != 1767225600 || d.InstalledSize != 68 {
		t.Fatalf("the description reads %+v", d)
	}
	if !strings.Contains(d.Description, "Grüße") {
		t.Errorf("the description %q lost its text", d.Description)
	}
	if got := d.Requires.Shown[len(d.Requires.Shown)-1]; got != (repodata.Dependency{Name: "bash", Flags: "GE", Epoch: "0", Ver: "4.0"}) {
		t.Errorf("the last requirement reads %+v", got)
	}
	if len(d.Provides.Shown) != 3 || d.Provides.Shown[2].Name != "quader-hello" || d.Provides.Shown[2].Rel != "1" {
		t.Errorf("the provides read %+v", d.Provides)
	}
	// The newest entries first, as many as asked for.
	if len(d.Changelog) != 2 || d.Changelog[0].Date < d.Changelog[1].Date || !strings.Contains(d.Changelog[0].Text, "entry 12") {
		t.Errorf("the changelog reads %+v", d.Changelog)
	}
	// Without other, or without entries asked for, no changelog is read.
	if d, err := repodata.Describe(t.Context(), fs[0].Primary, nil, 5); err != nil || d.Changelog != nil {
		t.Errorf("Describe without other = %+v, %v", d.Changelog, err)
	}
	if _, err := repodata.Describe(t.Context(), []byte("no frame"), nil, 0); err == nil {
		t.Error("a frame that does not read is described")
	}
}

// whole is a stored primary and other entry read at once, the measure of what Describe reads of it as a stream.
type whole struct {
	Summary     string `xml:"summary"`
	Description string `xml:"description"`
	Packager    string `xml:"packager"`
	URL         string `xml:"url"`
	Time        struct {
		Build int64 `xml:"build,attr"`
	} `xml:"time"`
	Size struct {
		Installed int64 `xml:"installed,attr"`
	} `xml:"size"`
	Format struct {
		License   string       `xml:"rpm license"`
		Vendor    string       `xml:"rpm vendor"`
		Group     string       `xml:"rpm group"`
		SourceRPM string       `xml:"rpm sourcerpm"`
		Requires  []wholeEntry `xml:"rpm requires>entry"`
		Provides  []wholeEntry `xml:"rpm provides>entry"`
	} `xml:"format"`
	Changelog []struct {
		Author string `xml:"author,attr"`
		Date   int64  `xml:"date,attr"`
		Text   string `xml:",chardata"`
	} `xml:"changelog"`
}

type wholeEntry struct {
	Name  string `xml:"name,attr"`
	Flags string `xml:"flags,attr"`
	Epoch string `xml:"epoch,attr"`
	Ver   string `xml:"ver,attr"`
	Rel   string `xml:"rel,attr"`
}

func readWhole(t *testing.T, primary, other []byte) repodata.Description {
	t.Helper()
	var p, o whole
	for frame, into := range map[*[]byte]*whole{&primary: &p, &other: &o} {
		if err := xml.Unmarshal([]byte(plain(t, *frame)), into); err != nil {
			t.Fatal(err)
		}
	}
	list := func(entries []wholeEntry) repodata.Listed {
		l := repodata.Listed{Total: len(entries)}
		for _, e := range entries {
			l.Shown = append(l.Shown, repodata.Dependency(e))
		}
		return l
	}
	d := repodata.Description{
		Summary: p.Summary, Description: p.Description, URL: p.URL, License: p.Format.License, Vendor: p.Format.Vendor, Packager: p.Packager,
		Group: p.Format.Group, SourceRPM: p.Format.SourceRPM, BuildTime: p.Time.Build, InstalledSize: p.Size.Installed,
		Requires: list(p.Format.Requires), Provides: list(p.Format.Provides),
	}
	for _, c := range slices.Backward(o.Changelog) {
		d.Changelog = append(d.Changelog, repodata.Change(c))
	}
	return d
}

// TestR_RPM_026_AnEntryReadsAsAStreamAsItReadsWhole: what a version's page shows, read as a stream that ends before the files, is what
// the entry holds read at once, and the summary of a list is the same summary. The fixtures of a few KiB, milliseconds.
func TestR_RPM_026_AnEntryReadsAsAStreamAsItReadsWhole(t *testing.T) {
	for i, f := range frames(t) {
		want := readWhole(t, f.Primary, f.Other)
		got, err := repodata.Describe(t.Context(), f.Primary, f.Other, 1000)
		if err != nil || !reflect.DeepEqual(got, want) {
			t.Errorf("fixture %d reads %+v, %v; want %+v", i, got, err, want)
		}
		if s, err := repodata.Summary(t.Context(), f.Primary); err != nil || s != want.Summary || s == "" {
			t.Errorf("fixture %d has the summary %q, %v; want %q", i, s, err, want.Summary)
		}
	}
}

// stored are a package's stored entries.
func stored(t *testing.T, p *rpmfile.Package) repodata.Frames {
	t.Helper()
	p.Version, p.Release, p.Arch, p.Summary, p.License = "1", "1", "x86_64", "Does it", "MIT"
	e, err := repodata.Render(p, repodata.Facts{PkgID: strings.Repeat("0", 64), Href: "p.rpm"})
	if err != nil {
		t.Fatal(err)
	}
	return e.Frames
}

// TestR_RPM_026_AListReadsNothingBehindTheSummary: the summary of an entry that is lost behind it reads, and the description of one
// that is lost behind its first file; an entry lost before that is not described. Entries of a few bytes and one of half a MiB of
// file names, milliseconds.
func TestR_RPM_026_AListReadsNothingBehindTheSummary(t *testing.T) {
	cut := repodata.Frame([]byte(`<package type="rpm"><name>a</name><summary>Does it</summary><description>Lo`))
	if s, err := repodata.Summary(t.Context(), cut); err != nil || s != "Does it" {
		t.Errorf("the summary of an entry lost behind it is %q, %v", s, err)
	}
	if d, err := repodata.Describe(t.Context(), cut, nil, 0); err == nil {
		t.Errorf("an entry lost in its description is described as %+v", d)
	}
	rng := rand.New(rand.NewPCG(1, 2)) //nolint:gosec // names that do not compress, no secret
	p := &rpmfile.Package{Name: "a", Requires: []rpmfile.Dependency{{Name: "b"}}}
	for range 16 << 10 {
		p.Files = append(p.Files, rpmfile.File{Path: fmt.Sprintf("/usr/bin/%016x%016x", rng.Uint64(), rng.Uint64()), Mode: 0o100755})
	}
	frame := stored(t, p).Primary
	frame = frame[:len(frame)-8]
	if d, err := repodata.Describe(t.Context(), frame, nil, 0); err != nil || d.Summary != "Does it" || d.Requires.Total != 1 {
		t.Errorf("an entry lost in its files is described as %+v, %v", d, err)
	}
}

// TestR_RPM_026_ALongListIsShownByItsKinds: a list of up to 200 entries is shown whole and in order; of a longer one the package's own
// names stand first, then the others with the first ten of each kind, 200 in all, and the kinds with more say how many. Lists of up to
// a thousand names, milliseconds.
func TestR_RPM_026_ALongListIsShownByItsKinds(t *testing.T) {
	list := func(format string, n int) (out []string) {
		for i := range n {
			out = append(out, fmt.Sprintf(format, i))
		}
		return out
	}
	for label, c := range map[string]struct {
		names []string
		want  []string
		kinds []repodata.Kinds
	}{
		"200 of one kind": {names: list("kernel(s%d)", 200), want: list("kernel(s%d)", 200)},
		"a kernel's": {
			names: slices.Concat([]string{"other", "module(m)"}, list("kernel(s%d)", 900), list("kmod(k%d.ko)", 11), []string{"kern", "kern(x86-64)", "kern-core"}),
			want: slices.Concat([]string{"kern", "kern(x86-64)", "other", "module(m)"}, list("kernel(s%d)", 10), list("kmod(k%d.ko)", 10),
				[]string{"kern-core"}),
			kinds: []repodata.Kinds{{Name: "kernel", Count: 900, Shown: 10}, {Name: "kmod", Count: 11, Shown: 10}},
		},
		"more than 200 without a kind": {names: append(list("n%d", 300), "kern"), want: append([]string{"kern"}, list("n%d", 199)...)},
		"rich ones have no kind":       {names: list("(a%d or b)", 201), want: list("(a%d or b)", 200)},
		"the package's own of a kind": {
			names: list("kern(s%d)", 201), want: list("kern(s%d)", 10), kinds: []repodata.Kinds{{Name: "kern", Count: 201, Shown: 10}},
		},
		"more kinds than are counted": {
			names: slices.Concat(list("k%d(x)", 256), list("m%d(x)", 30), []string{strings.Repeat("l", 129) + "(x)"}),
			want:  list("k%d(x)", 200), kinds: []repodata.Kinds{{Name: "", Count: 31}},
		},
		"kinds with long names": {
			names: list(strings.Repeat("l", 129)+"%d(x)", 201), want: list(strings.Repeat("l", 129)+"%d(x)", 10),
			kinds: []repodata.Kinds{{Name: "", Count: 201, Shown: 10}},
		},
	} {
		var deps []rpmfile.Dependency
		for _, n := range c.names {
			deps = append(deps, rpmfile.Dependency{Name: n})
		}
		provides, err := repodata.Describe(t.Context(), stored(t, &rpmfile.Package{Name: "kern", Provides: deps}).Primary, nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		requires, err := repodata.Describe(t.Context(), stored(t, &rpmfile.Package{Name: "kern", Requires: deps}).Primary, nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		for which, l := range map[string]repodata.Listed{"requires": requires.Requires, "provides": provides.Provides} {
			var got []string
			for _, e := range l.Shown {
				got = append(got, e.Name)
			}
			if l.Total != len(c.names) || !slices.Equal(got, c.want) || !slices.Equal(l.Kinds, c.kinds) {
				t.Errorf("%s, %s: %d entries, %+v, shown %q", label, which, l.Total, l.Kinds, got)
			}
		}
	}
}

// TestR_RPM_026_ALongChangelogKeepsItsNewestEntries: of an other entry of a thousand changes the newest are kept, the newest first. An
// entry of 60 KiB, milliseconds.
func TestR_RPM_026_ALongChangelogKeepsItsNewestEntries(t *testing.T) {
	var b strings.Builder
	b.WriteString(`<package pkgid="0" name="a" arch="x86_64">`)
	for i := range 1000 {
		fmt.Fprintf(&b, `<changelog author="a" date="%d">- %d</changelog>`, i, i)
	}
	b.WriteString(`</package>`)
	d, err := repodata.Describe(t.Context(), stored(t, &rpmfile.Package{Name: "a"}).Primary, repodata.Frame([]byte(b.String())), 5)
	if err != nil || len(d.Changelog) != 5 || d.Changelog[0].Text != "- 999" || d.Changelog[4].Date != 995 {
		t.Errorf("the changelog is %+v, %v", d.Changelog, err)
	}
}

// TestR_RPM_026_ALargeEntryIsDescribedInBoundedMemory: the description of an entry of 4 MiB, most of it files, allocates little more
// than the 3 MiB the frame's window costs its decoder, and so does its summary. One entry built in memory, some 50 ms.
func TestR_RPM_026_ALargeEntryIsDescribedInBoundedMemory(t *testing.T) {
	const bound = 5 << 20
	p := &rpmfile.Package{Name: "a"}
	for i := range 2000 {
		p.Provides = append(p.Provides, rpmfile.Dependency{Name: fmt.Sprintf("kernel(symbol%d)", i)})
	}
	for i := range 8 << 10 {
		p.Files = append(p.Files, rpmfile.File{Path: fmt.Sprintf("/usr/bin/%0500d", i), Mode: 0o100755})
	}
	frame := stored(t, p).Primary
	allocated := func(read func() error) uint64 {
		var before, after runtime.MemStats
		runtime.ReadMemStats(&before)
		if err := read(); err != nil {
			t.Fatal(err)
		}
		runtime.ReadMemStats(&after)
		return after.TotalAlloc - before.TotalAlloc
	}
	details := allocated(func() error { _, err := repodata.Describe(t.Context(), frame, nil, 5); return err })
	summary := allocated(func() error { _, err := repodata.Summary(t.Context(), frame); return err })
	if details > bound || summary > bound {
		t.Errorf("the details allocate %d bytes and the summary %d, want at most %d", details, summary, bound)
	}
}
