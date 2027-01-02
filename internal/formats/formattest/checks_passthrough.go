package formattest

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"maps"
	"net/http"
	"sync"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
)

// CheckPassThrough is check 32 (repositories-and-proxy.md R-REPO-044), for a format that declares catalog.Facts.PassThrough: the
// Delivery fixture's PassArtifact, or its Artifact when it names none, asked of a remote repository with cache.storeArtifacts false over
// an engine that stores no artifact, answers 200 with exactly the upstream's bytes. The engine runs what the remote engine runs for a file
// it passes through: the format's gate, the digests it is held to and the format's fill check, over what the fixture's seed stored (the
// documents a remote keeps and their rows, never the file asked for); a file the format has it fetch for itself goes the same way and is
// stored as little. The format reads no stored copy of the file after the engine answered (Remote().Cached) and stores none itself. A
// format that does not declare pass-through is skipped with that reason. In process, the fixture's file, milliseconds.
const CheckPassThrough Check = 32

// passRemote is the remote engine of check 32 over the fixture's upstream: it checks a file as the engine does, streams it and stores
// nothing, and Cached never finds one; it notes what it streamed, the first step that refused a file, and whether the format asked the
// cache tier after the engine's answer.
type passRemote struct {
	*MemRemote
	r  *run
	h  *Host
	rc formats.RemoteContext

	mu       sync.Mutex
	answered bool
	streamed []byte
	// refused is the first step that refused a file, with the file and the reason, "" for none.
	refused string
	// readAfter is the path of a Cached call after Artifact answered: a format that reads the stored copy back.
	readAfter string
}

func (p *passRemote) Artifact(ctx context.Context, rq *formats.Request, path formats.Path, d formats.Digests, w http.ResponseWriter) error {
	if err := p.admit(ctx, rq, path, d); err != nil {
		return err
	}
	err := p.MemRemote.Artifact(ctx, rq, path, d, w)
	p.mu.Lock()
	defer p.mu.Unlock()
	if err == nil {
		p.answered, p.streamed = true, p.Artifacts[path.Path]
	}
	return err
}

// FetchOwn is Artifact for the format itself: the same steps, and no answer to the client.
func (p *passRemote) FetchOwn(ctx context.Context, rq *formats.Request, path formats.Path, d formats.Digests, keep int64) ([]byte, error) {
	if err := p.admit(ctx, rq, path, d); err != nil {
		return nil, err
	}
	return p.MemRemote.FetchOwn(ctx, rq, path, d, keep)
}

// admit runs the engine's steps before the first byte of a file it passes through reaches anyone: the format's gate, unless the format
// announced the digests itself, the digests the body is held to, and the fill check, whose result no commit reads.
func (p *passRemote) admit(ctx context.Context, rq *formats.Request, path formats.Path, d formats.Digests) error {
	if d.SHA256 == nil && d.SHA512 == nil && d.SHA1 == nil && d.MD5 == nil {
		var err error
		if d, err = p.r.f.Remote().BeforeArtifact(ctx, rq.Host, rq, path); err != nil {
			return p.refuse("the format's gate", path, err)
		}
	}
	data, ok := p.Artifacts[path.Path]
	if !ok {
		return nil // the upstream's 404 is the answer
	}
	held := p.r.heldTo(p.h, path, d)
	if alg, want := differs(held, data); alg != "" {
		return p.refuse(string(stepDigest), path, errs.E(errs.UpstreamFailed, errs.CodeUpstreamIntegrityMismatch, fmt.Sprintf("%s %x", alg, want)))
	}
	if !p.r.inspectsPassed(path, held) {
		return nil
	}
	if _, err := formats.CapabilitiesOf(p.r.f).Remote.Fill.InspectFill(ctx, p.rc, path, Spool(data)); err != nil {
		return p.refuse(string(stepFillCheck), path, err)
	}
	return nil
}

// refuse notes the first step that refused a file and returns its error.
func (p *passRemote) refuse(step string, path formats.Path, err error) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.refused == "" {
		p.refused = fmt.Sprintf("%s refused %s: %v", step, path.Path, err)
	}
	return err
}

// inspectsPassed says that the engine runs the format's fill check for a file it passes through (proxy inspects, hookNeedless): not one
// that only learns from a file it stores, and not one that reads the digests alone of a file held to its upstream's.
func (r *run) inspectsPassed(p formats.Path, held formats.Digests) bool {
	c := formats.CapabilitiesOf(r.f).Remote
	if c.Fill == nil || !c.Fill.InspectsFill(p) || c.FillUnlisted != nil && c.FillUnlisted.InspectsUnlistedFill(p) {
		return false
	}
	isHeld := held.SHA256 != nil || held.SHA512 != nil || held.SHA1 != nil || held.MD5 != nil
	return !isHeld || c.FillStaged == nil || !c.FillStaged.InspectsStagedFill(p)
}

func (p *passRemote) Cached(_ context.Context, _ *formats.Request, path formats.Path) (formats.Item, bool, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.answered && p.readAfter == "" {
		p.readAfter = path.Path
	}
	return formats.Item{}, false, nil
}

// PassHost is the host of a remote repository of the format with cache.storeArtifacts false over the fake upstream up, whose engine passes
// a file through as check 32's does: every step of the remote engine's, and nothing stored. o is what else the host is built with.
func PassHost(f formats.Format, o HostOptions, up *MemRemote) (*Host, error) {
	r := &run{f: f, d: f.Descriptor(), res: &Result{}}
	h, _, err := r.passHost(o, up)
	return h, err
}

// passHost is PassHost for a check, with its engine.
func (r *run) passHost(o HostOptions, up *MemRemote) (*Host, *passRemote, error) {
	o.Class = formats.Remote
	if o.RemoteURL == "" {
		o.RemoteURL = "https://upstream.kit.test/"
	}
	doc := map[string]any{"cache": map[string]any{"storeArtifacts": false}}
	if r.fx.Remote != nil && r.fx.Remote.Settings != nil {
		doc[string(r.d.ID)] = r.fx.Remote.Settings // what the format's gate reads of its repository (Alpine's keys)
	}
	maps.Copy(doc, o.Document)
	o.Document = doc
	eng := &passRemote{MemRemote: up, r: r}
	o.Remote = eng
	h := NewHost(r.f, o)
	eng.h = h
	if s, ok := h.Repo().Remote(); !ok || s.Cache.StoreArtifacts {
		return nil, nil, errors.New("the kit's remote repository was not built with cache.storeArtifacts false")
	}
	var ok bool
	if eng.rc, ok = r.remoteContext(h, up, o.Data); !ok {
		return nil, nil, errors.New(r.res.Failures[len(r.res.Failures)-1])
	}
	eng.rc.PassesThrough = true
	return h, eng, nil
}

// passThrough is check 32.
func (r *run) passThrough() {
	switch {
	case !r.d.Supports(formats.Remote):
		r.res.Skipped = "the format has no class remote, the only class that passes an artifact through"
		return
	case r.d.NoPassThrough != "":
		r.res.Skipped = "the format's remote repositories store every artifact: " + r.d.NoPassThrough
		return
	case !r.d.PassThrough:
		r.failf("%s: declare catalog.Facts.PassThrough, or say in NoPassThrough why a remote needs a stored copy", CheckPassThrough)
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
	o.RemoteURL, o.Document = fx.Upstream, nil
	h, eng, err := r.passHost(o, fx.Remote())
	if err != nil {
		r.failf("%s: %v", CheckPassThrough, err)
		return
	}
	seed := fx.Seed
	if fx.PassSeed != nil {
		seed = fx.PassSeed
	}
	if seed != nil {
		if err := seed(h); err != nil {
			r.failf("%s: the Delivery fixture's seed fails: %v", CheckPassThrough, err)
			return
		}
	}
	rq, err := h.NewRequest(context.Background(), http.MethodGet, file, nil)
	if err != nil {
		r.failf("%s: the Delivery fixture's path %s matches no route: %v", CheckPassThrough, file, err)
		return
	}
	before := h.livePaths()
	if before[rq.Path.Path] {
		r.failf("%s: the Delivery fixture's seed stores %s, which a remote that passes through does not hold: name what its remote holds in PassSeed",
			CheckPassThrough, file)
		return
	}
	resp := h.ServeRequest(rq, false)
	eng.mu.Lock()
	answered, streamed, refused, readAfter := eng.answered, eng.streamed, eng.refused, eng.readAfter
	eng.mu.Unlock()
	switch {
	case !answered && refused != "":
		r.failf("%s: %s, asked of a remote that stores nothing, answered %d: %s", CheckPassThrough, file, resp.Code, refused)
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
	for _, p := range sortedKeys(h.livePaths()) {
		if !before[p] {
			r.failf("%s: passing %s through stored %s; a remote that passes through stores no item", CheckPassThrough, file, p)
		}
	}
}
