package oci

import (
	"context"
	"encoding/json"
	"sort"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/oci/manifest"
	"github.com/guided-traffic/quader/internal/formats/oci/rows"
)

// The copy of an image to another repository (formats/oci.md R-OCI-059, storage.md R-STOR-119): VersionClosure names what a tag needs to
// be whole in the target, OnItemsCopied writes the target's rows once the platform linked those items to the source's blobs. No byte is
// read: the closure is walked over the source's rows, and the target's rows are the source's, renamed.

var (
	_ formats.VersionCopier = (*Format)(nil)
	_ formats.ItemsCopier   = (*Format)(nil)
)

// maxClosureManifests bounds the manifests one copied tag takes along (Q-OCI-336): an index of a few hundred platforms with their
// signatures and attestations stays far below it, and a graph above it is refused before anything is read further.
const maxClosureManifests = 4096

// closureReferrersPage is the page the closure reads a manifest's referrers in.
const closureReferrersPage = 1000

// VersionClosure implements formats.VersionCopier (R-OCI-059, Q-OCI-323, Q-OCI-336): the closure of the tag v.Version of v.Package is
// the manifest it names; an index's children at every depth; the config and the layers of each image manifest; the referrers of every
// copied digest and its attachment tags (the referrers tag, cosign's .sig, .att and .sbom) with what they name, each with its own
// closure. Each item lands at the same place under v.TargetPackage, the tag itself as v.TargetVersion; digests do not change, so every
// signature still holds. A foreign layer is no item and is left out.
//
// A local repository holds every item its manifests name. A remote holds what its clients pulled: an item of the closure its cache
// does not hold is refused with oci_not_cached, and so is the copy. A remote's tags and attachment tags are cached documents, no items:
// the target's tag item is linked to the manifest item the document names. A manifest the journal replay withheld is refused with
// oci_manifest_unknown, as a pull of it is.
func (f *Format) VersionClosure(ctx context.Context, ports formats.DataPorts, repo formats.RepoRef, v formats.CopyVersion) ([]formats.ClosureItem, error) {
	if err := copyNames(v); err != nil {
		return nil, err
	}
	st, err := portOf(ports.FormatData(ID))
	if err != nil {
		return nil, err
	}
	tag := TagPath(v.Package, v.Version)
	targets, err := st.TagTargets(ctx, nil, repo.ID, []string{tag})
	if err != nil {
		return nil, err
	}
	root, ok := targets[tag]
	if !ok {
		return nil, errs.E(errs.NotFound, errs.CodeNotFound, "The repository holds no tag "+v.Version+" of "+v.Package+".")
	}
	w := &closureWalk{st: st, repo: repo, name: v.Package, seen: map[[32]byte]bool{}, blobSeen: map[[32]byte]bool{}}
	if err := w.walk(ctx, root); err != nil {
		return nil, err
	}
	return w.items(ctx, root, v)
}

// copyNames refuses a copy whose source is no tag of a version or whose target name or tag the grammar refuses: an attachment tag
// follows its subject and is no version (R-SIG-024).
func copyNames(v formats.CopyVersion) error {
	switch {
	case !ValidName(v.Package) || !ValidTag(v.Version) || IsAttachmentTag(v.Version):
		return errs.E(errs.NotFound, errs.CodeNotFound, "The repository holds no tag "+v.Version+" of "+v.Package+" that is a version.")
	case !ValidName(v.TargetPackage):
		return errs.E(errs.Invalid, errs.CodeOCINameInvalid, "The target image name "+v.TargetPackage+" is not in the grammar of image names.")
	case !ValidTag(v.TargetVersion) || IsAttachmentTag(v.TargetVersion):
		return errs.E(errs.Invalid, errs.CodeOCITagInvalid, "The target tag "+v.TargetVersion+" is no tag a version can take.")
	}
	return nil
}

// closureWalk walks the manifest graph of one tag over the source's rows.
type closureWalk struct {
	st   Store
	repo formats.RepoRef
	name string
	seen map[[32]byte]bool
	// held are the recorded manifests in walk order; missing the digests a held one names that are not recorded.
	held, missing [][32]byte
	blobs         []closureBlob
	blobSeen      map[[32]byte]bool
	tags          []closureTag
}

// closureBlob is a blob a held manifest names; foreign says its descriptor is a layer no registry is asked to hold.
type closureBlob struct {
	digest  [32]byte
	foreign bool
}

// closureTag is an attachment tag of a copied digest and the manifest it names.
type closureTag struct {
	path   string
	target [32]byte
}

// walk reads the graph from root breadth first: per manifest its row, its references, its referrers and its attachment tags.
func (w *closureWalk) walk(ctx context.Context, root [32]byte) error {
	queue := [][32]byte{root}
	for len(queue) > 0 {
		d := queue[0]
		queue = queue[1:]
		if w.seen[d] {
			continue
		}
		w.seen[d] = true
		if len(w.seen) > maxClosureManifests {
			return errs.E(errs.Unprocessable, errs.CodeOCIUnsupported, "The image names more than 4096 manifests with its referrers; a copy takes it no further.")
		}
		m, found, err := w.st.Manifest(ctx, w.repo.ID, w.name, d)
		if err != nil {
			return err
		}
		if !found {
			w.missing = append(w.missing, d)
			continue
		}
		w.held = append(w.held, d)
		next, err := w.edges(ctx, m)
		if err != nil {
			return err
		}
		queue = append(queue, next...)
	}
	return nil
}

// edges records the blobs a manifest names and returns the manifests it leads to: its children, its referrers and the manifests its
// attachment tags name.
func (w *closureWalk) edges(ctx context.Context, m rows.Manifest) ([][32]byte, error) {
	var next [][32]byte
	refs, err := w.st.References(ctx, nil, w.repo.ID, w.name, m.Digest)
	if err != nil {
		return nil, err
	}
	foreign := foreignLayers(m.Blobs)
	for _, r := range refs {
		switch {
		case r.Kind == rows.KindManifest:
			next = append(next, r.Target)
		case !w.blobSeen[r.Target]:
			w.blobSeen[r.Target] = true
			w.blobs = append(w.blobs, closureBlob{digest: r.Target, foreign: foreign[digestText(r.Target)]})
		}
	}
	var after *[32]byte
	for {
		page, err := w.st.Referrers(ctx, w.repo.ID, w.name, m.Digest, "", after, closureReferrersPage)
		if err != nil {
			return nil, err
		}
		for _, r := range page {
			next = append(next, r.Digest)
		}
		if len(page) < closureReferrersPage {
			break
		}
		last := page[len(page)-1].Digest
		after = &last
	}
	tags, err := w.st.TagTargets(ctx, nil, w.repo.ID, attachmentTagPaths(w.name, m.Digest))
	if err != nil {
		return nil, err
	}
	for _, p := range sortedKeys(tags) {
		w.tags = append(w.tags, closureTag{path: p, target: tags[p]})
		next = append(next, tags[p])
	}
	return next, nil
}

// foreignLayers are the digests of the layers an image's stored descriptors name as foreign (R-OCI-056).
func foreignLayers(blobs json.RawMessage) map[string]bool {
	out := map[string]bool{}
	if len(blobs) == 0 {
		return out
	}
	var ib rows.ImageBlobs
	if json.Unmarshal(blobs, &ib) != nil {
		return out
	}
	for _, l := range ib.Layers {
		if l.Foreign {
			out[l.Digest] = true
		}
	}
	return out
}

func sortedKeys(m map[string][32]byte) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

// items lists the closure: the tag, the attachment tags, the manifests and the blobs, each at its place under the target name, with
// the refusal of an item the source cannot give.
func (w *closureWalk) items(ctx context.Context, root [32]byte, v formats.CopyVersion) ([]formats.ClosureItem, error) {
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
		paths = append(paths, ManifestPath(w.name, digestText(d)))
	}
	for _, b := range w.blobs {
		paths = append(paths, BlobPath(w.name, digestText(b.digest)))
	}
	held, err := w.st.ExistingItems(ctx, nil, w.repo.ID, paths)
	if err != nil {
		return nil, err
	}
	notHeld := func(path string) error {
		if remote {
			return errs.E(errs.Conflict, errs.CodeOCINotCached, "The remote has not cached "+path+", which the image needs; pull the image through it first.")
		}
		return errs.E(errs.Conflict, errs.CodeConflict, "The repository does not hold "+path+", which the image names.")
	}
	item := func(source, target string) formats.ClosureItem {
		ci := formats.ClosureItem{Source: source, Target: target}
		if _, ok := held[source]; !ok {
			ci.Refusal = notHeld(source)
		}
		return ci
	}
	// A tag's source: the local tag item, or a remote's manifest item its cached document names.
	tagItem := func(path, tag string, target [32]byte) formats.ClosureItem {
		to := TagPath(v.TargetPackage, tag)
		if remote {
			return item(ManifestPath(w.name, digestText(target)), to)
		}
		return formats.ClosureItem{Source: path, Target: to}
	}
	out := []formats.ClosureItem{tagItem(TagPath(w.name, v.Version), v.TargetVersion, root)}
	for _, t := range w.tags {
		_, _, tag, _ := splitLayout(t.path)
		out = append(out, tagItem(t.path, tag, t.target))
	}
	for _, d := range w.held {
		ci := item(ManifestPath(w.name, digestText(d)), ManifestPath(v.TargetPackage, digestText(d)))
		if refused[d] {
			ci.Refusal = errs.E(errs.NotFound, errs.CodeOCIManifestUnknown, "The manifest "+digestText(d)+" is withheld since a restore and is not served; it is not copied.")
		}
		out = append(out, ci)
	}
	for _, d := range w.missing {
		p := ManifestPath(w.name, digestText(d))
		out = append(out, formats.ClosureItem{Source: p, Target: ManifestPath(v.TargetPackage, digestText(d)), Refusal: notHeld(p)})
	}
	for _, b := range w.blobs {
		p := BlobPath(w.name, digestText(b.digest))
		if _, ok := held[p]; !ok && b.foreign {
			continue // a foreign layer is fetched from where its descriptor points, never from a registry (R-OCI-056)
		}
		out = append(out, item(p, BlobPath(v.TargetPackage, digestText(b.digest))))
	}
	return out, nil
}

// OnItemsCopied implements formats.ItemsCopier (R-OCI-059, Q-OCI-337): an image copied into a local repository is stored there as a push
// of the same manifests stores it, in the copy's transaction. The platform has linked the tag, the manifests, the blobs and the
// attachment tags to the source's blobs; the copier writes the target's rows and decides what a push decides:
//
//   - the manifests' rows and references, as the source records them, under the target name;
//   - the tag's version: a new tag publishes a version (package ownership and, for the name's first version, the auto claim, as the
//     caller of the copy, Q-STOR-762); a tag the target holds already stays its version, and when an overwrite moved it the image it
//     named is recorded as an earlier image of the tag (R-OCI-058);
//   - package.published of a new version, with the source repository the copy took it from.
//
// An attachment tag is no version (R-SIG-024): it is stored as a write to the name and gets no row.
func (f *Format) OnItemsCopied(ctx context.Context, tx formats.Tx, e formats.CopyEvent) error {
	if e.Version == "" {
		return nil
	}
	st, err := portOf(e.Data)
	if err != nil {
		return err
	}
	name, tag := e.TargetPackage, e.TargetVersion
	var lead *formats.CopiedItem
	var digests [][32]byte
	for i, it := range e.Items {
		n, kind, tail, ok := splitLayout(it.Target.Path)
		switch {
		case !ok || n != name:
		case kind == dirTags && tail == tag:
			lead = &e.Items[i]
		case kind == dirManifests:
			if d, ok := manifest.ParseDigest(tail); ok {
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
	// A digest the target withholds since a restore is refused as its push is (R-OCI-033): an administrator reinstates it first.
	withheld, err := st.WithheldAmong(ctx, tx, e.Target.ID, name, digests)
	if err != nil {
		return err
	}
	if len(withheld) > 0 {
		return errs.E(errs.Conflict, errs.CodeConflict,
			"The manifest "+digestText(withheld[0])+" was deleted in the target and is withheld after a restore; an administrator reinstates it before it is copied there.")
	}
	if err := st.CopyManifests(ctx, tx, rows.ManifestCopy{
		FromRepoID: e.Source.ID, FromName: e.Package, ToRepoID: e.Target.ID, ToName: name, Digests: digests,
	}); err != nil {
		return err
	}
	if err := copiedVersion(ctx, tx, st, e, pkg, lead); err != nil {
		return err
	}
	_, _, err = e.Packages.BumpRevision(ctx, pkg)
	return err
}

// copiedVersion gives the copied tag its version, as commitTagItem gives a pushed tag its version.
func copiedVersion(ctx context.Context, tx formats.Tx, st Store, e formats.CopyEvent, pkg formats.PackageRef, lead *formats.CopiedItem) error {
	name, tag := e.TargetPackage, e.TargetVersion
	if len(lead.Replaced) == 32 && !lead.Unchanged {
		in := rows.TagReplaced{RepoID: e.Target.ID, Name: name, Tag: tag, Actor: e.Actor}
		copy(in.Digest[:], lead.Replaced)
		if err := st.RecordTagReplaced(ctx, tx, in); err != nil {
			return err
		}
	}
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
