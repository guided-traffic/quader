package providerdocs

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"fmt"
	"os"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/guided-traffic/quader/internal/formats/terraform/rows"
	"github.com/guided-traffic/quader/internal/formats/untrusted"
)

// entry is one entry of a crafted archive.
type entry struct {
	name, body, link string
	typ              byte
	size             int64 // a declared size beyond the body, written as zeros
}

// tarGz writes the entries as a gzip-compressed tar archive.
func tarGz(t testing.TB, entries ...entry) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := gzip.NewWriter(&buf)
	tw := tar.NewWriter(zw)
	for _, e := range entries {
		h := &tar.Header{Name: e.name, Mode: 0o644, Typeflag: e.typ, Linkname: e.link}
		switch e.typ {
		case 0:
			h.Typeflag, h.Size = tar.TypeReg, int64(len(e.body))
			if e.size > 0 {
				h.Size = e.size
			}
		case tar.TypeDir:
			h.Mode = 0o755
		}
		if err := tw.WriteHeader(h); err != nil {
			t.Fatal(err)
		}
		if h.Typeflag == tar.TypeReg {
			if _, err := tw.Write([]byte(e.body)); err != nil {
				t.Fatal(err)
			}
			if e.size > int64(len(e.body)) {
				if _, err := tw.Write(make([]byte, e.size-int64(len(e.body)))); err != nil {
					t.Fatal(err)
				}
			}
		}
	}
	if err := tw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func page(name, body string) entry { return entry{name: name, body: body} }

// TestR_TF_023_TheDocsFolderOfTfplugindocsIsRead reads the fixture the real tool made (testdata/README.md): the four pages of
// hashicorp/null 3.2.4 in the order of the index, their front matter, their Markdown without it, and the eight CDK for Terraform
// translations counted as files that are no page. Milliseconds; 6 KB.
func TestR_TF_023_TheDocsFolderOfTfplugindocsIsRead(t *testing.T) {
	f, err := os.Open("testdata/terraform-provider-null_3.2.4_docs.tar.gz")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }()
	set, err := Read(context.Background(), f)
	if err != nil {
		t.Fatal(err)
	}
	if set.Source != rows.DocSourcePublish || set.Ignored != 8 {
		t.Errorf("source %q, ignored %d; want publish and 8", set.Source, set.Ignored)
	}
	want := []struct{ kind, slug, title string }{
		{rows.DocOverview, "index", "Provider: Null"},
		{rows.DocGuides, "terraform-migration", "terraform_data Migration Guide"},
		{rows.DocResources, "resource", "null_resource Resource - terraform-provider-null"},
		{rows.DocDataSources, "data_source", "null_data_source Data Source - terraform-provider-null"},
	}
	if len(set.Pages) != len(want) {
		t.Fatalf("pages = %d, want %d", len(set.Pages), len(want))
	}
	for i, w := range want {
		p := set.Pages[i]
		if p.Kind != w.kind || p.Slug != w.slug || p.Title != w.title || p.Subcategory != "" || p.Truncated {
			t.Errorf("page %d = %s/%s %q %q, want %s/%s %q", i, p.Kind, p.Slug, p.Title, p.Subcategory, w.kind, w.slug, w.title)
		}
		if strings.HasPrefix(p.Body, "---") || !strings.HasPrefix(p.Body, "# ") {
			t.Errorf("page %s/%s keeps its front matter or loses its heading: %.60q", p.Kind, p.Slug, p.Body)
		}
	}
	d := set.Pages[3].Description
	if !strings.HasPrefix(d, "The null_data_source data source implements the standard data source lifecycle but does not\ninteract") ||
		strings.Contains(d, "  ") {
		t.Errorf("the literal block of the data source's description = %q", d)
	}
}

// TestR_TF_023_TheLegacyLayoutIsReadWhenDocsHoldsNone reads website/docs/ with r/ and d/ and both extensions; beside a page of docs/ the
// legacy pages are files that are no page, as the registry prefers docs/. Milliseconds; bytes.
func TestR_TF_023_TheLegacyLayoutIsReadWhenDocsHoldsNone(t *testing.T) {
	legacy := []entry{
		page("website/docs/index.html.markdown", "---\npage_title: \"Provider: Inventory\"\n---\n# Inventory\n"),
		page("website/docs/r/item.html.markdown", "---\nsubcategory: Items\n---\n# inventory_item\n"),
		page("website/docs/r/item.html.md", "# the second file of the page\n"),
		page("website/docs/d/items.html.md", "# inventory_items\n"),
		page("website/docs/r/notes.txt", "not a page"),
		page("website/docs/layout.erb", "not a page"),
	}
	set, err := Read(context.Background(), bytes.NewReader(tarGz(t, legacy...)))
	if err != nil {
		t.Fatal(err)
	}
	got := []string{}
	for _, p := range set.Pages {
		got = append(got, p.Kind+"/"+p.Slug+"/"+p.Subcategory)
	}
	if want := "overview/index/ resources/item/Items data-sources/items/"; strings.Join(got, " ") != want || set.Ignored != 3 {
		t.Errorf("pages %v, ignored %d; want %s and 3", got, set.Ignored, want)
	}
	set, err = Read(context.Background(), bytes.NewReader(tarGz(t, append(legacy, page("docs/resources/item.md", "# item\n"))...)))
	if err != nil {
		t.Fatal(err)
	}
	if len(set.Pages) != 1 || set.Pages[0].Slug != "item" || set.Ignored != 6 {
		t.Errorf("beside docs/: %d pages, ignored %d; want the page of docs/ and 6", len(set.Pages), set.Ignored)
	}
}

// TestR_TF_023_TheUntrustedReaderRefusesWhatItMayNotRead holds every refusal of the archive (R-TF-023, R-ARCH-028): a refusal of its
// structure is 422, a bound crossed 413. Milliseconds to a quarter of a second (the 10,001 entries); bytes, the declared 16 MiB file
// compresses to kilobytes.
func TestR_TF_023_TheUntrustedReaderRefusesWhatItMayNotRead(t *testing.T) {
	ok := page("docs/index.md", "# index\n")
	many := []entry{ok}
	for i := range MaxEntries {
		many = append(many, page(fmt.Sprintf("other/%d", i), ""))
	}
	deep := "docs/" + strings.Repeat("a/", MaxDepth) + "x.md"
	cases := []struct {
		name    string
		archive []byte
		large   bool
		detail  string
	}{
		{"not gzip", []byte("PK\x03\x04 a zip"), false, ""},
		{"a symbolic link", tarGz(t, ok, entry{name: "docs/resources/x.md", typ: tar.TypeSymlink, link: "../index.md"}), false, "link"},
		{"a hard link", tarGz(t, ok, entry{name: "docs/resources/x.md", typ: tar.TypeLink, link: "docs/index.md"}), false, "hard link"},
		{"a name that leaves the archive", tarGz(t, ok, page("docs/../../etc/passwd", "x")), false, "leaves the archive"},
		{"an absolute name", tarGz(t, ok, page("/docs/resources/x.md", "x")), false, "absolute"},
		{"a name nested too deep", tarGz(t, ok, page(deep, "x")), false, "deeper"},
		{"no page", tarGz(t, page("README.md", "x"), page("docs/cdktf/python/index.md", "x")), false, "no page"},
		{"too many entries", tarGz(t, many...), true, "entries"},
		{"a file that is too large", tarGz(t, ok, entry{name: "docs/resources/big.md", size: MaxFileBytes + 1}), true, "larger"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := Read(context.Background(), bytes.NewReader(tc.archive))
			switch {
			case err == nil:
				t.Fatal("read, want a refusal")
			case tc.large && !untrusted.IsTooLarge(err):
				t.Fatalf("err = %v, want 413", err)
			case !tc.large && !untrusted.IsRefused(err):
				t.Fatalf("err = %v, want 422", err)
			case !strings.Contains(err.Error(), tc.detail):
				t.Fatalf("err = %v, want it to name %q", err, tc.detail)
			}
		})
	}
}

// TestR_TF_023_APageIsCutAtTheRegistrysBound: a page longer than 500 KB is cut on a character's start and marked, as the registry
// cuts it; a second file of the same page is passed over. Milliseconds; 500 KB.
func TestR_TF_023_APageIsCutAtTheRegistrysBound(t *testing.T) {
	// Text that compresses as prose does, far below the reader's bound of 100:1.
	var b strings.Builder
	b.WriteString("# long\n")
	for x := uint32(1); b.Len() < MaxPageBytes+100; x = x*1664525 + 1013904223 {
		b.WriteString([]string{"ä", "b", "c ", "d\n", "e", "f", "g", "h"}[x>>29])
	}
	long := b.String()
	set, err := Read(context.Background(), bytes.NewReader(tarGz(t, page("docs/guides/long.md", long))))
	if err != nil {
		t.Fatal(err)
	}
	p := set.Pages[0]
	if !p.Truncated || len(p.Body) > MaxPageBytes || len(p.Body) < MaxPageBytes-1 || !utf8.ValidString(p.Body) {
		t.Errorf("a long page: truncated %t, %d bytes, valid %t", p.Truncated, len(p.Body), utf8.ValidString(p.Body))
	}
}

// TestR_TF_023_ThePagesValuesHoldTextAColumnTakes: the values of the front matter and the page after it are UTF-8 without a NUL, whatever
// their bytes and escapes spell, each within its bound once they are replaced. Unit, milliseconds; a page of 100 bytes and one of 1 KB.
func TestR_TF_023_ThePagesValuesHoldTextAColumnTakes(t *testing.T) {
	p := Page("guides", "x", []byte("---\npage_title: \"a\\x00b\\xffc\"\nsubcategory: \"\\000e\"\ndescription: \"d\\u0000e\"\n---\nbody\x00\xff"))
	if p.Title != "a\uFFFDb\uFFFDc" || p.Subcategory != "\uFFFDe" || p.Description != "d\uFFFDe" || p.Body != "body\uFFFD\uFFFD" {
		t.Errorf("title %q, subcategory %q, description %q, body %q; want each NUL and each byte that is no UTF-8 replaced", p.Title, p.Subcategory, p.Description, p.Body)
	}
	long := Page("guides", "x", []byte("---\npage_title: \""+strings.Repeat("\\x00", maxTitleBytes/2)+"\"\n---\n"))
	if len(long.Title) > maxTitleBytes || !utf8.ValidString(long.Title) {
		t.Errorf("a title of %d bytes, valid UTF-8 %v; want at most %d", len(long.Title), utf8.ValidString(long.Title), maxTitleBytes)
	}
}

// TestR_TF_023_TheFrontMatter reads the subset of YAML the registries' front matter uses. Microseconds.
func TestR_TF_023_TheFrontMatter(t *testing.T) {
	cases := []struct {
		name, text      string
		title, sub, des string
		body            string
	}{
		{"plain and quoted", "---\npage_title: \"Provider: A\"\nsubcategory: 'It''s B'\ndescription: plain text # a comment\n---\n# A\n", "Provider: A", "It's B", "plain text", "# A\n"},
		{"a literal block with a comment line", "---\n# generated\npage_title: x\ndescription: |-\n  one\n  two\n\n  three\n---\nbody", "x", "", "one\ntwo\n\nthree", "body"},
		{"a folded block", "---\ndescription: >-\n  one\n  two\n---\n", "", "", "one two", ""},
		{"CR LF", "---\r\npage_title: x\r\n---\r\n# A\r\n", "x", "", "", "# A\r\n"},
		{"no front matter", "# A\n---\n", "", "", "", "# A\n---\n"},
		{"not closed", "---\npage_title: x\n# A\n", "", "", "", "---\npage_title: x\n# A\n"},
		{"an empty subcategory", "---\nsubcategory: \"\"\n---\n", "", "", "", ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			p := Page(rows.DocGuides, "x", []byte(tc.text))
			if p.Title != tc.title || p.Subcategory != tc.sub || p.Description != tc.des || p.Body != tc.body {
				t.Errorf("= %q %q %q %q, want %q %q %q %q", p.Title, p.Subcategory, p.Description, p.Body, tc.title, tc.sub, tc.des, tc.body)
			}
		})
	}
}

// TestR_TF_023_TheRegistrysCalloutsBecomeQuotes: a paragraph that starts with ->, ~> or !> is a quote; inside a code block it stays.
// Microseconds.
func TestR_TF_023_TheRegistrysCalloutsBecomeQuotes(t *testing.T) {
	in := "-> **Note** one\nline two\n\n~> **Note** three\n\n```\n!> code\n```\n\nx -> y\n!> **Warning** four\n"
	want := "> **Note** one\nline two\n\n> **Note** three\n\n```\n!> code\n```\n\nx -> y\n!> **Warning** four\n"
	if got := Callouts(in); got != want {
		t.Errorf("Callouts = %q, want %q", got, want)
	}
}
