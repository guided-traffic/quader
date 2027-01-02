package proxy

import (
	"cmp"
	"context"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/blob"
	"github.com/guided-traffic/quader/internal/errs"
)

// storeAway is a blob store whose object store takes nothing: for err, or because it is unavailable.
type storeAway struct {
	BlobStore
	err error
}

func (s storeAway) Commit(context.Context, *blob.Spooled, blob.LinkFunc) (blob.CommitResult, error) {
	return blob.CommitResult{}, cmp.Or[error](s.err, errs.E(errs.Unavailable, errs.CodeObjectStoreUnavail, "The object store is unavailable."))
}

// TestR_STOR_019_ADocumentAnsweredWithoutItsRenewalSaysWhy: the engine answers a stored document past its period without an error when it
// cannot renew it, and the attempt's record keeps why: the refresh's own failure, the offline switch in words that do not say the document
// is not stored, a store that did not take what was fetched. The record says whether a request went to the upstream. A renewed document
// leaves no reason, and a request without a record is answered as before. Unit tier, a loopback upstream, documents of two bytes,
// milliseconds.
func TestR_STOR_019_ADocumentAnsweredWithoutItsRenewalSaysWhy(t *testing.T) {
	w := newLargeWorld(t, func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte("{}")) })
	rq := Request{
		Remote: w.rem, Path: "index", Kind: Metadata, Populate: mayPopulate{},
		Adapter: chargingAdapter{prepare: func(context.Context) error { return nil }},
	}
	held := heldCopy{found: true, doc: func(cs CacheStatus) *Document { return &Document{Status: cs} }}
	failed := errs.E(errs.UpstreamFailed, errs.CodeUpstreamError, "The upstream of it/r answered 502.")
	for _, tc := range []struct {
		name       string
		res        flightResult
		code, says string
	}{
		{"a failed refresh", flightResult{err: failed}, errs.CodeUpstreamError, "The upstream of it/r answered 502."},
		{"the offline switch", flightResult{err: offlineCut(w.rem)}, errs.CodeNotCachedOffline, "it/r is offline."},
		{"a renewed document", flightResult{doc: &Document{}}, "", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx := WithAttemptLog(t.Context())
			if _, err := w.e.metadataAnswer(ctx, rq, &reqState{}, held, tc.res, endDone); err != nil {
				t.Fatal(err)
			}
			log := AttemptLogOf(ctx)
			ee, ok := errs.As(log.Unrenewed())
			if ok != (tc.code != "") || ok && (ee.Code != tc.code || ee.Detail != tc.says) || log.Sent() {
				t.Errorf("%v, sent %v, want %q %q and nothing sent", log.Unrenewed(), log.Sent(), tc.code, tc.says)
			}
			if _, err := w.e.metadataAnswer(t.Context(), rq, &reqState{}, held, tc.res, endDone); err != nil {
				t.Errorf("without a record: %v", err)
			}
		})
	}
	t.Run("a circuit that is open", func(t *testing.T) {
		for paused, code := range map[bool]string{false: errs.CodeUpstreamAssumedOffline, true: errs.CodeUpstreamPause} {
			ee, ok := errs.As(circuitHold{retryAfter: 7 * time.Second, paused: paused}.stale())
			if !ok || ee.Code != code || ee.RetryAfter != 7*time.Second || strings.Contains(ee.Detail, "cache") {
				t.Errorf("paused %v: %+v, want %s", paused, ee, code)
			}
		}
	})
	t.Run("a store that takes nothing", func(t *testing.T) {
		w.e.o.Blobs = storeAway{}
		ctx := WithAttemptLog(t.Context())
		doc, err := w.e.Metadata(ctx, rq)
		if err != nil || doc.Status.Stored {
			t.Fatalf("%+v, %v, want the document unstored", doc, err)
		}
		log := AttemptLogOf(ctx)
		if ee, ok := errs.As(log.Unrenewed()); !ok || ee.Code != errs.CodeObjectStoreUnavail || !log.Sent() {
			t.Errorf("%v, sent %v, want object_store_unavailable after a request", log.Unrenewed(), log.Sent())
		}
	})
}
