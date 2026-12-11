package terraform

import (
	"context"
	"net/http"
	"reflect"
	"testing"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/formattest"
)

// TestR_REPO_065_WhatAProbeOfTheMirrorIs: a HEAD of a mirrored provider's zip names one platform of one version without fetching it and
// tells the host of a probe whose content is that zip; index.json, the version document and a GET of the zip do not (R-TF-016). The
// version document names every platform of the version and is read before every install, so a probe there would start a background
// download of every platform.
func TestR_REPO_065_WhatAProbeOfTheMirrorIs(t *testing.T) {
	m := upstream()
	o := hostOptions()
	o.Class, o.RemoteURL, o.Remote = formats.Remote, upstreamOrigin+"/", m
	h := formattest.NewHost(Format{}, o)
	zip := upstreamProviderAddr.Release(upstreamKept).ZipName("linux", "amd64")
	probe := &formats.Probe{Name: upstreamPkg, Version: upstreamKept, Files: []formats.Path{{Path: MirrorFilePath(upstreamPkg, upstreamKept, zip)}}}
	for _, tc := range []struct {
		method, path string
		want         *formats.Probe
	}{
		{http.MethodGet, upstreamMirror + "index.json", nil},
		{http.MethodGet, upstreamMirror + upstreamKept + ".json", nil},
		{http.MethodHead, upstreamMirror + upstreamKept + ".json", nil},
		{http.MethodGet, upstreamMirror + upstreamKept + "/" + zip, nil},
		{http.MethodHead, upstreamMirror + upstreamKept + "/" + zip, probe},
	} {
		m.Probes = nil
		resp, err := h.Serve(context.Background(), tc.method, tc.path, nil, false)
		if err != nil {
			t.Fatal(err)
		}
		got := m.ProbesSeen()
		switch {
		case tc.want == nil && len(got) != 0:
			t.Errorf("%s %s (%d) is no probe and told the host of %+v", tc.method, tc.path, resp.Code, got)
		case tc.want != nil && (resp.Code != http.StatusOK || len(got) != 1 || !reflect.DeepEqual(got[0], *tc.want)):
			t.Errorf("%s %s: %d %s, probes %+v, want %+v", tc.method, tc.path, resp.Code, resp.Body.String(), got, *tc.want)
		}
	}
}

// artifactResolver serves every artifact of a virtual repository with 200, as the engine does for a member that holds it.
type artifactResolver struct{ noShadow }

func (artifactResolver) Artifact(_ context.Context, _ *formats.Request, _ formats.Path, _ formats.PathInfo, w http.ResponseWriter) error {
	w.WriteHeader(http.StatusOK)
	return nil
}

// TestR_REPO_065_WhatAProbeOfTheMirrorIsThroughAVirtualRepository: a HEAD of a mirrored provider's zip through a virtual repository is a
// probe told with the request addressed to the virtual repository, which the core resolves to the member that serves the zip
// (R-TF-020); a GET of the zip is none. Milliseconds, no data.
func TestR_REPO_065_WhatAProbeOfTheMirrorIsThroughAVirtualRepository(t *testing.T) {
	m := &formattest.MemRemote{}
	h := formattest.NewHost(Format{}, formattest.HostOptions{Class: formats.Virtual, RepoKey: "tf-all", Data: newMem(), Resolver: artifactResolver{}, Remote: m})
	zip := upstreamProviderAddr.Release(upstreamKept).ZipName("linux", "amd64")
	probe := &formats.Probe{Name: upstreamPkg, Version: upstreamKept, Files: []formats.Path{{Path: MirrorFilePath(upstreamPkg, upstreamKept, zip)}}}
	for _, tc := range []struct {
		method string
		want   *formats.Probe
	}{{http.MethodGet, nil}, {http.MethodHead, probe}} {
		m.Probes, m.ProbedOn = nil, nil
		resp, err := h.Serve(context.Background(), tc.method, upstreamMirror+upstreamKept+"/"+zip, nil, false)
		if err != nil {
			t.Fatal(err)
		}
		got, on := m.ProbesSeen(), m.ProbedOnSeen()
		switch {
		case tc.want == nil && len(got) != 0:
			t.Errorf("%s is no probe and told the host of %+v", tc.method, got)
		case tc.want != nil && (resp.Code != http.StatusOK || len(got) != 1 || !reflect.DeepEqual(got[0], *tc.want)):
			t.Errorf("%s: %d %s, probes %+v, want %+v", tc.method, resp.Code, resp.Body.String(), got, *tc.want)
		case tc.want != nil && (on[0].Name.Key != "tf-all" || on[0].Class != formats.Virtual):
			t.Errorf("%s was told on %+v, want the virtual repository", tc.method, on[0])
		}
	}
}
