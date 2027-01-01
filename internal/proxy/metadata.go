package proxy

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"maps"
	"net/http"
	"net/url"
	"slices"
	"sync/atomic"
	"time"

	"github.com/guided-traffic/quader/internal/audit"
	"github.com/guided-traffic/quader/internal/blob"
	"github.com/guided-traffic/quader/internal/blob/object"
	"github.com/guided-traffic/quader/internal/cluster"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats/catalog"
	"github.com/guided-traffic/quader/internal/items"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
	"github.com/guided-traffic/quader/internal/observability"
	"github.com/guided-traffic/quader/internal/proxy/upstream"
	"github.com/guided-traffic/quader/internal/repository"
	"github.com/guided-traffic/quader/internal/workmem"
)

// Metadata is the request path of R-REPO-025 for a metadata document, steps 4 to 10.
// Steps 1 to 3 (the repository is enabled, the patterns and claims admit the
// coordinate, the caller may read) belong to the dispatcher and the format's
// Authorize, which run before; the engine repeats only the cheap check of step 1.
//
// A nil error and a Document whose Status.Negative is set is the 404 of a negative
// entry; the format answers it. Every other refusal is an error.
func (e *Engine) Metadata(ctx context.Context, rq Request) (*Document, error) {
	return e.metadata(ctx, rq, time.Time{})
}

// EnsureCurrent serves the document like Metadata but counts a stored document as
// current only while it is fresh and was validated after restoredAt (Q-NPM-13); a
// stale one is revalidated under the steps of R-REPO-025 first. The currency says
// whether it was: Current (fresh), Revalidated, or Unknown, when the upstream could
// not be asked (offline, circuit, no right to fill, failure) and the stored copy is
// what there is.
func (e *Engine) EnsureCurrent(ctx context.Context, rq Request, restoredAt time.Time) (*Document, Currency, error) {
	doc, err := e.metadata(ctx, rq, restoredAt)
	if err != nil || doc == nil {
		return doc, Unknown, err
	}
	switch {
	case doc.Status.Stale:
		return doc, Unknown, nil
	case doc.Status.Forwarded != "":
		return doc, Revalidated, nil
	}
	return doc, Current, nil
}

func (e *Engine) metadata(ctx context.Context, rq Request, restoredAt time.Time) (doc *Document, err error) {
	if err := e.validate(rq, Metadata); err != nil {
		return nil, err
	}
	// Step 5a for a document (R-CUR-003): a document of a package, or of a version, that the rules do not deliver is refused whether
	// or not it is stored, and no upstream is asked.
	if rq.Undelivered != nil {
		return nil, rq.Undelivered
	}
	rem := rq.Remote
	// Step 4. An entry marked upstream gone is a stored entry like any other: what the cache holds stays served when the upstream
	// deletes it (R-REPO-029, Q-REPO-494).
	en, found, err := e.getEntry(ctx, rem, rq.Path, rq.Variant)
	if err != nil {
		return nil, err
	}
	// A stored document a client is served is a use of its entry, noted for the batched write (R-REPO-046); a document stored by this
	// request's own fetch records its use with its entry.
	if found && useDue(rq, en) {
		defer func() {
			if err == nil && doc != nil && !doc.Status.Negative {
				e.uses.note(rem.id, rq.Path, rq.Variant)
			}
		}()
	}
	// A document whose object is missing or damaged serves nobody: it counts as absent in every later step and is filled
	// again; a client's request that cannot fill it is answered 503 content_unavailable (R-STOR-027, Q-REPO-202).
	lost := found && e.lostEntry(ctx, rq, &en)
	damage := "" // the content state of a lost document: what its answer says went wrong (Q-STOR-847)
	if lost {
		found, damage = false, en.ContentStatus
	}
	if found && e.fresh(rem, rq.Path, en, restoredAt) {
		e.m.lookup(rem.Repo.Name.String(), Metadata, resultHit)
		return e.storedDocument(rq, restoredAt, en, hitStatus(en.TTL)), nil
	}
	st := &reqState{role: roleLeader, restoredAt: restoredAt}
	if found {
		st.firstValidatedUs = en.ValidatedAt.UnixMicro()
	}

	// Step 5: the cache view and only-if-cached answer from storage.
	switch rq.Mode {
	case CacheView, OnlyIfCached:
		if found {
			e.m.lookup(rem.Repo.Name.String(), Metadata, resultStale)
			return e.viewedDocument(rq, restoredAt, en), nil
		}
		e.m.lookup(rem.Repo.Name.String(), Metadata, resultMiss)
		return nil, lostOr(ctx, rq, damage, "this request is answered from the cache alone", notStored(rq.Mode))
	}
	// Gone packages (R-REPO-029): a stored document of a package the upstream deleted is served without asking the upstream again,
	// anything else of the package is 404.
	if blocked, err := e.goneGate(ctx, rq); err != nil || blocked != nil {
		if err == nil && found {
			e.m.lookup(rem.Repo.Name.String(), Metadata, resultStale)
			return e.storedDocument(rq, restoredAt, en, servedGone()), nil
		}
		return nil, firstError(err, blocked)
	}
	// Step 6: offline.
	if e.offline(rem) {
		if found {
			AttemptLogOf(ctx).unrenewed(offlineStale(rem))
			e.m.lookup(rem.Repo.Name.String(), Metadata, resultStale)
			return e.storedDocument(rq, restoredAt, en, servedStale()), nil
		}
		return nil, lostOr(ctx, rq, damage, rem.Repo.Name.String()+" is offline", offlineMiss(rem))
	}
	// Step 7: the circuit.
	open, retry, err := e.circuitPeek(ctx, rem)
	if err != nil {
		return nil, err
	}
	if open {
		if found && e.mayServeStale(rem, en) {
			AttemptLogOf(ctx).unrenewed(circuitStale(retry))
			e.m.lookup(rem.Repo.Name.String(), Metadata, resultStale)
			return e.storedDocument(rq, restoredAt, en, servedStale()), nil
		}
		return nil, withStatus(lostOr(ctx, rq, damage, "the upstream is assumed to be offline", circuitOpenError(rq, retry)), CacheStatus{})
	}
	// The stored copy that the answer may fall back on reads its bytes for the request as it came: the request the flight
	// runs holds the pass's slot, which is released when this function returns.
	held := heldCopy{en: en, found: found, lost: lost, doc: func(cs CacheStatus) *Document { return e.storedDocument(rq, restoredAt, en, cs) }}
	if doc, done, err := e.beforeFetch(ctx, rq, held); done {
		return doc, err
	}
	// Step 10: the collapsing protocol and the fetch.
	e.m.lookup(rem.Repo.Name.String(), Metadata, resultMiss)
	if found && !rq.background() { // a pass waits for the refresh: it has no client to answer with the stored copy
		st.refresh = time.Duration(rem.Settings.Cache.MetadataRefreshTimeoutSeconds) * time.Second
		st.holdsStale = e.mayServeStale(rem, en)
	}
	st.lost, st.damage = lost, damage
	rq, sctx, release, err := e.holdBackground(ctx, rq)
	if err != nil {
		return nil, err
	}
	defer release()
	res, end := e.collapse(sctx, rq, st)
	if end == endGone && rq.background() && errors.Is(context.Cause(sctx), ErrPreempted) {
		return nil, ErrPreempted
	}
	return e.metadataAnswer(ctx, rq, st, held, res, end)
}

// beforeFetch is steps 8 and 9 of R-REPO-025 for a request that has no fresh document to serve, the backoff of a lost one
// (Q-REPO-205) and the refusal the replica remembers (Q-REPO-744): done is true when they answer the request, with the document or the error.
func (e *Engine) beforeFetch(ctx context.Context, rq Request, held heldCopy) (doc *Document, done bool, err error) {
	rem := rq.Remote
	// Step 8: the negative entry, the replica's L1 first and then Valkey.
	if v, hit := e.neg.lookup(ctx, rem, rq.Path, rq.Variant); hit {
		if held.found {
			// The upstream answered 404 for a document the cache holds: the stored copy is served, and the upstream is not asked
			// again while the negative entry stands (R-REPO-029, Q-REPO-494).
			e.m.lookup(rem.Repo.Name.String(), Metadata, resultStale)
			return lackingSince(held.doc(servedGone()), v.sentAt), true, nil
		}
		e.m.lookup(rem.Repo.Name.String(), Metadata, resultNegative)
		if held.lost && !rq.background() {
			// The entry is stored, not gone, and lost, and a negative entry stands for the path (a 404 of another flight
			// that did not see the entry): the item exists, so its loss is the answer, not the 404 (Q-REPO-205).
			return nil, true, lostContent(ctx, held.en.ContentStatus, "the upstream answered that it does not have it", nil)
		}
		return negativeDocument(false, v.sentAt), true, nil
	}
	// Step 9: the cache-fill check.
	if !e.mayFill(ctx, rq) {
		if held.found {
			e.m.lookup(rem.Repo.Name.String(), Metadata, resultStale)
			return held.doc(servedStale()), true, nil
		}
		if held.lost && !rq.background() {
			return nil, true, lostContent(ctx, held.en.ContentStatus, "the caller may not fill the cache of "+rem.Repo.Name.String(), nil)
		}
		return nil, true, e.denyFill(ctx, rq)
	}
	if left, ok := e.backedOff(rq); held.lost && ok {
		return nil, true, unrepairedError(ctx, left) // the last fill could not restore it
	}
	if err := e.refusedBefore(rq); err != nil {
		// What this replica refused of the document is not fetched again (Q-REPO-744): the answer of a failed refresh, without one.
		if held.found && e.mayServeStale(rem, held.en) {
			e.m.lookup(rem.Repo.Name.String(), Metadata, resultStale)
			return held.doc(servedStale()), true, nil
		}
		e.m.lookup(rem.Repo.Name.String(), Metadata, resultRefused)
		return nil, true, withStatus(e.refetchOr(ctx, rq, held, err), refusedStatus())
	}
	return nil, false, nil
}

// refetchOr is the answer of a flight that failed: for a client's request of a lost document, the refetch's failure in Quader's
// words (refetchFailed, Q-REPO-701); for a background request's, the failure marked with its cause (refetching, Q-REPO-702); otherwise
// the failure.
func (e *Engine) refetchOr(ctx context.Context, rq Request, held heldCopy, err error) error {
	switch {
	case !held.lost:
		return err
	case rq.background():
		return refetching(held.en.ContentStatus, err)
	}
	return refetchFailed(ctx, held.en.ContentStatus, err)
}

// heldCopy is what a request read of the stored document before the flight: the entry, whether it serves (found), whether
// its object is lost, and the document of the entry with a status.
type heldCopy struct {
	en    entry
	found bool
	lost  bool
	doc   func(cs CacheStatus) *Document
}

// lostEntry reports whether a stored document's object is lost (R-STOR-027, Q-REPO-202), and logs it. One marked missing is
// looked for in the store again first, at most once per blob and interval (Q-STOR-153): an object that is back makes the entry
// serve again without an upstream fetch.
func (e *Engine) lostEntry(ctx context.Context, rq Request, en *entry) bool {
	if en.ContentStatus == "missing" && e.o.Blobs.RecheckMissing(ctx, blob.Digest(en.Digest), en.Size) {
		en.ContentStatus = "ok"
	}
	if !en.Damaged() {
		return false
	}
	e.noteDamaged(rq, en.Digest, en.ContentStatus)
	return true
}

func firstError(err error, blocked *errs.Error) error {
	if err != nil {
		return err
	}
	return blocked
}

// metadataAnswer turns the flight's result into the request's answer: the document
// the flight stored, a negative entry, or the stored copy when the refresh failed or
// ran past the refresh timeout.
func (e *Engine) metadataAnswer(ctx context.Context, rq Request, st *reqState, held heldCopy, res flightResult, end waitEnd) (*Document, error) {
	rem := rq.Remote
	switch end {
	case endGone:
		return nil, ctx.Err()
	case endTimeout:
		// The refresh runs on, detached; the client gets what is stored (R-REPO-027).
		e.m.lookup(rem.Repo.Name.String(), Metadata, resultStale)
		return held.doc(staleAfterFailure(0)), nil
	}
	if st.collapsed {
		e.m.collapsed.WithLabelValues(rem.Repo.Name.String()).Inc()
	}
	switch {
	case st.budget != nil:
		// Step 9a refused the request's own fetch: an expired document is served stale within maxStaleSeconds without
		// contacting the upstream, otherwise the answer is 429 (R-LIM-022, Q-LIM-9).
		if held.found && e.mayServeStale(rem, held.en) {
			e.m.lookup(rem.Repo.Name.String(), Metadata, resultStale)
			return held.doc(CacheStatus{Hit: true, Stale: true, Detail: detailStaleBudget}), nil
		}
		return nil, withStatus(st.budget, CacheStatus{})
	case st.share != nil:
		// The caller's bodies hold its share of the spool: the stored copy answers, as after any failed refresh.
		if held.found && e.mayServeStale(rem, held.en) {
			e.m.lookup(rem.Repo.Name.String(), Metadata, resultStale)
			return held.doc(staleAfterFailure(res.status)), nil
		}
		return nil, withStatus(e.refetchOr(ctx, rq, held, st.share), failedStatus(st.share, res.status))
	case res.own != nil:
		return nil, res.own // a background request's own outcome: pre-empted, the circuit is open, the spool is busy, rate-limited
	case isPaced(res.err) && rq.background():
		return nil, pacedFlight(rq, res.err)
	case errors.Is(res.err, upstream.ErrVersionNotStored) && rq.background():
		return nil, res.err // the run reads its repository again (Q-REPO-8400): the stored copy is no answer to it, whoever led the flight
	case isPaced(res.err) && held.found && e.mayServeStale(rem, held.en):
		// The refresh found no turn of the remote's pace: nothing was sent, and the stored copy answers at once (R-REPO-3270).
		e.m.lookup(rem.Repo.Name.String(), Metadata, resultStale)
		return held.doc(CacheStatus{Hit: true, Stale: true, Detail: detailStalePace, Collapsed: st.collapsed}), nil
	case isOfflineCut(res.err) && held.found:
		// The global offline switch cut the refresh: the stored copy answers, as it answers every request after the switch (step 6).
		AttemptLogOf(ctx).unrenewed(offlineStale(rem))
		e.m.lookup(rem.Repo.Name.String(), Metadata, resultStale)
		return held.doc(servedStale()), nil
	case errors.Is(res.err, errAddressLeft):
		// The held copy is of the address the repository has left, and the update dropped it: the client asks again (Q-REPO-85600).
		return nil, withStatus(res.err, failedStatus(res.err, res.status))
	case errors.Is(res.err, errs.ErrUpstreamMoved):
		// The upstream answered, and what it said is that the document lies elsewhere: the copy stored before the move is no answer to
		// it, whatever maxStaleSeconds says (R-REPO-029).
		return nil, withStatus(res.err, failedStatus(res.err, res.status))
	case res.err != nil:
		if held.found && e.mayServeStale(rem, held.en) {
			AttemptLogOf(ctx).unrenewed(res.err)
			e.m.lookup(rem.Repo.Name.String(), Metadata, resultStale)
			if _, remembered := heldRefusalOf(res.err); remembered {
				return held.doc(servedStale()), nil
			}
			return held.doc(staleAfterFailure(res.status)), nil
		}
		return nil, withStatus(e.refetchOr(ctx, rq, held, res.err), failedStatus(res.err, res.status))
	case res.negative && held.found:
		// The upstream deleted a document the cache holds: the stored copy is served, with the mark the 404 set (R-REPO-029,
		// Q-REPO-494).
		e.m.lookup(rem.Repo.Name.String(), Metadata, resultStale)
		return lackingSince(e.goneCopy(ctx, rq, held, res.status, st.collapsed), res.askedAt), nil
	case res.negative:
		return negativeDocument(st.collapsed, res.askedAt), nil
	case res.doc != nil:
		d := *res.doc
		d.Status.Collapsed = st.collapsed
		return &d, nil
	}
	return nil, errs.E(errs.Unavailable, errs.CodeUnavailable, "The refresh left no document to serve; retry.", errs.WithRetryAfter(time.Second))
}

func negativeDocument(collapsed bool, askedAt time.Time) *Document {
	return &Document{AskedAt: askedAt, Status: CacheStatus{Hit: true, Negative: true, Detail: detailNegative, Collapsed: collapsed}}
}

// lackingSince is the stored copy of a document the upstream does not have, with the time it was asked.
func lackingSince(d *Document, askedAt time.Time) *Document {
	d.AskedAt = askedAt
	return d
}

// fresh applies the freshness rules (R-REPO-027): the period has not run out on the
// database clock, no invalidation covers the entry (R-REPO-045), and, for
// EnsureCurrent, the entry was validated after the restore.
func (e *Engine) fresh(rem Remote, path string, en entry, restoredAt time.Time) bool {
	if en.TTL <= 0 {
		return false
	}
	if !e.MetadataValid(rem.id, path, en.ValidatedAt) {
		return false
	}
	return restoredAt.IsZero() || en.ValidatedAt.After(restoredAt)
}

// PageState says whether the remote stores the metadata document at path and variant, and whether a read of it now would be answered
// without asking the upstream: current is false for a stored document past its period or made stale by an invalidation (R-REPO-027,
// R-REPO-045), for one of another address (Q-REPO-206370) and for one whose object is missing or damaged (R-STOR-027); a document the
// upstream deleted is current until an invalidation is newer than its mark (R-REPO-029, Q-REPO-206360). It reads one row and asks
// nobody: a screen's read decides by it whether to renew the document in the background (Q-REPO-625).
func (e *Engine) PageState(ctx context.Context, rem Remote, path, variant string) (stored, current bool, err error) {
	en, found, err := e.getEntry(ctx, rem, path, variant)
	if err != nil {
		return false, false, err
	}
	stored, current = e.pageState(rem, path, en, found)
	return stored, current, nil
}

// DocumentState is how a stored metadata document stands, read without a request (R-REPO-048).
type DocumentState struct {
	// Stored: the repository stores the document, its variant "".
	Stored bool
	// Current: a read of it now would be answered without asking the upstream ([Engine.PageState]).
	Current bool
	// Voided: an invalidation covers it (R-REPO-045), so it was read with what the repository no longer goes by; of a document marked gone,
	// one that is newer than the mark.
	Voided bool
	// Age is the time since the upstream confirmed the document, on the database clock.
	Age time.Duration
	// VoidedAt is the time of the newest invalidation the entry records, zero for none: what was read of the document before it does not
	// count. The entry records it before the invalidation's row is deleted; until then [Engine.MetadataValid] knows it.
	VoidedAt time.Time
}

// DocumentStates reads how the metadata documents of a remote at paths stand, in one statement and asking nobody. A path without a
// stored document is not in the answer.
func (e *Engine) DocumentStates(ctx context.Context, rem Remote, paths []string) (map[string]DocumentState, error) {
	if len(paths) == 0 {
		return nil, nil
	}
	entries, err := e.documentEntries(ctx, rem, paths)
	if err != nil {
		return nil, err
	}
	out := make(map[string]DocumentState, len(entries))
	for path, en := range entries {
		out[path] = e.documentState(rem, path, en.entry, en.age)
	}
	return out, nil
}

// documentState is DocumentStates' decision on one stored document of the given age.
func (e *Engine) documentState(rem Remote, path string, en entry, age time.Duration) DocumentState {
	stored, current := e.pageState(rem, path, en, true)
	return DocumentState{Stored: stored, Current: current, Voided: stored && e.voided(rem, path, en), Age: age, VoidedAt: en.VoidedAt}
}

// voided says that an invalidation is newer than the upstream's answer the entry stands for: one the entry records, or one the replica
// holds.
func (e *Engine) voided(rem Remote, path string, en entry) bool {
	return en.VoidedAt.After(en.answeredAt()) || !e.MetadataValid(rem.id, path, en.answeredAt())
}

// MetadataValid says that no invalidation the replica holds covers what was read of the document at path at the given time of the database
// clock (R-REPO-045). One whose row is deleted is told by the document (DocumentState.VoidedAt).
func (e *Engine) MetadataValid(repoID int64, path string, at time.Time) bool {
	return e.o.Invalid == nil || e.o.Invalid.MetadataValid(repoID, path, at)
}

// pageState is PageState's decision on the entry read: a negative or an artifact entry is no stored page.
func (e *Engine) pageState(rem Remote, path string, en entry, found bool) (stored, current bool) {
	switch {
	case !found || en.Kind != entryMetadata:
		return false, false
	case en.Damaged():
		return true, false
	case en.Gone():
		return true, !e.voided(rem, path, en)
	}
	return true, e.fresh(rem, path, en, time.Time{})
}

// withinMaxStale applies cache.maxStaleSeconds (R-REPO-029): stale serving ends that
// long after the period ran out. 0 is unbounded.
func (e *Engine) withinMaxStale(rem Remote, en entry) bool {
	max := time.Duration(rem.Settings.Cache.MaxStaleSeconds) * time.Second
	return max <= 0 || -en.TTL <= max
}

// mayServeStale says whether an expired document may answer when the upstream cannot be asked: within cache.maxStaleSeconds, and
// always when the upstream deleted it. The bound waits for a newer copy the upstream may have; of a deleted document it has none,
// and the stored copy is what the cache keeps (R-REPO-029, Q-REPO-494).
func (e *Engine) mayServeStale(rem Remote, en entry) bool {
	return en.Gone() || e.withinMaxStale(rem, en)
}

// goneCopy is the stored copy a request held when the upstream answered 404 or 410 for its document, read again for the gone mark
// the answer set, so that a caller sees the document as deleted upstream ([Engine.goneGate]).
func (e *Engine) goneCopy(ctx context.Context, rq Request, held heldCopy, status int, collapsed bool) *Document {
	cs := servedGone()
	if status > 0 {
		cs = goneAfterAsking(status)
	}
	cs.Collapsed = collapsed
	d := held.doc(cs)
	if en, found, err := e.getEntry(ctx, rq.Remote, rq.Path, rq.Variant); err == nil && found && en.Digest == held.en.Digest {
		d.GoneAt = en.GoneAt
	}
	return d
}

// storedStatus is the status of a stored entry served from storage alone: a hit,
// and stale when its period has run out.
func (e *Engine) storedStatus(en entry) CacheStatus {
	if en.TTL > 0 {
		return hitStatus(en.TTL)
	}
	return servedStale()
}

// viewedDocument is the Document of a stored entry that a read answers from storage alone.
func (e *Engine) viewedDocument(rq Request, restoredAt time.Time, en entry) *Document {
	d := e.storedDocument(rq, restoredAt, en, e.storedStatus(en))
	_, current := e.pageState(rq.Remote, rq.Path, en, true)
	d.Outdated = !current
	return d
}

// document builds the Document of a stored entry. An object that turns out to be
// missing is 503 content_unavailable; the read marked its blob, so the next request
// fills the entry again (Q-REPO-202).
func (e *Engine) document(en entry, cs CacheStatus) *Document {
	d := &Document{
		Digest: en.Digest, Size: en.Size, MediaType: en.MediaType, FetchedAt: en.FetchedAt, ValidatedAt: en.ValidatedAt,
		ExpiresAt: en.ExpiresAt, GoneAt: en.GoneAt, ETag: en.ETag, LastModified: en.LastModified, Stale: cs.Stale, Status: cs,
		OfAnotherAddress: en.moved,
	}
	digest, size := en.Digest, en.Size
	d.Bytes = func(ctx context.Context) ([]byte, error) { return e.bytesOf(ctx, digest, size) }
	d.Open = func(ctx context.Context) (io.ReadCloser, error) { return e.openOf(ctx, digest, size) }
	d.OpenRange = func(ctx context.Context, off, n int64) (io.ReadCloser, error) {
		return e.openRangeOf(ctx, digest, size, off, n)
	}
	return d
}

// storedDocument is the Document of the entry a request found stored, before any flight: an object that turns out to be
// missing or damaged when the bytes are read or opened is filled again under the request path, once, for the request as it came
// ([Engine.refill], Q-REPO-203). The cache view and only-if-cached never contact the upstream and answer the 503. A stream
// that breaks after its first byte is not filled again: what was sent cannot be taken back.
func (e *Engine) storedDocument(rq Request, restoredAt time.Time, en entry, cs CacheStatus) *Document {
	d := e.document(en, cs)
	read, open, openRange := d.Bytes, d.Open, d.OpenRange
	again := func(ctx context.Context, err error) bool {
		return err != nil && items.ContentLost(err) && rq.Mode == Normal && !refilling(ctx, en.Digest)
	}
	d.Bytes = func(ctx context.Context) ([]byte, error) {
		b, err := read(ctx)
		if !again(ctx, err) {
			return b, err
		}
		ctx, doc, err := e.refill(ctx, rq, restoredAt, en.Digest, damageOf(err))
		if err != nil {
			return nil, err
		}
		return doc.Bytes(ctx)
	}
	d.Open = func(ctx context.Context) (io.ReadCloser, error) {
		rc, err := open(ctx)
		if !again(ctx, err) {
			return rc, err
		}
		ctx, doc, err := e.refill(ctx, rq, restoredAt, en.Digest, damageOf(err))
		if err != nil {
			return nil, err
		}
		return doc.Open(ctx)
	}
	d.OpenRange = func(ctx context.Context, off, n int64) (io.ReadCloser, error) {
		rc, err := openRange(ctx, off, n)
		if !again(ctx, err) {
			return rc, err
		}
		ctx, doc, err := e.refill(ctx, rq, restoredAt, en.Digest, damageOf(err))
		if err != nil {
			return nil, err
		}
		return doc.OpenRange(ctx, off, n)
	}
	return d
}

// bytesOf reads a stored document: the replica's cache by digest first, then the
// object store. The digest is the content address, so the cache can never make one
// replica answer differently from another (R-REPO-025). A document the cache does not
// keep is charged to the work of ctx until that ends (Q-ARCH-1566); one it keeps
// counts as a part of the cache.
func (e *Engine) bytesOf(ctx context.Context, d [32]byte, size int64) ([]byte, error) {
	if e.mdBytes != nil {
		if b, ok := e.mdBytes.Get(d); ok {
			return b, nil
		}
	}
	if e.keepsBytes(size) {
		b, err := e.readStored(ctx, d, size)
		if err == nil {
			e.keepBytes(d, b)
		}
		return b, err
	}
	release, err := workmem.Charge(ctx, size)
	if err != nil {
		return nil, err
	}
	b, err := e.readStored(ctx, d, size)
	if err != nil {
		release()
	}
	return b, err
}

// readStored reads a stored document into a buffer of its size, and on to its end, where the store verifies it (R-STOR-013).
func (e *Engine) readStored(ctx context.Context, d [32]byte, size int64) ([]byte, error) {
	rc, err := e.o.Blobs.Open(ctx, blob.Digest(d), size, blob.OpenOptions{})
	if err != nil {
		return nil, storedObjectError(ctx, err)
	}
	defer func() { _ = rc.Close() }()
	b := make([]byte, size)
	if _, err := io.ReadFull(rc, b); err != nil {
		return nil, storedBytesError(ctx, err)
	}
	if n, err := io.Copy(io.Discard, io.LimitReader(rc, 1)); err != nil || n > 0 {
		return nil, storedBytesError(ctx, firstNonNil(err, blob.ErrCorrupt))
	}
	return b, nil
}

// openOf opens a stored document as a stream (formats/conda.md R-CONDA-013): from the replica's cache by digest when it holds the
// bytes, else from the object store, whose read is verified as an artifact's (R-STOR-013) and is never put into the cache. A missing
// object is 503 content_unavailable, as for [Engine.bytesOf]; a read that fails after the first byte fails with the same errors.
func (e *Engine) openOf(ctx context.Context, d [32]byte, size int64) (io.ReadCloser, error) {
	if e.mdBytes != nil {
		if b, ok := e.mdBytes.Get(d); ok {
			return io.NopCloser(bytes.NewReader(b)), nil
		}
	}
	rc, err := e.o.Blobs.Open(ctx, blob.Digest(d), size, blob.OpenOptions{})
	if err != nil {
		return nil, storedObjectError(ctx, err)
	}
	return &storedStream{ctx: ctx, rc: rc}, nil
}

// openRangeOf opens n bytes of a stored document from off (formats/rubygems.md R-GEMS-016, Q-GEMS-44, ADR-763): from the replica's cache by digest
// when it holds the bytes, else a ranged read of the object store, which cannot be verified (R-STOR-013). A range outside the document
// is an internal error: the format checks the client's range against the document's size first.
func (e *Engine) openRangeOf(ctx context.Context, d [32]byte, size, off, n int64) (io.ReadCloser, error) {
	if off < 0 || n < 0 || off+n > size {
		return nil, errs.E(errs.Internal, errs.CodeInternal, "proxy: a range outside the stored document")
	}
	if e.mdBytes != nil {
		if b, ok := e.mdBytes.Get(d); ok {
			return io.NopCloser(bytes.NewReader(b[off : off+n])), nil
		}
	}
	rc, err := e.o.Blobs.Open(ctx, blob.Digest(d), size, blob.OpenOptions{Range: &object.ByteRange{Offset: off, Length: n}})
	if err != nil {
		return nil, storedObjectError(ctx, err)
	}
	return &storedStream{ctx: ctx, rc: rc}, nil
}

// storedStream maps the errors of a stored document's read as [Engine.bytesOf] does, for the request of ctx.
type storedStream struct {
	ctx context.Context
	rc  io.ReadCloser
}

func (s *storedStream) Read(p []byte) (int, error) {
	n, err := s.rc.Read(p)
	if err != nil && !errors.Is(err, io.EOF) {
		err = storedBytesError(s.ctx, err)
	}
	return n, err
}

func (s *storedStream) Close() error { return s.rc.Close() }

// keepsBytes says that the bytes cache takes a document of size bytes: one above an eighth of the budget is not kept.
func (e *Engine) keepsBytes(size int64) bool {
	return e.mdBytes != nil && size <= int64(e.o.Config.MetadataCacheBytes)/8
}

// keepBytes puts a document into the bytes cache where it takes one of that size.
func (e *Engine) keepBytes(d [32]byte, b []byte) {
	if e.keepsBytes(int64(len(b))) {
		e.mdBytes.Set(d, b)
	}
}

// keepSpooled is [Engine.keepBytes] of a document of size bytes that open reads: one the cache would not take is not read into memory
// for it.
func (e *Engine) keepSpooled(d [32]byte, size int64, open func() io.ReadSeeker) {
	if !e.keepsBytes(size) {
		return
	}
	if b, err := io.ReadAll(open()); err == nil {
		e.keepBytes(d, b)
	}
}

// notModified handles a 304: only the freshness moves, no body is transferred
// (R-REPO-027). It renews a document of the address that was asked and no other; where
// another one is stored by now, that one is the answer, as a stale copy (Q-REPO-206370). sameUs is for an
// answer that named the stored bytes by their digest, which says the same of a document of
// another address: the validated_at of the document it was compared with, 0 for a 304.
func (f *fetcher) notModified(ctx context.Context, resp *http.Response, sameUs int64) flightResult {
	e, rq := f.e, f.rq
	rem := rq.Remote
	// The upstream log record completes when the body is closed: the status of the answer the client gets is set before.
	// A 304, or the 2xx of a format's own revalidation request that says the document is unchanged (R-OCI-022).
	f.box.set(CacheStatus{Forwarded: "stale", FwdStatus: resp.StatusCode}.Header())
	_ = resp.Body.Close()
	f.exchanged() // no body is transferred: the upstream's share ends (Q-REPO-235)
	f.success(ctx)
	ttl := int64(rem.Settings.Cache.MetadataTTLSeconds)
	err := e.o.Runner.InTx(ctx, func(tx meta.Tx) error {
		if f.cutOff() {
			return errOfflineCut // the answer came before the switch, its renewal would commit after it (Q-REPO-606)
		}
		qs, err := queries(tx)
		if err != nil {
			return err
		}
		if err := f.holdRepository(ctx, tx, qs); err != nil {
			return err
		}
		_, err = qs.ProxyMetadataRenew(ctx, q.ProxyMetadataRenewParams{
			RepoID: rem.id, Path: rq.Path, Variant: rq.Variant, TtlSeconds: ttl, UpstreamEtag: resp.Header.Get("ETag"),
			RemoteUrl: f.cl.Settings().URL, UpstreamUrl: f.finalAddress(resp), SameUs: sameUs,
		})
		return err
	})
	if err != nil {
		return flightResult{err: err}
	}
	en, found, err := e.getEntry(ctx, rem, rq.Path, rq.Variant)
	if err != nil || !found {
		return flightResult{err: firstNonNil(err, errs.E(errs.Unavailable, errs.CodeUnavailable, "The stored document disappeared during its revalidation; retry.", errs.WithRetryAfter(time.Second)))}
	}
	cs := ofAsked(en, CacheStatus{Forwarded: "stale", FwdStatus: resp.StatusCode})
	return flightResult{doc: e.document(en, cs), status: resp.StatusCode}
}

// ofAsked is the status of a document read back after an exchange: the exchange's cs, or that of a stale copy where the document that is
// stored is of another address than the one that was asked (Q-REPO-206370).
func ofAsked(en entry, cs CacheStatus) CacheStatus {
	if en.moved {
		return staleAfterFailure(cs.FwdStatus)
	}
	return cs
}

func firstNonNil(a error, b error) error {
	if a != nil {
		return a
	}
	return b
}

// fillOutcome is what the fill transaction learned.
type fillOutcome struct {
	hadEntry  bool
	keptNewer bool
}

// metadata handles a 2xx for a document: the checks before the first byte, the
// transfer to the spool, the format's validation outside any transaction, the blob
// commit and the cache-fill transaction (R-REPO-025 step 10, R-ARCH-013).
func (f *fetcher) metadata(ctx context.Context, resp *http.Response, idle *atomic.Bool) flightResult {
	e := f.e
	if res, ok := f.admitBody(ctx, resp); !ok {
		return res
	}
	fetchedUs, err := e.dbNow(ctx)
	if err != nil {
		return flightResult{err: err}
	}
	// The upstream log record completes with the body, before this function returns.
	fwd := "uri-miss"
	if f.haveStored {
		fwd = "stale"
	}
	f.box.set(CacheStatus{Forwarded: fwd, FwdStatus: resp.StatusCode, Stored: true}.Header())
	body, bodyDone := f.bodyReader(ctx, resp, nil)
	sp, err := f.spool(ctx, body, resp.ContentLength)
	bodyDone()
	if err != nil {
		return f.bodyFailure(ctx, err, idle)
	}
	defer func() { _ = sp.Close() }()
	f.exchanged() // the body is read: the upstream's share ends, the commit below is quader's own work (Q-REPO-235)
	f.success(ctx)
	return f.fillDocument(ctx, resp, sp, fetchedUs)
}

// fillDocument stores the spooled document of the 2xx resp: the format's validation outside any transaction, the blob commit and the
// cache-fill transaction (R-REPO-025 step 10, R-ARCH-013). resp is the answer whose validators, media type and address the entry
// records: the GET's, or the 206 of an append-only document's tail ([fetcher.appendTail]).
func (f *fetcher) fillDocument(ctx context.Context, resp *http.Response, sp *items.Spooled, fetchedUs int64) flightResult {
	e, rq := f.e, f.rq
	rem := rq.Remote
	size := sp.Size
	ra, ok := sp.Section(0, size).(io.ReaderAt)
	if !ok {
		return flightResult{err: errs.E(errs.Internal, errs.CodeInternal, "The spooled document cannot be read at an offset.")}
	}
	prepared, err := rq.Adapter.PrepareFill(ctx, rq.Path, rq.Variant, ra, size)
	if err != nil {
		return f.refuse(ctx, asUpstreamError(err), sp.SHA256, resp.StatusCode) // the format refused the upstream's success (R-CUR-034)
	}
	var out fillOutcome
	_, err = e.o.Blobs.Commit(ctx, sp, f.fillLink(resp, sp, prepared, fetchedUs, &out))
	if err != nil {
		if ee, ok := errs.As(err); ok && ee.Code == errs.CodeObjectStoreUnavail {
			AttemptLogOf(ctx).unrenewed(errs.E(errs.Unavailable, errs.CodeObjectStoreUnavail,
				rem.Repo.Name.String()+" fetched the document, and it could not be stored.", errs.WithCause(err)))
			return f.unstoredDocument(sp, resp)
		}
		return flightResult{err: err}
	}
	en, found, err := e.getEntry(ctx, rem, rq.Path, rq.Variant)
	if err != nil || !found {
		return flightResult{err: firstNonNil(err, errs.E(errs.Unavailable, errs.CodeUnavailable, "The stored document disappeared after its fill; retry."))}
	}
	if en.Damaged() {
		// The format kept the stored document, whose object is lost: npm keeps a document that is newer than the upstream's
		// (R-NPM-024). Nothing can serve it until the upstream's copy is as new (Q-REPO-202); fetching it again before then
		// would end the same, on this replica (the backoff) and on the others (the flight is released stored, Q-REPO-205).
		e.noteUnrepaired(rq)
		return flightResult{err: unrepairedError(ctx, unrepairedBackoff), status: resp.StatusCode, unrepaired: true}
	}
	if en.Digest == [32]byte(sp.SHA256) {
		e.keepSpooled(en.Digest, size, sp.Reader)
	}
	cs := CacheStatus{Forwarded: "uri-miss", FwdStatus: resp.StatusCode, Stored: true}
	if out.hadEntry {
		cs.Forwarded = "stale"
	}
	cs = ofAsked(en, cs)
	f.box.set(cs.Header())
	return flightResult{doc: e.document(en, cs), status: resp.StatusCode}
}

// unstoredDocument serves a refreshed document that could not be stored because the
// object store is unavailable: it is served, the entries are not updated
// (R-REPO-025, R-STOR-036).
func (f *fetcher) unstoredDocument(sp *items.Spooled, resp *http.Response) flightResult {
	b, err := io.ReadAll(sp.Reader())
	if err != nil {
		return flightResult{err: err}
	}
	cs := CacheStatus{Forwarded: "uri-miss", FwdStatus: resp.StatusCode}
	f.e.log.Warn("the object store is unavailable: a refreshed document is served and not stored", "repo", f.rq.Remote.Repo.Name)
	d := &Document{Digest: sp.SHA256, Size: sp.Size, Status: cs}
	d.Bytes = func(context.Context) ([]byte, error) { return b, nil }
	d.Open = func(context.Context) (io.ReadCloser, error) { return io.NopCloser(bytes.NewReader(b)), nil }
	d.OpenRange = func(_ context.Context, off, n int64) (io.ReadCloser, error) {
		if off < 0 || n < 0 || off+n > int64(len(b)) {
			return nil, errs.E(errs.Internal, errs.CodeInternal, "proxy: a range outside the document")
		}
		return io.NopCloser(bytes.NewReader(b[off : off+n])), nil
	}
	return flightResult{doc: d, status: resp.StatusCode}
}

// bodyFailure maps an error of the transfer to the fetch's result.
func (f *fetcher) bodyFailure(ctx context.Context, err error, idle *atomic.Bool) flightResult {
	rem := f.rq.Remote
	var full *stagedRefusal
	switch {
	case f.cutOff():
		return flightResult{err: f.cutAnswer()} // the switch ended the transfer (Q-REPO-606)
	case errors.Is(err, errTooLargeBody):
		return f.refuse(ctx, f.tooLarge(-1), [32]byte{}, 0)
	case errors.As(err, &full):
		return f.stagedRefused(ctx, full)
	case errors.Is(err, blob.ErrBeyondSpool):
		return f.refuse(ctx, beyondSpool(err), [32]byte{}, 0)
	case f.rq.background() && errors.Is(err, blob.ErrSpoolFull):
		// The spool refused admission (R-STOR-004): the pass repeats the item after 5 s (R-REPO-052).
		return flightResult{own: &BackgroundWait{Reason: WaitSpoolBusy, After: spoolBusyWait}}
	case errors.Is(err, blob.ErrSpoolShare):
		return f.shareHeld(err)
	case idle.Load():
		return f.transportFailure(ctx, err, true)
	}
	if ee, ok := errs.As(err); ok {
		if ee.Code == errs.CodeUpstreamIntegrityMismatch {
			// A format's reader around the body found the bytes are not the digest the upstream announced (OCI: a tag's
			// Docker-Content-Digest, Q-OCI-120): the event and the counter an artifact's mismatch has, and no circuit count.
			f.e.m.integrity.WithLabelValues(rem.Repo.Name.String(), "mismatch").Inc()
			f.e.o.Audit.Record(ctx, f.e.event(f.rq, audit.EventProxyIntegrityMismatch, map[string]any{"path": f.rq.Path}))
		}
		if ee.Kind == errs.UpstreamFailed {
			return f.refuse(ctx, err, f.read.sum(), 0) // a format's reader
		}
		return flightResult{err: err} // the spool's own refusal (R-STOR-004)
	}
	f.slowedByClient = f.slowedByLeader()
	return f.transportFailure(ctx, err, false)
}

// errAddressLeft is the cause of a fetch whose answer came from an address the repository has left since (Q-REPO-85600). It is an
// [upstream.ErrVersionNotStored]: a background run reads its repository again (Q-REPO-8400).
var errAddressLeft = fmt.Errorf("proxy: the upstream address of the repository changed while the document was fetched: %w", upstream.ErrVersionNotStored)

// errSettingsLeft is the cause of a fetch that was sent with settings of the repository from before a change that invalidated what it
// stores, such as another credential (Q-REPO-192540). An [upstream.ErrVersionNotStored] as errAddressLeft is.
var errSettingsLeft = fmt.Errorf("proxy: the settings the repository asks its upstream with changed while the document was fetched: %w", upstream.ErrVersionNotStored)

// addressBound says that the shadowing check reads names from the adapter's documents ([AddressBound]).
func (f *fetcher) addressBound() bool {
	ab, ok := f.rq.Adapter.(AddressBound)
	return ok && ab.BoundToAddress()
}

// holdRepository shares the lock of the repository's settings and takes its row FOR KEY SHARE, before the entry, for an adapter that is
// [SettingsChecked] or [AddressBound]: an update of the settings takes that lock exclusively and then drops the entries. For an adapter
// bound to the address it refuses a document that was fetched from another one than the row has now, or with an earlier version of the
// configuration than the row's while an invalidation of all the repository stores is on record: the store would date it after that.
func (f *fetcher) holdRepository(ctx context.Context, tx meta.Tx, qs *q.Queries) error {
	sc, ok := f.rq.Adapter.(SettingsChecked)
	checked := ok && sc.ChecksWithSettings()
	bound := f.addressBound()
	if !checked && !bound {
		return nil
	}
	rem := f.rq.Remote
	const busy = "The settings of the repository are being changed"
	if err := cluster.LockSettings(ctx, tx, []int64{rem.id}, false, busy); err != nil {
		return err
	}
	rows, err := postgres.TakeRows(ctx, postgres.RepositoryWait(busy), func() ([]q.ProxyRepositoryKeyShareRow, error) {
		return qs.ProxyRepositoryKeyShare(ctx, rem.id)
	})
	if err != nil {
		return err
	}
	if !bound || len(rows) == 0 {
		return nil
	}
	var left error
	switch now := rows[0]; {
	case now.Url != f.cl.Settings().URL:
		left = errAddressLeft
	case now.Invalidated && now.ConfigVersion > rem.Repo.Version:
		left = errSettingsLeft
	default:
		return nil
	}
	return errs.E(errs.Unavailable, errs.CodeUnavailable,
		"The configuration of the repository "+rem.Repo.Name.String()+" changed while the request ran; send the request again.",
		errs.WithRetryAfter(time.Second), errs.WithCause(left))
}

// stillAsked is holdRepository for a 404, before it is remembered and before the format records what the upstream lacks: for an adapter
// bound to the address it is the error of an answer to settings the repository has left.
func (f *fetcher) stillAsked(ctx context.Context) error {
	if f.rq.Kind != Metadata || !f.addressBound() {
		return nil
	}
	return f.e.o.Runner.InTx(ctx, func(tx meta.Tx) error {
		qs, err := queries(tx)
		if err != nil {
			return err
		}
		return f.holdRepository(ctx, tx, qs)
	})
}

// standing decides between a fetched document and a locked entry that another address answered for, as its document's or as its mark's:
// the answer of the address the repository has now stands, whatever the two fetch times say (Q-REPO-206370). keep leaves the entry as it
// is; otherwise fetchedUs is the time the document is stored with, never before that of another address's document it is to replace. Where
// neither answer is of that address, or the entry is the asked one's alone, the times decide, as ever.
func (f *fetcher) standing(ctx context.Context, qs *q.Queries, l q.ProxyEntryLockRow, asked string, fetchedUs int64) (keep bool, us int64, err error) {
	marked := l.GoneUs != 0 && l.GoneRemoteUrl != asked
	if l.Kind != entryMetadata || l.RemoteUrl == asked && !marked {
		return false, fetchedUs, nil
	}
	now, err := qs.ProxyRepositoryAddress(ctx, f.rq.Remote.id)
	if err != nil || len(now) == 0 {
		return false, fetchedUs, err
	}
	if now[0] != asked {
		return now[0] == l.RemoteUrl || marked && now[0] == l.GoneRemoteUrl, fetchedUs, nil
	}
	if l.RemoteUrl != asked {
		fetchedUs = max(fetchedUs, l.FetchedUs)
	}
	return false, fetchedUs, nil
}

// fillLink is the link function of the blob commit: it runs in the cache-fill
// transaction (R-REPO-026 step 5). It locks the entry, lets the format write its
// rows, upserts the entry keeping the newer document, records the URL map, signals
// the change and writes the populate event, so that no fill exists without its
// event. It may run again after a restart of the transaction.
func (f *fetcher) fillLink(resp *http.Response, sp *items.Spooled, prepared Prepared, fetchedUs int64, out *fillOutcome) blob.LinkFunc {
	e, rq := f.e, f.rq
	rem := rq.Remote
	return func(ctx context.Context, tx meta.Tx) error {
		*out = fillOutcome{}
		if f.cutOff() {
			return errOfflineCut // the global offline switch took hold since the fetch was sent: nothing is stored (Q-REPO-606)
		}
		qs, err := queries(tx)
		if err != nil {
			return err
		}
		if err := f.holdRepository(ctx, tx, qs); err != nil {
			return err
		}
		locked, err := qs.ProxyEntryLock(ctx, q.ProxyEntryLockParams{RepoID: rem.id, Path: rq.Path, Variant: rq.Variant})
		if err != nil {
			return err
		}
		ev := FillEvent{
			Path: rq.Path, Variant: rq.Variant, Digest: sp.SHA256, Prepared: prepared, Upstream: f.cl.Settings().URL, FetchedAt: micro(fetchedUs),
			ETag: resp.Header.Get("ETag"), LastModified: lastModified(resp.Header),
		}
		wasGone, storedUs := false, fetchedUs
		if len(locked) > 0 {
			l := locked[0]
			if out.keptNewer, storedUs, err = f.standing(ctx, qs, l, ev.Upstream, fetchedUs); err != nil {
				return err
			}
			if out.keptNewer {
				return f.populated(ctx, tx)
			}
			ev.FetchedAt = micro(storedUs)
			wasGone = l.GoneUs != 0
			out.hadEntry = !wasGone
			ev.Replaces = !wasGone
			ev.StoredAt = micro(l.FetchedUs)
			copy(ev.StoredDigest[:], l.BlobSha256)
		}
		decision, err := rq.Adapter.OnFill(ctx, tx, ev)
		if err != nil {
			return err
		}
		keep := decision == FillKeepStored
		ttl := int64(rem.Settings.Cache.MetadataTTLSeconds)
		// keep renews the entry that is stored now, which a concurrent fill may have created
		// after this one read none; an entry that is there to renew decides, not Replaces. One
		// of another address is not renewed: the fetch times decide between the two.
		renewed := false
		if keep {
			rows, err := qs.ProxyMetadataRenew(ctx, q.ProxyMetadataRenewParams{
				RepoID: rem.id, Path: rq.Path, Variant: rq.Variant, TtlSeconds: ttl, UpstreamEtag: ev.ETag,
				RemoteUrl: ev.Upstream,
			})
			if err != nil {
				return err
			}
			renewed = len(rows) > 0
		}
		if !renewed {
			from := f.fetchedFrom(resp)
			rows, err := qs.ProxyMetadataUpsert(ctx, q.ProxyMetadataUpsertParams{
				RepoID: rem.id, Path: rq.Path, Variant: rq.Variant, BlobSha256: sp.SHA256[:], UpstreamUrl: from.URL, UpstreamPublic: from.Public,
				RemoteUrl: ev.Upstream, UpstreamEtag: ev.ETag, LastModifiedUs: unixMicro(ev.LastModified), FetchedUs: storedUs, TtlSeconds: ttl,
				Force: decision == FillReplaceStored, MediaType: mediaType(resp.Header.Get("Content-Type")),
			})
			if err != nil {
				return err
			}
			out.keptNewer = len(rows) == 0 // a newer document is stored: keep it (R-REPO-026)
		}
		if wasGone {
			if err := e.notifyState(tx, rem.id); err != nil {
				return err
			}
		}
		// The map follows the document that is stored: a fill that renewed the stored one, or lost
		// to a newer row, leaves the URLs of that document alone (R-NPM-024, R-REPO-043). The
		// early eviction of merged documents is the format's: OnFill signals the package it
		// stored, and a signal of the engine would carry no package (R-REPO-020).
		if !renewed && !out.keptNewer {
			if err := f.recordMappings(ctx, qs, prepared); err != nil {
				return err
			}
			if err := f.enterAliases(ctx, tx, qs, resp, sp, prepared); err != nil {
				return err
			}
			if h, ok := rq.Adapter.(DocumentHook); ok {
				if err := h.DocumentStored(ctx, tx, StoredDocument{
					Path: rq.Path, Variant: rq.Variant, Digest: sp.SHA256, MediaType: mediaType(resp.Header.Get("Content-Type")),
					Content: items.SpooledContent(sp), Data: prepared.Data,
				}); err != nil {
					return err
				}
			}
		}
		return f.populated(ctx, tx)
	}
}

// populated writes the populate event of a fill in its transaction.
func (f *fetcher) populated(ctx context.Context, tx meta.Tx) error {
	if f.rq.Populate == nil {
		return nil
	}
	return f.rq.Populate.Record(ctx, tx)
}

// finalAddress is the address the response came from, after redirects, in the one form of R-OPS-013 rule 7: the upstream_url of
// the entry and the item, the artifact.cached event and every answer and statement that shows it. A redirect's target (a signed
// address of a CDN or an object store) keeps the names of its query and none of its values.
// [keptAddress] bounds it.
func (f *fetcher) finalAddress(resp *http.Response) string {
	if resp.Request != nil && resp.Request.URL != nil {
		return keptAddress(observability.ScrubRequestURL(resp.Request), resp.Request.URL)
	}
	u := f.target0()
	return keptAddress(observability.ScrubURL(u), u)
}

// fetchedFrom is [fetcher.finalAddress] with whether every reader of the file may be told it: the settings the request was sent with
// decide, not those of a change since.
func (f *fetcher) fetchedFrom(resp *http.Response) items.UpstreamAddress {
	return f.openAddress(f.finalAddress(resp), f.target0(), f.cl)
}

// openAddress is an address a request of cl to asked led to, with whether every reader of the file may be told it: cl's upstream is a
// preset, asked is on that upstream's host or on one the preset names, and the request went without a credential (remote-curation.md
// Q-CUR-93310). The upstream decides and not the address's host: a redirect of a public registry ends at a host of its own, and an
// organization has a path of its own on a public one. A request to any other host went where the repository's own extraHosts let it.
func (f *fetcher) openAddress(address string, asked *url.URL, cl *upstream.Client) items.UpstreamAddress {
	return items.UpstreamAddress{URL: address, Public: !cl.SendsCredential() && f.presetReaches(asked, cl.Settings().URL)}
}

// presetReaches says that configured is the upstream of a preset of the repository's format and u on that upstream's host or on one of the
// preset's ExtraHosts.
func (f *fetcher) presetReaches(u *url.URL, configured string) bool {
	e, ok := catalog.Or(f.e.o.Catalog).Lookup(f.rq.Remote.Repo.Format)
	if !ok {
		return false
	}
	p, ok := e.PresetFor(configured)
	if !ok {
		return false
	}
	origin, err := url.Parse(p.URL)
	if err != nil {
		return false
	}
	hosts := make([]repository.ExtraHost, 0, len(p.ExtraHosts))
	for _, h := range p.ExtraHosts {
		hosts = append(hosts, repository.ExtraHost{Pattern: h.Pattern})
	}
	return upstream.Reachable(origin, hosts, u)
}

func lastModified(h http.Header) time.Time {
	t, err := http.ParseTime(h.Get("Last-Modified"))
	if err != nil {
		return time.Time{}
	}
	return t.UTC()
}

// enterAliases enters the fetched document under the further paths the format named (Prepared.Aliases): an item of the repository for
// the same blob and an artifact entry that names it, in the fill transaction, so that the document is served under each of the
// paths without a request to the upstream. A path that holds an entry already keeps it (an entry is never replaced, R-REPO-041).
func (f *fetcher) enterAliases(ctx context.Context, tx meta.Tx, qs *q.Queries, resp *http.Response, sp *items.Spooled, prepared Prepared) error {
	rq := f.rq
	rem := rq.Remote
	if len(prepared.Aliases) == 0 {
		return nil
	}
	from := f.fetchedFrom(resp)
	for _, path := range prepared.Aliases {
		if path == rq.Path {
			continue
		}
		if held, err := qs.ProxyEntryLock(ctx, q.ProxyEntryLockParams{RepoID: rem.id, Path: path, Variant: ""}); err != nil {
			return err
		} else if len(held) > 0 {
			continue
		}
		// The spool is the content the alias's storage hook reads (the signatures' detector, R-SIG-011): the blob it links may have been
		// written in this transaction, which a read of the object store cannot see yet.
		res, err := f.e.o.Items.LinkIn(ctx, tx, items.CommitSpec{
			Repo: rem.Repo, Path: repository.Cleaned{Path: path}, MediaType: mediaType(resp.Header.Get("Content-Type")),
			Origin: items.OriginFill, Upstream: from, MayOverwrite: true, Spooled: sp,
			Actor: auditActor(rq.Caller), Source: rq.Caller.Source, Endpoint: rq.Caller.Endpoint,
		}, sp.Digests)
		if err != nil {
			return err
		}
		if _, err := qs.ProxyArtifactInsert(ctx, q.ProxyArtifactInsertParams{
			RepoID: rem.id, Path: path, Variant: "", ItemID: res.Item.ID, BlobSha256: sp.SHA256[:], UpstreamUrl: from.URL, UpstreamPublic: from.Public,
			UpstreamEtag: resp.Header.Get("ETag"), LastModifiedUs: unixMicro(lastModified(resp.Header)),
		}); err != nil {
			return err
		}
	}
	return nil
}

// recordMappings writes the URL-map rows of a document (R-REPO-043). A path named by a document ([DocumentNamedArtifacts]) takes its row
// from that document alone, which may be the repository's one document naming the paths of every package (Q-REPO-570), and keeps it
// where it equals the address the format derives, since that address is never asked for it. Any other path takes its row only from a
// document of its own package, and none where the URL is the one the format derives from url and the path anyway. The rows are written in
// batches: an index can name the paths of a whole repository, 200,000 of them (Q-HELM-3810).
func (f *fetcher) recordMappings(ctx context.Context, qs *q.Queries, prepared Prepared) error {
	for ms := range slices.Chunk(prepared.Mappings, mappingBatch) {
		put, drop := f.mappingRows(ctx, ms)
		if len(drop) > 0 {
			if err := qs.ProxyUrlMapDelete(ctx, q.ProxyUrlMapDeleteParams{RepoID: f.rq.Remote.id, Paths: drop}); err != nil {
				return err
			}
		}
		if len(put) > 0 {
			p := q.ProxyUrlMapPutParams{RepoID: f.rq.Remote.id, RemoteUrl: f.cl.Settings().URL, Paths: slices.Sorted(maps.Keys(put))}
			for _, path := range p.Paths {
				p.UpstreamUrls = append(p.UpstreamUrls, put[path])
			}
			if err := qs.ProxyUrlMapPut(ctx, p); err != nil {
				return err
			}
		}
	}
	return nil
}

// mappingBatch is how many mappings of a document one statement writes.
const mappingBatch = 1000

// mappingRows are the URL-map rows a document's mappings ask for: the address of each path to record, and the paths whose row is dropped,
// one whose mapping names no address (URLMapping) among them.
// Where a path comes twice, the later mapping holds.
func (f *fetcher) mappingRows(ctx context.Context, ms []URLMapping) (put map[string]string, drop []string) {
	rq := f.rq
	put = make(map[string]string, len(ms))
	for _, m := range ms {
		named, take := f.recordsRow(m.Path)
		if !take {
			f.e.log.Debug("a document names an artifact of another package or document; the entry is ignored",
				"repo", rq.Remote.Repo.Name, "document", rq.Path, "package", rq.Package)
			continue
		}
		if m.Upstream == "" && !named {
			delete(put, m.Path)
			drop = append(drop, m.Path)
			continue
		}
		u, err := url.Parse(m.Upstream)
		if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
			continue
		}
		u.User, u.Fragment = nil, ""
		if !named {
			if def, err := rq.Adapter.UpstreamRequest(ctx, UpstreamBase{URL: f.cl.Origin()}, m.Path, ""); err == nil && def.URL.String() == u.String() {
				delete(put, m.Path)
				drop = append(drop, m.Path)
				continue
			}
		}
		put[m.Path] = u.String()
	}
	return put, drop
}

// recordsRow says whether the document being filled records the URL-map row of path (take), and whether path is named by a document
// ([DocumentNamedArtifacts]): such a path only by that document, any other only by a document of its own package.
func (f *fetcher) recordsRow(path string) (named, take bool) {
	rq := f.rq
	if dn, ok := rq.Adapter.(DocumentNamedArtifacts); ok {
		if doc, _, named := dn.NamingDocument(path); named {
			return true, doc == rq.Path
		}
	}
	return false, rq.Adapter.OwnPath(rq.Package, path)
}
