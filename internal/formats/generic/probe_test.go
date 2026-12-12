package generic

import (
	"net/http"
	"testing"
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
