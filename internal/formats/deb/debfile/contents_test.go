package debfile

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"errors"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/formats/formattest"
	"github.com/guided-traffic/quader/internal/formats/untrusted"
)

func readFixture(t *testing.T, name string) []byte {
	t.Helper()
	b, err := os.ReadFile("testdata/" + name)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func contentsOf(t *testing.T, deb []byte, pkg string) (*Contents, error) {
	t.Helper()
	return ReadContents(context.Background(), bytes.NewReader(deb), int64(len(deb)), pkg)
}

func gz(t *testing.T, s string) string {
	t.Helper()
	var b bytes.Buffer
	w := gzip.NewWriter(&b)
	if _, err := w.Write([]byte(s)); err != nil {
		t.Fatal(err)
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	return b.String()
}

// dataDeb is a package file whose data archive holds the entries, compressed by how.
func dataDeb(t *testing.T, how string, data []byte) []byte {
	t.Helper()
	return arOf(
		arMember{"debian-binary", "2.0\n"},
		arMember{"control.tar.gz", string(compress(t, ".gz", tarOf(t, tarEntry{name: "./control", data: goodControl})))},
		arMember{"data.tar" + how, string(compress(t, how, data))},
	)
}

func wantRefusal(t *testing.T, err error, reason string) {
	t.Helper()
	var r *Refusal
	if !errors.As(err, &r) || r.Reason != reason {
		t.Fatalf("err = %v, want the refusal %s", err, reason)
	}
}

// lower sets a bound for one test and puts it back after it.
func lower(t *testing.T, set func()) {
	t.Helper()
	saved := bounds
	set()
	t.Cleanup(func() { bounds = saved })
}

// R-DEB-039: the package files dpkg-deb built with xz, Zstandard and gzip are read alike: the changelog, the copyright with its
// licences from the machine-readable fields, and the file list with the link as a name and its target, never followed.
func TestR_DEB_039_ThePackageFilesOfDpkgDebAreRead(t *testing.T) {
	for _, how := range []string{"xz", "zstd", "gzip"} {
		c, err := contentsOf(t, readFixture(t, "quader-docs_1.2.0-1_all."+how+".deb"), "quader-docs")
		if err != nil {
			t.Fatalf("%s: %v", how, err)
		}
		if !strings.HasPrefix(c.Changelog, "quader-docs (1.2.0-1) unstable; urgency=medium") || c.ChangelogFile != "changelog.Debian.gz" ||
			c.ChangelogTruncated || strings.Count(c.Changelog, "\n -- ") != 3 {
			t.Errorf("%s: changelog %q (%s)", how, c.Changelog, c.ChangelogFile)
		}
		if !strings.HasPrefix(c.Copyright, "Format: https://www.debian.org/") || strings.Join(c.Licenses, ",") != "Apache-2.0,GPL-2+" {
			t.Errorf("%s: copyright %q, licences %v", how, c.Copyright, c.Licenses)
		}
		var paths []string
		for _, f := range c.Files {
			p := f.Path
			if f.Kind == "link" {
				p += " -> " + f.Target
			}
			paths = append(paths, p)
		}
		// The archive's order: dpkg-deb writes the symbolic links after every other entry.
		want := "/usr/bin/quader-docs,/usr/share/doc/quader-docs/changelog.Debian.gz,/usr/share/doc/quader-docs/copyright," +
			"/usr/share/man/man1/quader-docs.1.gz,/usr/bin/qd -> quader-docs"
		if strings.Join(paths, ",") != want || c.FileCount != 5 {
			t.Errorf("%s: files %v (%d)", how, paths, c.FileCount)
		}
	}
}

// R-DEB-039: a data archive that inflates past the cap is refused without being inflated further (a bomb is a small file), and so is
// one with more entries than the walk reads, one compressed with bzip2, one that is no tar and one whose reading takes too long.
func TestR_DEB_039_TheReaderStopsAtItsBounds(t *testing.T) {
	lower(t, func() { bounds.inflated, bounds.entries = 1<<20, 100 })
	bomb := tarOf(t, tarEntry{name: "./usr/share/zeros", data: string(make([]byte, 4<<20))})
	for _, how := range []string{".gz", ".xz", ".zst"} {
		deb := dataDeb(t, how, bomb)
		if len(deb) > 64<<10 {
			t.Fatalf("%s: the bomb is %d bytes", how, len(deb))
		}
		_, err := contentsOf(t, deb, "a")
		wantRefusal(t, err, ReasonTooLarge)
	}
	var many []tarEntry
	for i := range 101 {
		many = append(many, tarEntry{name: fmt.Sprintf("./f%d", i)})
	}
	_, err := contentsOf(t, dataDeb(t, ".gz", tarOf(t, many...)), "a")
	wantRefusal(t, err, ReasonTooManyEntries)

	_, err = contentsOf(t, dataDeb(t, ".bz2", []byte("BZh9")), "a")
	wantRefusal(t, err, ReasonUnsupportedCompression)
	_, err = contentsOf(t, dataDeb(t, ".gz", []byte(strings.Repeat("not a tar archive", 100))), "a")
	wantRefusal(t, err, ReasonInvalidArchive)
	_, err = contentsOf(t, []byte("!<arch>\nnot an archive"), "a")
	wantRefusal(t, err, ReasonInvalidArchive)

	lower(t, func() { bounds.timeout = time.Nanosecond })
	_, err = contentsOf(t, dataDeb(t, ".gz", tarOf(t, many[:50]...)), "a")
	wantRefusal(t, err, ReasonTimeout)
}

// R-DEB-039: what is kept is bounded: the newest part of a long changelog ends with a whole entry, the copyright file is cut at a line,
// the file list keeps its first entries and counts all of them; a link in place of the documentation directory is named, not followed.
func TestR_DEB_039_WhatIsKeptIsBounded(t *testing.T) {
	lower(t, func() { bounds.files, bounds.changelog = 3, 1000 })
	var log strings.Builder
	for i := 30; i > 0; i-- {
		fmt.Fprintf(&log, "a (1.%d) unstable; urgency=low\n\n  * Change %d.\n\n -- A <a@example.org>  Thu, 01 Jan 2026 00:00:00 +0000\n\n", i, i)
	}
	copyright := strings.Repeat("Copyright line of the upstream.\n", 3000)
	data := tarOf(t,
		tarEntry{name: "./usr/", typeflag: tar.TypeDir},
		tarEntry{name: "./usr/share/doc/a/changelog.Debian.gz", data: gz(t, log.String())},
		tarEntry{name: "./usr/share/doc/a/copyright", data: copyright},
		tarEntry{name: "./usr/share/doc/a-dev", typeflag: tar.TypeSymlink, link: "a"},
		tarEntry{name: "./dev/null-ish", typeflag: tar.TypeChar},
		tarEntry{name: "./etc/passwd", typeflag: tar.TypeSymlink, link: "/etc/shadow"},
	)
	c, err := contentsOf(t, dataDeb(t, ".gz", data), "a")
	if err != nil {
		t.Fatal(err)
	}
	if !c.ChangelogTruncated || len(c.Changelog) > 1000 || !strings.HasPrefix(c.Changelog, "a (1.30)") ||
		!strings.HasSuffix(c.Changelog, "+0000\n") {
		t.Errorf("changelog (%d bytes, cut %v): %q", len(c.Changelog), c.ChangelogTruncated, c.Changelog)
	}
	if !c.CopyrightTruncated || len(c.Copyright) > MaxCopyright || !strings.HasSuffix(c.Copyright, "upstream.\n") || c.Licenses != nil {
		t.Errorf("copyright (%d bytes, cut %v), licences %v", len(c.Copyright), c.CopyrightTruncated, c.Licenses)
	}
	if len(c.Files) != 3 || c.FileCount != 5 {
		t.Errorf("files %+v of %d", c.Files, c.FileCount)
	}

	dev, err := contentsOf(t, dataDeb(t, ".gz", data), "a-dev")
	if err != nil || dev.DocLink != "a" || dev.Changelog != "" || dev.Copyright != "" {
		t.Errorf("a-dev: %+v, %v", dev, err)
	}
	native, err := contentsOf(t, dataDeb(t, "", tarOf(t, tarEntry{name: "usr/share/doc/a/changelog.gz", data: gz(t, "a (2) unstable; urgency=low\n")})), "a")
	if err != nil || native.ChangelogFile != "changelog.gz" || native.Changelog != "a (2) unstable; urgency=low\n" {
		t.Errorf("native: %+v, %v", native, err)
	}
}

// R-DEB-039: the bound of the kept names counts the target of a link with its path, so a list of links ends at it as a list of files does.
func TestR_DEB_039_ALinksTargetCountsWithTheKeptNames(t *testing.T) {
	const target, links = 4000, 300
	entries := make([]tarEntry, 0, links)
	for i := range links {
		entries = append(entries, tarEntry{name: fmt.Sprintf("./usr/lib/a/%03d", i), typeflag: tar.TypeSymlink, link: strings.Repeat("t", target)})
	}
	c, err := contentsOf(t, dataDeb(t, ".gz", tarOf(t, entries...)), "a")
	if err != nil {
		t.Fatal(err)
	}
	kept := 0
	for _, f := range c.Files {
		kept += len(f.Path) + len(f.Target)
	}
	if kept > MaxFileNames+len(c.Files) || len(c.Files) < MaxFileNames/target-2 || c.FileCount != links {
		t.Errorf("kept %d of %d links with %d bytes of names", len(c.Files), c.FileCount, kept)
	}
}

// R-DEB-039: a changelog or copyright line that is not UTF-8 is read as ISO-8859-1, the encoding of older packages, and a UTF-8 line
// of the same file stays as it is: the letters show, not replacement characters.
func TestR_DEB_039_ALatin1ChangelogShowsItsLetters(t *testing.T) {
	log := "a (1.0) unstable; urgency=low\n\n  * Fix f\xfcr M\xfcller.\n  * Gr\xc3\xbc\xc3\x9fe.\n\n -- J\xf6rg <j@example.org>  Thu, 01 Jan 2026 00:00:00 +0000\n"
	data := tarOf(t,
		tarEntry{name: "./usr/share/doc/a/changelog.Debian.gz", data: gz(t, log)},
		tarEntry{name: "./usr/share/doc/a/copyright", data: "Copyright 1999 Fran\xe7ois\n"},
	)
	c, err := contentsOf(t, dataDeb(t, ".gz", data), "a")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"Fix f\u00fcr M\u00fcller.", "Gr\u00fc\u00dfe.", "-- J\u00f6rg"} {
		if !strings.Contains(c.Changelog, want) {
			t.Errorf("changelog lacks %q: %q", want, c.Changelog)
		}
	}
	if c.Copyright != "Copyright 1999 Fran\u00e7ois\n" {
		t.Errorf("copyright %q", c.Copyright)
	}
}

// R-DEB-039: a store that fails is no refusal: the error is the caller's to try again.
func TestR_DEB_039_AStoreThatFailsIsTriedAgain(t *testing.T) {
	deb := readFixture(t, "quader-docs_1.2.0-1_all.gzip.deb")
	failing := errors.New("the store is down")
	_, err := ReadContents(context.Background(), failingAt{bytes.NewReader(deb), failing}, int64(len(deb)), "quader-docs")
	if !errors.Is(err, failing) {
		t.Fatalf("err = %v", err)
	}
}

type failingAt struct {
	r   *bytes.Reader
	err error
}

func (f failingAt) ReadAt(p []byte, off int64) (int, error) {
	if off > 100 {
		return 0, f.err
	}
	return f.r.ReadAt(p, off)
}

// R-ARCH-028 (architecture.md Q-ARCH-219300): a memory guard without room for the decoder of a member says nothing of the package. The
// upload's read and the read of the contents both end with its refusal, which is tried again, and keep none; with room, what was charged is given
// back. Milliseconds; one package
// under 1 KiB in two compressions.
func TestR_ARCH_028_AGuardWithoutRoomIsNoRefusalOfThePackage(t *testing.T) {
	for _, how := range []string{".xz", ".zst"} {
		deb := arOf(arMember{"debian-binary", "2.0\n"}, arMember{"control.tar" + how, string(compress(t, how, tarOf(t)))},
			arMember{"data.tar" + how, string(compress(t, how, tarOf(t)))})
		var room formattest.WorkLedger
		if _, err := ReadContents(room.In(t.Context()), bytes.NewReader(deb), int64(len(deb)), "a"); err != nil || room.Charged == 0 || room.Held != 0 {
			t.Errorf("the contents of a %s package: %d bytes charged, %d held after the read, %v", how, room.Charged, room.Held, err)
		}
		full := formattest.WorkLedger{Refuse: true}
		if _, err := Read(full.In(t.Context()), bytes.NewReader(deb), int64(len(deb)), untrusted.DefaultLimits()); !untrusted.NoRoom(err) {
			t.Errorf("the upload of a %s package: %v", how, err)
		}
		if c, err := ReadContents(full.In(t.Context()), bytes.NewReader(deb), int64(len(deb)), "a"); !untrusted.NoRoom(err) {
			t.Errorf("the contents of a %s package: %+v, %v", how, c, err)
		}
	}
}
