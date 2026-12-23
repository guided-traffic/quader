package pypi

import (
	"bytes"
	"context"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/pypi/rows"
	"github.com/guided-traffic/quader/test/cputime"
)

// TestR_PYPI_013_APagePastABoundIsRefusedInQuadersName: a project page of more files or more bytes than a remote reads is 502
// upstream_error before anything is stored, with the mark of Quader's bound, so that a failed download names it and does not try again
// (remote-curation.md R-CUR-034). Unit, milliseconds; 300 KB of empty links made here, the least a page past the bound can hold.
func TestR_PYPI_013_APagePastABoundIsRefusedInQuadersName(t *testing.T) {
	links := []byte("<html>" + strings.Repeat("<a>", 100_001))
	for _, c := range []struct {
		name string
		body []byte
		size int64
		want errs.Bound
	}{
		{"100,001 files", links, int64(len(links)), errs.Bound{Key: errs.BoundUpstreamListEntries, Limit: 100_000, Value: 100_001}},
		{"64 MiB and a byte", nil, MaxDocumentBytes + 1, errs.Bound{Key: errs.BoundUpstreamDocumentBytes, Limit: MaxDocumentBytes, Value: MaxDocumentBytes + 1}},
	} {
		_, err := New().Remote().PrepareFill(context.Background(), formats.RemoteContext{}, pagePath("six"), "", bytes.NewReader(c.body), c.size)
		e, _ := errs.As(err)
		if e == nil || e.Kind != errs.UpstreamFailed || e.Code != errs.CodeUpstreamError || !strings.HasPrefix(e.Detail, "Quader does not read the upstream's page of six: ") {
			t.Errorf("%s: %v, want 502 upstream_error in Quader's name", c.name, err)
		}
		if b, ok := errs.BoundOf(err); !ok || b != c.want {
			t.Errorf("%s: the bound %+v (%t), want %+v", c.name, b, ok, c.want)
		}
	}
}

// TestR_PYPI_013_APageIsReadInProportionToItsFiles: a page in which every file is of a version of its own is read, and the held files
// are added to it, in time in proportion to their number. CPU time of this thread; unit, about 0.2 s, 0.4 MB made here.
func TestR_PYPI_013_APageIsReadInProportionToItsFiles(t *testing.T) {
	read := func(n int) func() {
		var b strings.Builder
		b.WriteString("<html>")
		held := make([]rows.File, n)
		for i := range n {
			fmt.Fprintf(&b, `<a href="a-%d.tar.gz">`, i)
			held[i] = rows.File{Filename: fmt.Sprintf("a-%d.tar.gz", n-i)}
		}
		doc := []byte(b.String())
		return func() {
			pg, _, err := upstreamPage(doc, "a", nil)
			if err != nil {
				t.Fatal(err)
			}
			if pg = withHeld(pg, "a", held); len(pg.Files) != n+1 || len(pg.Versions) != n+1 {
				t.Fatalf("%d files of %d versions, want %d", len(pg.Files), len(pg.Versions), n+1)
			}
		}
	}
	cputime.Linear(t, "a project page", read(16_000/cputime.GrowthFactor), read(16_000))
}

// TestR_PYPI_013_APageHasEachFileAndVersionOnce: a file the page lists twice, and a held one it lists too, stand once, as the page's
// first entry has them, and so does each version, in the page's order with the held ones after it. Unit, bytes.
func TestR_PYPI_013_APageHasEachFileAndVersionOnce(t *testing.T) {
	doc := `<html><a href="a-2.0.tar.gz" data-requires-python="first"></a><a href="a-1.0.tar.gz"></a><a href="a-2.0.tar.gz"></a>` +
		`<a href="a-2.0-py3-none-any.whl"></a>`
	pg, _, err := upstreamPage([]byte(doc), "a", nil)
	if err != nil {
		t.Fatal(err)
	}
	pg = withHeld(pg, "a", []rows.File{
		{Filename: "a-1.0.tar.gz"}, {Filename: "a-0.9.tar.gz"}, {Filename: "a-0.9-py3-none-any.whl"}, {Filename: "a-1.0-py3-none-any.whl"},
	})
	var files []string
	for _, f := range pg.Files {
		files = append(files, f.Filename)
	}
	want := []string{"a-2.0.tar.gz", "a-1.0.tar.gz", "a-2.0-py3-none-any.whl", "a-0.9.tar.gz", "a-0.9-py3-none-any.whl", "a-1.0-py3-none-any.whl"}
	if !slices.Equal(files, want) || pg.Files[0].RequiresPython != "first" {
		t.Errorf("files %v, want %v; the first is %+v", files, want, pg.Files[0])
	}
	if want := []string{"2.0", "1.0", "0.9"}; !slices.Equal(pg.Versions, want) {
		t.Errorf("versions %v, want %v", pg.Versions, want)
	}
}
