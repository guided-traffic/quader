package index

import (
	"bytes"
	"errors"
	"io"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/formats/deb/control"
	"github.com/guided-traffic/quader/internal/formats/deb/rows"
	"github.com/guided-traffic/quader/internal/formats/indexbuild"
)

func entry(arch, pkg, ver string) rows.IndexEntry {
	return rows.IndexEntry{
		Architecture: arch, Package: pkg, Version: ver,
		Control:  "Package: " + pkg + "\nVersion: " + ver + "\nArchitecture: " + arch + "\nDescription: x\n long\n .\n text\n",
		Filename: "pool/" + pkg[:1] + "/" + pkg + "/" + pkg + "_" + ver + "_" + arch + ".deb", Size: 1234,
		MD5: strings.Repeat("a", 32), SHA256: strings.Repeat("b", 64),
	}
}

func key(comp, arch, pkg, ver string) rows.IndexKey {
	return rows.IndexKey{Component: comp, Architecture: arch, Package: pkg, Version: ver, Filename: "pool/" + pkg + "_" + ver + "_" + arch + ".deb"}
}

func paragraphs(t *testing.T, b []byte) []control.Paragraph {
	t.Helper()
	r := control.NewReader(bytes.NewReader(b), false)
	var out []control.Paragraph
	for {
		p, err := r.Next()
		if errors.Is(err, io.EOF) {
			return out
		}
		if err != nil {
			t.Fatal(err)
		}
		out = append(out, p)
	}
}

// R-DEB-011: a paragraph is the uploaded control data followed by Filename, Size, MD5sum and SHA256, and a field of the upload that quader
// computes is replaced.
func TestR_DEB_011_ParagraphFields(t *testing.T) {
	a := entry("amd64", "hello", "2.10-3")
	a.Control += "Size: 1\nFilename: elsewhere\n"
	got, err := Paragraph(a)
	if err != nil {
		t.Fatal(err)
	}
	ps := paragraphs(t, got)
	if len(ps) != 1 {
		t.Fatalf("%d paragraphs: %s", len(ps), got)
	}
	names := []string{}
	for _, f := range ps[0].Fields {
		names = append(names, f.Name)
	}
	if strings.Join(names[len(names)-4:], ",") != "Filename,Size,MD5sum,SHA256" || ps[0].Value("Size") != "1234" || ps[0].Value("Filename") == "elsewhere" {
		t.Errorf("computed fields: %v", names)
	}
	if ps[0].Value("Description") != "x\nlong\n.\ntext" {
		t.Errorf("description = %q", ps[0].Value("Description"))
	}
}

// R-DEB-011: an index lists the files of its architecture and those of all, ordered by name, dpkg version, architecture and path, whatever
// order the rows came in.
func TestR_DEB_011_AnIndexListsItsFilesInOneOrder(t *testing.T) {
	keys := []rows.IndexKey{
		key("main", "amd64", "zlib", "1.0"), key("main", "amd64", "hello", "2.10-3"), key("contrib", "amd64", "hello", "9"), key("main", "all", "hello", "2.9-1"),
		key("main", "amd64", "hello", "2.9-1"), key("main", "arm64", "hello", "2.9-1"), key("main", "all", "docs", "1.0"),
	}
	same := key("main", "amd64", "zlib", "1.0")
	same.Filename = "pool/a.deb"
	keys = append(keys, same)
	want := map[string]string{
		"amd64": "pool/docs_1.0_all.deb pool/hello_2.9-1_all.deb pool/hello_2.9-1_amd64.deb pool/hello_2.10-3_amd64.deb pool/a.deb pool/zlib_1.0_amd64.deb",
		"arm64": "pool/docs_1.0_all.deb pool/hello_2.9-1_all.deb pool/hello_2.9-1_arm64.deb",
		All:     "pool/docs_1.0_all.deb pool/hello_2.9-1_all.deb",
	}
	for range 2 {
		Sort(keys)
		for arch, w := range want {
			var got []string
			for k := range Listed(keys, "main", arch) {
				got = append(got, k.Filename)
			}
			if strings.Join(got, " ") != w {
				t.Errorf("%s lists %v, want %s", arch, got, w)
			}
		}
		slices.Reverse(keys)
	}
}

// R-DEB-014: a suite lists the architectures of the settings and of its files, and the components of its files and of the generation before.
func TestR_DEB_014_TheListsOfASuite(t *testing.T) {
	keys := []rows.IndexKey{key("main", "amd64", "a", "1"), key("main", "all", "b", "1"), key("contrib", "riscv64", "c", "1")}
	archs, comps, err := Lists("stable", keys, []string{"extra", "main"}, Settings{Architectures: []string{"amd64", "all"}})
	if err != nil || strings.Join(archs, " ") != "amd64 riscv64" || strings.Join(comps, " ") != "contrib extra main" {
		t.Errorf("lists: %v %v %v", archs, comps, err)
	}
	if archs, comps, err = Lists("stable", nil, []string{"main"}, Settings{Architectures: []string{"amd64"}}); err != nil || len(archs) != 1 || len(comps) != 1 {
		t.Errorf("a suite whose last file left: %v %v %v", archs, comps, err)
	}
}

// R-DEB-009: more than 32 architectures are refused, before an index is written and by the Release.
func TestR_DEB_009_ArchitectureBound(t *testing.T) {
	var archs []string
	for i := 0; i < 33; i++ {
		archs = append(archs, "a"+strconv.Itoa(i))
	}
	if _, _, err := Lists("stable", nil, nil, Settings{Architectures: archs}); err == nil {
		t.Error("33 architectures are listed")
	}
	if _, err := Assemble("stable", archs, nil, nil, nil, Settings{}, time.Now(), nil); err == nil {
		t.Error("a Release has 33 architectures")
	}
}

// R-DEB-012: over the shared retention rule (indexbuild.Retain), what only dropped generations name is given up, by-hash copies and
// the plain files the new generation does not have.
func TestR_DEB_012_Retention(t *testing.T) {
	now := time.Date(2026, 11, 8, 12, 0, 0, 0, time.UTC)
	old, recent := now.Add(-3*time.Hour), now.Add(-5*time.Minute)
	gen := func(n int64, sup *time.Time, h string) indexbuild.Generation {
		return indexbuild.Generation{Number: n, SupersededAt: sup, Files: map[string]string{"main/binary-amd64/Packages.gz": h, "main/binary-amd64/Packages.xz": "x" + h}}
	}
	gens := []indexbuild.Generation{gen(1, &old, "h1"), gen(2, &old, "h2"), gen(3, &old, "h3"), gen(4, &old, "h4"), gen(5, &recent, "h5"), gen(6, nil, "h6")}
	kept, dropped := indexbuild.Retain(gens, now, time.Hour)
	// the current 6 and the newest three superseded ones (5 is recent, 4 and 3 are old); 1 and 2 are older than keep and beyond three
	if len(kept) != 4 || kept[0].Number != 3 || len(dropped) != 2 || dropped[0].Number != 1 {
		t.Fatalf("kept %v dropped %v", kept, dropped)
	}
	next := map[string]string{"main/binary-amd64/Packages.gz": "h7"}
	given := GivenUp(kept, dropped, gens[5].Files, next)
	want := []string{
		"main/binary-amd64/Packages.xz", "main/binary-amd64/by-hash/SHA256/h1", "main/binary-amd64/by-hash/SHA256/h2",
		"main/binary-amd64/by-hash/SHA256/xh1", "main/binary-amd64/by-hash/SHA256/xh2",
	}
	if strings.Join(given, ",") != strings.Join(want, ",") {
		t.Errorf("given up %v, want %v", given, want)
	}
	// An index file whose hash a kept generation names too stays.
	same := indexbuild.Generation{Number: 7, Files: map[string]string{"main/binary-amd64/Packages.gz": "h1"}}
	k2, d2 := indexbuild.Retain([]indexbuild.Generation{gen(1, &old, "h1"), gen(2, &old, "h2"), gen(3, &old, "h3"), gen(4, &old, "h4"), same}, now, time.Hour)
	for _, p := range GivenUp(k2, d2, same.Files, same.Files) {
		if strings.HasSuffix(p, "/h1") {
			t.Errorf("a path of the kept generation is given up: %s", p)
		}
	}
}

func FuzzPackages(f *testing.F) {
	f.Add("Package: a\nVersion: 1\n", "pool/a")
	f.Fuzz(func(t *testing.T, ctl, filename string) {
		e := rows.IndexEntry{Package: "a", Version: "1", Architecture: "all", Control: ctl, Filename: filename, Size: 1, MD5: "m", SHA256: "s"}
		p, err := Paragraph(e)
		if err != nil {
			return
		}
		var plain Plain
		_ = plain.Paragraph(p)
		_ = plain.Paragraph(p)
		out := plain.Bytes()
		// Whatever the writer accepted reads back as exactly two paragraphs: a value cannot start a paragraph.
		r := control.NewReader(bytes.NewReader(out), false)
		n := 0
		for {
			if _, err := r.Next(); err != nil {
				break
			}
			n++
		}
		if n != 2 {
			t.Fatalf("%d paragraphs from two entries:\n%s", n, out)
		}
	})
}
