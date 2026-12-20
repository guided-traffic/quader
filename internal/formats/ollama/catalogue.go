package ollama

import (
	"context"
	"crypto/sha256"
	"errors"
	"net/url"
	"slices"
	"strings"

	"github.com/guided-traffic/quader/internal/config"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/mirror/discover"
	"github.com/guided-traffic/quader/internal/observability"
)

// The upstream catalogue of a remote (remote-curation.md R-CUR-007, formats/ollama.md R-OLL-016, Q-OLL-13). No Ollama registry answers a
// search, a catalogue or a name's tags. A name without a tag is looked up at the preset `ollama` on ollama.com's tags page of the model
// (library.go, Q-OLL-65), and elsewhere, or where that page lists nothing, by the manifest of latest (Q-OLL-30); a name with a tag by that
// tag's manifest alone. Its versions are the tags the remote holds (held.go), the tags the page lists and the tag asked for. A size is
// read from a manifest only: a listed tag whose manifest the lookup does not read has none. A cloud model is flagged and has no size
// (cloud.go, Q-OLL-66).
//
//	Package(name)          ─▶ held tags ∪ GET ollama.com/<name>/tags ─▶ the listed tags; latest and the cloud-named ones read
//	                          └▶ no page, or no tag on it: GET <name>/manifests/latest (u.Document, nothing stored)
//	Package(name:tag)      ─▶ held tags ∪ GET <name>/manifests/<tag>
//	a model of no layer    ─▶ GET <name>/blobs/<config> ─▶ remote_host: the flag cloud, no size
//	VersionProbe(name, tag) ─▶ GET <name>/manifests/<tag> ─▶ the probe of the tag (probe.go)

// The sentences of the declaration (formats.CatalogueDeclaration).
const (
	noSearch = "registry.ollama.ai and Hugging Face's Ollama view answer no search; enter a model's name, such as library/llama3.2"
	noLevels = "A name names its namespace and its model at once."
)

// lookedUpTag is the tag a lookup asks the upstream for when neither the name nor the filter names one.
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
		caps.Sites = []discover.SiteSearch{{Kind: discover.SitePackages, URL: "https://" + libraryHost + "/search", Query: "q"}}
		// The tags page of a model is read there (Q-OLL-65): the preset's catalogue host, which receives no credential.
		caps.Hosts = []string{libraryHost}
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
// with the host the preset's command names in front (ollama run hf.co/<user>/<repo>:<tag>). Any other shape answers 422 validation_failed on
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

// Package implements [discover.Catalogue]: the tags the remote holds of the name, the tags ollama.com lists of it, and the tag asked for
// where the upstream has it. A name of which none of them is found is not found.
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
	smallHeld := stubSized(facts)
	var listed []string
	if named == "" && presetOf(u.Base()) == presetOllama {
		listed = listedTags(ctx, u, n)
	}
	if look, ok := askedTag(named, rq.Filter, listed); ok {
		if _, held := facts[look]; !held {
			v, found, err := tagFacts(ctx, u, n, look)
			if refused, ok := refusedTag(look, err); ok && named == "" && len(facts)+len(listed) > 0 {
				v, found, err = refused, true, nil // one tag of a list: its row says so, and the others stay
			}
			if err != nil {
				return discover.PackageInfo{}, err
			}
			if found {
				facts[look] = v
			}
		}
	}
	for _, tag := range listed {
		if _, known := facts[tag]; !known {
			facts[tag] = discover.VersionFacts{Version: tag}
		}
	}
	readMarks(ctx, u, n, facts, append(cloudListed(facts, listed), smallHeld...))
	if len(facts) == 0 {
		return discover.PackageInfo{}, nil
	}
	info := discover.PackageInfo{Found: true, Name: n}
	info.Versions, info.Total, info.Cursor, info.Done = discover.PageVersions(sortedVersions(facts), rq)
	return info, nil
}

// askedTag is the tag whose manifest the lookup reads for its size: the tag typed after the name, else the filter where it is a tag, else
// latest. Where ollama.com listed the name's tags, only a tag it lists is asked: the page answers already that another is not there.
func askedTag(named, filter string, listed []string) (string, bool) {
	look := lookedUpTag
	if named != "" {
		look = named
	} else if tag, ok := FoldTag(strings.TrimSpace(filter)); ok {
		look = tag
	}
	return look, len(listed) == 0 || slices.Contains(listed, look)
}

// maxMarksRead bounds the tags a lookup reads beyond the one it asks for, to mark a cloud model (Q-OLL-66).
const maxMarksRead = 4

// stubSized are the tags among the held ones, in byte order, small enough to be no more than a config: a cloud model's stub, or a tiny
// model.
func stubSized(held map[string]discover.VersionFacts) []string {
	var out []string
	for tag, v := range held {
		if v.Size > 0 && v.Size <= maxConfigBytes {
			out = append(out, tag)
		}
	}
	slices.Sort(out)
	return out
}

// cloudListed are the tags ollama.com lists that it names as cloud models and whose manifest the lookup has not read.
func cloudListed(facts map[string]discover.VersionFacts, listed []string) []string {
	var out []string
	for _, tag := range listed {
		if cloudNamed(tag) && facts[tag].Digest == "" {
			out = append(out, tag)
		}
	}
	return out
}

// readMarks reads, of at most maxMarksRead of the tags, the manifest and, of a model of no layer, the config, to flag a cloud model
// (Q-OLL-66): the listed tags ollama.com names as cloud models, then the held tags small enough to be a stub, whose stored manifest
// costs no request. A tag whose manifest is refused says so; one that cannot be read keeps what the lookup knows of it. Nothing here
// fails the lookup.
func readMarks(ctx context.Context, u discover.Upstream, name string, facts map[string]discover.VersionFacts, tags []string) {
	for _, tag := range tags[:min(len(tags), maxMarksRead)] {
		v, found, err := tagFacts(ctx, u, name, tag)
		if refused, ok := refusedTag(tag, err); ok {
			v, found, err = refused, true, nil
		}
		if err == nil && found {
			facts[tag] = v
		}
	}
}

// refusedTag is a tag whose manifest the reader refuses, with the reason; ok is false for any other error, and for none (Q-OLL-72).
func refusedTag(tag string, err error) (discover.VersionFacts, bool) {
	if !errors.Is(err, errRefused) {
		return discover.VersionFacts{}, false
	}
	why := err.Error()
	if e, ok := errs.As(err); ok {
		why = e.Detail
	}
	return discover.VersionFacts{Version: tag, Refused: why}, true
}

// tagFacts are the facts of a tag read from its manifest through u (the stored copy where the remote holds one): its digest and the
// size of what it names; a model of no layer has no size, and is flagged cloud where its config names the host it runs at.
func tagFacts(ctx context.Context, u discover.Upstream, name, tag string) (discover.VersionFacts, bool, error) {
	m, found, err := upstreamTag(ctx, u, name, tag)
	if err != nil || !found {
		return discover.VersionFacts{}, false, err
	}
	v := discover.VersionFacts{Version: tag, Size: m.ContentSize(), Digest: m.Digest}
	if !m.IsList() && len(m.Layers) == 0 {
		v.Size = 0
		if runsRemotely(ctx, u, name, m) {
			v.Flags = []string{flagCloud}
		}
	}
	return v, true, nil
}

// repositoryOf is the repository an upstream the product lends is for; nil for one that names none.
func repositoryOf(u discover.Upstream) discover.RepositoryIDer {
	ider, _ := u.(discover.RepositoryIDer)
	return ider
}

// upstreamTag reads a tag's manifest through u: the stored copy where the remote holds one, otherwise fetched without storing it. A
// manifest the reader refuses is an error with errRefused as its cause: the tag is there, and Quader does not take it (Q-OLL-72).
func upstreamTag(ctx context.Context, u discover.Upstream, name, tag string) (*Manifest, bool, error) {
	doc, found, err := u.Document(ctx, TagPath(name, tag), "")
	if err != nil || !found {
		return nil, false, err
	}
	fm, err := readFetched(name, doc, "")
	if err != nil {
		return nil, false, err
	}
	return fm.m, true, nil
}

// VersionProbe implements [formats.VersionProber] (remote-curation.md R-CUR-011): the probe of a tag, as a client's pull of it starts
// one (probe.go). A tag the upstream does not have is not there; one whose manifest the reader refuses fails with the reason.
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
		return formats.Probe{}, false, err
	}
	return formats.Probe{
		Name: n, Version: tag, Files: probeFiles(n, fm.m), Document: formats.Path{Path: TagPath(n, tag)}, Digest: sha256.Sum256(doc),
	}, true, nil
}

// versionCanon is the format's version canon (R-CUR-006): a tag in lower case, as it is stored (R-OLL-002).
type versionCanon struct{}

// Canonical implements [formats.VersionCanon].
func (versionCanon) Canonical(v string) (string, bool) { return FoldTag(v) }
