package scripttext

import (
	"errors"
	"maps"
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

// TestR_UI_221_AFilesScriptsAreKeptWholeOrNotAtAll: a script's name and interpreter are the package's own strings and get the rule of the
// text, what is left out of them counted with what was left out of it; more scripts than the bound, texts over the bound of them all, a
// name or an interpreter over its bound and a script without a name leave the file unread, never a part of its scripts. Unit,
// milliseconds, 512 KiB at the bound of the texts.
func TestR_UI_221_AFilesScriptsAreKeptWholeOrNotAtAll(t *testing.T) {
	one := func(name, interpreter string) []Script {
		return []Script{{Name: name, Interpreter: interpreter, Kind: NotFile}}
	}
	in := []Script{{Name: "po\u202est\x00\n", Interpreter: "/bin/\x1bsh\t-e\u2066", Kind: Text, Size: 9, Lines: 1, Text: "echo\n", Bidi: 1, Controls: 1}, one("J\xf6rg", "")[0]}
	want := []Script{{Name: "post", Interpreter: "/bin/sh-e", Kind: Text, Size: 9, Lines: 1, Text: "echo\n", Bidi: 3, Controls: 5}, one("Jörg", "")[0]}
	if got, fits := Kept(in); !fits || !slices.Equal(got, want) {
		t.Errorf("the scripts are kept as %+v, %t; want %+v", got, fits, want)
	}
	if got, fits := Kept(nil); !fits || len(got) != 0 {
		t.Errorf("no script: %+v, %t; want it kept as none", got, fits)
	}
	texts := slices.Repeat([]Script{{Name: "post", Kind: Text, Size: Max, Lines: 1, Text: strings.Repeat("a", Max)}}, MaxTexts/Max)
	if got, fits := Kept(texts); !fits || len(got) != len(texts) {
		t.Errorf("texts at the bound of them all: %d scripts, %t; want all of them", len(got), fits)
	}
	for what, in := range map[string][]Script{
		"too many":                       slices.Repeat(one("post", ""), MaxScripts+1),
		"texts over the bound of all":    append(texts, Script{Name: "pre", Kind: Text, Size: 1, Lines: 1, Text: "a"}),
		"no name":                        one("", ""),
		"a name of nothing that is kept": one("\u202e\x00", ""),
		"a name over the bound":          one(strings.Repeat("n", MaxName+1), ""),
		"an interpreter over it":         one("post", strings.Repeat("i", MaxInterpreter+1)),
		"a name the decoding grows":      one(strings.Repeat("\xf6", MaxName), ""),
	} {
		if got, fits := Kept(in); fits || got != nil {
			t.Errorf("%s: %d scripts, %t; want the file unread", what, len(got), fits)
		}
	}
}

// TestR_DEB_3980_TheNamesOfAVersionsScripts: the names over several files stand once each in the format's order, a name outside it last; a
// name of several words stands where its first one does. Unit, microseconds.
func TestR_DEB_3980_TheNamesOfAVersionsScripts(t *testing.T) {
	order := []string{"config", "preinst", "postinst"}
	if got := Names(order, []string{"postinst", "b"}, []string{"a", "postinst", "config"}); !slices.Equal(got, []string{"config", "postinst", "a", "b"}) {
		t.Errorf("the names are %q", got)
	}
	if got := Names([]string{"%post", "%triggerin"}, []string{"%triggerin -- b", "%other", "%triggerin -- a", "%post"}); !slices.Equal(got, []string{"%post", "%triggerin -- a", "%triggerin -- b", "%other"}) {
		t.Errorf("the names of several words are %q", got)
	}
	if got := Names(order, nil, nil); len(got) != 0 {
		t.Errorf("no script has the names %q", got)
	}
}

// TestR_UI_221_AScriptNamesWhatItWatches: the watched names stand behind the script's in one list that never passes its bound and is cut
// between two characters; without them the name is the script's kind, which a version names once. Unit, microseconds.
func TestR_UI_221_AScriptNamesWhatItWatches(t *testing.T) {
	list := func(limit int, names ...string) (out string) {
		for _, n := range names {
			out = Watch(out, n, limit)
		}
		return out
	}
	for want, got := range map[string]string{
		"/bin, /usr/bin": list(14, "/bin", "/usr/bin"),
		"/bin, /usr…":    list(13, "/bin", "/usr/bin", "/a"),
		"Jö…":            list(6, "J\xf6\xf6rg"),
	} {
		if got != want {
			t.Errorf("the list is %q, want %q", got, want)
		}
	}
	if got := Once([]string{"%post", "trigger" + Watches + "/bin", "trigger" + Watches + "/lib"}, Kind); !slices.Equal(got, []string{"%post", "trigger"}) {
		t.Errorf("the kinds are %q", got)
	}
}

// TestR_UI_221_TwoFilesOfOneWordNameTheirFolder: a version's files are told apart by their word, by their folder too where two have the
// same. Unit, microseconds.
func TestR_UI_221_TwoFilesOfOneWordNameTheirFolder(t *testing.T) {
	got := Labels(map[string]string{"a.apk": "x86_64", "b/x/a.apk": "x86_64", "b/y/a.apk": "aarch64"})
	if want := map[string]string{"a.apk": "x86_64 (/)", "b/x/a.apk": "x86_64 (/b/x)", "b/y/a.apk": "aarch64"}; !maps.Equal(got, want) {
		t.Errorf("the labels are %v, want %v", got, want)
	}
}
