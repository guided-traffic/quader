package ollama

import (
	"context"
	"net/http"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/untrusted"
	"github.com/guided-traffic/quader/internal/mirror/discover"
)

// The probes of the format (repositories-and-proxy.md R-REPO-065, R-OLL-016): the manifest of a tag, by GET or HEAD, names one version
// without fetching its content, the config and the layers; Ollama pulls a tag's manifest first, so the background download of what it
// names has begun before the client asks for the blobs. A list's content is its children, which a client fetches as blobs, and every
// child's config and layers, so that a second pull under the malware switch finds them checked (R-MAL-017's reasoning).

// probes are the format's declaration of its probes (formats.Descriptor.Probes).
func probes() []formats.ProbeRoute {
	return []formats.ProbeRoute{
		{Route: routeManifestGetTag, Method: http.MethodGet, What: "the manifest of a tag"},
		{Route: routeManifestGetTag, Method: http.MethodHead, What: "a HEAD of the manifest of a tag"},
	}
}

// probeFiles are the files of a tag's manifest: the manifest under its digest, and what it names, a model's config and layers or a
// list's children.
func probeFiles(name string, m *Manifest) []formats.Path {
	out := []formats.Path{{Path: ManifestPath(name, m.Digest)}}
	for _, d := range m.Blobs() {
		out = append(out, formats.Path{Path: BlobPath(name, d.Digest)})
	}
	seen := map[[32]byte]bool{}
	for _, c := range m.Children {
		if !seen[c.Sum] {
			seen[c.Sum] = true
			out = append(out, formats.Path{Path: BlobPath(name, c.Digest)})
		}
	}
	return out
}

// probeTag tells the host of the probe of a tag whose manifest the request was answered with. A manifest the reader refuses is no probe,
// and one the replica has no room to read now is none yet: the next request asks again.
func probeTag(ctx context.Context, rq *formats.Request, name, tag string, digest [32]byte, body []byte, mediaType string) {
	fm, err := readFetched(ctx, name, body, mediaType)
	if err != nil {
		return
	}
	rq.Host.Remote().Probed(ctx, rq, formats.Probe{
		Name: name, Version: tag, Files: probeFiles(name, fm.m), Document: formats.Path{Path: TagPath(name, tag)}, Digest: digest,
	})
}

// ProbeContent implements [formats.RemoteAdapter] (R-REPO-065, R-OLL-016): the files of the probe, and below the manifest among them
// what it names, read through u (u.Artifact stores what it reads): a model's config and layers; a list's children, each read as the
// blob a client fetches it as, and each child's config and layers. Each item carries its size, a manifest's and a child's the length
// read, a config's and a layer's the one its manifest names, so a queue row's run knows its total before its files begin
// (remote-curation.md Q-CUR-338). The content is cut at formats.ProbeFilesListed files.
func (remoteAdapter) ProbeContent(ctx context.Context, u discover.Upstream, p formats.Probe) ([]discover.Item, error) {
	b := &probeBuilder{version: p.Version, at: map[string]int{}, children: map[string]bool{}}
	for _, f := range p.Files {
		b.add(f.Path, 0)
	}
	for i := 0; i < len(b.items) && len(b.items) < formats.ProbeFilesListed; i++ {
		path := b.items[i].Path
		name, kind, _, ok := splitLayout(path)
		if !ok || (kind != dirManifests && !b.children[path]) {
			continue
		}
		body, found, err := u.Artifact(ctx, path, MaxManifestBytes)
		if err != nil {
			return nil, err
		}
		if !found || body == nil {
			continue // gone upstream, or too large to be a manifest: nothing below it can be found
		}
		b.add(path, int64(len(body)))
		mt := ""
		if kind == dirBlobs {
			mt = TypeModel // a list's child is a model (Q-OLL-8)
		}
		fm, err := readFetched(ctx, name, body, mt)
		if untrusted.NoRoom(err) {
			return nil, err
		}
		if err != nil {
			continue
		}
		for _, d := range fm.m.Blobs() {
			b.add(BlobPath(name, d.Digest), d.Size)
		}
		for _, c := range fm.m.Children {
			b.add(BlobPath(name, c.Digest), 0) // a list names no child's size: the child's length is read when it is
		}
		for _, c := range fm.m.Children {
			b.children[BlobPath(name, c.Digest)] = true
		}
	}
	return b.items[:min(len(b.items), formats.ProbeFilesListed)], nil
}

// probeBuilder collects the items of a probe's content, each path once.
type probeBuilder struct {
	version string
	items   []discover.Item
	// at is the index of each path's item.
	at map[string]int
	// children are the blob paths that are a list's children, read as models.
	children map[string]bool
}

// add adds a path once; a size learned later fills an item that had none.
func (b *probeBuilder) add(path string, size int64) {
	if i, ok := b.at[path]; ok {
		if b.items[i].Size == 0 {
			b.items[i].Size = max(size, 0)
		}
		return
	}
	b.at[path] = len(b.items)
	b.items = append(b.items, discover.Item{Path: path, Version: b.version, Size: max(size, 0)})
}
