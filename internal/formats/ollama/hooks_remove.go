package ollama

import (
	"context"
	"maps"
	"slices"
	"sort"
	"strings"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/ollama/rows"
)

// removedName groups what an event removed below one name.
type removedName struct {
	// tags are the removed tag items by tag: the version row the tag held and the manifest it named.
	tags map[string]formats.RemovedItem
	// manifests are the digests of the removed manifest items.
	manifests map[[32]byte]bool
	// blobs are the digests of the removed blob items.
	blobs map[[32]byte]bool
}

func (g *removedName) empty() bool {
	return len(g.tags) == 0 && len(g.manifests) == 0 && len(g.blobs) == 0
}

// groupRemoved sorts the removed items of an event by name. An item outside the layout is not the format's.
func groupRemoved(items []formats.RemovedItem) map[string]*removedName {
	out := map[string]*removedName{}
	for _, it := range items {
		name, kind, tail, ok := splitLayout(it.Item.Path)
		if !ok {
			continue
		}
		g := out[name]
		if g == nil {
			g = &removedName{tags: map[string]formats.RemovedItem{}, manifests: map[[32]byte]bool{}, blobs: map[[32]byte]bool{}}
			out[name] = g
		}
		switch kind {
		case dirTags:
			if tail != "" {
				g.tags[tail] = it
			}
		case dirManifests:
			if d, ok := ParseDigest(tail); ok {
				g.manifests[d] = true
			}
		case dirBlobs:
			if d, ok := ParseDigest(tail); ok {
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

// LockRemoval takes the package rows of the names the files at paths belong to, in name order, before the item store deletes the rows
// of the files: a manifest push takes the package row first and then the rows of the blobs it names (FOR SHARE), so a removal that
// deleted rows first and locked the package in the hook could wait for a push that waits for it.
func (f *Format) LockRemoval(ctx context.Context, _ formats.Tx, w formats.PackageWriter, repo formats.RepoRef, paths []string) error {
	if repo.Class != formats.Local {
		return nil
	}
	seen := map[string]bool{}
	var names []string
	for _, p := range paths {
		if name, kind, _, ok := splitLayout(p); ok && kind != dirBlobs && !seen[name] {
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

// OnItemsRemoved runs in the transaction that removed items of a repository: a raw delete through /files/ or the items API, a retention
// run, a cleanup and the cascade of the hook itself (R-OLL-005). Ollama sends no DELETE.
//
//   - A removed tag item takes its version row with it, and the manifest it named when no other tag names it.
//   - A removed manifest item takes its tags and its row, and the blobs and the children that no other manifest of the name names. A
//     manifest that a kept list names as its child keeps its row, which holds the child's blobs.
//   - A removed blob item is refused while a manifest of the name names it (Q-OLL-81 says when one in the trash can does); a child's blob
//     takes the child's row and the blobs no other manifest names.
//
// Every manifest whose row goes is recorded as ollama.manifest.deleted. The restore journal's entry is the item store's, with every file the
// removal took, its cascade included (R-OLL-020, Q-OLL-77); a removal a backup's replay repeats is hooks_replay.go's.
//
// The hook cascades through [formats.ItemsEvent.Cascade], which runs it again for what it removes. A manifest or a blob that another
// removal of the same delete takes as well, or that an event this removal cascaded from took, is no reference that refuses.
//
// Every reason takes the same items (storage.md Q-STOR-744): a tag or a model that goes to the trash takes its manifest, its blobs and its
// children into the same trash operation, and a restore brings them back together. The trash keeps the rows and records the deletion,
// which the trash is (storage.md Q-STOR-760); what a purge does is [onPurged].
func (f *Format) OnItemsRemoved(ctx context.Context, tx formats.Tx, e formats.ItemsEvent) error {
	if e.Repo.Class != formats.Local {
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
	names := make([]string, 0, len(groups))
	for n := range groups {
		names = append(names, n)
	}
	sort.Strings(names)
	for _, name := range names {
		on := onRemoved
		if e.Reason == "purge" {
			on = onPurged
		}
		if err := on(ctx, tx, st, e, name, groups[name]); err != nil {
			return err
		}
	}
	return nil
}

func onRemoved(ctx context.Context, tx formats.Tx, st Store, e formats.ItemsEvent, name string, g *removedName) error {
	// The lock every writer of the name takes first, so that a push and a removal of what it names are ordered. A removal of blobs alone
	// takes none and creates no package: the blob rows arbitrate (a push holds them FOR SHARE).
	var pkg formats.PackageRef
	if len(g.tags) > 0 || len(g.manifests) > 0 {
		var err error
		if pkg, _, err = e.Packages.EnsureLocked(ctx, e.Repo, name, name); err != nil {
			return err
		}
	}
	cascade := &cascader{ctx: ctx, tx: tx, st: st, e: e, name: name, g: g, removed: map[[32]byte]bool{}, stay: map[[32]byte]bool{}}
	changed := false
	tags := make([]string, 0, len(g.tags))
	for t := range g.tags {
		tags = append(tags, t)
	}
	sort.Strings(tags)
	for _, t := range tags {
		it := g.tags[t]
		if it.Version != 0 {
			if err := e.Packages.TrashOrDeleteVersion(ctx, it.Version, e.Reason != "trash"); err != nil {
				return err
			}
			changed = true
		}
		if e.Replay {
			continue
		}
		if err := cascade.tagRemoved(it.SHA256); err != nil {
			return err
		}
	}
	if err := cascade.complete(); err != nil {
		return err
	}
	if changed || len(g.manifests) > 0 {
		if _, _, err := e.Packages.BumpRevision(ctx, pkg); err != nil {
			return err
		}
	}
	return nil
}

// complete removes what the removed blobs and manifests take with them.
func (c *cascader) complete() error {
	if c.e.Replay {
		return c.replayed()
	}
	if err := c.blobsRemoved(sortedDigests(c.g.blobs)); err != nil {
		return err
	}
	for _, d := range sortedDigests(c.g.manifests) {
		if err := c.manifestRemoved(d); err != nil {
			return err
		}
	}
	return c.run()
}

// cascader decides the removals one event of one name causes and runs them at the end, once.
type cascader struct {
	ctx   context.Context
	tx    formats.Tx
	st    Store
	e     formats.ItemsEvent
	name  string
	g     *removedName
	paths []string
	// refs are the manifests that name a digest, as readHolders read them.
	refs map[[32]byte][][32]byte
	// removed are the manifests this event takes: its manifest items and the rows it drops (a list's child taken with its blob). The trash
	// keeps their rows, so their references refuse nothing, here or in the events the cascade runs. stay are the ones found to stay.
	removed, stay map[[32]byte]bool
}

func (c *cascader) add(p string) { c.paths = append(c.paths, p) }

// readHolders reads the manifests that name each of the targets, in one statement for all of them.
func (c *cascader) readHolders(targets [][32]byte) error {
	refs, err := c.st.ReferencedByAny(c.ctx, c.tx, c.e.Repo.ID, c.name, targets)
	if err != nil {
		return err
	}
	if c.refs == nil {
		c.refs = make(map[[32]byte][][32]byte, len(targets))
	}
	for _, d := range targets {
		c.refs[d] = refs[d]
	}
	return nil
}

func (c *cascader) run() error {
	if len(c.paths) == 0 {
		return nil
	}
	if c.e.Cascade == nil {
		return errs.E(errs.Internal, errs.CodeInternal, "This host cannot cascade the removal of a model.")
	}
	sort.Strings(c.paths)
	return c.e.Cascade(withRemoved(c.ctx, c.name, c.removed), slices.Compact(c.paths)...)
}

// tagRemoved removes the manifest a removed tag named when no other tag of the name names it (R-OLL-005: removing a model's last tag
// removes the model).
func (c *cascader) tagRemoved(sha []byte) error {
	if len(sha) != 32 {
		return nil
	}
	var d [32]byte
	copy(d[:], sha)
	if c.g.manifests[d] {
		return nil
	}
	tags, err := c.st.TagsPointingAt(c.ctx, c.tx, c.e.Repo.ID, c.name, d)
	if err != nil || len(tags) > 0 {
		return err
	}
	have, err := c.st.ExistingItems(c.ctx, c.tx, c.e.Repo.ID, []string{ManifestPath(c.name, DigestText(d))})
	if err != nil {
		return err
	}
	if len(have) > 0 {
		c.add(ManifestPath(c.name, DigestText(d)))
	}
	return nil
}

// holders are the manifests of the name that name the target and that this removal keeps, of what readHolders read of the target.
func (c *cascader) holders(target [32]byte) ([][32]byte, error) {
	var held [][32]byte
	for _, r := range c.refs[target] {
		if r == target {
			continue
		}
		stays, err := c.stays(r)
		if err != nil {
			return nil, err
		}
		if stays {
			held = append(held, r)
		}
	}
	return held, nil
}

// stays reports whether this removal keeps the manifest d. A manifest is stored as its own item, as the blob a list's child is, or as both
// (Q-OLL-8), and it goes when every live one of them goes. One that the same delete takes in another event or batch (ItemsEvent.InScope) is
// removed now, in this transaction, so that the transaction leaves no reference to what goes. A manifest in the trash can stays.
func (c *cascader) stays(d [32]byte) (bool, error) {
	if c.removed[d] || c.stay[d] || removedBefore(c.ctx, c.name, d) {
		return c.stay[d], nil
	}
	paths := []string{ManifestPath(c.name, DigestText(d)), BlobPath(c.name, DigestText(d))}
	live, err := c.st.ExistingItems(c.ctx, c.tx, c.e.Repo.ID, paths)
	if err != nil {
		return false, err
	}
	if len(live) == 0 && (c.g.manifests[d] || c.g.blobs[d]) {
		c.removed[d] = true
		return false, nil
	}
	var scoped []string
	for _, p := range paths {
		if _, ok := live[p]; !ok && len(live) > 0 {
			continue
		}
		in := false
		if c.e.InScope != nil {
			if in, err = c.e.InScope(c.ctx, p); err != nil {
				return false, err
			}
		}
		if in {
			scoped = append(scoped, p)
		} else if len(live) > 0 {
			c.stay[d] = true
			return true, nil
		}
	}
	if len(scoped) == 0 {
		c.stay[d] = true
		return true, nil
	}
	c.paths = append(c.paths, scoped...)
	c.removed[d] = true
	return false, nil
}

// blobsRemoved runs blobRemoved for every blob of the event, with what the database knows of all of them read once.
func (c *cascader) blobsRemoved(ds [][32]byte) error {
	if len(ds) == 0 {
		return nil
	}
	if err := c.readHolders(ds); err != nil {
		return err
	}
	recorded, err := c.st.ManifestsAmong(c.ctx, c.tx, c.e.Repo.ID, c.name, ds)
	if err != nil {
		return err
	}
	models := make(map[[32]byte]bool, len(recorded))
	for _, d := range recorded {
		models[d] = true
	}
	for _, d := range ds {
		if err := c.blobRemoved(d, models); err != nil {
			return err
		}
	}
	return nil
}

// blobRemoved refuses the removal of a blob a kept manifest names. A blob that is a child of a list has a row of its own: it goes with the
// blob unless the model's manifest item is stored as well, live or in the trash can, and takes the blobs no other manifest names; models are
// the digests that have such a row.
func (c *cascader) blobRemoved(d [32]byte, models map[[32]byte]bool) error {
	held, err := c.holders(d)
	if err != nil {
		return err
	}
	if len(held) > 0 {
		if err := c.refuse(d, held); err != nil {
			return err
		}
	}
	if !models[d] {
		return nil
	}
	if c.g.manifests[d] {
		return nil // the manifest item goes in this event and takes the row
	}
	own := []string{ManifestPath(c.name, DigestText(d))}
	stored, err := c.st.ExistingItems(c.ctx, c.tx, c.e.Repo.ID, own)
	if err != nil || len(stored) > 0 {
		return err
	}
	trashed, err := c.st.TrashedOnly(c.ctx, c.tx, c.e.Repo.ID, own)
	if err != nil || len(trashed) > 0 {
		return err
	}
	return c.dropRow(d, len(c.paths))
}

// refuse refuses the removal of a blob that the manifests held name (Q-OLL-81). A deletion into the trash can is refused by a live manifest
// alone: one in the trash can loses nothing by it, since the later deletion keeps the blob longer than the earlier one keeps the manifest, and
// the manifest's restore asks for the blob first. A permanent removal is refused by either. A row whose files are missing altogether still
// refuses.
func (c *cascader) refuse(d [32]byte, held [][32]byte) error {
	live, trashed, err := manifestFiles(c.ctx, c.tx, c.st, c.e.Repo.ID, c.name, held)
	if err != nil {
		return err
	}
	for _, m := range held {
		if live[m] || !trashed[m] {
			return errs.E(errs.Conflict, errs.CodeOllamaReferenced,
				"The blob "+DigestText(d)+" is named by the manifest "+DigestText(m)+" of "+c.name+" and cannot be deleted.")
		}
	}
	if c.e.Reason == "trash" {
		return nil
	}
	return errs.E(errs.Conflict, errs.CodeOllamaReferenced, "The blob "+DigestText(d)+" is named by the manifest "+DigestText(held[0])+" of "+
		c.name+", which lies in the trash can, and cannot be deleted. Restore that deletion or remove it from the trash can first.")
}

// manifestRemoved takes the tags of a removed manifest and, unless a kept list names it as a child whose blob is stored, its row and what
// only it names.
func (c *cascader) manifestRemoved(d [32]byte) error {
	before := len(c.paths)
	tags, err := c.st.TagsPointingAt(c.ctx, c.tx, c.e.Repo.ID, c.name, d)
	if err != nil {
		return err
	}
	for _, t := range tags {
		c.add(TagPath(c.name, t))
	}
	if err := c.readHolders([][32]byte{d}); err != nil {
		return err
	}
	held, err := c.holders(d)
	if err != nil {
		return err
	}
	if len(held) > 0 && !c.g.blobs[d] {
		blob, err := c.st.ExistingItems(c.ctx, c.tx, c.e.Repo.ID, []string{BlobPath(c.name, DigestText(d))})
		if err != nil {
			return err
		}
		if len(blob) > 0 {
			return nil // the model stays stored as the list's child, and nothing is recorded
		}
	}
	return c.dropRow(d, before)
}

// dropRow removes a manifest's row, cascades to the blobs and the children it named that no kept manifest of the name names, and
// records the manifest's deletion (R-OLL-020); before is the number of paths the cascade held before this manifest's removal. A trash
// cascades the same and keeps the row. A permanent removal keeps it, with every file it names, while an earlier deletion of the manifest lies
// in the trash can (Q-OLL-81).
func (c *cascader) dropRow(d [32]byte, before int) error {
	refs, err := c.st.References(c.ctx, c.tx, c.e.Repo.ID, c.name, d)
	if err != nil {
		return err
	}
	if c.e.Reason != "trash" {
		_, trashed, err := manifestFiles(c.ctx, c.tx, c.st, c.e.Repo.ID, c.name, [][32]byte{d})
		if err != nil {
			return err
		}
		if trashed[d] {
			c.stay[d] = true
			return c.recordDeleted(d, len(c.paths)-before)
		}
		if err := c.st.RemoveManifest(c.ctx, c.tx, c.e.Repo.ID, c.name, d); err != nil {
			return err
		}
	}
	c.removed[d] = true
	targets := make([][32]byte, len(refs))
	for i, r := range refs {
		targets[i] = r.Target
	}
	if err := c.readHolders(targets); err != nil {
		return err
	}
	for _, r := range refs {
		if c.g.blobs[r.Target] {
			continue
		}
		held, err := c.holders(r.Target)
		if err != nil {
			return err
		}
		if len(held) == 0 {
			c.add(BlobPath(c.name, DigestText(r.Target)))
		}
	}
	return c.recordDeleted(d, len(c.paths)-before)
}

// recordDeleted writes ollama.manifest.deleted for a manifest that left the name (R-OLL-020); deleted is the number of items the cascade
// removes for it.
func (c *cascader) recordDeleted(d [32]byte, deleted int) error {
	return c.st.RecordManifestDeleted(c.ctx, c.tx, rows.ManifestDeleted{
		RepoID: c.e.Repo.ID, RepoKey: c.e.Repo.Name.String(), Name: c.name, Digest: d, Deleted: deleted, Actor: c.e.Actor,
	})
}

func sortedDigests(m map[[32]byte]bool) [][32]byte {
	out := make([][32]byte, 0, len(m))
	for d := range m {
		out = append(out, d)
	}
	slices.SortFunc(out, func(a, b [32]byte) int { return strings.Compare(string(a[:]), string(b[:])) })
	return out
}

// removedKey is the context key of the manifests a removal took in the events a cascade ran from, by name.
type removedKey struct{}

// withRemoved adds the manifests of an event to those the removal took before it, for the events its cascade runs: the trash keeps their
// rows, so their references must not refuse what the cascade takes with them (a model's blobs, a list's children).
func withRemoved(ctx context.Context, name string, manifests map[[32]byte]bool) context.Context {
	if len(manifests) == 0 {
		return ctx
	}
	before, _ := ctx.Value(removedKey{}).(map[string]map[[32]byte]bool)
	out := maps.Clone(before)
	if out == nil {
		out = map[string]map[[32]byte]bool{}
	}
	merged := maps.Clone(before[name])
	if merged == nil {
		merged = map[[32]byte]bool{}
	}
	maps.Copy(merged, manifests)
	out[name] = merged
	return context.WithValue(ctx, removedKey{}, out)
}

// removedBefore reports whether an event the cascade ran from took the manifest d of the name.
func removedBefore(ctx context.Context, name string, d [32]byte) bool {
	before, _ := ctx.Value(removedKey{}).(map[string]map[[32]byte]bool)
	return before[name][d]
}

// onPurged completes a purge of the name's files in the trash can. A tag's version row is its item's own and goes with it. A manifest's row
// goes with the last file that holds the manifest, as its own item or as a list's child: the row stays while a live file or one of another
// deletion does (the same model pushed again, or deleted twice), whose restore and whose layers need it. Nothing refuses a purge, and it
// takes no file besides: the deletion put into the trash can all that went with it (storage.md Q-STOR-760).
func onPurged(ctx context.Context, tx formats.Tx, st Store, e formats.ItemsEvent, name string, g *removedName) error {
	ds := append(sortedDigests(g.manifests), sortedDigests(g.blobs)...)
	recorded, err := st.ManifestsAmong(ctx, tx, e.Repo.ID, name, ds)
	if err != nil || len(recorded) == 0 && len(g.tags) == 0 {
		return err
	}
	// Under the lock a push and another purge of the name take, the last of them sees what the others left.
	pkg, _, err := e.Packages.EnsureLocked(ctx, e.Repo, name, name)
	if err != nil {
		return err
	}
	for _, t := range slices.Sorted(maps.Keys(g.tags)) {
		if v := g.tags[t].Version; v != 0 {
			if err := e.Packages.TrashOrDeleteVersion(ctx, v, true); err != nil {
				return err
			}
		}
	}
	held, err := stillStored(ctx, e, name, recorded)
	if err != nil {
		return err
	}
	for _, d := range recorded {
		if held[d] {
			continue
		}
		if err := st.RemoveManifest(ctx, tx, e.Repo.ID, name, d); err != nil {
			return err
		}
	}
	_, _, err = e.Packages.BumpRevision(ctx, pkg)
	return err
}

// stillStored are the manifests among ds that a file holds after the removal of the event, live or in the trash can (ItemsEvent.Held): the
// manifest's own item or the blob a list's child is.
func stillStored(ctx context.Context, e formats.ItemsEvent, name string, ds [][32]byte) (map[[32]byte]bool, error) {
	paths := make([]string, 0, 2*len(ds))
	for _, d := range ds {
		paths = append(paths, ManifestPath(name, DigestText(d)), BlobPath(name, DigestText(d)))
	}
	held, err := e.Held(ctx, paths...)
	if err != nil {
		return nil, err
	}
	out := make(map[[32]byte]bool, len(ds))
	for _, d := range ds {
		out[d] = held[ManifestPath(name, DigestText(d))] || held[BlobPath(name, DigestText(d))]
	}
	return out, nil
}

// manifestFiles tells of the manifests ds which a live file holds and which one in the trash can does, whose path holds no live one. A
// manifest can be in both, and in neither when no file holds it.
func manifestFiles(ctx context.Context, tx formats.Tx, st Store, repoID int64, name string, ds [][32]byte) (live, trashed map[[32]byte]bool, err error) {
	live, trashed = map[[32]byte]bool{}, map[[32]byte]bool{}
	of := make(map[string][32]byte, 2*len(ds))
	paths := make([]string, 0, 2*len(ds))
	for _, d := range ds {
		for _, p := range []string{ManifestPath(name, DigestText(d)), BlobPath(name, DigestText(d))} {
			of[p] = d
			paths = append(paths, p)
		}
	}
	here, err := st.ExistingItems(ctx, tx, repoID, paths)
	if err != nil {
		return nil, nil, err
	}
	for p := range here {
		live[of[p]] = true
	}
	gone, err := st.TrashedOnly(ctx, tx, repoID, paths)
	if err != nil {
		return nil, nil, err
	}
	for p := range gone {
		trashed[of[p]] = true
	}
	return live, trashed, nil
}
