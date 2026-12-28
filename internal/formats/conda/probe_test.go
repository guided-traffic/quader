package conda

import (
	"context"
	"maps"
	"net/http"
	"reflect"
	"testing"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/conda/condatest"
	"github.com/guided-traffic/quader/internal/formats/formattest"
	"github.com/guided-traffic/quader/internal/qname"
	"github.com/guided-traffic/quader/internal/repository"
)

// remoteHost is a Host of a remote repository over the fake upstream up.
func remoteHost(up *formattest.MemRemote) *formattest.Host {
	o := hostOptions()
	o.Class, o.RemoteURL, o.Remote = formats.Remote, kitUpstream, up
	return formattest.NewHost(New(), o)
}

// TestR_REPO_065_WhatAProbeOfCondaIs: a HEAD of a package file tells the host of a probe of that file alone; a GET of it, a HEAD of an
// index and a HEAD of a file the upstream does not have do not (R-CONDA-016). Milliseconds; files of a few hundred bytes.
func TestR_REPO_065_WhatAProbeOfCondaIs(t *testing.T) {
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

	if code := serve(http.MethodHead, kitFile(kitKept)); code != http.StatusOK {
		t.Fatalf("HEAD: %d", code)
	}
	got := seen()
	want := []formats.Path{{Path: kitFile(kitKept)}}
	if len(got) != 1 || got[0].Name != kitPackage || got[0].Version != kitKept || !reflect.DeepEqual(got[0].Files, want) {
		t.Fatalf("probes %+v, want one of %s %s with %v", got, kitPackage, kitKept, want)
	}
	for _, c := range []struct {
		method, path string
		code         int
	}{
		{http.MethodGet, kitFile(kitKept), http.StatusOK},
		{http.MethodHead, noarch + "/" + FileShardIndex, http.StatusOK},
		{http.MethodHead, kitFile("3.0"), http.StatusNotFound},
	} {
		if code := serve(c.method, c.path); code != c.code {
			t.Errorf("%s %s: %d, want %d", c.method, c.path, code, c.code)
		}
		if got := seen(); len(got) != 0 {
			t.Errorf("%s %s told %d probes, want none", c.method, c.path, len(got))
		}
	}
}

// vresolver is the resolver of a virtual repository over the remote member alone, which the caller may fill and nothing keeps away.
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

// TestR_REPO_065_WhatAProbeOfCondaIsThroughAVirtualRepository: a HEAD of a package file through a virtual repository is the probe of the
// remote member the virtual repository takes the file's name from, told on that member, with the file alone (Q-REPO-367, R-CONDA-017); a
// GET tells nothing. In-memory host, files of a few hundred bytes.
func TestR_REPO_065_WhatAProbeOfCondaIsThroughAVirtualRepository(t *testing.T) {
	up := kitRemote(kitKept, kitRefused)
	member := formats.RepoRef{ID: 12, Name: qname.Repo{Project: "it", Key: "conda-forge"}, Class: formats.Remote, Format: ID}
	o := hostOptions()
	o.Class, o.RepoKey, o.Remote, o.Resolver = formats.Virtual, "conda-all", up, vresolver{member: member}
	o.Members = []repository.Repository{{ID: "12", Name: member.Name, Class: member.Class, Format: string(ID), Lifecycle: repository.Active, Version: 1}}
	h := formattest.NewHost(New(), o)
	ctx := context.Background()
	for _, method := range []string{http.MethodHead, http.MethodGet} {
		r, err := h.Serve(ctx, method, kitFile(kitKept), nil, false)
		if err != nil || r.Code != http.StatusOK || r.Header().Get(resolvedFromHeader) != member.Name.String() {
			t.Fatalf("%s: %v %v from %q", method, r, err, r.Header().Get(resolvedFromHeader))
		}
	}
	got := up.ProbesSeen()
	if len(got) != 1 || got[0].Name != kitPackage || got[0].Version != kitKept || !reflect.DeepEqual(got[0].Files, []formats.Path{{Path: kitFile(kitKept)}}) {
		t.Fatalf("probes %+v, want one of %s %s with its file", got, kitPackage, kitKept)
	}
	if on := up.ProbedOnSeen(); len(on) != 1 || on[0].Name != member.Name {
		t.Errorf("the probe was told on %+v, want the remote member", on)
	}
}

// TestR_CONDA_017_APackageBesideAProtectedPrefixIsServed: with a claim of acme-* a virtual repository takes the package acme from the
// remote member, and none below the prefix; the second round reads the kept choice, whose decisions are asked again, and once the claim is
// of another prefix the choice is made again and kept in its place. In-memory host, two packages of a few hundred bytes.
func TestR_CONDA_017_APackageBesideAProtectedPrefixIsServed(t *testing.T) {
	plain := condatest.Spec{Name: "acme", Version: "1.0", Build: "py_0", Noarch: "python"}
	core := condatest.Spec{Name: "acme-core", Version: "1.0", Build: "py_0", Noarch: "python"}
	c := condatest.NewChannel([]condatest.Spec{plain, core}, condatest.ChannelOptions{})
	up := &formattest.MemRemote{Docs: map[string][]byte{}, Artifacts: map[string][]byte{}}
	maps.Copy(up.Docs, c.Docs)
	maps.Copy(up.Artifacts, c.Shards)
	maps.Copy(up.Artifacts, c.Files)
	member := formats.RepoRef{ID: 12, Name: qname.Repo{Project: "it", Key: "conda-forge"}, Class: formats.Remote, Format: ID}
	o := hostOptions()
	claim := &formattest.Claimed{Prefix: "acme-", Planned: []formats.PlannedMember{{Member: member, Tier: formats.TierRemote, MayFill: true}}}
	o.Class, o.RepoKey, o.Remote, o.Resolver = formats.Virtual, "all", up, claim
	o.Members = []repository.Repository{{
		ID: "12", Name: member.Name, Class: member.Class, Format: string(ID), Lifecycle: repository.Active, Version: 1,
	}}
	h := formattest.NewHost(New(), o)
	for _, round := range []struct {
		prefix string
		core   int
	}{{"acme-", http.StatusNotFound}, {"acme-", http.StatusNotFound}, {"other-", http.StatusOK}, {"other-", http.StatusOK}} {
		claim.Prefix = round.prefix
		for file, want := range map[string]int{noarch + "/" + condatest.FileName(plain): http.StatusOK, noarch + "/" + condatest.FileName(core): round.core} {
			r, err := h.Serve(t.Context(), http.MethodGet, file, nil, false)
			if err != nil {
				t.Fatal(err)
			}
			if r.Code != want {
				t.Errorf("a claim of %s*: %s: %d, want %d", round.prefix, file, r.Code, want)
			}
		}
	}
	if n, bytes := h.Readings().(*formattest.Readings).Held(readingChoice); n != 1 || bytes <= 2*choiceNameBytes {
		t.Errorf("%d choices of %d bytes are kept, want the one of the subdir with its two names", n, bytes)
	}
}
