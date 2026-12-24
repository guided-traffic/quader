package untrusted_test

import (
	"archive/tar"
	"bytes"
	"context"
	"errors"
	"io"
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
// target and counted against the entries, and nothing is read through it; without the option, and for a hard link always, the link is
// refused.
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

// Q-ANS-91: a link with an absolute target, one that leaves the archive, one without a target and a hard link are refused with a
// sentence that names the entry.
func TestR_ANS_010_ALinkThatLeavesTheArchiveIsRefusedByName(t *testing.T) {
	for name, c := range map[string]struct {
		entry, target string
		typ           byte
		says          string
	}{
		"an absolute target":       {"plugins/x.py", "/etc/passwd", tar.TypeSymlink, "absolute path"},
		"a target above the root":  {"plugins/x.py", "../../etc/passwd", tar.TypeSymlink, "leaves the archive"},
		"one level above the root": {"x.py", "../x.py", tar.TypeSymlink, "leaves the archive"},
		"an empty target":          {"plugins/x.py", "", tar.TypeSymlink, "without a usable target"},
		"a hard link":              {"plugins/x.py", "README.md", tar.TypeLink, "is a hard link"},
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
// with what it costs to keep; an archive without a link counts its names alone. Unit, archives of a few hundred bytes, milliseconds.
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
	for _, c := range []struct {
		name    string
		bound   int64
		entries []string
	}{
		{"files", 6, []string{"p/a", "p/b"}},
		{"a link in a folder", 3 + 2 + 2*step, []string{"p/a=>x"}},
		{"two links in one folder", 6 + 3 + 3*step, []string{"p/a=>x", "p/b=>x"}},
	} {
		if n, err := read(c.bound, c.entries...); n != len(c.entries) || !errors.Is(err, io.EOF) {
			t.Errorf("%s at the bound: %d entries, %v", c.name, n, err)
		}
		if n, err := read(c.bound-1, c.entries...); n != len(c.entries)-1 || !untrusted.IsTooLarge(err) || !strings.Contains(err.Error(), "entry names") {
			t.Errorf("%s, a byte past the bound: %d entries, %v", c.name, n, err)
		}
	}
}
