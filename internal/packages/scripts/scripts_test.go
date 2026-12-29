package scripts

import (
	"slices"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/formats/scripttext"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
)

// TestR_UI_221_AFilesScriptsAreKeptWholeOrNotAtAll: a name's bytes the table refuses are cleaned; more scripts than the bound, a name or
// an interpreter over its bound and a script without a name leave the file unread, never a part of its scripts. Unit, microseconds.
func TestR_UI_221_AFilesScriptsAreKeptWholeOrNotAtAll(t *testing.T) {
	one := func(name, interpreter string) []scripttext.Script {
		return []scripttext.Script{{Name: name, Interpreter: interpreter, Kind: scripttext.NotFile}}
	}
	got, fits := storable(one("post\x00\xff", "/bin/sh"))
	if !fits || len(got) != 1 || got[0].Name != "post\uFFFD\uFFFD" || got[0].Interpreter != "/bin/sh" {
		t.Errorf("a name to clean: %+v, %t", got, fits)
	}
	if got, fits := storable(nil); !fits || len(got) != 0 {
		t.Errorf("no script: %+v, %t; want it kept as none", got, fits)
	}
	for what, in := range map[string][]scripttext.Script{
		"too many":                  make([]scripttext.Script, scripttext.MaxScripts+1),
		"no name":                   one("", ""),
		"a name over the bound":     one(strings.Repeat("n", scripttext.MaxName+1), ""),
		"an interpreter over it":    one("post", strings.Repeat("i", scripttext.MaxInterpreter+1)),
		"a name the cleaning grows": one(strings.Repeat("\x00", scripttext.MaxName), ""),
	} {
		if got, fits := storable(in); fits || got != nil {
			t.Errorf("%s: %+v, %t; want the file unread", what, got, fits)
		}
	}
}

// TestR_DEB_3980_AVersionsScriptsAreThoseOfEveryFile: the scripts of a version are the names over its files, each once in the format's
// order; while one file is not read, or could not be, nothing is said of them, never that there are none. Unit, microseconds.
func TestR_DEB_3980_AVersionsScriptsAreThoseOfEveryFile(t *testing.T) {
	file := func(known bool, names ...string) q.ItemScriptNamesRow {
		return q.ItemScriptNamesRow{VersionID: 1, Known: known, Names: names}
	}
	for _, c := range []struct {
		what  string
		files []q.ItemScriptNamesRow
		want  []string
		known bool
	}{
		{"no script", []q.ItemScriptNamesRow{file(true)}, nil, true},
		{"two files", []q.ItemScriptNamesRow{file(true, "postinst", "postrm"), file(true, "config", "postinst")}, []string{"config", "postinst", "postrm"}, true},
		{"a file that is not read", []q.ItemScriptNamesRow{file(true, "postinst"), file(false)}, nil, false},
		{"the first of them not read", []q.ItemScriptNamesRow{file(false), file(true, "postinst")}, nil, false},
	} {
		got, known := overFiles([]string{"config", "postinst", "postrm"}, append(c.files, q.ItemScriptNamesRow{VersionID: 2, Known: true}))[1]
		if !slices.Equal(got, c.want) || known != c.known {
			t.Errorf("%s: %v, known %t; want %v, %t", c.what, got, known, c.want, c.known)
		}
	}
}
