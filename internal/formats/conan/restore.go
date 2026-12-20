package conan

import (
	"context"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/conan/rows"
)

var _ formats.ItemsRestorer = (*Format)(nil)

// OnItemsRestored runs in the transaction that brought files of a removal back from the trash (R-CONAN-015). The rows of a revision stay
// while its files lie in the trash, so the revision is held again at its old time as soon as its manifest is live (Q-CONAN-53). What would
// leave the repository with half a revision is refused and stays in the trash:
//
//   - a binary without its recipe revision, which every read of it needs;
//   - a revision beside other files of an unfinished upload of it, which nothing has checked;
//   - a metadata file, or a file of an unfinished upload, whose revision is gone or complete without it.
func (f *Format) OnItemsRestored(ctx context.Context, tx formats.Tx, e formats.ItemsEvent) error {
	if e.Repo.Class != formats.Local {
		return nil
	}
	groups := changesOf(e.Items)
	if len(groups) == 0 {
		return nil
	}
	st, err := portOf(e.Data)
	if err != nil {
		return err
	}
	for _, g := range groups {
		c := &change{ctx: ctx, tx: tx, st: st, repo: e.Repo, packages: e.Packages, ref: g.ref}
		if err := c.restore(g.revisions, e.Actor); err != nil {
			return err
		}
	}
	return nil
}

func (c *change) restore(revisions []changedRevision, actor string) error {
	if err := c.lock(); err != nil {
		return err
	}
	for _, r := range revisions { // the recipe revisions first
		if err := c.bringBack(r); err != nil {
			return err
		}
	}
	if err := c.join(revisions, actor); err != nil {
		return err
	}
	return c.settle(true)
}

// bringBack records the restored files of a revision and refuses what it would not be whole with.
func (c *change) bringBack(r changedRevision) error {
	k := r.l.key(c.repo.ID)
	row, err := c.st.TakeRevision(c.ctx, c.tx, k)
	if err != nil {
		return err
	}
	for _, f := range r.files {
		if err := c.st.PutFile(c.ctx, c.tx, row.ID, f.item.ID, f.path); err != nil {
			return err
		}
	}
	if row, _, err = c.st.Revision(c.ctx, c.tx, k); err != nil {
		return err
	}
	name := "the revision " + r.l.revision() + " of " + r.l.ref.String()
	switch {
	case !row.Held && (row.Complete || r.manifest || !r.content):
		return refuseRestore("The repository does not hold " + name + " these files belong to; restore the revision first.")
	case !row.Held:
		return nil // a file of an unfinished upload
	case !r.manifest && r.content:
		return refuseRestore("The files are those of an unfinished upload, and " + name + " is complete without them.")
	case r.manifest:
		if err := c.alone(row, r, name); err != nil {
			return err
		}
	}
	if r.l.isRecipe() {
		return nil
	}
	recipe, found, err := c.st.Revision(c.ctx, c.tx, k.Recipe())
	if err == nil && (!found || !recipe.Held) {
		err = errs.E(errs.Conflict, errs.CodeConanRecipeMissing,
			"The repository does not hold the recipe revision "+r.l.rrev+" of this binary; restore the recipe revision first.")
	}
	return err
}

// alone refuses a restored revision beside a live file that is not its own: one an unfinished upload of the same revision stored.
func (c *change) alone(row rows.Revision, r changedRevision, name string) error {
	files, err := c.st.Files(c.ctx, c.tx, row.ID)
	if err != nil {
		return err
	}
	for _, f := range files {
		if !isMetadata(f.Path) && !r.holds(f.Path) {
			return refuseRestore("An unfinished upload of " + name + " holds " + f.Path + "; delete that file or finish the upload.")
		}
	}
	return nil
}

func refuseRestore(text string) error { return errs.E(errs.Conflict, errs.CodeConflict, text) }

// join links the restored files of the revisions the repository holds to their version, which is made again when its row is gone.
func (c *change) join(revisions []changedRevision, actor string) error {
	lead, err := c.newestRecipe()
	if err != nil || lead.ID == 0 {
		return err // files of unfinished uploads alone
	}
	live, err := c.packages.Versions(c.ctx, c.pkg)
	if err != nil {
		return err
	}
	v, err := c.version(live, lead, actor)
	if err != nil {
		return err
	}
	for _, r := range revisions {
		row, _, err := c.st.Revision(c.ctx, c.tx, r.l.key(c.repo.ID))
		if err != nil {
			return err
		}
		for _, f := range r.files {
			if !row.Held {
				break
			}
			if err := c.packages.LinkItem(c.ctx, f.item, v, false); err != nil {
				return err
			}
		}
	}
	return nil
}
