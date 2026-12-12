package pypi

import (
	"context"
	"net/http"
	"reflect"
	"testing"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/formattest"
	"github.com/guided-traffic/quader/internal/formats/pypi/index"
	"github.com/guided-traffic/quader/internal/repository"
)

// TestR_REPO_065_WhatAProbeOfPyPIIs: a HEAD of a distribution file tells the host of a probe of its version with every file of the
// version the project's page lists and the wheel's announced core metadata (R-PYPI-016); a GET of a file, a HEAD of a wheel's core metadata, a project's page and a file the page does not list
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
		want := []formats.Path{
			{Path: FilePath("six", "six-1.17.tar.gz")},
			{Path: FilePath("six", "six-1.17-py3-none-any.whl")},
			{Path: MetadataPath("six", "six-1.17-py3-none-any.whl")},
		}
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

// TestR_REPO_065_WhatAProbeOfPyPIIsThroughAVirtualRepository: a HEAD of a distribution file through a virtual repository tells the host
// of a probe on the virtual repository, which finds the serving member (Q-REPO-367), with the files of the version the merged page takes
// from the probed file's member and a wheel's announced core metadata, not those another member gives the page; a GET is none
// (R-PYPI-014, Q-PYPI-15, R-PYPI-016). In-memory host, pages of a few hundred bytes.
func TestR_REPO_065_WhatAProbeOfPyPIIsThroughAVirtualRepository(t *testing.T) {
	mem := &formattest.MemRemote{}
	remote := entries("six-1.17.0.tar.gz", "six-1.17.0-py3-none-any.whl", "six-1.17.0-py2-none-any.whl", "six-1.16.0-py3-none-any.whl")
	remote[2].CoreMetadata = digestOf("the py2 wheel's core metadata")
	res := virtualResolver{docs: map[string][]formats.MemberDocument{"simple/six": {
		{Member: vLocal, Tier: formats.TierLocal, Position: 0, Doc: localDoc(localEntry("six", "six-1.17.0.tar.gz", "1.17.0"))},
		{Member: vRemote, Tier: formats.TierRemote, Position: 1, Doc: upstream(index.JSON, "six", "remote", remote...)},
	}}}
	h := formattest.NewHost(New(), formattest.HostOptions{Class: formats.Virtual, RepoKey: "py-all", Data: newTwin(), Resolver: res, Remote: mem})
	*h.Repo() = repository.Assemble(*h.Repo(), []repository.Repository{repoOf(vLocal), repoOf(vRemote)}, nil, 60)
	ctx := context.Background()

	resp, err := h.Serve(ctx, http.MethodHead, "packages/six/six-1.17.0-py3-none-any.whl", nil, false)
	if err != nil || resp.Code != http.StatusOK {
		t.Fatalf("HEAD: %v %v", resp, err)
	}
	got := mem.ProbesSeen()
	want := []formats.Path{
		{Path: FilePath("six", "six-1.17.0-py3-none-any.whl")},
		{Path: FilePath("six", "six-1.17.0-py2-none-any.whl")},
		{Path: MetadataPath("six", "six-1.17.0-py2-none-any.whl")},
	}
	if len(got) != 1 || got[0].Name != "six" || got[0].Version != "1.17" || !reflect.DeepEqual(got[0].Files, want) {
		t.Fatalf("probes %+v, want one of six 1.17 with the remote's two wheels, the core metadata of one, and not the local's sdist", got)
	}
	if on := mem.ProbedOnSeen(); len(on) != 1 || on[0].Name.Key != "py-all" {
		t.Errorf("the probe was told on %+v, want the virtual repository py-all", on)
	}
	if resp, err := h.Serve(ctx, http.MethodGet, "packages/six/six-1.17.0-py3-none-any.whl", nil, false); err != nil || resp.Code != http.StatusOK {
		t.Fatalf("GET: %v %v", resp, err)
	}
	if n := len(mem.ProbesSeen()); n != 1 {
		t.Errorf("a GET told a probe: %d probes, want 1", n)
	}
}
