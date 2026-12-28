package rpm

import (
	"bytes"
	"context"
	"errors"
	"io"
	"testing"
	"testing/iotest"

	"github.com/guided-traffic/quader/internal/formats/rpm/repodata"
	"github.com/guided-traffic/quader/internal/formats/rpm/rpmtest"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
)

// TestR_RPM_026_ACachedFileIsDescribedByItsHeader: the row of a cached package holds the entries the version screens read; a header Quader
// refuses gives a row without entries, which is read once; and a blob store that fails gives no row, so that the job tries again. Unit,
// microseconds, a package of a few hundred bytes.
func TestR_RPM_026_ACachedFileIsDescribedByItsHeader(t *testing.T) {
	lost := errors.New("the store does not answer")
	body := rpmtest.Build(rpmtest.Spec{
		Name: "hello", Arch: "x86_64", Summary: "Says hello", License: "MIT",
		Requires: []rpmtest.Dependency{{Name: "bash"}}, Changelog: []rpmtest.Change{{Time: 1765000000, Name: "Ada", Text: "- First"}},
	})
	f := q.RpmDescribeFilesRow{ItemID: 7, Path: "Packages/hello.rpm", Sha256: make([]byte, 32), Size: int64(len(body))}
	for label, c := range map[string]struct {
		body      io.Reader
		described bool
		err       error
	}{
		"a package":                     {bytes.NewReader(body), true, nil},
		"a file that is no package":     {bytes.NewReader([]byte("no package")), false, nil},
		"a header with a control byte":  {bytes.NewReader(rpmtest.Build(rpmtest.Spec{Name: "a\x01b"})), false, nil},
		"a store that fails":            {iotest.ErrReader(lost), false, lost},
		"a store that fails on the way": {io.MultiReader(bytes.NewReader(body[:200]), iotest.ErrReader(lost)), false, lost},
	} {
		row, err := describedRow(context.Background(), f, c.body)
		if !errors.Is(err, c.err) || row.ItemID != 7 || row.Reader != DescribeReader {
			t.Errorf("%s: %+v, %v; want %v", label, row, err, c.err)
			continue
		}
		if !c.described {
			if row.PrimaryXml != nil || row.OtherXml != nil {
				t.Errorf("%s has entries", label)
			}
			continue
		}
		d, err := repodata.Describe(row.PrimaryXml, row.OtherXml, 5)
		if err != nil || row.Arch != "x86_64" || d.Summary != "Says hello" || len(d.Requires) != 1 || len(d.Changelog) != 1 || d.Changelog[0].Text != "- First" {
			t.Errorf("%s: %q, %+v, %v", label, row.Arch, d, err)
		}
	}
}
