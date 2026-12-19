package composer

import (
	"context"
	"net/http"
	"reflect"
	"testing"

	"github.com/guided-traffic/quader/internal/formats"
)

// TestR_REPO_065_WhatAProbeOfComposerIs: a HEAD of a remote's archive tells the host of a probe of its version, in the canon the catalogue
// queues by (1.2.0), with the archive; a GET of the archive, a document and a HEAD of a document do not (R-COMPOSER-018). In-memory host, archives of a few hundred
// bytes.
func TestR_REPO_065_WhatAProbeOfComposerIs(t *testing.T) {
	up := kitRemote(kitKept, kitRefused)
	h := remoteHost(up)
	if err := storedDocuments(up)(h); err != nil {
		t.Fatal(err)
	}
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
	archive := kitDist(kitKept)
	if code := serve(http.MethodHead, archive); code != http.StatusOK {
		t.Fatalf("HEAD: %d", code)
	}
	got := seen()
	if want := []formats.Path{{Path: archive}}; len(got) != 1 || got[0].Name != kitPackage || got[0].Version != "1.2.0" ||
		!reflect.DeepEqual(got[0].Files, want) {
		t.Fatalf("probes %+v, want one of %s 1.2.0 with %v", got, kitPackage, want)
	}
	doc := documentPath(kitPackage, false)
	for _, c := range []struct{ method, path string }{{http.MethodGet, archive}, {http.MethodGet, doc}, {http.MethodHead, doc}} {
		if code := serve(c.method, c.path); code != http.StatusOK {
			t.Errorf("%s %s: %d", c.method, c.path, code)
		}
		if got := seen(); len(got) != 0 {
			t.Errorf("%s %s told %d probes, want none", c.method, c.path, len(got))
		}
	}
}
