package ollama

import (
	"context"
	"crypto/sha256"
	"net/url"
	"strings"

	"github.com/guided-traffic/quader/internal/config"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/mirror/discover"
	"github.com/guided-traffic/quader/internal/observability"
)

// The upstream catalogue of a remote (remote-curation.md R-CUR-007, formats/ollama.md R-OLL-016, Q-OLL-13). No Ollama registry answers a
// search, a catalogue or a name's tags, so a name is looked up by its exact spelling: its versions are the tags the remote holds (held.go)
// and the one tag the lookup asks the upstream for, the filter where it is a tag and latest otherwise, each with the size of what its
// manifest names. Nothing is scraped from a web page.
//
//	Package(name, filter) ─▶ held tags (the data port) ∪ GET <name>/manifests/<filter or latest> (u.Document, nothing stored)
//	VersionProbe(name, tag) ─▶ GET <name>/manifests/<tag> ─▶ the probe of the tag (probe.go)

// The sentences of the declaration (formats.CatalogueDeclaration).
const (
	noSearch = "registry.ollama.ai and Hugging Face's Ollama view answer no search; enter a model's name, such as library/llama3.2"
	noLevels = "A name names its namespace and its model at once."
)

// lookedUpTag is the tag a lookup asks the upstream for when the filter is no tag.
const lookedUpTag = "latest"

var _ formats.Catalogue = remoteAdapter{}

// Bind binds the format to the Host a replica built (the composition root calls it once per Host). The catalogue reads the tags a remote
// holds through the data port, and its calls are handed an upstream and no Host.
func (f *Format) Bind(h formats.Host, _ *config.Config, _ *observability.Metrics) {
	if st, ok := h.FormatData(ID).(Store); ok && st != nil {
		f.port.Store(&portBox{st: st})
	}
}

// portBox holds the bound data port for an atomic pointer.
type portBox struct{ st Store }

// boundPort is the data port bound to the process, nil before Bind.
func (f *Format) boundPort() Store {
	if b := f.port.Load(); b != nil {
		return b.st
	}
	return nil
}

// CatalogueCaps implements [discover.Catalogue].
func (remoteAdapter) CatalogueCaps(_ context.Context, u discover.Upstream) (discover.CatalogueCaps, error) {
	caps := discover.CatalogueCaps{
		Search: discover.SearchNone, SearchHint: discover.SearchHintNoSearch, LevelsReason: noLevels, Sizes: "perVersion",
		Guide: discover.NameGuideOllama,
	}
	// The sites that list what the two presets serve (R-CUR-029): ollama.com's library, and Hugging Face's models with GGUF files.
	switch presetOf(u.Base()) {
	case presetOllama:
		caps.Sites = []discover.SiteSearch{{Kind: discover.SitePackages, URL: "https://ollama.com/search", Query: "q"}}
	case presetHuggingFace:
		caps.Sites = []discover.SiteSearch{{Kind: discover.SitePackages, URL: "https://huggingface.co/models?library=gguf", Query: "search"}}
	}
	return caps, nil
}

// The presets the catalogue tells apart (R-CUR-029).
const (
	presetOllama      = "ollama"
	presetHuggingFace = "huggingface-gguf"
)

// presetOf is the ID of the preset whose URL the upstream's is; "" for a registry without a preset.
func presetOf(base *url.URL) string {
	for _, p := range upstreamPresets() {
		if discover.SameUpstream(base, p.URL) {
			return p.ID
		}
	}
	return ""
}

// siteHosts are the hosts a name copied from a preset's site or command starts with: ollama.com's and the registry's, Hugging Face's
// hf.co of "Use this model".
func siteHosts(preset string) []string {
	switch preset {
	case presetOllama:
		return []string{"ollama.com/", "registry.ollama.ai/"}
	case presetHuggingFace:
		return []string{"hf.co/", "huggingface.co/"}
	}
	return nil
}

// lookupModel reads a name of the lookup in the shapes the upstream's site shows (R-CUR-029, Q-CUR-277): <namespace>/<model>; a model of
// Ollama's library by its name alone (llama3.2 is library/llama3.2); either with a tag after a colon, which the lookup asks for; and
// with the host the preset's command names in front (ollama run hf.co/<user>/<repo>:<tag>). Any other shape answers 400 validation_failed on
// /name.
func lookupModel(u discover.Upstream, name string) (n, tag string, err error) {
	name = strings.TrimSpace(name)
	for _, h := range siteHosts(presetOf(u.Base())) {
		if rest, ok := strings.CutPrefix(strings.ToLower(name), h); ok {
			name = name[len(name)-len(rest):]
			break
		}
	}
	if i := strings.LastIndex(name, ":"); i >= 0 {
		name, tag = name[:i], name[i+1:]
		if tag, ok := FoldTag(tag); ok {
			return lookupNamed(name, tag)
		}
		return "", "", modelShapeError()
	}
	return lookupNamed(name, "")
}

func lookupNamed(name, tag string) (string, string, error) {
	if !strings.Contains(name, "/") {
		name = "library/" + name
	}
	n, ok := FoldName(name)
	if !ok {
		return "", "", modelShapeError()
	}
	return n, tag, nil
}

func modelShapeError() error {
	return formats.NameShapeError("An Ollama lookup takes a model's name, for example llama3.2 or library/llama3.2, a namespace's model, for " +
		"example jmorgan/llama3.2, each with a tag after a colon where you want one, for example llama3.2:3b.")
}

// Search implements [discover.Catalogue]: no Ollama registry answers one.
func (remoteAdapter) Search(context.Context, discover.Upstream, discover.SearchQuery) (discover.SearchPage, error) {
	return discover.SearchPage{}, discover.ErrNotOffered
}

// Children implements [discover.Catalogue]: a name has no levels.
func (remoteAdapter) Children(context.Context, discover.Upstream, discover.LevelRequest) (discover.LevelPage, error) {
	return discover.LevelPage{}, discover.ErrNotOffered
}

// Package implements [discover.Catalogue]: the tags the remote holds of the name and the looked-up tag where the upstream has it. A name
// of which the remote holds nothing and whose looked-up tag the upstream does not have is not found.
func (a remoteAdapter) Package(ctx context.Context, u discover.Upstream, name string, rq discover.VersionsRequest) (discover.PackageInfo, error) {
	n, named, err := lookupModel(u, name)
	if err != nil {
		return discover.PackageInfo{}, err
	}
	facts := map[string]discover.VersionFacts{}
	if st, ider := a.f.boundPort(), repositoryOf(u); st != nil && ider != nil {
		held, err := heldVersions(ctx, st, ider.RepositoryID(), n)
		if err != nil {
			return discover.PackageInfo{}, err
		}
		facts = held
	}
	look := lookedUpTag
	if tag, ok := FoldTag(strings.TrimSpace(rq.Filter)); ok {
		look = tag
	} else if named != "" {
		look = named
	}
	if _, held := facts[look]; !held {
		m, found, err := upstreamTag(ctx, u, n, look)
		if err != nil {
			return discover.PackageInfo{}, err
		}
		if found {
			facts[look] = discover.VersionFacts{Version: look, Size: m.ContentSize(), Digest: m.Digest}
		}
	}
	if len(facts) == 0 {
		return discover.PackageInfo{}, nil
	}
	info := discover.PackageInfo{Found: true, Name: n}
	info.Versions, info.Total, info.Cursor, info.Done = discover.PageVersions(sortedVersions(facts), rq)
	return info, nil
}

// repositoryOf is the repository an upstream the product lends is for; nil for one that names none.
func repositoryOf(u discover.Upstream) discover.RepositoryIDer {
	ider, _ := u.(discover.RepositoryIDer)
	return ider
}

// upstreamTag reads a tag's manifest through u: the stored copy where the remote holds one, otherwise fetched without storing it. A
// manifest the reader refuses is no version of the name.
func upstreamTag(ctx context.Context, u discover.Upstream, name, tag string) (*Manifest, bool, error) {
	doc, found, err := u.Document(ctx, TagPath(name, tag), "")
	if err != nil || !found {
		return nil, false, err
	}
	fm, err := readFetched(name, doc, "")
	if err != nil {
		return nil, false, nil //nolint:nilerr // an upstream's manifest the reader refuses is no version, not a failure of the lookup
	}
	return fm.m, true, nil
}

// VersionProbe implements [formats.VersionProber] (remote-curation.md R-CUR-011): the probe of a tag, as a client's pull of it starts
// one (probe.go). A tag the upstream does not have is not there.
func (remoteAdapter) VersionProbe(ctx context.Context, u discover.Upstream, name, version string) (formats.Probe, bool, error) {
	n, ok := FoldName(name)
	tag, tagOK := FoldTag(version)
	if !ok || !tagOK {
		return formats.Probe{}, false, nil
	}
	doc, found, err := u.Document(ctx, TagPath(n, tag), "")
	if err != nil || !found {
		return formats.Probe{}, false, err
	}
	fm, err := readFetched(n, doc, "")
	if err != nil {
		return formats.Probe{}, false, nil //nolint:nilerr // a manifest the reader refuses names no version to download
	}
	return formats.Probe{
		Name: n, Version: tag, Files: probeFiles(n, fm.m), Document: formats.Path{Path: TagPath(n, tag)}, Digest: sha256.Sum256(doc),
	}, true, nil
}

// versionCanon is the format's version canon (R-CUR-006): a tag in lower case, as it is stored (R-OLL-002).
type versionCanon struct{}

// Canonical implements [formats.VersionCanon].
func (versionCanon) Canonical(v string) (string, bool) { return FoldTag(v) }
