package generic

import (
	"context"
	"net/http"
	"slices"
	"testing"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/formattest"
)

// TestR_REPO_065_WhatAProbeOfGenericIs: a HEAD of a file hands the host the probe of that file alone, named by its path, with no version
// (R-GENERIC-023, Q-GENERIC-26); a HEAD of a path that moves asks the name first and hands over the probe of its target, the file a
// download would store; a GET hands over none, and a HEAD the upstream answers 404 none either. Unit tier, the kit's in-memory host,
// bytes of a dozen.
func TestR_REPO_065_WhatAProbeOfGenericIs(t *testing.T) {
	up := newMoving()
	if resp, _ := serveOn(t, up, http.MethodHead, "v1/x"); resp.Code != http.StatusOK {
		t.Fatalf("HEAD v1/x = %d %s", resp.Code, resp.Body.String())
	}
	if p := up.ProbesSeen(); len(p) != 1 || p[0].Name != "v1/x" || p[0].Version != "" || len(p[0].Files) != 1 || p[0].Files[0].Path != "v1/x" {
		t.Fatalf("HEAD v1/x handed over %+v, want the probe of v1/x alone", p)
	}

	up = newMoving()
	if resp, _ := serveOn(t, up, http.MethodHead, "latest/x"); resp.Code != http.StatusOK {
		t.Fatalf("HEAD latest/x = %d %s", resp.Code, resp.Body.String())
	}
	if p := up.ProbesSeen(); len(p) != 1 || p[0].Name != "v1/x" || len(p[0].Files) != 1 || p[0].Files[0].Path != "v1/x" {
		t.Fatalf("HEAD latest/x handed over %+v, want the probe of v1/x alone", p)
	}
	if asked := up.Asked(); len(asked) == 0 || asked[0] != "metadata latest/x" {
		t.Fatalf("HEAD latest/x asked %v first, want the name", asked)
	}

	up = newMoving()
	if resp, _ := serveOn(t, up, http.MethodGet, "v1/x"); resp.Code != http.StatusOK || len(up.ProbesSeen()) != 0 {
		t.Fatalf("GET v1/x = %d and handed over %+v, want none", resp.Code, up.ProbesSeen())
	}
	up = newMoving()
	if resp, _ := serveOn(t, up, http.MethodHead, "v1/nope"); resp.Code != http.StatusNotFound || len(up.ProbesSeen()) != 0 {
		t.Fatalf("HEAD v1/nope = %d and handed over %+v, want 404 and none", resp.Code, up.ProbesSeen())
	}
}

// virtualTiers stands in for the platform's tiers of a generic virtual repository: Artifact serves the file from a member, as tier (a)
// or (b) does; told is what it was asked for.
type virtualTiers struct {
	formats.Resolver
	told []string
}

func (v *virtualTiers) Artifact(_ context.Context, _ *formats.Request, p formats.Path, _ formats.PathInfo, w http.ResponseWriter) error {
	v.told = append(v.told, p.Path)
	w.WriteHeader(http.StatusOK)
	return nil
}

// TestR_REPO_065_WhatAProbeOfGenericIsThroughAVirtualRepository: through a virtual repository a HEAD of a file tells the host no probe
// of the virtual repository: a stored file starts no download, and a file tier (c) fills is answered by the generic remote member's own
// route with a request made for the member (Q-GENERIC-46), which tells the probe on the member, a moving name's target included. The
// member's half is the route of the class remote asked as the tiers ask it; the tiers' hand-over is formathost's unit test
// (TestR_GENERIC_027_ARemoteMemberOfAFilesFormatIsFilledByItsRoute). Unit tier, the kit's in-memory hosts, bytes of a dozen.
func TestR_REPO_065_WhatAProbeOfGenericIsThroughAVirtualRepository(t *testing.T) {
	up := newMoving()
	tiers := &virtualTiers{}
	v := formattest.NewHost(Format{}, formattest.HostOptions{Class: formats.Virtual, RepoKey: "generic-all", Resolver: tiers, Remote: up})
	for _, method := range []string{http.MethodHead, http.MethodGet} {
		resp, err := v.Serve(context.Background(), method, "v1/x", nil, false)
		if err != nil {
			t.Fatal(err)
		}
		if resp.Code != http.StatusOK || len(up.ProbesSeen()) != 0 {
			t.Fatalf("%s v1/x through the virtual repository = %d and told %+v, want 200 and no probe", method, resp.Code, up.ProbesSeen())
		}
	}
	if !slices.Equal(tiers.told, []string{"v1/x", "v1/x"}) {
		t.Fatalf("the tiers were asked for %v", tiers.told)
	}

	member := formattest.NewHost(Format{}, formattest.HostOptions{Class: formats.Remote, RepoKey: "generic-remote", RemoteURL: releases, Remote: up})
	if resp, err := member.Serve(context.Background(), http.MethodHead, "latest/x", nil, false); err != nil || resp.Code != http.StatusOK {
		t.Fatalf("the member's HEAD latest/x = %v %v", resp, err)
	}
	p, on := up.ProbesSeen(), up.ProbedOnSeen()
	if len(p) != 1 || p[0].Name != "v1/x" || len(on) != 1 || on[0].Name.Key != "generic-remote" || on[0].Class != formats.Remote {
		t.Fatalf("the member's HEAD told %+v on %+v, want the probe of v1/x on generic-remote", p, on)
	}
}
