package pub

import (
	"context"
	"net/http"
	"reflect"
	"testing"

	"github.com/guided-traffic/quader/internal/formats"
)

// TestR_REPO_065_WhatAProbeOfPubIs: a HEAD of a remote's archive tells the host of a probe of its version with the archive; a GET of the
// archive, the listing and a HEAD of the listing do not (R-PUB-017). In-memory host, archives of a few hundred bytes.
func TestR_REPO_065_WhatAProbeOfPubIs(t *testing.T) {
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
	archive := archivePath(kitPackage, kitKept)
	if code := serve(http.MethodHead, archive); code != http.StatusOK {
		t.Fatalf("HEAD: %d", code)
	}
	got := seen()
	if want := []formats.Path{{Path: archive}}; len(got) != 1 || got[0].Name != kitPackage || got[0].Version != kitKept ||
		!reflect.DeepEqual(got[0].Files, want) {
		t.Fatalf("probes %+v, want one of %s %s with %v", got, kitPackage, kitKept, want)
	}
	for _, c := range []struct{ method, path string }{
		{http.MethodGet, archive}, {http.MethodGet, listingPath(kitPackage)}, {http.MethodHead, listingPath(kitPackage)},
	} {
		if code := serve(c.method, c.path); code != http.StatusOK {
			t.Errorf("%s %s: %d", c.method, c.path, code)
		}
		if got := seen(); len(got) != 0 {
			t.Errorf("%s %s told %d probes, want none", c.method, c.path, len(got))
		}
	}
}
