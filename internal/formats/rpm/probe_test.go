package rpm

import (
	"context"
	"net/http"
	"reflect"
	"testing"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/formattest"
	"github.com/guided-traffic/quader/internal/qname"
	"github.com/guided-traffic/quader/internal/repository"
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

// packageResolver serves every package file through a virtual repository and plans one remote member the caller may fill.
type packageResolver struct {
	proceedResolver
	member formats.RepoRef
}

func (packageResolver) Artifact(_ context.Context, _ *formats.Request, _ formats.Path, _ formats.PathInfo, w http.ResponseWriter) error {
	w.WriteHeader(http.StatusOK)
	return nil
}

func (r packageResolver) Plan(context.Context, *formats.Request, formats.Path, formats.PathInfo) (*formats.VirtualPlan, error) {
	return &formats.VirtualPlan{Admitted: true, Members: []formats.PlannedMember{{Member: r.member, Tier: formats.TierRemote, MayFill: true}}}, nil
}

// TestR_REPO_065_WhatAProbeOfRPMIsThroughAVirtualRepository: a HEAD of a package file by its own path is told to the host with the
// request addressed to the virtual repository, which finds the member that serves it; a HEAD by the member path of the merged primary
// (R-RPM-019) is the probe of that member, told with the member's request. A GET of either is none. Milliseconds; one package of a few
// hundred bytes.
func TestR_REPO_065_WhatAProbeOfRPMIsThroughAVirtualRepository(t *testing.T) {
	a := newRemotePkg("libfoo", "1.0", "1.el10", "x86_64")
	member := repository.Repository{ID: "2", Name: qname.Repo{Project: "it", Key: "rpm-remote"}, Class: repository.Remote, Format: string(ID), Lifecycle: repository.Active}
	m := &formattest.MemRemote{Artifacts: map[string][]byte{a.path(): a.body}}
	f := New()
	res := packageResolver{member: formats.RepoRef{ID: 2, Name: member.Name, Class: formats.Remote, Format: ID}}
	o := hostOptions()
	o.Class, o.RepoKey, o.Resolver, o.Remote = formats.Virtual, "all", res, m
	h := formattest.NewHost(f, o)
	*h.Repo() = repository.Assemble(*h.Repo(), []repository.Repository{member}, nil, 60)
	info := f.Classify(formats.Path{Path: a.path()})
	want := formats.Probe{Name: info.Package, Version: info.Version, Files: []formats.Path{{Path: a.path()}}}
	viaMember := remoteRoot + "/members/" + formats.MemberTag(2) + "/" + a.href
	for _, tc := range []struct {
		method, path, on string
	}{
		{http.MethodGet, a.path(), ""},
		{http.MethodHead, a.path(), "all"},
		{http.MethodGet, viaMember, ""},
		{http.MethodHead, viaMember, "rpm-remote"},
	} {
		m.Probes, m.ProbedOn = nil, nil
		resp, err := h.Serve(context.Background(), tc.method, tc.path, nil, false)
		if err != nil {
			t.Fatal(err)
		}
		got, on := m.ProbesSeen(), m.ProbedOnSeen()
		switch {
		case resp.Code != http.StatusOK:
			t.Errorf("%s %s: %d %s", tc.method, tc.path, resp.Code, resp.Body.String())
		case tc.on == "" && len(got) != 0:
			t.Errorf("%s %s is no probe and told the host of %+v", tc.method, tc.path, got)
		case tc.on != "" && (len(got) != 1 || !reflect.DeepEqual(got[0], want) || on[0].Name.Key != tc.on):
			t.Errorf("%s %s: probes %+v on %+v, want %+v on %s", tc.method, tc.path, got, on, want, tc.on)
		}
	}
}
