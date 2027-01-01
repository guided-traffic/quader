package oci

import (
	"context"
	"sync"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/oci/manifest"
	"github.com/guided-traffic/quader/internal/formats/oci/rows"
	"github.com/guided-traffic/quader/internal/remotecuration/rules"
)

// The layers of a manifest that has the media types of an attachment under an image's config (signatures.md R-SIG-063). Their first bytes
// decide whether it is an attachment, which the signature gate and the image scanning pass, and they are read before it passes:
//
//   - a push reads them from the repository before its commit (readStoredLayers);
//   - a remote stores the manifest before its layers, so its row waits (oci_manifests.layers_unread), an artifact and an image. A request
//     for it reads the layers, and fetches the ones the repository lacks, before the image block (readBeforeServe) and the signature gate
//     (settleForGate) are asked;
//   - the job oci-describe reads the layers that came without a client: a mirror pass, a download in the background, a copy.
//
// A layer that cannot be read now leaves the row waiting, and both gates judge it as what it is then. A request stops at the first such
// layer; the job reads on, and a later layer that is an archive ends the wait.

// readStoredLayers reads the layers of a manifest that is about to be committed from the repository of the request.
func readStoredLayers(ctx context.Context, rq *formats.Request, name string, m *manifest.Manifest) manifest.Layers {
	if !waitsForLayers(m) {
		return manifest.LayersUnread
	}
	digests := make([]string, len(m.Layers))
	for i, l := range m.Layers {
		digests[i] = l.Digest
	}
	return readLayers(ctx, rq, name, digests, false)
}

// readLayers reads the heads of the layers from the repository of the request. With fetch a layer the repository lacks is fetched first, as
// the client's own request for it would be: decided by its path, with the right to fill the repository and within the caller's limits.
// The first layer that cannot be read ends it: the layers stay unread, and the gates judge the manifest as what it is then.
func readLayers(ctx context.Context, rq *formats.Request, name string, digests []string, fetch bool) manifest.Layers {
	ended := false
	return manifest.ReadLayers(len(digests), func(i int) (b []byte, read bool) {
		if ended {
			return nil, false
		}
		p := formats.Path{Path: BlobPath(name, digests[i])}
		if b, read = layerHead(ctx, rq, p); !read && fetch && fetchLayer(ctx, rq, name, p) == nil {
			b, read = layerHead(ctx, rq, p)
		}
		ended = !read
		return b, read
	})
}

// fetchLayer stores a layer a remote repository lacks, for nobody's response.
func fetchLayer(ctx context.Context, rq *formats.Request, name string, p formats.Path) error {
	target := formats.Target{Package: name, Path: p.Path, Actions: []formats.Action{formats.ActionRead}}
	if err := gateRemote(ctx, rq, target, func() error { return formats.Undelivered(rq, name, "", rules.KindArtifact) }); err != nil {
		return err
	}
	_, err := rq.Host.Remote().FetchOwn(ctx, rq, p, formats.Digests{}, 0)
	return err
}

// layerHead reads the first bytes of a stored layer; read is false for one the repository does not hold or cannot open now.
func layerHead(ctx context.Context, rq *formats.Request, p formats.Path) (b []byte, read bool) {
	it, found, err := rq.Host.Items().Stat(ctx, rq.RepoRef(), p)
	if err != nil || !found || it.Folder {
		return nil, false
	}
	if it.Size == 0 {
		return nil, true
	}
	r, err := rq.Host.Items().OpenRange(ctx, it, 0, min(it.Size, manifest.LayerHeadBytes))
	if err != nil {
		return nil, false
	}
	b, err = manifest.ReadLayerHead(r)
	return b, err == nil
}

// settleLayers reads the layers a stored manifest waits for, for the request of the context (layerReader), and records what it is. It does
// nothing for a manifest that does not wait, and leaves one waiting of which a layer cannot be read now. tried is false for a manifest the
// request tried before.
func settleLayers(ctx context.Context, name string, digest [32]byte) (tried bool, err error) {
	r, ok := ctx.Value(layerReaderKey{}).(*layerReader)
	if !ok || !r.first(rows.ManifestKey{Name: name, Digest: digest}) {
		return false, nil
	}
	st, err := storeOf(r.rq.Host)
	if err != nil {
		return false, err
	}
	repo := r.rq.RepoRef()
	digests, err := st.WaitingLayers(ctx, repo.ID, name, digest)
	if err != nil || len(digests) == 0 {
		return true, err
	}
	layers := readLayers(ctx, r.rq, name, digests, r.fetch)
	if layers == manifest.LayersUnread {
		return true, nil
	}
	return true, st.SettleLayers(ctx, repo.ID, name, digest, layers == manifest.LayersDocuments)
}

// readBeforeServe is what every read of a stored manifest runs before the image block is asked: the refusal of one that names a foreign
// layer, and the read of the layers a manifest waits for while the scanning is on. It asks the data port one statement for a manifest that
// does not wait.
func readBeforeServe(ctx context.Context, rq *formats.Request, name string, digest [32]byte) error {
	_, err := readServed(ctx, rq, name, digest)
	return err
}

// readServed is readBeforeServe with what the manifest's row said.
func readServed(ctx context.Context, rq *formats.Request, name string, digest [32]byte) (rows.ServeFacts, error) {
	facts, err := refuseForeignImage(ctx, rq, name, digest)
	if err != nil || !facts.LayersUnread || !rq.Host.Vulnerabilities().Enabled() {
		return facts, err
	}
	_, err = settleLayers(ctx, name, digest)
	return facts, err
}

// readDigestBeforeServe is readBeforeServe for a manifest a client asks a remote repository for by its digest. One whose signatures were
// never asked for, as what the fetch of another manifest's signatures stored, has their fetch queued before the signature gate judges it,
// which then waits for it (R-SIG-026).
func readDigestBeforeServe(ctx context.Context, rq *formats.Request, name string, digest [32]byte) error {
	facts, err := readServed(ctx, rq, name, digest)
	if err == nil && facts.SignaturesUnasked {
		askSignatures(ctx, rq, name, digest, false)
	}
	return err
}

// layerReader is the request whose manifest's layers may be read, and the manifests it tried. It travels with the context to the signature
// gate, which asks the format by the item alone: a remote's manifest by digest is stored and judged in one call of the engine.
type layerReader struct {
	rq    *formats.Request
	fetch bool // whether a layer the repository lacks is fetched
	mu    sync.Mutex
	tried map[rows.ManifestKey]bool
}

type layerReaderKey struct{}

// withLayerReader lets both gates of a read have the layers of the manifest read for the request, and with fetch fetched.
func withLayerReader(ctx context.Context, rq *formats.Request, fetch bool) context.Context {
	return context.WithValue(ctx, layerReaderKey{}, &layerReader{rq: rq, fetch: fetch, tried: map[rows.ManifestKey]bool{}})
}

// first reports whether the request tries the manifest for the first time.
func (r *layerReader) first(k rows.ManifestKey) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.tried[k] {
		return false
	}
	r.tried[k] = true
	return true
}

// settleForGate settles the waiting manifests among the facts for the request of the context and reports whether it tried one: a gate that
// waits for a signature asks again and again, and the request tries once. Without a request, as for a preview, nothing is read and the
// manifest is judged as an artifact.
func settleForGate(ctx context.Context, repoID int64, facts map[rows.ManifestKey]rows.GateFacts) (tried bool, err error) {
	r, ok := ctx.Value(layerReaderKey{}).(*layerReader)
	if !ok || r.rq.RepoRef().ID != repoID {
		return false, nil
	}
	for k, f := range facts {
		if !f.LayersUnread {
			continue
		}
		ran, err := settleLayers(ctx, k.Name, k.Digest)
		if err != nil {
			return tried, err
		}
		tried = tried || ran
	}
	return tried, nil
}
