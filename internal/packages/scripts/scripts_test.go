package scripts

import (
	"slices"
	"testing"

	"github.com/guided-traffic/quader/internal/meta/postgres/q"
)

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
