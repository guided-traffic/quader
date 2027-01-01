package repodata_test

import (
	"fmt"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/formats/membertag"
	"github.com/guided-traffic/quader/internal/formats/rpm/repodata"
	"github.com/guided-traffic/quader/internal/formats/rpm/rpmfile"
)

var kinds = []repodata.Kind{repodata.Primary, repodata.Filelists, repodata.Other}

// TestR_RPM_009_TheBoundsOfARootAreTheReaders: a root holds all of what a reader takes of one file and half of what the members of a
// virtual repository share, the room of a list's head and end taken off; it passes at each bound and is refused one past it, by the name
// of what passed. No data, microseconds.
func TestR_RPM_009_TheBoundsOfARootAreTheReaders(t *testing.T) {
	if got, want := repodata.DefaultLimits().Root(), (repodata.RootLimits{
		Packages: 2_000_000, ListBytes: 2_147_481_600, KeptBytes: 134_217_728, FileBytes: 268_431_360,
	}); got != want {
		t.Errorf("a root holds %+v, want %+v", got, want)
	}
	for _, k := range kinds {
		head, tail := k.Head(repodata.DefaultLimits().Elements), k.Tail()
		if plain := len(head) + len(tail); int64(plain) > repodata.DefaultLimits().Bytes-repodata.DefaultLimits().MergedBytes() {
			t.Errorf("the head and the end of %s take %d bytes, more than the room left for them", k.Type(), plain)
		}
		if stored := len(repodata.Frame(head)) + len(repodata.Frame(tail)); int64(stored) > repodata.DefaultLimits().FileBytes-repodata.DefaultLimits().Root().FileBytes {
			t.Errorf("the frames of the head and the end of %s take %d bytes, more than the room left for them", k.Type(), stored)
		}
	}

	l := repodata.RootLimits{Packages: 8, ListBytes: 1000, KeptBytes: 500, FileBytes: 300}
	for _, c := range []struct {
		name string
		at   repodata.RootSums
		more repodata.RootSums
		want repodata.Excess
	}{
		// Two packages: a line feed each, and in primary and the rows the 25 bytes of a member path.
		{"primary", repodata.RootSums{Packages: 2, Entries: [3]int64{948, 0, 0}}, repodata.RootSums{Entries: [3]int64{1, 0, 0}}, repodata.Excess{List: "primary", Has: 1001, Limit: 1000}},
		{"filelists", repodata.RootSums{Packages: 2, Entries: [3]int64{0, 998, 0}}, repodata.RootSums{Entries: [3]int64{0, 1, 0}}, repodata.Excess{List: "filelists", Has: 1001, Limit: 1000}},
		{"other", repodata.RootSums{Packages: 2, Entries: [3]int64{0, 0, 998}}, repodata.RootSums{Entries: [3]int64{0, 0, 1}}, repodata.Excess{List: "other", Has: 1001, Limit: 1000}},
		{"the rows", repodata.RootSums{Packages: 2, Kept: 450}, repodata.RootSums{Kept: 1}, repodata.Excess{List: repodata.ExcessRows, Has: 501, Limit: 500}},
		{"the stored primary", repodata.RootSums{Frames: [3]int64{300, 0, 0}}, repodata.RootSums{Frames: [3]int64{1, 0, 0}}, repodata.Excess{List: "primary", Stored: true, Has: 301, Limit: 300}},
		{"the stored filelists", repodata.RootSums{Frames: [3]int64{0, 300, 0}}, repodata.RootSums{Frames: [3]int64{0, 1, 0}}, repodata.Excess{List: "filelists", Stored: true, Has: 301, Limit: 300}},
		{"the stored other", repodata.RootSums{Frames: [3]int64{0, 0, 300}}, repodata.RootSums{Frames: [3]int64{0, 0, 1}}, repodata.Excess{List: "other", Stored: true, Has: 301, Limit: 300}},
		{"the packages", repodata.RootSums{Packages: 8}, repodata.RootSums{Packages: 1}, repodata.Excess{List: repodata.ExcessPackages, Has: 9, Limit: 8}},
	} {
		if e, past := l.Excess(c.at); past {
			t.Errorf("%s at the bound: %+v", c.name, e)
		}
		if e, past := l.Excess(c.at.Add(c.more)); !past || e != c.want {
			t.Errorf("%s past the bound: %+v, %v; want %+v", c.name, e, past, c.want)
		}
	}
}

// TestR_RPM_009_TwoFullRootsMerge: the sizes Render counts are those of the entries and of the rows a reader keeps, and two roots filled
// to a bound, by their rows or by a list, merge below a member path into a list the readers take; filled to the readers' whole
// bound they do not (Q-RPM-4250). The limits are lowered: at most 60 packages, 130 KB, milliseconds.
func TestR_RPM_009_TwoFullRootsMerge(t *testing.T) {
	small := func(i int) *rpmfile.Package {
		return &rpmfile.Package{Name: fmt.Sprintf("p%03d", i), Version: "1.0", Release: "1", Arch: "noarch", Epoch: 2, HasEpoch: true}
	}
	// A directory of /etc/ is in both lists.
	files := func(i int) *rpmfile.Package {
		p := small(i)
		for n := range 40 {
			p.Files = append(p.Files, rpmfile.File{Path: fmt.Sprintf("/etc/quader/%03d/file%02d", i, n)})
		}
		return p
	}
	for _, c := range []struct {
		name  string
		of    func(i int) *rpmfile.Package
		bound func(l *repodata.Limits)
	}{
		{"the rows", small, func(l *repodata.Limits) { l.KeptBytes = 4 << 10 }},
		{"the lists", files, func(l *repodata.Limits) { l.Bytes = 64 << 10 }},
	} {
		t.Run(c.name, func(t *testing.T) {
			lim := repodata.DefaultLimits()
			c.bound(&lim)
			half := lim.Root()
			whole := half
			whole.ListBytes, whole.KeptBytes = lim.MergedBytes(), lim.KeptBytes
			if err := merged(t, lim, filled(t, half, 0, c.of), filled(t, half, 500, c.of)); err != nil {
				t.Errorf("two roots at their bound: %v", err)
			}
			if err := merged(t, lim, filled(t, whole, 0, c.of), filled(t, whole, 500, c.of)); err == nil {
				t.Error("two roots at the readers' whole bound merge: the test shows nothing")
			}
		})
	}
}

// filled renders packages from the number first on until the next would take a root past l.
func filled(t *testing.T, l repodata.RootLimits, first int, of func(i int) *rpmfile.Package) []repodata.Entries {
	t.Helper()
	var out []repodata.Entries
	var sums repodata.RootSums
	for i := first; ; i++ {
		e, err := repodata.Render(of(i), repodata.Facts{PkgID: fmt.Sprintf("%064x", i), Href: fmt.Sprintf("Packages/%d.rpm", i)})
		if err != nil {
			t.Fatal(err)
		}
		if sums = sums.Add(e.Sums()); len(out) > 0 {
			if _, past := l.Excess(sums); past {
				return out
			}
		}
		out = append(out, e)
	}
}

// merged merges roots as a virtual repository does and reads the merged files, within lim; it returns what refuses them.
func merged(t *testing.T, lim repodata.Limits, roots ...[]repodata.Entries) error {
	t.Helper()
	var lists [3]repodata.Chunker
	var kept int64
	for _, root := range roots {
		var sums, read repodata.RootSums
		var files [3]strings.Builder
		for _, k := range kinds {
			files[k].Write(k.Head(len(root)))
			for _, e := range root {
				files[k].WriteString(plain(t, e.Of(k)))
			}
			files[k].Write(k.Tail())
		}
		for _, e := range root {
			sums = sums.Add(e.Sums())
			read.Packages++
			for _, k := range kinds {
				read.Entries[k] += int64(len(plain(t, e.Of(k))))
				read.Frames[k] += int64(len(e.Of(k)))
			}
		}
		if _, err := repodata.ReadPrimary(strings.NewReader(files[repodata.Primary].String()), lim, nil, func(p repodata.PackageRow) error {
			read.Kept += p.KeptBytes()
			p.Location = "members/" + membertag.Of(2) + "/" + p.Location
			kept += p.KeptBytes()
			return lists[repodata.Primary].Add(repodata.Relocate(p.Raw, p.LocationSpan, p.Location))
		}); err != nil {
			return err
		}
		for _, k := range kinds[1:] {
			if _, err := repodata.ReadPackageIDs(strings.NewReader(files[k].String()), k, lim, nil, func(_ string, raw []byte) error {
				return lists[k].Add(raw)
			}); err != nil {
				return err
			}
		}
		if sums != read {
			t.Errorf("Render counts %+v, a reader %+v", sums, read)
		}
	}
	if kept > lim.KeptBytes {
		return fmt.Errorf("the rows keep %d bytes, more than %d", kept, lim.KeptBytes)
	}
	for _, k := range kinds {
		if size := int64(len(k.Head(lists[k].Total))+len(k.Tail())) + lists[k].Bytes; lists[k].Bytes > lim.MergedBytes() || size > lim.Bytes {
			return fmt.Errorf("the merged %s holds %d bytes, more than %d", k.Type(), size, lim.Bytes)
		}
	}
	return nil
}
