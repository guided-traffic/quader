package vsx

import (
	"context"
	"net/http"
	"reflect"
	"testing"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/formattest"
)

// TestR_REPO_065_WhatAProbeOfVSXIs: a HEAD of a remote's .vsix tells the host of a probe of its version with that .vsix, universal or of
// one platform; a GET of the .vsix and a HEAD of its .sha256 do not (R-VSX-018). In-memory host, .vsix files of under a kilobyte.
func TestR_REPO_065_WhatAProbeOfVSXIs(t *testing.T) {
	up := kitRemote(kitKept, kitRefused)
	o := remoteOptions()
	o.Remote = up
	h := formattest.NewHost(New(), o)
	if err := storedUpstream(up)(h); err != nil {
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
	for _, s := range []string{"", "linux-x64"} {
		spec := kitSpec(kitKept, s)
		if code := serve(http.MethodHead, spec.VSIXPath()); code != http.StatusOK {
			t.Fatalf("HEAD %s: %d", spec.VSIXPath(), code)
		}
		got := seen()
		want := formats.Probe{Name: "kit.core", Version: kitKept, Files: []formats.Path{{Path: spec.VSIXPath()}}}
		if len(got) != 1 || !reflect.DeepEqual(got[0], want) {
			t.Fatalf("HEAD %s told %+v, want %+v", spec.VSIXPath(), got, want)
		}
	}
	universal := kitSpec(kitKept, "")
	for _, c := range []struct{ method, path string }{
		{http.MethodGet, universal.VSIXPath()}, {http.MethodHead, universal.Dir() + universal.FileName(".sha256")},
	} {
		if code := serve(c.method, c.path); code != http.StatusOK {
			t.Errorf("%s %s: %d", c.method, c.path, code)
		}
		if got := seen(); len(got) != 0 {
			t.Errorf("%s %s told %d probes, want none", c.method, c.path, len(got))
		}
	}
}

// vsixResolver is the resolver of a virtual repository whose member serves every .vsix asked.
type vsixResolver struct{ proceedResolver }

func (vsixResolver) Artifact(_ context.Context, _ *formats.Request, _ formats.Path, _ formats.PathInfo, w http.ResponseWriter) error {
	w.WriteHeader(http.StatusOK)
	return nil
}

// TestR_REPO_065_WhatAProbeOfVSXIsThroughAVirtualRepository: a HEAD of a .vsix through a virtual repository is a probe told with the
// request addressed to the virtual repository, which the core resolves to the member that serves it (R-VSX-031); a GET is none. In-memory
// host, no data.
func TestR_REPO_065_WhatAProbeOfVSXIsThroughAVirtualRepository(t *testing.T) {
	up := &formattest.MemRemote{}
	h := formattest.NewHost(New(), formattest.HostOptions{Data: newTwin(), Class: formats.Virtual, RepoKey: "vsx-all", Resolver: vsixResolver{}, Remote: up})
	path := kitSpec(kitKept, "").VSIXPath()
	for _, method := range []string{http.MethodGet, http.MethodHead} {
		if r, err := h.Serve(context.Background(), method, path, nil, false); err != nil || r.Code != http.StatusOK {
			t.Fatalf("%s: %v %v", method, err, r)
		}
	}
	want := formats.Probe{Name: "kit.core", Version: kitKept, Files: []formats.Path{{Path: path}}}
	if got := up.ProbesSeen(); len(got) != 1 || !reflect.DeepEqual(got[0], want) {
		t.Fatalf("told %+v, want %+v", got, want)
	}
	if on := up.ProbedOnSeen(); on[0].Name.Key != "vsx-all" || on[0].Class != formats.Virtual {
		t.Errorf("the probe was told on %+v, want the virtual repository", on[0])
	}
}
