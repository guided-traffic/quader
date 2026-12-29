package scripttext

import (
	"errors"
	"slices"
	"strings"
	"testing"
	"testing/iotest"
)

// TestR_DEB_3980_WhatIsKeptOfAScript: the text of a script up to the bound is kept as a page shows it, with its lines and the count of
// what is left out; one above the bound, one with a NUL byte and an entry that is no regular file are named without text, and content past
// the size its file declares is no way around the bound. Unit, milliseconds, 128 KiB at the bound.
func TestR_DEB_3980_WhatIsKeptOfAScript(t *testing.T) {
	full := strings.Repeat("a", Max)
	for _, c := range []struct {
		what, in string
		regular  bool
		size     int64
		want     Script
	}{
		{"empty", "", true, 0, Script{Kind: Text}},
		{"a line without its end", "x\ny", true, 3, Script{Kind: Text, Size: 3, Lines: 2, Text: "x\ny"}},
		{"at the bound", full, true, Max, Script{Kind: Text, Size: Max, Lines: 1, Text: full}},
		{"over the bound", "", true, Max + 1, Script{Kind: TooLarge, Size: Max + 1}},
		{"longer than declared", full + "a", true, 1, Script{Kind: TooLarge, Size: Max + 1}},
		{"a program", "\x7fELF\x00\x01", true, 6, Script{Kind: Binary, Size: 6}},
		{"no regular file", "", false, 0, Script{Kind: NotFile}},
		{"a size below zero", "", false, -1, Script{Kind: NotFile}},
		{"the letters of an older package", "# J\xf6rg\n# Gr\xc3\xbc\xc3\x9fe\r\n", true, 18, Script{Kind: Text, Size: 18, Lines: 2, Text: "# Jörg\n# Grüße\n"}},
		{"what is left out", "a\u202eb\u2066c\x1b[1m\x7f\td\n", true, 17, Script{Kind: Text, Size: 17, Lines: 1, Bidi: 2, Controls: 2, Text: "abc[1m\td\n"}},
	} {
		c.want.Name = "s"
		got, err := Of("s", c.regular, c.size, strings.NewReader(c.in))
		if err != nil || got != c.want {
			t.Errorf("%s: %.200v, %v; want %.200v", c.what, got, err, c.want)
		}
	}
	if _, err := Of("s", true, 1, iotest.ErrReader(errors.New("gone"))); err == nil {
		t.Error("content that does not read is no error")
	}
}

// TestR_DEB_3980_TheNamesOfAVersionsScripts: the names over several files stand once each in the format's order, a name outside it last.
// Unit, microseconds.
func TestR_DEB_3980_TheNamesOfAVersionsScripts(t *testing.T) {
	order := []string{"config", "preinst", "postinst"}
	if got := Names(order, []string{"postinst", "b"}, []string{"a", "postinst", "config"}); !slices.Equal(got, []string{"config", "postinst", "a", "b"}) {
		t.Errorf("the names are %q", got)
	}
	if got := Names(order, nil, nil); len(got) != 0 {
		t.Errorf("no script has the names %q", got)
	}
}
