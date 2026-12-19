package composer

import (
	"context"
	"net/http"
	"reflect"
	"testing"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/formattest"
	"github.com/guided-traffic/quader/internal/repository"
)

// TestR_REPO_065_WhatAProbeOfComposerIs: a HEAD of a remote's archive tells the host of a probe of its version, in the canon the catalogue
// queues by (1.2.0), with the archive; a GET of the archive, a document and a HEAD of a document do not (R-COMPOSER-018). In-memory host, archives of a few hundred
// bytes.
func TestR_REPO_065_WhatAProbeOfComposerIs(t *testing.T) {
	up := kitRemote(kitKept, kitRefused)
	h := remoteHost(up)
	if err := storedDocuments(up)(h); err != nil {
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
	archive := kitDist(kitKept)
	if code := serve(http.MethodHead, archive); code != http.StatusOK {
		t.Fatalf("HEAD: %d", code)
	}
	got := seen()
	if want := []formats.Path{{Path: archive}}; len(got) != 1 || got[0].Name != kitPackage || got[0].Version != "1.2.0" ||
		!reflect.DeepEqual(got[0].Files, want) {
		t.Fatalf("probes %+v, want one of %s 1.2.0 with %v", got, kitPackage, want)
	}
	doc := documentPath(kitPackage, false)
	for _, c := range []struct{ method, path string }{{http.MethodGet, archive}, {http.MethodGet, doc}, {http.MethodHead, doc}} {
		if code := serve(c.method, c.path); code != http.StatusOK {
			t.Errorf("%s %s: %d", c.method, c.path, code)
		}
		if got := seen(); len(got) != 0 {
			t.Errorf("%s %s told %d probes, want none", c.method, c.path, len(got))
		}
	}
}

// distResolver serves every archive the core resolves through a virtual repository, as a member that has it would.
type distResolver struct{ partsResolver }

func (distResolver) Artifact(_ context.Context, _ *formats.Request, _ formats.Path, _ formats.PathInfo, w http.ResponseWriter) error {
	w.WriteHeader(http.StatusOK)
	return nil
}

// TestR_REPO_065_WhatAProbeOfComposerIsThroughAVirtualRepository: a HEAD of a remote member's archive through a virtual repository is a
// probe of the version its document names, told with the request addressed to the virtual repository, which the core resolves to the
// member that serves the archive (R-COMPOSER-019); a GET of the archive is none. In-memory host, documents of a few kilobytes.
func TestR_REPO_065_WhatAProbeOfComposerIsThroughAVirtualRepository(t *testing.T) {
	m := &formattest.MemRemote{}
	parts := []formats.MemberDocument{
		{Member: vLocal, Tier: formats.TierLocal, Position: 0, Doc: localPart("local", "1.0.0")},
		{Member: vRemote, Tier: formats.TierRemote, Position: 1, Doc: upstreamDoc("", "1.0.0", "2.0.0")},
	}
	o := hostOptions()
	o.Class, o.RepoKey, o.Remote = formats.Virtual, "composer-all", m
	o.Resolver = distResolver{partsResolver{parts: map[string][]formats.MemberDocument{documentPath(kitPackage, false): parts}}}
	o.Members = []repository.Repository{vrepo(vLocal), vrepo(vRemote)}
	h := formattest.NewHost(New(), o)
	archive := kitDist("2.0.0")
	probe := &formats.Probe{Name: kitPackage, Version: "2.0.0", Files: []formats.Path{{Path: archive}}}
	for _, tc := range []struct {
		method string
		want   *formats.Probe
	}{{http.MethodGet, nil}, {http.MethodHead, probe}} {
		m.Probes, m.ProbedOn = nil, nil
		resp, err := h.Serve(context.Background(), tc.method, archive, nil, false)
		if err != nil {
			t.Fatal(err)
		}
		got, on := m.ProbesSeen(), m.ProbedOnSeen()
		switch {
		case tc.want == nil && len(got) != 0:
			t.Errorf("%s is no probe and told the host of %+v", tc.method, got)
		case tc.want != nil && (resp.Code != http.StatusOK || len(got) != 1 || !reflect.DeepEqual(got[0], *tc.want)):
			t.Errorf("%s: %d %s, probes %+v, want %+v", tc.method, resp.Code, resp.Body.String(), got, *tc.want)
		case tc.want != nil && (on[0].Name.Key != "composer-all" || on[0].Class != formats.Virtual):
			t.Errorf("%s was told on %+v, want the virtual repository", tc.method, on[0])
		}
	}
}
