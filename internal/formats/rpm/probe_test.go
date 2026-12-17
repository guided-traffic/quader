package rpm

import (
	"context"
	"net/http"
	"reflect"
	"testing"

	"github.com/guided-traffic/quader/internal/formats"
)

// TestR_REPO_065_WhatAProbeOfRPMIs: a HEAD of a package file tells the host of a probe of its version with the file; a GET of the file,
// a HEAD of repomd.xml and a HEAD of a package the upstream does not have do not (R-REPO-065, R-RPM-015). Milliseconds; one package of
// a few hundred bytes and its root's metadata.
func TestR_REPO_065_WhatAProbeOfRPMIs(t *testing.T) {
	a := newRemotePkg("libfoo", "1.0", "1.el10", "x86_64")
	h, up := remoteWorld(tree(upstreamKey(), a), nil)
	listed(h, a)
	ctx := context.Background()
	call := func(method, path string) int {
		t.Helper()
		resp, err := h.Serve(ctx, method, path, nil, false)
		if err != nil {
			t.Fatalf("%s %s: %v", method, path, err)
		}
		return resp.Code
	}
	seen := func() []formats.Probe { p := up.ProbesSeen(); up.Probes = nil; return p }

	t.Run("a HEAD of a package file names its version", func(t *testing.T) {
		if code := call(http.MethodHead, a.path()); code != http.StatusOK {
			t.Fatalf("HEAD: %d", code)
		}
		got := seen()
		want := []formats.Path{{Path: a.path()}}
		if len(got) != 1 || got[0].Name != "libfoo" || got[0].Version != "1.0-1.el10" || !reflect.DeepEqual(got[0].Files, want) {
			t.Fatalf("probes %+v, want one of libfoo 1.0-1.el10 with %v", got, want)
		}
	})
	t.Run("a GET, the metadata and a package the upstream does not have are none", func(t *testing.T) {
		for _, c := range []struct {
			method, path string
			code         int
		}{
			{http.MethodGet, a.path(), http.StatusOK},
			{http.MethodHead, remoteRoot + "/repodata/" + RepoMD, http.StatusOK},
			{http.MethodHead, remoteRoot + "/Packages/" + fileName("libfoo", "2.0", "1.el10", "x86_64"), http.StatusNotFound},
		} {
			if code := call(c.method, c.path); code != c.code {
				t.Errorf("%s %s: %d, want %d", c.method, c.path, code, c.code)
			}
			if got := seen(); len(got) != 0 {
				t.Errorf("%s %s told %d probes, want none", c.method, c.path, len(got))
			}
		}
	})
}
