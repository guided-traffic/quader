package apk

import (
	"context"
	"net/http"
	"reflect"
	"testing"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/formattest"
)

// TestR_REPO_065_WhatAProbeOfApkIs: a HEAD of a package file the remote's index lists tells the host of a probe of its version with
// the file; a GET of the file, the index, a HEAD of the index and a HEAD of a file the upstream does not have do not (R-APK-015,
// R-APK-017). Milliseconds; one package of about 600 bytes.
func TestR_REPO_065_WhatAProbeOfApkIs(t *testing.T) {
	pkg := newRemotePkg("libfoo", "1.0-r0", "x86_64")
	file := remoteDir + "/" + FileName("libfoo", "1.0-r0")
	index := remoteDir + "/" + IndexV2
	up := &formattest.MemRemote{
		Docs:      map[string][]byte{index: indexV2("x86_64", upstreamKey(), pkg)},
		Artifacts: map[string][]byte{file: pkg.body},
	}
	o := remoteHost()
	o.Class, o.RemoteURL, o.Remote = formats.Remote, "https://apk.upstream.test/", up
	h := formattest.NewHost(New(), o)
	if err := listed(h, remoteDir, pkg); err != nil {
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

	t.Run("a HEAD of a package file names its version", func(t *testing.T) {
		if code := serve(http.MethodHead, file); code != http.StatusOK {
			t.Fatalf("HEAD: %d", code)
		}
		got := seen()
		want := []formats.Path{{Path: file}}
		if len(got) != 1 || got[0].Name != "libfoo" || got[0].Version != "1.0-r0" || !reflect.DeepEqual(got[0].Files, want) {
			t.Fatalf("probes %+v, want one of libfoo 1.0-r0 with %v", got, want)
		}
	})
	t.Run("a GET, the index and a file the upstream does not have are none", func(t *testing.T) {
		for _, c := range []struct {
			method, path string
			code         int
		}{
			{http.MethodGet, file, http.StatusOK},
			{http.MethodGet, index, http.StatusOK},
			{http.MethodHead, index, http.StatusOK},
			{http.MethodHead, remoteDir + "/" + FileName("libfoo", "2.0-r0"), http.StatusNotFound},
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
