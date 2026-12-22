package ollama

import (
	"context"
	"encoding/hex"
	"sort"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
)

var _ formats.ItemsRestorer = (*Format)(nil)

// OnItemsRestored runs in the transaction that brought a model's files back from the trash can (storage.md R-STOR-023): the trash kept the
// manifest rows, and the item store made the tags' version rows live again, so the package's revision rises and nothing is rebuilt. A unit
// that would serve a model without a file it names is refused and stays in the trash can (Q-OLL-79). A backup's replay brings a unit back
// through this hook with everything it names (Q-OLL-77).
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
		if g := groups[name]; len(g.tags) == 0 && len(g.manifests) == 0 {
			continue // blobs alone serve no model
		}
		pkg, _, err := e.Packages.EnsureLocked(ctx, e.Repo, name, name)
		if err != nil {
			return err
		}
		if _, _, err := e.Packages.BumpRevision(ctx, pkg); err != nil {
			return err
		}
	}
	files := make([]formats.NamedFile, 0, len(e.Items))
	for _, it := range e.Items {
		files = append(files, formats.NamedFile{Path: it.Item.Path, SHA256: hex.EncodeToString(it.SHA256)})
	}
	return f.wholeWith(ctx, tx, st, e.Repo, files)
}

// wholeWith refuses files that name one the repository does not hold.
func (f *Format) wholeWith(ctx context.Context, tx formats.Tx, st Store, repo formats.RepoRef, files []formats.NamedFile) error {
	named, err := f.NamedBy(ctx, tx, st, repo, files)
	if err != nil || len(named) == 0 {
		return err
	}
	paths := make([]string, len(named))
	for i, x := range named {
		paths[i] = x.Path
	}
	live, err := st.ExistingItems(ctx, tx, repo.ID, paths)
	if err != nil {
		return err
	}
	for _, p := range paths {
		if _, ok := live[p]; !ok {
			return errs.E(errs.Invalid, errs.CodeOllamaManifestBlobUnknown,
				"The model needs "+p+", which is not in the repository; restore it from the trash can first.")
		}
	}
	return nil
}
