package ollama

import (
	"context"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/ollama/rows"
)

// The copy of a model's tag to another repository (formats/ollama.md R-OLL-005, Q-OLL-61, Q-OLL-62; storage.md R-STOR-119):
// VersionClosure names what a tag needs to be whole in the target, OnItemsCopied writes the target's rows once the platform linked those
// items to the source's blobs. No byte is read: the closure is walked over the source's rows, and the target's rows are the source's.
//
// The copy may rename: a tag lands under another name or as another tag, since digests do not change and every path the closure names
// is built from the target's name (Descriptor.CopyRenames).

var (
	_ formats.VersionCopier = (*Format)(nil)
	_ formats.ItemsCopier   = (*Format)(nil)
)

// maxClosureManifests bounds the manifests one copied tag takes along, a list with its children (Q-OLL-61): a list names one model per
// runner and format, far below it, and a graph above it is refused before anything is read further.
const maxClosureManifests = 4096

// VersionClosure implements formats.VersionCopier (Q-OLL-61): the closure of the tag v.Version of v.Package is the tag, the manifest it
// names, and a model's config and layers; for a model list, each child, which the layout stores as a blob of the name (Q-OLL-8), with the
// child's config and layers. Each item lands at the same place under v.TargetPackage, the tag as v.TargetVersion.
//
// A local repository holds every item its manifests name. A remote holds what its clients pulled: an item of the closure its cache does
// not hold is refused with ollama_not_cached, and so is the copy (Q-OLL-62). A remote's tag is a cached document, no item: the target's
// tag item is linked to the manifest item the document names. A manifest the journal replay withheld is refused with
// ollama_manifest_unknown, as a pull of it is.
func (f *Format) VersionClosure(ctx context.Context, ports formats.DataPorts, repo formats.RepoRef, v formats.CopyVersion) ([]formats.ClosureItem, error) {
	name, tag, err := copySource(v)
	if err != nil {
		return nil, err
	}
	toName, toTag, err := copyTarget(v)
	if err != nil {
		return nil, err
	}
	st, err := hostPort(ports)
	if err != nil {
		return nil, err
	}
	path := TagPath(name, tag)
	targets, err := st.TagTargets(ctx, nil, repo.ID, []string{path})
	if err != nil {
		return nil, err
	}
	root, ok := targets[path]
	if !ok {
		return nil, errs.E(errs.NotFound, errs.CodeNotFound, "The repository holds no tag "+tag+" of "+name+".")
	}
	w := &closureWalk{st: st, repo: repo, name: name, seen: map[[32]byte]bool{}, blobSeen: map[[32]byte]bool{}}
	if err := w.walk(ctx, root); err != nil {
		return nil, err
	}
	return w.items(ctx, path, root, toName, toTag)
}

// copySource folds the source's name and tag; a pair outside the grammar names no tag the repository holds.
func copySource(v formats.CopyVersion) (name, tag string, err error) {
	name, okName := FoldName(v.Package)
	tag, okTag := FoldTag(v.Version)
	if !okName || !okTag {
		return "", "", errs.E(errs.NotFound, errs.CodeNotFound, "The repository holds no tag "+v.Version+" of "+v.Package+".")
	}
	return name, tag, nil
}

// copyTarget folds the target's name and tag, as a push stores them (Q-OLL-3); one outside the grammar is refused with invalid_name or
// invalid_version.
func copyTarget(v formats.CopyVersion) (name, tag string, err error) {
	name, ok := FoldName(v.TargetPackage)
	if !ok {
		return "", "", errs.E(errs.Unprocessable, errs.CodeInvalidName, "The target name "+v.TargetPackage+" is not a model name: <namespace>/<model>.")
	}
	tag, ok = FoldTag(v.TargetVersion)
	if !ok {
		return "", "", errs.E(errs.Unprocessable, errs.CodeInvalidVersion, "The target tag "+v.TargetVersion+" is not a tag of a model.")
	}
	return name, tag, nil
}

// closureWalk walks the manifest graph of one tag over the source's rows.
type closureWalk struct {
	st   Store
	repo formats.RepoRef
	name string
	seen map[[32]byte]bool
	// held are the recorded manifests in walk order, child says which of them a list names; missing the children a held list names
	// that have no row.
	held, missing [][32]byte
	child         map[[32]byte]bool
	blobs         [][32]byte
	blobSeen      map[[32]byte]bool
}

// walk reads the graph from root breadth first: per manifest its row and its references.
func (w *closureWalk) walk(ctx context.Context, root [32]byte) error {
	w.child = map[[32]byte]bool{}
	queue := [][32]byte{root}
	for len(queue) > 0 {
		d := queue[0]
		queue = queue[1:]
		if w.seen[d] {
			continue
		}
		w.seen[d] = true
		if len(w.seen) > maxClosureManifests {
			return errs.E(errs.Unprocessable, errs.CodeCopyNotSupported, "The model names more than 4096 manifests; a copy takes it no further.")
		}
		found, err := w.st.HasManifest(ctx, nil, w.repo.ID, w.name, d)
		if err != nil {
			return err
		}
		if !found {
			w.missing = append(w.missing, d)
			continue
		}
		w.held = append(w.held, d)
		refs, err := w.st.References(ctx, nil, w.repo.ID, w.name, d)
		if err != nil {
			return err
		}
		for _, r := range refs {
			switch {
			case r.Kind == rows.KindChild:
				w.child[r.Target] = true
				queue = append(queue, r.Target)
			case !w.blobSeen[r.Target]:
				w.blobSeen[r.Target] = true
				w.blobs = append(w.blobs, r.Target)
			}
		}
	}
	return nil
}

// manifestPath is where a manifest of the closure is stored under a name: the tag's manifest by digest, a list's child as a blob.
func (w *closureWalk) manifestPath(name string, d [32]byte) string {
	if w.child[d] {
		return BlobPath(name, DigestText(d))
	}
	return ManifestPath(name, DigestText(d))
}

// items lists the closure: the tag, the manifests and the blobs, each at its place under the target name, with the refusal of an item
// the source cannot give.
func (w *closureWalk) items(ctx context.Context, srcTag string, root [32]byte, toName, toTag string) ([]formats.ClosureItem, error) {
	remote := w.repo.Class != formats.Local
	withheld, err := w.st.WithheldAmong(ctx, nil, w.repo.ID, w.name, w.held)
	if err != nil {
		return nil, err
	}
	refused := make(map[[32]byte]bool, len(withheld))
	for _, d := range withheld {
		refused[d] = true
	}
	var paths []string
	for _, d := range w.held {
		paths = append(paths, w.manifestPath(w.name, d))
	}
	for _, b := range w.blobs {
		paths = append(paths, BlobPath(w.name, DigestText(b)))
	}
	held, err := w.st.ExistingItems(ctx, nil, w.repo.ID, paths)
	if err != nil {
		return nil, err
	}
	notHeld := func(path string) error {
		if remote {
			return errs.E(errs.Conflict, errs.CodeOllamaNotCached, "The remote has not cached "+path+", which the model needs; pull the tag through it first.")
		}
		return errs.E(errs.Conflict, errs.CodeConflict, "The repository does not hold "+path+", which the model names.")
	}
	item := func(source, target string) formats.ClosureItem {
		ci := formats.ClosureItem{Source: source, Target: target}
		if _, ok := held[source]; !ok {
			ci.Refusal = notHeld(source)
		}
		return ci
	}
	out := make([]formats.ClosureItem, 0, 1+len(w.held)+len(w.missing)+len(w.blobs))
	if remote {
		out = append(out, item(ManifestPath(w.name, DigestText(root)), TagPath(toName, toTag)))
	} else {
		out = append(out, formats.ClosureItem{Source: srcTag, Target: TagPath(toName, toTag)})
	}
	for _, d := range w.held {
		ci := item(w.manifestPath(w.name, d), w.manifestPath(toName, d))
		if refused[d] {
			ci.Refusal = errs.E(errs.NotFound, errs.CodeOllamaManifestUnknown, "The manifest "+DigestText(d)+" is withheld since a restore and is not served; it is not copied.")
		}
		out = append(out, ci)
	}
	for _, d := range w.missing {
		p := w.manifestPath(w.name, d)
		out = append(out, formats.ClosureItem{Source: p, Target: w.manifestPath(toName, d), Refusal: notHeld(p)})
	}
	for _, b := range w.blobs {
		out = append(out, item(BlobPath(w.name, DigestText(b)), BlobPath(toName, DigestText(b))))
	}
	return out, nil
}

// OnItemsCopied implements formats.ItemsCopier (Q-OLL-61): a tag copied into a local repository is stored there as a push of the same
// manifest stores it, in the copy's transaction. The platform has linked the tag, the manifests, the children and the blobs to the
// source's blobs; the copier writes the target's rows and decides what a push decides:
//
//   - the manifests' rows and references, a list's children's included, as the source records them, under the target name;
//   - the tag's version: a new tag publishes a version (package ownership and, for the name's first version, the auto claim, as the
//     caller of the copy, Q-STOR-762); a tag the target holds already stays its version;
//   - package.published of a new version, with the source repository the copy took it from.
func (f *Format) OnItemsCopied(ctx context.Context, tx formats.Tx, e formats.CopyEvent) error {
	if e.Version == "" {
		return nil
	}
	st, err := portOf(e.Data)
	if err != nil {
		return err
	}
	name, tag, err := copyTarget(formats.CopyVersion{TargetPackage: e.TargetPackage, TargetVersion: e.TargetVersion})
	if err != nil {
		return err
	}
	var lead *formats.CopiedItem
	var digests [][32]byte
	for i, it := range e.Items {
		n, kind, tail, ok := splitLayout(it.Target.Path)
		switch {
		case !ok || n != name:
		case kind == dirTags && tail == tag:
			lead = &e.Items[i]
		case kind == dirManifests || kind == dirBlobs:
			// A blob's digest names no row; a list's child, stored as a blob, does (Q-OLL-8).
			if d, ok := ParseDigest(tail); ok {
				digests = append(digests, d)
			}
		}
	}
	if lead == nil {
		return errs.E(errs.Conflict, errs.CodeConflict, e.Package+":"+e.Version+" brought no tag item; it is not copied.")
	}
	pkg, _, err := e.Packages.EnsureLocked(ctx, e.Target, name, name)
	if err != nil {
		return err
	}
	// A digest the target withholds since a restore is refused as its push is (R-OLL-020): an administrator reinstates it first.
	withheld, err := st.WithheldAmong(ctx, tx, e.Target.ID, name, digests)
	if err != nil {
		return err
	}
	if len(withheld) > 0 {
		return errs.E(errs.Conflict, errs.CodeConflict,
			"The manifest "+DigestText(withheld[0])+" was deleted in the target and is withheld after a restore; an administrator reinstates it before it is copied there.")
	}
	from, _ := FoldName(e.Package)
	if err := st.CopyManifests(ctx, tx, rows.ManifestCopy{FromRepoID: e.Source.ID, FromName: from, ToRepoID: e.Target.ID, ToName: name, Digests: digests}); err != nil {
		return err
	}
	if err := copiedVersion(ctx, tx, st, e, pkg, lead, name, tag); err != nil {
		return err
	}
	_, _, err = e.Packages.BumpRevision(ctx, pkg)
	return err
}

// copiedVersion gives the copied tag its version, as commitTagItem gives a pushed tag its version.
func copiedVersion(ctx context.Context, tx formats.Tx, st Store, e formats.CopyEvent, pkg formats.PackageRef, lead *formats.CopiedItem, name, tag string) error {
	live, err := e.Packages.Versions(ctx, pkg)
	if err != nil {
		return err
	}
	first := len(live) == 0
	var existing *formats.VersionRow
	for i := range live {
		if live[i].Version == tag {
			existing = &live[i]
		}
	}
	if existing != nil && existing.LeadItem != lead.Target.ID {
		// A version whose tag item is gone is replaced by the copy's.
		if err := e.Packages.TrashOrDeleteVersion(ctx, existing.ID, true); err != nil {
			return err
		}
		existing = nil
	}
	if err := e.Packages.Claim(ctx, formats.Target{Package: name, Version: tag, Path: TagPath(name, tag), Actions: []formats.Action{formats.ActionDeploy}},
		formats.OwnershipWrite{Publish: existing == nil, FirstVersion: first}); err != nil {
		return err
	}
	if existing != nil {
		return nil
	}
	claim := ""
	if first {
		res, err := e.Packages.AutoClaim(ctx, name)
		if err != nil {
			return err
		}
		claim = res.String()
	}
	if _, err := e.Packages.InsertVersion(ctx, pkg, formats.NewVersion{
		Version: tag, DisplayVersion: tag, LeadItem: &lead.Target, CreatedBy: e.Actor,
	}); err != nil {
		return err
	}
	in := rows.Published{
		RepoKey: e.Target.Name.String(), Name: name, Version: tag, Path: lead.Target.Path, Size: lead.Size, Actor: e.Actor, Claim: claim,
		CopiedFrom: e.Source.Name.String(),
	}
	copy(in.SHA256[:], lead.SHA256)
	return st.RecordPublished(ctx, tx, in)
}
