package formattest

import (
	"context"
	"fmt"
	"net/http"
	"slices"
)

// The second half of check 9 (R-ARCH-009, R-ARCH-015, R-STOR-018): what a change leaves for the readers that are no request of the
// change. After every change case the kit holds:
//
//   - the revision VirtualAdapter.LocalDocument answers for the package to the package's rev_seq: the core's merged-metadata cache
//     of a virtual repository records that revision and serves its merged document while every local member's rev_seq is as
//     recorded, so a revision that lags the document never hits and one that runs ahead of it serves a document a change made stale.
//     A format without a package document (an APT archive) has none for the cache to keep, and a format whose virtual handlers
//     never ask Resolver.Metadata states it in Fixture.NoLocalDocument, and its LocalDocument renders no document;
//   - every removal of items a route began, again on a fresh Host after the seed as a removal without a request, the way a cleanup
//     rule, the files API's job or a retention run removes: it runs OnItemsRemoved, raises the package's rev_seq and takes the same
//     versions away as the route's removal took, and LocalDocument answers the revision it leaves. A hook that needs the request (a
//     claim, a removal of its own, the caller's identity) fails there, as it fails in production.

// localRevision is the first rule for the package after a change.
func (r *run) localRevision(what string, h *Host, name string) {
	va := r.f.Virtual()
	if va == nil || !r.d.PackageNames {
		return
	}
	p, ok := r.f.PackageDocumentPath(name)
	if !ok {
		return
	}
	ctx := context.Background()
	_, rev, found, err := va.LocalDocument(ctx, h.bareRequest(ctx, http.MethodGet, p.Path), h.Ref(), p, "")
	if r.fx.NoLocalDocument != "" {
		if err == nil && found {
			r.failf("%s: LocalDocument renders the document of %q, and Fixture.NoLocalDocument says the merged-metadata cache never asks it (%s)",
				what, name, r.fx.NoLocalDocument)
		}
		return
	}
	if err != nil {
		r.failf("%s: LocalDocument of %q fails: %v", what, name, err)
		return
	}
	if want := h.RevSeq(name); rev != want {
		r.failf("%s: LocalDocument of %q answers the revision %d and rev_seq is %d: the merged-metadata cache of a virtual repository keeps a member's document by the revision it was rendered at (R-ARCH-015)",
			what, name, rev, want)
	}
}

// requestRemovals returns the removals of items a route began on h, which check 9 replays without a request.
func requestRemovals(h *Host) []removal {
	h.mu.Lock()
	defer h.mu.Unlock()
	var out []removal
	for _, rm := range h.removals {
		if rm.request && len(rm.paths) > 0 {
			out = append(out, rm)
		}
	}
	return out
}

// gone returns the versions of before that after does not hold.
func gone(before, after []string) []string {
	var out []string
	for _, v := range before {
		if !slices.Contains(after, v) {
			out = append(out, v)
		}
	}
	return out
}

// replayRemovals is the second rule for a change case that ran on done; seeded holds the package's live versions after the seed.
// The removals the case's routes began are replayed in their order.
func (r *run) replayRemovals(c ChangeCase, done *Host, seeded []string) {
	removals := requestRemovals(done)
	if len(removals) == 0 {
		return
	}
	what := fmt.Sprintf("change %q replayed as a removal without a request", c.Name)
	h := r.host("")
	if c.Seed != nil {
		if err := c.Seed(h); err != nil {
			return // the first run reported a failing seed
		}
	}
	before, versions := h.RevSeq(c.Package), h.liveVersions(c.Package)
	h.mu.Lock()
	h.hooks = nil
	h.mu.Unlock()
	var paths []string
	for _, rm := range removals {
		paths = append(paths, rm.paths...)
		if err := h.Remove(context.Background(), nil, "delete", rm.paths...); err != nil {
			r.failf("%s: the removal of %v fails: %v (R-STOR-018)", what, rm.paths, err)
			return
		}
	}
	if slices.Contains(r.hooks(), "OnItemsRemoved") && !slices.Contains(h.HooksRun(), "OnItemsRemoved") {
		r.failf("%s: OnItemsRemoved did not run", what)
	}
	if after := h.RevSeq(c.Package); after <= before {
		r.failf("%s: rev_seq of %q is %d before and %d after the removal of %v: a removal without a request changes the package's documents as the route's removal does (R-STOR-018)",
			what, c.Package, before, after, paths)
	}
	if got, want := gone(versions, h.liveVersions(c.Package)), gone(seeded, done.liveVersions(c.Package)); !slices.Equal(got, want) {
		r.failf("%s: the removal of %v takes the versions %v of %q away and the route's removal took %v: the removal hook, not the route, keeps a package's versions (R-STOR-018)",
			what, paths, got, c.Package, want)
	}
	r.localRevision(what, h, c.Package)
}
