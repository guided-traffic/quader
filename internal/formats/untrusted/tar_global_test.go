package untrusted_test

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"errors"
	"fmt"
	"io"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/formats/untrusted"
)

// gitArchive is a tar.gz as `git archive` writes it: a PAX global header with the commit first, then a directory and an executable file.
func gitArchive(t *testing.T) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := gzip.NewWriter(&buf)
	tw := tar.NewWriter(zw)
	for _, h := range []tar.Header{
		{Name: "pax_global_header", Typeflag: tar.TypeXGlobalHeader, PAXRecords: map[string]string{"comment": "0123abcd"}, Format: tar.FormatPAX},
		{Name: "repo-0123abcd/", Typeflag: tar.TypeDir, Mode: 0o775},
		{Name: "repo-0123abcd/run.sh", Typeflag: tar.TypeReg, Mode: 0o755, Size: 2},
	} {
		if err := tw.WriteHeader(&h); err != nil {
			t.Fatal(err)
		}
		if h.Size > 0 {
			_, _ = tw.Write([]byte("x\n"))
		}
	}
	_ = tw.Close()
	_ = zw.Close()
	return buf.Bytes()
}

// R-TF-017, Q-TF-65: with GlobalHeaders the PAX global header of `git archive` is passed over and counted against the entries, the
// other entries are handed out with their mode; without the option it is refused as an entry of an unsupported type.
func TestR_TF_017_APAXGlobalHeaderIsPassedOverWhenAdmitted(t *testing.T) {
	archive := gitArchive(t)
	tr := untrusted.NewTarGz(context.Background(), bytes.NewReader(archive), untrusted.Limits{}, untrusted.GlobalHeaders())
	var got []untrusted.Entry
	for {
		e, err := tr.Next()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			t.Fatal(err)
		}
		got = append(got, e)
	}
	if len(got) != 2 || got[0].Name != "repo-0123abcd/" || !got[0].Dir || got[1].Name != "repo-0123abcd/run.sh" || got[1].Mode != 0o755 {
		t.Errorf("entries %+v, want the directory and the script with mode 755", got)
	}
	if tr.Entries() != 3 {
		t.Errorf("counted %d entries, want 3 with the global header", tr.Entries())
	}
	if _, err := untrusted.NewTarGz(context.Background(), bytes.NewReader(archive), untrusted.Limits{Entries: 2}, untrusted.GlobalHeaders()).Next(); err != nil {
		t.Errorf("a bound of two entries refused the first: %v", err)
	}
	if _, err := untrusted.NewTarGz(context.Background(), bytes.NewReader(archive), untrusted.Limits{}).Next(); !untrusted.IsRefused(err) {
		t.Errorf("without the option: %v, want the global header refused", err)
	}
}

// member is one header block of a tar archive and the content after it, padded: what archive/tar's writer refuses to write by hand, as an
// extension header of its own or a size that is not the content's (size is the length of the body when it is empty).
func member(typ byte, name, body, size string) []byte {
	if size == "" {
		size = fmt.Sprintf("%011o", len(body))
	}
	h := make([]byte, 512, 512+len(body)+512)
	copy(h, name)
	copy(h[100:], "0000644\x000000000\x000000000\x00")
	copy(h[124:136], size)
	copy(h[136:], "00000000000\x00        ")
	h[156] = typ
	copy(h[257:], "ustar\x0000")
	sum := 0
	for _, b := range h {
		sum += int(b)
	}
	copy(h[148:], fmt.Sprintf("%06o\x00 ", sum))
	h = append(h, body...)
	return append(h, make([]byte, -len(body)&511)...)
}

// record is a record of a PAX header.
func record(k, v string) string {
	n := len(k) + len(v) + 3
	size := n + len(fmt.Sprint(n))
	if len(fmt.Sprint(size)) > len(fmt.Sprint(n)) {
		size++
	}
	return fmt.Sprintf("%d %s=%s\n", size, k, v)
}

// members is a tar.gz of the members and the two zero blocks at the end.
func members(ms ...[]byte) []byte {
	var buf bytes.Buffer
	zw := gzip.NewWriter(&buf)
	for _, m := range append(ms, make([]byte, 1024)) {
		_, _ = zw.Write(m)
	}
	_ = zw.Close()
	return buf.Bytes()
}

// R-ARCH-028: GlobalHeaders admits the header in the one form `git archive` writes, first in the archive with the record comment alone; any
// other record or place refuses the archive with a sentence that names it. Unit, archives below 2 KiB, milliseconds.
func TestR_ARCH_028_OnlyTheGlobalHeaderOfGitArchiveIsPassedOver(t *testing.T) {
	const g, x, l = tar.TypeXGlobalHeader, tar.TypeXHeader, tar.TypeGNULongName
	head := func(records ...string) []byte { return member(g, "pax_global_header", strings.Join(records, ""), "") }
	file := member(tar.TypeReg, "a/x", "content", "")
	last := member(tar.TypeReg, "a/y", "content", "")
	comment := head(record("comment", strings.Repeat("0a", 20)))
	const place = "is not the first header of the archive"
	for _, c := range []struct {
		name    string
		archive []byte
		says    string // "" where the archive is read
	}{
		{"a commit of 40 digits", members(comment, file, last), ""},
		{"a commit of 64 digits", members(head(record("comment", strings.Repeat("0a", 32))), file, last), ""},
		{"no global header", members(file, last), ""},

		{"mtime beside the comment", members(head(record("comment", "0a"), record("mtime", "1")), file, last), `the record "mtime"`},
		{"path", members(head(record("path", "b")), file, last), `the record "path"`},
		{"linkpath", members(head(record("linkpath", "b")), file, last), `the record "linkpath"`},
		{"size", members(head(record("size", "3")), file, last), `the record "size"`},
		{"a sparse file's name", members(head(record("GNU.sparse.name", "b")), file, last), `the record "GNU.sparse.name"`},
		{"uid", members(head(record("uid", "1")), file, last), `the record "uid"`},
		{"no record", members(head(), file, last), "holds no record"},
		{"a comment of 600 bytes", members(head(record("comment", strings.Repeat("a", 600))), file, last), "larger than 512 bytes"},
		{"a line break in the comment", members(head(record("comment", "a\nb")), file, last), "holds a line break in its comment"},
		{"two of them", members(comment, comment, file, last), place},
		{"after an entry", members(file, comment, last), place},
		{"behind a PAX header", members(member(x, "x", record("path", "b"), ""), comment, file, last), place},
		{"behind a GNU long name", members(member(l, "././@LongLink", "b\x00", ""), comment, file, last), place},
		{"without a record, behind an empty GNU long name", members(member(l, "././@LongLink", "", ""), head(), file, last), "holds no record"},
	} {
		names, err := namesWith(c.archive, untrusted.GlobalHeaders())
		if c.says == "" {
			if err != nil || strings.Join(names, " ") != "a/x a/y" {
				t.Errorf("%s: read %q, %v", c.name, names, err)
			}
		} else if !untrusted.IsRefused(err) || !strings.Contains(err.Error(), c.says) {
			t.Errorf("%s: read %q, %v, want a refusal with %q", c.name, names, err, c.says)
		}
		if _, err := namesWith(c.archive); c.name != "no global header" && !untrusted.IsRefused(err) {
			t.Errorf("%s, without the option: %v, want it refused", c.name, err)
		}
	}
}

// namesWith walks an archive with the options and returns the names of its entries.
func namesWith(archive []byte, opts ...untrusted.TarOption) (names []string, err error) {
	tr := untrusted.NewTarGz(context.Background(), bytes.NewReader(archive), untrusted.Limits{}, opts...)
	for {
		e, err := tr.Next()
		if errors.Is(err, io.EOF) && !untrusted.IsRefused(err) {
			return names, nil
		}
		if err != nil {
			return names, err
		}
		names = append(names, e.Name)
	}
}
