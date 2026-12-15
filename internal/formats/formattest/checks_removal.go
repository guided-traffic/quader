package formattest

import (
	"context"
	"fmt"
	"maps"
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
//     claim, a removal of its own, the caller's identity) fails there, as it fails in production;
//   - every removal of items the change made, again on a fresh Host after the seed for each reason a removal reaches the hook with
//     ("delete", "trash", "move", and "purge" of what the trash took): each takes the same files and the same versions, so what hangs
//     on a removed file (a
//     provenance file, a .mod, a signature, the tags of a manifest) follows it into the same removal whatever its reason (storage.md
//     Q-STOR-744); and the restore of the trash brings every file and version back (R-STOR-023);
//   - of a format whose removals the platform journals (Descriptor.RemovalJournal empty, storage.md Q-STOR-792), the journal's replay:
//     each removal's entry names the files its first event took with their digests, and on a fresh Host after the seed, which stands
//     for a backup from before the change, the replay takes without a request into the trash the files it holds live with those digests
//     and takes the same versions away as the change's removals took; the replay of the restore's entry brings every file and version
//     back. A format that journals with events of its own states why in RemovalJournal, and its kit replays nothing here;
//   - of a format that journals with events of its own, its journal (Fixture.Journaled): a removal for the reason "move" journals what
//     the same removal journals for "delete", so the source of a move comes back with no restore (storage.md Q-STOR-807).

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

// removalReasons returns the reasons a removal reaches OnItemsRemoved with (storage.md R-STOR-022, formats.ItemsEvent); "delete" is the one
// the others are compared with.
func removalReasons() []string { return []string{"delete", "trash", "move", "purge"} }

// removalOutcome is what a removal replayed for one reason took: the files and the package's versions, sorted, or the error that refused
// it, and what the format's own journal holds of it.
type removalOutcome struct {
	files, versions, journaled []string
	err                        error
}

// changeRemovals returns the paths of every removal of items the change began on h, a route's and one without a request, in order.
func changeRemovals(h *Host) [][]string {
	h.mu.Lock()
	defer h.mu.Unlock()
	var out [][]string
	for _, rm := range h.removals {
		if len(rm.paths) > 0 {
			out = append(out, slices.Clone(rm.paths))
		}
	}
	return out
}

// replayReasons is the third rule for a change case that ran on done: its removals, replayed for every reason, take the same files and
// versions as for "delete", and the restore of the trash's replay brings them back.
func (r *run) replayReasons(c ChangeCase, done *Host) {
	removals := changeRemovals(done)
	if len(removals) == 0 {
		return
	}
	what := fmt.Sprintf("change %q replayed for each reason", c.Name)
	var want removalOutcome
	for _, reason := range removalReasons() {
		h := r.host("")
		if c.Seed != nil {
			if err := c.Seed(h); err != nil {
				return // the first run reported a failing seed
			}
		}
		paths, versions, journaled := h.livePaths(), h.liveVersions(c.Package), r.journaled(h)
		got := removalOutcome{err: replay(h, reason, removals)}
		got.files, got.versions = goneFiles(paths, h.livePaths()), gone(versions, h.liveVersions(c.Package))
		if after := r.journaled(h); len(after) >= len(journaled) {
			got.journaled = after[len(journaled):]
		}
		if reason == "delete" {
			want = got
			r.journaledDelete = r.journaledDelete || got.err == nil && len(got.journaled) > 0
			continue
		}
		switch {
		case (got.err == nil) != (want.err == nil):
			r.failf("%s: the removal of %v fails with the reason %q (%v) and with \"delete\" (%v): a removal is refused or not whatever its reason (storage.md Q-STOR-744)",
				what, removals, reason, got.err, want.err)
			continue
		case got.err != nil:
			continue
		case !slices.Equal(got.files, want.files):
			r.failf("%s: the removal of %v takes the files %v with the reason %q and %v with \"delete\": what hangs on a removed file follows it into the same removal whatever its reason (storage.md Q-STOR-744)",
				what, removals, got.files, reason, want.files)
		case !slices.Equal(got.versions, want.versions):
			r.failf("%s: the removal of %v takes the versions %v of %q with the reason %q and %v with \"delete\" (storage.md Q-STOR-744)",
				what, removals, got.versions, c.Package, reason, want.versions)
		case reason == "move" && !slices.Equal(got.journaled, want.journaled):
			r.failf("%s: the removal of %v journals %q with the reason \"move\" and %q with \"delete\": a move journals the removal of its sources, or a restore brings them back (storage.md Q-STOR-807)",
				what, removals, got.journaled, want.journaled)
		}
		if reason == "trash" {
			r.restoreTrash(what, h, c.Package, removals, paths, versions)
		}
	}
}

// journaled is what the format's own journal holds on h (Fixture.Journaled), nil for a format without one.
func (r *run) journaled(h *Host) []string {
	if r.d.RemovalJournal == "" || r.fx.Journaled == nil {
		return nil
	}
	return r.fx.Journaled(h)
}

// ownJournal is the end of check 9 for a format with a journal of its own: the fixture shows the kit that journal, and a removal of a
// change case journaled something in it, so the comparison of the reasons compared something (storage.md Q-STOR-807).
func (r *run) ownJournal() {
	switch {
	case r.d.RemovalJournal == "":
	case r.fx.Journaled == nil:
		r.failf("the format journals its removals with events of its own (%s) and Fixture.Journaled does not show the kit that journal", r.d.RemovalJournal)
	case !r.journaledDelete:
		r.failf("no change case's removal journaled anything in the format's own journal (Fixture.Journaled): a removal of a version is journaled (storage.md Q-STOR-807)")
	}
}

// replay removes the removals' files on h for the reason, without a request. A purge reaches only what the trash took (storage.md
// R-STOR-022), so the files go to the trash first and their trash operations are purged.
func replay(h *Host, reason string, removals [][]string) error {
	ctx := context.Background()
	first := reason
	if reason == "purge" {
		first = "trash"
	}
	var paths []string
	for _, rm := range removals {
		if err := h.Remove(ctx, nil, first, rm...); err != nil {
			return err
		}
		paths = append(paths, rm...)
	}
	if reason == "purge" {
		return h.Purge(ctx, nil, paths...)
	}
	return nil
}

// restoreTrash restores what a trash took on h and holds that every file and version is back: before are the live paths and versions
// before the trash.
func (r *run) restoreTrash(what string, h *Host, name string, removals [][]string, before map[string]bool, versions []string) {
	var paths []string
	for _, rm := range removals {
		paths = append(paths, rm...)
	}
	if err := h.Restore(context.Background(), nil, paths...); err != nil {
		r.failf("%s: the restore of the trash fails: %v (R-STOR-023)", what, err)
		return
	}
	if missing := goneFiles(before, h.livePaths()); len(missing) > 0 {
		r.failf("%s: the restore of the trash leaves %v removed: a restore brings back the whole removal, its cascade included (storage.md Q-STOR-744)", what, missing)
	}
	if missing := gone(versions, h.liveVersions(name)); len(missing) > 0 {
		r.failf("%s: the restore of the trash leaves the versions %v of %q removed (R-STOR-023)", what, missing, name)
	}
}

// goneFiles returns the paths of before that after does not hold, sorted.
func goneFiles(before, after map[string]bool) []string {
	var out []string
	for _, p := range slices.Sorted(maps.Keys(before)) {
		if !after[p] {
			out = append(out, p)
		}
	}
	return out
}

// journaled is one removal's journal entry as the item store writes it (Q-STOR-792): each file its first event took, with its digest.
type journaled struct {
	paths   []string
	digests map[string][]byte
}

// journalOf returns the entries of the removals the change made on h, in order.
func journalOf(h *Host) []journaled {
	h.mu.Lock()
	defer h.mu.Unlock()
	var out []journaled
	for _, rm := range h.removals {
		if len(rm.paths) == 0 {
			continue
		}
		j := journaled{digests: map[string][]byte{}}
		for _, p := range rm.paths {
			if rec, ok := h.items[p]; ok {
				j.paths = append(j.paths, p)
				j.digests[p] = slices.Clone(rec.digests.SHA256)
			}
		}
		out = append(out, j)
	}
	return out
}

// withDigest returns the paths of j that h holds live with the entry's digests: what the replay of j takes (Q-STOR-792).
func withDigest(h *Host, j journaled) []string {
	h.mu.Lock()
	defer h.mu.Unlock()
	var out []string
	for _, p := range j.paths {
		if rec, ok := h.items[p]; ok && !rec.removed && slices.Equal(rec.digests.SHA256, j.digests[p]) {
			out = append(out, p)
		}
	}
	return out
}

// replayJournal is the fourth rule for a change case that ran on done; seeded holds the package's live versions after the seed.
func (r *run) replayJournal(c ChangeCase, done *Host, seeded []string) {
	if r.d.RemovalJournal != "" {
		return
	}
	entries := journalOf(done)
	if len(entries) == 0 {
		return
	}
	what := fmt.Sprintf("change %q replayed from the journal after a restore of a backup from before it", c.Name)
	h := r.host("")
	if c.Seed != nil {
		if err := c.Seed(h); err != nil {
			return // the first run reported a failing seed
		}
	}
	paths, versions := h.livePaths(), h.liveVersions(c.Package)
	var taken []string
	for _, j := range entries {
		files := withDigest(h, j)
		if len(files) == 0 {
			continue // what the backup does not hold with the entry's bytes: the replay leaves it
		}
		if err := h.Remove(context.Background(), nil, "trash", files...); err != nil {
			r.failf("%s: the replay of the removal of %v is refused: %v; the storage hook takes a journaled removal without its request (storage.md Q-STOR-792)",
				what, files, err)
			return
		}
		taken = append(taken, files...)
	}
	live := h.livePaths()
	for _, p := range taken {
		if live[p] {
			r.failf("%s: %s is still served after the replay of its removal (storage.md Q-STOR-792)", what, p)
		}
	}
	if got, want := gone(versions, h.liveVersions(c.Package)), gone(seeded, done.liveVersions(c.Package)); !slices.Equal(got, want) {
		r.failf("%s: the replay takes the versions %v of %q away and the change took %v: a backup's replay withholds what the removal took (storage.md Q-STOR-792)",
			what, got, c.Package, want)
	}
	if len(taken) == 0 {
		return
	}
	r.restoreTrash(what+", its restore replayed", h, c.Package, [][]string{taken}, paths, versions)
}
