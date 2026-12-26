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

// hardArchive builds an archive of entries as a table spells them: "name=file" is a hard link, "name=>target" a symbolic one, "name/" a
// folder, anything else a file of one byte.
func hardArchive(t *testing.T, entries ...string) []byte {
	t.Helper()
	return tarGz(t, func(tw *tar.Writer) {
		for _, n := range entries {
			if name, target, ok := strings.Cut(n, "=>"); ok {
				symlink(t, tw, name, target, tar.TypeSymlink)
			} else if name, target, ok := strings.Cut(n, "="); ok {
				symlink(t, tw, name, target, tar.TypeLink)
			} else if strings.HasSuffix(n, "/") {
				symlink(t, tw, n, "", tar.TypeDir)
			} else {
				file(t, tw, n, "x")
			}
		}
	})
}

// walkHard reads an archive to its end with HardLinks and the options given.
func walkHard(archive []byte, l untrusted.Limits, opts ...untrusted.TarOption) (out []untrusted.Entry, err error) {
	tr := untrusted.NewTarGz(context.Background(), bytes.NewReader(archive), l, append(opts, untrusted.ContainedSymlinks(), untrusted.HardLinks())...)
	for {
		e, err := tr.Next()
		if errors.Is(err, io.EOF) && !untrusted.IsRefused(err) {
			return out, nil
		}
		if err != nil {
			return out, err
		}
		if e.Hard {
			if _, err := tr.ReadEntry(0); !untrusted.IsRefused(err) {
				return out, errors.New("a hard link has content")
			}
		}
		out = append(out, e)
	}
}

// R-ARCH-028, Q-ARCH-10800: with HardLinks a hard link to an earlier regular file is handed out as a second name of it, one to a hard
// link as a name of that one's file, without content; it counts as an entry and not as unpacked bytes. Any other hard link is refused at
// its entry. Unit, archives of a few hundred bytes, milliseconds.
func TestR_ARCH_028_AHardLinkIsASecondNameOfAnEarlierFile(t *testing.T) {
	good := hardArchive(t, "./lib/a", "lib/b=./lib/a", "c=lib/b", "lib/z=lib/a")
	entries, err := walkHard(good, untrusted.Limits{StreamBytes: 1})
	if err != nil || len(entries) != 4 {
		t.Fatalf("%d entries, %v", len(entries), err)
	}
	for _, e := range entries[1:] {
		if !e.Hard || e.Link || e.Dir || e.Target != "lib/a" || e.Size != 0 {
			t.Errorf("%+v, want a hard link to lib/a", e)
		}
	}
	if _, err := walkHard(good, untrusted.Limits{Entries: 3}); !untrusted.IsTooLarge(err) {
		t.Errorf("four entries past a bound of three: %v", err)
	}

	for _, c := range []struct {
		name    string
		entries []string
		says    string
	}{
		{"to no entry", []string{"a", "b=x"}, `entry "b" is a hard link to "x", which is no earlier file`},
		{"to a later file", []string{"b=a", "a"}, "no earlier file"},
		{"to itself", []string{"a", "a=a"}, `the name "a" is used by two entries`},
		{"to a folder", []string{"a/", "b=a"}, "no earlier file"},
		{"to a symbolic link", []string{"a", "l=>a", "b=l"}, "no earlier file"},
		{"through a symbolic link", []string{"lib/a", "l=>lib", "b=l/a"}, "no earlier file"},
		{"to a file whose place a symbolic link has taken", []string{"d/a", "d/A=>../x", "b=d/a"}, `which leads through the link "d/A"`},
		{"to a path through ..", []string{"a", "d/", "b=d/../a"}, "no earlier file"},
		{"out of the archive", []string{"a", "b=../a"}, "no earlier file"},
		{"to an absolute path", []string{"a", "b=/a"}, "no earlier file"},
		{"to nothing", []string{"a", "b="}, "no earlier file"},
		{"written through a symbolic link", []string{"a", "l=>lib", "l/b=a"}, `lies below the link "l"`},
		{"a name twice", []string{"a", "b=a", "b"}, `the name "b" is used by two entries`},
	} {
		read, err := walkHard(hardArchive(t, c.entries...), untrusted.Limits{})
		if !untrusted.IsRefused(err) || !strings.Contains(err.Error(), c.says) || len(read) != len(c.entries)-1 && c.name != "to a later file" {
			t.Errorf("%s: %v after %d entries, want %q", c.name, err, len(read), c.says)
		}
	}

	sized := tarGz(t, func(tw *tar.Writer) {
		file(t, tw, "a", "x")
		if err := tw.WriteHeader(&tar.Header{Name: "b", Linkname: "a", Typeflag: tar.TypeLink, Size: 512}); err != nil {
			t.Fatal(err)
		}
	})
	if _, err := walkHard(sized, untrusted.Limits{}); !untrusted.IsRefused(err) || !strings.Contains(err.Error(), "declares content") {
		t.Errorf("a hard link of 512 bytes: %v", err)
	}
}

// R-ARCH-028, Q-ARCH-1586, Q-ARCH-10800: a file that is one with a reserved member has one spelling under each of its names, whichever
// comes first; other files keep theirs, and the spellings kept count against the bound of the names. Unit, archives of a few hundred
// bytes, milliseconds.
func TestR_ARCH_028_AFileThatIsOneWithAReservedMemberHasOneSpelling(t *testing.T) {
	reserved := untrusted.ReservedNames(untrusted.Reserve("info/index.json"))
	for _, c := range []struct {
		name    string
		entries []string
		refused bool
	}{
		{"the member is the link, a spelling later", []string{"info/x", "info/index.json=info/x", "info/X"}, true},
		{"a spelling before the link", []string{"info/X", "info/x", "info/index.json=info/x"}, true},
		{"the member is the file", []string{"info/index.json", "x=info/index.json", "X"}, true},
		{"a third name of it", []string{"info/x", "y=info/x", "info/index.json=y", "Y"}, true},
		{"a hard link at the other spelling", []string{"info/index.json", "z", "x=info/index.json", "X=z"}, true},
		{"a backslash", []string{"d/x", "info/index.json=d/x", `d\x`}, true},
		{"files that are not the member", []string{"info/index.json", "a", "b=a", "B", "A", "c=info/index.json"}, false},
	} {
		_, err := walkHard(hardArchive(t, c.entries...), untrusted.Limits{}, reserved)
		if c.refused && (!untrusted.IsRefused(err) || !strings.Contains(err.Error(), `one with "info/index.json"`)) || !c.refused && err != nil {
			t.Errorf("%s: %v, refused: %v", c.name, err, c.refused)
		}
	}

	// B is kept as b beside its name: one byte more than the names.
	names := []string{"a", "B", "c=a"}
	if _, err := walkHard(hardArchive(t, names...), untrusted.Limits{}, reserved, untrusted.NameBytes(4)); err != nil {
		t.Errorf("at the bound: %v", err)
	}
	if _, err := walkHard(hardArchive(t, names...), untrusted.Limits{}, reserved, untrusted.NameBytes(3)); !untrusted.IsTooLarge(err) {
		t.Errorf("a byte past the bound: %v", err)
	}
}
