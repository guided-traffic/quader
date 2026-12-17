package cargo

import (
	"context"
	"net/http"
	"reflect"
	"testing"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/cargo/names"
	"github.com/guided-traffic/quader/internal/formats/formattest"
)

// TestR_REPO_065_WhatAProbeOfCargoIs: a HEAD of a .crate tells the host of a probe of its version with the .crate; a GET of the .crate,
// the index file and a HEAD of the index file do not (R-CARGO-018). In-memory host, crates of a few hundred bytes.
func TestR_REPO_065_WhatAProbeOfCargoIs(t *testing.T) {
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
	crate := names.CratePath(kitCrate, kitKept)
	if code := serve(http.MethodHead, crate); code != http.StatusOK {
		t.Fatalf("HEAD: %d", code)
	}
	got := seen()
	if want := []formats.Path{{Path: crate}}; len(got) != 1 || got[0].Name != names.Canonical(kitCrate) || got[0].Version != kitKept ||
		!reflect.DeepEqual(got[0].Files, want) {
		t.Fatalf("probes %+v, want one of %s %s with %v", got, kitCrate, kitKept, want)
	}
	for _, c := range []struct{ method, path string }{
		{http.MethodGet, crate}, {http.MethodGet, names.IndexPath(kitCrate)}, {http.MethodHead, names.IndexPath(kitCrate)},
	} {
		if code := serve(c.method, c.path); code != http.StatusOK {
			t.Errorf("%s %s: %d", c.method, c.path, code)
		}
		if got := seen(); len(got) != 0 {
			t.Errorf("%s %s told %d probes, want none", c.method, c.path, len(got))
		}
	}
}

// artifactResolver answers every .crate through a virtual repository as the member that serves it would.
type artifactResolver struct{ proceedResolver }

func (artifactResolver) Artifact(_ context.Context, _ *formats.Request, _ formats.Path, _ formats.PathInfo, w http.ResponseWriter) error {
	w.WriteHeader(http.StatusOK)
	return nil
}

// TestR_REPO_065_WhatAProbeOfCargoIsThroughAVirtualRepository: a HEAD of a .crate through a virtual repository is a probe told with the
// request addressed to the virtual repository, which the core resolves to the member that serves the .crate (R-CARGO-019); a GET of the
// .crate is none. In-memory host, no data.
func TestR_REPO_065_WhatAProbeOfCargoIsThroughAVirtualRepository(t *testing.T) {
	m := &formattest.MemRemote{}
	o := hostOptions()
	o.Class, o.RepoKey, o.Resolver, o.Remote = formats.Virtual, "cargo-all", artifactResolver{}, m
	h := formattest.NewHost(New(), o)
	crate := names.CratePath("Acme_Core", "1.0.0")
	probe := &formats.Probe{Name: "acme_core", Version: "1.0.0", Files: []formats.Path{{Path: crate}}}
	for _, tc := range []struct {
		method string
		want   *formats.Probe
	}{{http.MethodGet, nil}, {http.MethodHead, probe}} {
		m.Probes, m.ProbedOn = nil, nil
		resp, err := h.Serve(context.Background(), tc.method, crate, nil, false)
		if err != nil {
			t.Fatal(err)
		}
		got, on := m.ProbesSeen(), m.ProbedOnSeen()
		switch {
		case tc.want == nil && len(got) != 0:
			t.Errorf("%s is no probe and told the host of %+v", tc.method, got)
		case tc.want != nil && (resp.Code != http.StatusOK || len(got) != 1 || !reflect.DeepEqual(got[0], *tc.want)):
			t.Errorf("%s: %d %s, probes %+v, want %+v", tc.method, resp.Code, resp.Body.String(), got, *tc.want)
		case tc.want != nil && (on[0].Name.Key != "cargo-all" || on[0].Class != formats.Virtual):
			t.Errorf("%s was told on %+v, want the virtual repository", tc.method, on[0])
		}
	}
}
