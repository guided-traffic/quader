package oci

import (
	"context"
	"sort"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/oci/rows"
)

var _ formats.ItemsRestorer = (*Format)(nil)

// OnItemsRestored runs in the transaction that brought an image's files back from the trash can (storage.md R-STOR-023, Q-OCI-339). The
// trash kept the manifest rows and their references (R-OCI-007), and the item store made the tags' version rows live again, so nothing
// is rebuilt. The trash journaled each manifest's deletion (Q-STOR-760), so the restore records oci.manifest.restored with its journal
// entry: a replay after a backup restore from before the deletion would otherwise withhold the image the person brought back
// (R-OCI-033). The package's revision rises, so documents and caches read the name again.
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
