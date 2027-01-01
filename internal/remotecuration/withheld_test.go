package remotecuration

import (
	"context"
	"slices"
	"testing"
)

// TestR_CUR_015_WhatARequestsExaminationWithholds: of the names whose examination waits or stored, the stored versions the rules do not
// deliver are withheld, in any case of their spelling and also before they are stored; a package none of whose stored versions is
// delivered is withheld whole, one with a delivered version is shown; a folder is above what an examination stored only if it holds one
// of the files of a withheld version; the ids are those of the stored versions withheld. The zero value withholds nothing. Unit, microseconds, three names.
func TestR_CUR_015_WhatARequestsExaminationWithholds(t *testing.T) {
	deliver := func(name, version string) bool {
		return name == "@corp/c" && version == "0.9.0" || name == "allowed" && version == ""
	}
	w := NewWithheld([]string{"@acme/b", "@corp/c", "allowed", "@acme/b"},
		map[string][]string{"@acme/b": {"1.0.0-RC1", "1.0.0-rc1"}, "@corp/c": {"0.9.0", "1.0.0"}, "allowed": nil}, deliver)
	w.AddPaths("@acme/b", "1.0.0-rc1", []string{"/@acme/b/-/b-1.0.0-rc1.tgz"})
	w.AddPaths("@corp/c", "0.9.0", []string{"@corp/c/-/c-0.9.0.tgz"})

	if got := w.Names(); !slices.Equal(got, []string{"@acme/b", "@corp/c", "allowed"}) {
		t.Errorf("Names = %v", got)
	}
	if got := w.Versions("@acme/b"); !slices.Equal(got, []string{"1.0.0-RC1", "1.0.0-rc1"}) {
		t.Errorf("Versions(@acme/b) = %v, want each spelling stored", got)
	}
	for _, tc := range []struct {
		name, version string
		want          bool
	}{
		{"@acme/b", "1.0.0-rc1", true},
		{"@acme/b", "1.0.0-Rc1", true},
		{"@acme/b", "2.0.0", true}, // not stored yet: its examination may be writing it now
		{"@acme/b", "", true},      // no stored version delivered: the package is withheld whole
		{"@corp/c", "1.0.0", true},
		{"@corp/c", "0.9.0", false},
		{"@corp/c", "", false}, // 0.9.0 is delivered, so the package shows
		{"allowed", "", false},
		{"left-pad", "1.3.0", false},
		{"left-pad", "", false},
	} {
		if got := w.Version(tc.name, tc.version); got != tc.want {
			t.Errorf("Version(%q, %q) = %v, want %v", tc.name, tc.version, got, tc.want)
		}
	}
	for folder, want := range map[string]bool{"@acme": true, "/@acme/b/": true, "@acme/b/-": true, "@corp": false, "": false, "@ac": false} {
		if got, err := w.Above(t.Context(), folder); got != want || err != nil {
			t.Errorf("Above(%q) = %v, want %v (paths of a delivered version are not recorded)", folder, got, want)
		}
	}

	// The ids of the stored versions withheld, a remote tag's negative one included; none of a delivered version or another name.
	for id, v := range map[int64][2]string{
		7: {"@acme/b", "1.0.0-RC1"}, -8: {"@acme/b", "1.0.0-rc1"}, 9: {"@corp/c", "0.9.0"}, 10: {"@corp/c", "1.0.0"}, 11: {"left-pad", "1.3.0"},
	} {
		w.AddID(v[0], v[1], id)
	}
	if got := w.IDs(); !slices.Equal(got, []int64{-8, 7, 10}) {
		t.Errorf("IDs = %v, want the ids of the versions withheld", got)
	}

	var zero Withheld
	above, _ := zero.Above(t.Context(), "x")
	if !zero.Empty() || zero.Version("x", "1") || zero.Package("x") || above || len(zero.IDs()) != 0 || w.Empty() {
		t.Error("the zero value withholds nothing, a filled one is not empty")
	}
}

// TestR_CUR_015_WhatNamesNoVersionIsWithheldUnlessADeliveredVersionHoldsIt: a file that names no version, as an image's layer, is withheld
// where the reader of the set says that no delivered version holds it, by its path with or without a leading slash; its folders are then
// above something withheld, and the package itself stays shown. Unit, microseconds.
func TestR_CUR_015_WhatNamesNoVersionIsWithheldUnlessADeliveredVersionHoldsIt(t *testing.T) {
	w := NewWithheld([]string{"team/app"}, map[string][]string{"team/app": {"1.0", "rc"}}, func(_, v string) bool { return v != "rc" })
	w.AddPaths("team/app", "rc", []string{"team/app/_tags/rc"})
	w = w.SetContent(func(context.Context) (map[string][]string, error) {
		return map[string][]string{"team/app": {"/team/app/_manifests/sha256:b", "team/app/_blobs/sha256:a"}}, nil
	})
	for path, want := range map[string]bool{
		"team/app/_blobs/sha256:a": true, "/team/app/_manifests/sha256:b": true, "team/app/_blobs/sha256:c": false, "team/app/_tags/rc": false,
		"other/_blobs/sha256:a": false, "": false,
	} {
		if got, err := w.Content(t.Context(), path); got != want || err != nil {
			t.Errorf("Content(%q) = %v, %v, want %v", path, got, err, want)
		}
	}
	for folder, want := range map[string]bool{"team/app/_blobs": true, "team/app/_manifests": true, "team": true, "other": false} {
		if got, err := w.Above(t.Context(), folder); got != want || err != nil {
			t.Errorf("Above(%q) = %v, %v, want %v", folder, got, err, want)
		}
	}
	if got, err := w.ContentOf(t.Context(), "team/app"); err != nil || !slices.Equal(got, []string{"team/app/_blobs/sha256:a", "team/app/_manifests/sha256:b"}) {
		t.Errorf("ContentOf = %v, %v, want the two files without a version", got, err)
	}
	of, _ := w.ContentOf(t.Context(), "other")
	held, _ := (Withheld{}).Content(t.Context(), "team/app/_blobs/sha256:a")
	if w.Package("team/app") || len(of) != 0 || held {
		t.Error("the package is shown, another name has no content, the zero value withholds nothing")
	}
}
