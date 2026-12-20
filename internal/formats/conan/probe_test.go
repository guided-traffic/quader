package conan

import (
	"net/http"
	"reflect"
	"testing"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/conan/conantest"
)

// TestR_REPO_065_WhatAProbeOfConanIs: a HEAD of a recipe revision's conanfile.py on a remote tells the host of a probe of its version with
// the two files that make the revision complete; a GET of it, a HEAD of another file, of a binary's file and of a JSON answer do not
// (R-CONAN-020). In-memory host, files below a kilobyte.
func TestR_REPO_065_WhatAProbeOfConanIs(t *testing.T) {
	up := kitRemote(kitKept)
	h, _ := remoteHost(t, up, storedUpstream(up))
	r := kitRecipe(kitKept)
	seen := func(method, path string) []formats.Probe {
		t.Helper()
		up.Probes = nil
		res, err := send(h, method, path, nil)
		if err != nil || res.Code != http.StatusOK {
			t.Fatalf("%s %s: %v %v", method, path, res, err)
		}
		return up.ProbesSeen()
	}
	want := []formats.Probe{{Name: kitPackage, Version: kitKept, Files: []formats.Path{
		{Path: r.Stored("conanmanifest.txt")}, {Path: r.Stored("conanfile.py")},
	}}}
	if got := seen(http.MethodHead, r.Path("conanfile.py")); !reflect.DeepEqual(got, want) {
		t.Errorf("the probes %+v, want %+v", got, want)
	}
	for _, c := range []struct{ method, path string }{
		{http.MethodGet, r.Path("conanfile.py")},
		{http.MethodHead, r.Path("conanmanifest.txt")},
		{http.MethodHead, conantest.Binary(r, "Linux", "one").Path("conaninfo.txt")},
		{http.MethodHead, kitReference(kitKept) + "/latest"},
	} {
		if got := seen(c.method, c.path); len(got) != 0 {
			t.Errorf("%s %s told %+v, want no probe", c.method, c.path, got)
		}
	}
}
