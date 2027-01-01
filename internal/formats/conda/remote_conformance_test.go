package conda

import (
	"bytes"
	"context"
	"io"

	"github.com/guided-traffic/quader/internal/formats/conda/condatest"
	"github.com/guided-traffic/quader/internal/formats/conda/repodata"
	"github.com/guided-traffic/quader/internal/formats/formattest"
	"github.com/guided-traffic/quader/internal/formats/untrusted"
)

// The kit's remote of the class remote (R-CONDA-012 to R-CONDA-016): an upstream channel with one noarch package in the version the
// delivery checks keep and the one they refuse, and a second name, each file a few hundred bytes. Its shard index names absolute bases on
// the upstream's host, which a remote serves as "".

const (
	kitUpstream = "https://channel.kit.test/acme/"
	kitPackage  = "acme-kit"
	kitKept     = "1.2.0"
	kitRefused  = "1.9.7"
)

// kitSpecs are the channel's packages: kitPackage in the given versions and acme-other.
func kitSpecs(versions ...string) []condatest.Spec {
	specs := []condatest.Spec{{Name: "acme-other", Version: "3.0", Build: "py_0", Noarch: "python"}}
	for _, v := range versions {
		specs = append(specs, condatest.Spec{Name: kitPackage, Version: v, Build: "py_0", Noarch: "python"})
	}
	return specs
}

// kitChannel is the upstream's channel of kitSpecs.
func kitChannel(versions ...string) *condatest.Channel {
	return condatest.NewChannel(kitSpecs(versions...), condatest.ChannelOptions{
		BaseURL: kitUpstream + "pkgs/", ShardsBaseURL: kitUpstream + "shards/",
	})
}

// kitFile is the path of a version's file of kitPackage.
func kitFile(v string) string {
	return noarch + "/" + condatest.FileName(condatest.Spec{Name: kitPackage, Version: v, Build: "py_0"})
}

// kitRemote is the fake upstream: the channel's indexes as documents, its shards and files as artifacts.
func kitRemote(versions ...string) *formattest.MemRemote {
	c := kitChannel(versions...)
	m := &formattest.MemRemote{Docs: map[string][]byte{}, Artifacts: map[string][]byte{}}
	for p, b := range c.Docs {
		m.Docs[p] = b
	}
	for p, b := range c.Shards {
		m.Artifacts[p] = b
	}
	for p, b := range c.Files {
		m.Artifacts[p] = b
	}
	return m
}

// indexBases reads the bases a compressed shard index names: what a client would fetch from.
func indexBases(doc []byte) []string {
	zr, err := untrusted.NewZstdReaderMax(context.Background(), bytes.NewReader(doc), 1<<20)
	if err != nil {
		return nil
	}
	plain, err := io.ReadAll(zr)
	if err != nil {
		return nil
	}
	_, info, err := repodata.RewriteIndexBases(plain, shardLimits())
	if err != nil {
		return nil
	}
	var out []string
	for _, b := range []string{info.BaseURL, info.ShardsBaseURL} {
		if b != "" {
			out = append(out, b)
		}
	}
	return out
}

// remoteConformance adds the class remote's fixtures to the kit's: check 4 (the shard index's bases rewritten to ""), 22 (the search
// and the lookup over the shard index and the shards), 23, 24 and 28 (the delivery rules over the classic index and the files, the
// version plan), and the terms.json of a remote.
func remoteConformance(fx *formattest.Fixture) {
	up := kitChannel(kitKept, kitRefused)
	index := noarch + "/" + FileShardIndex
	fx.Remote = &formattest.RemoteFixture{
		Upstream:      "https://channel.kit.test",
		Docs:          []formattest.RemoteDoc{{Name: "the shard index of noarch", Path: index, Body: up.Docs[index]}},
		DownloadLinks: indexBases,
	}
	docs := map[string][]byte{index: up.Docs[index]}
	answers := map[string]formattest.CannedAnswer{}
	for _, name := range []string{kitPackage, "acme-other"} {
		answers[kitUpstream+"shards/noarch/"+up.Hashes[noarch+"/"+name]+shardExt] = formattest.CannedAnswer{Body: up.Shards[up.ShardPath(noarch, name)]}
	}
	fx.Catalogue = &formattest.CatalogueFixture{Cases: []formattest.CatalogueCase{{
		Name: "a channel with shards", Base: kitUpstream, Limit: 1, Search: "acme", Package: kitPackage, Absent: "acme-absent",
		Malformed: "acme kit", Documents: docs, Answers: answers,
	}}}
	fx.Delivery = &formattest.DeliveryFixture{
		Remote:   func() *formattest.MemRemote { return kitRemote(kitKept, kitRefused) },
		Upstream: kitUpstream,
		Package:  kitPackage, Refused: kitRefused, Kept: kitKept,
		// The classic index is text; the shard index and a shard are compressed MessagePack, which a client reads by hash and the
		// integration area condaremote holds to the rules.
		Listings:     []string{noarch + "/" + FileRepodata},
		Artifact:     kitFile(kitRefused),
		KeptArtifact: kitFile(kitKept),
		NoHeld: "a remote's indexes are its upstream's, a shard named by the hash of its records: a version the upstream dropped stays " +
			"served by its file while the remote holds it, and no index lists it (formats/conda.md Q-CONDA-46)",
		// The classic index under rules is the remote's build (R-CONDA-018): the twin holds what the remote stored of its upstream, and
		// builds when the request asks for it, as the job does.
		Seed: func(h *formattest.Host) error {
			t := twinOf(h)
			for p, b := range up.Docs {
				t.storeDocument(h.Ref().ID, p, b)
			}
			t.buildsFor(h)
			return nil
		},
	}
	terms := &formattest.ContentRemote{
		URL: kitUpstream,
		Upstream: func() *formattest.MemRemote {
			return &formattest.MemRemote{Docs: map[string][]byte{FileTerms: []byte(`{"name":"Acme terms","url":"https://acme.example/terms"}`)}}
		},
	}
	fx.Content = append(fx.Content,
		formattest.ContentCase{Name: "the terms of a remote's upstream", Path: FileTerms, Remote: terms},
		formattest.ContentCase{
			Name: "a remote's shard index", Path: index,
			Remote: &formattest.ContentRemote{URL: kitUpstream, Upstream: func() *formattest.MemRemote { return kitRemote(kitKept, kitRefused) }},
		},
		formattest.ContentCase{
			Name: "a remote's classic index", Path: noarch + "/" + FileRepodata,
			Remote: &formattest.ContentRemote{URL: kitUpstream, Upstream: func() *formattest.MemRemote { return kitRemote(kitKept, kitRefused) }},
		},
	)
}
