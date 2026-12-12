package pypi

import (
	"context"
	"net/http"
	"reflect"
	"testing"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/formattest"
)

// TestR_REPO_065_WhatAProbeOfPyPIIs: a HEAD of a distribution file tells the host of a probe of its version with every file of the
// version the project's page lists; a GET of a file, a HEAD of a wheel's core metadata, a project's page and a file the page does not list
// do not (R-PYPI-014, Q-PYPI-15). Milliseconds; files of a few hundred bytes.
func TestR_REPO_065_WhatAProbeOfPyPIIs(t *testing.T) {
	mem := remoteUpstream("1.16", "1.17")
	h := formattest.NewHost(New(), formattest.HostOptions{Class: formats.Remote, Remote: mem, Data: newTwin(), RemoteURL: upstreamIndex})
	ctx := context.Background()
	serve := func(method, path string) int {
		t.Helper()
		resp, err := h.Serve(ctx, method, path, nil, false)
		if err != nil {
			t.Fatalf("%s %s: %v", method, path, err)
		}
		return resp.Code
	}
	seen := func() []formats.Probe { p := mem.ProbesSeen(); mem.Probes = nil; return p }

	t.Run("a HEAD of a file names its version's files", func(t *testing.T) {
		if code := serve(http.MethodHead, "packages/six/six-1.17.tar.gz"); code != http.StatusOK {
			t.Fatalf("HEAD: %d", code)
		}
		got := seen()
		want := []formats.Path{{Path: FilePath("six", "six-1.17.tar.gz")}, {Path: FilePath("six", "six-1.17-py3-none-any.whl")}}
		if len(got) != 1 || got[0].Name != "six" || got[0].Version != "1.17" || !reflect.DeepEqual(got[0].Files, want) {
			t.Fatalf("probes %+v, want one of six 1.17 with %v", got, want)
		}
	})
	t.Run("a GET, a page and a file the page does not list are none", func(t *testing.T) {
		for _, c := range []struct {
			method, path string
			code         int
		}{
			{http.MethodGet, "packages/six/six-1.17.tar.gz", http.StatusOK},
			{http.MethodGet, "simple/six/", http.StatusOK},
			{http.MethodHead, "simple/six/", http.StatusOK},
			{http.MethodHead, "packages/six/six-9.0.tar.gz", http.StatusNotFound},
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
