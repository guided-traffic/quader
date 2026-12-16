package ollama

import (
	"errors"
	"time"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/formattest"
	"github.com/guided-traffic/quader/internal/formats/ollama/rows"
	"github.com/guided-traffic/quader/test/ollamastub"
)

// The kit's fixtures of the remote class (R-OLL-011 to R-OLL-016): check 4 over a manifest, which names its blobs by digest and no
// address; check 22 over answers recorded from the test upstream in the shapes of registry.ollama.ai and the Hub's Ollama view; checks
// 23, 24 and 28 over a name with the tags 1b and 3b, whose manifests are the versions' files, since no Ollama registry lists a name's
// tags.

// remoteName is the name of the remote fixtures.
const remoteName = "team/llama"

// remoteFixture is check 4's: a manifest is served as it is stored, so that the digest Ollama computes is that of the stored bytes.
func remoteFixture() *formattest.RemoteFixture {
	cfg, layers := model("latest")
	return &formattest.RemoteFixture{
		Upstream: "https://registry.ollama.ai",
		Docs: []formattest.RemoteDoc{
			{Name: "the manifest of a tag", Path: TagPath(remoteName, "latest"), Request: "v2/" + remoteName + "/manifests/latest", Body: manifestOf(cfg, layers)},
		},
		Identity: "a manifest names its config and layers by digest and holds no address; Ollama hashes the bytes it receives",
	}
}

// remoteDelivery is the fixture of checks 23, 24 and 28: the tags 1b (Kept) and 3b (Refused) of a name, their manifests and blobs at the
// fake upstream.
func remoteDelivery() *formattest.DeliveryFixture {
	upstream := func() *formattest.MemRemote {
		m := &formattest.MemRemote{Docs: map[string][]byte{}, Artifacts: map[string][]byte{}}
		for _, tag := range []string{"1b", "3b"} {
			cfg, layers := model(tag)
			body := manifestOf(cfg, layers)
			m.Docs[TagPath(remoteName, tag)] = body
			m.Artifacts[ManifestPath(remoteName, digest(body))] = body
			for _, b := range append([]blob{cfg}, layers...) {
				m.Artifacts[BlobPath(remoteName, b.digest())] = b.data
			}
		}
		return m
	}
	return &formattest.DeliveryFixture{
		Remote: upstream, Upstream: "https://registry.ollama.ai/",
		Package: remoteName, Refused: "3b", Kept: "1b",
		NoLists:  "no Ollama registry answers a name's tags (registry.ollama.ai and the Hub answer tags/list with 404): a version is a tag, and the tag's manifest is its file",
		NoRange:  "no tag of a model is a ranked version (Q-OLL-17), so a range of an allow holds none",
		Artifact: "v2/" + remoteName + "/manifests/3b", KeptArtifact: "v2/" + remoteName + "/manifests/1b",
		// Check 32 (R-REPO-044, Q-REPO-595): a tag's manifest stays stored as metadata; a layer of the tag passes through.
		PassArtifact: remoteDownload()[1],
	}
}

// remoteDownload are the blobs a pull of the Refused tag fetches after its manifest: the config and the two layers.
func remoteDownload() []string {
	cfg, layers := model("3b")
	out := []string{"v2/" + remoteName + "/blobs/" + cfg.digest()}
	for _, l := range layers {
		out = append(out, "v2/"+remoteName+"/blobs/"+l.digest())
	}
	return out
}

// catalogueFixture is check 22's: one case of registry.ollama.ai (a tag the remote holds and latest looked up, the same manifest) and
// one of the Hub's Ollama view (the quantisation Q8_0 held, latest looked up), the manifests as the test upstream serves them.
func catalogueFixture() *formattest.CatalogueFixture {
	stub, err := ollamastub.New(ollamastub.Config{})
	if err != nil {
		panic(err)
	}
	manifest := func(name, tag string) ollamastub.Manifest {
		m, err := stub.Manifest(name, tag)
		if err != nil {
			panic(err)
		}
		return m
	}
	seed := func(name, tag string, m ollamastub.Manifest) func(h *formattest.Host) error {
		return func(h *formattest.Host) error {
			f, ok := h.Format().(*Format)
			if !ok {
				return errors.New("the kit's format is not the Ollama format")
			}
			tw := newTwin()
			sum, _ := ParseDigest(m.Digest)
			pm, err := Parse(m.Body, m.MediaType)
			if err != nil {
				return err
			}
			tw.holdTag(name, rows.HeldTag{Tag: tag, Digest: sum, ContentSize: pm.ContentSize(), FetchedAt: time.Date(2026, 12, 12, 9, 0, 0, 0, time.UTC)})
			f.Bind(formattest.NewHost(f, formattest.HostOptions{Class: formats.Remote, Data: tw}), nil, nil)
			return nil
		}
	}
	smol, _ := FoldName(ollamastub.ModelSmol)
	hub, _ := FoldName(ollamastub.HubModel)
	smolTag, hubLatest, hubHeld := manifest(ollamastub.ModelSmol, ollamastub.TagSmol), manifest(ollamastub.HubModel, "latest"), manifest(ollamastub.HubModel, "Q8_0")
	return &formattest.CatalogueFixture{Cases: []formattest.CatalogueCase{
		{
			Name: "registry.ollama.ai", Base: "https://registry.ollama.ai/", Limit: 1, Package: smol, Absent: "library/absent", Malformed: "library/smol lm",
			Documents: map[string][]byte{TagPath(smol, "latest"): manifest(ollamastub.ModelSmol, "latest").Body},
			Seed:      seed(smol, ollamastub.TagSmol, smolTag),
		},
		{
			Name: "the Ollama view of Hugging Face", Base: "https://huggingface.co/", Limit: 1, Package: hub, Absent: "acme/absent-gguf",
			Documents: map[string][]byte{TagPath(hub, "latest"): hubLatest.Body},
			Seed:      seed(hub, "q8_0", hubHeld),
		},
	}}
}
