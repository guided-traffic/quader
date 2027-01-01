package items

import (
	"errors"
	"testing"
)

var errNotFetched = errors.New("the remote never fetched this platform")

// The report by version of R-UI-013: a version unit that ran is done, unchanged (a copy that linked nothing new) or refused with the
// code of its first error; a unit refused before the transaction takes the code of the message that names its files; a unit stopOnError
// did not run is not reported; a version whose closure the format refused is refused by the plan; the results stand in the order of
// the units.
func TestR_UI_013_ACopyReportsEachVersionItTook(t *testing.T) {
	unit := func(key, pkg, ver string, files ...string) CopyUnit {
		u := CopyUnit{Key: key, Version: &CopyVersion{Package: pkg, Version: ver, TargetPackage: pkg, TargetVersion: ver}}
		for _, f := range files {
			u.Files = append(u.Files, CopyFile{Source: f, Target: f})
		}
		return u
	}
	a := unit("v1", "@acme/ui", "1.4.0", "@acme/ui/-/ui-1.4.0.tgz")
	b := unit("v2", "@acme/ui", "1.5.0", "@acme/ui/-/ui-1.5.0.tgz")
	c := unit("v3", "lodash", "4.17.22", "lodash/-/lodash-4.17.22.tgz")

	if _, ok := VersionResult(CopyUnit{Key: "a.bin"}, CopyResult{Files: 1}, false); ok {
		t.Fatal("a file's unit reported as a version")
	}
	cases := []struct {
		name string
		out  CopyResult
		move bool
		want string
	}{
		{"linked", CopyResult{Files: 1}, false, VersionDone},
		{"held already", CopyResult{Unchanged: 1}, false, VersionUnchanged},
		{"held already, moved", CopyResult{Unchanged: 1}, true, VersionDone},
		{"refused", CopyResult{Messages: []CopyMessage{{Level: "error", Path: a.Files[0].Source, Code: "exists", Text: "t"}}}, false, VersionRefused},
	}
	for _, tc := range cases {
		got, ok := VersionResult(a, tc.out, tc.move)
		if !ok || got.Outcome != tc.want || got.Package != "@acme/ui" || got.Version != "1.4.0" || got.Files != 1 {
			t.Errorf("%s: got %+v, want outcome %s", tc.name, got, tc.want)
		}
		if tc.want == VersionRefused && (got.Code != "exists" || got.Text != "t") {
			t.Errorf("%s: the refusal's code and text are missing: %+v", tc.name, got)
		}
	}

	// What the format says of a version it took stands at the version; a refused version carries its refusal alone.
	note := &CopyNote{Code: "go_copied_unverified", Text: "n"}
	if got, _ := VersionResult(a, CopyResult{Unchanged: 1, Note: note}, false); got.Outcome != VersionUnchanged || len(got.Notes) != 1 || got.Notes[0] != *note {
		t.Errorf("the format's note of a version: got %+v", got)
	}
	if got, _ := VersionResult(a, CopyResult{Note: note, Messages: cases[3].out.Messages}, false); got.Notes != nil {
		t.Errorf("a refused version carries a note: %+v", got)
	}

	msgs := []CopyMessage{{Level: "info", Path: "x", Code: "not_in_a_version"}, {Level: "error", Path: c.Files[0].Source, Code: "forbidden", Text: "no deploy"}}
	r, ok := RefusedVersion(c, msgs)
	if !ok || r.Outcome != VersionRefused || r.Code != "forbidden" || r.Text != "no deploy" {
		t.Errorf("a version refused before the transaction: got %+v", r)
	}
	if _, ok := RefusedVersion(b, msgs); ok {
		t.Error("a version stopOnError did not run is reported refused")
	}

	// A version whose closure its format refused an item of (an image whose platform the remote never fetched) is refused by the plan.
	img := &CopyVersion{Package: "portal/api", Version: "1.4.0", TargetPackage: "portal/api", TargetVersion: "1.4.0"}
	refused := refusedClosure([]ClosurePath{
		{Source: "portal/api/manifests/sha256:aa", Target: "portal/api/manifests/sha256:aa"},
		{Source: "portal/api/manifests/sha256:bb", Target: "portal/api/manifests/sha256:bb", Refusal: errNotFetched},
	})
	cr := ClosureRefused(img, refused)
	if cr.Outcome != VersionRefused || cr.Package != "portal/api" || cr.Files != 2 || cr.Text != errNotFetched.Error() {
		t.Errorf("a version whose closure the format refused: got %+v", cr)
	}

	rs := []CopyVersionResult{{Unit: "v3"}, {Unit: "v1"}, {Unit: "v2"}}
	OrderVersions(rs, []CopyUnit{a, b, c})
	if rs[0].Unit != "v1" || rs[1].Unit != "v2" || rs[2].Unit != "v3" {
		t.Errorf("the results are not in the units' order: %+v", rs)
	}
}
