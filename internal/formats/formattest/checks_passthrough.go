package formattest

import (
	"bytes"
	"context"
	"net/http"
	"sync"

	"github.com/guided-traffic/quader/internal/formats"
)

// CheckPassThrough is check 32 (repositories-and-proxy.md R-REPO-044), for a format that declares catalog.Facts.PassThrough: the
// Delivery fixture's PassArtifact, or its Artifact when it names none, asked of a remote repository with cache.storeArtifacts false over an engine that streams the upstream's
// bytes and stores nothing, as the remote engine passes an artifact through, answers 200 with exactly those bytes; the format reads no
// stored copy of the file after the engine answered (Remote().Cached) and stores none itself. The fixture's seed is not run: a remote
// that passes through starts with nothing stored. A format that does not declare pass-through is skipped with that reason. In process,
// the fixture's file, milliseconds.
const CheckPassThrough Check = 32

// passRemote is the remote engine of check 32 over the fixture's upstream: Artifact streams the upstream's file and stores nothing, and
// Cached never finds one; it notes what it streamed and whether the format asked the cache tier after the engine's answer.
type passRemote struct {
	*MemRemote

	mu       sync.Mutex
	answered bool
	streamed []byte
	// readAfter is the path of a Cached call after Artifact answered: a format that reads the stored copy back.
	readAfter string
}

func (p *passRemote) Artifact(ctx context.Context, rq *formats.Request, path formats.Path, d formats.Digests, w http.ResponseWriter) error {
	err := p.MemRemote.Artifact(ctx, rq, path, d, w)
	p.mu.Lock()
	defer p.mu.Unlock()
	if err == nil {
		p.answered, p.streamed = true, p.Artifacts[path.Path]
	}
	return err
}

func (p *passRemote) Cached(_ context.Context, _ *formats.Request, path formats.Path) (formats.Item, bool, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.answered && p.readAfter == "" {
		p.readAfter = path.Path
	}
	return formats.Item{}, false, nil
}

// passThrough is check 32.
func (r *run) passThrough() {
	if !r.d.PassThrough {
		r.res.Skipped = "the format does not declare pass-through (catalog.Facts.PassThrough): its remote repositories store every artifact"
		return
	}
	fx := r.fx.Delivery
	if fx == nil || fx.Remote == nil || fx.Artifact == "" {
		r.failf("%s: the format declares pass-through and has no Delivery fixture with Remote and Artifact to pass through", CheckPassThrough)
		return
	}
	file := fx.Artifact
	if fx.PassArtifact != "" {
		file = fx.PassArtifact
	}
	o := r.hostOptions()
	o.Class, o.RemoteURL = formats.Remote, fx.Upstream
	if o.RemoteURL == "" {
		o.RemoteURL = "https://upstream.kit.test/"
	}
	o.Document = map[string]any{"cache": map[string]any{"storeArtifacts": false}}
	eng := &passRemote{MemRemote: fx.Remote()}
	o.Remote = eng
	h := NewHost(r.f, o)
	if s, ok := h.Repo().Remote(); !ok || s.Cache.StoreArtifacts {
		r.failf("%s: the kit's remote repository was not built with cache.storeArtifacts false", CheckPassThrough)
		return
	}
	rq, err := h.NewRequest(context.Background(), http.MethodGet, file, nil)
	if err != nil {
		r.failf("%s: the Delivery fixture's path %s matches no route: %v", CheckPassThrough, file, err)
		return
	}
	resp := h.ServeRequest(rq, false)
	eng.mu.Lock()
	answered, streamed, readAfter := eng.answered, eng.streamed, eng.readAfter
	eng.mu.Unlock()
	switch {
	case !answered:
		r.failf("%s: %s, asked of a remote that stores nothing, answered %d without asking the remote engine for the file: %s",
			CheckPassThrough, file, resp.Code, snippet(resp.Body.String()))
	case resp.Code != http.StatusOK || !bytes.Equal(resp.Body.Bytes(), streamed):
		r.failf("%s: %s answered %d with %d bytes; the engine passed the upstream's %d bytes through and the format answers them as they are",
			CheckPassThrough, file, resp.Code, resp.Body.Len(), len(streamed))
	case readAfter != "":
		r.failf("%s: after the engine answered %s, the format read a stored copy of %s, which a remote that passes through does not keep",
			CheckPassThrough, file, readAfter)
	}
	if n := h.liveItems(); len(n) > 0 {
		r.failf("%s: passing %s through stored %v; a remote that passes through stores no item", CheckPassThrough, file, n)
	}
}

// liveItems are the paths of the items the Host holds that are not removed.
func (h *Host) liveItems() []string {
	h.mu.Lock()
	defer h.mu.Unlock()
	var out []string
	for p, rec := range h.items {
		if !rec.removed {
			out = append(out, p)
		}
	}
	return out
}
