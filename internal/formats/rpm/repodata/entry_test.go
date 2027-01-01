package repodata_test

import (
	"errors"
	"slices"
	"sort"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/formats/membertag"
	"github.com/guided-traffic/quader/internal/formats/rpm/repodata"
	"github.com/guided-traffic/quader/internal/formats/rpm/rpmfile"
)

// readBack reads the entries of e as the only ones of a root's files, with the readers of a root within lim.
func readBack(t *testing.T, e repodata.Frames, lim repodata.Limits) error {
	t.Helper()
	for _, k := range []repodata.Kind{repodata.Primary, repodata.Filelists, repodata.Other} {
		file := strings.NewReader(string(k.Head(1)) + plain(t, e.Of(k)) + string(k.Tail()))
		var n int
		var err error
		if k == repodata.Primary {
			n, err = repodata.ReadPrimary(file, lim, nil, func(repodata.PackageRow) error { return nil })
		} else {
			n, err = repodata.ReadPackageIDs(file, k, lim, nil, func(string, []byte) error { return nil })
		}
		if err != nil {
			return err
		}
		if n != 1 {
			t.Fatalf("the %s lists %d packages", k.Type(), n)
		}
	}
	return nil
}

func entryFacts(href string) repodata.Facts {
	return repodata.Facts{PkgID: strings.Repeat("0", 64), Href: href}
}

// refusedAs checks that err is a refusal of the package that says part.
func refusedAs(t *testing.T, what string, err error, part string) {
	t.Helper()
	var refused *rpmfile.Error
	if !errors.As(err, &refused) || !strings.Contains(err.Error(), part) {
		t.Errorf("%s: %v; want a refusal that says %q", what, err, part)
	}
}

// rendered is what Render writes of p without a bound, and what it says to p within lim.
func rendered(t *testing.T, p *rpmfile.Package, lim repodata.Limits) (repodata.Entries, error) {
	t.Helper()
	unbounded, err := repodata.Render(p, entryFacts("x.rpm"))
	if err != nil {
		t.Fatal(err)
	}
	_, err = repodata.RenderWithin(p, entryFacts("x.rpm"), lim)
	return unbounded, err
}

// firstRefused is the smallest size in 1 to max of a package Render refuses within lim.
func firstRefused(t *testing.T, max int, lim repodata.Limits, of func(n int) *rpmfile.Package) int {
	t.Helper()
	n := sort.Search(max+1, func(n int) bool {
		_, err := repodata.RenderWithin(of(n), entryFacts("x.rpm"), lim)
		return err != nil
	})
	if n == 0 || n > max {
		t.Fatalf("the bound is not crossed between 0 and %d", max)
	}
	return n
}

// TestR_RPM_005_WhatRenderWritesEveryReaderReads (Q-RPM-2900): the first byte of a value that Render refuses, by the name of the part, is
// the first at which a reader refuses what Render would write without the bound; one byte less, and the three entries read. The bound is
// lowered to 256 bytes, packages of a few hundred bytes. 0.01 s.
func TestR_RPM_005_WhatRenderWritesEveryReaderReads(t *testing.T) {
	lim := repodata.DefaultLimits()
	lim.TokenBytes = 256
	for part, set := range map[string]func(p *rpmfile.Package, v string){
		"the summary":     func(p *rpmfile.Package, v string) { p.Summary = v },
		"the description": func(p *rpmfile.Package, v string) { p.Description = v },
		"the URL":         func(p *rpmfile.Package, v string) { p.URL = v },
		"the license":     func(p *rpmfile.Package, v string) { p.License = v },
		"a dependency": func(p *rpmfile.Package, v string) {
			p.Requires = []rpmfile.Dependency{{Name: v, Flags: rpmfile.SenseEqual, Version: "1:2-3"}}
		},
		"a file name": func(p *rpmfile.Package, v string) { p.Files = []rpmfile.File{{Path: "/etc/" + v}, {Path: "/etc/b"}} },
		"a changelog entry with its author": func(p *rpmfile.Package, v string) {
			p.Changelog = []rpmfile.ChangelogEntry{{Author: v[:20], Text: v[20:]}}
		},
	} {
		of := func(n int) *rpmfile.Package {
			p := &rpmfile.Package{Name: "x", Version: "1", Release: "1", Arch: "noarch"}
			set(p, strings.Repeat("&\"", 10)+strings.Repeat("a", n))
			return p
		}
		n := firstRefused(t, 256, lim, of)
		e, err := rendered(t, of(n-1), lim)
		if err != nil {
			t.Fatal(err)
		}
		if err := readBack(t, e.Frames, lim); err != nil {
			t.Errorf("%s at the bound: Render writes what a reader refuses: %v", part, err)
		}
		e, err = rendered(t, of(n), lim)
		refusedAs(t, "one byte past the bound", err, "header: "+part+" takes more than 256 bytes")
		if err := readBack(t, e.Frames, lim); err == nil || !strings.Contains(err.Error(), "a token is larger") {
			t.Errorf("%s one byte past the bound: Render refuses what a reader answers with %v", part, err)
		}
	}
}

// TestR_RPM_005_AnEntryLeavesRoomForItsLocation (Q-RPM-2900): of dependencies and of files Render takes as many as an entry holds, and
// refuses one more by the name of the list. An entry of exactly the bound, moved to the longest location by a change of the folder depth
// and below a virtual repository's longest member path, is still within the readers' bound of an element; one byte more is refused. The
// element is lowered to 8 KiB. 0.01 s.
func TestR_RPM_005_AnEntryLeavesRoomForItsLocation(t *testing.T) {
	lim := repodata.DefaultLimits()
	lim.ElementBytes = 8 << 10
	for _, c := range []struct {
		list string
		kind repodata.Kind
		set  func(p *rpmfile.Package, n int)
	}{
		{"the list of packages", repodata.Primary, func(p *rpmfile.Package, n int) { p.Suggests = slices.Repeat([]rpmfile.Dependency{{Name: "a"}}, n) }},
		{"the list of files", repodata.Filelists, func(p *rpmfile.Package, n int) { p.Files = slices.Repeat([]rpmfile.File{{Path: "/usr/share/a"}}, n) }},
	} {
		of := func(n int) *rpmfile.Package {
			p := &rpmfile.Package{Name: "x", Version: "1", Release: "1", Arch: "noarch"}
			c.set(p, n)
			return p
		}
		n := firstRefused(t, 1000, lim, of)
		e, err := rendered(t, of(n-1), lim)
		if err != nil {
			t.Fatal(err)
		}
		if err := readBack(t, e.Frames, lim); err != nil || len(plain(t, e.Of(c.kind))) > lim.EntryBytes() {
			t.Errorf("%s at the bound has %d bytes and reads with %v", c.list, len(plain(t, e.Of(c.kind))), err)
		}
		e, err = rendered(t, of(n), lim)
		refusedAs(t, "one element past the bound", err, "the package's entry in "+c.list+" takes more than 6144 bytes")
		if size := len(plain(t, e.Of(c.kind))); size <= lim.EntryBytes() {
			t.Errorf("%s of %d bytes is refused", c.list, size)
		}
	}

	p := &rpmfile.Package{Name: "x", Version: "1", Release: "1", Arch: "noarch"}
	e, err := repodata.RenderWithin(p, entryFacts("x.rpm"), lim)
	if err != nil {
		t.Fatal(err)
	}
	p.Description = strings.Repeat("a", lim.EntryBytes()-len(plain(t, e.Primary)))
	if e, err = repodata.RenderWithin(p, entryFacts("x.rpm"), lim); err != nil {
		t.Fatalf("an entry of exactly the bound: %v", err)
	}
	longest := strings.Repeat("b", repodata.MaxLocationBytes-len(".rpm")) + ".rpm"
	if e.Primary, _, err = repodata.RelocatePrimary(t.Context(), e.Primary, longest); err != nil {
		t.Fatal(err)
	}
	if err := readBack(t, e.Frames, lim); err != nil {
		t.Errorf("the entry at its longest location: %v", err)
	}
	file := strings.NewReader(string(repodata.Primary.Head(1)) + plain(t, e.Primary) + string(repodata.Primary.Tail()))
	if _, err := repodata.ReadPrimary(file, lim, nil, func(r repodata.PackageRow) error {
		if n := len(repodata.Relocate(r.Raw, r.LocationSpan, "members/"+membertag.Of(2)+"/"+r.Location)); n > lim.ElementBytes {
			t.Errorf("below a member path the entry has %d bytes, more than an element of %d", n, lim.ElementBytes)
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	p.Description += "a"
	_, err = repodata.RenderWithin(p, entryFacts("x.rpm"), lim)
	refusedAs(t, "one byte past the bound", err, "the list of packages takes more than 6144 bytes")
}
