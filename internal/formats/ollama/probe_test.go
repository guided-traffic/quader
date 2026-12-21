package ollama

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"net/http"
	"net/url"
	"reflect"
	"testing"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/formattest"
	"github.com/guided-traffic/quader/internal/mirror/discover"
	"github.com/guided-traffic/quader/internal/qname"
	"github.com/guided-traffic/quader/internal/repository"
)

func probePathsOf(p formats.Probe) []string {
	out := make([]string, len(p.Files))
	for i, f := range p.Files {
		out[i] = f.Path
	}
	return out
}

// remoteHost is a remote repository over a fake upstream, with the twin of the data port.
func remoteHost(t *testing.T, mem *formattest.MemRemote) *formattest.Host {
	t.Helper()
	h := formattest.NewHost(New(), formattest.HostOptions{Class: formats.Remote, Remote: mem, Data: newTwin(), Resolver: proceedResolver{}})
	bind(h)
	return h
}

// TestR_REPO_065_WhatAProbeOfOllamaIs: the manifest of a tag by GET or HEAD tells the host of a probe of the tag with the manifest under
// its digest, its config and its layers, or a list's children; a pull by digest, a GET of a blob and a tag the upstream does not have
// do not (R-OLL-016). ProbeContent reads a list's child as a model and adds its config and layers. Milliseconds; bytes.
func TestR_REPO_065_WhatAProbeOfOllamaIs(t *testing.T) {
	const name = "team/llama"
	cfg, layers := model("3b")
	body := manifestOf(cfg, layers)
	list := listOf(body)
	mem := &formattest.MemRemote{
		Docs: map[string][]byte{TagPath(name, "3b"): body, TagPath(name, "multi"): list},
		Artifacts: map[string][]byte{
			ManifestPath(name, digest(body)): body, ManifestPath(name, digest(list)): list, BlobPath(name, digest(body)): body,
			BlobPath(name, cfg.digest()): cfg.data, BlobPath(name, layers[0].digest()): layers[0].data, BlobPath(name, layers[1].digest()): layers[1].data,
		},
	}
	h := remoteHost(t, mem)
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
	files := []string{ManifestPath(name, digest(body)), BlobPath(name, cfg.digest()), BlobPath(name, layers[0].digest()), BlobPath(name, layers[1].digest())}

	t.Run("the manifest of a tag names the model, its config and its layers", func(t *testing.T) {
		for _, method := range []string{http.MethodGet, http.MethodHead} {
			if code := serve(method, "v2/team/llama/manifests/3b"); code != http.StatusOK {
				t.Fatalf("%s: %d", method, code)
			}
			got := seen()
			if len(got) != 1 {
				t.Fatalf("%s: %d probes", method, len(got))
			}
			p := got[0]
			if p.Name != name || p.Version != "3b" || !reflect.DeepEqual(probePathsOf(p), files) {
				t.Errorf("%s: probe %+v, want the files %v", method, p, files)
			}
			if p.Document.Path != TagPath(name, "3b") || p.Digest != sha256.Sum256(body) {
				t.Errorf("%s: the probe names the entry %q with digest %x", method, p.Document.Path, p.Digest)
			}
		}
	})
	t.Run("a pull by digest, a GET of a blob and an unknown tag are none", func(t *testing.T) {
		serve(http.MethodGet, "v2/team/llama/manifests/"+digest(body))
		serve(http.MethodGet, "v2/team/llama/blobs/"+cfg.digest())
		if code := serve(http.MethodGet, "v2/team/llama/manifests/9b"); code != http.StatusNotFound {
			t.Errorf("an unknown tag: %d", code)
		}
		if got := seen(); len(got) != 0 {
			t.Fatalf("probes %+v", got)
		}
	})
	t.Run("a list's probe names its child, and its content the child's config and layers", func(t *testing.T) {
		if code := serve(http.MethodGet, "v2/team/llama/manifests/multi"); code != http.StatusOK {
			t.Fatalf("%d", code)
		}
		got := seen()
		if len(got) != 1 {
			t.Fatalf("%d probes", len(got))
		}
		want := []string{ManifestPath(name, digest(list)), BlobPath(name, digest(body))}
		if !reflect.DeepEqual(probePathsOf(got[0]), want) {
			t.Fatalf("probe files %v, want %v", probePathsOf(got[0]), want)
		}
		items, err := New().Remote().ProbeContent(ctx, probeUpstream{mem: mem}, got[0])
		if err != nil {
			t.Fatal(err)
		}
		var paths []string
		for _, it := range items {
			paths = append(paths, it.Path)
			if it.Version != "multi" {
				t.Errorf("%s is of the version %q", it.Path, it.Version)
			}
		}
		want = append(want, BlobPath(name, cfg.digest()), BlobPath(name, layers[0].digest()), BlobPath(name, layers[1].digest()))
		if !reflect.DeepEqual(paths, want) {
			t.Errorf("content %v, want %v", paths, want)
		}
	})
	// Q-CUR-338: every file carries its size, a manifest's and a child's the length read, a config's and a layer's the manifest's, so
	// that a queue row's run knows its total before its files begin.
	t.Run("the content names every file's size", func(t *testing.T) {
		size := map[string]int64{
			ManifestPath(name, digest(body)): int64(len(body)), ManifestPath(name, digest(list)): int64(len(list)),
			BlobPath(name, digest(body)): int64(len(body)), BlobPath(name, cfg.digest()): int64(len(cfg.data)),
			BlobPath(name, layers[0].digest()): int64(len(layers[0].data)), BlobPath(name, layers[1].digest()): int64(len(layers[1].data)),
		}
		for _, tag := range []string{"3b", "multi"} {
			serve(http.MethodGet, "v2/team/llama/manifests/"+tag)
			got := seen()
			if len(got) != 1 {
				t.Fatalf("%s: %d probes", tag, len(got))
			}
			items, err := New().Remote().ProbeContent(ctx, probeUpstream{mem: mem}, got[0])
			if err != nil {
				t.Fatal(err)
			}
			for _, it := range items {
				if it.Size != size[it.Path] {
					t.Errorf("%s: %s has the size %d, want %d", tag, it.Path, it.Size, size[it.Path])
				}
			}
		}
	})
}

// remoteMemberResolver plans one remote member, which the caller may fill, for every path of a virtual repository.
type remoteMemberResolver struct {
	proceedResolver
	member formats.RepoRef
}

func (r remoteMemberResolver) Plan(context.Context, *formats.Request, formats.Path, formats.PathInfo) (*formats.VirtualPlan, error) {
	return &formats.VirtualPlan{Admitted: true, Members: []formats.PlannedMember{{Member: r.member, Tier: formats.TierRemote, MayFill: true}}}, nil
}

// TestR_REPO_065_WhatAProbeOfOllamaIsThroughAVirtualRepository: the manifest of a tag by GET or HEAD through a virtual repository is a
// probe, told to the host with the request of the remote member that answered it (the walk serves a member's answer through the member's
// own handler, R-OLL-015), with the same files as on the remote; a blob and a tag no member holds are none. Milliseconds; bytes.
func TestR_REPO_065_WhatAProbeOfOllamaIsThroughAVirtualRepository(t *testing.T) {
	const name = "team/llama"
	cfg, layers := model("3b")
	body := manifestOf(cfg, layers)
	mem := &formattest.MemRemote{
		Docs:      map[string][]byte{TagPath(name, "3b"): body},
		Artifacts: map[string][]byte{ManifestPath(name, digest(body)): body, BlobPath(name, cfg.digest()): cfg.data},
	}
	member := repository.Repository{ID: "2", Name: qname.Repo{Project: "team", Key: "ollama-hub"}, Class: repository.Remote, Format: string(ID), Lifecycle: "active"}
	h := formattest.NewHost(New(), formattest.HostOptions{
		Class: formats.Virtual, RepoKey: "ollama", Remote: mem, Data: newTwin(),
		Resolver: remoteMemberResolver{member: formats.RepoRef{ID: 2, Name: member.Name, Class: formats.Remote, Format: ID}},
	})
	bind(h)
	*h.Repo() = repository.Assemble(*h.Repo(), []repository.Repository{member}, nil, 60)
	files := []string{ManifestPath(name, digest(body)), BlobPath(name, cfg.digest()), BlobPath(name, layers[0].digest()), BlobPath(name, layers[1].digest())}
	for _, tc := range []struct {
		method, path string
		code         int
		files        []string // nil: no probe
	}{
		{http.MethodGet, "v2/team/llama/manifests/3b", http.StatusOK, files},
		{http.MethodHead, "v2/team/llama/manifests/3b", http.StatusOK, files},
		{http.MethodGet, "v2/team/llama/blobs/" + cfg.digest(), http.StatusOK, nil},
		{http.MethodGet, "v2/team/llama/manifests/9b", http.StatusNotFound, nil},
	} {
		mem.Probes, mem.ProbedOn = nil, nil
		resp, err := h.Serve(context.Background(), tc.method, tc.path, nil, false)
		if err != nil {
			t.Fatalf("%s %s: %v", tc.method, tc.path, err)
		}
		got, on := mem.ProbesSeen(), mem.ProbedOnSeen()
		switch {
		case resp.Code != tc.code:
			t.Errorf("%s %s: %d, want %d", tc.method, tc.path, resp.Code, tc.code)
		case tc.files == nil && len(got) != 0:
			t.Errorf("%s %s (%d) is no probe and told the host of %+v", tc.method, tc.path, resp.Code, got)
		case tc.files != nil && (len(got) != 1 || !reflect.DeepEqual(probePathsOf(got[0]), tc.files)):
			t.Errorf("%s %s: %d, probes %+v, want the files %v", tc.method, tc.path, resp.Code, got, tc.files)
		case tc.files != nil && (on[0].Name != member.Name || on[0].Class != formats.Remote):
			t.Errorf("%s %s was told on %+v, want the remote member", tc.method, tc.path, on[0])
		}
	}
}

// probeUpstream reads the fake upstream's artifacts as a run's upstream reads them.
type probeUpstream struct{ mem *formattest.MemRemote }

func (probeUpstream) Base() *url.URL {
	return &url.URL{Scheme: "https", Host: "registry.ollama.ai", Path: "/"}
}
func (probeUpstream) Settings() json.RawMessage { return nil }
func (probeUpstream) Get(context.Context, *url.URL, string, int64) (*discover.Response, error) {
	return &discover.Response{Status: http.StatusNotFound}, nil
}

func (u probeUpstream) Document(_ context.Context, path, _ string) ([]byte, bool, error) {
	b, ok := u.mem.Docs[path]
	return b, ok, nil
}

func (u probeUpstream) Artifact(_ context.Context, path string, _ int64) ([]byte, bool, error) {
	b, ok := u.mem.Artifacts[path]
	return b, ok, nil
}
