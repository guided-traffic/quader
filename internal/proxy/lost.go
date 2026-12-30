package proxy

import (
	"context"
	"encoding/hex"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/guided-traffic/quader/internal/blob"
	"github.com/guided-traffic/quader/internal/blob/object"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/items"
	"github.com/guided-traffic/quader/internal/remotecuration"
	"github.com/guided-traffic/quader/internal/vuln/enforce"
)

// A cached item whose object is missing from the object store, or failed verification, is a cache miss of its remote
// repository (storage.md R-STOR-027, ha-and-helm.md R-HA-024, Q-REPO-202): the item and its entry stay, the request fills it
// again from the upstream under steps 5 to 10 of R-REPO-025, and the commit of the same content writes the object again
// (R-STOR-005). The first read that finds the object gone marks its blob missing (blob.Store.Open), so every replica sees it
// in PostgreSQL from then on. A client's request that cannot fill the item again is answered 503 content_unavailable, never
// the 404 of an uncached item, a 500 or the upstream's 502 or 504: the item exists, and its content may come back.

// lostRetry is the Retry-After of a lost item that has no better one: the 30 s of any missing object (items.ContentError).
const lostRetry = 30 * time.Second

// changedRetry is the Retry-After of a document whose refill brought another digest than the request had read: the new
// document is stored already, and the next request reads it.
const changedRetry = time.Second

// unrepairedBackoff is how long a replica does not fetch a lost item again after a fill of it left it lost: the upstream now
// serves other bytes for an artifact, whose recorded digest stays (R-REPO-041), or the format kept the stored document (npm
// keeps one that is newer than the upstream's). Neither changes within seconds, and each fetch would be a whole transfer, an
// audit event and an object for collection (Q-REPO-205).
const unrepairedBackoff = 5 * time.Minute

// errLost is the cause of the answer for an item whose object is lost and that the cache tier cannot serve ([Engine.Cached]),
// and errUnrepaired that of an item whose last fill left it lost.
var (
	errLost       = errors.New("proxy: the object of the cached item is lost")
	errUnrepaired = errors.New("proxy: the last fill of the lost item did not restore it")
)

// IsLost reports whether err is the answer of [Engine.Cached] for a cached item whose object is missing or damaged: a 503
// content_unavailable that a caller who can fill the item again treats as a miss (the remote's own request path, a mirror's
// pass), and that a virtual repository answers when no member serves the item (Q-REPO-205).
func IsLost(err error) bool { return errors.Is(err, errLost) }

// unrepairedError is the answer while the backoff of an unrepaired item lasts: 503 content_unavailable with the backoff's rest, whose
// sentence ends with the request ID of ctx as every answer of a lost item does (Q-STOR-847, Q-REPO-702).
func unrepairedError(ctx context.Context, left time.Duration) *errs.Error {
	return errs.E(errs.Unavailable, errs.CodeContentUnavailable,
		"The stored copy of this file cannot be read from Quader's storage, and the last fetch from the upstream could not restore it; "+
			"it is fetched again later"+items.RequestRef(ctx)+".",
		errs.WithRetryAfter(max(left, time.Second)), errs.WithCause(errUnrepaired))
}

// ownUnrepaired is err for the request of ctx: the answer of an unrepaired item that a flight's leader built names the leader's
// request ID, so a request that reads the flight's result answers its own, with the same Retry-After. Any other error stays.
func ownUnrepaired(ctx context.Context, err error) error {
	if ee, ok := errs.As(err); ok && errors.Is(err, errUnrepaired) {
		return unrepairedError(ctx, ee.RetryAfter)
	}
	return err
}

// unrepairedKey is the key of an item in the backoff.
func unrepairedKey(rq Request) string {
	return strconv.FormatInt(rq.Remote.id, 10) + "\x00" + rq.Path + "\x00" + rq.Variant
}

// noteUnrepaired starts the backoff of an item whose fill left it lost, on this replica.
func (e *Engine) noteUnrepaired(rq Request) {
	now := e.now()
	e.umu.Lock()
	defer e.umu.Unlock()
	if e.unrepaired == nil {
		e.unrepaired = map[string]time.Time{}
	}
	if len(e.unrepaired) > 4096 {
		for k, t := range e.unrepaired {
			if now.Sub(t) >= unrepairedBackoff {
				delete(e.unrepaired, k)
			}
		}
	}
	e.unrepaired[unrepairedKey(rq)] = now
}

// backedOff reports how long the backoff of an unrepaired item still lasts on this replica, false when it has none.
func (e *Engine) backedOff(rq Request) (time.Duration, bool) {
	e.umu.Lock()
	t, ok := e.unrepaired[unrepairedKey(rq)]
	e.umu.Unlock()
	if !ok {
		return 0, false
	}
	left := unrepairedBackoff - e.now().Sub(t)
	return left, left > 0
}

// refillKey marks the context of a refill of a document by the digest the request read: the bytes of that digest are not
// filled a second time under it, and the documents the flight reads besides (a discovery document) still are.
type refillKey struct{}

// damageWords is how a lost item's answer begins (Q-STOR-847): what went wrong, by the blob's content state (corrupt: every stored
// copy damaged; anything else: none there), and whose it is.
func damageWords(damage string) string {
	if damage == "corrupt" {
		return "Every stored copy of this file is damaged in Quader's storage"
	}
	return "No stored copy of this file is in Quader's storage just now"
}

// damageOf is the content state a read's refusal of a stored copy says: corrupt for blob_unreadable, missing for any other.
func damageOf(err error) string {
	if e, ok := errs.As(err); ok && e.Code == errs.CodeBlobUnreadable {
		return "corrupt"
	}
	return "missing"
}

// lostContent is the answer for a client's request of a cached item whose object is missing or damaged (damage, the blob's content
// state) and that the request could not fill again: 503 content_unavailable, a retry can find it filled (Q-REPO-202). why completes
// "<what went wrong> and …", and the sentence ends with the request ID of ctx (Q-STOR-847); the Retry-After is that of cause when it
// has one (an open circuit), else lostRetry. cause stays the error's cause for the log.
func lostContent(ctx context.Context, damage, why string, cause error) *errs.Error {
	retry := lostRetry
	if ee, ok := errs.As(cause); ok && ee.RetryAfter > 0 {
		retry = ee.RetryAfter
	}
	opts := []errs.Option{errs.WithRetryAfter(retry)}
	if cause != nil {
		opts = append(opts, errs.WithCause(cause))
	}
	return errs.E(errs.Unavailable, errs.CodeContentUnavailable, damageWords(damage)+" and "+why+"; retry later"+items.RequestRef(ctx)+".", opts...)
}

// refetchFailed is the answer for a client's request of a cached item whose object is missing or damaged when the fetch from the
// upstream that should restore it failed (Q-REPO-701): 503 content_unavailable that says why the item was fetched (Quader's stored
// copy), whose the fetch's failure was (the upstream's, the connection's or Quader's own, as the download queue's failure says,
// R-CUR-034) and the failure's own sentence where it is one a client of a miss reads too; never the upstream's address.
func refetchFailed(ctx context.Context, damage string, cause error) *errs.Error {
	why := "fetching it again from the upstream failed"
	side := Describe(ctx, cause).Side
	if h, held := heldRefusalOf(cause); held {
		side = h.side // the refused fetch's: its cause and its answer are gone
	}
	switch side {
	case remotecuration.SideUpstream:
		why += " on the upstream's side"
	case remotecuration.SideConnection:
		why += " on the connection to the upstream"
	case remotecuration.SideQuader:
		why += " in Quader"
	}
	if ee, ok := errs.As(cause); ok && ee.Kind != errs.Internal && ee.Detail != "" && !errs.ContentLost(ee) {
		why += " (" + strings.TrimSuffix(ee.Detail, ".") + ")"
	}
	return lostContent(ctx, damage, why, cause)
}

// refillFailed is the answer for a request whose document or HEAD, asked before the fetch, failed: a refusal of step 9a is the 429 it is
// for any fetch (R-LIM-022), whose Retry-After is the caller's window; anything else is [refetchFailed].
func refillFailed(ctx context.Context, damage string, err error) error {
	if isBudget(err) {
		return err
	}
	return refetchFailed(ctx, damage, err)
}

// lostOr is the answer of a request that found nothing to serve and may not, or cannot, fetch: miss, the answer of an
// uncached item, unless the stored item is lost (damage, its blob's content state, is not empty) and the request is a client's.
// A mirror's pass keeps miss, whose outcomes it reads (an open circuit is a wait, R-REPO-054).
func lostOr(ctx context.Context, rq Request, damage, why string, miss error) error {
	if damage == "" || rq.background() {
		return miss
	}
	return lostContent(ctx, damage, why, miss)
}

// storedObjectError maps an error of reading a stored document's object as for a file (items.Store.Open): a missing object is
// [items.Missing], one whose every copy the read tried is damaged [items.Unreadable], each the reading request's own ([errs.Own]): its
// sentence names the request, and another request may fill the document again. Any other error stays.
func storedObjectError(ctx context.Context, err error) error {
	switch {
	case errors.Is(err, object.ErrNotFound):
		return errs.Own(items.Missing(ctx, err))
	case errors.Is(err, blob.ErrCorrupt):
		return errs.Own(items.Unreadable(ctx, err))
	}
	return err
}

// storedBytesError maps an error of reading a stored document's bytes after its object was opened: a copy found damaged at the end
// of its read (its digest, R-STOR-013) is marked, and another copy, or a fetch again of a remote, can serve the next request, so it
// is 503 content_unavailable with Retry-After and not the blob_unreadable of a file whose every copy is damaged (Q-STOR-847). Any
// other error is [storedObjectError]'s.
func storedBytesError(ctx context.Context, err error) error {
	if errors.Is(err, blob.ErrCorrupt) {
		return errs.Own(errs.E(errs.Unavailable, errs.CodeContentUnavailable,
			"A stored copy of this file turned out damaged in Quader's storage while it was read, through no fault of the client or of "+
				"an upstream; retry, the next read takes another copy or fetches it again"+items.RequestRef(ctx)+".",
			errs.WithRetryAfter(lostRetry), errs.WithCause(err)))
	}
	return storedObjectError(ctx, err)
}

// noteDamaged writes the log line of a cached item whose object is lost, at most once a minute per item and replica: the
// repository, the path and the digest (blob.Store logs the detection itself, with the counter
// quader_storage_blobs_damaged_total{status} that the alert QuaderBlobMissing reads, R-HA-045).
func (e *Engine) noteDamaged(rq Request, digest [32]byte, status string) {
	key := rq.Remote.Repo.Name.String() + "\x00" + rq.Path + "\x00" + rq.Variant + "\x00lost"
	if !e.throttle(key, time.Minute) {
		return
	}
	e.log.Warn("the stored object of a cached item is not usable; the item is a cache miss and is filled again from the upstream",
		"repo", rq.Remote.Repo.Name, "path", rq.Path, "sha256", hex.EncodeToString(digest[:]), "status", status)
}

// refillArtifact answers a client's request for a cached artifact whose object is missing or damaged (Q-REPO-202): a cache
// miss under steps 5 to 10 of R-REPO-025, fetched once per cluster and verified like any fill, whose commit writes the object
// of the recorded digest again. The commit keeps the recorded digest (R-REPO-041): an upstream that now serves other bytes
// repairs nothing, raises proxy.upstream_digest_changed, and the answer is the 503. Nothing streams to the leader's client
// while the fetch runs, so that every outcome is a clean answer; the leader is served from the stored item like the others.
func (e *Engine) refillArtifact(ctx context.Context, rq Request, w http.ResponseWriter, r *http.Request, it items.Item) error {
	rem, damage := rq.Remote, it.ContentStatus
	e.noteDamaged(rq, it.Digest, it.ContentStatus)
	e.m.lookup(rem.Repo.Name.String(), Artifact, resultMiss)
	switch rq.Mode {
	case CacheView, OnlyIfCached:
		return lostContent(ctx, damage, "this request is answered from the cache alone", nil)
	}
	if e.offline(rem) {
		return lostContent(ctx, damage, rem.Repo.Name.String()+" is offline", nil)
	}
	open, retry, err := e.circuitPeek(ctx, rem)
	if err != nil {
		return err
	}
	if open {
		return lostContent(ctx, damage, "the upstream is assumed to be offline", assumedOffline(retry))
	}
	if _, hit := e.neg.lookup(ctx, rem, rq.Path, rq.Variant); hit {
		return lostContent(ctx, damage, "the upstream does not have it", nil)
	}
	if !e.mayFill(ctx, rq) {
		return lostContent(ctx, damage, "the caller may not fill the cache of "+rem.Repo.Name.String(), nil)
	}
	if _, err := e.o.Enforce.GateMiss(ctx, enforce.Miss{
		Repo: rem.Repo, Addressed: rq.Addressed, Package: rq.Package, Version: rq.Version, Path: rq.Path,
		Actor: auditActor(rq.Caller), Source: rq.Caller.Source, Endpoint: rq.Caller.Endpoint,
	}); err != nil {
		return err // the block of the vulnerability scanning answers as for any miss (R-VULN-015)
	}
	if left, ok := e.backedOff(rq); ok {
		return unrepairedError(ctx, left) // the last fill could not restore it (Q-REPO-205)
	}
	if err := e.refusedBefore(rq); err != nil {
		return withStatus(refetchFailed(ctx, damage, err), refusedStatus()) // this replica refused the upstream's copy (Q-REPO-744)
	}
	if err := e.documentFirst(ctx, rq); err != nil {
		if errs.KindOf(err) == errs.NotFound {
			return lostContent(ctx, damage, "the upstream's document of the package no longer names it", nil)
		}
		return refillFailed(ctx, damage, err)
	}
	if r.Method == http.MethodHead {
		if err := e.head(ctx, rq, w); err != nil {
			return refillFailed(ctx, damage, err)
		}
		return nil
	}
	st := &reqState{role: roleLeader, lost: true, damage: damage}
	res, end := e.collapse(ctx, rq, st)
	if end == endGone {
		return ctx.Err()
	}
	if st.collapsed {
		e.m.collapsed.WithLabelValues(rem.Repo.Name.String()).Inc()
	}
	fwd := CacheStatus{Forwarded: "uri-miss", FwdStatus: res.status}
	switch {
	case st.budget != nil:
		return withStatus(st.budget, CacheStatus{})
	case st.share != nil:
		return withStatus(refetchFailed(ctx, damage, st.share), failedStatus(st.share, res.status))
	case res.err != nil:
		if ee, ok := errs.As(res.err); ok && ee.Code == errs.CodeObjectStoreUnavail {
			return withStatus(res.err, fwd) // the store that lost the object cannot take it either: its own 503 (R-STOR-036)
		}
		if errors.Is(res.err, errUnrepaired) {
			return withStatus(ownUnrepaired(ctx, res.err), fwd)
		}
		return withStatus(refetchFailed(ctx, damage, res.err), failedStatus(res.err, res.status))
	case res.negative:
		return withStatus(lostContent(ctx, damage, "the upstream does not have it", nil), fwd)
	case !res.stored:
		return withStatus(errs.E(errs.Unavailable, errs.CodeObjectStoreUnavail,
			"The artifact could not be stored again; retry.", errs.WithRetryAfter(5*time.Second)), fwd)
	}
	cs := CacheStatus{Forwarded: "uri-miss", FwdStatus: http.StatusOK, Stored: true}
	if st.collapsed {
		cs = CacheStatus{Hit: true, Collapsed: true, TTL: -1}
	}
	again, found, err := e.o.Items.Live(ctx, e.liveRef(rem.Repo, rq.Facts), rq.Path)
	switch {
	case err != nil:
		return err
	case !found:
		return errs.NotFoundBecause("the item the fill stored does not exist")
	case !again.Readable():
		// The fill kept the recorded digest: the upstream serves other bytes now (R-REPO-041). This replica does not fetch
		// it again for the backoff (Q-REPO-205).
		e.noteUnrepaired(rq)
		return withStatus(unrepairedError(ctx, unrepairedBackoff), cs)
	}
	return e.serveItem(ctx, rq, w, cs, again, false)
}

// refill fills a stored document again after its object turned out to be missing or damaged when it was read or opened
// (Q-REPO-203): the read marked the blob, so the request path of R-REPO-025 counts the entry as a cache miss and fills it again,
// once. The filled document is served when the upstream's copy has the digest the request read (the document and its validators
// stay one document); a copy with another digest is stored, and the request is answered 503 with a Retry-After of a second, after
// which the next request reads the new document. A request that cannot fill it gets the 503 of [lostContent]. The caller reads the
// document under the context refill returns, whose mark keeps that read from filling it again. damage is the content state the
// read found (damageOf). What refill answers is the request's own ([errs.Own]): its mode, its fill right, its budget and the state of its
// repository decided it, and a format may read the document for others who wait (architecture.md Q-ARCH-1360).
func (e *Engine) refill(ctx context.Context, rq Request, restoredAt time.Time, want [32]byte, damage string) (context.Context, *Document, error) {
	ctx = context.WithValue(ctx, refillKey{}, want)
	doc, err := e.metadata(ctx, rq, restoredAt)
	switch {
	case err != nil:
		return ctx, nil, errs.Own(err)
	case doc == nil || doc.Status.Negative || doc.Bytes == nil || doc.Open == nil || !doc.GoneAt.IsZero():
		return ctx, nil, errs.Own(lostContent(ctx, damage, "the upstream no longer has it", nil))
	case doc.Digest != want:
		return ctx, nil, errs.Own(errs.E(errs.Unavailable, errs.CodeContentUnavailable,
			"The stored copy of this document could not be read from Quader's storage; the upstream's copy, which is stored now, differs from it; retry"+
				items.RequestRef(ctx)+".", errs.WithRetryAfter(changedRetry)))
	}
	return ctx, doc, nil
}

// refilling reports whether ctx is that of a refill of the document of digest d.
func refilling(ctx context.Context, d [32]byte) bool {
	v, ok := ctx.Value(refillKey{}).([32]byte)
	return ok && v == d
}
