package proxy

import (
	"context"
	"errors"
	"net/http"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/proxy/upstream"
)

// TestR_REPO_033_ARunsRefusedReadIsNotAnsweredFromTheStore: where a document's refresh was refused because another version of the
// repository is stored, a pass or a run gets the refusal, so that it reads its repository again, also with a stored copy at hand and
// whoever led the flight. A client's request gets the stored copy, and so does a run whose refresh failed at the upstream (Q-REPO-8400).
// Unit tier, no request.
func TestR_REPO_033_ARunsRefusedReadIsNotAnsweredFromTheStore(t *testing.T) {
	w := newLargeWorld(t, func(http.ResponseWriter, *http.Request) { t.Error("a request was sent") })
	stored := heldCopy{found: true, en: entry{TTL: -time.Minute}, doc: func(cs CacheStatus) *Document { return &Document{Stale: cs.Stale, Status: cs} }}
	refusal := errs.E(errs.Unavailable, errs.CodeUnavailable, "Changed.", errs.WithRetryAfter(time.Second), errs.WithCause(upstream.ErrVersionNotStored))
	failure := errs.E(errs.UpstreamFailed, errs.CodeUpstreamError, "The upstream answered 502.")
	for _, tc := range []struct {
		name     string
		priority Priority
		held     heldCopy
		err      error
		stale    bool
	}{
		{"a run with a stored copy", PriorityBackground, stored, refusal, false},
		{"a run without one", PriorityBackground, heldCopy{}, refusal, false},
		{"a client with a stored copy", PriorityClient, stored, refusal, true},
		{"a run whose upstream failed", PriorityBackground, stored, failure, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			rq := Request{Remote: w.rem, Path: "index", Kind: Metadata, Priority: tc.priority}
			doc, err := w.e.metadataAnswer(context.Background(), rq, &reqState{}, tc.held, flightResult{err: tc.err}, endDone)
			switch {
			case tc.stale && (err != nil || doc == nil || !doc.Stale):
				t.Fatalf("document %+v, err %v; want the stored copy, stale", doc, err)
			case !tc.stale && (doc != nil || !errors.Is(err, upstream.ErrVersionNotStored)):
				t.Fatalf("document %+v, err %v; want the refusal", doc, err)
			}
		})
	}
}
