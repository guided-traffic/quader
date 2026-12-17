package apktest

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"errors"
	"io"
	"slices"
	"testing"
)

// TestR_APK_026_ABuiltPackageHoldsItsDirectories: the data member of a built package names every directory before what is in it and
// gives every file its SHA-1, as abuild's does: apk refuses a file whose directory has no entry ("no dirent in archive") and apk 3 one
// without its checksum ("file format is obsolete"). One package of about 575 bytes.
func TestR_APK_026_ABuiltPackageHoldsItsDirectories(t *testing.T) {
	br := bytes.NewReader(Package("probe", "1.0-r0", "noarch"))
	zr, err := gzip.NewReader(br)
	if err != nil {
		t.Fatal(err)
	}
	zr.Multistream(false)
	if _, err := io.Copy(io.Discard, zr); err != nil { // the control member
		t.Fatal(err)
	}
	if err := zr.Reset(br); err != nil {
		t.Fatal(err)
	}
	zr.Multistream(false)
	var got []string
	tr := tar.NewReader(zr)
	for {
		h, err := tr.Next()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			t.Fatal(err)
		}
		if (h.Typeflag == tar.TypeDir) != (h.Name[len(h.Name)-1] == '/') {
			t.Fatalf("%s has the type %c", h.Name, h.Typeflag)
		}
		if sum := h.PAXRecords["APK-TOOLS.checksum.SHA1"]; (h.Typeflag == tar.TypeReg) != (len(sum) == 40) {
			t.Fatalf("%s has the checksum %q", h.Name, sum)
		}
		got = append(got, h.Name)
	}
	want := []string{"usr/", "usr/share/", "usr/share/probe/", "usr/share/probe/README"}
	if !slices.Equal(got, want) {
		t.Fatalf("the data member holds %q, want %q", got, want)
	}
}
