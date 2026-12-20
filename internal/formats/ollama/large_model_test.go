package ollama

import (
	"bytes"
	"context"
	"fmt"
	"net/http"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/formattest"
	"github.com/guided-traffic/quader/internal/mirror/discover"
)

// tensorModel is a model as `ollama create --experimental` writes one: a config and n layers, one per tensor, of a few bytes each. The
// largest measured on registry.ollama.ai on 2026-12-20 are muse-glimmer-1.5:30b-nvfp4 with 1,531 layers and x/z-image-turbo with 2,220.
func tensorModel(seed string, n int) (cfg blob, layers []blob) {
	cfg = blob{"application/vnd.docker.container.image.v1+json", []byte(`{"model_format":"safetensors","seed":"` + seed + `"}`)}
	for i := range n {
		layers = append(layers, blob{"application/vnd.ollama.image.tensor", fmt.Appendf(nil, "%s-%d", seed, i)})
	}
	return cfg, layers
}

// TestR_OLL_004_AModelOfALayerPerTensorIsTakenWhole: a model of 1,531 layers is pushed to a local repository, filled into a remote,
// looked up with its size, its page lists the first 100 layers, and its download ahead names the manifest, the config and every layer; a list's child of as many is taken as
// well. A tenth of a second; 1,531 layers of about 10 bytes, a manifest of 250 KB, all in memory.
func TestR_OLL_004_AModelOfALayerPerTensorIsTakenWhole(t *testing.T) {
	const name, tag, count = "library/muse", "30b", 1531
	cfg, layers := tensorModel("nvfp4", count)
	body := manifestOf(cfg, layers)
	size := int64(len(cfg.data))
	for _, l := range layers {
		size += int64(len(l.data))
	}
	ctx := context.Background()

	t.Run("pushed to a local repository", func(t *testing.T) {
		fx := newFixture(t)
		putBlobs(fx.h, name, append([]blob{cfg}, layers...)...)
		r, err := pushManifest(fx.h, name, tag, TypeModel, body)
		if err != nil || r.Code != http.StatusCreated {
			t.Fatalf("the push: %v %d %s", err, r.Code, r.Body)
		}
		d, ok := fx.describe(name, tag)
		if shown, _ := d.Metadata["layers"].([]viewLayer); !ok || len(shown) != maxViewLayers || d.Metadata["moreLayers"] != count-maxViewLayers {
			t.Errorf("the page lists %d layers and leaves %v out, want %d and %d", len(shown), d.Metadata["moreLayers"], maxViewLayers, count-maxViewLayers)
		}
	})
	list := listOf(body)
	mem := &formattest.MemRemote{
		Docs:      map[string][]byte{TagPath(name, tag): body, TagPath(name, "latest"): list},
		Artifacts: map[string][]byte{ManifestPath(name, digest(body)): body, ManifestPath(name, digest(list)): list, BlobPath(name, digest(body)): body},
	}
	h := remoteHost(t, mem)
	up := probeUpstream{mem: mem}
	t.Run("filled into a remote", func(t *testing.T) {
		got, err := h.Format().Remote().PrepareFill(ctx, formats.RemoteContext{}, formats.Path{Path: TagPath(name, tag)}, "", bytes.NewReader(body), int64(len(body)))
		if err != nil || len(got.Aliases) != 1 || got.Aliases[0].Path != ManifestPath(name, digest(body)) {
			t.Fatalf("the fill: %v, %+v", err, got.Aliases)
		}
	})
	t.Run("looked up with its size", func(t *testing.T) {
		p, err := h.Format().Remote().(formats.Catalogue).Package(ctx, up, name+":"+tag, discover.VersionsRequest{Limit: 10})
		if err != nil || !p.Found || len(p.Versions) != 1 || p.Versions[0].Size != size {
			t.Fatalf("the lookup: %v, found %t, %+v; want %s of %d bytes", err, p.Found, p.Versions, tag, size)
		}
	})
	for _, tc := range []struct {
		tag  string
		want int
	}{{tag, count + 2}, {"latest", count + 3}} {
		t.Run("downloaded into the cache whole: "+tc.tag, func(t *testing.T) {
			p, found, err := h.Format().Remote().(formats.VersionProber).VersionProbe(ctx, up, name, tc.tag)
			if err != nil || !found {
				t.Fatalf("the probe: %v, found %t", err, found)
			}
			items, err := h.Format().Remote().ProbeContent(ctx, up, p)
			if err != nil || len(items) != tc.want {
				t.Fatalf("the download names %d files (%v), want %d", len(items), err, tc.want)
			}
		})
	}
}

// TestR_OLL_016_ALookupSaysWhyATagIsNotTaken: a manifest the reader refuses is no missing tag. A lookup of that tag, and of a name of
// which nothing else is known, fails with the reader's reason; in the list ollama.com answers, the tag's row carries the reason and the
// others stay; a download of it fails with the reason. Microseconds; documents of a few hundred bytes.
func TestR_OLL_016_ALookupSaysWhyATagIsNotTaken(t *testing.T) {
	const name, why = "library/llama3.2", "schemaVersion is 1, not 2"
	cfg, layers := model("1b")
	bad := bytes.Replace(manifestOf(cfg, layers), []byte(`"schemaVersion":2`), []byte(`"schemaVersion":1`), 1)
	var asked []string
	u := siteUpstream{base: ollamaBase, asked: &asked, docs: map[string][]byte{TagPath(name, "latest"): bad}}
	f := New()
	f.Bind(formattest.NewHost(f, formattest.HostOptions{Class: formats.Remote, Data: newTwin()}), nil, nil)
	cat := f.Remote().(formats.Catalogue)
	refused := func(err error) bool {
		e, ok := errs.As(err)
		return ok && e.Kind == errs.UpstreamFailed && strings.Contains(e.Detail, why)
	}
	for _, typed := range []string{name, name + ":latest"} {
		if p, err := cat.Package(t.Context(), u, typed, discover.VersionsRequest{Limit: 10}); !refused(err) {
			t.Errorf("the lookup of %s: %+v, %v; want the reason %q", typed, p, err, why)
		}
	}
	if _, found, err := f.Remote().(formats.VersionProber).VersionProbe(t.Context(), u, name, "latest"); found || !refused(err) {
		t.Errorf("the download: found %t, %v; want the reason %q", found, err, why)
	}
	u.pages = map[string]*discover.Response{llamaPage: {Status: http.StatusOK, Body: readTestdata(t, "ollama-com-llama3.2-tags.html")}}
	p, err := cat.Package(t.Context(), u, name, discover.VersionsRequest{Limit: 10, Lookup: true})
	if err != nil || len(p.Versions) != 4 {
		t.Fatalf("the list: %v, %+v", err, p.Versions)
	}
	for _, v := range p.Versions {
		if strings.Contains(v.Refused, why) != (v.Version == "latest") {
			t.Errorf("the row of %s says %q", v.Version, v.Refused)
		}
	}
}
