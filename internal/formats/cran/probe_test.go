package cran

import (
	"context"
	"net/http"
	"reflect"
	"testing"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/formattest"
)

// remoteHost is a Host of a remote repository over the fake upstream up.
func remoteHost(up *formattest.MemRemote) *formattest.Host {
	o := hostOptions()
	o.Class, o.RemoteURL, o.Remote = formats.Remote, kitUpstream, up
	return formattest.NewHost(New(), o)
}

// TestR_REPO_065_WhatAProbeOfCRANIs: a HEAD of a source package tells the host of a probe of that file alone; a GET of it, a HEAD of an
// index and a HEAD of a file the upstream does not have do not (R-CRAN-019). Milliseconds; files of a few hundred bytes.
func TestR_REPO_065_WhatAProbeOfCRANIs(t *testing.T) {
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

	if code := serve(http.MethodHead, kitFile(kitKept)); code != http.StatusOK {
		t.Fatalf("HEAD: %d", code)
	}
	got := seen()
	want := []formats.Path{{Path: kitFile(kitKept)}}
	if len(got) != 1 || got[0].Name != kitPackage || got[0].Version != kitKept || !reflect.DeepEqual(got[0].Files, want) {
		t.Fatalf("probes %+v, want one of %s %s with %v", got, kitPackage, kitKept, want)
	}
	for _, c := range []struct {
		method, path string
		code         int
	}{
		{http.MethodGet, kitFile(kitKept), http.StatusOK},
		{http.MethodHead, dirSources + "/" + FilePackagesGz, http.StatusOK},
		{http.MethodHead, kitFile("3.0"), http.StatusNotFound},
	} {
		if code := serve(c.method, c.path); code != c.code {
			t.Errorf("%s %s: %d, want %d", c.method, c.path, code, c.code)
		}
		if got := seen(); len(got) != 0 {
			t.Errorf("%s %s told %d probes, want none", c.method, c.path, len(got))
		}
	}
}
