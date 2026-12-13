package ollama

import (
	"context"
	"sort"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/ollama/rows"
)

var _ formats.ItemsRestorer = (*Format)(nil)

// OnItemsRestored runs in the transaction that brought a model's files back from the trash can (storage.md R-STOR-023, Q-OLL-60): the
// trash kept the manifest rows, and the item store made the tags' version rows live again. The trash journaled each manifest's deletion
// (Q-STOR-760), whose item is its own or the blob a list's child is stored as, so the restore records ollama.manifest.restored for every
// manifest that came back: a replay after a backup restore would otherwise withhold the model the person brought back (R-OLL-020). The
// package's revision rises.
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
		if err := restoredName(ctx, tx, st, e, name, groups[name]); err != nil {
			return err
		}
	}
	return nil
}

func restoredName(ctx context.Context, tx formats.Tx, st Store, e formats.ItemsEvent, name string, g *removedName) error {
	manifests := map[[32]byte]bool{}
	for d := range g.manifests {
		manifests[d] = true
	}
	for d := range g.blobs {
		// A list's child is stored as a blob of the name; its row says it is a manifest.
		if ok, err := st.HasManifest(ctx, tx, e.Repo.ID, name, d); err != nil {
			return err
		} else if ok {
			manifests[d] = true
		}
	}
	if len(g.tags) == 0 && len(manifests) == 0 {
		return nil
	}
	pkg, _, err := e.Packages.EnsureLocked(ctx, e.Repo, name, name)
	if err != nil {
		return err
	}
	for _, d := range sortedDigests(manifests) {
		if err := st.RecordManifestRestored(ctx, tx, rows.ManifestRestored{
			RepoID: e.Repo.ID, RepoKey: e.Repo.Name.String(), Name: name, Digest: d, Actor: e.Actor,
		}); err != nil {
			return err
		}
	}
	_, _, err = e.Packages.BumpRevision(ctx, pkg)
	return err
}
