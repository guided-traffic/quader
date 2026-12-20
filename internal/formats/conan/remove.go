package conan

import (
	"context"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/conan/rows"
)

// What a remote's cache loses (R-CONAN-017): the cleanup of unused content, an emptied cache and the purge after a restore remove files of
// its revisions, each alone, as the next request fetches it again. The rows of the files go with their items and a version with its last
// file. A revision's own row stays, so that its time is the same when it is fetched again.

// onRemoteRemoved runs in the transaction that removed files of a remote repository.
func onRemoteRemoved(ctx context.Context, tx formats.Tx, e formats.ItemsEvent) error {
	ids := map[rows.Reference]formats.VersionID{}
	for _, it := range e.Items {
		if l, ok := parseStored(it.Item.Path); ok && it.Version != 0 {
			ids[l.reference()] = it.Version
		}
	}
	st, err := portOf(e.Data)
	if err != nil {
		return err
	}
	for _, g := range changesOf(e.Items) {
		pkg, _, err := e.Packages.EnsureLocked(ctx, e.Repo, g.ref.Name, g.ref.Name)
		if err != nil {
			return err
		}
		if id := ids[g.ref]; id != 0 {
			files, err := st.VersionFiles(ctx, tx, e.Repo.ID, g.ref.Name, g.ref.Version)
			if err != nil {
				return err
			}
			if len(files) == 0 {
				err = e.Packages.TrashOrDeleteVersion(ctx, id, e.Reason != "trash")
			} else {
				// The newest recipe revision the remote holds may be another now (R-API-086).
				err = st.PutDependencies(ctx, tx, int64(id))
			}
			if err != nil {
				return err
			}
		}
		if _, _, err := e.Packages.BumpRevision(ctx, pkg); err != nil {
			return err
		}
	}
	return nil
}
