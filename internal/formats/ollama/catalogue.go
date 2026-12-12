package ollama

import (
	"context"
	"crypto/sha256"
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
func (remoteAdapter) CatalogueCaps(context.Context, discover.Upstream) (discover.CatalogueCaps, error) {
	return discover.CatalogueCaps{
		Search: discover.SearchNone, SearchHint: discover.SearchHintNoSearch, LevelsReason: noLevels, Sizes: "perVersion",
	}, nil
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
	n, ok := FoldName(name)
	if !ok {
		return discover.PackageInfo{}, nil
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
