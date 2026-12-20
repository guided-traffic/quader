package conan

import (
	"cmp"
	"context"
	"maps"
	"net/http"
	"slices"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/conan/manifest"
	"github.com/guided-traffic/quader/internal/formats/conan/rows"
)

// Removing from a local repository (R-CONAN-015). A revision goes whole, whatever named it: conan remove, a version's delete on its page, a
// path of /files/, a cleanup rule or a move. The storage hook below holds that rule, so every way takes the same files:
//
//	a file of a revision the repository holds ─▶ every file of the revision ─▶ of a recipe revision: every binary below it
//	a metadata file, a file of an unfinished upload ─▶ that file alone
//
// Then the version follows its newest recipe revision: its lead file is that revision's conanfile.py, and without one the version goes.

// handleDelete is DELETE of a recipe revision with its binaries, of every binary of one, or of a package revision: 200 with an empty body,
// 404 for a revision the repository does not hold. Through a virtual repository it removes from the deploy target alone (R-CONAN-022).
func (f *Format) handleDelete(ctx context.Context, rq *formats.Request, w http.ResponseWriter) error {
	l, err := locate(rq.Params)
	if err != nil {
		return err
	}
	if rq, err = writeTarget(ctx, rq); err != nil {
		return err
	}
	folder := l.folder()
	if rq.Route.Name == routeBinariesDelete {
		folder += "/" + segPackage
	}
	target := formats.Target{
		Package: l.ref.Name, Version: l.ref.VersionText(), Path: l.stored(manifest.FileName), Actions: []formats.Action{formats.ActionDelete},
	}
	if err := rq.Host.Authorize(ctx, rq, target); err != nil {
		return err
	}
	st, err := hostPort(rq.Host)
	if err != nil {
		return err
	}
	repo := rq.RepoRef()
	if r, found, err := st.Revision(ctx, nil, l.key(repo.ID)); err != nil {
		return err
	} else if !found || !r.Held {
		return notFound("revision " + l.revision() + " of " + l.ref.String())
	}
	err = rq.Host.Write(ctx, rq, func(_ formats.Tx, pw formats.PackageWriter) error {
		if _, _, err := pw.EnsureLocked(ctx, repo, l.ref.Name, l.ref.Name); err != nil {
			return err
		}
		if err := pw.Claim(ctx, target, formats.OwnershipWrite{}); err != nil {
			return err
		}
		return pw.DeleteItems(ctx, repo, folder)
	})
	if err != nil {
		return err
	}
	w.Header().Set("Content-Length", "0")
	w.WriteHeader(http.StatusOK)
	return nil
}

var _ formats.RemovalLocker = (*Format)(nil)

// LockRemoval takes the rows of the packages whose files a removal or a restore takes, in name order, before the item store changes the
// rows of the files: the completion of a revision, and a remote's fill after it wrote its item, write the version under that lock.
func (f *Format) LockRemoval(ctx context.Context, _ formats.Tx, w formats.PackageWriter, repo formats.RepoRef, paths []string) error {
	names := map[string]bool{}
	for _, p := range paths {
		if l, ok := parseStored(p); ok {
			names[l.ref.Name] = true
		}
	}
	for _, name := range slices.Sorted(maps.Keys(names)) {
		if _, _, err := w.EnsureLocked(ctx, repo, name, name); err != nil {
			return err
		}
	}
	return nil
}

// OnItemsRemoved runs in the transaction that removed files, whatever the reason: of a local repository's revisions, which go whole, or of a
// remote's cache, which loses the files alone (remove.go).
func (f *Format) OnItemsRemoved(ctx context.Context, tx formats.Tx, e formats.ItemsEvent) error {
	if e.Repo.Class == formats.Remote {
		return onRemoteRemoved(ctx, tx, e)
	}
	return onLocalRemoved(ctx, tx, e)
}

func onLocalRemoved(ctx context.Context, tx formats.Tx, e formats.ItemsEvent) error {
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
		if err := c.lock(); err != nil {
			return err
		}
		if e.Reason != "purge" {
			// A purge takes what the trash holds of one removal, which is whole already.
			if err := c.follow(e, g.revisions); err != nil {
				return err
			}
		}
		if err := st.DropEmptied(ctx, tx, e.Repo.ID, g.ref); err != nil {
			return err
		}
		if err := c.settle(e.Reason != "trash"); err != nil {
			return err
		}
	}
	return nil
}

// changedRevision is what an event holds of one revision.
type changedRevision struct {
	l     location // without a file
	files []changedFile
	// manifest says that the revision's manifest is among the files, content that a file beside metadata/ is.
	manifest, content bool
}

type changedFile struct {
	item formats.ItemRef
	path string // in the revision
}

func (r changedRevision) holds(path string) bool {
	return slices.ContainsFunc(r.files, func(f changedFile) bool { return f.path == path })
}

// changedReference is what an event holds of one version, the recipe revisions before the binaries.
type changedReference struct {
	ref       rows.Reference
	revisions []changedRevision
}

// changesOf sorts the items of an event by version and revision, in the order of their names; an item that is no file of a revision is
// left out.
func changesOf(items []formats.RemovedItem) []changedReference {
	refs := make([]formats.ItemRef, len(items))
	for i, it := range items {
		refs[i] = it.Item
	}
	return changesIn(refs)
}

func changesIn(items []formats.ItemRef) []changedReference {
	byRef := map[rows.Reference]map[location]*changedRevision{}
	for _, it := range items {
		l, ok := parseStored(it.Path)
		if !ok {
			continue
		}
		file, kind := l.file, l.kind()
		l.file = ""
		revs := byRef[l.reference()]
		if revs == nil {
			revs = map[location]*changedRevision{}
			byRef[l.reference()] = revs
		}
		r := revs[l]
		if r == nil {
			r = &changedRevision{l: l}
			revs[l] = r
		}
		r.files = append(r.files, changedFile{item: it, path: file})
		r.manifest = r.manifest || kind == fileManifest
		r.content = r.content || kind != fileMetadata
	}
	out := make([]changedReference, 0, len(byRef))
	for ref, revs := range byRef {
		g := changedReference{ref: ref}
		for _, r := range revs {
			g.revisions = append(g.revisions, *r)
		}
		slices.SortFunc(g.revisions, func(a, b changedRevision) int {
			return cmp.Or(cmp.Compare(a.l.pkgid, b.l.pkgid), cmp.Compare(a.l.rrev, b.l.rrev), cmp.Compare(a.l.prev, b.l.prev))
		})
		out = append(out, g)
	}
	slices.SortFunc(out, func(a, b changedReference) int {
		return cmp.Or(cmp.Compare(a.ref.Name, b.ref.Name), cmp.Compare(a.ref.Version, b.ref.Version))
	})
	return out
}

// change is a removal, a restore or a copy at work on one version of a local repository.
type change struct {
	ctx      context.Context //nolint:containedctx // the value lives for one hook call
	tx       formats.Tx
	st       Store
	repo     formats.RepoRef
	packages formats.PackageWriter
	ref      rows.Reference
	pkg      formats.PackageRef
}

func (c *change) lock() (err error) {
	c.pkg, _, err = c.packages.EnsureLocked(c.ctx, c.repo, c.ref.Name, c.ref.Name)
	return err
}

// follow removes, in the removal that took a file of a revision the repository held, the revision's other files and the binaries of a
// recipe revision (Q-CONAN-54).
func (c *change) follow(e formats.ItemsEvent, revisions []changedRevision) error {
	taken := map[string]bool{}
	var paths []string
	for _, r := range revisions {
		if !r.content {
			continue // a metadata file goes alone
		}
		k := r.l.key(c.repo.ID)
		held, found, err := c.st.Revision(c.ctx, c.tx, k)
		if err != nil {
			return err
		}
		if !found || !held.Complete || !held.Held && !r.manifest {
			continue // a file of an unfinished upload, or the rest of a revision whose manifest led it here
		}
		below, err := c.st.FilesBelow(c.ctx, c.tx, k)
		if err != nil {
			return err
		}
		for _, b := range below {
			if taken[b.Stored] {
				continue
			}
			taken[b.Stored] = true
			if err := c.mayMove(e, b); err != nil {
				return err
			}
			paths = append(paths, b.Stored)
		}
	}
	if len(paths) == 0 {
		return nil
	}
	return e.Cascade(c.ctx, paths...)
}

// mayMove refuses a move that would remove for good a file of a complete revision it did not copy: a binary below a recipe revision that is
// moved without it, or one uploaded while the move ran.
func (c *change) mayMove(e formats.ItemsEvent, b rows.FileBelow) error {
	if e.Reason != "move" || e.InScope == nil || !b.Complete {
		return nil
	}
	if in, err := e.InScope(c.ctx, b.Stored); err != nil || in {
		return err
	}
	return errs.E(errs.Conflict, errs.CodeConflict,
		"The move would delete "+b.Stored+", which it does not take along; move the folder of the recipe revision with its binaries.")
}

// settle brings the version to what the repository holds of it now: the lead file is conanfile.py of the newest recipe revision
// (Q-CONAN-42) and its dependencies are that revision's, without one the version goes, for good or with the trash, and a trashed version
// nothing in the trash belongs to any more goes for good.
func (c *change) settle(permanent bool) error {
	live, err := c.packages.Versions(c.ctx, c.pkg)
	if err != nil {
		return err
	}
	if i := slices.IndexFunc(live, func(v formats.VersionRow) bool { return v.Version == c.ref.Version }); i >= 0 {
		lead, err := c.newestRecipe()
		switch {
		case err != nil:
			return err
		case lead.ID == 0:
			err = c.packages.TrashOrDeleteVersion(c.ctx, live[i].ID, permanent)
		case lead.ID != live[i].LeadItem:
			err = c.packages.LinkItem(c.ctx, lead, live[i].ID, true)
		}
		if err == nil && lead.ID != 0 {
			// The version requires what its newest recipe revision requires, whichever way that changed (R-API-086).
			err = c.st.PutDependencies(c.ctx, c.tx, int64(live[i].ID))
		}
		if err != nil {
			return err
		}
	}
	if err := c.dropEmptiedVersions(); err != nil {
		return err
	}
	_, _, err = c.packages.BumpRevision(c.ctx, c.pkg)
	return err
}

// newestRecipe is the item of conanfile.py of the version's newest recipe revision, the zero value when the repository holds none.
func (c *change) newestRecipe() (formats.ItemRef, error) {
	k := rows.Key{RepoID: c.repo.ID, Name: c.ref.Name, Version: c.ref.Version}
	newest, err := c.st.Revisions(c.ctx, c.tx, k, 1)
	if err != nil || len(newest) == 0 {
		return formats.ItemRef{}, err
	}
	k.RRev = newest[0].Revision
	r, found, err := c.st.Revision(c.ctx, c.tx, k)
	if err != nil || !found {
		return formats.ItemRef{}, err
	}
	files, err := c.st.Files(c.ctx, c.tx, r.ID)
	if err != nil {
		return formats.ItemRef{}, err
	}
	for _, f := range files {
		if f.Path == (location{}).named() {
			return formats.ItemRef{ID: f.ItemID, Repo: c.repo, Path: f.Stored}, nil
		}
	}
	return formats.ItemRef{}, errs.E(errs.Internal, errs.CodeInternal, "conan: a recipe revision without its "+(location{}).named()+" beside its "+manifest.FileName)
}

func (c *change) dropEmptiedVersions() error {
	old, err := c.st.EmptiedVersions(c.ctx, c.tx, c.repo.ID, c.ref)
	if err != nil {
		return err
	}
	for _, id := range old {
		if err := c.packages.TrashOrDeleteVersion(c.ctx, formats.VersionID(id), true); err != nil {
			return err
		}
	}
	return nil
}

// version is the version of the reference, made with lead as its lead file when the repository has none. A new one takes over what the
// trash holds of the reference, so that a restore brings a revision back beside those uploaded since (R-CONAN-015).
func (c *change) version(live []formats.VersionRow, lead formats.ItemRef, by string) (formats.VersionID, error) {
	if i := slices.IndexFunc(live, func(v formats.VersionRow) bool { return v.Version == c.ref.Version }); i >= 0 {
		return live[i].ID, nil
	}
	v, err := c.packages.InsertVersion(c.ctx, c.pkg, formats.NewVersion{
		Version: c.ref.Version, DisplayVersion: c.ref.Version, LeadItem: &lead, CreatedBy: by,
	})
	if err != nil {
		return 0, err
	}
	if err := c.st.Adopt(c.ctx, c.tx, c.repo.ID, c.ref, int64(v)); err != nil {
		return 0, err
	}
	return v, c.dropEmptiedVersions()
}
