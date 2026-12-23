package cran

import (
	"bytes"
	"compress/gzip"
	"context"
	"errors"
	"io"
	"os"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/formats/cran/crantest"
	"github.com/guided-traffic/quader/internal/formats/cran/dcf"
	"github.com/guided-traffic/quader/internal/formats/cran/pkgfile"
	"github.com/guided-traffic/quader/internal/formats/cran/rows"
	"github.com/guided-traffic/quader/internal/formats/untrusted"
)

// readRecords reads the entries of an index in its text form.
func readRecords(t *testing.T, b []byte) []dcf.Record {
	t.Helper()
	var out []dcf.Record
	r := dcf.NewReader(bytes.NewReader(b), dcf.Options{})
	for {
		rec, err := r.Next()
		if errors.Is(err, io.EOF) {
			return out
		}
		if err != nil {
			t.Fatalf("read the index: %v", err)
		}
		out = append(out, rec)
	}
}

// heldRow is the row of a source package the remote stores, as its fill writes it.
func heldRow(t *testing.T, s crantest.Spec) *rows.File {
	t.Helper()
	p, err := pkgfile.ReadTar(context.Background(), bytes.NewReader(crantest.Build(s)), pkgfile.TarGz, untrusted.DefaultLimits())
	if err != nil {
		t.Fatal(err)
	}
	return &rows.File{
		Dir: dirSources, File: crantest.SourceFile(s), Name: p.Name, Version: p.Version.String(), Canon: canonical(p.Version),
		Description: descriptionJSON(p), State: rows.StateLive,
	}
}

// TestR_CRAN_016_ServedIndex: the index a remote serves of src/contrib (R-CRAN-016). The upstream's index is the first 30 entries and the
// 15 with "Path: 4.7.0/Recommended" of cloud.r-project.org's src/contrib/PACKAGES as served on 2026-12-21 (testdata, 11.7 KB), with an
// entry as R-universe writes it (a query in Path) and one as pak's binary repository writes it (a File that leaves the root) added;
// the remote holds a version of a name the upstream no longer lists. Every upstream entry but pak's is served with every field as read,
// the Path entries keep their Path, R-universe's loses its Path and keeps its File, pak's is dropped and counted, and the held entry is
// appended from its stored DESCRIPTION. The gzip form is the same text. Milliseconds; about 12 KB.
func TestR_CRAN_016_ServedIndex(t *testing.T) {
	excerpt, err := os.ReadFile("testdata/cran-packages-excerpt")
	if err != nil {
		t.Fatal(err)
	}
	digest := strings.Repeat("ab", 32)
	universe := "Package: rustystub\nVersion: 0.3.1\nDepends: R (>= 4.1)\nLicense: MIT\nSHA256: " + digest +
		"\nNeedsCompilation: yes\nFile: rustystub_0.3.1.tar.gz\nPath: rustystub_0.3.1.tar.gz?sha256=" + digest + "&file="
	pak := "Package: farstub\nVersion: 1.0.0\nLicense: MIT\nFile: ../../../../../linux-gnu/x86_64/farstub_1.0.0.tar.gz"
	body := append(append([]byte{}, excerpt...), []byte("\n"+universe+"\n\n"+pak+"\n")...)

	loc, ok := parsePath(dirSources + "/" + FilePackages)
	if !ok {
		t.Fatal("src/contrib/PACKAGES does not parse")
	}
	x, err := readUpstreamIndex(context.Background(), bytes.NewReader(crantest.Gzip(body)), true, loc.dir)
	if err != nil {
		t.Fatalf("read the upstream's index: %v", err)
	}
	if x.dropped != 1 || x.unread != 0 {
		t.Fatalf("dropped %d and unread %d entries, want pak's dropped and none unread", x.dropped, x.unread)
	}
	held := heldRow(t, crantest.Source("heldstub", "2.0.0"))
	ix, err := servedIndex(x, nil, nil, []*rows.File{held})
	if err != nil {
		t.Fatal(err)
	}
	plain, err := ix.form(t.Context(), FilePackages)
	if err != nil {
		t.Fatal(err)
	}
	gz, err := ix.form(t.Context(), FilePackagesGz)
	if err != nil {
		t.Fatal(err)
	}
	zr, err := gzip.NewReader(bytes.NewReader(gz))
	if err != nil {
		t.Fatal(err)
	}
	if inflated, err := io.ReadAll(zr); err != nil || !bytes.Equal(inflated, plain) {
		t.Fatalf("the gzip form is not the text form (%v)", err)
	}

	up := readRecords(t, excerpt)
	got := readRecords(t, plain)
	if len(up) != 45 || len(got) != len(up)+2 {
		t.Fatalf("served %d entries of an upstream of %d, want the 45 of CRAN, R-universe's and the held one", len(got), len(up))
	}
	paths := 0
	for i, want := range up {
		if !sameFields(got[i], want) {
			t.Errorf("entry %d (%s %s) served as\n%v\nwant\n%v", i, want.Value(fieldPackage), want.Value(fieldVersion), got[i].Fields, want.Fields)
		}
		if got[i].Value(fieldPath) == "4.7.0/Recommended" {
			paths++
		}
	}
	if paths != 15 {
		t.Errorf("%d entries keep Path: 4.7.0/Recommended, want 15", paths)
	}
	ru := got[len(up)]
	if _, has := ru.Get(fieldPath); has || ru.Value(fieldPackage) != "rustystub" || ru.Value(fieldFile) != "rustystub_0.3.1.tar.gz" ||
		ru.Value(fieldSHA256) != digest {
		t.Errorf("R-universe's entry served as %v, want it without Path, with its File and SHA256", ru.Fields)
	}
	if e, ok := x.lookup("rustystub_0.3.1.tar.gz"); !ok || e.rel != dirSources+"/rustystub_0.3.1.tar.gz" {
		t.Errorf("R-universe's file is fetched from %q (%v), want src/contrib/rustystub_0.3.1.tar.gz", e.rel, ok)
	}
	if bytes.Contains(plain, []byte("farstub")) {
		t.Error("pak's entry outside the root is served")
	}
	h := got[len(got)-1]
	if h.Value(fieldPackage) != "heldstub" || h.Value(fieldVersion) != "2.0.0" {
		t.Errorf("the held entry served as %v, want heldstub 2.0.0 from its DESCRIPTION", h.Fields)
	}
}

// sameFields reports whether two entries hold the same fields with the same values in the same order.
func sameFields(a, b dcf.Record) bool {
	if len(a.Fields) != len(b.Fields) {
		return false
	}
	for i := range a.Fields {
		if a.Fields[i].Name != b.Fields[i].Name || a.Fields[i].Value != b.Fields[i].Value {
			return false
		}
	}
	return true
}
