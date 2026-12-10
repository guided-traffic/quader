package deb

import (
	"errors"
	"io"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/guided-traffic/quader/internal/formats/deb/control"
)

// The long descriptions the upstream catalogue searches (formats/debian.md R-DEB-036, remote-curation.md Q-CUR-269), read
// from a tiny English translation and a tiny Packages index in the test: hello's paragraph of Debian trixie's main/i18n/Translation-en
// (recorded 2026-12-10) with the Description-md5 Debian names it by, and the same description carried inline by a third-party
// archive's Packages record. Unit tier, milliseconds, 2 KB.

const helloMD5 = "c4a4aec43084cfb4a44c959b27e3a6d6" // Debian's Description-md5 of hello in trixie

const helloText = "The GNU hello program produces a familiar, friendly greeting.  It\n" +
	"allows non-programmers to use a classic computer science tool which\n" +
	"would otherwise be unavailable to them.\n" +
	"\n" +
	"Seriously, though: this is an example of how to do a Debian package.\n" +
	"It is the Debian version of the GNU Project's `hello world' program\n" +
	"(which is itself an example for the GNU Project)."

const translationEn = `Package: hello
Description-md5: c4a4aec43084cfb4a44c959b27e3a6d6
Description-en: example package based on GNU hello
 The GNU hello program produces a familiar, friendly greeting.  It
 allows non-programmers to use a classic computer science tool which
 would otherwise be unavailable to them.
 .
 Seriously, though: this is an example of how to do a Debian package.
 It is the Debian version of the GNU Project's ` + "`hello world'" + ` program
 (which is itself an example for the GNU Project).

Package: hello-again
Description-md5: c4a4aec43084cfb4a44c959b27e3a6d6
Description-en: example package based on GNU hello
 The same description again: an index names it once per package.

Package: short-only
Description-md5: 0123456789abcdef0123456789abcdef
Description-en: a synopsis without a long description
`

// packagesInline is a third-party archive's Packages index: hello's description inline and no Description-md5, and a record whose
// Description-md5 names a description of the translation.
const packagesInline = `Package: hello
Version: 2.10-5
Architecture: amd64
Filename: pool/main/h/hello/hello_2.10-5_amd64.deb
Size: 1000
SHA256: 0000000000000000000000000000000000000000000000000000000000000000
Description: example package based on GNU hello
 The GNU hello program produces a familiar, friendly greeting.  It
 allows non-programmers to use a classic computer science tool which
 would otherwise be unavailable to them.
 .
 Seriously, though: this is an example of how to do a Debian package.
 It is the Debian version of the GNU Project's ` + "`hello world'" + ` program
 (which is itself an example for the GNU Project).

Package: tool
Version: 1.0
Architecture: amd64
Filename: pool/main/t/tool/tool_1.0_amd64.deb
Size: 1000
SHA256: 1111111111111111111111111111111111111111111111111111111111111111
Description: a tool
Description-md5: abcdefabcdefabcdefabcdefabcdefab
`

func paragraphs(t *testing.T, text string) []control.Paragraph {
	t.Helper()
	cr := control.NewReader(strings.NewReader(text), false)
	var out []control.Paragraph
	for {
		p, err := cr.Next()
		if errors.Is(err, io.EOF) {
			return out
		}
		if err != nil {
			t.Fatal(err)
		}
		out = append(out, p)
	}
}

func TestR_DEB_036_ATranslationsLongDescriptionsAreKeptByTheirDescriptionMD5(t *testing.T) {
	var d descriptions
	held := 0
	for _, p := range paragraphs(t, translationEn) {
		if translationEntry(p, &d) {
			held++
		}
	}
	if held != 2 {
		t.Fatalf("%d paragraphs hold a long description, want 2: a synopsis alone holds none", held)
	}
	md5s, texts := d.taken()
	if len(md5s) != 1 || md5s[0] != helloMD5 || texts[0] != helloText {
		t.Fatalf("kept %q %q, want hello's description once under %s, its \".\" an empty line", md5s, texts, helloMD5)
	}
}

func TestR_DEB_036_AnInlineLongDescriptionIsKeyedAsAptKeysIt(t *testing.T) {
	var b batch
	var d descriptions
	for _, p := range paragraphs(t, packagesInline) {
		if binaryEntryWith(p, &b, &d) != 1 {
			t.Fatalf("the record of %s is not read", p.Value("Package"))
		}
	}
	// apt's Description-md5 of the field as written: the same key Debian's translation names hello's description by, so the search
	// joins one table whichever place the archive keeps it in.
	if got := b.arg.DescriptionMd5s; len(got) != 2 || got[0] != helloMD5 || got[1] != "abcdefabcdefabcdefabcdefabcdefab" {
		t.Fatalf("the rows' Description-md5 are %q, want %s computed and the one the record names", got, helloMD5)
	}
	if got := b.arg.Descriptions[0]; got != "example package based on GNU hello" {
		t.Fatalf("the short description is %q", got)
	}
	md5s, texts := d.taken()
	if len(md5s) != 1 || md5s[0] != helloMD5 || texts[0] != helloText {
		t.Fatalf("kept %q %q, want hello's inline description under %s", md5s, texts, helloMD5)
	}
}

func TestR_DEB_036_TheLongDescriptionsAreBounded(t *testing.T) {
	long := "a" + strings.Repeat("é", maxDescriptionBytes/2) // two bytes each after one: the bound falls inside a character
	_, text, ok := longDescription("synopsis\n" + long)
	if !ok || len(text) != maxDescriptionBytes-1 || !utf8.ValidString(text) {
		t.Fatalf("a long description of %d bytes is kept with %d bytes, want %d ending at a character's end", len(long), len(text),
			maxDescriptionBytes-1)
	}
	d := descriptions{bytes: maxDescriptionsBytes - 3}
	if d.add("0123456789abcdef0123456789abcdef", "four") || !d.full {
		t.Fatalf("a description beyond the index's bound of %d bytes is kept", maxDescriptionsBytes)
	}
	if !d.add("fedcba9876543210fedcba9876543210", "abc") || d.pending() != 1 {
		t.Fatal("a description within the bound is not kept")
	}
}
