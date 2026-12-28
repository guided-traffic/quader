package untrusted_test

import (
	"archive/tar"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"math/rand"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/formats/untrusted"
)

// listing walks an archive and returns its entries as "name", "name/" and "name=>target". read, when set, is called at every entry.
func listing(archive []byte, read func(*untrusted.TarReader, untrusted.Entry), opts ...untrusted.TarOption) (got []string, err error) {
	tr := untrusted.NewTarGz(context.Background(), bytes.NewReader(archive), untrusted.Limits{}, append(opts, untrusted.ContainedSymlinks())...)
	for {
		e, err := tr.Next()
		if errors.Is(err, io.EOF) && !untrusted.IsRefused(err) {
			return got, nil
		}
		if err != nil {
			return got, err
		}
		if e.Link {
			e.Name += "=>" + e.Linkname
		}
		got = append(got, e.Name)
		if read != nil {
			read(tr, e)
		}
	}
}

// R-ARCH-028: before an entry stands no extension header, one PAX header, or a GNU long name and a GNU long link; every other form, which
// two unpackers read as two different files, refuses the archive with a sentence that names the entry and the headers. Unit, archives of
// 1 to 4 KiB built block by block, milliseconds.
func TestR_ARCH_028_AnEntryHasOneExtensionHeaderOfAKind(t *testing.T) {
	const reg, sym = tar.TypeReg, tar.TypeSymlink
	pax := func(kv ...string) []byte {
		var b strings.Builder
		for i := 0; i < len(kv); i += 2 {
			b.WriteString(record(kv[i], kv[i+1]))
		}
		return member(tar.TypeXHeader, "PaxHeaders/b", b.String(), "")
	}
	long := func(name string) []byte { return member(tar.TypeGNULongName, "././@LongLink", name+"\x00", "") }
	longLink := func(target string) []byte { return member(tar.TypeGNULongLink, "././@LongLink", target+"\x00", "") }
	a, b, last := member(reg, "a", "first", ""), member(reg, "b", "content", ""), member(reg, "z", "last", "")
	link := patched(member(sym, "l", "", ""), 157, "a")
	n, l := strings.Repeat("n", 120), strings.Repeat("t", 120)
	for _, c := range []struct {
		name    string
		entry   []byte // between the entries a and z
		opt     untrusted.TarOption
		entries string // what is read between them; "" where the archive is refused
		says    string
	}{
		{"none", b, nil, "b", ""},
		{"a PAX path", join(pax("path", "c"), b), nil, "c", ""},
		{"a PAX path and linkpath", join(pax("path", n, "linkpath", l), link), nil, n + "=>" + l, ""},
		{"a vendor's record of 1,500 bytes", join(pax("VENDOR.attribute", strings.Repeat("v", 1500)), b), nil, "b", ""},
		{"a GNU long name", join(long(n), b), nil, n, ""},
		{"a GNU long link, then a long name", join(longLink(l), long(n), link), nil, n + "=>" + l, ""},
		{"a GNU long name, then a long link", join(long(n), longLink(l), link), nil, n + "=>" + l, ""},
		{"one before each of two entries", join(pax("path", "c"), b, long("d"), b), nil, "c d", ""},

		{"two PAX headers, the first with a path", join(pax("path", "c"), pax("mtime", "1"), b), nil, "", `entry "b" has two PAX headers`},
		{"two, the second with a path", join(pax("mtime", "1"), pax("path", "c"), b), nil, "", `entry "c" has two PAX headers`},
		{"two alike", join(pax("path", "c"), pax("path", "c"), b), nil, "", `entry "c" has two PAX headers`},
		{"three", join(pax("path", "c"), pax("path", "c"), pax("path", "c"), b), nil, "", `the entry after "a" has two PAX headers`},
		{"two GNU long names", join(long("c"), long("d"), b), nil, "", `entry "d" has two GNU long names`},
		{"two GNU long links", join(longLink("c"), longLink("d"), link), nil, "", `entry "l" has two GNU long links`},
		{"a PAX path, then a GNU long name", join(pax("path", "c"), long("d"), b), nil, "", `entry "d" has a PAX header and a GNU long name`},
		{"a GNU long name, then a PAX path", join(long("d"), pax("path", "c"), b), nil, "", `entry "d" has a PAX header and a GNU long name`},
		{"a PAX time, then a GNU long name", join(pax("mtime", "1"), long("d"), b), nil, "", `has a PAX header and a GNU long name`},
		{"a GNU long name, then a PAX time", join(long("d"), pax("mtime", "1"), b), nil, "", `has a PAX header and a GNU long name`},
		{"a PAX linkpath, then a GNU long link", join(pax("linkpath", "c"), longLink("d"), link), nil, "", `entry "l" has a PAX header and a GNU long link`},
		{"a GNU long link, then a PAX linkpath", join(longLink("d"), pax("linkpath", "c"), link), nil, "", `entry "l" has a PAX header and a GNU long link`},
		{"a path twice", join(pax("path", "c", "path", "d"), b), nil, "", `the PAX header of entry "d" names a record twice`},
		{"a time twice", join(pax("mtime", "1", "mtime", "1"), b), nil, "", `the PAX header of entry "b" names a record twice`},
		{"an empty path", join(pax("path", ""), b), nil, "", `the PAX header of entry "b" holds an empty "path"`},
		{"an empty linkpath", join(pax("linkpath", ""), link), nil, "", `the PAX header of entry "l" holds an empty "linkpath"`},
		{"an empty size", join(pax("size", ""), b), nil, "", `the PAX header of entry "b" holds an empty "size"`},
		{"a GNU long name without content", join(member(tar.TypeGNULongName, "././@LongLink", "", ""), b), nil, "", `entry "b" has a GNU long header that holds no name`},
		{"a GNU long name that begins with a zero byte", join(long("\x00c"), b), nil, "", `entry "b" has a GNU long header that holds no name`},
		{
			"a size that is not octal", join(member(tar.TypeXHeader, "x", record("path", "c"), "\x80\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x09"), b), nil, "",
			`entry "c" has an extension header whose size is not an octal number`,
		},
		{"a sparse entry of the old form", patched(member(tar.TypeGNUSparse, "b", "", ""), 257, "ustar  \x00"), nil, "", `entry "b" is a sparse file`},
		{"a sparse entry of PAX", join(pax("GNU.sparse.major", "1", "GNU.sparse.minor", "0", "GNU.sparse.name", "c", "GNU.sparse.realsize", "9"),
			member(reg, "b", "0\n"+strings.Repeat("\x00", 510), "")), nil, "", "is a sparse file"},
		{"an extension header of type X", join(member('X', "x", record("path", "c"), ""), b), nil, "", `entry "x" is an extension header of type "X"`},
		{
			"before a global header", join(pax("path", "c"), member(tar.TypeXGlobalHeader, "g", record("comment", "c"), "")), untrusted.GlobalHeaders(), "",
			"is not the first header of the archive",
		},
		{
			"two before the entry a walk ends at", join(pax("path", "stop"), pax("mtime", "1"), b),
			untrusted.StopBefore(func(name string) bool { return name == "b" }), "", `entry "b" has two PAX headers`,
		},

		{"none, where the format admits none", b, untrusted.NoExtensionHeaders(), "b", ""},
		{"a PAX header, where it admits none", join(pax("mtime", "1"), b), untrusted.NoExtensionHeaders(), "", `entry "b" has a PAX header, and an archive of this format holds none`},
		{"a GNU long name, where it admits none", join(long("c"), b), untrusted.NoExtensionHeaders(), "", `entry "c" has a GNU long name, and`},
		{"a GNU long link, where it admits none", join(longLink("c"), link), untrusted.NoExtensionHeaders(), "", `entry "l" has a GNU long link, and`},
	} {
		var opts []untrusted.TarOption
		if c.opt != nil {
			opts = append(opts, c.opt)
		}
		got, err := listing(members(a, c.entry, last), nil, opts...)
		if c.says == "" {
			if want := "a " + c.entries + " z"; err != nil || strings.Join(got, " ") != want {
				t.Errorf("%s: read %q, %v, want %q", c.name, got, err, want)
			}
		} else if !untrusted.IsRefused(err) || !strings.Contains(err.Error(), c.says) {
			t.Errorf("%s: read %q, %v, want a refusal with %q", c.name, got, err, c.says)
		}
	}
	for _, ext := range [][]byte{pax("path", "c"), long("c"), longLink("c")} {
		if got, err := listing(members(a, ext), nil); !untrusted.IsRefused(err) || !strings.Contains(err.Error(), "the archive ends in an extension header") {
			t.Errorf("type %q at the archive's end: read %q, %v", ext[156], got, err)
		}
	}
	global := member(tar.TypeXGlobalHeader, "g", record("comment", "c"), "")
	if got, err := listing(members(global, pax("path", "c"), b), nil, untrusted.GlobalHeaders()); err != nil || strings.Join(got, " ") != "c" {
		t.Errorf("a PAX header after the global one: read %q, %v", got, err)
	}
	twice := member(tar.TypeXGlobalHeader, "g", record("comment", "c")+record("comment", "d"), "")
	if _, err := listing(members(twice, b), nil, untrusted.GlobalHeaders()); !untrusted.IsRefused(err) || !strings.Contains(err.Error(), "names a record twice") {
		t.Errorf("a global header with two comments: %v", err)
	}
}

// R-ARCH-028: a PAX header holds no record with a line break in its key or value, no size but the plain number of the entry's own header, and no
// record that changes how much of an entry is written; the refusal names the entry and the record. Unit, archives of 2 KiB, milliseconds.
func TestR_ARCH_028_ARecordThatReadersCutDifferentlyIsRefused(t *testing.T) {
	const sizes = `entry "b" holds a size other than the plain number in the entry's own header`
	for _, c := range []struct{ name, key, value, says string }{
		{"a line break in a value", "comment", "a\nb", `the PAX header of entry "b" holds a line break in the record "comment"`},
		{"a line break at a value's end", "comment", "a\n", `holds a line break in the record "comment"`},
		{"a line break in a key", "VENDOR.a\nb", "c", `holds a line break in the record "VENDOR.a\nb"`},
		{"a size with a sign", "size", "+2", sizes},
		{"a size with a space", "size", "2 ", "is not a valid"},
		{"a size that is not the header's", "size", "1", sizes},
		{"the size of a sparse file on the disk", "SCHILY.realsize", "2", `the PAX header of entry "b" holds the record "SCHILY.realsize"`},
		{"the holes of a sparse file", "SUN.holesdata", " 0 2", `holds the record "SUN.holesdata"`},
	} {
		header := member(tar.TypeXHeader, "x", record(c.key, c.value), "")
		got, err := listing(members(header, member(tar.TypeReg, "b", "ab", "")), nil)
		if !untrusted.IsRefused(err) || !strings.Contains(err.Error(), c.says) {
			t.Errorf("%s: read %q, %v, want a refusal with %q", c.name, got, err, c.says)
		}
	}
}

// R-ARCH-028: every other record is admitted, whoever wrote it, and so are a header before a folder and an entry of the old type. Unit, archives
// of 2 KiB, milliseconds.
func TestR_ARCH_028_ARecordThatChangesNothingReadIsAdmitted(t *testing.T) {
	file, folder := member(tar.TypeReg, "b", "ab", ""), member(tar.TypeDir, "d/", "", "")
	for _, c := range []struct {
		key, value string
		entry      []byte
		want       string
	}{
		{"SCHILY.dev", "16777230", file, "b"},
		{"comment", "a b", file, "b"},
		{"hdrcharset", "BINARY", file, "b"},
		{"SCHILY.xattr.user.a", "\x01\x02", file, "b"},
		{"VENDOR.unknown", "a", file, "b"},
		{"size", "2", file, "b"},
		{"size", "0", folder, "d/"},
		{"path", "e/", folder, "e/"},
	} {
		got, err := listing(members(member(tar.TypeXHeader, "x", record(c.key, c.value), ""), c.entry), nil)
		if err != nil || strings.Join(got, " ") != c.want {
			t.Errorf("%s=%q: read %q, %v, want %q", c.key, c.value, got, err, c.want)
		}
	}
	if got, err := listing(members(member(0, "b", "ab", "")), nil); err != nil || strings.Join(got, " ") != "b" {
		t.Errorf("an entry of the old type: read %q, %v", got, err)
	}
}

func join(blocks ...[]byte) []byte { return bytes.Join(blocks, nil) }

// patched is a member with another value in a field of its header block, and the checksum that belongs to it.
func patched(member []byte, at int, value string) []byte {
	copy(member[at:], value)
	copy(member[148:156], "        ")
	sum := 0
	for _, b := range member[:512] {
		sum += int(b)
	}
	copy(member[148:], fmt.Sprintf("%06o\x00 ", sum))
	return member
}

// R-ARCH-028: the guard over the header blocks keeps in step with archive/tar: 300 archives of its own writer read as they were written,
// whatever the content looks like and however much of it is read. Unit, archives of a few KiB, 0.1 s.
func TestR_ARCH_028_TheGuardKeepsStepWithTheReader(t *testing.T) {
	r := rand.New(rand.NewSource(28)) //nolint:gosec // a fixed sequence
	formats := []tar.Format{tar.FormatUSTAR, tar.FormatPAX, tar.FormatGNU}
	extension := member(tar.TypeXHeader, "x", record("path", "never"), "")
	for round := range 300 {
		var want []string
		format := formats[round%len(formats)]
		name := func(i int) string {
			if format == tar.FormatUSTAR || r.Intn(2) == 0 {
				return fmt.Sprintf("d/%d", i)
			}
			return fmt.Sprintf("d/%s%d", strings.Repeat("n", 90+r.Intn(500)), i)
		}
		archive := tarGz(t, func(tw *tar.Writer) {
			for i := range 1 + r.Intn(12) {
				h := &tar.Header{Name: name(i), Mode: 0o644, Typeflag: tar.TypeReg, Format: format}
				var body []byte
				switch r.Intn(6) {
				case 0:
					h.Name += "/"
					h.Typeflag = tar.TypeDir
				case 1:
					h.Typeflag, h.Linkname = tar.TypeSymlink, name(i)
				case 2: // content that looks like header blocks
					body = bytes.Repeat(extension, 1+r.Intn(3))
				case 3:
					body = make([]byte, 512*r.Intn(4))
				default:
					body = make([]byte, r.Intn(1500))
					r.Read(body)
				}
				h.Size = int64(len(body))
				if err := tw.WriteHeader(h); err != nil {
					t.Fatal(err)
				}
				if _, err := tw.Write(body); err != nil {
					t.Fatal(err)
				}
				if h.Linkname != "" {
					h.Name += "=>" + h.Linkname
				}
				want = append(want, h.Name)
			}
		})
		got, err := listing(archive, func(tr *untrusted.TarReader, e untrusted.Entry) {
			switch r.Intn(4) {
			case 0:
				_, _ = tr.Read(make([]byte, 1+r.Intn(700)))
			case 1:
				_, _ = tr.Stream(io.Discard)
			case 2:
				_, _ = tr.ReadEntry(0)
			}
		})
		if err != nil || strings.Join(got, "\n") != strings.Join(want, "\n") {
			t.Fatalf("round %d, %v: read %q, %v, want %q", round, format, got, err, want)
		}
	}
}

// R-ARCH-028: what the writers of real packages make of a link whose name and target are both long reads as written. Unit, four archives
// below 1 KiB each (testdata/tar/make-fixtures.sh), milliseconds.
func TestR_ARCH_028_TheExtensionHeadersOfRealWritersAreRead(t *testing.T) {
	files, _ := filepath.Glob("testdata/tar/*.tar.gz")
	if len(files) != 4 {
		t.Fatalf("fixtures %q, want 4", files)
	}
	n, l := strings.Repeat("n", 120), strings.Repeat("t", 120)
	for _, f := range files {
		archive, err := os.ReadFile(f) //nolint:gosec // a fixture
		if err != nil {
			t.Fatal(err)
		}
		if got, err := listing(archive, nil); err != nil || strings.Join(got, " ") != "tree/ tree/"+n+"=>"+l+" tree/file" {
			t.Errorf("%s: read %q, %v", f, got, err)
		}
	}
}
