package helm

import (
	"context"
	"net/http"
	"reflect"
	"strconv"
	"testing"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/formattest"
	"github.com/guided-traffic/quader/internal/formats/helm/rows"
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

// TestR_REPO_065_WhatAProbeOfHelmIsThroughAVirtualRepository: a HEAD of a chart archive through a virtual repository is the probe of the
// member whose entry the index takes for the version (Q-REPO-367, R-HELM-017): a version only the remote lists tells the host of a probe
// on the remote member with the archive; one the local member holds is served from it and tells nothing, as a GET does. In-memory host,
// archives of a few hundred bytes.
func TestR_REPO_065_WhatAProbeOfHelmIsThroughAVirtualRepository(t *testing.T) {
	local := chartOf("tiny", "1.0.0", "local")
	mem := &formattest.MemRemote{Docs: map[string][]byte{}, Artifacts: map[string][]byte{ArchivePath("tiny", "1.1.0"): chartOf("tiny", "1.1.0", "remote")}}
	st := &vstore{
		stored: map[int64][]rows.IndexRow{vLocal.ID: {vrowOf("tiny", "1.0.0", "local")}},
		listed: map[int64][]rows.IndexRow{vRemote.ID: {vrowOf("tiny", "1.0.0", "remote"), vrowOf("tiny", "1.1.0", "remote")}},
	}
	h := virtualHost(st, &vresolver{}, nil, mem)
	h.PutItem(ArchivePath("tiny", "1.0.0"), mediaArchive, local)
	ctx := context.Background()
	serve := func(method, p string) *formattest.Response {
		t.Helper()
		r, err := h.Serve(ctx, method, p, nil, false)
		if err != nil || r.Code != http.StatusOK {
			t.Fatalf("%s %s: %v %v", method, p, r, err)
		}
		return r
	}

	r := serve(http.MethodHead, ArchivePath("tiny", "1.1.0"))
	if got := r.Header().Get(resolvedFromHeader); got != vRemote.Name.String() {
		t.Errorf("%s is %q, want the remote member", resolvedFromHeader, got)
	}
	got := mem.ProbesSeen()
	want := []formats.Path{{Path: ArchivePath("tiny", "1.1.0")}}
	if len(got) != 1 || got[0].Name != "tiny" || got[0].Version != "1.1.0" || !reflect.DeepEqual(got[0].Files, want) {
		t.Fatalf("probes %+v, want one of tiny 1.1.0 with its archive", got)
	}
	if on := mem.ProbedOnSeen(); len(on) != 1 || on[0].Name != vRemote.Name {
		t.Errorf("the probe was told on %+v, want the remote member that serves the version", on)
	}
	serve(http.MethodGet, ArchivePath("tiny", "1.1.0"))
	r = serve(http.MethodHead, ArchivePath("tiny", "1.0.0"))
	if r.Header().Get(resolvedFromHeader) != vLocal.Name.String() || r.Header().Get("Content-Length") != strconv.Itoa(len(local)) {
		t.Errorf("tiny 1.0.0 came from %q with %s bytes, want the local member's archive of %d", r.Header().Get(resolvedFromHeader),
			r.Header().Get("Content-Length"), len(local))
	}
	if n := len(mem.ProbesSeen()); n != 1 {
		t.Errorf("a GET or a version of the local member told a probe: %d probes, want 1", n)
	}
}
