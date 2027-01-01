package rpm

import (
	"bytes"
	"context"
	"errors"
	"io"
	"strings"
	"testing"
	"testing/iotest"

	"github.com/guided-traffic/quader/internal/formats/rpm/repodata"
	"github.com/guided-traffic/quader/internal/formats/rpm/rpmtest"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
)

// TestR_RPM_026_ACachedFileIsDescribedByItsHeader: the row of a cached package holds the entries the version screens read, beside it
// the scripts it runs (R-RPM-8530), also where its header repeats an entry unchanged (R-RPM-003); a header Quader refuses gives a row without entries, which is read once, and scripts that are not
// known; a header that reads but does not write, or whose architecture no upload could have, gives a row without entries and keeps its
// scripts; and a blob store that fails gives no row, so that the job tries again. Unit, microseconds, a package of a few hundred bytes.
func TestR_RPM_026_ACachedFileIsDescribedByItsHeader(t *testing.T) {
	lost := errors.New("the store does not answer")
	body := rpmtest.Build(rpmtest.Spec{
		Name: "hello", Arch: "x86_64", Summary: "Says hello", License: "MIT",
		Scriptlets: []rpmtest.Scriptlet{{Name: "%post", Program: []string{"/sbin/ldconfig"}}},
		Requires:   []rpmtest.Dependency{{Name: "bash"}}, Changelog: []rpmtest.Change{{Time: 1765000000, Name: "Ada", Text: "- First"}},
	})
	arch := func(s string) io.Reader {
		return bytes.NewReader(rpmtest.Build(rpmtest.Spec{Name: "hello", Arch: s, Scriptlets: []rpmtest.Scriptlet{{Name: "%post", Program: []string{"/sbin/ldconfig"}}}}))
	}
	// The same package with its source package named twice, as its first entry says it.
	hdr := rpmtest.Header(63, []rpmtest.Entry{
		rpmtest.String(1000, "hello"), rpmtest.String(1001, "1.0"), rpmtest.String(1002, "1"), rpmtest.String(1022, "x86_64"),
		rpmtest.String(1044, "hello.src.rpm"), rpmtest.String(1044, "hello.src.rpm"), rpmtest.String(1004, "Says hello"),
		rpmtest.Strings(1049, "bash"), rpmtest.Int32(1048, 0), rpmtest.Strings(1050, ""), rpmtest.String(1086, "/sbin/ldconfig"),
		rpmtest.Int32(1080, 1765000000), rpmtest.Strings(1081, "Ada"), rpmtest.Strings(1082, "- First"),
	})
	repeated := rpmtest.FileOf(rpmtest.Lead("hello", false), rpmtest.Signature(hdr, nil), hdr, nil)
	f := q.RpmDescribeFilesRow{ItemID: 7, Path: "Packages/hello.rpm", Sha256: make([]byte, 32), Size: int64(len(body))}
	for label, c := range map[string]struct {
		body      io.Reader
		described bool
		scripts   bool
		err       error
	}{
		"a package":                      {bytes.NewReader(body), true, true, nil},
		"a header that repeats an entry": {bytes.NewReader(repeated), true, true, nil},
		"a file that is no package":      {bytes.NewReader([]byte("no package")), false, false, nil},
		"a header with a control byte":   {bytes.NewReader(rpmtest.Build(rpmtest.Spec{Name: "a\x01b"})), false, true, nil},
		"an architecture with a space":   {arch("x86 64"), false, true, nil},
		"an architecture not in UTF-8":   {arch("x86\xff"), false, true, nil},
		"an architecture over 64 bytes":  {arch(strings.Repeat("a", repodata.MaxArchBytes+1)), false, true, nil},
		"a store that fails":             {iotest.ErrReader(lost), false, false, lost},
		"a store that fails on the way":  {io.MultiReader(bytes.NewReader(body[:200]), iotest.ErrReader(lost)), false, false, lost},
	} {
		row, found, err := describedRow(context.Background(), f, c.body)
		if !errors.Is(err, c.err) || row.ItemID != 7 || row.Reader != DescribeReader {
			t.Errorf("%s: %+v, %v; want %v", label, row, err, c.err)
			continue
		}
		if !c.described {
			if row.Arch != "" || row.PrimaryXml != nil || row.OtherXml != nil || found.read != c.scripts {
				t.Errorf("%s has an architecture (%q) or entries, or its scripts are known: %t", label, row.Arch, found.read)
			}
			if held := strings.HasPrefix(label, "an architecture"); held != (len(found.list) == 1) {
				t.Errorf("%s has the scripts %+v", label, found.list)
			}
			continue
		}
		d, err := repodata.Describe(t.Context(), row.PrimaryXml, row.OtherXml, 5)
		if err != nil || row.Arch != "x86_64" || d.Summary != "Says hello" || d.Requires.Total != 1 || len(d.Changelog) != 1 || d.Changelog[0].Text != "- First" {
			t.Errorf("%s: %q, %+v, %v", label, row.Arch, d, err)
		}
		if !found.read || len(found.list) != 1 || found.list[0].Name != "%post" || found.list[0].Interpreter != "/sbin/ldconfig" {
			t.Errorf("%s has the scripts %+v", label, found)
		}
	}
}
