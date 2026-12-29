package formats

import "testing"

// TestR_UI_221_TheFileWhoseScriptsAreAnswered: without a path the first package file by its label, a source package after the others, with one
// that file; a file the format names no package file is neither listed nor answered. Unit, microseconds.
func TestR_UI_221_TheFileWhoseScriptsAreAnswered(t *testing.T) {
	files := []ScriptFile{{ItemID: 1, Path: "a.pkg"}, {ItemID: 2, Path: "b.pkg"}, {ItemID: 3, Path: "c.sig"}}
	labels := map[string]string{"a.pkg": "arm64", "b.pkg": "amd64", "gone.pkg": "riscv64"}
	for path, want := range map[string]int64{"": 2, "a.pkg": 1, "b.pkg": 2, "c.sig": 0, "gone.pkg": 0} {
		got, named, ok := PickScriptFile(files, labels, path)
		if got.ItemID != want || ok != (want != 0) || len(named) != 2 || named[0].Label != "amd64" {
			t.Errorf("%q: %+v of %+v, %t; want file %d", path, got, named, ok, want)
		}
	}
	got, named, _ := PickScriptFile(files, map[string]string{"a.pkg": "src (/s)", "b.pkg": "x86_64", "c.sig": "src"}, "")
	if got.Label != "x86_64" || len(named) != 3 || named[1].Label != "src" || named[2].Label != "src (/s)" {
		t.Errorf("a version with source packages opens %+v of %+v, want them after the file a machine installs", got, named)
	}
	if _, named, ok := PickScriptFile(files, nil, ""); ok || named != nil {
		t.Errorf("a version without a package file: %+v, %t", named, ok)
	}
}
