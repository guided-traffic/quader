package untrusted_test

import (
	"archive/tar"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/formats/untrusted"
)

func symlink(t *testing.T, tw *tar.Writer, name, target string, typ byte) {
	t.Helper()
	if err := tw.WriteHeader(&tar.Header{Name: name, Linkname: target, Mode: 0o777, Typeflag: typ}); err != nil {
		t.Fatal(err)
	}
}

// readAll walks an archive with the option and returns the entries and what Read handed out for each.
func readAll(t *testing.T, archive []byte, l untrusted.Limits) ([]untrusted.Entry, map[string]string, error) {
	t.Helper()
	tr := untrusted.NewTarGz(context.Background(), bytes.NewReader(archive), l, untrusted.ContainedSymlinks())
	var out []untrusted.Entry
	content := map[string]string{}
	for {
		e, err := tr.Next()
		if errors.Is(err, io.EOF) && !untrusted.IsRefused(err) {
			return out, content, nil
		}
		if err != nil {
			return out, content, err
		}
		out = append(out, e)
		b, _ := io.ReadAll(tr)
		content[e.Name] = string(b)
	}
}

// Q-ANS-91, R-ARCH-028: with ContainedSymlinks a symbolic link whose target stays inside the archive is handed out with its resolved
// target and counted against the entries, and nothing is read through it; without the option the link is refused.
func TestR_ANS_010_AContainedSymlinkIsAdmittedCountedAndNeverFollowed(t *testing.T) {
	archive := tarGz(t, func(tw *tar.Writer) {
		file(t, tw, "tests/utils/shippable/remote.sh", "#!/bin/sh\necho remote\n")
		symlink(t, tw, "tests/utils/shippable/aix.sh", "remote.sh", tar.TypeSymlink)
		symlink(t, tw, "docs/up.md", "../tests/utils/shippable/remote.sh", tar.TypeSymlink)
	})
	entries, content, err := readAll(t, archive, untrusted.DefaultLimits())
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 3 {
		t.Fatalf("%d entries", len(entries))
	}
	aix, up := entries[1], entries[2]
	if !aix.Link || aix.Target != "tests/utils/shippable/remote.sh" || aix.Size != 0 || aix.Dir {
		t.Errorf("the link beside its target: %+v", aix)
	}
	if !up.Link || up.Target != "tests/utils/shippable/remote.sh" {
		t.Errorf("the link one directory up: %+v", up)
	}
	if content["tests/utils/shippable/aix.sh"] != "" || content["docs/up.md"] != "" {
		t.Errorf("a read of a link handed out content: %q", content)
	}
	if got, ok := untrusted.ResolveLink(map[string]string{aix.Name: aix.Target}, aix.Name); !ok || got != "tests/utils/shippable/remote.sh" {
		t.Errorf("ResolveLink = %q %v", got, ok)
	}
	if _, ok := untrusted.ResolveLink(map[string]string{"a": "b", "b": "a"}, "a"); ok {
		t.Error("a loop of links resolved")
	}

	// A link counts against the entries like any entry.
	l := untrusted.DefaultLimits()
	l.Entries = 2
	if _, _, err := readAll(t, archive, l); !untrusted.IsTooLarge(err) {
		t.Errorf("three entries, one of them a link, under a bound of two: %v", err)
	}

	// Without the option the same archive is refused at its first link.
	tr := untrusted.NewTarGz(context.Background(), bytes.NewReader(archive), untrusted.DefaultLimits())
	_, _ = tr.Next()
	if _, err := tr.Next(); !untrusted.IsRefused(err) || !strings.Contains(err.Error(), "aix.sh") {
		t.Errorf("without the option: %v", err)
	}
}

// Q-ANS-91: a link with an absolute target, one that leaves the archive, one without a target and, without HardLinks, a hard link are
// refused with a sentence that names the entry.
func TestR_ANS_010_ALinkThatLeavesTheArchiveIsRefusedByName(t *testing.T) {
	for name, c := range map[string]struct {
		entry, target string
		typ           byte
		says          string
	}{
		"an absolute target":                            {"plugins/x.py", "/etc/passwd", tar.TypeSymlink, "absolute path"},
		"an absolute target read with either separator": {"plugins/x.py", `\etc\passwd`, tar.TypeSymlink, "absolute path"},
		"a target on a drive":                           {"plugins/x.py", "C:/etc/passwd", tar.TypeSymlink, "starts with a drive letter"},
		"a target above the root":                       {"plugins/x.py", "../../etc/passwd", tar.TypeSymlink, "leaves the archive"},
		"one level above the root":                      {"x.py", "../x.py", tar.TypeSymlink, "leaves the archive"},
		"an empty target":                               {"plugins/x.py", "", tar.TypeSymlink, "without a usable target"},
		"a hard link":                                   {"plugins/x.py", "README.md", tar.TypeLink, "is a hard link"},
	} {
		t.Run(name, func(t *testing.T) {
			archive := tarGz(t, func(tw *tar.Writer) {
				file(t, tw, "README.md", "# r\n")
				symlink(t, tw, c.entry, c.target, c.typ)
			})
			_, _, err := readAll(t, archive, untrusted.DefaultLimits())
			if !untrusted.IsRefused(err) || !strings.Contains(err.Error(), c.entry) || !strings.Contains(err.Error(), c.says) {
				t.Errorf("error = %v, want a refusal naming %q that says %q", err, c.entry, c.says)
			}
		})
	}
}

// R-ARCH-028, Q-CONAN-80: the targets of an archive's links count together against a bound of their own, each by the longer of its
// spelling and the path it resolves to; at the bound the archive is read, a byte past it is a bound crossed. Under a millisecond; an
// archive of some hundred bytes.
func TestR_ARCH_028_TheTargetsOfLinksAreCountedTogether(t *testing.T) {
	archive := tarGz(t, func(tw *tar.Writer) {
		symlink(t, tw, "folder/a", "resolved", tar.TypeSymlink)      // folder/resolved: 15 bytes
		symlink(t, tw, "b", "folder/../spelled/..", tar.TypeSymlink) // resolves to ".": 20 bytes as spelled
	})
	read := func(bound int64) (n int, err error) {
		tr := untrusted.NewTarGz(context.Background(), bytes.NewReader(archive), untrusted.DefaultLimits(), untrusted.ContainedSymlinks(),
			untrusted.TargetBytes(bound))
		for ; ; n++ {
			if _, err := tr.Next(); err != nil {
				return n, err
			}
		}
	}
	if n, err := read(35); n != 2 || !errors.Is(err, io.EOF) {
		t.Errorf("at the bound: %d entries, %v", n, err)
	}
	if n, err := read(34); n != 1 || !untrusted.IsTooLarge(err) || !strings.Contains(err.Error(), "link targets") {
		t.Errorf("a byte past the bound: %d entries, %v", n, err)
	}
}

// linkArchive builds an archive of entries as a table spells them: "name=>target" is a link, "name/" a folder, anything else an empty file.
func linkArchive(t *testing.T, entries ...string) []byte {
	t.Helper()
	return tarGz(t, func(tw *tar.Writer) {
		for _, n := range entries {
			name, target, link := strings.Cut(n, "=>")
			switch {
			case link:
				symlink(t, tw, name, target, tar.TypeSymlink)
			case strings.HasSuffix(name, "/"):
				symlink(t, tw, name, "", tar.TypeDir)
			default:
				file(t, tw, name, "")
			}
		}
	})
}

// R-ARCH-028: an entry a client would write through an earlier link of the archive is refused at that entry, by a sentence that names
// both, with ErrThroughLink as its cause: whatever lies below the link, and a file or a folder at the link's name in another spelling.
// What writes through nothing is read. Unit, archives of a few hundred bytes, milliseconds.
func TestR_ARCH_028_NoEntryIsWrittenThroughALink(t *testing.T) {
	for _, c := range []struct {
		name    string
		entries []string
		says    string // of the refusal of the last entry; "" where the archive is read
	}{
		{"a file below a link", []string{"lib/", "a=>lib", "a/x"}, `entry "a/x" lies below the link "a"`},
		{"a folder below a link", []string{"a=>lib", "a/x/"}, `entry "a/x/" lies below the link "a"`},
		{"a link below a link", []string{"a=>lib", "a/x=>y"}, `entry "a/x" lies below the link "a"`},
		{"deeper, below a link in a folder", []string{"p/a=>lib", "p/a/b/x"}, `entry "p/a/b/x" lies below the link "p/a"`},
		{"below a link in another letter case", []string{"P/a=>lib", "p/A/x"}, `entry "p/A/x" lies below the link "P/a"`},
		{"below the second of two links", []string{"a=>lib", "A=>lib", "A/x"}, `entry "A/x" lies below the link`},
		{"a backslash", []string{"a=>lib", `a\x`}, `lies below the link "a"`},
		{"a backslash in the link's name", []string{`p\a=>lib`, "p/a/x"}, `lies below the link`},
		{"a slash in front", []string{"a=>lib", "/a/x"}, `entry "/a/x" lies below the link "a"`},
		{"a dot in front", []string{"./a=>lib", "a/./x"}, `entry "a/./x" lies below the link "a"`},
		{"through the link and up again", []string{"a=>lib/src", "a/../x"}, `entry "a/../x" lies below the link "a"`},
		{"through .. to the link", []string{"a=>lib", "b/../a/x"}, `lies below the link "a"`},
		{"a file at the link's name in another letter case", []string{"Foo=>x", "foo"}, `entry "foo" is another spelling of the link "Foo"`},
		{"a folder at it", []string{"Foo=>x", "foo/"}, `entry "foo/" is another spelling of the link "Foo"`},
		{"a decomposed letter", []string{"\u00e9=>x", "e\u0301"}, `is another spelling of the link`},
		{"a link in the archive's own place", []string{"./=>x"}, `is a link in the place of the archive's root`},

		{"a link beside its target", []string{"lib/a", "lib/b=>a", "lib/c"}, ""},
		{"a link to a folder that holds files", []string{"docs=>doc", "doc/", "doc/a.md", "docs.md"}, ""},
		{"a link to a link", []string{"a.so.1", "a.so.0=>a.so.1", "a.so=>a.so.0"}, ""},
		{"a link after the entries below its name", []string{"a/x", "a=>lib"}, ""},
		{"a second link in another letter case", []string{"h/hp70092A=>x", "h/hp70092a=>x", "h/x"}, ""},
		{"a file at the end of a longer name", []string{"p/a=>x", "p/ab", "p/a.b", "a/x", "q/a/x"}, ""},
		{"a name through .. that meets no link", []string{"a=>lib", "b/../c", "../a.md"}, ""},
	} {
		tr := untrusted.NewTarGz(context.Background(), bytes.NewReader(linkArchive(t, c.entries...)), untrusted.Limits{}, untrusted.ContainedSymlinks())
		read, err := 0, error(nil)
		for ; err == nil; read++ {
			_, err = tr.Next()
		}
		switch {
		case c.says == "" && (!errors.Is(err, io.EOF) || untrusted.IsRefused(err)):
			t.Errorf("%s: %v, want read", c.name, err)
		case c.says != "" && (!untrusted.IsRefused(err) || !errors.Is(err, untrusted.ErrThroughLink) || !strings.Contains(err.Error(), c.says) ||
			read != len(c.entries)):
			t.Errorf("%s: %v at entry %d, want the last refused with %q", c.name, err, read, c.says)
		}
	}
}

// R-ARCH-028: what the reader keeps of the links' names counts against the bound of the names, each folder on the way to a link once and
// with what it costs to keep, and a link with its target; an archive without a link counts its names alone. Unit, archives of a few hundred bytes, milliseconds.
func TestR_ARCH_028_TheNamesOfLinksCountAgainstTheBoundOfTheNames(t *testing.T) {
	read := func(bound int64, entries ...string) (n int, err error) {
		tr := untrusted.NewTarGz(context.Background(), bytes.NewReader(linkArchive(t, entries...)), untrusted.Limits{}, untrusted.ContainedSymlinks(),
			untrusted.NameBytes(bound))
		for ; ; n++ {
			if _, err := tr.Next(); err != nil {
				return n, err
			}
		}
	}
	const step = untrusted.LinkStepBytes
	x := untrusted.LinkBytes("x", 1)
	for _, c := range []struct {
		name    string
		bound   int64
		entries []string
	}{
		{"files", 6, []string{"p/a", "p/b"}},
		{"a link in a folder", 3 + 2 + 2*step + x, []string{"p/a=>x"}},
		{"two links in one folder", 6 + 3 + 3*step + 2*x, []string{"p/a=>x", "p/b=>x"}},
	} {
		if n, err := read(c.bound, c.entries...); n != len(c.entries) || !errors.Is(err, io.EOF) {
			t.Errorf("%s at the bound: %d entries, %v", c.name, n, err)
		}
		if n, err := read(c.bound-1, c.entries...); n != len(c.entries)-1 || !untrusted.IsTooLarge(err) || !strings.Contains(err.Error(), "entry names") {
			t.Errorf("%s, a byte past the bound: %d entries, %v", c.name, n, err)
		}
	}
}

// readLinks walks an archive to its end or its refusal: the number of the entry that ended the walk, and why.
func readLinks(t *testing.T, opts []untrusted.TarOption, entries ...string) (at int, err error) {
	t.Helper()
	tr := untrusted.NewTarGz(context.Background(), bytes.NewReader(linkArchive(t, entries...)), untrusted.Limits{},
		append(opts, untrusted.ContainedSymlinks())...)
	for {
		if _, err := tr.Next(); err != nil {
			return at + 1, err
		}
		at++
	}
}

// R-ARCH-028: a link that leaves the archive through another of its links is refused, at the entry with which it does so, by a sentence
// that names the link, its target and a link it leads through. Unit, archives of a few hundred bytes, milliseconds.
func TestR_ARCH_028_ALinkThatLeavesTheArchiveThroughAnotherLinkIsRefused(t *testing.T) {
	const (
		first  = `entry "out" is a link to "p/q/up/../../x", which leaves the archive through the link "p/q/up"`
		second = `entry "p/q/up" is a link through which the link "out" to "p/q/up/../../x" leaves the archive`
	)
	for _, c := range []struct {
		name    string
		entries []string
		says    string
	}{
		{"the link passed through first", []string{"p/q/up=>..", "out=>p/q/up/../../x"}, first},
		{"the link passed through second", []string{"out=>p/q/up/../../x", "p/q/up=>.."}, second},
		{"in another letter case", []string{"P/q/UP=>..", "out=>p/Q/up/../../x"}, `through the link "P/q/UP"`},
		{"in another letter case, second", []string{"out=>p/Q/up/../../x", "P/q/UP=>.."}, `entry "P/q/UP" is a link through which the link "out" to`},
		{"a backslash in the target", []string{"p/q/up=>..", `out=>p\q\up\..\..\x`}, `through the link "p/q/up"`},
		{"a backslash in the target, first", []string{`out=>p\q\up\..\..\x`, "p/q/up=>.."}, `entry "p/q/up" is a link through which the link "out" to`},
		{"a backslash in the link passed", []string{`p/q\up=>..`, "out=>p/q/up/../../x"}, `through the link "p/q\\up"`},
		{"a backslash alone", []string{`out=>..\x`}, `entry "out" is a link to "..\\x", which leaves the archive`},
		{"through two links", []string{"out=>q/a/../../x", "q/a=>../p/b/c", "p/b=>.."}, `entry "p/b" is a link through which the link "out" to "q/a/../../x" leaves the archive`},
		{"through two links, the last first", []string{"p/b=>..", "q/a=>../p/b/c", "out=>q/a/../../x"}, `through the link "q/a"`},
		{"the last step of the link passed is a link", []string{"p/q/b=>../..", "p/q/a=>b", "out=>p/q/a/../x"}, `through the link "p/q/a"`},
		{"a link replaced by a later one of its name", []string{"p/q/up=>r", "out=>p/q/up/../../x", "p/q/UP=>.."}, `entry "p/q/UP" is a link through which the link "out" to`},
		{"a link that replaced another", []string{"p/q/up=>..", "p/q/UP=>r", "out=>p/q/up/../../x"}, `through the link "p/q/up"`},
		{"a folder kept beside a link of its name", []string{"p/q/up=>..", "P=>r", "out=>p/q/up/../../x"}, `through the link "p/q/up"`},
	} {
		at, err := readLinks(t, nil, c.entries...)
		if !untrusted.IsRefused(err) || !strings.Contains(err.Error(), c.says) || at != len(c.entries) {
			t.Errorf("%s: %v at entry %d, want the last refused with %q", c.name, err, at, c.says)
		}
	}
}

// R-ARCH-028: a link whose way through other links stays inside the archive is read, in both orders of the entries. The first three are
// the shapes real packages hold. Unit, archives of a few hundred bytes, milliseconds.
func TestR_ARCH_028_ALinkThroughALinkThatStaysInsideIsRead(t *testing.T) {
	var most []string // a way through 40 links
	for i := range 40 {
		most = append(most, fmt.Sprintf("l%d=>l%d/x", i, i+1))
	}
	for _, c := range []struct {
		name    string
		entries []string
	}{
		{"a framework's current version", []string{"F/Lib=>Versions/Current/Lib", "F/Res=>Versions/Current/Res", "F/Versions/A/Lib", "F/Versions/Current=>A"}},
		{"a versioned folder", []string{"lib/tool=>current/tool", "lib/v2/tool", "lib/current=>v2"}},
		{"a folder of the system", []string{"usr/lib/libc.so=>../lib64/libc.so.6", "usr/lib64=>lib", "usr/lib/libc.so.6"}},
		{"up again from where the link leads", []string{"a/current=>../b/c/d", "a/x=>current/../y"}},
		{"through three links", []string{"x=>a/f", "a=>b/k", "b=>c/k", "c=>d"}},
		{"through 40 links", most},
		{"a chain of names", []string{"a.so=>a.so.1", "a.so.1=>a.so.1.2", "a.so.1.2"}},
		{"two links that name each other", []string{"a=>b", "b=>a"}},
		{"a name that does not exist", []string{"x=>cur/none", "cur=>v1"}},
		{"to the archive's root and down", []string{"p/root=>..", "x=>p/root/p/y"}},
		{"a backslash that stays inside", []string{`x=>cur\y`, "cur=>v1"}},
	} {
		if at, err := readLinks(t, nil, c.entries...); !errors.Is(err, io.EOF) || untrusted.IsRefused(err) {
			t.Errorf("%s: %v at entry %d, want read", c.name, err, at)
		}
		slices.Reverse(c.entries)
		if at, err := readLinks(t, nil, c.entries...); !errors.Is(err, io.EOF) || untrusted.IsRefused(err) {
			t.Errorf("%s, in the other order: %v at entry %d, want read", c.name, err, at)
		}
	}
}

// R-ARCH-028: a link whose way leads through more than 40 links or back into itself is refused, and an archive whose links take more work
// to follow than the bound is one bound crossed. Unit, archives of a few kilobytes, milliseconds.
func TestR_ARCH_028_AWayOfLinksThatCannotBeFollowedIsRefused(t *testing.T) {
	var chain []string
	for i := range 41 {
		chain = append(chain, fmt.Sprintf("l%d=>l%d/x", i, i+1))
	}
	chain = append(chain, "l41=>end") // l0 leads through l1 to l41
	for _, c := range []struct {
		name    string
		entries []string
		says    string
	}{
		{"41 links", chain, `entry "l41" is a link through which the link "l0" to "l1/x" leads through more than 40 links of the archive`},
		{"a loop on the way", []string{"x=>a/y", "a=>b/z", "b=>a/z"}, "which leads through more than 40 links"},
		{"a link through itself", []string{"a=>a/x"}, `entry "a" is a link to "a/x", which leads through more than 40 links of the archive, first through the link "a"`},
	} {
		at, err := readLinks(t, nil, c.entries...)
		if !untrusted.IsRefused(err) || !strings.Contains(err.Error(), c.says) || at != len(c.entries) {
			t.Errorf("%s: %v at entry %d, want the last refused with %q", c.name, err, at, c.says)
		}
	}
	few := []string{"cur=>v1", "a=>cur/x", "b=>cur/x"}
	const work = 9 * untrusted.LinkStepBytes // v1; for each of the two cur, then v1 and x through it and x below it; the names are less than a step
	if at, err := readLinks(t, []untrusted.TarOption{untrusted.LinkWork(work + 64)}, few...); !errors.Is(err, io.EOF) {
		t.Errorf("within the work: %v at entry %d", err, at)
	}
	if at, err := readLinks(t, []untrusted.TarOption{untrusted.LinkWork(work - 64)}, few...); at != 3 || !untrusted.IsTooLarge(err) ||
		!strings.Contains(err.Error(), "take more work to follow") {
		t.Errorf("past the work: %v at entry %d", err, at)
	}
}
