package pub

import (
	"context"
	"net/http"
	"reflect"
	"testing"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/formattest"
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

// artifactResolver answers every archive through a virtual repository as the member that serves it would.
type artifactResolver struct{ proceedResolver }

func (artifactResolver) Artifact(_ context.Context, _ *formats.Request, _ formats.Path, _ formats.PathInfo, w http.ResponseWriter) error {
	w.WriteHeader(http.StatusOK)
	return nil
}

// TestR_REPO_065_WhatAProbeOfPubIsThroughAVirtualRepository: a HEAD of an archive through a virtual repository is a probe told with the
// request addressed to the virtual repository, which the core resolves to the member that serves the archive (R-PUB-018); a GET of the
// archive is none. In-memory host, no data.
func TestR_REPO_065_WhatAProbeOfPubIsThroughAVirtualRepository(t *testing.T) {
	m := &formattest.MemRemote{}
	o := hostOptions()
	o.Class, o.RepoKey, o.Resolver, o.Remote = formats.Virtual, "pub-all", artifactResolver{}, m
	h := formattest.NewHost(New(), o)
	archive := archivePath(kitPackage, kitKept)
	for _, method := range []string{http.MethodGet, http.MethodHead} {
		m.Probes, m.ProbedOn = nil, nil
		resp, err := h.Serve(context.Background(), method, archive, nil, false)
		if err != nil || resp.Code != http.StatusOK || resp.Header().Get("Cache-Control") != archiveCacheControl {
			t.Fatalf("%s: %v %d %v", method, err, resp.Code, resp.Header())
		}
		got, on := m.ProbesSeen(), m.ProbedOnSeen()
		if method == http.MethodGet {
			if len(got) != 0 {
				t.Errorf("GET is no probe and told the host of %+v", got)
			}
			continue
		}
		want := formats.Probe{Name: kitPackage, Version: kitKept, Files: []formats.Path{{Path: archive}}}
		if len(got) != 1 || !reflect.DeepEqual(got[0], want) || on[0].Name.Key != "pub-all" || on[0].Class != formats.Virtual {
			t.Errorf("HEAD told %+v on %+v, want %+v on the virtual repository", got, on, want)
		}
	}
}
