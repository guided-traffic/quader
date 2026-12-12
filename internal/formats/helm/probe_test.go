package helm

import (
	"context"
	"net/http"
	"reflect"
	"testing"

	"github.com/guided-traffic/quader/internal/formats"
)

// TestR_REPO_065_WhatAProbeOfHelmIs: a HEAD of a chart archive the remote's index lists tells the host of a probe of its version with
// the archive; a GET of the archive, the index, a HEAD of the index and a HEAD of an archive the index does not list do not (R-HELM-014).
// Milliseconds; archives of a few hundred bytes.
func TestR_REPO_065_WhatAProbeOfHelmIs(t *testing.T) {
	up := kitRemote(kitEntries())
	h := remoteHost(up)
	ctx := context.Background()
	if err := h.FillUpstream(ctx, fileIndex); err != nil {
		t.Fatal(err)
	}
	serve := func(method, path string) int {
		t.Helper()
		resp, err := h.Serve(ctx, method, path, nil, false)
		if err != nil {
			t.Fatalf("%s %s: %v", method, path, err)
		}
		return resp.Code
	}
	seen := func() []formats.Probe { p := up.ProbesSeen(); up.Probes = nil; return p }

	t.Run("a HEAD of an archive names its version", func(t *testing.T) {
		if code := serve(http.MethodHead, ArchivePath(kitChart, kitKept)); code != http.StatusOK {
			t.Fatalf("HEAD: %d", code)
		}
		got := seen()
		want := []formats.Path{{Path: ArchivePath(kitChart, kitKept)}}
		if len(got) != 1 || got[0].Name != kitChart || got[0].Version != kitKept || !reflect.DeepEqual(got[0].Files, want) {
			t.Fatalf("probes %+v, want one of %s %s with %v", got, kitChart, kitKept, want)
		}
	})
	t.Run("a GET, the index and an archive the index does not list are none", func(t *testing.T) {
		for _, c := range []struct {
			method, path string
			code         int
		}{
			{http.MethodGet, ArchivePath(kitChart, kitKept), http.StatusOK},
			{http.MethodGet, fileIndex, http.StatusOK},
			{http.MethodHead, fileIndex, http.StatusOK},
			{http.MethodHead, ArchivePath(kitChart, "3.0.0"), http.StatusNotFound},
		} {
			if code := serve(c.method, c.path); code != c.code {
				t.Errorf("%s %s: %d, want %d", c.method, c.path, code, c.code)
			}
			if got := seen(); len(got) != 0 {
				t.Errorf("%s %s told %d probes, want none", c.method, c.path, len(got))
			}
		}
	})
}
