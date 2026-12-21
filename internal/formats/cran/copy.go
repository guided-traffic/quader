package cran

import (
	"bytes"
	"cmp"
	"context"
	"slices"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/cran/rows"
)

var _ formats.ItemsCopier = (*Format)(nil)

// OnItemsCopied implements formats.ItemsCopier (R-CRAN-014, storage.md R-STOR-019): a version copied into a local CRAN repository is stored
// there as uploads of the same files store it, in the copy's transaction. A version is its source package and its binaries, each at its
// contrib directory's path, which the target's layout shares, so the platform has linked each to the source's blob at the same path; the
// copier reads no byte of it and decides what an upload decides (upload.go, hooks.go):
//
//   - under the package's lock: the name's one spelling (R-CRAN-003), the revision of each directory in their order, and the version once
//     in each directory (Q-CRAN-15): the same file with the same bytes is the same copy again, other bytes, a version R holds equal under
//     another file and a file in the target's trash refuse the version (409 cran_version_exists), as they refuse an upload;
//   - the package's ownership and, for its first version, the auto claim, as the caller of the copy (storage.md Q-STOR-762);
//   - the version, the file's properties, its row with the source's DESCRIPTION, and package.published with the source repository.
//
// The bytes do not change, so every index of the target names the same MD5sum and SHA256. A copy leaves the source as it is; a move's
// removal is the source's removal hook's (delete.go).
func (f *Format) OnItemsCopied(ctx context.Context, tx formats.Tx, e formats.CopyEvent) error {
	if e.Version == "" {
		return errs.E(errs.Conflict, errs.CodeConflict, "A CRAN repository takes a copy of a version of an R package, with its files; this unit is none.")
	}
	st, err := portOf(e.Data)
	if err != nil {
		return err
	}
	files, err := copiedFiles(ctx, tx, st, e)
	if err != nil {
		return err
	}
	name, where := files[0].src.Name, e.Target.Name.Key
	pkg, _, err := e.Packages.EnsureLocked(ctx, e.Target, name, name)
	if err != nil {
		return err
	}
	if held, err := st.TakeName(ctx, tx, e.Target.ID, name); err != nil {
		return err
	} else if held != name {
		return nameTaken(name, held, where)
	}
	if err := raiseCopied(ctx, tx, st, e.Target.ID, files); err != nil {
		return err
	}
	live, err := e.Packages.Versions(ctx, pkg)
	if err != nil {
		return err
	}
	first := len(live) == 0
	target := formats.Target{Package: name, Version: files[0].src.Version, Path: files[0].it.Target.Path, Actions: []formats.Action{formats.ActionDeploy}}
	if err := e.Packages.Claim(ctx, target, formats.OwnershipWrite{Publish: true, FirstVersion: first}); err != nil {
		return err
	}
	w := copyWrite{st: st, e: e, pkg: pkg, live: live, where: where}
	if first {
		res, err := e.Packages.AutoClaim(ctx, name)
		if err != nil {
			return err
		}
		w.claim = res.String()
	}
	for _, c := range files {
		if err := w.store(ctx, tx, c); err != nil {
			return err
		}
	}
	if !w.changed {
		return nil
	}
	_, _, err = e.Packages.BumpRevision(ctx, pkg)
	return err
}

// copiedFile is a package file of a copied unit with the source's row.
type copiedFile struct {
	it  formats.CopiedItem
	src rows.File
}

// copiedFiles reads the source's live row of every package file of the unit, the copy of the source version's lead first: each must be
// the file its row names, with the row's bytes.
func copiedFiles(ctx context.Context, tx formats.Tx, st Store, e formats.CopyEvent) ([]copiedFile, error) {
	var out []copiedFile
	for _, it := range e.Items {
		r, found, err := st.FileByItem(ctx, tx, e.Source.ID, it.Source.ID)
		if err != nil {
			return nil, err
		}
		if !found || r.State != rows.StateLive || !bytes.Equal(it.SHA256, r.SHA256[:]) || it.Target.Path != r.Dir+"/"+r.File {
			return nil, errs.E(errs.Conflict, errs.CodeConflict,
				short(it.Source.Path)+" is not described as a package file in the source; "+e.Package+" "+e.Version+" is not copied.")
		}
		out = append(out, copiedFile{it: it, src: r})
	}
	if len(out) == 0 {
		return nil, errs.E(errs.Conflict, errs.CodeConflict, e.Package+" "+e.Version+" has no package file in the source; it is not copied.")
	}
	slices.SortStableFunc(out, func(a, b copiedFile) int {
		return cmp.Compare(btoi(b.it.Source.ID == e.SourceVersion.LeadItem), btoi(a.it.Source.ID == e.SourceVersion.LeadItem))
	})
	return out, nil
}

func btoi(b bool) int {
	if b {
		return 1
	}
	return 0
}

// raiseCopied raises the target's revision of each contrib directory of the unit in the order of their paths, as every commit and
// removal takes their rows (R-CRAN-008).
func raiseCopied(ctx context.Context, tx formats.Tx, st Store, repoID int64, files []copiedFile) error {
	dirs := make([]string, 0, len(files))
	for _, c := range files {
		dirs = append(dirs, c.src.Dir)
	}
	slices.Sort(dirs)
	for _, d := range slices.Compact(dirs) {
		if _, err := st.RaiseRevision(ctx, tx, repoID, d); err != nil {
			return err
		}
	}
	return nil
}

// copyWrite stores the files of one copied unit in the target.
type copyWrite struct {
	st    Store
	e     formats.CopyEvent
	pkg   formats.PackageRef
	live  []formats.VersionRow
	where string
	// vid is the target's version once a file of the unit joined or created it.
	vid formats.VersionID
	// claim is the auto claim's outcome of the name's first version, recorded with the first file the copy stores.
	claim   string
	changed bool
}

// store stores one package file in the target as commitFile stores an upload.
func (w *copyWrite) store(ctx context.Context, tx formats.Tx, c copiedFile) error {
	e, r := w.e, c.src
	r.ItemID, r.RepoID, r.State = c.it.Target.ID, e.Target.ID, rows.StateLive
	repeat, err := admit(ctx, w.st, tx, e.Target.ID, r, w.where)
	if err != nil || repeat {
		// The target holds the file with the same bytes: the same copy again changes nothing.
		return err
	}
	if w.vid != 0 {
		err = e.Packages.LinkItem(ctx, c.it.Target, w.vid, false)
	} else {
		w.vid, err = linkVersion(ctx, e.Packages, w.pkg, w.live, formats.NewVersion{
			Version: r.Version, DisplayVersion: r.Version, LeadItem: &c.it.Target, Attributes: e.SourceVersion.Attributes, CreatedBy: e.Actor,
		})
	}
	if err != nil {
		return err
	}
	props := map[string]string{"cran.dir": r.Dir}
	if r.Built != "" {
		props["cran.built"] = r.Built
	}
	if err := e.Packages.SetProperties(ctx, c.it.Target, props); err != nil {
		return err
	}
	if err := w.st.PutFile(ctx, tx, r); err != nil {
		return err
	}
	w.changed = true
	pub := rows.Published{
		RepoKey: e.Target.Name.String(), Name: r.Name, Version: r.Version, Path: c.it.Target.Path, SHA256: r.SHA256, Size: r.Size,
		Actor: e.Actor, Claim: w.claim, CopiedFrom: e.Source.Name.String(),
	}
	w.claim = ""
	return w.st.RecordPublished(ctx, tx, pub)
}
