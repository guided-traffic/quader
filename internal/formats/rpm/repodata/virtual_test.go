package repodata_test

import (
	"bytes"
	"errors"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/formats/rpm/repodata"
)

// writeChunks writes the chunker's frames as one file of the kind, as a virtual repository's build does, and reads it back decompressed.
func writeChunks(t *testing.T, k repodata.Kind, c *repodata.Chunker) *bytes.Reader {
	t.Helper()
	if err := c.Flush(); err != nil {
		t.Fatal(err)
	}
	var file bytes.Buffer
	w, err := repodata.NewWriter(&file, k, c.Total)
	if err != nil {
		t.Fatal(err)
	}
	for i, f := range c.Frames {
		if err := w.AddChunk(f, c.Counts[i]); err != nil {
			t.Fatal(err)
		}
	}
	d, err := w.Close()
	if err != nil {
		t.Fatal(err)
	}
	r, err := repodata.Decompress(t.Context(), &file, d.Location, 1<<20)
	if err != nil {
		t.Fatal(err)
	}
	var plain bytes.Buffer
	if _, err := plain.ReadFrom(r); err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(plain.Bytes(), []byte(`packages="2"`)) {
		t.Errorf("the merged %s does not count two packages:\n%s", k.Type(), plain.Bytes())
	}
	return bytes.NewReader(plain.Bytes())
}

// TestR_RPM_019_AMergedFileIsTheMembersElements: the package elements of createrepo_c's primary, each relocated to its member path,
// and the elements of filelists and other its pkgids name, written in two frames each, read back as files of two packages whose
// elements are the member's bytes but for the location. Microseconds; the two fixture packages' metadata.
func TestR_RPM_019_AMergedFileIsTheMembersElements(t *testing.T) {
	const prefix = "members/rpm-local/"
	var merged [3]*repodata.Chunker
	for i := range merged {
		merged[i] = &repodata.Chunker{}
	}
	ids := map[string]bool{}
	golden := testdata(t, "createrepo", "primary.xml")
	_, err := repodata.ReadPrimary(bytes.NewReader(golden), repodata.DefaultLimits(), nil, func(p repodata.PackageRow) error {
		ids[p.Checksum] = true
		return errors.Join(merged[repodata.Primary].Add(repodata.Relocate(p.Raw, p.LocationSpan, prefix+p.Location)), merged[repodata.Primary].Flush())
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, k := range []repodata.Kind{repodata.Filelists, repodata.Other} {
		n, err := repodata.ReadPackageIDs(bytes.NewReader(testdata(t, "createrepo", k.Type()+".xml")), k, repodata.DefaultLimits(), nil,
			func(id string, raw []byte) error {
				if !ids[id] {
					t.Errorf("%s names %s, which primary does not", k.Type(), id)
				}
				return errors.Join(merged[k].Add(bytes.Clone(raw)), merged[k].Flush())
			})
		if err != nil || n != 2 {
			t.Fatalf("%s: %d packages, %v", k.Type(), n, err)
		}
	}
	rows, err := readRows(t, writeChunks(t, repodata.Primary, merged[repodata.Primary]), repodata.DefaultLimits())
	if err != nil || len(rows) != 2 {
		t.Fatalf("the merged primary: %d rows, %v", len(rows), err)
	}
	for _, r := range rows {
		if !strings.HasPrefix(r.Location, prefix) {
			t.Errorf("a merged row lies at %q", r.Location)
		}
		back := strings.Replace(string(r.Raw), prefix, "", 1)
		if !bytes.Contains(golden, []byte(back)) {
			t.Errorf("the merged element is more than relocated:\n%s", r.Raw)
		}
	}
	for _, k := range []repodata.Kind{repodata.Filelists, repodata.Other} {
		if n, err := repodata.ReadPackageIDs(writeChunks(t, k, merged[k]), k, repodata.DefaultLimits(), nil, func(string, []byte) error { return nil }); err != nil || n != 2 {
			t.Errorf("the merged %s: %d packages, %v", k.Type(), n, err)
		}
	}
}

// TestR_RPM_019_RelocateKeepsTheMemberPathAlone: a location with another attribute becomes one with the member path alone; a location with content keeps it. A filelists element without a pkgid refuses the file. Microseconds.
func TestR_RPM_019_RelocateKeepsTheMemberPathAlone(t *testing.T) {
	more := strings.Replace(primaryOf(pkg("a", "")), `<location href="a/a.rpm"/>`, `<location xml:base="" href="a/a.rpm" x="y"/>`, 1)
	open := strings.Replace(primaryOf(pkg("b", "")), `<location href="a/b.rpm"/>`, `<location href="a/b.rpm"></location>`, 1)
	for doc, want := range map[string]string{
		more: `<location href="members/m/a/a.rpm"/>`,
		open: `<location href="members/m/a/b.rpm"></location>`,
	} {
		rows, err := readRows(t, strings.NewReader(doc), repodata.DefaultLimits())
		if err != nil || len(rows) != 1 {
			t.Fatalf("%d rows, %v", len(rows), err)
		}
		got := string(repodata.Relocate(rows[0].Raw, rows[0].LocationSpan, "members/m/"+rows[0].Location))
		if !strings.Contains(got, want) || strings.Contains(got, `x="y"`) {
			t.Errorf("relocated:\n%s\nwant %s", got, want)
		}
	}
	noID := `<filelists xmlns="http://linux.duke.edu/metadata/filelists" packages="1"><package name="a" arch="noarch"></package></filelists>`
	if _, err := repodata.ReadPackageIDs(strings.NewReader(noID), repodata.Filelists, repodata.DefaultLimits(), nil, func(string, []byte) error { return nil }); !errors.Is(err, repodata.ErrInvalid) {
		t.Errorf("a package without a pkgid: %v", err)
	}
}
