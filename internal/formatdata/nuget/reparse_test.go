package nuget

import (
	"archive/zip"
	"bytes"
	"context"
	"errors"
	"io"
	"testing"

	"github.com/guided-traffic/quader/internal/config"
	nugetformat "github.com/guided-traffic/quader/internal/formats/nuget"
	"github.com/guided-traffic/quader/internal/formats/nuget/rows"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
)

// R-NUGET-025: an object store that fails while the reindex reads a package is an error the job's queue retries, wherever in the package
// it fails: the package is not counted as refused, and no row is written as if its icon were none. A package the reader refuses stays one.
func TestR_NUGET_025_AFailingObjectStoreIsNoRefusedPackage(t *testing.T) {
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for _, f := range []member{
		{"Acme.Widgets.nuspec", []byte(`<package><metadata><id>Acme.Widgets</id><version>1.0.0</version><authors>Acme</authors>` +
			`<description>Widgets</description><icon>icon.png</icon></metadata></package>`)},
		{"icon.png", []byte("\x89PNG\r\n\x1a\n")},
	} {
		w, err := zw.Create(f.name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := w.Write(f.body); err != nil {
			t.Fatal(err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	pkg := buf.Bytes()
	read := func(r io.ReaderAt, size int) (rows.Rewrite, error) {
		w, _, err := reparseOne(context.Background(), nugetformat.StoredPackages(config.NuGet{}), &indexing{stored: map[byte]io.ReaderAt{1: r}},
			q.NuGetReparseBatchRow{BlobSha256: []byte{1}, Size: int64(size), LowerID: "acme.widgets", LowerVersion: "1.0.0", Metadata: "{}"})
		return w, err
	}
	if w, err := read(bytes.NewReader(pkg), len(pkg)); err != nil || w.Facts.DeclaredID != "Acme.Widgets" {
		t.Fatalf("the package reads as %+v, %v", w.Facts, err)
	}
	if _, err := read(bytes.NewReader([]byte("no package")), 10); !errors.Is(err, rows.ErrRefused) {
		t.Errorf("bytes that are no package: %v, want a refusal", err)
	}
	down := errors.New("the object store does not answer")
	icon := int64(bytes.Index(pkg, []byte("icon.png")))
	for name, at := range map[string]int64{"the end record": 0, "a local header": icon - 30, "the icon": icon + int64(len("icon.png"))} {
		if w, err := read(failingAt{bytes.NewReader(pkg), at, down}, len(pkg)); !errors.Is(err, down) || errors.Is(err, rows.ErrRefused) {
			t.Errorf("%s does not read: %v, rewrites %v, want the failure", name, err, w.Changed)
		}
	}
}
