package proxy

import (
	"context"
	"io"
	"net/http"
	"sync/atomic"

	"github.com/guided-traffic/quader/internal/blob"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/items"
)

// Pass-through (repositories-and-proxy.md R-REPO-044): a remote whose cache.storeArtifacts is false streams an artifact to the client
// that asked for it and stores nothing. Each request is its own upstream request, outside every flight, since nothing is left for
// another request to read; the body is verified as a fill is (R-REPO-041) and judged by the gate of a body the store does not hold
// (Request.BodyGate, R-MAL-013) before its withheld tail leaves. A body its client received whole is a download of the audit trail
// (Request.Streamed, Q-REPO-605). Metadata is cached as usual.

// detailPassThrough is the Cache-Status detail of an artifact passed through: forwarded, and not stored.
const detailPassThrough = "pass-through"

// passesThrough says that the request's artifact is passed through: the remote stores no artifact and a client asks for it. A background
// request never passes through: it exists to store, and Fill refuses it on such a remote.
func passesThrough(rq Request) bool {
	return rq.Kind == Artifact && !rq.background() && !rq.Remote.Settings.Cache.StoreArtifacts
}

// passSpools says that a body passed through is read whole into the replica's spool before its first byte reaches the client: the
// format's fill hook reads it there, the host holds the fill (a strict malware gate or a signature gate, R-MAL-015), it fits in the
// withheld tail, or it announces no length, so that a size limit cannot cut it after the status line (R-REPO-040). Every other body
// streams through a hash and touches neither the spool nor the object store (Q-REPO-597).
func passSpools(rq Request, contentLength int64) bool {
	return contentLength < 0 || fillHeld(rq, contentLength) || inspects(rq) && !hookNeedless(rq)
}

// hookNeedless says that a fill hook has nothing to do for a body passed through: it reads the size and the digests alone
// ([StagedFill]), and the engine itself holds the body to a digest the upstream announced. A body with no such digest still goes
// to the hook, which may be the only check of it (a git file of a Hugging Face model, R-HF-007).
func hookNeedless(rq Request) bool {
	return hookTakesStaged(rq) && !rq.Expected.Empty() && binding(rq.Remote.Settings.Integrity.ChecksumPolicy, rq.AlwaysVerify)
}

// passStatus is the Cache-Status of an artifact passed through.
func passStatus(upstream int) CacheStatus {
	return CacheStatus{Forwarded: "uri-miss", FwdStatus: upstream, Detail: detailPassThrough}
}

// passArtifact fetches an artifact the remote passes through: outside every flight, and under the client's own context, since nobody
// else waits for the fetch; a client that goes away ends it. A request that came back from a remote's upstream is refused first, as
// collapse refuses it (R-REPO-025).
func (e *Engine) passArtifact(ctx context.Context, rq Request, st *reqState) (flightResult, waitEnd) {
	if err := e.o.HopMark.Refuse(ctx); err != nil {
		return flightResult{err: err}, endDone
	}
	res := e.quiesced(e.contained(func() flightResult { return e.fetch(ctx, rq, st, &flight{done: make(chan struct{})}) }))
	if ctx.Err() != nil && !res.passed {
		return flightResult{}, endGone
	}
	return res, endDone
}

// passBody is the transfer of an admitted artifact that is passed through: nothing is committed.
func (f *fetcher) passBody(ctx context.Context, resp *http.Response, idle *atomic.Bool) flightResult {
	f.box.set(passStatus(resp.StatusCode).Header())
	if f.st.stream == nil {
		return flightResult{err: errs.E(errs.Internal, errs.CodeInternal, "proxy: an artifact passed through needs its client's stream")}
	}
	if passSpools(f.rq, resp.ContentLength) {
		return f.passSpooled(ctx, resp, idle)
	}
	return f.passStreamed(ctx, resp, idle)
}

// passStreamed streams the body to the client while it arrives, all but the withheld tail, and hashes it on the way.
func (f *fetcher) passStreamed(ctx context.Context, resp *http.Response, idle *atomic.Bool) flightResult {
	tee := f.st.stream
	f.uncounted(ctx)
	tee.begin(resp.Header.Get("Content-Type"), resp.ContentLength, passStatus(resp.StatusCode).Header(), f.rq.Headers)
	h := blob.NewHasher()
	body, done := f.bodyReader(ctx, resp, io.MultiWriter(h, tee))
	_, err := io.Copy(io.Discard, body)
	done()
	if err != nil {
		return f.bodyFailure(ctx, err, idle)
	}
	f.exchanged()
	f.success(ctx)
	d := h.Digests()
	if verify(f.rq, d) != verdictOK {
		return f.integrityMismatch(ctx, &items.Spooled{Digests: d})
	}
	if refused := f.passRefusal(ctx, d.SHA256); refused != nil {
		return flightResult{err: refused, status: resp.StatusCode} // the stream started: the client's connection is cut
	}
	if tee.finish() {
		f.deliveredUnstored(d)
	}
	return flightResult{passed: true, status: resp.StatusCode}
}

// passSpooled reads the body into the spool, verifies it, asks the hook unless it is needless, and only then gives the body to the client
// whole, with the length the spool counted. Its slot goes back first: a client that reads slowly holds its share of the spool and no
// fetch (R-REPO-040).
func (f *fetcher) passSpooled(ctx context.Context, resp *http.Response, idle *atomic.Bool) flightResult {
	body, done := f.bodyReader(ctx, resp, nil)
	sp, err := f.spool(ctx, body, resp.ContentLength)
	done()
	if err != nil {
		return f.bodyFailure(ctx, err, idle)
	}
	defer func() { _ = sp.Close() }()
	f.exchanged()
	f.success(ctx)
	if verify(f.rq, sp.Digests) != verdictOK {
		return f.integrityMismatch(ctx, sp)
	}
	if inspects(f.rq) && !hookNeedless(f.rq) {
		if _, err := f.rq.Adapter.InspectFill(ctx, f.rq.Path, sp); err != nil {
			return f.fillRefused(ctx, err, resp.StatusCode, sp)
		}
	}
	if refused := f.passRefusal(ctx, sp.SHA256); refused != nil {
		return flightResult{err: refused, status: resp.StatusCode} // nothing went out: the refusal is the answer
	}
	f.hold.release()
	tee := f.st.stream
	f.uncounted(ctx)
	tee.begin(resp.Header.Get("Content-Type"), sp.Size, passStatus(resp.StatusCode).Header(), f.rq.Headers)
	_, _ = io.Copy(tee, sp.Reader()) // the stream drops a client that went away and never fails
	if tee.finish() {
		f.deliveredUnstored(sp.Digests)
	}
	return flightResult{passed: true, status: resp.StatusCode}
}

// uncounted tells the host, before the status line, that the answer is a body the engine does not store (Request.Uncounted).
func (f *fetcher) uncounted(ctx context.Context) {
	if f.rq.Uncounted != nil {
		f.rq.Uncounted(ctx)
	}
}

// passRefusal is the gate of a body the store does not hold (R-MAL-013): the malware gate decides on its digest's row, a signature gate
// answers it pending; nil passes it.
func (f *fetcher) passRefusal(ctx context.Context, digest [32]byte) error {
	if f.rq.BodyGate == nil {
		return nil
	}
	return f.rq.BodyGate(ctx, digest)
}

// errPassThrough is Fill's answer on a remote that passes artifacts through: a background request exists to store, and such a remote
// stores nothing (R-REPO-044, Q-REPO-596).
func errPassThrough(rem Remote) error {
	return errs.E(errs.Unprocessable, errs.CodeNotApplicable,
		rem.Repo.Name.String()+" passes artifacts through and stores none, so nothing is downloaded ahead into it.")
}
