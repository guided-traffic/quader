package rubygems

import (
	"context"
	"net/http"
	"reflect"
	"testing"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/rubygems/gemtest"
	"github.com/guided-traffic/quader/internal/formats/rubygems/names"
)

// TestR_REPO_065_WhatAProbeOfRubyGemsIs: a HEAD of a remote's .gem tells the host of a probe of its version with that file; a GET of the
// .gem, the info file, versions and a HEAD of the info file do not (formats/rubygems.md R-GEMS-018). In-memory host, gems of a few hundred
// bytes.
func TestR_REPO_065_WhatAProbeOfRubyGemsIs(t *testing.T) {
	up := kitRemote(kitKept, kitRefused)
	h := remoteHost(up)
	ctx := context.Background()
	serve := func(method, path string) int {
		t.Helper()
		resp, err := h.Serve(ctx, method, path, nil, false)
		if err != nil {
			t.Fatalf("%s %s: %v", method, path, err)
		}
		return resp.Code
	}
	seen := func() []formats.Probe { p := up.ProbesSeen(); up.Probes = nil; return p }
	gem := gemtest.Path(kitSpec(kitKept))
	if code := serve(http.MethodHead, gem); code != http.StatusOK {
		t.Fatalf("HEAD: %d", code)
	}
	got := seen()
	if want := []formats.Path{{Path: gem}}; len(got) != 1 || got[0].Name != kitGem || got[0].Version != kitKept ||
		!reflect.DeepEqual(got[0].Files, want) {
		t.Fatalf("probes %+v, want one of %s %s with %v", got, kitGem, kitKept, want)
	}
	info := names.InfoPath(kitGem)
	for _, c := range []struct{ method, path string }{
		{http.MethodGet, gem}, {http.MethodGet, info}, {http.MethodHead, info}, {http.MethodGet, pathVersions},
	} {
		if code := serve(c.method, c.path); code != http.StatusOK {
			t.Errorf("%s %s: %d", c.method, c.path, code)
		}
		if got := seen(); len(got) != 0 {
			t.Errorf("%s %s told %d probes, want none", c.method, c.path, len(got))
		}
	}
}
