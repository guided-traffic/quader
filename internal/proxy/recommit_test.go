package proxy

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"strconv"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/blob"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/items"
	"github.com/guided-traffic/quader/internal/uploads"
)

// countingHook is a format's fill hook that numbers its inspections; refuse, when set, answers them.
type countingHook struct {
	sharingAdapter
	inspected *int
	refuse    func(n int) error
}

func (countingHook) InspectsFill(string) bool { return true }

func (a countingHook) InspectFill(context.Context, string, *items.Spooled) (any, error) {
	*a.inspected++
	if a.refuse != nil {
		if err := a.refuse(*a.inspected); err != nil {
			return nil, err
		}
	}
	return *a.inspected, nil
}

// changingItems gives up its first changes commits, each because a stored document was replaced since the inspection.
type changingItems struct {
	*spoolingItems
	changes  int
	payloads []any
}

func (s *changingItems) Commit(ctx context.Context, spec items.CommitSpec) (items.CommitResult, error) {
	s.payloads = append(s.payloads, spec.Payload)
	if len(s.payloads) <= s.changes {
		return items.CommitResult{}, errs.DocumentChanged()
	}
	return s.spoolingItems.Commit(ctx, spec)
}

// TestR_ARCH_019_AReplacedDocumentHasTheFillInspectedAgain: a commit whose hook finds another stored document than its inspection read is
// repeated with a new inspection of the same bytes, three tries in all and one request to the upstream; the last one's failure is a
// retryable 503 of Quader's own with nothing stored. The engine of the large-file tests; bodies of 1 KiB; well under 0.1 s.
func TestR_ARCH_019_AReplacedDocumentHasTheFillInspectedAgain(t *testing.T) {
	refusal := errs.E(errs.UpstreamFailed, errs.CodeUpstreamIntegrityMismatch, "The hook refuses the body.")
	for i, c := range []struct {
		name     string
		changes  int
		refuse   func(n int) error
		payloads []any
		status   int // of the answer's error, 0 for a stored file
	}{
		{name: "the document stays", payloads: []any{1}},
		{name: "replaced once", changes: 1, payloads: []any{1, 2}},
		{name: "replaced twice", changes: 2, payloads: []any{1, 2, 3}},
		{name: "replaced each time", changes: 9, payloads: []any{1, 2, 3}, status: http.StatusServiceUnavailable},
		{name: "refused when it is read again", changes: 9, payloads: []any{1}, status: http.StatusBadGateway, refuse: func(n int) error {
			if n > 1 {
				return refusal
			}
			return nil
		}},
	} {
		t.Run(c.name, func(t *testing.T) {
			gets := 0
			w := newLargeWorld(t, func(rw http.ResponseWriter, _ *http.Request) {
				gets++
				rw.Header().Set("Content-Length", "1024")
				_, _ = rw.Write(bodyOf(1024))
			})
			its := &changingItems{spoolingItems: w.items, changes: c.changes}
			w.e.o.Items = its
			inspected := 0
			rq := w.artifact("mod/" + strconv.Itoa(i) + ".zip")
			rq.Adapter = countingHook{inspected: &inspected, refuse: c.refuse}
			_, results := w.client(rq)
			res := within(t, "the client's end", 5*time.Second, results)
			if !slices.Equal(its.payloads, c.payloads) || gets != 1 {
				t.Errorf("the commits had the inspections %v after %d requests, want %v after one", its.payloads, gets, c.payloads)
			}
			if c.status == 0 {
				if res.err != nil || !res.stored || w.items.commits.Load() != 1 {
					t.Errorf("the fill ended %+v with %d commits, want it stored once", res, w.items.commits.Load())
				}
				return
			}
			e, ok := errs.As(res.err)
			if !ok || e.Status() != c.status || w.items.commits.Load() != 0 {
				t.Errorf("the fill ended %+v with %d commits, want a %d and nothing stored", res, w.items.commits.Load(), c.status)
			}
			if c.status == http.StatusServiceUnavailable && (e.RetryAfter == 0 || e.Code == errs.CodeObjectStoreUnavail) {
				t.Errorf("the last try answers %+v, want a retryable failure that says nothing of the object store", e)
			}
		})
	}
}

// onceStaged is a staged fill that hands its commit one staged blob.
type onceStaged struct {
	stagedFill
	blob    *blob.Spooled
	commits int
}

func (f *onceStaged) Unstored() error { return nil }

func (f *onceStaged) Commit(ctx context.Context, commit uploads.CommitFunc) error {
	f.commits++
	return commit(ctx, f.blob, nil)
}

// TestR_ARCH_019_AStagedFillIsInspectedAgainOnItsStage: the repetition of a staged fill's commit runs on the blob that was staged, with a
// new inspection of its digests, and finalizes the fill once.
func TestR_ARCH_019_AStagedFillIsInspectedAgainOnItsStage(t *testing.T) {
	for _, c := range []struct{ changes, commits int }{{0, 1}, {1, 2}, {9, errs.DocumentTries}} {
		its := &changingItems{spoolingItems: &spoolingItems{}, changes: c.changes}
		inspected := 1
		staged := blob.Hashed(blob.Digests{Size: 5})
		fill := &onceStaged{blob: staged}
		_, err := commitStaged(t.Context(), its, fill, Request{Path: "a", Adapter: countingHook{inspected: &inspected}}, items.CommitSpec{Payload: 1, Spooled: staged})
		if len(its.payloads) != c.commits || its.payloads[c.commits-1] != any(c.commits) || fill.commits != 1 {
			t.Errorf("%d changes: the inspections %v and %d finalized fills, want %d and one", c.changes, its.payloads, fill.commits, c.commits)
		}
		if changed := errors.Is(err, errs.ErrDocumentChanged); changed != (c.changes >= errs.DocumentTries) {
			t.Errorf("%d changes end in %v", c.changes, err)
		}
	}
}

// unreadStagedHook is a hook that reads a body's bytes, and only of a file nothing was announced for.
type unreadStagedHook struct{ countingHook }

func (unreadStagedHook) InspectsUnlistedFill(string) bool { return true }

// TestR_ARCH_019_AStagedBodyItsHookWouldReadIsFetchedAgain: a file with announced digests is staged without its hook; where the commit asks
// for the hook then, the staged body cannot be read, so the fill ends in the retryable answer and the hook does not run.
func TestR_ARCH_019_AStagedBodyItsHookWouldReadIsFetchedAgain(t *testing.T) {
	its := &changingItems{spoolingItems: &spoolingItems{}, changes: 1}
	inspected := 0
	staged := blob.Hashed(blob.Digests{Size: 5})
	_, err := commitStaged(t.Context(), its, &onceStaged{blob: staged}, Request{Path: "a", Adapter: unreadStagedHook{countingHook{inspected: &inspected}}},
		items.CommitSpec{Spooled: staged})
	if !errs.IsDocumentChanged(err) || inspected != 0 || len(its.payloads) != 1 {
		t.Errorf("%v after %d inspections and %d commits, want the retryable answer after none and one", err, inspected, len(its.payloads))
	}
}
