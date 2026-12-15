package cleanup

import (
	"crypto/sha256"
	"encoding/hex"
	"slices"
	"testing"
	"time"
)

// The selection over a remote OCI or Ollama repository's cached tags and what their removal keeps (formats/oci.md Q-OCI-342,
// formats/ollama.md Q-OLL-64): unit, milliseconds, no data.

// dg is the digest of a name, a stand-in for a manifest's or a blob's.
func dg(s string) digest { return sha256.Sum256([]byte(s)) }

// cachedTag is a listed tag as cachedUnits reads it: the negative id of its entry, its fetch date and its last pull.
func cachedTag(entry int64, tag string, fetchedDaysAgo, pulledDaysAgo int) Unit {
	u := Unit{VersionID: -entry, PackageID: 1, Package: "library/alpine", Version: tag, SortKey: key(tag), Created: now.Add(-time.Duration(fetchedDaysAgo) * 24 * time.Hour)}
	if pulledDaysAgo >= 0 {
		u.LastDownload = now.Add(-time.Duration(pulledDaysAgo) * 24 * time.Hour)
	}
	return u
}

func TestR_STOR_039_ARuleSelectsARemoteOCIRepositorysCachedTagsByItsConditions(t *testing.T) {
	tags := []Unit{
		cachedTag(11, "3.17.0", 200, 150),
		cachedTag(12, "3.18.0", 120, 2),  // pulled two days ago
		cachedTag(13, "3.19.0", 90, 90),  // the newest release: the image's latest
		cachedTag(14, "latest", 100, -1), // no release line, never pulled
	}
	cases := []struct {
		name string
		cond Conditions
		kept map[int64]bool
		want []string
		held map[string][]string
	}{
		{
			"the fetch date stands where a version's creation does",
			Conditions{OlderThanDays: 110},
			nil,
			[]string{"3.18.0", "3.17.0"},
			nil,
		},
		{
			"the last pull of its manifest stands where a version's download does",
			Conditions{NotDownloadedForDays: 30},
			nil,
			[]string{"3.17.0", "latest"},
			map[string][]string{"3.19.0": {ReasonLatest}},
		},
		{
			"keep the newest two of the tags in their order",
			Conditions{KeepNewest: 2},
			nil,
			[]string{"3.17.0", "latest"},
			nil,
		},
		{
			"a person's Keep names the tag by its entry",
			Conditions{OlderThanDays: 110},
			map[int64]bool{-12: true},
			[]string{"3.17.0"},
			map[string][]string{"3.18.0": {ReasonException}},
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			ev, err := newEval(Spec{Conditions: c.cond}, semverLines{}, now)
			if err != nil {
				t.Fatal(err)
			}
			sel, held := ev.Package(tags, nil, c.kept)
			var got []string
			for _, u := range sel {
				got = append(got, u.Version)
				if u.id() >= 0 {
					t.Errorf("%s is selected by the id %d, want its entry's negative id", u.Version, u.id())
				}
			}
			if !slices.Equal(got, c.want) {
				t.Errorf("selected %v, want %v", got, c.want)
			}
			gotHeld := map[string][]string{}
			for _, h := range held {
				for _, r := range h.Reasons {
					gotHeld[h.Version] = append(gotHeld[h.Version], r.Kind)
				}
			}
			if len(gotHeld) != len(c.held) {
				t.Errorf("held %v, want %v", gotHeld, c.held)
			}
			for v, rs := range c.held {
				if !slices.Equal(gotHeld[v], rs) {
					t.Errorf("%s held for %v, want %v", v, gotHeld[v], rs)
				}
			}
		})
	}
	t.Run("the unit's ids split into versions, files and entries", func(t *testing.T) {
		vs, fs, es := unitIDs([]Unit{{VersionID: 7}, {ItemID: 8}, {VersionID: -9}})
		if !slices.Equal(vs, []int64{7}) || !slices.Equal(fs, []int64{8}) || !slices.Equal(es, []int64{9}) {
			t.Errorf("unitIDs = %v %v %v, want [7] [8] [9]", vs, fs, es)
		}
		if m := markOf(Unit{VersionID: -9}, 0); m.EntryID != 9 || m.VersionID != 0 {
			t.Errorf("the mark of a cached tag: %+v, want its entry 9", m)
		}
	})
}

// image adds an image manifest of the name with its config and layers, each blob an item of size 10, the manifest's item of size 1.
func (g *cacheGraph) image(name, m string, blobs ...string) {
	mf := g.manifest(name, dg(m))
	g.items[manifestPath(name, dg(m))] = cacheItem{size: 1}
	for _, b := range blobs {
		mf.blobs = append(mf.blobs, dg(b))
		g.items[blobPath(name, dg(b))] = cacheItem{size: 10}
	}
}

func (g *cacheGraph) tag(id int64, name, tag, m string) {
	g.tags = append(g.tags, cacheTag{id: id, name: name, tag: tag, digest: dg(m)})
}

func itemPaths(name string, manifests []string, blobs []string) []string {
	var out []string
	for _, m := range manifests {
		out = append(out, manifestPath(name, dg(m)))
	}
	for _, b := range blobs {
		out = append(out, blobPath(name, dg(b)))
	}
	slices.Sort(out)
	return out
}

func TestR_STOR_039_ARemovedCachedTagTakesOnlyWhatNoOtherCachedTagReaches(t *testing.T) {
	const n = "acme/app"
	two := func() *cacheGraph {
		g := newCacheGraph(layoutOf(t, "oci"))
		g.image(n, "m1", "c1", "shared", "only1")
		g.image(n, "m2", "c2", "shared", "only2")
		g.tag(1, n, "1.0", "m1")
		g.tag(2, n, "2.0", "m2")
		return g
	}
	t.Run("the tag's manifest and the blobs no other image of the name names", func(t *testing.T) {
		g := two()
		r := g.removal(n, map[int64]bool{1: true})
		entries, got := r.entries, r.paths
		if !slices.Equal(entries, []int64{1}) {
			t.Errorf("entries %v, want [1]", entries)
		}
		if want := itemPaths(n, []string{"m1"}, []string{"c1", "only1"}); !slices.Equal(got, want) {
			t.Errorf("paths %v, want %v", got, want)
		}
		if size, freed := g.size(n, dg("m1")), g.freed(n, 1); size != 31 || freed != 21 {
			t.Errorf("size %d freed %d, want the image's 31 and the 21 the removal takes", size, freed)
		}
	})
	t.Run("a manifest another tag names stays, and its blobs", func(t *testing.T) {
		g := two()
		g.tag(3, n, "latest", "m1")
		r := g.removal(n, map[int64]bool{1: true})
		entries, got := r.entries, r.paths
		if !slices.Equal(entries, []int64{1}) || len(got) != 0 {
			t.Errorf("entries %v paths %v, want the entry alone", entries, got)
		}
	})
	t.Run("a manifest fetched by its digest alone keeps the blobs it names", func(t *testing.T) {
		g := two()
		g.image(n, "pinned", "c1")
		got := g.removal(n, map[int64]bool{1: true}).paths
		if want := itemPaths(n, []string{"m1"}, []string{"only1"}); !slices.Equal(got, want) {
			t.Errorf("paths %v, want %v", got, want)
		}
	})
	t.Run("an index takes the children no other tag reaches", func(t *testing.T) {
		g := newCacheGraph(layoutOf(t, "oci"))
		g.image(n, "amd64", "ca", "la")
		g.image(n, "arm64", "cb", "lb")
		g.image(n, "index")
		ix := g.manifest(n, dg("index"))
		ix.children = []digest{dg("amd64"), dg("arm64")}
		g.tag(1, n, "1.0", "index")
		g.tag(2, n, "1.0-amd64", "amd64")
		got := g.removal(n, map[int64]bool{1: true}).paths
		if want := itemPaths(n, []string{"index", "arm64"}, []string{"cb", "lb"}); !slices.Equal(got, want) {
			t.Errorf("paths %v, want %v", got, want)
		}
		if size := g.size(n, dg("index")); size != 43 {
			t.Errorf("the index's image is %d bytes, want 43: three manifests and four blobs", size)
		}
	})
	t.Run("the attachments of a removed manifest go with it", func(t *testing.T) {
		g := two()
		g.image(n, "sig", "sigblob")
		subject := dg("m1")
		g.manifest(n, dg("sig")).subject = &subject
		g.tag(9, n, attachmentPrefix+hex.EncodeToString(subject[:])+".sig", "sig")
		r := g.removal(n, map[int64]bool{1: true})
		entries, got := r.entries, r.paths
		if !slices.Equal(entries, []int64{1, 9}) {
			t.Errorf("entries %v, want the tag and its signature's tag", entries)
		}
		if want := itemPaths(n, []string{"m1", "sig"}, []string{"c1", "only1", "sigblob"}); !slices.Equal(got, want) {
			t.Errorf("paths %v, want %v", got, want)
		}
	})
	t.Run("an item the eviction keeps stays with what it names", func(t *testing.T) {
		g := two()
		g.items[manifestPath(n, dg("m1"))] = cacheItem{size: 1, kept: true}
		got := g.removal(n, map[int64]bool{1: true}).paths
		if len(got) != 0 {
			t.Errorf("paths %v, want none: an examination names the manifest", got)
		}
	})
	t.Run("content another item holds is no freed byte", func(t *testing.T) {
		g := two()
		g.items[blobPath(n, dg("only1"))] = cacheItem{size: 10, shared: true}
		if freed := g.freed(n, 1); freed != 11 {
			t.Errorf("freed %d, want 11: the manifest and the config", freed)
		}
	})
	t.Run("another image name is not touched", func(t *testing.T) {
		g := two()
		g.image("other", "m1", "c1")
		g.tag(5, "other", "1.0", "m1")
		got := g.removal(n, map[int64]bool{1: true, 5: true}).paths
		for _, p := range got {
			if p[:len(n)] != n {
				t.Errorf("the removal of %s takes %s", n, p)
			}
		}
	})
	t.Run("an attachment tag names its subject", func(t *testing.T) {
		d := dg("x")
		for tag, want := range map[string]bool{
			attachmentPrefix + hex.EncodeToString(d[:]):            true,
			attachmentPrefix + hex.EncodeToString(d[:]) + ".att":   true,
			attachmentPrefix + hex.EncodeToString(d[:]) + ".other": false,
			"sha256-abc": false, "latest": false,
		} {
			if got, ok := attachmentOf(tag); ok != want || (ok && got != d) {
				t.Errorf("attachmentOf(%q) = %v, want %v", tag, ok, want)
			}
		}
	})
}

// unranked is the key of an Ollama tag, a string the format does not rank (formats/ollama.md Q-OLL-17, Q-OLL-59).
func unranked(tag string) []byte { return append(append([]byte{0x00}, tag...), 0x00, 0x01) }

func TestR_STOR_039_ARuleSelectsARemoteOllamaRepositorysCachedTagsByItsConditions(t *testing.T) {
	model := func(entry int64, tag string, fetchedDaysAgo, pulledDaysAgo int) Unit {
		u := cachedTag(entry, tag, fetchedDaysAgo, pulledDaysAgo)
		u.Package, u.SortKey = "library/qwen3", unranked(tag)
		return u
	}
	tags := []Unit{
		model(21, "0.6b", 200, 150),
		model(22, "1.7b", 120, 2),   // pulled two days ago
		model(23, "latest", 90, 90), // fetched last: the newest string, the name's latest
		model(24, "4b", 100, -1),    // never pulled
	}
	cases := []struct {
		name string
		cond Conditions
		want []string
		held []string
	}{
		{"keep the newest two by their fetch: no tag is ranked", Conditions{KeepNewest: 2}, []string{"1.7b", "0.6b"}, nil},
		{"the fetch date stands where a version's creation does", Conditions{OlderThanDays: 110}, []string{"1.7b", "0.6b"}, nil},
		{"the tag fetched last is the latest whatever its name", Conditions{NotDownloadedForDays: 30}, []string{"4b", "0.6b"}, []string{"latest"}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			ev, err := newEval(Spec{Conditions: c.cond}, NoFormat{}, now)
			if err != nil {
				t.Fatal(err)
			}
			sel, held := ev.Package(tags, nil, nil)
			var got, gotHeld []string
			for _, u := range sel {
				got = append(got, u.Version)
			}
			for _, h := range held {
				gotHeld = append(gotHeld, h.Version)
			}
			if !slices.Equal(got, c.want) || !slices.Equal(gotHeld, c.held) {
				t.Errorf("selected %v held %v, want %v and %v", got, gotHeld, c.want, c.held)
			}
		})
	}
}

// list adds an Ollama model list of the name whose children are models stored as blobs of the name (Q-OLL-8): each child's item is
// `_blobs/<child>` of size 2, its config and layers blob items of size 10.
func (g *cacheGraph) list(name, l string, children map[string][]string) {
	ls := g.manifest(name, dg(l))
	g.items[manifestPath(name, dg(l))] = cacheItem{size: 1}
	for c, blobs := range children {
		ls.children = append(ls.children, dg(c))
		ch := g.manifest(name, dg(c))
		g.items[blobPath(name, dg(c))] = cacheItem{size: 2}
		for _, b := range blobs {
			ch.blobs = append(ch.blobs, dg(b))
			g.items[blobPath(name, dg(b))] = cacheItem{size: 10}
		}
	}
}

func TestR_STOR_039_ARemovedOllamaTagTakesOnlyWhatNoOtherCachedTagReaches(t *testing.T) {
	const n = "library/qwen3"
	two := func() *cacheGraph {
		g := newCacheGraph(layoutOf(t, "ollama"))
		g.image(n, "m1", "c1", "template", "gguf1")
		g.image(n, "m2", "c2", "template", "gguf2")
		g.tag(1, n, "0.6b", "m1")
		g.tag(2, n, "1.7b", "m2")
		return g
	}
	t.Run("the model's manifest and the blobs no other model of the name names, and its row", func(t *testing.T) {
		g := two()
		r := g.removal(n, map[int64]bool{1: true})
		if want := itemPaths(n, []string{"m1"}, []string{"c1", "gguf1"}); !slices.Equal(r.entries, []int64{1}) || !slices.Equal(r.paths, want) {
			t.Errorf("entries %v paths %v, want [1] and %v", r.entries, r.paths, want)
		}
		if !slices.Equal(r.manifests, []digest{dg("m1")}) {
			t.Errorf("the rows that go: %v, want m1's", r.manifests)
		}
		if size, freed := g.size(n, dg("m1")), g.freed(n, 1); size != 31 || freed != 21 {
			t.Errorf("size %d freed %d, want the model's 31 and the 21 the removal takes", size, freed)
		}
	})
	t.Run("a list takes its children, stored as blobs, and their blobs", func(t *testing.T) {
		g := two()
		g.list(n, "multi", map[string][]string{"llamacpp": {"cl", "gguf3", "template"}, "mlx": {"cm", "tensor"}})
		g.tag(3, n, "multi", "multi")
		r := g.removal(n, map[int64]bool{3: true})
		want := itemPaths(n, []string{"multi"}, []string{"llamacpp", "mlx", "cl", "gguf3", "cm", "tensor"})
		if !slices.Equal(r.paths, want) {
			t.Errorf("paths %v, want %v (the template another model names stays)", r.paths, want)
		}
		if len(r.manifests) != 3 {
			t.Errorf("the rows that go: %d, want the list's and its two children's", len(r.manifests))
		}
		if size := g.size(n, dg("multi")); size != 1+2*2+5*10 {
			t.Errorf("the list holds %d bytes, want its manifest, its two children and their five blobs: 55", size)
		}
	})
	t.Run("a child another list names stays", func(t *testing.T) {
		g := two()
		g.list(n, "multi", map[string][]string{"llamacpp": {"cl", "gguf3"}})
		g.list(n, "multi2", map[string][]string{"llamacpp": {"cl", "gguf3"}})
		g.tag(3, n, "multi", "multi")
		g.tag(4, n, "multi-copy", "multi2")
		if r := g.removal(n, map[int64]bool{3: true}); !slices.Equal(r.paths, itemPaths(n, []string{"multi"}, nil)) {
			t.Errorf("paths %v, want the list's manifest alone", r.paths)
		}
	})
	t.Run("a row whose item the expiry took holds nothing", func(t *testing.T) {
		g := two()
		g.image(n, "expired", "gguf1")
		delete(g.items, manifestPath(n, dg("expired")))
		if r := g.removal(n, map[int64]bool{1: true}); !slices.Equal(r.paths, itemPaths(n, []string{"m1"}, []string{"c1", "gguf1"})) {
			t.Errorf("paths %v, want gguf1 with m1: no stored manifest names it", r.paths)
		}
	})
	t.Run("a tag shaped like an attachment is a tag like any other", func(t *testing.T) {
		g := two()
		subject := dg("m1")
		g.tag(9, n, attachmentPrefix+hex.EncodeToString(subject[:]), "m2")
		if r := g.removal(n, map[int64]bool{1: true}); !slices.Equal(r.entries, []int64{1}) {
			t.Errorf("entries %v, want the removed tag alone", r.entries)
		}
	})
}

func layoutOf(t *testing.T, format string) cacheLayout {
	t.Helper()
	l, ok := cacheLayoutFor(format)
	if !ok {
		t.Fatalf("no cache layout for %s", format)
	}
	return l
}
