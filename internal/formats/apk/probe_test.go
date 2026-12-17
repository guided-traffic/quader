package apk

import (
	"context"
	"encoding/json"
	"net/http"
	"reflect"
	"testing"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/formattest"
	"github.com/guided-traffic/quader/internal/qname"
	"github.com/guided-traffic/quader/internal/repository"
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

// vresolver is the resolver of a virtual repository over the remote member alone, which the caller may fill.
type vresolver struct {
	formattest.Resolver
	member formats.RepoRef
}

func (r vresolver) Plan(context.Context, *formats.Request, formats.Path, formats.PathInfo) (*formats.VirtualPlan, error) {
	return &formats.VirtualPlan{Admitted: true, Members: []formats.PlannedMember{{Member: r.member, Tier: formats.TierRemote, MayFill: true}}}, nil
}

func (vresolver) KeepsAway(context.Context, *formats.Request, formats.RepoRef, string) (bool, error) {
	return false, nil
}

// TestR_REPO_065_WhatAProbeOfApkIsThroughAVirtualRepository: a HEAD of a package file through a virtual repository is the probe of the
// remote member whose entry the merged index kept, told on that member, with the file (Q-REPO-367, R-APK-019); a GET tells nothing.
// In-memory host, one package of about 600 bytes.
func TestR_REPO_065_WhatAProbeOfApkIsThroughAVirtualRepository(t *testing.T) {
	pkg := newRemotePkg("libfoo", "1.0-r0", "x86_64")
	file := remoteDir + "/" + FileName("libfoo", "1.0-r0")
	up := &formattest.MemRemote{
		Docs: map[string][]byte{
			remoteDir + "/" + IndexV2: indexV2("x86_64", upstreamKey(), pkg), remoteDir + "/" + IndexV3: indexV3(upstreamKey(), pkg),
		},
		Artifacts: map[string][]byte{file: pkg.body},
	}
	member := formats.RepoRef{ID: 12, Name: qname.Repo{Project: "it", Key: "apk-remote"}, Class: formats.Remote, Format: ID}
	config, err := json.Marshal(map[string]any{"apk": keyMember(upstreamKey())})
	if err != nil {
		t.Fatal(err)
	}
	o := hostOptions()
	o.Class, o.RepoKey, o.Remote, o.Resolver = formats.Virtual, "apk-all", up, vresolver{member: member}
	o.Members = []repository.Repository{{
		ID: "12", Name: member.Name, Class: member.Class, Format: string(ID), Lifecycle: repository.Active, Version: 1, Config: config,
	}}
	h := formattest.NewHost(New(), o)
	ctx := context.Background()
	for _, method := range []string{http.MethodHead, http.MethodGet} {
		r, err := h.Serve(ctx, method, file, nil, false)
		if err != nil || r.Code != http.StatusOK || r.Header().Get(resolvedFromHeader) != member.Name.String() {
			t.Fatalf("%s: %v %v from %q", method, r, err, r.Header().Get(resolvedFromHeader))
		}
	}
	got := up.ProbesSeen()
	if len(got) != 1 || got[0].Name != "libfoo" || got[0].Version != "1.0-r0" || !reflect.DeepEqual(got[0].Files, []formats.Path{{Path: file}}) {
		t.Fatalf("probes %+v, want one of libfoo 1.0-r0 with its file", got)
	}
	if on := up.ProbedOnSeen(); len(on) != 1 || on[0].Name != member.Name {
		t.Errorf("the probe was told on %+v, want the remote member", on)
	}
}
