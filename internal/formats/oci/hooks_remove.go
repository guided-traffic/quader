package oci

import (
	"context"
	"encoding/hex"
	"slices"
	"sort"
	"strings"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/oci/rows"
)

// removedName groups what an event removed below one image name.
type removedName struct {
	// tags are the removed tag items by tag: the version row the tag held and the manifest it pointed at.
	tags map[string]formats.RemovedItem
	// manifests are the digests of the removed manifest items.
	manifests map[[32]byte]bool
	// blobs are the digests of the removed blob items.
	blobs map[[32]byte]bool
}

func (g *removedName) empty() bool {
	return len(g.tags) == 0 && len(g.manifests) == 0 && len(g.blobs) == 0
}

// digestFromText reads "sha256:<hex>" as the 32 bytes it names.
func digestFromText(s string) (d [32]byte, ok bool) {
	if !ValidDigest(s) {
		return d, false
	}
	_, err := hex.Decode(d[:], []byte(strings.TrimPrefix(s, "sha256:")))
	return d, err == nil
}

func digestText(d [32]byte) string { return "sha256:" + hex.EncodeToString(d[:]) }

// groupRemoved sorts the removed items of an event by image name. An item outside the layout, or below a name outside the grammar, is
// not the format's.
func groupRemoved(items []formats.RemovedItem) map[string]*removedName {
	out := map[string]*removedName{}
	for _, it := range items {
		name, kind, tail, ok := splitLayout(it.Item.Path)
		if !ok || !ValidName(name) {
			continue
		}
		g := out[name]
		if g == nil {
			g = &removedName{tags: map[string]formats.RemovedItem{}, manifests: map[[32]byte]bool{}, blobs: map[[32]byte]bool{}}
			out[name] = g
		}
		switch kind {
		case dirTags:
			g.tags[tail] = it
		case dirManifests:
			if d, ok := digestFromText(tail); ok {
				g.manifests[d] = true
			}
		case dirBlobs:
			if d, ok := digestFromText(tail); ok {
				g.blobs[d] = true
			}
		}
	}
	for name, g := range out {
		if g.empty() {
			delete(out, name)
		}
	}
	return out
}

// LockRemoval takes the package rows of the image names the files at paths belong to, in name order, before the item store deletes the
// rows of the files: a manifest push takes the package row first and then the rows of the layers it names (FOR SHARE), so a removal that
// deleted rows first and locked the package in the hook could wait for a push that waits for it (the order of Q-OCI-61, ADR-164).
func (f *Format) LockRemoval(ctx context.Context, _ formats.Tx, w formats.PackageWriter, repo formats.RepoRef, paths []string) error {
	if repo.Class != formats.Local {
		return nil
	}
	seen := map[string]bool{}
	var names []string
	for _, p := range paths {
		if name, kind, _, ok := splitLayout(p); ok && kind != dirBlobs && ValidName(name) && !seen[name] {
			seen[name] = true
			names = append(names, name)
		}
	}
	sort.Strings(names)
	for _, name := range names {
		if _, _, err := w.EnsureLocked(ctx, repo, name, name); err != nil {
			return err
		}
	}
	return nil
}

// OnItemsRemoved runs in the transaction that removed items of an OCI repository: the DELETE of a tag, a manifest or a blob, a raw
// delete through /files/ or the items API, a retention run, the sweep of unreferenced blobs and the cascade of a hook itself. It is
// the one road every removal takes (R-OCI-018, Q-OCI-24).
//
//   - A removed tag item takes its version row with it.
//   - A removed manifest item takes its row and the references it names, its tags, its referrers (the manifests whose subject it is,
//     unless an index of the name lists them) and, for an index, every child manifest that no other manifest and no tag of the name
//     references; the hook cascades through [formats.ItemsEvent.Cascade], which runs it again for what it removes. It records the
//     audit event oci.manifest.deleted, raises the package's revision, and refuses, rolling the removal back, a manifest that an index of
//     the name lists.
//   - A removed blob item is refused while a manifest of the name references the blob.
//
// A manifest or a blob that another removal of the same event takes as well (a folder deleted with its subtree), or that an event this
// removal cascaded from took, is no reference that refuses.
//
// Every reason takes the same items (storage.md Q-STOR-744): a manifest that goes to the trash takes its tags, its referrers, its
// attachments and its children into the same trash operation, and a restore brings them back together. The trash keeps the rows
// (R-OCI-007), so the sweeps keep what a trashed manifest references, and records oci.manifest.deleted: the trash
// is the deletion (storage.md Q-STOR-760). The purge removes the rows and records nothing more. A purge leaves the rows of a manifest or
// a blob whose path holds another item: a live one (the same image pushed while the old item lay in the trash) or one of another deletion in
// the trash can (the same image deleted twice). They are that item's. A permanent removal leaves the row of a manifest whose earlier
// deletion lies in the trash can as well.
//
// A removal a backup's replay repeats (ItemsEvent.Replay, Q-OCI-359) is refused by nothing and takes no manifest below it: the source
// removed the items, so no manifest there named them, and the journal names whatever else went. What the restored database still holds and
// that names a removed item goes with it: the manifests that name a blob or list a manifest, and the tags of a manifest. The layers that
// no live manifest names any more go too, as the owner decided (Q-OCI-278).
//
// The ownership of the image name was decided before, in the same transaction, by the route and by the generic layer for a raw delete.
func (f *Format) OnItemsRemoved(ctx context.Context, tx formats.Tx, e formats.ItemsEvent) error {
	if e.Repo.Class != formats.Local && e.Repo.Class != formats.Remote {
		return nil
	}
	groups := groupRemoved(e.Items)
	if len(groups) == 0 {
		return nil
	}
	st, err := portOf(e.Data)
	if err != nil {
		return err
	}
	if e.Reason == "purge" {
		if groups, err = stillHeld(ctx, e, groups); err != nil {
			return err
		}
	}
	names := make([]string, 0, len(groups))
	for n := range groups {
		names = append(names, n)
	}
	sort.Strings(names)
	for _, name := range names {
		if e.Repo.Class == formats.Remote {
			err = f.onCacheRemoved(ctx, tx, st, e, name, groups[name])
		} else {
			err = f.onLocalRemoved(ctx, tx, st, e, name, groups[name])
		}
		if err != nil {
			return err
		}
	}
	return nil
}

// onCacheRemoved removes the rows of a remote repository's manifest with its alias item `<name>/_manifests/<digest>` (Q-OCI-34): the
// eviction of a metadata entry reaches no hook, the removal of that item does. A remote's tag documents and tags list own no row.
func (f *Format) onCacheRemoved(ctx context.Context, tx formats.Tx, st Store, e formats.ItemsEvent, name string, g *removedName) error {
	if len(g.manifests) == 0 {
		return nil
	}
	pkg, _, err := e.Packages.EnsureLocked(ctx, e.Repo, name, name)
	if err != nil {
		return err
	}
	var paths []string
	for _, d := range sortedDigests(g.manifests) {
		// Evicting a manifest evicts its attachments (signatures.md R-SIG-025): the stored referrers and the manifests of its attachment
		// tags, read before its row goes. The tag documents themselves are cache entries, not items.
		hang, err := cachedAttachments(ctx, tx, st, e.Repo.ID, name, d, g.manifests)
		if err != nil {
			return err
		}
		paths = append(paths, hang...)
		if e.Reason == "trash" {
			continue // the rows stay while the item is in the trash
		}
		if err := removeRow(ctx, tx, st, e, name, d); err != nil {
			return err
		}
	}
	if paths = slices.Compact(paths); len(paths) > 0 && e.Cascade != nil {
		if err := e.Cascade(ctx, paths...); err != nil {
			return err
		}
	}
	_, _, err = e.Packages.BumpRevision(ctx, pkg)
	return err
}

// attachmentTagPaths are the canonical paths of the attachment tags of a digest under an image name (Q-SIG-32): the referrers tag and
// cosign's .sig, .att and .sbom.
func attachmentTagPaths(name string, d [32]byte) []string {
	base := attachmentTagPrefix + hex.EncodeToString(d[:])
	return []string{TagPath(name, base), TagPath(name, base+attachmentSuffixSig), TagPath(name, base+attachmentSuffixAtt), TagPath(name, base+attachmentSuffixSBOM)}
}

// cachedAttachments are the alias items of a remote's referrers of d and of the manifests its attachment tag documents hold, which
// the same removal does not take already.
func cachedAttachments(ctx context.Context, tx formats.Tx, st Store, repoID int64, name string, d [32]byte, removed map[[32]byte]bool) ([]string, error) {
	var out []string
	referrers, err := st.SubjectManifests(ctx, tx, repoID, name, d)
	if err != nil {
		return nil, err
	}
	for _, r := range referrers {
		if !removed[r] {
			out = append(out, ManifestPath(name, digestText(r)))
		}
	}
	targets, err := st.TagTargets(ctx, tx, repoID, attachmentTagPaths(name, d))
	if err != nil {
		return nil, err
	}
	for _, t := range sortedTargets(targets) {
		if t != d && !removed[t] {
			out = append(out, ManifestPath(name, digestText(t)))
		}
	}
	sort.Strings(out)
	return out, nil
}

// sortedTargets are the digests of a TagTargets answer in path order.
func sortedTargets(m map[string][32]byte) [][32]byte {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	out := make([][32]byte, len(keys))
	for i, k := range keys {
		out[i] = m[k]
	}
	return out
}

// attachmentsOf are what a local manifest's removal takes besides its referrers (R-SIG-025): its attachment tags, and each manifest
// such a tag points at unless another tag of the name or a manifest the removal keeps references it. They are read in the removal's
// transaction, before the manifest's row goes.
func attachmentsOf(ctx context.Context, tx formats.Tx, e formats.ItemsEvent, st Store, name string, d [32]byte, removed map[[32]byte]bool) ([]string, error) {
	tagPaths := attachmentTagPaths(name, d)
	targets, err := st.TagTargets(ctx, tx, e.Repo.ID, tagPaths)
	if err != nil {
		return nil, err
	}
	attachment := map[string]bool{}
	for _, p := range tagPaths {
		_, _, tail, _ := splitLayout(p)
		attachment[tail] = true
	}
	var out []string
	for _, p := range tagPaths {
		t, ok := targets[p]
		if !ok {
			continue
		}
		out = append(out, p)
		if t == d || removed[t] {
			continue
		}
		keep, err := heldElsewhere(ctx, tx, e, st, name, t, removed, attachment)
		if err != nil {
			return nil, err
		}
		if !keep {
			out = append(out, ManifestPath(name, digestText(t)))
		}
	}
	return out, nil
}

// heldElsewhere reports whether a manifest stays: a manifest of the name that the removal keeps references it, or a tag other than the
// attachment tags being removed points at it.
func heldElsewhere(ctx context.Context, tx formats.Tx, e formats.ItemsEvent, st Store, name string, t [32]byte, removed map[[32]byte]bool, attachment map[string]bool) (bool, error) {
	refs, err := st.ReferencedBy(ctx, tx, e.Repo.ID, name, t)
	if err != nil {
		return false, err
	}
	held, _, err := outside(ctx, e, name, refs, removed)
	if err != nil || len(held) > 0 {
		return len(held) > 0, err
	}
	tags, err := st.TagsPointingAt(ctx, tx, e.Repo.ID, name, t)
	if err != nil {
		return false, err
	}
	for _, tag := range tags {
		if !attachment[tag] {
			return true, nil
		}
	}
	return false, nil
}

func (f *Format) onLocalRemoved(ctx context.Context, tx formats.Tx, st Store, e formats.ItemsEvent, name string, g *removedName) error {
	ctx = withRemoved(ctx, name, g.manifests)
	// The lock every writer of the name takes first (R-OCI-007), so that a manifest push and a removal of what it references are
	// ordered, and a refusal reads the references of a push that committed before. A name whose removal holds only blobs has no package
	// to lock and gets none: the blob rows arbitrate (a push holds them FOR SHARE), and the refusal below reads what the push committed.
	var pkg formats.PackageRef
	if len(g.tags) > 0 || len(g.manifests) > 0 {
		var err error
		if pkg, _, err = e.Packages.EnsureLocked(ctx, e.Repo, name, name); err != nil {
			return err
		}
	}
	// A tag item goes with its version row.
	tags := make([]string, 0, len(g.tags))
	for t := range g.tags {
		tags = append(tags, t)
	}
	sort.Strings(tags)
	changed := false
	for _, t := range tags {
		if v := g.tags[t].Version; v != 0 {
			if err := recordRemovedTag(ctx, tx, st, e, name, t, g.tags[t]); err != nil {
				return err
			}
			if err := e.Packages.TrashOrDeleteVersion(ctx, v, e.Reason != "trash"); err != nil {
				return err
			}
			changed = true
		}
	}
	// A blob that a manifest of the name still references is not removed. A manifest the same event removes is no reference.
	for _, d := range sortedDigests(g.blobs) {
		refs, err := st.ReferencedBy(ctx, tx, e.Repo.ID, name, d)
		if err != nil {
			return err
		}
		holders, scoped, err := outside(ctx, e, name, refs, g.manifests)
		if err != nil {
			return err
		}
		if holders, err = liveHolders(ctx, tx, st, e.Repo.ID, name, holders); err != nil {
			return err
		}
		if len(holders) > 0 && len(g.manifests) > 0 {
			with, err := followers(ctx, tx, st, e.Repo.ID, name, g.manifests)
			if err != nil {
				return err
			}
			holders = slices.DeleteFunc(holders, func(h [32]byte) bool {
				_, follows := with[h]
				if follows {
					scoped = append(scoped, h)
				}
				return follows
			})
		}
		if e.Replay {
			scoped, holders = append(scoped, holders...), nil
		}
		if len(holders) > 0 {
			return errs.E(errs.Conflict, errs.CodeOCIReferenced,
				"The blob "+digestText(d)+" is referenced by the manifest "+digestText(holders[0])+" of "+name+" and cannot be deleted.")
		}
		// A manifest the same delete takes in a later batch goes now, in this transaction: the batches of the job commit one by one, and a
		// batch that is refused or a job that is cancelled afterwards must not leave a manifest over a removed blob (Q-OCI-73).
		if err := f.removeWithThis(ctx, e, name, scoped); err != nil {
			return err
		}
	}
	for _, d := range sortedDigests(g.manifests) {
		if err := f.manifestRemoved(ctx, tx, st, e, name, d, g); err != nil {
			return err
		}
		changed = true
	}
	if e.Replay {
		if err := withholdLayers(ctx, tx, st, e, name, g); err != nil {
			return err
		}
	}
	if changed {
		if _, _, err := e.Packages.BumpRevision(ctx, pkg); err != nil {
			return err
		}
	}
	return nil
}

// recordRemovedTag records the manifest a removed tag named as an earlier image of the tag (R-OCI-058), for a delete and for the trash: the
// tag's page lists it when the tag is pushed again. A manifest the same removal took first records nothing (its row is gone), and one it
// takes later removes the record with its row.
func recordRemovedTag(ctx context.Context, tx formats.Tx, st Store, e formats.ItemsEvent, name, tag string, it formats.RemovedItem) error {
	if (e.Reason != "delete" && e.Reason != "trash") || len(it.SHA256) != 32 {
		return nil
	}
	in := rows.TagReplaced{RepoID: e.Repo.ID, Name: name, Tag: tag, Actor: e.Actor}
	copy(in.Digest[:], it.SHA256)
	return st.RecordTagReplaced(ctx, tx, in)
}

// manifestRemoved handles the removal of the manifest item with digest d: the refusal, the row, the cascade and the event.
func (f *Format) manifestRemoved(ctx context.Context, tx formats.Tx, st Store, e formats.ItemsEvent, name string, d [32]byte, g *removedName) error {
	// The index that lists the manifest must go first (R-OCI-018): a removal of the manifest alone would leave a dangling reference.
	refs, err := st.ReferencedBy(ctx, tx, e.Repo.ID, name, d)
	if err != nil {
		return err
	}
	holders, scoped, err := outside(ctx, e, name, refs, g.manifests)
	if err != nil {
		return err
	}
	if holders, err = liveHolders(ctx, tx, st, e.Repo.ID, name, holders); err != nil {
		return err
	}
	if e.Replay {
		scoped, holders = append(scoped, holders...), nil
	}
	if len(holders) > 0 {
		return errs.E(errs.Conflict, errs.CodeOCIReferenced,
			"The manifest "+digestText(d)+" is listed by the index "+digestText(holders[0])+" of "+name+"; delete the index first.")
	}
	if err := f.removeWithThis(ctx, e, name, scoped); err != nil {
		return err
	}
	// What hangs on the manifest is read before its row goes, because the references go with the row.
	tagsOf, err := st.TagsPointingAt(ctx, tx, e.Repo.ID, name, d)
	if err != nil {
		return err
	}
	if e.Replay {
		return f.replayedRemoval(ctx, tx, st, e, name, d, tagsOf)
	}
	referrers, err := st.SubjectManifests(ctx, tx, e.Repo.ID, name, d)
	if err != nil {
		return err
	}
	children, err := st.Children(ctx, tx, e.Repo.ID, name, d)
	if err != nil {
		return err
	}
	// The attachment tags of the digest and the manifests they point at follow it (signatures.md R-SIG-025).
	attached, err := attachmentsOf(ctx, tx, e, st, name, d, g.manifests)
	if err != nil {
		return err
	}
	trash := e.Reason == "trash"
	if !trash {
		if err := removeRow(ctx, tx, st, e, name, d); err != nil {
			return err
		}
	}
	var paths []string
	for _, t := range tagsOf {
		paths = append(paths, TagPath(name, t))
	}
	paths = append(paths, attached...)
	// A referrer that an index of the name lists stays: the index must go first, and the subject's deletion does not fail for it.
	for _, r := range referrers {
		if g.manifests[r] {
			continue
		}
		rrefs, err := st.ReferencedBy(ctx, tx, e.Repo.ID, name, r)
		if err != nil {
			return err
		}
		held, _, err := outside(ctx, e, name, rrefs, g.manifests)
		if err != nil {
			return err
		}
		if len(held) == 0 {
			paths = append(paths, ManifestPath(name, digestText(r)))
		}
	}
	// A child goes with its index only when nothing else names it: no other manifest of the name and no tag.
	for _, c := range children {
		if g.manifests[c] {
			continue
		}
		crefs, err := st.ReferencedBy(ctx, tx, e.Repo.ID, name, c)
		if err != nil {
			return err
		}
		held, _, err := outside(ctx, e, name, crefs, g.manifests)
		if err != nil {
			return err
		}
		if len(held) > 0 {
			continue
		}
		ctags, err := st.TagsPointingAt(ctx, tx, e.Repo.ID, name, c)
		if err != nil {
			return err
		}
		if len(ctags) == 0 {
			paths = append(paths, ManifestPath(name, digestText(c)))
		}
	}
	paths = slices.Compact(paths)
	if len(paths) > 0 {
		if e.Cascade == nil {
			return errs.E(errs.Internal, errs.CodeInternal, "This host cannot cascade the removal of a manifest.")
		}
		if err := e.Cascade(ctx, paths...); err != nil {
			return err
		}
	}
	if e.Reason == "purge" {
		return nil // the trash recorded and journaled the deletion (storage.md Q-STOR-760)
	}
	return st.RecordManifestDeleted(ctx, tx, rows.ManifestDeleted{
		RepoID: e.Repo.ID, RepoKey: e.Repo.Name.String(), Name: name, Digest: d, Deleted: len(paths), Actor: e.Actor,
	})
}

// withholdLayers takes the config and the layers of the manifests a replay removed that no live manifest of the name names: a withheld image
// is gone as a whole, a leaked secret in a layer included (Q-OCI-278). The replay brings them back with whatever names them ([Format.NamedBy]).
func withholdLayers(ctx context.Context, tx formats.Tx, st Store, e formats.ItemsEvent, name string, g *removedName) error {
	seen := map[[32]byte]bool{}
	var paths []string
	for _, d := range sortedDigests(g.manifests) {
		refs, err := st.References(ctx, tx, e.Repo.ID, name, d)
		if err != nil {
			return err
		}
		for _, r := range refs {
			if r.Kind != rows.KindBlob || g.blobs[r.Target] || seen[r.Target] {
				continue
			}
			seen[r.Target] = true
			by, err := st.ReferencedBy(ctx, tx, e.Repo.ID, name, r.Target)
			if err != nil {
				return err
			}
			held, scoped, err := outside(ctx, e, name, by, g.manifests)
			if err != nil {
				return err
			}
			if held, err = liveHolders(ctx, tx, st, e.Repo.ID, name, append(held, scoped...)); err != nil {
				return err
			}
			if len(held) == 0 {
				paths = append(paths, BlobPath(name, digestText(r.Target)))
			}
		}
	}
	live, err := st.ExistingItems(ctx, tx, e.Repo.ID, paths)
	if err != nil {
		return err
	}
	paths = slices.DeleteFunc(paths, func(p string) bool { _, ok := live[p]; return !ok })
	if len(paths) == 0 {
		return nil
	}
	return e.Cascade(ctx, paths...)
}

// replayedRemoval completes the removal of a manifest a replay repeats: its tags go with it, no manifest below it does (Q-OCI-359). A replay
// always moves to the trash, so the rows stay.
func (f *Format) replayedRemoval(ctx context.Context, tx formats.Tx, st Store, e formats.ItemsEvent, name string, d [32]byte, tags []string) error {
	paths := make([]string, len(tags))
	for i, t := range tags {
		paths[i] = TagPath(name, t)
	}
	if len(paths) > 0 {
		if err := e.Cascade(ctx, paths...); err != nil {
			return err
		}
	}
	return st.RecordManifestDeleted(ctx, tx, rows.ManifestDeleted{
		RepoID: e.Repo.ID, RepoKey: e.Repo.Name.String(), Name: name, Digest: d, Deleted: len(paths), Actor: e.Actor,
	})
}

// outside sorts the manifests of refs that are not removed by this event: held are those that stay (they refuse), scoped are those whose
// item belongs to the removal of a subtree in another event or batch (ItemsEvent.InScope), because a delete of a whole image name reaches
// the hook in events of at most 5,000 files, or in the batches of a job, and the blobs of a name sort before its manifests.
func outside(ctx context.Context, e formats.ItemsEvent, name string, refs [][32]byte, removed map[[32]byte]bool) (held, scoped [][32]byte, err error) {
	for _, r := range refs {
		if removed[r] || removedBefore(ctx, name, r) {
			continue
		}
		if e.InScope != nil {
			in, err := e.InScope(ctx, ManifestPath(name, digestText(r)))
			if err != nil {
				return nil, nil, err
			}
			if in {
				scoped = append(scoped, r)
				continue
			}
		}
		held = append(held, r)
	}
	return held, scoped, nil
}

// liveHolders drops those of the holding manifests whose item is in the trash can and not live: such a manifest is gone for the
// registry's clients (its pull answers 404), so it refuses the deletion of no blob and of no manifest it lists (Q-OCI-340). Its rows stay
// for a restore, which brings it back only with everything it names (OnItemsRestored). A row whose item is missing altogether still
// holds, as does a push in flight. The cascades still count a trashed manifest: a child or a referrer that a trashed index names stays
// live, so the index's restore finds it.
func liveHolders(ctx context.Context, tx formats.Tx, st Store, repoID int64, name string, holders [][32]byte) ([][32]byte, error) {
	if len(holders) == 0 {
		return nil, nil
	}
	paths := make([]string, len(holders))
	for i, h := range holders {
		paths[i] = ManifestPath(name, digestText(h))
	}
	trashed, err := st.TrashedOnly(ctx, tx, repoID, paths)
	if err != nil {
		return nil, err
	}
	out := holders[:0:0]
	for i, h := range holders {
		if !trashed[paths[i]] {
			out = append(out, h)
		}
	}
	return out, nil
}

// followers are the referrers that the removal of the manifests takes along (manifestRemoved), each with its subject: those the removal does
// not name itself and no manifest of the name lists. Quader's receipt is one: a move leaves it out of what it copies (VersionClosure), and it
// must hold no blob of the image it goes with.
func followers(ctx context.Context, tx formats.Tx, st Store, repoID int64, name string, manifests map[[32]byte]bool) (map[[32]byte][32]byte, error) {
	out := map[[32]byte][32]byte{}
	for _, d := range sortedDigests(manifests) {
		referrers, err := st.SubjectManifests(ctx, tx, repoID, name, d)
		if err != nil {
			return nil, err
		}
		for _, r := range referrers {
			if manifests[r] {
				continue
			}
			listed, err := st.ReferencedBy(ctx, tx, repoID, name, r)
			if err != nil {
				return nil, err
			}
			if len(listed) == 0 {
				out[r] = d
			}
		}
	}
	return out, nil
}

// removeWithThis removes, in the transaction of the event, the manifests that the same delete takes later: a blob or a manifest that
// they reference goes now, so the transaction leaves no reference to it. The cascade runs the hook for them, with its own refusals.
func (f *Format) removeWithThis(ctx context.Context, e formats.ItemsEvent, name string, manifests [][32]byte) error {
	if len(manifests) == 0 {
		return nil
	}
	if e.Cascade == nil {
		return errs.E(errs.Internal, errs.CodeInternal, "This host cannot cascade the removal of a manifest.")
	}
	paths := make([]string, len(manifests))
	for i, m := range manifests {
		paths[i] = ManifestPath(name, digestText(m))
	}
	return e.Cascade(ctx, paths...)
}

func sortedDigests(m map[[32]byte]bool) [][32]byte {
	out := make([][32]byte, 0, len(m))
	for d := range m {
		out = append(out, d)
	}
	slices.SortFunc(out, func(a, b [32]byte) int { return strings.Compare(string(a[:]), string(b[:])) })
	return out
}

// removedKey is the context key of the manifests a removal took in the events a cascade ran from, by image name.
type removedKey struct{}

// withRemoved adds the manifests of an event to those the removal took before it, for the events its cascade runs: the trash keeps their
// rows (R-OCI-007), so their references must not refuse what the cascade takes with them (an index's child, a referrer).
func withRemoved(ctx context.Context, name string, manifests map[[32]byte]bool) context.Context {
	if len(manifests) == 0 {
		return ctx
	}
	before, _ := ctx.Value(removedKey{}).(map[string]map[[32]byte]bool)
	out := make(map[string]map[[32]byte]bool, len(before)+1)
	for n, set := range before {
		out[n] = set
	}
	merged := make(map[[32]byte]bool, len(before[name])+len(manifests))
	for d := range before[name] {
		merged[d] = true
	}
	for d := range manifests {
		merged[d] = true
	}
	out[name] = merged
	return context.WithValue(ctx, removedKey{}, out)
}

// removedBefore reports whether an event the cascade ran from took the manifest d of the name.
func removedBefore(ctx context.Context, name string, d [32]byte) bool {
	before, _ := ctx.Value(removedKey{}).(map[string]map[[32]byte]bool)
	return before[name][d]
}

// stillHeld leaves out of a purge the manifests and blobs whose path holds another item: a live one, the same content pushed while the old
// item lay in the trash, or one of another deletion that a restore can bring back (ItemsEvent.Held). Their rows are that item's, and the purge of the old item
// takes none of them. A tag's version row is its own item's and goes with the purge.
func stillHeld(ctx context.Context, e formats.ItemsEvent, groups map[string]*removedName) (map[string]*removedName, error) {
	var paths []string
	for name, g := range groups {
		for d := range g.manifests {
			paths = append(paths, ManifestPath(name, digestText(d)))
		}
		for d := range g.blobs {
			paths = append(paths, BlobPath(name, digestText(d)))
		}
	}
	if len(paths) == 0 {
		return groups, nil
	}
	sort.Strings(paths)
	held, err := e.Held(ctx, paths...)
	if err != nil {
		return nil, err
	}
	for name, g := range groups {
		for d := range g.manifests {
			if held[ManifestPath(name, digestText(d))] {
				delete(g.manifests, d)
			}
		}
		for d := range g.blobs {
			if held[BlobPath(name, digestText(d))] {
				delete(g.blobs, d)
			}
		}
		if g.empty() {
			delete(groups, name)
		}
	}
	return groups, nil
}

// removeRow removes the row of a manifest whose item goes for good, unless an earlier deletion of the same manifest lies in the trash can: the
// row and the layers it names are what that one's restore needs.
func removeRow(ctx context.Context, tx formats.Tx, st Store, e formats.ItemsEvent, name string, d [32]byte) error {
	p := ManifestPath(name, digestText(d))
	held, err := e.Held(ctx, p)
	if err != nil || held[p] {
		return err
	}
	return st.RemoveManifest(ctx, tx, e.Repo.ID, name, d)
}
