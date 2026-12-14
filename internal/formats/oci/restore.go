package oci

import (
	"context"
	"sort"
	"strings"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/oci/rows"
)

var _ formats.ItemsRestorer = (*Format)(nil)

// OnItemsRestored runs in the transaction that brought an image's files back from the trash can (storage.md R-STOR-023, Q-OCI-339). The
// trash kept the manifest rows and their references (R-OCI-007), and the item store made the tags' version rows live again, so nothing
// is rebuilt. The trash journaled each manifest's deletion (Q-STOR-760), so the restore records oci.manifest.restored with its journal
// entry: a replay after a backup restore from before the deletion would otherwise withhold the image the person brought back
// (R-OCI-033). The package's revision rises, so documents and caches read the name again.
//
// A manifest in the trash holds nothing against a deletion (Q-OCI-340), so what it names may have gone while it lay there: a restored
// manifest whose config, layer or child is not live, and a restored tag whose manifest is not, is refused with
// oci_manifest_blob_unknown, and the item store skips the unit whole (R-STOR-023). The person restores what it names first.
func (f *Format) OnItemsRestored(ctx context.Context, tx formats.Tx, e formats.ItemsEvent) error {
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
		g := groups[name]
		if len(g.tags) == 0 && len(g.manifests) == 0 {
			continue // blobs alone name no manifest a deletion journaled
		}
		pkg, _, err := e.Packages.EnsureLocked(ctx, e.Repo, name, name)
		if err != nil {
			return err
		}
		if err := restoredWhole(ctx, tx, st, e.Repo.ID, name, g); err != nil {
			return err
		}
		for _, d := range sortedDigests(g.manifests) {
			if err := st.RecordManifestRestored(ctx, tx, rows.ManifestRestored{
				RepoID: e.Repo.ID, RepoKey: e.Repo.Name.String(), Name: name, Digest: d, Actor: e.Actor,
			}); err != nil {
				return err
			}
		}
		if _, _, err := e.Packages.BumpRevision(ctx, pkg); err != nil {
			return err
		}
	}
	return nil
}

// restoredWhole refuses a restore that would serve a manifest over an item it names that is not live: the config, the layers and the
// children of each restored manifest, and the manifest of each restored tag. It runs after the item store made the unit's items live, so
// what the same unit brings back counts.
func restoredWhole(ctx context.Context, tx formats.Tx, st Store, repoID int64, name string, g *removedName) error {
	type need struct {
		path, what, of string
		blob, from     [32]byte // a blob's digest and the manifest that names it; zero for a manifest
	}
	var needs []need
	for _, d := range sortedDigests(g.manifests) {
		refs, err := st.References(ctx, tx, repoID, name, d)
		if err != nil {
			return err
		}
		for _, r := range refs {
			n := need{path: BlobPath(name, digestText(r.Target)), what: "the blob " + digestText(r.Target), of: "The manifest " + digestText(d), blob: r.Target, from: d}
			if r.Kind == rows.KindManifest {
				n = need{path: ManifestPath(name, digestText(r.Target)), what: "the manifest " + digestText(r.Target), of: "The index " + digestText(d)}
			}
			needs = append(needs, n)
		}
	}
	if len(g.tags) > 0 {
		tags := make([]string, 0, len(g.tags))
		for t := range g.tags {
			tags = append(tags, TagPath(name, t))
		}
		sort.Strings(tags)
		targets, err := st.TagTargets(ctx, tx, repoID, tags)
		if err != nil {
			return err
		}
		for _, p := range tags {
			if d, ok := targets[p]; ok && !g.manifests[d] {
				needs = append(needs, need{path: ManifestPath(name, digestText(d)), what: "its manifest " + digestText(d), of: "The tag " + p[strings.LastIndexByte(p, '/')+1:]})
			}
		}
	}
	if len(needs) == 0 {
		return nil
	}
	paths := make([]string, len(needs))
	for i, n := range needs {
		paths[i] = n.path
	}
	live, err := st.ExistingItems(ctx, tx, repoID, paths)
	if err != nil {
		return err
	}
	for _, n := range needs {
		if _, ok := live[n.path]; ok {
			continue
		}
		if n.blob != ([32]byte{}) {
			// A foreign layer is no item (R-OCI-056); the row says which layers are, read only for a blob that is missing.
			m, found, err := st.Manifest(ctx, repoID, name, n.from)
			if err != nil {
				return err
			}
			if found && foreignLayers(m.Blobs)[digestText(n.blob)] {
				continue
			}
		}
		return errs.E(errs.Invalid, errs.CodeOCIManifestBlobUnknown,
			n.of+" of "+name+" names "+n.what+", which is not in the repository; restore it from the trash can first.")
	}
	return nil
}
