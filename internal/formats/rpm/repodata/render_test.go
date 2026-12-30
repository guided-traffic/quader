package repodata_test

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/klauspost/compress/zstd"

	"github.com/guided-traffic/quader/internal/formats/rpm/repodata"
	"github.com/guided-traffic/quader/internal/formats/rpm/rpmfile"
	"github.com/guided-traffic/quader/internal/formats/rpm/rpmtest"
)

var fixtures = []string{"quader-hello-1.0-1.noarch.rpm", "quader-hello-1.0-1.src.rpm"}

// fileTime is the time make-fixtures.sh gave the fixtures and createrepo_c's revision.
const fileTime = 1767225600

func testdata(t testing.TB, elem ...string) []byte {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(append([]string{"..", "testdata"}, elem...)...))
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// frames renders the fixtures' entries as an upload would and keeps their frames.
func frames(t *testing.T) []repodata.Frames {
	t.Helper()
	var out []repodata.Frames
	for _, name := range fixtures {
		data := testdata(t, name)
		p, err := rpmfile.Read(t.Context(), bytes.NewReader(data))
		if err != nil {
			t.Fatal(err)
		}
		sum := sha256.Sum256(data)
		e, err := repodata.Render(p, repodata.Facts{PkgID: hex.EncodeToString(sum[:]), Size: int64(len(data)), FileTime: fileTime, Href: name})
		if err != nil {
			t.Fatal(err)
		}
		out = append(out, e.Frames)
	}
	return out
}

// build writes one file of the frames as a build does and returns it decompressed with its entry.
func build(t *testing.T, k repodata.Kind, fs []repodata.Frames) ([]byte, repodata.Data) {
	t.Helper()
	var file bytes.Buffer
	w, err := repodata.NewWriter(&file, k, len(fs))
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range fs {
		if err := w.Add(f.Of(k)); err != nil {
			t.Fatal(err)
		}
	}
	d, err := w.Close()
	if err != nil {
		t.Fatal(err)
	}
	d.Timestamp = fileTime
	sum := sha256.Sum256(file.Bytes())
	if d.Checksum != hex.EncodeToString(sum[:]) || d.Size != int64(file.Len()) || d.Location != "repodata/"+d.Checksum+"-"+k.Type()+".xml.zst" {
		t.Errorf("the entry of %s does not describe the file: %+v", k.Type(), d)
	}
	return []byte(plain(t, file.Bytes())), d
}

// plain is what frames decompress to.
func plain(t *testing.T, frames []byte) string {
	t.Helper()
	dec, err := zstd.NewReader(bytes.NewReader(frames))
	if err != nil {
		t.Fatal(err)
	}
	defer dec.Close()
	b, err := io.ReadAll(dec)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// canonical writes an XML document as its tokens: elements with their attributes sorted, text without the white space between
// elements. Empty elements and their self-closing form, quotes and character references come out the same.
func canonical(t *testing.T, doc []byte) string {
	t.Helper()
	dec := xml.NewDecoder(bytes.NewReader(doc))
	var b strings.Builder
	for {
		tok, err := dec.Token()
		if errors.Is(err, io.EOF) {
			return b.String()
		}
		if err != nil {
			t.Fatalf("not XML: %v", err)
		}
		switch tok := tok.(type) {
		case xml.StartElement:
			var attrs []string
			for _, a := range tok.Attr {
				attrs = append(attrs, fmt.Sprintf("%s:%s=%q", a.Name.Space, a.Name.Local, a.Value))
			}
			slicesSort(attrs)
			fmt.Fprintf(&b, "<%s:%s %s>\n", tok.Name.Space, tok.Name.Local, strings.Join(attrs, " "))
		case xml.EndElement:
			fmt.Fprintf(&b, "</%s:%s>\n", tok.Name.Space, tok.Name.Local)
		case xml.CharData:
			if s := string(tok); strings.TrimSpace(s) != "" {
				fmt.Fprintf(&b, "%q\n", s)
			}
		}
	}
}

func slicesSort(s []string) {
	for i := 1; i < len(s); i++ {
		for j := i; j > 0 && s[j] < s[j-1]; j-- {
			s[j], s[j-1] = s[j-1], s[j]
		}
	}
}

// The entries rendered for the fixtures, concatenated as a build concatenates them, equal what createrepo_c 1.2.6 wrote for them,
// after canonical formatting (R-RPM-005) and, for these two packages, byte for byte.
func TestR_RPM_005_EntriesEqualCreaterepoC(t *testing.T) {
	fs := frames(t)
	for _, k := range []repodata.Kind{repodata.Primary, repodata.Filelists, repodata.Other} {
		got, _ := build(t, k, fs)
		want := testdata(t, "createrepo", k.Type()+".xml")
		if canonical(t, got) != canonical(t, want) {
			t.Errorf("%s differs from createrepo_c's after canonical formatting:\n%s", k.Type(), got)
		}
		if !bytes.Equal(got, want) {
			t.Errorf("%s differs from createrepo_c's byte for byte", k.Type())
		}
	}
}

// A file of three packages' frames decompresses to one well-formed document with packages="3"; the frames are copied as they are.
func TestR_RPM_005_FramesConcatenateToOneDocument(t *testing.T) {
	fs := frames(t)
	tiny := rpmtest.Build(rpmtest.Spec{Name: "quader-tiny"})
	p, err := rpmfile.Read(t.Context(), bytes.NewReader(tiny))
	if err != nil {
		t.Fatal(err)
	}
	e, err := repodata.Render(p, repodata.Facts{PkgID: strings.Repeat("ab", 32), Size: int64(len(tiny)), FileTime: 1, Href: "sub/dir/quader-tiny.rpm"})
	if err != nil {
		t.Fatal(err)
	}
	fs = append(fs, e.Frames)
	for _, k := range []repodata.Kind{repodata.Primary, repodata.Filelists, repodata.Other} {
		plain, _ := build(t, k, fs)
		var doc struct {
			XMLName  xml.Name
			Packages string `xml:"packages,attr"`
			Package  []struct {
				Name string `xml:"name"`
			} `xml:"package"`
		}
		if err := xml.Unmarshal(plain, &doc); err != nil {
			t.Fatalf("%s: %v", k.Type(), err)
		}
		if doc.Packages != "3" || len(doc.Package) != 3 {
			t.Errorf("%s: packages=%q with %d elements", k.Type(), doc.Packages, len(doc.Package))
		}
	}
	var file bytes.Buffer
	w, _ := repodata.NewWriter(&file, repodata.Primary, 1)
	if _, err := w.Close(); err == nil {
		t.Error("a file with fewer frames than its head announced closed")
	}
	if !bytes.Equal(file.Bytes(), repodata.Frame(repodata.Primary.Head(1))) {
		t.Error("the head is not one frame of its own")
	}
}

func dep(name string, flags uint32, version string) rpmfile.Dependency {
	return rpmfile.Dependency{Name: name, Flags: flags, Version: version}
}

// The rules by which createrepo_c leaves dependencies out and writes them, shown on a package written for each.
func TestR_RPM_005_DependencyRules(t *testing.T) {
	ge := uint32(rpmfile.SenseGreater | rpmfile.SenseEqual)
	p := &rpmfile.Package{
		Name: "x", Version: "1", Release: "1", Arch: "x86_64",
		Files:    []rpmfile.File{{Path: "/usr/bin/x", Mode: 0o100755}, {Path: "/usr/share/x/data", Mode: 0o100644}},
		Provides: []rpmfile.Dependency{dep("x", rpmfile.SenseEqual, "1-1"), dep("", 0, "")},
		Requires: []rpmfile.Dependency{
			dep("rpmlib(PayloadIsZstd)", 1<<24|rpmfile.SenseLess|rpmfile.SenseEqual, "5.4.18-1"),
			dep("/usr/bin/x", 0, ""),                   // a primary file of the package
			dep("/usr/share/x/data", 0, ""),            // a file of the package that primary does not list: kept
			dep("x", rpmfile.SenseEqual, "1-1"),        // provided by the package
			dep("/bin/sh", rpmfile.SenseScriptPre, ""), // pre
			dep("/bin/sh", rpmfile.SenseScriptPost, ""),
			dep("/bin/sh", 0, ""), // not pre: another entry
			dep("libc.so.6(GLIBC_2.34)(64bit)", 0, ""),
			dep("libc.so.6(GLIBC_2.4)(64bit)", 0, ""),
			dep("bad", ge, "x1:2.0"),                                  // an epoch strtol does not read: left out
			dep("evr", ge, "3:1.0-2-el10"),                            // the release after the first hyphen
			dep("odd", rpmfile.SenseLess|rpmfile.SenseGreater, "1.0"), // no flag name: no version
		},
	}
	e, err := repodata.Render(p, repodata.Facts{PkgID: strings.Repeat("0", 64), Href: "x.rpm"})
	if err != nil {
		t.Fatal(err)
	}
	got := plain(t, e.Primary)
	want := `    <rpm:provides>
      <rpm:entry name="x" flags="EQ" epoch="0" ver="1" rel="1"/>
    </rpm:provides>
    <rpm:requires>
      <rpm:entry name="/usr/share/x/data"/>
      <rpm:entry name="/bin/sh" pre="1"/>
      <rpm:entry name="/bin/sh"/>
      <rpm:entry name="evr" flags="GE" epoch="3" ver="1.0" rel="2-el10"/>
      <rpm:entry name="odd"/>
      <rpm:entry name="libc.so.6(GLIBC_2.34)(64bit)"/>
    </rpm:requires>
    <file>/usr/bin/x</file>
`
	if !strings.Contains(got, want) {
		t.Errorf("primary:\n%s\nwant to contain:\n%s", got, want)
	}
}

func TestR_RPM_005_TextAndChangelogRules(t *testing.T) {
	p := &rpmfile.Package{
		Name: "x", Version: "1", Release: "1", Arch: "noarch",
		Summary: "a\x01b", Description: "caf\xe9 \x85x", Vendor: "<&>\"",
		Changelog: []rpmfile.ChangelogEntry{{Time: 100, Author: "c  ", Text: "3"}, {Time: 100, Author: "b", Text: "2"}, {Time: 100, Author: "a", Text: "1"}, {Time: 50, Author: "z", Text: "0"}},
		Files:     []rpmfile.File{{Path: "/etc/x.d", Mode: 0o40755}, {Path: "/etc/x.log", Mode: 0o100644, Flags: rpmfile.FileGhost}, {Path: "/opt/x"}},
	}
	e, err := repodata.Render(p, repodata.Facts{PkgID: strings.Repeat("0", 64), Href: "x.rpm"})
	if err != nil {
		t.Fatal(err)
	}
	primary, filelists, other := plain(t, e.Primary), plain(t, e.Filelists), plain(t, e.Other)
	for _, want := range []string{
		"<summary>a\uFFFDb</summary>", "<description>café x</description>", "<rpm:vendor>&lt;&amp;&gt;\"</rpm:vendor>",
		`<file type="dir">/etc/x.d</file>`, `<file type="ghost">/etc/x.log</file>`,
	} {
		if !strings.Contains(primary, want) {
			t.Errorf("primary lacks %s:\n%s", want, primary)
		}
	}
	if strings.Contains(primary, "/opt/x") || !strings.Contains(filelists, "<file>/opt/x</file>") {
		t.Error("/opt/x is not a primary file but one of filelists")
	}
	want := `  <changelog author="z" date="50">0</changelog>
  <changelog author="a" date="100">1</changelog>
  <changelog author="b" date="101">2</changelog>
  <changelog author="c" date="102">3</changelog>
`
	if !strings.Contains(other, want) {
		t.Errorf("other:\n%s\nwant:\n%s", other, want)
	}
	for _, bad := range []*rpmfile.Package{
		{Name: "x\x01", Version: "1", Release: "1", Arch: "noarch"},
		{Name: "x", Version: "1", Release: "1", Arch: "noarch", Files: []rpmfile.File{{Path: "/a\x02"}}},
		{Name: "x", Version: "1", Release: "1", Arch: "noarch", Requires: []rpmfile.Dependency{dep("a\x1b", 0, "")}},
		{Name: "x", Version: "1\uFFFF", Release: "1", Arch: "noarch"},
	} {
		if _, err := repodata.Render(bad, repodata.Facts{PkgID: "0", Href: "x.rpm"}); !errors.Is(err, rpmfile.ErrMalformed) {
			t.Errorf("Render(%q) = %v, want ErrMalformed", bad.Name+bad.Version, err)
		}
	}
}
