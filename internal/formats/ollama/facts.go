package ollama

import (
	"context"
	"crypto/sha256"
	"net/http"
	"slices"
	"strings"

	"github.com/guided-traffic/quader/internal/formats/untrusted"
	"github.com/guided-traffic/quader/internal/mirror/discover"
)

// What a lookup says of each tag (formats/ollama.md R-OLL-016, Q-OLL-73, Q-OLL-74): its size, the formats it holds, the context window
// and the inputs. A fact comes from the most exact place the lookup has read, and nothing is guessed: not from a tag's name, and not from
// a mark that is missing.
//
//	                        size                     format
//	manifest, read or held  exact (config + layers)  runner and format, else the layers' media types
//	list, read or held      the sum of its children  each child's runner and format
//	the page's row          rounded (SizeApprox)     MLX, where the row carries the mark
//
// Two tags whose manifests are the same (the page cuts the digest to 12 digits) share what one of them tells, and so do a list's child
// and the tag whose manifest it is. What remains unknown is read while the budget of maxReads lasts: the tags ollama.com names as cloud
// models, the held stubs, the children of a list, then the tags without a mark.

// The formats of a build as the catalogue names them (discover.Build). mlx is a model in safetensors that Ollama's mlx runner runs; a
// model in safetensors that names no such runner (an image model) is safetensors.
const (
	buildGGUF        = "gguf"
	buildMLX         = "mlx"
	buildSafetensors = "safetensors"
)

// The words of a manifest and of a list's child that say the format, and the layers' media types that do where it says none.
const (
	runnerMLX         = "mlx"
	formatGGUF        = "gguf"
	formatSafetensors = "safetensors"
	mediaModel        = "application/vnd.ollama.image.model"
	mediaTensor       = "application/vnd.ollama.image.tensor"
)

// maxReads bounds what a lookup reads beyond the page and the tag it asks for (Q-OLL-67): a tag's manifest, with the config of a model of
// no layer, or the manifest of a list's child.
const maxReads = 4

// maxHeldRead bounds the held tags whose stored manifest a lookup reads for the format: the tags of one page of the catalogue.
const maxHeldRead = 100

// cutDigits are the digits of a manifest's digest the tags page shows.
const cutDigits = 12

// cutOf is the digest as the tags page writes it: the first 12 hexadecimal digits.
func cutOf(digest string) string {
	hex := strings.TrimPrefix(digest, "sha256:")
	return hex[:min(len(hex), cutDigits)]
}

// namedFormat is the format a runner and a format name; "" where they name none Quader knows.
func namedFormat(runner, format string) string {
	switch {
	case strings.EqualFold(format, formatGGUF):
		return buildGGUF
	case strings.EqualFold(format, formatSafetensors) && strings.EqualFold(runner, runnerMLX):
		return buildMLX
	case strings.EqualFold(format, formatSafetensors):
		return buildSafetensors
	}
	return ""
}

// formatOf is the format of a model: what its manifest names, else what its layers are.
func formatOf(m *Manifest) string {
	if f := namedFormat(m.Runner, m.Format); f != "" {
		return f
	}
	for _, l := range m.Layers {
		switch l.MediaType {
		case mediaModel:
			return buildGGUF
		case mediaTensor:
			return buildSafetensors
		}
	}
	return ""
}

// modelFacts are what a manifest tells, whatever tag names it.
type modelFacts struct {
	// size is the exact sum of a model's config and layers, 0 where it is not known.
	size   int64
	format string
	// children are a list's.
	children []Child
	cloud    bool
}

// tagFacts are what the lookup knows of a tag itself.
type tagFacts struct {
	// digest is the manifest's, "" for a tag whose manifest was neither read nor is held.
	digest string
	// read says that this lookup read the manifest through the upstream; refused is why the reader refused it (Q-OLL-72).
	read    bool
	refused string
	// row is the tag's row of ollama.com's page, the zero value without one.
	row pageTag
}

// tagLookup is one lookup of a name at an upstream.
type tagLookup struct {
	u    discover.Upstream
	name string
	tags map[string]*tagFacts
	// order are the tags as they were met: the page's order, then the held ones.
	order []string
	// models are the facts of the manifests, by cutOf of the digest.
	models map[string]*modelFacts
	// left are the reads the budget still allows.
	left int
}

func newTagLookup(u discover.Upstream, name string) *tagLookup {
	return &tagLookup{u: u, name: name, tags: map[string]*tagFacts{}, models: map[string]*modelFacts{}, left: maxReads}
}

// tag is the state of a tag, made where the lookup meets it first.
func (l *tagLookup) tag(tag string) *tagFacts {
	t, ok := l.tags[tag]
	if !ok {
		t = &tagFacts{}
		l.tags[tag] = t
		l.order = append(l.order, tag)
	}
	return t
}

// cut is the cut digest of a tag's manifest: of the digest where the manifest is known, else the page's; "" where neither tells.
func (t *tagFacts) cut() string {
	if t.digest != "" {
		return cutOf(t.digest)
	}
	return t.row.Cut
}

// model is what is known of a tag's manifest, nil for nothing.
func (l *tagLookup) model(tag string) *modelFacts { return l.models[l.tags[tag].cut()] }

// listed takes the rows of the tags page.
func (l *tagLookup) listed(rows []pageTag) {
	for _, r := range rows {
		l.tag(r.Tag).row = r
	}
}

// held takes the tags the remote holds, with the sizes the database knows, and reads the stored manifests for the rest: no request.
func (l *tagLookup) held(ctx context.Context, st RemoteStore, repoID int64) error {
	held, err := st.HeldTags(ctx, repoID, l.name, maxHeld)
	if err != nil {
		return err
	}
	for i, h := range held {
		digest := DigestText(h.Digest)
		l.tag(h.Tag).digest = digest
		if l.models[cutOf(digest)] != nil {
			continue
		}
		l.models[cutOf(digest)] = &modelFacts{size: h.ContentSize}
		if i < maxHeldRead {
			if doc, found, err := discover.Held(ctx, l.u, TagPath(l.name, h.Tag), ""); err == nil && found && sha256.Sum256(doc) == h.Digest {
				fm, err := readFetched(ctx, l.name, doc, "")
				if untrusted.NoRoom(err) {
					return err
				}
				if err == nil {
					l.learn(fm.m)
				}
			}
		}
		for _, c := range h.Children {
			k := l.child(cutOf(DigestText(c.Digest)))
			k.size = c.ContentSize
		}
	}
	return nil
}

// child is what is known of a child's manifest, made where the lookup meets it first.
func (l *tagLookup) child(cut string) *modelFacts {
	k, ok := l.models[cut]
	if !ok {
		k = &modelFacts{}
		l.models[cut] = k
	}
	return k
}

// learn keeps what a manifest tells, and of a list what it says of its children.
func (l *tagLookup) learn(m *Manifest) *modelFacts {
	k := l.child(cutOf(m.Digest))
	if m.IsList() {
		k.children = m.Children
		for _, c := range m.Children {
			if ck := l.child(cutOf(c.Digest)); ck.format == "" {
				ck.format = namedFormat(c.Runner, c.Format)
			}
		}
		return k
	}
	k.size, k.format = m.ContentSize(), formatOf(m)
	if len(m.Layers) == 0 {
		k.size, k.format = 0, "" // a cloud model's stub, or a model of nothing: no size stands for its config
	}
	return k
}

// readTag reads a tag's manifest through the upstream (the stored copy where the remote holds one) and, of a model of no layer, its
// config for the cloud mark. found is false for a tag the upstream does not have; a manifest the reader refuses is the error.
func (l *tagLookup) readTag(ctx context.Context, tag string) (found bool, err error) {
	m, found, err := upstreamTag(ctx, l.u, l.name, tag)
	if err != nil || !found {
		return false, err
	}
	t := l.tag(tag)
	t.digest, t.read = m.Digest, true
	l.learn(m).cloud = runsRemotely(ctx, l.u, l.name, m)
	return true, nil
}

// spend takes one read of the budget.
func (l *tagLookup) spend() bool {
	if l.left == 0 {
		return false
	}
	l.left--
	return true
}

// shown are the tags the lookup's filter keeps, as the answer does (discover.FilterVersions): nothing is read for another.
func (l *tagLookup) shown(filter string) []string {
	f := strings.ToLower(strings.TrimSpace(filter))
	return slices.DeleteFunc(slices.Clone(l.order), func(tag string) bool { return !strings.Contains(tag, f) })
}

// complete reads what the budget allows of what the lookup does not know yet of the tags shown. A tag that cannot be read keeps what is
// known of it, and one whose manifest is refused says so. The lookup fails with the memory guard's refusal alone, which says nothing of a
// tag.
func (l *tagLookup) complete(ctx context.Context, filter string) error {
	tags := l.shown(filter)
	for _, tag := range tags {
		if cloudNamed(tag) && l.tags[tag].digest == "" && l.model(tag) == nil {
			if err := l.try(ctx, tag); err != nil {
				return err
			}
		}
	}
	if err := l.stubs(ctx, tags); err != nil {
		return err
	}
	if err := l.children(ctx, tags); err != nil {
		return err
	}
	for _, tag := range tags {
		if t := l.tags[tag]; t.digest == "" && l.model(tag) == nil && !t.row.MLX && !cloudNamed(tag) {
			if err := l.try(ctx, tag); err != nil {
				return err
			}
		}
	}
	return nil
}

// try reads a tag within the budget; the error is the memory guard's alone.
func (l *tagLookup) try(ctx context.Context, tag string) error {
	if !l.spend() {
		return nil
	}
	_, err := l.readTag(ctx, tag)
	if untrusted.NoRoom(err) {
		return err
	}
	if why, ok := refusedWhy(err); ok {
		l.tags[tag].refused = why
	}
	return nil
}

// stubs reads the held tags of a model of no size for the cloud mark: their stored manifest costs no request, their config does.
func (l *tagLookup) stubs(ctx context.Context, tags []string) error {
	for _, tag := range tags {
		t, k := l.tags[tag], l.model(tag)
		if t.digest != "" && !t.read && k != nil && !k.cloud && k.format == "" && len(k.children) == 0 && k.size <= maxConfigBytes {
			if err := l.try(ctx, tag); err != nil {
				return err
			}
		}
	}
	return nil
}

// children reads the manifests of a list's children whose size nothing told, as Ollama fetches them: as blobs of the name (Q-OLL-8). The
// registry answers them for the size of the manifest, not of the model.
func (l *tagLookup) children(ctx context.Context, tags []string) error {
	for _, tag := range tags {
		k := l.model(tag)
		if k == nil {
			continue
		}
		for _, c := range k.children {
			if l.child(cutOf(c.Digest)).size > 0 {
				continue
			}
			if !l.spend() {
				return nil
			}
			res, err := l.u.Get(ctx, registryURL(l.u.Base(), l.name, "/"+wordBlobs+"/"+c.Digest), "", MaxManifestBytes)
			if err != nil || res == nil || res.Status != http.StatusOK || sha256.Sum256(res.Body) != c.Sum {
				continue
			}
			m, err := parseCharged(ctx, res.Body, TypeModel)
			if untrusted.NoRoom(err) {
				return err
			}
			if err == nil {
				l.learn(m)
			}
		}
	}
	return nil
}

// versions are the facts of every tag, newest first by the format's order of tags (view.go Compare), as the catalogue answers versions.
func (l *tagLookup) versions() []discover.VersionFacts {
	out := make([]discover.VersionFacts, 0, len(l.tags))
	for _, tag := range l.order {
		out = append(out, l.version(tag))
	}
	slices.SortFunc(out, func(a, b discover.VersionFacts) int { return strings.Compare(b.Version, a.Version) })
	return out
}

// version are the facts of one tag.
func (l *tagLookup) version(tag string) discover.VersionFacts {
	t, k := l.tags[tag], l.model(tag)
	v := discover.VersionFacts{Version: tag, Digest: t.digest, ContextWindow: t.row.Context, Inputs: slices.Clone(t.row.Inputs)}
	switch {
	case t.refused != "":
		v.Refused = t.refused
		return v
	case k == nil:
	case k.cloud:
		v.Flags = []string{flagCloud}
		return v
	case len(k.children) > 0:
		v.Size, v.Builds = l.list(k.children)
	default:
		v.Size = k.size
		format := k.format
		if t.row.MLX { // the page's mark is ollama.com's word that the mlx runner runs it, where the manifest names no runner
			format = buildMLX
		}
		if format != "" {
			v.Builds = []discover.Build{{Format: format, Size: k.size}}
		}
	}
	if v.Size == 0 {
		v.SizeApprox = t.row.Size
	}
	if len(v.Builds) == 0 && t.row.MLX {
		v.Builds = []discover.Build{{Format: buildMLX}}
	}
	return v
}

// list are the builds of a list's children and the sum of their sizes, which is what a download into the cache stores, so a child named
// twice counts once; the sum is 0 while one of them is not known.
func (l *tagLookup) list(children []Child) (int64, []discover.Build) {
	var sum int64
	whole := true
	builds := make([]discover.Build, 0, len(children))
	counted := make(map[[32]byte]bool, len(children))
	for _, c := range children {
		k := l.child(cutOf(c.Digest))
		builds = append(builds, discover.Build{Format: k.format, Size: k.size})
		if !counted[c.Sum] {
			counted[c.Sum] = true
			sum = addSize(sum, k.size)
		}
		whole = whole && k.size > 0
	}
	if !whole {
		sum = 0
	}
	return sum, builds
}
