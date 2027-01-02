package proxy

import (
	"bytes"
	"context"
	"io"
	"net/http"
	"sync"
	"time"

	"github.com/guided-traffic/quader/internal/blob"
	"github.com/guided-traffic/quader/internal/blob/object"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/items"
	"github.com/guided-traffic/quader/internal/workmem"
)

// What the object store does not take, because it does not answer or is full ([blob.NotTaken]), goes to its client all the same
// (repositories-and-proxy.md R-REPO-025 "Object store unavailable or full", Q-REPO-15340):
//
//	fetched ─▶ verified ─▶ fill hook ─▶ commit ──the store's error──▶ gate of an unstored body ─▶ the last bytes leave
//	                                       │                                    └─refused─▶ the client is cut or gets the refusal
//	                                       └─any other error (a quota, the capacity guard, …) is the answer
//
// Nothing is stored and no flight keeps a result: who waited fetches for itself. A request that only the stored file answers, and a
// background request, which exists to store, get the store's own error ([unstoredAnswer]).

// unstoredAnswer is the answer of a request that needed the file stored where the object store did not take it for cause: a full store's own
// 507, which no retry mends, else the retryable 503 with detail.
func unstoredAnswer(cause error, detail string) error {
	if object.IsFull(cause) {
		return cause
	}
	return errs.E(errs.Unavailable, errs.CodeObjectStoreUnavail, detail, errs.WithRetryAfter(5*time.Second))
}

// unstoredOutcome is the failure the download of a body the object store did not take is recorded with (R-OPS-049): the store's error, and
// that the client has the file where it went to one.
func unstoredOutcome(res flightResult) error {
	ee, full := errs.As(res.unstored)
	full = full && object.IsFull(res.unstored)
	switch {
	case full && res.sent:
		return errs.E(ee.Kind, ee.Code, ee.Detail+" The artifact went to its client unstored.", errs.WithCause(res.unstored))
	case full:
		return res.unstored
	case res.sent:
		return errs.E(errs.Unavailable, errs.CodeObjectStoreUnavail, "The object store is unavailable; the artifact went to its client unstored.")
	}
	return errs.E(errs.Unavailable, errs.CodeObjectStoreUnavail, "The object store is unavailable; the artifact is not stored.")
}

// logUnstored says once per body that it was passed on and not stored, and why.
func (f *fetcher) logUnstored(what string, cause error) {
	why := "unavailable"
	if object.IsFull(cause) {
		why = "full"
	}
	f.e.log.Warn("the object store is "+why+": "+what+" and not stored", "repo", f.rq.Remote.Repo.Name)
}

// notTaken ends the fetch of a verified and inspected body sp that the object store did not take for cause; fill is the staged
// fill that read it, whose bytes are not in the spool, nil for none. The stage of an accepted body stays for the next fill (R-STOR-118).
func (f *fetcher) notTaken(ctx context.Context, sp *items.Spooled, resp *http.Response, fill stagedFill, early earlyTail, cause error) flightResult {
	if f.rq.background() && object.IsFull(cause) {
		return flightResult{unstored: cause}
	}
	// The body has no verdict of its own: the row of its digest decides whether it may pass (R-MAL-013). A refused body
	// that already streamed is cut, which the answer of the flight does with a started stream.
	if refused := f.unstoredRefusal(ctx, sp, early); refused != nil {
		return flightResult{err: refused, status: resp.StatusCode}
	}
	if fill != nil {
		defer fill.Keep() // last, when every client has its bytes: a store that does not answer takes its time
	}
	f.arriving.release(sp.SHA256, true)
	f.arriving.settle(f.unstored(sp.Digests), cause)
	tee := f.tee
	if fill != nil && tee == nil {
		// Its bytes are in no spool: whoever reads the window ends from there, and everybody else gets the store's error.
		if f.leaderReads {
			f.logUnstored("an artifact is streamed", cause)
		}
		return flightResult{err: cause, unstored: cause, sent: f.leaderReads}
	}
	if tee == nil && f.st.stream != nil && !f.leaderReads && resp.ContentLength >= 0 {
		// Verified, and inspected where the format inspects, so the leader's client, which waited for the stored file, may have
		// it now; its status line leaves after the commit failed, so it is known to count nothing (Q-BAS-576).
		f.uncounted(ctx)
		tee = f.replay(sp, resp)
	}
	return f.passThrough(ctx, tee, sp.Digests, cause)
}

// replay hands the spooled body to the leader's client: the artifact could not be stored
// because the object store did not take it and the client waited for the stored entry: for the fill hook,
// which has accepted the body, because the body fits in the withheld tail, or because only a stored file answers its request.
// The client is written to without a fetch slot: the file lies whole in the spool (R-REPO-040).
func (f *fetcher) replay(sp *items.Spooled, resp *http.Response) *stream {
	f.hold.release()
	tee := f.begin(resp)
	_, _ = io.Copy(tee, sp.Reader()) // the stream drops a client that went away and never fails
	return tee
}

// passThrough ends a fetch whose artifact the object store did not take for cause: the
// verified body goes to the leader's client and nothing is
// stored; the requests that waited fetch for themselves (R-REPO-025).
func (f *fetcher) passThrough(ctx context.Context, tee *stream, d blob.Digests, cause error) flightResult {
	f.logUnstored("an artifact is streamed", cause)
	sent := f.leaderReads
	if tee != nil { // only a client's hold: a background one ends the context its request waits under ([slotHold.release])
		f.hold.release() // as in finishTail
		if tee.finish() {
			f.deliveredUnstored(d)
			sent = true
		}
	}
	if sent {
		AttemptLogOf(ctx).leftUnstored(cause)
	}
	return flightResult{unstored: cause, sent: sent}
}

// unstoredDocument is a fetched document the object store did not take for cause: who may have it decides [Engine.fetchedDocument],
// and no entry is updated (R-REPO-025, R-STOR-036). It is answered from memory, since its spool ends with its fetch, and each request that
// reads it is charged its size, as for a stored one ([Engine.bytesOf], H-5305).
func (f *fetcher) unstoredDocument(sp *items.Spooled, resp *http.Response, cause error) flightResult {
	b := make([]byte, sp.Size)
	if _, err := io.ReadFull(sp.Reader(), b); err != nil {
		return flightResult{err: err}
	}
	f.logUnstored("a fetched document is served", cause)
	d := &Document{Digest: sp.SHA256, Size: int64(len(b)), Status: CacheStatus{Forwarded: "uri-miss", FwdStatus: resp.StatusCode}}
	d.Bytes = func(ctx context.Context) ([]byte, error) {
		if _, err := workmem.Charge(ctx, int64(len(b))); err != nil {
			return nil, err
		}
		return b, nil
	}
	d.Open = func(ctx context.Context) (io.ReadCloser, error) { return chargedReader(ctx, b, b) }
	d.OpenRange = func(ctx context.Context, off, n int64) (io.ReadCloser, error) {
		if off < 0 || n < 0 || off+n > int64(len(b)) {
			return nil, errs.E(errs.Internal, errs.CodeInternal, "proxy: a range outside the document")
		}
		return chargedReader(ctx, b, b[off:off+n])
	}
	return flightResult{doc: d, status: resp.StatusCode, unstored: cause}
}

// chargedReader reads part, of the document b in memory, and charges the request of ctx with b until it is closed.
func chargedReader(ctx context.Context, b, part []byte) (io.ReadCloser, error) {
	release, err := workmem.Charge(ctx, int64(len(b)))
	if err != nil {
		return nil, err
	}
	return &charged{bytes.NewReader(part), sync.OnceFunc(release)}, nil
}

// charged is a reader whose close gives a charge back.
type charged struct {
	io.Reader
	release func()
}

func (c *charged) Close() error { c.release(); return nil }

// fetchedDocument is a request's answer from the document its refresh fetched. One the object store did not take (res.unstored) is no
// answer while a full store, which still reads, has a stored copy that may be served stale: that copy answers, as after any failed refresh,
// since what the format writes in the fill's transaction describes it (Q-REPO-15340). An outage reads nothing, so the upstream's is served.
func (e *Engine) fetchedDocument(ctx context.Context, rq Request, st *reqState, held heldCopy, res flightResult) *Document {
	if res.unstored != nil {
		repo, full := rq.Remote.Repo.Name.String(), object.IsFull(res.unstored)
		AttemptLogOf(ctx).unrenewed(documentNotStored(repo, res.unstored))
		if full && held.found && e.mayServeStale(rq.Remote, held.en) {
			e.m.lookup(repo, Metadata, resultStale)
			return held.doc(staleAfterFailure(res.status))
		}
		AttemptLogOf(ctx).leftUnstored(res.unstored)
	}
	d := *res.doc
	d.Status.Collapsed = st.collapsed
	return &d
}

// documentNotStored is the failure of a refresh of repo whose document the object store did not take for cause.
func documentNotStored(repo string, cause error) error {
	if object.IsFull(cause) {
		return errs.E(errs.InsufficientStorage, errs.CodeQuotaExceeded,
			repo+" fetched the document, and it could not be stored because the object store is full or over its quota.", errs.WithCause(cause))
	}
	return errs.E(errs.Unavailable, errs.CodeObjectStoreUnavail, repo+" fetched the document, and it could not be stored.", errs.WithCause(cause))
}
